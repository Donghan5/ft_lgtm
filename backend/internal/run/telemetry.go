package run

import (
	"context"
	"errors"
	"fmt"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
)

// Span, metric and attribute names (observability.md §2.1.1, §3.1, §3.2).
const (
	scopeName = "ft_lgtm/backend/internal/run"

	SpanCompilation = "compilation"
	SpanExecution   = "execution"
	SpanIPFSUpload  = "ipfs.upload"
	SpanShortURL    = "short_url.generation"

	AttributeSourceHash = "source.hash"
	AttributeLanguage   = "language"
	AttributeCID        = "ipfs.cid"
	AttributeShortID    = "short_url.id"

	attributeStatus     = "status"
	attributeReason     = "reason"
	attributeResult     = "result"
	attributeCollisions = "short_url.collisions"
)

// RejectionReason is the bounded reason of a request rejected before execution (observability.md §2.1).
type RejectionReason string

const (
	ReasonInvalidRequest      RejectionReason = "invalid_request"
	ReasonUnsupportedLanguage RejectionReason = "unsupported_language"
	ReasonSourceTooLarge      RejectionReason = "source_too_large"
	ReasonBusy                RejectionReason = "busy"
)

// CleanupResource names what a counted cleanup failure left behind (rules/clean-code.md R6).
type CleanupResource string

const (
	CleanupWorkspace    CleanupResource = "workspace"
	CleanupKuboResponse CleanupResource = "kubo_response"
	// CleanupVerificationResponse is a verification peer response that failed to close.
	CleanupVerificationResponse CleanupResource = "verification_response"
	CleanupShortURLStore        CleanupResource = "short_url_store"
	CleanupProfilePipe          CleanupResource = "profile_pipe"
)

const (
	uploadSuccess = "success"
	uploadFailure = "failure"
	uploadTimeout = "timeout"

	generationSuccess   = "success"
	generationCollision = "collision"
	generationTimeout   = "timeout"
	generationError     = "error"

	executionSuccess = "success"
	executionFailure = "failure"
)

// Telemetry holds the injected OTel API providers (rules/clean-architecture.md T4). A nil or zero field means no
// telemetry.
type Telemetry struct {
	Tracer          trace.Tracer
	Meter           metric.Meter
	CleanupFailures CleanupCounter
}

// CleanupCounter counts cleanup failures (rules/clean-code.md R6). cmd/server creates one and gives it to the pipeline
// and, as a callback, to the adapters. The zero value counts nothing.
type CleanupCounter struct {
	counter metric.Int64Counter
}

// NewCleanupCounter creates the cleanup_failures counter (observability.md §2.1).
func NewCleanupCounter(meter metric.Meter) (CleanupCounter, error) {
	counter, err := meter.Int64Counter("cleanup_failures", metric.WithUnit("{failure}"),
		metric.WithDescription("Cleanup failures that were logged and left the outcome unchanged"))
	if err != nil {
		return CleanupCounter{}, fmt.Errorf("create cleanup counter: %w", err)
	}
	return CleanupCounter{counter: counter}, nil
}

// Count records one cleanup failure of a resource.
func (c CleanupCounter) Count(ctx context.Context, resource CleanupResource) {
	if c.counter == nil {
		return
	}
	c.counter.Add(ctx, 1, metric.WithAttributes(attribute.String(attributeReason, string(resource))))
}

type instruments struct {
	tracer          trace.Tracer
	executions      metric.Int64Counter
	rejections      metric.Int64Counter
	slotsInUse      metric.Int64UpDownCounter
	uploads         metric.Int64Counter
	shortURLs       metric.Int64Counter
	resolutions     metric.Int64Counter
	discoveries     metric.Float64Histogram
	cleanupFailures CleanupCounter
}

func newInstruments(telemetry Telemetry) (instruments, error) {
	tracer, meter := telemetry.Tracer, telemetry.Meter
	if tracer == nil {
		tracer = tracenoop.NewTracerProvider().Tracer(scopeName)
	}
	if meter == nil {
		meter = metricnoop.NewMeterProvider().Meter(scopeName)
	}
	executions, executionsErr := meter.Int64Counter("code_executions", metric.WithUnit("{execution}"),
		metric.WithDescription("Admitted executions that reached a terminal outcome"))
	rejections, rejectionsErr := meter.Int64Counter("code_execution_rejections", metric.WithUnit("{request}"),
		metric.WithDescription("Requests rejected before execution"))
	slots, slotsErr := meter.Int64UpDownCounter("code_execution_slots_in_use", metric.WithUnit("{slot}"),
		metric.WithDescription("Execution slots held"))
	uploads, uploadsErr := meter.Int64Counter("ipfs_uploads", metric.WithUnit("{upload}"),
		metric.WithDescription("IPFS uploads of successful runs"))
	shortURLs, shortURLsErr := meter.Int64Counter("short_url_generations", metric.WithUnit("{generation}"),
		metric.WithDescription("Short URL generations for uploaded runs"))
	resolutions, resolutionsErr := meter.Int64Counter("short_url_resolutions", metric.WithUnit("{resolution}"),
		metric.WithDescription("Resolutions of GET /s/<short_id>"))
	discoveries, discoveriesErr := meter.Float64Histogram("ipfs_provider_discovery_duration", metric.WithUnit("s"),
		metric.WithDescription("Public provider discovery latency of uploaded runs, by result"),
		metric.WithExplicitBucketBoundaries(verificationBuckets...))
	if err := errors.Join(executionsErr, rejectionsErr, slotsErr, uploadsErr, shortURLsErr, resolutionsErr,
		discoveriesErr); err != nil {
		return instruments{}, fmt.Errorf("create instruments: %w", err)
	}
	return instruments{
		tracer:          tracer,
		executions:      executions,
		rejections:      rejections,
		slotsInUse:      slots,
		uploads:         uploads,
		shortURLs:       shortURLs,
		resolutions:     resolutions,
		discoveries:     discoveries,
		cleanupFailures: telemetry.CleanupFailures,
	}, nil
}

// CountRejection records a request rejected before execution; httpapi calls it for form rejections
// (rules/clean-architecture.md §4).
func (p *Pipeline) CountRejection(ctx context.Context, reason RejectionReason) {
	p.metrics.rejections.Add(ctx, 1, metric.WithAttributes(attribute.String(attributeReason, string(reason))))
}

func rejectionReason(err error) RejectionReason {
	switch {
	case errors.Is(err, ErrUnsupportedLanguage):
		return ReasonUnsupportedLanguage
	case errors.Is(err, ErrSourceTooLarge):
		return ReasonSourceTooLarge
	}
	return ReasonInvalidRequest
}

func (p *Pipeline) countExecution(ctx context.Context, language Language, status string) {
	p.metrics.executions.Add(ctx, 1, metric.WithAttributes(
		attribute.String(AttributeLanguage, string(language)), attribute.String(attributeStatus, status)))
}

func uploadResult(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return uploadTimeout
	case err != nil:
		return uploadFailure
	}
	return uploadSuccess
}

func (p *Pipeline) countUpload(ctx context.Context, result string) {
	p.metrics.uploads.Add(ctx, 1, metric.WithAttributes(attribute.String(attributeResult, result)))
}

func (p *Pipeline) countShortURL(ctx context.Context, result string) {
	p.metrics.shortURLs.Add(ctx, 1, metric.WithAttributes(attribute.String(attributeResult, result)))
}

func (p *Pipeline) countResolution(ctx context.Context, result ResolutionResult) {
	p.metrics.resolutions.Add(ctx, 1, metric.WithAttributes(attribute.String(attributeResult, string(result))))
}
