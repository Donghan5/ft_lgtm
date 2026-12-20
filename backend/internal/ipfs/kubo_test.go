package ipfs

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"maps"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/trace"
	"go.uber.org/goleak"

	"ft_lgtm/backend/internal/run"
)

const directoryCIDValue = "bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi"

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func writeBody(t *testing.T, w io.Writer, body string) {
	t.Helper()
	if _, err := io.WriteString(w, body); err != nil {
		t.Error(err)
	}
}

func testFiles() []run.File {
	return []run.File{{Name: "main.c", Data: []byte("int main;")}, {Name: "stdout.txt", Data: []byte("o\xff")},
		{Name: "stderr.txt"}}
}

func newTestKubo(t *testing.T, handler http.HandlerFunc) *Kubo {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	kubo, err := NewKubo(server.URL, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return kubo
}

// readFiles returns the multipart file parts of an add request by their raw filename parameter.
func readFiles(t *testing.T, r *http.Request) map[string]string {
	t.Helper()
	_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	reader := multipart.NewReader(r.Body, params["boundary"])
	for {
		part, err := reader.NextRawPart()
		if errors.Is(err, io.EOF) {
			return files
		}
		if err != nil {
			t.Fatal(err)
		}
		_, disposition, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(part)
		if err != nil {
			t.Fatal(err)
		}
		files[disposition["filename"]] = string(data)
	}
}

func isPinnedCIDv1Add(r *http.Request) bool {
	query := r.URL.Query()
	return r.Method == http.MethodPost && r.URL.Path == "/api/v0/add" && query.Get("pin") == "true" &&
		query.Get("cid-version") == "1"
}

func TestUploadSendsOneDirectoryAndReturnsItsCID(t *testing.T) {
	var received map[string]string
	kubo := newTestKubo(t, func(w http.ResponseWriter, r *http.Request) {
		if !isPinnedCIDv1Add(r) {
			t.Errorf("request %s %s", r.Method, r.URL)
		}
		received = readFiles(t, r)
		writeBody(t, w, `{"Name":"run/main.c","Hash":"bafkreia"}`+"\n"+
			`{"Name":"run/stdout.txt","Hash":"bafkreib"}`+"\n"+`{"Name":"run","Hash":"`+directoryCIDValue+`"}`+"\n")
	})
	cid, err := kubo.Upload(t.Context(), testFiles())
	if err != nil || cid != directoryCIDValue {
		t.Fatalf("Upload() = %q, %v; want the directory CID", cid, err)
	}
	want := map[string]string{"run%2Fmain.c": "int main;", "run%2Fstdout.txt": "o\xff", "run%2Fstderr.txt": ""}
	if !maps.Equal(received, want) {
		t.Fatalf("received %q, want %q", received, want)
	}
}

func failedAddResponses(t *testing.T) map[string]http.HandlerFunc {
	t.Helper()
	return map[string]http.HandlerFunc{
		"error status": func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, `{"Message":"repo locked"}`, http.StatusInternalServerError)
		},
		"redirect": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://example.com/", http.StatusFound)
		},
		"stream error trailer": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Trailer", "X-Stream-Error")
			writeBody(t, w, `{"Name":"run","Hash":"`+directoryCIDValue+`"}`+"\n")
			w.Header().Set("X-Stream-Error", "pin failed")
		},
		"oversized response": func(w http.ResponseWriter, _ *http.Request) {
			writeBody(t, w, `{"Name":"`+strings.Repeat("a", maxResponseBytes)+`"}`+"\n"+
				`{"Name":"run","Hash":"`+directoryCIDValue+`"}`+"\n")
		},
	}
}

func malformedAddResponses(t *testing.T) map[string]http.HandlerFunc {
	t.Helper()
	return map[string]http.HandlerFunc{
		"no directory entry": func(w http.ResponseWriter, _ *http.Request) {
			writeBody(t, w, `{"Name":"run/main.c","Hash":"bafkreia"}`+"\n")
		},
		"malformed CID": func(w http.ResponseWriter, _ *http.Request) {
			writeBody(t, w, `{"Name":"run","Hash":"../../evil"}`+"\n")
		},
		"malformed JSON": func(w http.ResponseWriter, _ *http.Request) {
			writeBody(t, w, `{"Name":`)
		},
		"malformed trailing response": func(w http.ResponseWriter, _ *http.Request) {
			writeBody(t, w, `{"Name":"run","Hash":"`+directoryCIDValue+`"}`+"\n"+`{"Name":`)
		},
		"null trailing entry": func(w http.ResponseWriter, _ *http.Request) {
			writeBody(t, w, `{"Name":"run","Hash":"`+directoryCIDValue+`"}`+"\nnull\n")
		},
		"empty trailing entry": func(w http.ResponseWriter, _ *http.Request) {
			writeBody(t, w, `{"Name":"run","Hash":"`+directoryCIDValue+`"}`+"\n{}\n")
		},
		"directory twice": func(w http.ResponseWriter, _ *http.Request) {
			line := `{"Name":"run","Hash":"` + directoryCIDValue + `"}` + "\n"
			writeBody(t, w, line+line)
		},
		"invalid multihash": func(w http.ResponseWriter, _ *http.Request) {
			writeBody(t, w, `{"Name":"run","Hash":"bafy`+strings.Repeat("a", 55)+`"}`)
		},
		"raw leaf instead of directory": func(w http.ResponseWriter, _ *http.Request) {
			writeBody(t, w, `{"Name":"run","Hash":"bafkreihdwdcefgh4dqkjv67uzcmw7ojee6xedzdetojuzjevtenxquvyku"}`)
		},
	}
}

