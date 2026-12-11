package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

const shutdownLimit = 10 * time.Second

type server struct {
	tracer   trace.Tracer
	duration metric.Float64Histogram
	logger   *slog.Logger
}

func (s *server) run(w http.ResponseWriter, r *http.Request) {
	began := time.Now()
	ctx, root := s.tracer.Start(r.Context(), "POST /api/run", trace.WithSpanKind(trace.SpanKindServer))
	defer root.End()

	executionMillis, err := strconv.Atoi(r.URL.Query().Get("ms"))
	if err != nil || executionMillis < 0 || executionMillis > 5000 {
		http.Error(w, "ms must be 0 to 5000", http.StatusBadRequest)
		return
	}
	failing := r.URL.Query().Get("fail") == "1"

	s.step(ctx, "compilation", 20*time.Millisecond, nil)
	status := "success"
	var executionErr error
	if failing {
		status = "failure"
		executionErr = errors.New("guest trapped")
	}
	s.step(ctx, "execution", time.Duration(executionMillis)*time.Millisecond, executionErr)
	if failing {
		root.SetStatus(codes.Error, "execution failed")
	} else {
		s.step(ctx, "ipfs upload", 10*time.Millisecond, nil)
	}

	s.duration.Record(ctx, time.Since(began).Seconds(),
		metric.WithAttributes(attribute.String("language", "c"), attribute.String("status", status)))
	fmt.Fprintln(w, root.SpanContext().TraceID())
}

func (s *server) step(ctx context.Context, name string, length time.Duration, failure error) {
	ctx, span := s.tracer.Start(ctx, name)
	defer span.End()
	time.Sleep(length)
	if failure != nil {
		span.SetStatus(codes.Error, failure.Error())
		s.logger.ErrorContext(ctx, name+" failed", "reason", failure.Error())
		return
	}
	s.logger.InfoContext(ctx, name+" finished")
}

func serve(ctx context.Context) (err error) {
	telemetry, err := startTelemetry(ctx)
	if err != nil {
		return fmt.Errorf("start telemetry: %w", err)
	}
	defer func() {
		flush, cancel := context.WithTimeout(context.Background(), shutdownLimit)
		defer cancel()
		err = errors.Join(err, telemetry.shutdown(flush))
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/run", telemetry.server.run)
	listener := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	stopped := make(chan error, 1)
	go func() { stopped <- listener.ListenAndServe() }()

	select {
	case err := <-stopped:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
	}
	drain, cancel := context.WithTimeout(context.Background(), shutdownLimit)
	defer cancel()
	return listener.Shutdown(drain)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := serve(ctx); err != nil {
		log.Fatal(err)
	}
}
