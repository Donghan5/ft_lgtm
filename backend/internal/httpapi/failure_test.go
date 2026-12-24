package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ft_lgtm/backend/internal/run"
)

func TestBusyReturns503WithRetryAfter(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	blocking := fakeCompiler(func(context.Context, string, string) ([]byte, error) {
		close(entered)
		<-release
		return helloModule, nil
	})
	handler := newTestHandler(t, blocking, executes(run.Execution{}, nil))
	done := make(chan int, 1)
	go func() { done <- post(t, handler, jsonMediaType, `{"language":"c","source":""}`).Code }()
	<-entered
	recorder := post(t, handler, jsonMediaType, `{"language":"c","source":""}`)
	close(release)
	if recorder.Code != http.StatusServiceUnavailable || recorder.Header().Get("Retry-After") != "1" {
		t.Fatalf("busy: status %d, Retry-After %q; want 503, 1", recorder.Code, recorder.Header().Get("Retry-After"))
	}
	if body := decodeBody(t, recorder); body["outcome"] != "busy" {
		t.Fatalf("body = %v", body)
	}
	if code := <-done; code != http.StatusOK {
		t.Fatalf("first request status = %d, want 200", code)
	}
}

// TestInternalErrorsHideDetails covers rules/security.md S2 and the single recover of rules/clean-code.md R8.
func TestInternalErrorsHideDetails(t *testing.T) {
	tests := map[string]fakeCompiler{
		"error": func(context.Context, string, string) ([]byte, error) {
			return nil, errors.New("open /opt/wasi-sdk/secret: permission denied")
		},
		"panic": func(context.Context, string, string) ([]byte, error) {
			panic("invariant broken at /opt/wasi-sdk/secret")
		},
	}
	for name, compiler := range tests {
		t.Run(name, func(t *testing.T) {
			handler := newTestHandler(t, compiler, executes(run.Execution{}, nil))
			recorder := post(t, handler, jsonMediaType, `{"language":"c","source":""}`)
			if recorder.Code != http.StatusInternalServerError || strings.Contains(recorder.Body.String(), "/opt") {
				t.Fatalf("got %d %s; want 500 without details", recorder.Code, recorder.Body)
			}
			requireSecurityHeaders(t, recorder)
			body := decodeBody(t, recorder)
			if body["outcome"] != "internal_error" || body["error"].(map[string]any)["message"] != messageInternalError {
				t.Fatalf("body = %v", body)
			}
		})
	}
}

func TestRequestTimeoutIsAnInternalError(t *testing.T) {
	waiting := fakeCompiler(func(ctx context.Context, _ string, _ string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	handler := newHandlerWithTimeout(t, waiting, executes(run.Execution{}, nil), 10*time.Millisecond)
	recorder := post(t, handler, jsonMediaType, `{"language":"c","source":""}`)
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}
}

type slowBody struct {
	io.Reader
	delay time.Duration
}

func (b slowBody) Read(chunk []byte) (int, error) {
	time.Sleep(b.delay)
	return b.Reader.Read(chunk)
}

func TestRequestTimeoutIncludesTheBody(t *testing.T) {
	handler := newHandlerWithTimeout(t, func(ctx context.Context, _ string, _ string) ([]byte, error) {
		return helloModule, ctx.Err()
	}, executes(run.Execution{}, nil), 20*time.Millisecond)
	body := slowBody{strings.NewReader(`{"language":"c","source":""}`), 40 * time.Millisecond}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, runPath, body)
	request.Header.Set("Content-Type", jsonMediaType)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}
}

// TestPanicReleasesSlotAndWorkspace: cleanup relies on defer, and the single recover is here (rules/clean-code.md R8).
func TestPanicReleasesSlotAndWorkspace(t *testing.T) {
	calls := 0
	panicsOnce := fakeCompiler(func(context.Context, string, string) ([]byte, error) {
		calls++
		if calls == 1 {
			panic("compiler bug")
		}
		return helloModule, nil
	})
	root := filepath.Join(t.TempDir(), "workspaces")
	handler := newHandlerInRoot(t, panicsOnce, executes(run.Execution{}, nil), time.Minute, root)
	if code := post(t, handler, jsonMediaType, `{"language":"c","source":""}`).Code; code != http.StatusInternalServerError {
		t.Fatalf("panic: status %d, want 500", code)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatalf("workspaces after the panic: %d (%v), want 0", len(entries), err)
	}
	if code := post(t, handler, jsonMediaType, `{"language":"c","source":""}`).Code; code != http.StatusOK {
		t.Fatalf("after the panic: status %d, want 200 (slot released)", code)
	}
}