func TestUploadFailures(t *testing.T) {
	handlers := failedAddResponses(t)
	maps.Copy(handlers, malformedAddResponses(t))
	for name, handler := range handlers {
		t.Run(name, func(t *testing.T) {
			if cid, err := newTestKubo(t, handler).Upload(t.Context(), testFiles()); err == nil {
				t.Fatalf("Upload() = %q, nil; want an error", cid)
			}
		})
	}
}

func TestUploadStopsAtTheDeadline(t *testing.T) {
	release := make(chan struct{})
	kubo := newTestKubo(t, func(http.ResponseWriter, *http.Request) { <-release })
	defer close(release)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	began := time.Now()
	if _, err := kubo.Upload(ctx, testFiles()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Upload() error %v, want the deadline", err)
	}
	if elapsed := time.Since(began); elapsed > time.Second {
		t.Fatalf("Upload() returned after %v", elapsed)
	}
}

func TestNewKuboRejectsInvalidURLs(t *testing.T) {
	for _, rpcURL := range []string{"", "ipfs-rpc:5001", "ftp://ipfs-rpc:5001", "http://", "http://ipfs-rpc:5001?x=1"} {
		if _, err := NewKubo(rpcURL, nil, slog.New(slog.NewTextHandler(io.Discard, nil))); err == nil {
			t.Errorf("NewKubo(%q) accepted", rpcURL)
		}
	}
}

// TestUploadPropagatesTraceContext covers observability.md §3.3: the add request carries the caller's W3C trace context.
func TestUploadPropagatesTraceContext(t *testing.T) {
	traceID, err := trace.TraceIDFromHex("4bf92f3577b34da6a3ce929d0e0e4736")
	if err != nil {
		t.Fatal(err)
	}
	spanID, err := trace.SpanIDFromHex("00f067aa0ba902b7")
	if err != nil {
		t.Fatal(err)
	}
	parent := trace.NewSpanContext(trace.SpanContextConfig{TraceID: traceID, SpanID: spanID,
		TraceFlags: trace.FlagsSampled})
	var header string
	kubo := newTestKubo(t, func(w http.ResponseWriter, r *http.Request) {
		header = r.Header.Get("traceparent")
		writeBody(t, w, `{"Name":"run","Hash":"`+directoryCIDValue+`"}`+"\n")
	})
	ctx := trace.ContextWithSpanContext(t.Context(), parent)
	if _, err := kubo.Upload(ctx, testFiles()); err != nil {
		t.Fatal(err)
	}
	if want := "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"; header != want {
		t.Fatalf("traceparent = %q, want %q", header, want)
	}
}

func TestPeerIDIsReadOnceAndKept(t *testing.T) {
	calls := 0
	kubo := newTestKubo(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodPost || r.URL.Path != idPath {
			t.Errorf("request %s %s; want POST %s", r.Method, r.URL.Path, idPath)
		}
		writeBody(t, w, `{"ID":"12D3KooWnode","Addresses":[]}`)
	})
	for range 2 {
		id, err := kubo.PeerID(t.Context())
		if err != nil || id != "12D3KooWnode" {
			t.Fatalf("PeerID() = %q, %v; want 12D3KooWnode", id, err)
		}
	}
	if calls != 1 {
		t.Fatalf("id called %d times; want 1", calls)
	}
}

func TestPeerIDWaitingForAnotherCallEndsWithItsContext(t *testing.T) {
	arrived, release := make(chan struct{}), make(chan struct{})
	kubo := newTestKubo(t, func(w http.ResponseWriter, _ *http.Request) {
		close(arrived)
		<-release
		writeBody(t, w, `{"ID":"12D3KooWnode"}`)
	})
	first := make(chan error, 1)
	go func() {
		_, err := kubo.PeerID(context.Background())
		first <- err
	}()
	<-arrived
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := kubo.PeerID(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("PeerID() while another call reads the ID = %v; want its own deadline", err)
	}
	close(release)
	if err := <-first; err != nil {
		t.Fatalf("first PeerID() = %v", err)
	}
}

func TestPeerIDFailuresAreNotKept(t *testing.T) {
	responses := []func(http.ResponseWriter){
		func(w http.ResponseWriter) { w.WriteHeader(http.StatusInternalServerError) },
		func(w http.ResponseWriter) { writeBody(t, w, `{"ID":""}`) },
		func(w http.ResponseWriter) { writeBody(t, w, `not json`) },
		func(w http.ResponseWriter) { writeBody(t, w, `{"ID":"12D3KooWnode"}`) },
	}
	calls := 0
	kubo := newTestKubo(t, func(w http.ResponseWriter, _ *http.Request) {
		responses[calls](w)
		calls++
	})
	for range 3 {
		if id, err := kubo.PeerID(t.Context()); err == nil {
			t.Fatalf("PeerID() = %q; want an error", id)
		}
	}
	if id, err := kubo.PeerID(t.Context()); err != nil || id != "12D3KooWnode" {
		t.Fatalf("PeerID() = %q, %v; want 12D3KooWnode after the failures", id, err)
	}
}
