package verify

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel/trace"
	"go.uber.org/goleak"
)

const (
	testCID  = "bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi"
	testNode = "12D3KooWnode"
)

var errNoNode = errors.New("node unknown")

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func event(eventType int, ids ...string) string {
	responses := make([]string, len(ids))
	for i, id := range ids {
		responses[i] = fmt.Sprintf(`{"ID":%q,"Addrs":["/ip4/1.2.3.4/tcp/4001"]}`, id)
	}
	return fmt.Sprintf(`{"Extra":"","ID":"","Responses":[%s],"Type":%d}`+"\n", strings.Join(responses, ","), eventType)
}

func knownNode(context.Context) (string, error) { return testNode, nil }

func newTestPeer(t *testing.T, handler http.HandlerFunc, nodeID NodeID) *Peer {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	peer, err := New(Config{RPCURL: server.URL, Attempt: time.Second, Pause: time.Millisecond}, nodeID, nil,
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return peer
}

func TestDiscoverSendsTheQueryWithTraceContext(t *testing.T) {
	spanContext := trace.NewSpanContext(trace.SpanContextConfig{TraceID: trace.TraceID{1}, SpanID: trace.SpanID{2},
		TraceFlags: trace.FlagsSampled})
	peer := newTestPeer(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if r.Method != http.MethodPost || r.URL.Path != findProvidersPath || query.Get("arg") != testCID ||
			query.Get("timeout") != "1s" || query.Get("num-providers") == "" {
			t.Errorf("request %s %s; want POST %s for %s with a timeout", r.Method, r.URL, findProvidersPath, testCID)
		}
		if got := r.Header.Get("traceparent"); !strings.Contains(got, spanContext.TraceID().String()) {
			t.Errorf("traceparent %q; want trace %s", got, spanContext.TraceID())
		}
		writeBody(t, w, event(0)+event(providerEvent, "12D3KooWother", testNode))
	}, knownNode)
	ctx := trace.ContextWithSpanContext(t.Context(), spanContext)
	if err := peer.Discover(ctx, testCID); err != nil {
		t.Fatalf("Discover() = %v; want nil", err)
	}
}

func TestDiscoverRepeatsUntilTheNodeIsAProvider(t *testing.T) {
	var calls atomic.Int32
	peer := newTestPeer(t, func(w http.ResponseWriter, _ *http.Request) {
		switch calls.Add(1) {
		case 1:
			w.WriteHeader(http.StatusInternalServerError)
		case 2:
			writeBody(t, w, event(providerEvent, "12D3KooWother"))
		case 3:
			writeBody(t, w, event(1, testNode))
		default:
			writeBody(t, w, event(providerEvent, testNode))
		}
	}, knownNode)
	if err := peer.Discover(t.Context(), testCID); err != nil {
		t.Fatalf("Discover() = %v; want nil", err)
	}
	if calls.Load() != 4 {
		t.Fatalf("queries = %d; want 4 (an error, another provider and a peer response come first)", calls.Load())
	}
}

func TestDiscoverEndsWithTheContext(t *testing.T) {
	peer := newTestPeer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}, knownNode)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	err := peer.Discover(ctx, testCID)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Discover() = %v; want the deadline", err)
	}
}

func TestDiscoverNeedsTheNodeID(t *testing.T) {
	peer := newTestPeer(t, func(http.ResponseWriter, *http.Request) {
		t.Error("queried without the node's peer ID")
	}, func(context.Context) (string, error) { return "", errNoNode })
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if err := peer.Discover(ctx, testCID); !errors.Is(err, errNoNode) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Discover() = %v; want %v and the deadline", err, errNoNode)
	}
}

func TestDiscoverRetriesTheNodeID(t *testing.T) {
	calls := 0
	peer := newTestPeer(t, func(w http.ResponseWriter, _ *http.Request) {
		writeBody(t, w, event(providerEvent, testNode))
	}, func(context.Context) (string, error) {
		calls++
		if calls < 3 {
			return "", errNoNode
		}
		return testNode, nil
	})
	if err := peer.Discover(t.Context(), testCID); err != nil || calls != 3 {
		t.Fatalf("Discover() = %v after %d node ID lookups; want nil after 3", err, calls)
	}
}

func TestDiscoverFindsTheNodeAfterALongLookup(t *testing.T) {
	const lookupBytes = 5 << 18
	lookup := strings.Repeat(event(0), lookupBytes/len(event(0))+1)
	peer := newTestPeer(t, func(w http.ResponseWriter, _ *http.Request) {
		writeBody(t, w, lookup+event(providerEvent, testNode))
	}, knownNode)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := peer.Discover(ctx, testCID); err != nil {
		t.Fatalf("Discover() = %v; want the node found after %d bytes of lookup events", err, len(lookup))
	}
}

func TestContainsProviderRejectsBadResponses(t *testing.T) {
	tests := map[string]string{
		"malformed":       "not json\n",
		"oversized event": `{"Type":4,"Extra":"` + strings.Repeat("x", maxEventBytes) + `"}` + "\n",
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			found, err := containsProvider(strings.NewReader(body), testNode)
			if found || err == nil {
				t.Fatalf("containsProvider() = %v, %v; want an error", found, err)
			}
		})
	}
}

func TestNewRejectsInvalidConfiguration(t *testing.T) {
	for _, config := range []Config{
		{RPCURL: "ftp://peer:5001", Attempt: time.Second, Pause: time.Second},
		{RPCURL: "http://peer:5001?x=1", Attempt: time.Second, Pause: time.Second},
		{RPCURL: "http://peer:5001", Pause: time.Second},
		{RPCURL: "http://peer:5001", Attempt: time.Second},
	} {
		if _, err := New(config, knownNode, nil, nil); err == nil {
			t.Errorf("New(%+v) accepted an invalid configuration", config)
		}
	}
}

func writeBody(t *testing.T, w io.Writer, body string) {
	t.Helper()
	if _, err := io.WriteString(w, body); err != nil {
		t.Error(err)
	}
}
