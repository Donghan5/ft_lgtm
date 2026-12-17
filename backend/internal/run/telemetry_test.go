package run

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// observed is a pipeline with in-memory telemetry.
type observed struct {
	pipeline *Pipeline
	spans    *tracetest.InMemoryExporter
	metrics  *sdkmetric.ManualReader
	logs     *bytes.Buffer
}

func newObservedPipeline(t *testing.T, config Config, ports Ports) observed {
	t.Helper()
	spans := tracetest.NewInMemoryExporter()
	tracers := sdktrace.NewTracerProvider(sdktrace.WithSyncer(spans))
	reader := sdkmetric.NewManualReader()
	meters := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := meters.Meter("test")
	cleanup, err := NewCleanupCounter(meter)
	if err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	config.WorkspaceRoot = filepath.Join(t.TempDir(), "workspaces")
	config.Slots, config.SourceLimit = 1, 64
	if config.UploadTimeout == 0 {
		config.UploadTimeout = time.Minute
	}
	if config.ShortURLTimeout == 0 {
		config.ShortURLTimeout = time.Minute
	}
	if ports.ShortURLs == nil {
		ports.ShortURLs = &fakeStore{}
	}
	telemetry := Telemetry{Tracer: tracers.Tracer("test"), Meter: meter, CleanupFailures: cleanup}
	pipeline, err := New(config, ports, telemetry, slog.New(slog.NewJSONHandler(logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return observed{pipeline: pipeline, spans: spans, metrics: reader, logs: logs}
}

func cPorts(compiler Compiler, runtime Runtime, uploader Uploader) Ports {
	return Ports{Compilers: map[Language]Compiler{"c": compiler}, Runtime: runtime, Uploader: uploader}
}

// counts returns the sum of each counter by its single attribute value, keyed "name{value}".
func (o observed) counts(t *testing.T) map[string]int64 {
	t.Helper()
	var data metricdata.ResourceMetrics
	if err := o.metrics.Collect(t.Context(), &data); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int64{}
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				continue
			}
			for _, point := range sum.DataPoints {
				key := m.Name
				for _, kv := range point.Attributes.ToSlice() {
					key += "{" + kv.Value.String() + "}"
				}
				counts[key] += point.Value
			}
		}
	}
	return counts
}

// metricLabels returns every attribute of every recorded data point as "metric key=value".
func (o observed) metricLabels(t *testing.T) []string {
	t.Helper()
	var data metricdata.ResourceMetrics
	if err := o.metrics.Collect(t.Context(), &data); err != nil {
		t.Fatal(err)
	}
	var labels []string
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			for _, kv := range pointAttributes(t, m) {
				labels = append(labels, m.Name+" "+string(kv.Key)+"="+kv.Value.String())
			}
		}
	}
	return labels
}

func pointAttributes(t *testing.T, m metricdata.Metrics) []attribute.KeyValue {
	t.Helper()
	var attributes []attribute.KeyValue
	switch data := m.Data.(type) {
	case metricdata.Sum[int64]:
		for _, point := range data.DataPoints {
			attributes = append(attributes, point.Attributes.ToSlice()...)
		}
	case metricdata.Histogram[float64]:
		for _, point := range data.DataPoints {
			attributes = append(attributes, point.Attributes.ToSlice()...)
		}
	default:
		t.Fatalf("metric %s has the unchecked data type %T", m.Name, m.Data)
	}
	return attributes
}

func spanByName(spans tracetest.SpanStubs, name string) (tracetest.SpanStub, bool) {
	for _, span := range spans {
		if span.Name == name {
			return span, true
		}
	}
	return tracetest.SpanStub{}, false
}

func attributeOf(span tracetest.SpanStub, key string) (string, bool) {
	for _, kv := range span.Attributes {
		if string(kv.Key) == key {
			return kv.Value.String(), true
		}
	}
	return "", false
}

const taggedSource = "int main(void) { /* SECRET_SOURCE */ }"

