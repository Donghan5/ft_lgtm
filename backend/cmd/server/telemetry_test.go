package main

import (
	"context"
	"log/slog"
	"net"
	"testing"
	"time"
)

// unreachableEndpoint returns an OTLP endpoint that refuses connections: a port that was just released.
func unreachableEndpoint(t *testing.T) string {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return "http://" + address
}

// TestTelemetryWithoutACollector covers observability.md §8 (O6): start does not wait for the Collector, recording
// never blocks, and the shutdown flush is bounded.
func TestTelemetryWithoutACollector(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", unreachableEndpoint(t))
	t.Setenv("OTEL_SERVICE_NAME", "backend-test")
	started := time.Now()
	telemetry, err := startTelemetry(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ctx, span := telemetry.run.Tracer.Start(context.Background(), "test")
	telemetry.logger.InfoContext(ctx, "record", slog.String("event", "test"))
	span.End()
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("start and record took %v", elapsed)
	}
	flushStarted := time.Now()
	if err := flush(t.Context(), telemetry.shutdown, telemetry.abortExports); err != nil {
		t.Logf("flush without a Collector: %v", err)
	}
	if elapsed := time.Since(flushStarted); elapsed > shutdownFlush+time.Second {
		t.Fatalf("flush took %v, bound %v", elapsed, shutdownFlush)
	}
}
