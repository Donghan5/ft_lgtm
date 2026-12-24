package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"ft_lgtm/backend/internal/run"
)

const (
	runPath       = "/api/run"
	jsonMediaType = "application/json"
	scopeName     = "ft_lgtm/backend/internal/httpapi"

	// SpanRun is the server span name, the HTTP convention {method} {route} (observability.md §3.1).
	SpanRun = "POST /api/run"

	attributeOutcome = "run.outcome"
	attributeStatus  = "status"
	otherLanguage    = "other"

	verdictSuccess  = "success"
	verdictFailure  = "failure"
	verdictRejected = "rejected"
)

// durationBuckets are the bounds of code_execution_request_duration in seconds (observability.md §2.1.1).
var durationBuckets = []float64{0.1, 0.25, 0.5, 1, 2, 3, 5, 7.5, 10, 15, 20, 30, 45}

// Telemetry holds the injected OTel API providers (rules/clean-architecture.md T4). A nil field means no telemetry.
type Telemetry struct {
	Tracer trace.Tracer
	Meter  metric.Meter
}

// Config holds the HTTP limits (application.md §3.3, §6.1) and the bases of share links: the IPFS gateway (§8.1) and
// the application itself for short URLs (§9.1).
type Config struct {
	BodyLimit      int64
	RequestTimeout time.Duration
	GatewayURL     string
	ApplicationURL string
}

type handler struct {
	config   Config
	pipeline *run.Pipeline
	logger   *slog.Logger
	tracer   trace.Tracer
	duration metric.Float64Histogram
}

type reply struct {
	status   int
	body     runResponse
	language string
}

// The field names of runRequest.
const (
	fieldLanguage = "language"
	fieldSource   = "source"
)

// runRequest is the POST /api/run body. Pointers tell a missing field from an empty one.
type runRequest struct {
	Language *string `json:"language"`
	Source   *string `json:"source"`
}

// NewHandler returns the API routes. Both recover from a panic inside their server span (rules/clean-code.md R8).
func NewHandler(config Config, pipeline *run.Pipeline, telemetry Telemetry, logger *slog.Logger) (http.Handler,
	error) {
	tracer, meter := telemetry.Tracer, telemetry.Meter
	if tracer == nil {
		tracer = tracenoop.NewTracerProvider().Tracer(scopeName)
	}
	if meter == nil {
		meter = metricnoop.NewMeterProvider().Meter(scopeName)
	}
	duration, err := meter.Float64Histogram("code_execution_request_duration", metric.WithUnit("s"),
		metric.WithDescription("Duration of POST /api/run, the root span"),
		metric.WithExplicitBucketBoundaries(durationBuckets...))
	if err != nil {
		return nil, fmt.Errorf("create request duration histogram: %w", err)
	}
	api := &handler{config: config, pipeline: pipeline, logger: logger, tracer: tracer, duration: duration}
	mux := http.NewServeMux()
	mux.HandleFunc(runPath, api.handleRun)
	return securityHeaders(api.shortURLsBefore(mux)), nil
}

// securityHeaders sets the headers of rules/security.md S6 on every response, unmatched routes included.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Content-Security-Policy", "default-src 'self'")
		header.Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

// handleRun owns the root span and the request duration (observability.md §2.1, §3). The span is created here
// rather than by otelhttp, so client.address and user_agent.original are never recorded (rules/security.md X6).
func (h *handler) handleRun(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	ctx, span := h.tracer.Start(r.Context(), SpanRun, trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(attribute.String("http.request.method", r.Method), attribute.String("http.route", runPath)))
	defer span.End()
	result := reply{status: http.StatusInternalServerError, body: internalErrorResponse(), language: otherLanguage}
	h.recovering(ctx, func() { result = h.serveRun(ctx, w, r) })
	if result.status == http.StatusMethodNotAllowed {
		w.Header().Set("Allow", http.MethodPost)
	}
	if result.body.Outcome == run.OutcomeInternalError.String() && span.SpanContext().HasTraceID() {
		result.body.Error.TraceID = span.SpanContext().TraceID().String()
	}
	verdict := verdictOf(result.body.Outcome)
	span.SetAttributes(attribute.String(attributeOutcome, result.body.Outcome),
		attribute.String(run.AttributeLanguage, result.language),
		attribute.Int("http.response.status_code", result.status))
	if result.status >= http.StatusInternalServerError {
		span.SetStatus(codes.Error, result.body.Outcome)
	}
	elapsed := time.Since(started)
	h.duration.Record(ctx, elapsed.Seconds(), metric.WithAttributes(
		attribute.String(run.AttributeLanguage, result.language), attribute.String(attributeStatus, verdict)))
	h.logger.LogAttrs(ctx, slog.LevelInfo, "request finished", slog.String("event", "request"),
		slog.String("outcome", result.body.Outcome), slog.String(run.AttributeLanguage, result.language),
		slog.Int64("duration_ms", elapsed.Milliseconds()), slog.Int("status_code", result.status))
	h.write(ctx, w, result.status, result.body)
}

