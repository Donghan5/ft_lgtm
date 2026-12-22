package run

import (
	"errors"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func runProfiled(t *testing.T, profile *Profile, runErr error) (observed, Result, tracetest.SpanStub) {
	t.Helper()
	runtimeErr, isRuntimeErr := errors.AsType[*RuntimeError](runErr)
	if isRuntimeErr {
		runtimeErr.Execution.Profile = profile
	}
	o := newObservedPipeline(t, Config{}, cPorts(compiles(helloModule()), executes(Execution{Profile: profile}, runErr),
		uploads(testCID, nil)))
	result, err := o.pipeline.Run(t.Context(), Request{Language: "c", Source: taggedSource})
	if err != nil {
		t.Fatal(err)
	}
	span, found := spanByName(o.spans.GetSpans(), SpanExecution)
	if !found {
		t.Fatal("no execution span")
	}
	return o, result, span
}

func profileAttributes(span tracetest.SpanStub) map[string]string {
	attributes := map[string]string{}
	for _, kv := range span.Attributes {
		if name, isProfile := strings.CutPrefix(string(kv.Key), "profile."); isProfile {
			attributes[name] = kv.Value.String()
		}
	}
	return attributes
}

func requireAttributes(t *testing.T, got, want map[string]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("got %v, want %v", got, want)
	}
	for name, value := range want {
		if got[name] != value {
			t.Errorf("profile.%s = %q, want %q", name, got[name], value)
		}
	}
}

func TestProfileIsOnTheExecutionSpan(t *testing.T) {
	profile := &Profile{
		CPUTime: 1500 * time.Microsecond, Samples: 3, InitialMemoryBytes: 100, PeakMemoryBytes: 250,
		HotFunctions: []HotFunction{{Name: "fill", Share: 2.0 / 3}, {Name: "main", Share: 1.0 / 3}},
		HotPaths:     []HotPath{{Functions: []string{"main", "fill"}, Share: 2.0 / 3}, {Functions: []string{"main"}, Share: 1.0 / 3}},
		Allocations:  &Allocations{Count: 5, RequestedBytes: 40},
	}
	want := map[string]string{"status": "complete", "cpu_time_us": "1500", "samples": "3", "hot_functions": "fill 67%, main 33%",
		"hot_paths":            "main → fill 67%; main 33%",
		"memory.initial_bytes": "100", "memory.peak_bytes": "250", "memory.grown_bytes": "150",
		"allocations.count": "5", "allocations.requested_bytes": "40"}
	for name, runErr := range map[string]error{"success": nil, "time limit": &RuntimeError{Limit: LimitTime}} {
		t.Run(name, func(t *testing.T) {
			_, _, span := runProfiled(t, profile, runErr)
			requireAttributes(t, profileAttributes(span), want)
		})
	}
}

func TestProfileWithoutSamplesOrCountersOmitsThem(t *testing.T) {
	_, _, span := runProfiled(t, &Profile{Truncated: true}, nil)
	requireAttributes(t, profileAttributes(span), map[string]string{"status": "truncated", "cpu_time_us": "0", "samples": "0",
		"memory.initial_bytes": "0", "memory.peak_bytes": "0", "memory.grown_bytes": "0"})
}

func TestNoProfileLeavesNoAttribute(t *testing.T) {
	_, _, span := runProfiled(t, nil, nil)
	requireAttributes(t, profileAttributes(span), map[string]string{})
}

// TestLostProfileChangesNothingElse covers application.md §10: a warning log and a status attribute, no other effect.
func TestLostProfileChangesNothingElse(t *testing.T) {
	o, result, span := runProfiled(t, &Profile{Err: errors.New("pipe broke")}, nil)
	requireAttributes(t, profileAttributes(span), map[string]string{"status": "unavailable"})
	if result.Outcome != OutcomeSuccess || result.CID != testCID || span.Status.Code == codes.Error {
		t.Fatalf("outcome %v, CID %q, span status %v; a lost profile changed the run", result.Outcome, result.CID, span.Status)
	}
	if !strings.Contains(o.logs.String(), `"level":"WARN","msg":"profile unavailable","error":"pipe broke"`) {
		t.Fatalf("no warning in the log: %s", o.logs.String())
	}
	requireCounts(t, o.counts(t), map[string]int64{"code_executions{c}{success}": 1})
}
