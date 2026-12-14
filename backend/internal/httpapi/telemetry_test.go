package httpapi

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"ft_lgtm/backend/internal/run"
)

type observedHandler struct {
	handler http.Handler
	spans   *tracetest.InMemoryExporter
	metrics *sdkmetric.ManualReader
	logs    *bytes.Buffer
}

func newObservedHandler(t *testing.T, compiler fakeCompiler, runtime fakeRuntime) observedHandler {
	t.Helper()
	spans := tracetest.NewInMemoryExporter()
	tracer := sdktrace.NewTracerProvider(sdktrace.WithSyncer(spans)).Tracer("test")
	reader := sdkmetric.NewManualReader()
	meter := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)).Meter("test")
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	config := run.Config{SourceLimit: 64, Slots: 1, UploadTimeout: time.Minute,
		WorkspaceRoot: filepath.Join(t.TempDir(), "workspaces")}
	ports := run.Ports{Compilers: map[run.Language]run.Compiler{"c": compiler}, Runtime: runtime,
		Uploader: fakeUploader(uploads)}
	pipeline, err := run.New(config, ports, run.Telemetry{Tracer: tracer, Meter: meter}, logger)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewHandler(Config{BodyLimit: 512, RequestTimeout: time.Minute, GatewayURL: "http://ipfs.lgtm.local"},
		pipeline, Telemetry{Tracer: tracer, Meter: meter}, logger)
	if err != nil {
		t.Fatal(err)
	}
	return observedHandler{handler: handler, spans: spans, metrics: reader, logs: logs}
}

func (o observedHandler) rootSpan(t *testing.T) tracetest.SpanStub {
	t.Helper()
	for _, span := range o.spans.GetSpans() {
		if span.Name == SpanRun {
			return span
		}
	}
	t.Fatalf("no %s span", SpanRun)
	return tracetest.SpanStub{}
}

func spanAttribute(span tracetest.SpanStub, key string) (string, bool) {
	for _, kv := range span.Attributes {
		if string(kv.Key) == key {
			return kv.Value.String(), true
		}
	}
	return "", false
}

// durations returns the request duration histogram counts by "language,status".
func (o observedHandler) durations(t *testing.T) map[string]uint64 {
	t.Helper()
	var data metricdata.ResourceMetrics
	if err := o.metrics.Collect(t.Context(), &data); err != nil {
		t.Fatal(err)
	}
	counts := map[string]uint64{}
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			histogram, ok := m.Data.(metricdata.Histogram[float64])
			if !ok || m.Name != "code_execution_request_duration" || m.Unit != "s" {
				continue
			}
			for _, point := range histogram.DataPoints {
				language, _ := point.Attributes.Value(run.AttributeLanguage)
				status, _ := point.Attributes.Value(attributeStatus)
				counts[language.String()+","+status.String()] += point.Count
			}
		}
	}
	return counts
}

func TestRootSpanPerOutcome(t *testing.T) {
	failsInternally := fakeCompiler(func(context.Context, string, string) ([]byte, error) {
		return nil, errors.New("injected")
	})
	compileFails := fakeCompiler(func(context.Context, string, string) ([]byte, error) {
		return nil, &run.CompileError{Diagnostics: "x"}
	})
	tests := []struct {
		name     string
		compiler fakeCompiler
		body     string
		outcome  string
		language string
		verdict  string
		error    bool
	}{
		{"success", compiles, `{"language":"c","source":""}`, "success", "c", verdictSuccess, false},
		{"compile error", compileFails, `{"language":"c","source":""}`, "compile_error", "c", verdictFailure, false},
		{"unsupported language", compiles, `{"language":"cobol","source":""}`, "invalid_request", otherLanguage,
			verdictRejected, false},
		{"malformed", compiles, `{`, "invalid_request", otherLanguage, verdictRejected, false},
		{"internal error", failsInternally, `{"language":"c","source":""}`, "internal_error", "c", verdictFailure, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			o := newObservedHandler(t, test.compiler, executes(run.Execution{}, nil))
			post(t, o.handler, jsonMediaType, test.body)
			root := o.rootSpan(t)
			outcome, _ := spanAttribute(root, attributeOutcome)
			language, _ := spanAttribute(root, run.AttributeLanguage)
			if root.SpanKind != trace.SpanKindServer || outcome != test.outcome || language != test.language {
				t.Fatalf("root span kind %v, outcome %q, language %q", root.SpanKind, outcome, language)
			}
			if (root.Status.Code == codes.Error) != test.error {
				t.Fatalf("root status %v, want error %v", root.Status.Code, test.error)
			}
			if got := o.durations(t)[test.language+","+test.verdict]; got != 1 {
				t.Fatalf("duration count for %s,%s = %d (all: %v)", test.language, test.verdict, got, o.durations(t))
			}
		})
	}
}