// recovering is the single recover of the backend (rules/clean-code.md R8): after a panic, serve has not set its result
// and the caller's initial one, an internal error, stands. The panic value is not logged: it can quote the source or the
// guest output (rules/security.md X5).
func (h *handler) recovering(ctx context.Context, serve func()) {
	defer func() {
		if recovered := recover(); recovered != nil {
			h.logger.ErrorContext(ctx, "request panicked", slog.String("error_kind", "panic"))
		}
	}()
	serve()
}

func (h *handler) serveRun(ctx context.Context, w http.ResponseWriter, r *http.Request) reply {
	ctx, cancel := context.WithTimeout(ctx, h.config.RequestTimeout)
	defer cancel()
	rejected := func(status int, reason run.RejectionReason) reply {
		h.pipeline.CountRejection(ctx, reason)
		return reply{status: status, body: invalidRequestResponse(), language: otherLanguage}
	}
	if r.Method != http.MethodPost {
		return rejected(http.StatusMethodNotAllowed, run.ReasonInvalidRequest)
	}
	if !isJSON(r.Header.Get("Content-Type")) {
		return rejected(http.StatusUnsupportedMediaType, run.ReasonInvalidRequest)
	}
	request, status := decodeRunRequest(w, r, h.config.BodyLimit)
	if status == http.StatusRequestEntityTooLarge {
		return rejected(status, run.ReasonSourceTooLarge)
	}
	if status != http.StatusOK {
		return rejected(status, run.ReasonInvalidRequest)
	}
	language := otherLanguage
	if h.pipeline.Supports(request.Language) {
		language = string(request.Language)
	}
	result, err := h.pipeline.Run(ctx, request)
	if err != nil {
		h.logger.ErrorContext(ctx, "run failed", slog.String("error_kind", run.ErrorKind(err)),
			slog.String("error", err.Error()))
		return reply{status: http.StatusInternalServerError, body: internalErrorResponse(), language: language}
	}
	status, response := h.config.responseFor(result)
	return reply{status: status, body: response, language: language}
}

// verdictOf is the status label of the request duration (observability.md §2.1).
func verdictOf(outcome string) string {
	switch outcome {
	case run.OutcomeSuccess.String(), run.OutcomePartialSuccess.String():
		return verdictSuccess
	case run.OutcomeInvalidRequest.String(), run.OutcomeBusy.String():
		return verdictRejected
	}
	return verdictFailure
}

func isJSON(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	return err == nil && mediaType == jsonMediaType
}

// decodeRunRequest validates the form of the body (rules/clean-architecture.md §4) and returns http.StatusOK, or the
// status of the invalid request: 413 above the body cap, otherwise 400.
func decodeRunRequest(w http.ResponseWriter, r *http.Request, limit int64) (run.Request, int) {
	content, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return run.Request{}, http.StatusRequestEntityTooLarge
	}
	if err != nil {
		return run.Request{}, http.StatusBadRequest
	}
	body, err := parseRunRequest(content)
	if err != nil || body.Language == nil || body.Source == nil {
		return run.Request{}, http.StatusBadRequest
	}
	return run.Request{Language: run.Language(*body.Language), Source: *body.Source}, http.StatusOK
}

// parseRunRequest compares the field names itself: encoding/json also accepts them in another case.
func parseRunRequest(content []byte) (runRequest, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(content, &fields); err != nil {
		return runRequest{}, err
	}
	for name := range fields {
		if name != fieldLanguage && name != fieldSource {
			return runRequest{}, errUnknownField
		}
	}
	var body runRequest
	err := json.Unmarshal(content, &body)
	return body, err
}

var errUnknownField = errors.New("unknown field")

func (h *handler) write(ctx context.Context, w http.ResponseWriter, status int, response runResponse) {
	header := w.Header()
	header.Set("Content-Type", jsonMediaType)
	if status == http.StatusServiceUnavailable {
		header.Set("Retry-After", retryAfterSeconds)
	}
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(response); err != nil {
		h.logger.WarnContext(ctx, "response not delivered", slog.String("error", err.Error()))
	}
}
