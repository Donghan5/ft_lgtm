package run

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

type fakeVerifier func(ctx context.Context, cid string) error

func (f fakeVerifier) Discover(ctx context.Context, cid string) error {
	return f(ctx, cid)
}

func blocksUntilDone(started chan<- struct{}) fakeVerifier {
	return func(ctx context.Context, _ string) error {
		started <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}
}

func newVerifyingPipeline(t *testing.T, config Config, verifier Verifier) observed {
	t.Helper()
	if config.VerificationTimeout == 0 {
		config.VerificationTimeout = time.Minute
	}
	if config.VerificationLimit == 0 {
		config.VerificationLimit = 1
	}
	ports := cPorts(compiles(helloModule()), executes(Execution{Stdout: []byte("hi")}, nil), uploads(testCID, nil))
	ports.Verifier = verifier
	o := newObservedPipeline(t, config, ports)
	t.Cleanup(o.pipeline.Close)
	return o
}

// discoveries returns the observation count of ipfs_provider_discovery_duration by result.
func (o observed) discoveries(t *testing.T) map[string]uint64 {
	t.Helper()
	var data metricdata.ResourceMetrics
	if err := o.metrics.Collect(t.Context(), &data); err != nil {
		t.Fatal(err)
	}
	counts := map[string]uint64{}
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			histogram, ok := m.Data.(metricdata.Histogram[float64])
			if m.Name != "ipfs_provider_discovery_duration" || !ok {
				continue
			}
			for _, point := range histogram.DataPoints {
				result, _ := point.Attributes.Value(attributeResult)
				counts[result.AsString()] += point.Count
			}
		}
	}
	return counts
}

func runSuccessfully(t *testing.T, o observed) Result {
	t.Helper()
	result, err := o.pipeline.Run(t.Context(), Request{Language: "c", Source: "int main(void) {}"})
	if err != nil || result.Outcome != OutcomeSuccess || result.CID != testCID {
		t.Fatalf("Run() = %+v, %v; want a success with CID %s", result, err, testCID)
	}
	return result
}

// TestVerificationNeverChangesTheResult covers rules/clean-architecture.md §5 (Verifier) and application.md §8.2.
func TestVerificationNeverChangesTheResult(t *testing.T) {
	for name, verifier := range map[string]fakeVerifier{
		"found":  func(context.Context, string) error { return nil },
		"failed": func(context.Context, string) error { return errInjected },
	} {
		t.Run(name, func(t *testing.T) {
			o := newVerifyingPipeline(t, Config{}, verifier)
			runSuccessfully(t, o)
			o.pipeline.Close()
			requireSlotFree(t, o.pipeline)
		})
	}
}

func TestVerificationRunsInItsOwnTraceLinkedToTheUpload(t *testing.T) {
	var got atomic.Value
	o := newVerifyingPipeline(t, Config{}, fakeVerifier(func(_ context.Context, cid string) error {
		got.Store(cid)
		return nil
	}))
	runSuccessfully(t, o)
	o.pipeline.Close()
	if got.Load() != testCID {
		t.Fatalf("Discover() got CID %v; want %s", got.Load(), testCID)
	}
	requireVerificationTrace(t, o.spans.GetSpans())
	if want := map[string]uint64{verificationSuccess: 1}; !equalCounts(o.discoveries(t), want) {
		t.Fatalf("discoveries = %v; want %v", o.discoveries(t), want)
	}
}

// requireVerificationTrace checks observability.md §3.1: a new root linked to the upload, with discovery as its child.
func requireVerificationTrace(t *testing.T, spans tracetest.SpanStubs) {
	t.Helper()
	upload, uploaded := spanByName(spans, SpanIPFSUpload)
	root, verified := spanByName(spans, SpanVerification)
	discovery, discovered := spanByName(spans, SpanProviderDiscovery)
	if !uploaded || !verified || !discovered {
		t.Fatalf("spans %v; want %s, %s and %s", spans, SpanIPFSUpload, SpanVerification, SpanProviderDiscovery)
	}
	if root.SpanContext.TraceID() == upload.SpanContext.TraceID() || root.Parent.IsValid() {
		t.Fatal("the verification is not a new root trace")
	}
	if len(root.Links) != 1 || root.Links[0].SpanContext.SpanID() != upload.SpanContext.SpanID() {
		t.Fatalf("verification links %v; want the upload span %s", root.Links, upload.SpanContext.SpanID())
	}
	if discovery.Parent.SpanID() != root.SpanContext.SpanID() {
		t.Fatal("provider discovery is not a child of the verification")
	}
	if cid, _ := attributeOf(root, AttributeCID); cid != testCID {
		t.Fatalf("verification %s = %q; want %s", AttributeCID, cid, testCID)
	}
}

func TestVerificationTimeoutAndFailureAreRecorded(t *testing.T) {
	for name, test := range map[string]struct {
		err  error
		want string
	}{
		"timeout":               {context.DeadlineExceeded, verificationTimeout},
		"found after the bound": {nil, verificationTimeout},
		"error":                 {errInjected, verificationError},
	} {
		t.Run(name, func(t *testing.T) {
			returned := make(chan struct{})
			o := newVerifyingPipeline(t, Config{VerificationTimeout: 10 * time.Millisecond},
				fakeVerifier(func(ctx context.Context, _ string) error {
					defer close(returned)
					if errors.Is(test.err, errInjected) {
						return test.err
					}
					<-ctx.Done()
					return test.err
				}))
			runSuccessfully(t, o)
			<-returned
			o.pipeline.Close()
			if want := map[string]uint64{test.want: 1}; !equalCounts(o.discoveries(t), want) {
				t.Fatalf("discoveries = %v; want %v", o.discoveries(t), want)
			}
			root, _ := spanByName(o.spans.GetSpans(), SpanVerification)
			if root.Status.Code != codes.Error {
				t.Fatalf("verification status %v; want an error", root.Status)
			}
		})
	}
}