// TestRootSpanOmitsClientDetails covers rules/security.md X6.
func TestRootSpanOmitsClientDetails(t *testing.T) {
	o := newObservedHandler(t, compiles, executes(run.Execution{}, nil))
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, runPath,
		strings.NewReader(`{"language":"c","source":""}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", jsonMediaType)
	request.Header.Set("User-Agent", "SECRET_AGENT")
	request.RemoteAddr = "203.0.113.7:4000"
	o.handler.ServeHTTP(httptest.NewRecorder(), request)
	recorded := o.logs.String()
	for _, span := range o.spans.GetSpans() {
		for _, kv := range span.Attributes {
			recorded += string(kv.Key) + "=" + kv.Value.String() + " "
		}
	}
	for _, forbidden := range []string{"SECRET_AGENT", "203.0.113.7", "client.address", "user_agent.original"} {
		if strings.Contains(recorded, forbidden) {
			t.Fatalf("telemetry records %q: %s", forbidden, recorded)
		}
	}
}

func TestInternalErrorCarriesTheTraceID(t *testing.T) {
	for name, compiler := range map[string]fakeCompiler{
		"error": func(context.Context, string, string) ([]byte, error) { return nil, errors.New("injected") },
		"panic": func(context.Context, string, string) ([]byte, error) { panic("injected") },
	} {
		t.Run(name, func(t *testing.T) {
			o := newObservedHandler(t, compiler, executes(run.Execution{}, nil))
			recorder := post(t, o.handler, jsonMediaType, `{"language":"c","source":""}`)
			traceID := decodeBody(t, recorder)["error"].(map[string]any)["trace_id"]
			if want := o.rootSpan(t).SpanContext.TraceID().String(); traceID != want {
				t.Fatalf("trace_id = %v, want %s", traceID, want)
			}
		})
	}
}

func TestTraceIDOnlyOnInternalErrors(t *testing.T) {
	o := newObservedHandler(t, compiles, executes(run.Execution{}, nil))
	recorder := post(t, o.handler, jsonMediaType, `{`)
	if strings.Contains(recorder.Body.String(), "trace_id") {
		t.Fatalf("invalid request body carries a trace ID: %s", recorder.Body)
	}
}

func TestFormRejectionsAreCounted(t *testing.T) {
	o := newObservedHandler(t, compiles, executes(run.Execution{}, nil))
	post(t, o.handler, jsonMediaType, `{`)
	post(t, o.handler, "text/plain", `{}`)
	post(t, o.handler, jsonMediaType, `{"language":"c","source":"`+strings.Repeat("x", 600)+`"}`)
	var data metricdata.ResourceMetrics
	if err := o.metrics.Collect(t.Context(), &data); err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			if sum, ok := m.Data.(metricdata.Sum[int64]); ok && m.Name == "code_execution_rejections" {
				for _, point := range sum.DataPoints {
					reason, _ := point.Attributes.Value("reason")
					got[reason.String()] += point.Value
				}
			}
		}
	}
	if got["invalid_request"] != 2 || got["source_too_large"] != 1 {
		t.Fatalf("rejections = %v, want invalid_request 2, source_too_large 1", got)
	}
}

func TestRequestEndsWithALogRecord(t *testing.T) {
	o := newObservedHandler(t, compiles, executes(run.Execution{}, nil))
	post(t, o.handler, jsonMediaType, `{"language":"c","source":""}`)
	if !strings.Contains(o.logs.String(), `"event":"request"`) || !strings.Contains(o.logs.String(), `"outcome":"success"`) {
		t.Fatalf("no request record: %s", o.logs.String())
	}
}

// TestPanicValueIsNotLogged covers rules/security.md X5: a panic can quote the source.
func TestPanicValueIsNotLogged(t *testing.T) {
	quoting := fakeCompiler(func(_ context.Context, _ string, source string) ([]byte, error) { panic(source) })
	o := newObservedHandler(t, quoting, executes(run.Execution{}, nil))
	post(t, o.handler, jsonMediaType, `{"language":"c","source":"SECRET_SOURCE"}`)
	if strings.Contains(o.logs.String(), "SECRET_SOURCE") || !strings.Contains(o.logs.String(), "request panicked") {
		t.Fatalf("logs: %s", o.logs.String())
	}
	for _, span := range o.spans.GetSpans() {
		for _, event := range span.Events {
			for _, attribute := range event.Attributes {
				if strings.Contains(attribute.Value.String(), "SECRET_SOURCE") {
					t.Fatalf("source leaked into %s event %s: %v", span.Name, event.Name, attribute)
				}
			}
		}
	}
}

// TestStageSpanEndsOnPanic: the compilation span is exported although the compiler panics; the recover is here (R8).
func TestStageSpanEndsOnPanic(t *testing.T) {
	panicking := fakeCompiler(func(context.Context, string, string) ([]byte, error) { panic("injected") })
	o := newObservedHandler(t, panicking, executes(run.Execution{}, nil))
	post(t, o.handler, jsonMediaType, `{"language":"c","source":""}`)
	for _, span := range o.spans.GetSpans() {
		if span.Name == run.SpanCompilation {
			return
		}
	}
	t.Fatal("compilation span not ended after a panic")
}
