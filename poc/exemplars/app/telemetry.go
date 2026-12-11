package main

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/metric"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

const (
	scope          = "exemplars"
	metricInterval = 5 * time.Second
)

type telemetry struct {
	server  *server
	closers []func(context.Context) error
}

func (t *telemetry) shutdown(ctx context.Context) error {
	var err error
	for _, closer := range t.closers {
		err = errors.Join(err, closer(ctx))
	}
	return err
}

func startTelemetry(ctx context.Context) (*telemetry, error) {
	attributes, err := resource.New(ctx, resource.WithFromEnv(), resource.WithTelemetrySDK())
	if err != nil {
		return nil, err
	}
	spans, err := otlptracegrpc.New(ctx)
	if err != nil {
		return nil, err
	}
	metrics, err := otlpmetricgrpc.New(ctx)
	if err != nil {
		return nil, err
	}
	logs, err := otlploggrpc.New(ctx)
	if err != nil {
		return nil, err
	}
	tracers := sdktrace.NewTracerProvider(sdktrace.WithBatcher(spans), sdktrace.WithResource(attributes))
	meters := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metrics, sdkmetric.WithInterval(metricInterval))),
		sdkmetric.WithResource(attributes))
	loggers := sdklog.NewLoggerProvider(
		sdklog.WithProcessor(sdklog.NewBatchProcessor(logs)), sdklog.WithResource(attributes))

	duration, err := meters.Meter(scope).Float64Histogram("run_request_duration",
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(0.05, 0.1, 0.25, 0.5, 1, 2, 5))
	if err != nil {
		return nil, err
	}
	return &telemetry{
		server: &server{
			tracer:   tracers.Tracer(scope),
			duration: duration,
			logger:   slog.New(otelslog.NewHandler(scope, otelslog.WithLoggerProvider(loggers))),
		},
		closers: []func(context.Context) error{tracers.Shutdown, meters.Shutdown, loggers.Shutdown},
	}, nil
}
