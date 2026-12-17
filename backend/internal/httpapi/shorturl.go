package httpapi

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"ft_lgtm/backend/internal/run"
)

const (
	shortURLPath      = "/s/"
	shortURLRoute     = shortURLPath + "{short_id}"
	attributeResult   = "result"
	messageNoShortURL = "This short URL does not exist."
	messageNoStore    = "Short URLs are unavailable. Try again in a moment."

	// SpanShortURL is the server span name of a resolution (observability.md §3.1).
	SpanShortURL = "GET " + shortURLRoute
)

// resolution is a decided answer to GET /s/<short_id>.
type resolution struct {
	cid    string
	result run.ResolutionResult
	err    error
}

// shortURLsBefore answers every path below /s/ itself. http.ServeMux would redirect an ID such as ".." to a cleaned path,
// and an invalid ID is a 404 (application.md §9.3).
func (h *handler) shortURLsBefore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		shortID, matched := strings.CutPrefix(r.URL.Path, shortURLPath)
		switch {
		case !matched:
			next.ServeHTTP(w, r)
		case r.Method != http.MethodGet && r.Method != http.MethodHead:
			w.Header().Set("Allow", http.MethodGet+", "+http.MethodHead)
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		default:
			h.handleShortURL(w, r, shortID)
		}
	})
}

// handleShortURL owns the root span of a resolution (observability.md §3.1). An ID of another form is not recorded.
func (h *handler) handleShortURL(w http.ResponseWriter, r *http.Request, shortID string) {
	started := time.Now()
	ctx, span := h.tracer.Start(r.Context(), SpanShortURL, trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(attribute.String("http.request.method", r.Method),
			attribute.String("http.route", shortURLRoute)))
	defer span.End()
	if run.IsShortID(shortID) {
		span.SetAttributes(attribute.String(run.AttributeShortID, shortID))
	}
	resolved := resolution{result: run.ResolutionError}
	h.recovering(ctx, func() {
		resolved.cid, resolved.result, resolved.err = h.pipeline.ResolveShortURL(ctx, shortID)
	})
	if resolved.err != nil {
		h.logger.ErrorContext(ctx, "resolution failed", slog.String("error_kind", run.ErrorKind(resolved.err)),
			slog.String("error", resolved.err.Error()))
	}
	status := h.writeResolution(w, resolved)
	span.SetAttributes(attribute.String(attributeResult, string(resolved.result)),
		attribute.Int("http.response.status_code", status))
	if status >= http.StatusInternalServerError {
		span.SetStatus(codes.Error, string(resolved.result))
	}
	h.logger.LogAttrs(ctx, slog.LevelInfo, "resolution finished", slog.String("event", "resolution"),
		slog.String(attributeResult, string(resolved.result)),
		slog.Int64("duration_ms", time.Since(started).Milliseconds()), slog.Int("status_code", status))
}

// writeResolution answers as application.md §9.3 requires. Location holds only the configured gateway and the CID that
// the core validated again (rules/security.md S4).
func (h *handler) writeResolution(w http.ResponseWriter, resolved resolution) int {
	switch resolved.result {
	case run.ResolutionFound:
		w.Header().Set("Location", h.config.gatewayLink(resolved.cid))
		w.WriteHeader(http.StatusFound)
		return http.StatusFound
	case run.ResolutionNotFound, run.ResolutionInvalid:
		http.Error(w, messageNoShortURL, http.StatusNotFound)
		return http.StatusNotFound
	case run.ResolutionError:
	}
	http.Error(w, messageNoStore, http.StatusServiceUnavailable)
	return http.StatusServiceUnavailable
}