// TestAttemptTimeoutIsNotTheBound covers DEC-08: only the verification's own bound counts as a timeout, not a deadline of
// one RPC inside it.
func TestAttemptTimeoutIsNotTheBound(t *testing.T) {
	for name, test := range map[string]struct {
		closes bool
		kind   string
	}{
		"closed after an attempt timed out": {true, "canceled"},
		"an attempt timed out":              {false, "deadline_exceeded"},
	} {
		t.Run(name, func(t *testing.T) {
			started := make(chan struct{})
			o := newVerifyingPipeline(t, Config{}, fakeVerifier(func(ctx context.Context, _ string) error {
				close(started)
				if test.closes {
					<-ctx.Done()
				}
				return errors.Join(context.DeadlineExceeded, ctx.Err())
			}))
			runSuccessfully(t, o)
			<-started
			o.pipeline.Close()
			if want := map[string]uint64{verificationError: 1}; !equalCounts(o.discoveries(t), want) {
				t.Fatalf("discoveries = %v; want %v", o.discoveries(t), want)
			}
			got := logRecords(t, o, "event", SpanProviderDiscovery)
			if len(got) != 1 || got[0]["error_kind"] != test.kind {
				t.Fatalf("discovery records = %v; want one with error_kind %s", got, test.kind)
			}
		})
	}
}

// TestVerificationLogs covers observability.md §3.2 and §6.2: one record per discovery and none for its root span.
func TestVerificationLogs(t *testing.T) {
	for name, test := range map[string]struct {
		err   error
		level string
	}{
		"found":  {nil, "INFO"},
		"failed": {errInjected, "WARN"},
	} {
		t.Run(name, func(t *testing.T) {
			o := newVerifyingPipeline(t, Config{}, fakeVerifier(func(context.Context, string) error { return test.err }))
			runSuccessfully(t, o)
			o.pipeline.Close()
			if got := logRecords(t, o, "event", SpanVerification); len(got) != 0 {
				t.Fatalf("records of the root span = %v; want none", got)
			}
			got := logRecords(t, o, "event", SpanProviderDiscovery)
			if len(got) != 1 || got[0]["level"] != test.level || got[0][AttributeCID] != testCID {
				t.Fatalf("discovery records = %v; want one at %s with CID %s", got, test.level, testCID)
			}
			if _, failed := got[0]["error_kind"]; failed != (test.err != nil) {
				t.Fatalf("discovery record %v; error_kind present = %t", got[0], failed)
			}
		})
	}
}

// logRecords returns the log records whose field key has the given value.
func logRecords(t *testing.T, o observed, key, value string) []map[string]any {
	t.Helper()
	var records []map[string]any
	for line := range bytes.Lines(o.logs.Bytes()) {
		var record map[string]any
		if err := json.Unmarshal(line, &record); err != nil {
			t.Fatal(err)
		}
		if record[key] == value {
			records = append(records, record)
		}
	}
	return records
}

// TestVerificationBeyondTheLimitIsSkipped covers DEC-06: no queue, a full limit records skipped.
func TestVerificationBeyondTheLimitIsSkipped(t *testing.T) {
	started := make(chan struct{}, 2)
	var calls atomic.Int32
	blocking := blocksUntilDone(started)
	o := newVerifyingPipeline(t, Config{}, fakeVerifier(func(ctx context.Context, cid string) error {
		calls.Add(1)
		return blocking(ctx, cid)
	}))
	runSuccessfully(t, o)
	<-started
	runSuccessfully(t, o)
	if got := o.discoveries(t)[verificationSkipped]; got != 1 {
		t.Fatalf("skipped = %d; want 1", got)
	}
	o.pipeline.Close()
	if got := logRecords(t, o, "msg", "verification skipped"); len(got) != 1 || got[0][AttributeCID] != testCID {
		t.Fatalf("skipped records = %v; want one with CID %s", got, testCID)
	}
	if calls.Load() != 1 {
		t.Fatalf("Discover called %d times; want 1", calls.Load())
	}
}

// TestCloseStopsVerificationsInProgress covers rules/clean-code.md R5: the goroutine ends with the pipeline.
func TestCloseStopsVerificationsInProgress(t *testing.T) {
	started := make(chan struct{}, 1)
	o := newVerifyingPipeline(t, Config{}, blocksUntilDone(started))
	runSuccessfully(t, o)
	<-started
	closed := make(chan struct{})
	go func() {
		o.pipeline.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not stop the verification")
	}
}

func TestVerifierNeedsItsBounds(t *testing.T) {
	ports := cPorts(compiles(helloModule()), executes(Execution{}, nil), uploads(testCID, nil))
	ports.Verifier = fakeVerifier(func(context.Context, string) error { return nil })
	config := Config{Slots: 1, SourceLimit: 1, UploadTimeout: time.Second, ShortURLTimeout: time.Second,
		WorkspaceRoot: t.TempDir() + "/w"}
	if _, err := New(config, ports, Telemetry{}, nil); err == nil {
		t.Fatal("New() accepted a Verifier without a timeout and a limit")
	}
	ports.Verifier = nil
	config.VerificationLimit = -1
	if _, err := New(config, ports, Telemetry{}, nil); err == nil {
		t.Fatal("New() accepted a negative verification limit")
	}
}

func equalCounts(got, want map[string]uint64) bool {
	if len(got) != len(want) {
		return false
	}
	for key, count := range want {
		if got[key] != count {
			return false
		}
	}
	return true
}