func TestStageSpansPerOutcome(t *testing.T) {
	compileFails := fakeCompiler(func(context.Context, string, string) ([]byte, error) {
		return nil, &CompileError{Diagnostics: "main.c:1: SECRET_DIAGNOSTIC"}
	})
	tests := []struct {
		name      string
		ports     Ports
		wantSpans []string
		failing   string
	}{
		{"success", cPorts(compiles(helloModule()), executes(Execution{Stdout: []byte("SECRET_STDOUT")}, nil),
			uploads(testCID, nil)), []string{SpanCompilation, SpanExecution, SpanIPFSUpload, SpanShortURL}, ""},
		{"compile error", cPorts(compileFails, executes(Execution{}, nil), uploads(testCID, nil)),
			[]string{SpanCompilation}, SpanCompilation},
		{"runtime error", cPorts(compiles(helloModule()), executes(Execution{ExitCode: 2, Stderr: []byte("SECRET_STDERR")},
			nil), uploads(testCID, nil)), []string{SpanCompilation, SpanExecution}, SpanExecution},
		{"upload failure", cPorts(compiles(helloModule()), executes(Execution{}, nil), uploads("", errInjected)),
			[]string{SpanCompilation, SpanExecution, SpanIPFSUpload}, SpanIPFSUpload},
		{"short URL failure", Ports{Compilers: map[Language]Compiler{"c": compiles(helloModule())},
			Runtime: executes(Execution{}, nil), Uploader: uploads(testCID, nil), ShortURLs: &fakeStore{insert: fails}},
			[]string{SpanCompilation, SpanExecution, SpanIPFSUpload, SpanShortURL}, SpanShortURL},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			o := newObservedPipeline(t, Config{}, test.ports)
			if _, err := o.pipeline.Run(t.Context(), Request{Language: "c", Source: taggedSource}); err != nil {
				t.Fatal(err)
			}
			spans := o.spans.GetSpans()
			if len(spans) != len(test.wantSpans) {
				t.Fatalf("spans = %d, want %v", len(spans), test.wantSpans)
			}
			for _, name := range test.wantSpans {
				requireStageSpan(t, spans, name, name == test.failing)
			}
			upload, _ := spanByName(spans, SpanIPFSUpload)
			_, hasCID := attributeOf(upload, AttributeCID)
			if uploaded := test.failing == "" || test.failing == SpanShortURL; hasCID != uploaded {
				t.Errorf("ipfs.cid present = %v, want %v", hasCID, uploaded)
			}
		})
	}
}

func requireStageSpan(t *testing.T, spans tracetest.SpanStubs, name string, failing bool) {
	t.Helper()
	span, found := spanByName(spans, name)
	if !found {
		t.Fatalf("no %s span", name)
	}
	if hash, _ := attributeOf(span, AttributeSourceHash); hash != sourceHash(taggedSource) || len(hash) != 64 {
		t.Errorf("%s source.hash = %q", name, hash)
	}
	if language, _ := attributeOf(span, AttributeLanguage); language != "c" {
		t.Errorf("%s language = %q", name, language)
	}
	if (span.Status.Code == codes.Error) != failing {
		t.Errorf("%s status = %v, want error %v", name, span.Status.Code, failing)
	}
}

