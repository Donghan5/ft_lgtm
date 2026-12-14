package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"ft_lgtm/backend/internal/run"
)

const (
	runPath       = "/api/run"
	jsonMediaType = "application/json"
)

// Config holds the HTTP limits (application.md §3.3, §6.1) and the public IPFS gateway base for share links (§8.1).
type Config struct {
	BodyLimit      int64
	RequestTimeout time.Duration
	GatewayURL     string
}

type handler struct {
	config   Config
	pipeline *run.Pipeline
	logger   *slog.Logger
}

// runRequest is the POST /api/run body. Pointers tell a missing field from an empty one.
type runRequest struct {
	Language *string `json:"language"`
	Source   *string `json:"source"`
}

// NewHandler returns the API routes, wrapped in the single recover of the backend (rules/clean-code.md R8).
func NewHandler(config Config, pipeline *run.Pipeline, logger *slog.Logger) http.Handler {
	api := &handler{config: config, pipeline: pipeline, logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc(runPath, api.handleRun)
	return securityHeaders(api.recoverPanics(mux))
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

func (h *handler) recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				h.logger.Error("request panicked", slog.Any("panic", recovered))
				h.write(w, http.StatusInternalServerError, internalErrorResponse())
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (h *handler) handleRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		h.write(w, http.StatusMethodNotAllowed, invalidRequestResponse())
		return
	}
	if !isJSON(r.Header.Get("Content-Type")) {
		h.write(w, http.StatusUnsupportedMediaType, invalidRequestResponse())
		return
	}
	request, status := decodeRunRequest(w, r, h.config.BodyLimit)
	if status != http.StatusOK {
		h.write(w, status, invalidRequestResponse())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.config.RequestTimeout)
	defer cancel()
	result, err := h.pipeline.Run(ctx, request)
	if err != nil {
		h.logger.ErrorContext(ctx, "run failed", slog.String("error", err.Error()))
		h.write(w, http.StatusInternalServerError, internalErrorResponse())
		return
	}
	status, response := responseFor(result, h.config.GatewayURL)
	h.write(w, status, response)
}

func isJSON(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	return err == nil && mediaType == jsonMediaType
}

// decodeRunRequest validates the form of the body (rules/clean-architecture.md §4) and returns http.StatusOK, or the
// status of the invalid request: 413 above the body cap, otherwise 400.
func decodeRunRequest(w http.ResponseWriter, r *http.Request, limit int64) (run.Request, int) {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	var body runRequest
	err := decoder.Decode(&body)
	if err == nil {
		err = expectEnd(decoder)
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return run.Request{}, http.StatusRequestEntityTooLarge
	}
	if err != nil || body.Language == nil || body.Source == nil {
		return run.Request{}, http.StatusBadRequest
	}
	return run.Request{Language: run.Language(*body.Language), Source: *body.Source}, http.StatusOK
}

var errTrailingData = errors.New("data after the JSON object")

func expectEnd(decoder *json.Decoder) error {
	_, err := decoder.Token()
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return err
	}
	return errTrailingData
}

func (h *handler) write(w http.ResponseWriter, status int, response runResponse) {
	header := w.Header()
	header.Set("Content-Type", jsonMediaType)
	if status == http.StatusServiceUnavailable {
		header.Set("Retry-After", retryAfterSeconds)
	}
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(response); err != nil {
		h.logger.Warn("response not delivered", slog.String("error", err.Error()))
	}
}
