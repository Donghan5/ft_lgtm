package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"ft_lgtm/backend/internal/httpapi"
	"ft_lgtm/backend/internal/run"
)

// Export policy (observability.md §8, O6): batch processors and a periodic reader never block a response; a full
// queue drops. The OTLP endpoint comes from OTEL_EXPORTER_OTLP_ENDPOINT and the service name from OTEL_SERVICE_NAME.
const (
	telemetryScope = "ft_lgtm/backend"
	exportTimeout  = 10 * time.Second
	metricInterval = 10 * time.Second
	shutdownFlush  = 5 * time.Second
)

// telemetry owns the SDK providers. Only this package imports the SDK (rules/clean-architecture.md T3); the rest of
// the backend receives API interfaces (T4).
type telemetry struct {
	run      run.Telemetry
	http     httpapi.Telemetry
	logger   *slog.Logger
	shutdown []func(context.Context) error
	// abortExports cancels exports still in flight. The batch processors export with contexts of their own, so
	// without it a missing Collector keeps gRPC retries running for the whole export timeout after flush returns.
	abortExports context.CancelFunc
}

func startTelemetry(ctx context.Context) (*telemetry, error) {
	attributes, err := resource.New(ctx, resource.WithFromEnv(), resource.WithTelemetrySDK())
	if err != nil {
		return nil, fmt.Errorf("telemetry resource: %w", err)
	}
	spans, err := otlptracegrpc.New(ctx, otlptracegrpc.WithTimeout(exportTimeout))
	if err != nil {
		return nil, fmt.Errorf("trace exporter: %w", err)
	}
	metrics, err := otlpmetricgrpc.New(ctx, otlpmetricgrpc.WithTimeout(exportTimeout))
	if err != nil {
		return nil, errors.Join(fmt.Errorf("metric exporter: %w", err), spans.Shutdown(ctx))
	}
	logs, err := otlploggrpc.New(ctx, otlploggrpc.WithTimeout(exportTimeout))
	if err != nil {
		return nil, errors.Join(fmt.Errorf("log exporter: %w", err), spans.Shutdown(ctx), metrics.Shutdown(ctx))
	}
	exports, abortExports := context.WithCancel(context.Background())
	tracers := sdktrace.NewTracerProvider(sdktrace.WithResource(attributes),
		sdktrace.WithBatcher(abortableSpans{spans, exports}, sdktrace.WithExportTimeout(exportTimeout)))
	meters := sdkmetric.NewMeterProvider(sdkmetric.WithResource(attributes),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(abortableMetrics{metrics, exports},
			sdkmetric.WithInterval(metricInterval), sdkmetric.WithTimeout(exportTimeout))))
	loggers := sdklog.NewLoggerProvider(sdklog.WithResource(attributes),
		sdklog.WithProcessor(sdklog.NewBatchProcessor(abortableLogs{logs, exports},
			sdklog.WithExportTimeout(exportTimeout))))
	shutdown := []func(context.Context) error{tracers.Shutdown, meters.Shutdown, loggers.Shutdown}
	meter := meters.Meter(telemetryScope)
	cleanup, err := run.NewCleanupCounter(meter)
	if err != nil {
		return nil, errors.Join(err, flush(ctx, shutdown, abortExports))
	}
	tracer := tracers.Tracer(telemetryScope)
	return &telemetry{
		run:  run.Telemetry{Tracer: tracer, Meter: meter, CleanupFailures: cleanup},
		http: httpapi.Telemetry{Tracer: tracer, Meter: meter},
		logger: slog.New(slog.NewMultiHandler(slog.NewJSONHandler(os.Stderr, nil),
			otelslog.NewHandler(telemetryScope, otelslog.WithLoggerProvider(loggers)))),
		shutdown:     shutdown,
		abortExports: abortExports,
	}, nil
}

// flush exports what is queued, bounded so a missing Collector never holds the process (observability.md §8). It
// runs after a shutdown signal has cancelled ctx, so only the bound applies. When the bound passes, or flush returns,
// the exports still in flight are cancelled so the exporters can close their connections.
func flush(ctx context.Context, shutdown []func(context.Context) error, abortExports context.CancelFunc) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownFlush)
	defer cancel()
	context.AfterFunc(ctx, abortExports)
	// Concurrently, so a provider that uses up the bound does not leave the next one an expired context, with which
	// the log provider never stops its processor.
	errs := make([]error, len(shutdown))
	var wg sync.WaitGroup
	for i, stop := range shutdown {
		wg.Go(func() { errs[i] = stop(ctx) })
	}
	wg.Wait()
	return errors.Join(errs...)
}

func exportContext(ctx, exports context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(exports, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}

type abortableSpans struct {
	sdktrace.SpanExporter
	exports context.Context
}

func (e abortableSpans) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	ctx, done := exportContext(ctx, e.exports)
	defer done()
	return e.SpanExporter.ExportSpans(ctx, spans)
}

type abortableMetrics struct {
	sdkmetric.Exporter
	exports context.Context
}

func (e abortableMetrics) Export(ctx context.Context, metrics *metricdata.ResourceMetrics) error {
	ctx, done := exportContext(ctx, e.exports)
	defer done()
	return e.Exporter.Export(ctx, metrics)
}

type abortableLogs struct {
	sdklog.Exporter
	exports context.Context
}

func (e abortableLogs) Export(ctx context.Context, records []sdklog.Record) error {
	ctx, done := exportContext(ctx, e.exports)
	defer done()
	return e.Exporter.Export(ctx, records)
}