// TestTelemetryOmitsCodeAndOutput covers rules/security.md X5 for spans, stage logs and metric attributes.
func TestTelemetryOmitsCodeAndOutput(t *testing.T) {
	compileFails := fakeCompiler(func(context.Context, string, string) ([]byte, error) {
		return nil, &CompileError{Diagnostics: "SECRET_DIAGNOSTIC"}
	})
	for _, ports := range []Ports{
		cPorts(compiles(helloModule()), executes(Execution{Stdout: []byte("SECRET_STDOUT"),
			Stderr: []byte("SECRET_STDERR")}, nil), uploads(testCID, nil)),
		cPorts(compiles(helloModule()), executes(Execution{}, &RuntimeError{Limit: LimitOutput,
			Execution: Execution{Stdout: []byte("SECRET_STDOUT")}}), uploads(testCID, nil)),
		cPorts(compileFails, executes(Execution{}, nil), uploads(testCID, nil)),
	} {
		o := newObservedPipeline(t, Config{}, ports)
		if _, err := o.pipeline.Run(t.Context(), Request{Language: "c", Source: taggedSource}); err != nil {
			t.Fatal(err)
		}
		var recorded strings.Builder
		recorded.WriteString(o.logs.String())
		for _, span := range o.spans.GetSpans() {
			for _, kv := range span.Attributes {
				recorded.WriteString(kv.Value.String())
			}
			recorded.WriteString(span.Status.Description)
		}
		labels := o.metricLabels(t)
		if len(labels) == 0 {
			t.Fatal("no metric attributes recorded")
		}
		recorded.WriteString(strings.Join(labels, " "))
		if strings.Contains(recorded.String(), "SECRET") {
			t.Fatalf("telemetry records code or output: %s", recorded.String())
		}
		if !strings.Contains(o.logs.String(), `"source.hash":"`+sourceHash(taggedSource)) {
			t.Fatalf("stage logs lack source.hash: %s", o.logs.String())
		}
	}
}

func TestExecutionsAndRejectionsAreCountedOnce(t *testing.T) {
	o := newObservedPipeline(t, Config{}, cPorts(compiles(helloModule()), executes(Execution{}, nil), uploads(testCID, nil)))
	requests := []Request{
		{Language: "c", Source: "int main;"},
		{Language: "rust", Source: "fn main() {}"},
		{Language: "c", Source: strings.Repeat("x", 65)},
	}
	for _, request := range requests {
		if _, err := o.pipeline.Run(t.Context(), request); err != nil {
			t.Fatal(err)
		}
	}
	failing := newObservedPipeline(t, Config{}, cPorts(compiles(helloModule()), executes(Execution{}, errInjected),
		uploads(testCID, nil)))
	if _, err := failing.pipeline.Run(t.Context(), Request{Language: "c"}); err == nil {
		t.Fatal("want an internal error")
	}
	want := map[string]int64{
		"code_executions{c}{success}":                     1,
		"code_execution_rejections{unsupported_language}": 1,
		"code_execution_rejections{source_too_large}":     1,
		"ipfs_uploads{success}":                           1,
		"code_execution_slots_in_use":                     0,
	}
	requireCounts(t, o.counts(t), want)
	requireCounts(t, failing.counts(t), map[string]int64{"code_executions{c}{failure}": 1, "code_execution_slots_in_use": 0})
}

func TestBusyIsARejection(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	blocking := fakeCompiler(func(context.Context, string, string) ([]byte, error) {
		close(entered)
		<-release
		return helloModule(), nil
	})
	o := newObservedPipeline(t, Config{}, cPorts(blocking, executes(Execution{}, nil), uploads(testCID, nil)))
	done := make(chan error, 1)
	go func() {
		_, err := o.pipeline.Run(t.Context(), Request{Language: "c"})
		done <- err
	}()
	<-entered
	if result, err := o.pipeline.Run(t.Context(), Request{Language: "c"}); err != nil || result.Outcome != OutcomeBusy {
		t.Fatalf("Run() = %v, %v; want busy", result.Outcome, err)
	}
	requireCounts(t, o.counts(t), map[string]int64{"code_execution_rejections{busy}": 1, "code_execution_slots_in_use": 1})
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	requireCounts(t, o.counts(t), map[string]int64{"code_executions{c}{success}": 1, "code_execution_slots_in_use": 0})
}

func TestUploadResultsAreCounted(t *testing.T) {
	waits := fakeUploader(func(ctx context.Context, _ []File) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	})
	for uploader, want := range map[string]struct {
		port Uploader
		key  string
	}{
		"failure": {uploads("", errInjected), "ipfs_uploads{failure}"},
		"timeout": {waits, "ipfs_uploads{timeout}"},
	} {
		t.Run(uploader, func(t *testing.T) {
			o := newObservedPipeline(t, Config{UploadTimeout: 10 * time.Millisecond},
				cPorts(compiles(helloModule()), executes(Execution{}, nil), want.port))
			if _, err := o.pipeline.Run(t.Context(), Request{Language: "c"}); err != nil {
				t.Fatal(err)
			}
			requireCounts(t, o.counts(t), map[string]int64{want.key: 1, "code_executions{c}{success}": 1})
		})
	}
}

