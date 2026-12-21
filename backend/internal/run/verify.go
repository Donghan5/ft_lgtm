package run

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

// Verifier reports when the verification peer finds the IPFS node as a provider of a CID through public routing
// (application.md §8.2). It is synchronous (rules/clean-architecture.md P4): it returns nil once the node is found, or
// the cause, wrapping the context error when ctx ends first.
type Verifier interface {
	Discover(ctx context.Context, cid string) error
}

const (
	SpanVerification      = "ipfs.verification"
	SpanProviderDiscovery = "ipfs.provider_discovery"

	verificationSuccess = "success"
	verificationTimeout = "timeout"
	verificationError   = "error"
	verificationSkipped = "skipped"
)

// verificationBuckets cover the 180 s bound; the PoC saw 1–12 s on a running peer and up to 103 s after a start.
var verificationBuckets = []float64{0.5, 1, 2, 5, 10, 20, 30, 60, 90, 120, 180}

// startVerification starts the bounded background verification of an uploaded CID (application.md §8.2; DEC-06: at
// most VerificationLimit at once, never queued). ctx is the upload span's context: the verification trace links to it
// and outlives the request. It never changes the run's result.
func (p *Pipeline) startVerification(ctx context.Context, cid string) {
	if p.verifier == nil {
		return
	}
	link := trace.LinkFromContext(ctx, attribute.String(AttributeCID, cid))
	select {
	case p.verifications <- struct{}{}:
	default:
		p.countVerification(context.WithoutCancel(ctx), verificationSkipped, 0)
		p.logger.LogAttrs(ctx, slog.LevelWarn, "verification skipped", slog.String(AttributeCID, cid),
			slog.String("reason", "limit reached"))
		return
	}
	p.verifying.Go(func() {
		defer func() { <-p.verifications }()
		p.verify(p.background, link, cid)
	})
}

// verify runs in its own trace under the pipeline's background context: it outlives the request and is bounded by
// VerificationTimeout and by Close instead.
func (p *Pipeline) verify(background context.Context, link trace.Link, cid string) {
	code := []attribute.KeyValue{attribute.String(AttributeCID, cid)}
	ctx, cancel := context.WithTimeout(background, p.config.VerificationTimeout)
	defer cancel()
	ctx, root := p.metrics.tracer.Start(ctx, SpanVerification, trace.WithNewRoot(), trace.WithLinks(link),
		trace.WithAttributes(code...))
	defer root.End()
	started := time.Now()
	discovery, stage := p.startStage(ctx, SpanProviderDiscovery, code)
	err := p.verifier.Discover(discovery, cid)
	// A provider found after the bound is still a timeout (DEC-08); one found before Close stays a success. Only the end
	// of ctx is wrapped: the deadline of one RPC inside err is not the bound.
	ended := ctx.Err()
	timedOut := errors.Is(ended, context.DeadlineExceeded)
	switch {
	case err != nil && ended != nil:
		err = fmt.Errorf("discover: %s: %w", err.Error(), context.Cause(ctx))
	case timedOut:
		err = fmt.Errorf("discover: found after the bound: %w", context.Cause(ctx))
	}
	p.endStage(discovery, stage, err)
	stage.end()
	result := verificationSuccess
	switch {
	case timedOut:
		result = verificationTimeout
	case err != nil:
		result = verificationError
	}
	if err != nil {
		root.SetStatus(codes.Error, ErrorKind(err))
	}
	p.countVerification(ctx, result, time.Since(started).Seconds())
}

// Close stops the verifications in progress and waits for them; call it after the server has stopped taking requests.
func (p *Pipeline) Close() {
	p.stopBackground()
	p.verifying.Wait()
}

func (p *Pipeline) countVerification(ctx context.Context, result string, seconds float64) {
	p.metrics.discoveries.Record(ctx, seconds, metric.WithAttributes(attribute.String(attributeResult, result)))
}
