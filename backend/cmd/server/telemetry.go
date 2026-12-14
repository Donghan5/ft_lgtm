package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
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
	tracers := sdktrace.NewTracerProvider(sdktrace.WithResource(attributes),
		sdktrace.WithBatcher(spans, sdktrace.WithExportTimeout(exportTimeout)))
	meters := sdkmetric.NewMeterProvider(sdkmetric.WithResource(attributes),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metrics,
			sdkmetric.WithInterval(metricInterval), sdkmetric.WithTimeout(exportTimeout))))
	loggers := sdklog.NewLoggerProvider(sdklog.WithResource(attributes),
		sdklog.WithProcessor(sdklog.NewBatchProcessor(logs, sdklog.WithExportTimeout(exportTimeout))))
	shutdown := []func(context.Context) error{tracers.Shutdown, meters.Shutdown, loggers.Shutdown}
	meter := meters.Meter(telemetryScope)
	cleanup, err := run.NewCleanupCounter(meter)
	if err != nil {
		return nil, errors.Join(err, flush(ctx, shutdown))
	}
	tracer := tracers.Tracer(telemetryScope)
	return &telemetry{
		run:  run.Telemetry{Tracer: tracer, Meter: meter, CleanupFailures: cleanup},
		http: httpapi.Telemetry{Tracer: tracer, Meter: meter},
		logger: slog.New(slog.NewMultiHandler(slog.NewJSONHandler(os.Stderr, nil),
			otelslog.NewHandler(telemetryScope, otelslog.WithLoggerProvider(loggers)))),
		shutdown: shutdown,
	}, nil
}

// flush exports what is queued, bounded so a missing Collector never holds the process (observability.md §8). It
// runs after a shutdown signal has cancelled ctx, so only the bound applies.
func flush(ctx context.Context, shutdown []func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownFlush)
	defer cancel()
	var err error
	for _, stop := range shutdown {
		err = errors.Join(err, stop(ctx))
	}
	return err
}