// TestEndedUploadKeepsTheExecutionSuccessful covers observability.md §2.2: what happens after a successful execution
// never changes how it is counted.
func TestEndedUploadKeepsTheExecutionSuccessful(t *testing.T) {
	waits := func(ctx context.Context) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}
	tests := map[string]struct {
		upload func(ctx context.Context, cancel context.CancelFunc) (string, error)
		limit  time.Duration
		result string
	}{
		"request cancelled": {func(ctx context.Context, cancel context.CancelFunc) (string, error) {
			cancel()
			return waits(ctx)
		}, time.Minute, "ipfs_uploads{failure}"},
		"request deadline": {func(ctx context.Context, _ context.CancelFunc) (string, error) {
			return waits(ctx)
		}, 20 * time.Millisecond, "ipfs_uploads{timeout}"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), test.limit)
			defer cancel()
			uploader := fakeUploader(func(upload context.Context, _ []File) (string, error) {
				return test.upload(upload, cancel)
			})
			o := newObservedPipeline(t, Config{}, cPorts(compiles(helloModule()), executes(Execution{}, nil), uploader))
			if result, err := o.pipeline.Run(ctx, Request{Language: "c"}); err == nil {
				t.Fatalf("Run() = %+v, nil; want an internal error", result)
			}
			requireCounts(t, o.counts(t), map[string]int64{"code_executions{c}{success}": 1, test.result: 1,
				"code_execution_slots_in_use": 0})
			if counted := o.counts(t)["code_executions{c}{failure}"]; counted != 0 {
				t.Errorf("code_executions{c}{failure} = %d, want 0", counted)
			}
		})
	}
}

// TestWorkspaceCleanupFailureIsCounted covers rules/clean-code.md R6: logged, counted, outcome unchanged.
func TestWorkspaceCleanupFailureIsCounted(t *testing.T) {
	var locked string
	var original os.FileMode
	compiler := fakeCompiler(func(_ context.Context, workspace string, _ string) ([]byte, error) {
		locked = filepath.Join(workspace, "locked")
		if err := os.Mkdir(locked, 0o700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(locked, "file"), nil, 0o600); err != nil {
			return nil, err
		}
		info, err := os.Stat(locked)
		if err != nil {
			return nil, err
		}
		original = info.Mode().Perm()
		return helloModule(), os.Chmod(locked, original&^0o200)
	})
	o := newObservedPipeline(t, Config{}, cPorts(compiler, executes(Execution{}, nil), uploads(testCID, nil)))
	t.Cleanup(func() {
		if err := os.Chmod(locked, original); err != nil {
			t.Error(err)
		}
	})
	result, err := o.pipeline.Run(t.Context(), Request{Language: "c"})
	if err != nil || result.Outcome != OutcomeSuccess {
		t.Fatalf("Run() = %v, %v; want success", result.Outcome, err)
	}
	requireCounts(t, o.counts(t), map[string]int64{"cleanup_failures{workspace}": 1})
	if !strings.Contains(o.logs.String(), "workspace cleanup failed") {
		t.Fatalf("cleanup failure not logged: %s", o.logs.String())
	}
}

func requireCounts(t *testing.T, got map[string]int64, want map[string]int64) {
	t.Helper()
	for key, value := range want {
		if got[key] != value {
			t.Errorf("%s = %d, want %d (all: %v)", key, got[key], value, got)
		}
	}
}

func TestSourceHashIsSHA256(t *testing.T) {
	const emptySHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	if got := sourceHash(""); got != emptySHA256 {
		t.Fatalf("sourceHash(\"\") = %s", got)
	}
}
