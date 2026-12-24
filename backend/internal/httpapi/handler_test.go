package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.uber.org/goleak"

	"ft_lgtm/backend/internal/run"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

var helloModule = []byte{0, 'a', 's', 'm', 1, 0, 0, 0}

type fakeCompiler func(ctx context.Context, workspace string, source string) ([]byte, error)

func (f fakeCompiler) Compile(ctx context.Context, workspace string, source string) ([]byte, error) {
	return f(ctx, workspace, source)
}

func (f fakeCompiler) SourceName() string { return "main.c" }

const testShortID = "0123456789"

type fakeStore struct {
	insertErr error
	cid       string
	lookupErr error
	inserted  string
	lookups   []string
}

func (f *fakeStore) Insert(_ context.Context, shortID, _ string) error {
	f.inserted = shortID
	return f.insertErr
}

func (f *fakeStore) Lookup(_ context.Context, shortID string) (string, error) {
	f.lookups = append(f.lookups, shortID)
	return f.cid, f.lookupErr
}

type fakeUploader func(ctx context.Context, files []run.File) (string, error)

func (f fakeUploader) Upload(ctx context.Context, files []run.File) (string, error) {
	return f(ctx, files)
}

const testCID = "bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi"

func uploads(context.Context, []run.File) (string, error) { return testCID, nil }

type fakeRuntime func(ctx context.Context, module []byte) (run.Execution, error)

func (f fakeRuntime) Execute(ctx context.Context, module []byte) (run.Execution, error) {
	return f(ctx, module)
}

func compiles(context.Context, string, string) ([]byte, error) { return helloModule, nil }

func executes(execution run.Execution, err error) fakeRuntime {
	return func(context.Context, []byte) (run.Execution, error) { return execution, err }
}

func newTestHandler(t *testing.T, compiler fakeCompiler, runtime fakeRuntime) http.Handler {
	t.Helper()
	return newHandlerWithTimeout(t, compiler, runtime, time.Minute)
}

func newHandlerWithTimeout(t *testing.T, compiler fakeCompiler, runtime fakeRuntime, timeout time.Duration) http.Handler {
	t.Helper()
	return newHandlerInRoot(t, compiler, runtime, timeout, filepath.Join(t.TempDir(), "workspaces"))
}

func newHandlerInRoot(t *testing.T, compiler fakeCompiler, runtime fakeRuntime, timeout time.Duration,
	workspaceRoot string,
) http.Handler {
	t.Helper()
	ports := run.Ports{Compilers: map[run.Language]run.Compiler{"c": compiler}, Runtime: runtime, Uploader: fakeUploader(uploads)}
	return newHandlerWithPorts(t, ports, timeout, workspaceRoot)
}

func newHandlerWithPorts(t *testing.T, ports run.Ports, timeout time.Duration, workspaceRoot string) http.Handler {
	t.Helper()
	if ports.ShortURLs == nil {
		ports.ShortURLs = &fakeStore{}
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	config := run.Config{SourceLimit: 64, Slots: 1, UploadTimeout: time.Minute, ShortURLTimeout: time.Minute,
		WorkspaceRoot: workspaceRoot}
	pipeline, err := run.New(config, ports, run.Telemetry{}, logger)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewHandler(Config{BodyLimit: 512, RequestTimeout: timeout, GatewayURL: "http://ipfs.lgtm.local",
		ApplicationURL: "http://lgtm.local"},
		pipeline, Telemetry{}, logger)
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func post(t *testing.T, handler http.Handler, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, runPath, strings.NewReader(body))
	request.Header.Set("Content-Type", contentType)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func decodeBody(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q is not JSON: %v", recorder.Body.String(), err)
	}
	return body
}

func requireSecurityHeaders(t *testing.T, recorder *httptest.ResponseRecorder) {
	t.Helper()
	header := recorder.Header()
	if header.Get("Content-Security-Policy") != "default-src 'self'" || header.Get("X-Content-Type-Options") != "nosniff" ||
		header.Get("Content-Type") != jsonMediaType || header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("headers = %v", header)
	}
}

func TestRejectsInvalidRequests(t *testing.T) {
	handler := newTestHandler(t, compiles, executes(run.Execution{}, nil))
	tests := []struct {
		name        string
		method      string
		contentType string
		body        string
		want        int
	}{
		{"method", http.MethodGet, jsonMediaType, "", http.StatusMethodNotAllowed},
		{"content type", http.MethodPost, "text/plain", `{"language":"c","source":""}`, http.StatusUnsupportedMediaType},
		{"no content type", http.MethodPost, "", `{"language":"c","source":""}`, http.StatusUnsupportedMediaType},
		{"body cap", http.MethodPost, jsonMediaType, `{"language":"c","source":"` + strings.Repeat("a", 600) + `"}`,
			http.StatusRequestEntityTooLarge},
		{"malformed over the body cap", http.MethodPost, jsonMediaType, "!" + strings.Repeat("a", 600),
			http.StatusRequestEntityTooLarge},
		{"field in another case", http.MethodPost, jsonMediaType, `{"language":"rust","Language":"c","source":""}`,
			http.StatusBadRequest},
		{"only another case", http.MethodPost, jsonMediaType, `{"LANGUAGE":"c","source":""}`, http.StatusBadRequest},
		{"null field", http.MethodPost, jsonMediaType, `{"language":"c","source":null}`, http.StatusBadRequest},
		{"null body", http.MethodPost, jsonMediaType, `null`, http.StatusBadRequest},
		{"malformed", http.MethodPost, jsonMediaType, `{"language":`, http.StatusBadRequest},
		{"unknown field", http.MethodPost, jsonMediaType, `{"language":"c","source":"","flags":"-O0"}`, http.StatusBadRequest},
		{"missing source", http.MethodPost, jsonMediaType, `{"language":"c"}`, http.StatusBadRequest},
		{"missing language", http.MethodPost, jsonMediaType, `{"source":""}`, http.StatusBadRequest},
		{"trailing data", http.MethodPost, jsonMediaType, `{"language":"c","source":""}{}`, http.StatusBadRequest},
		{"not an object", http.MethodPost, jsonMediaType, `["c"]`, http.StatusBadRequest},
		{"unsupported language", http.MethodPost, jsonMediaType, `{"language":"rust","source":""}`, http.StatusBadRequest},
		{"source cap", http.MethodPost, jsonMediaType, `{"language":"c","source":"` + strings.Repeat("a", 65) + `"}`,
			http.StatusBadRequest},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequestWithContext(t.Context(), test.method, runPath, strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.contentType)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != test.want {
				t.Fatalf("status = %d, want %d (body %s)", recorder.Code, test.want, recorder.Body)
			}
			requireSecurityHeaders(t, recorder)
			body := decodeBody(t, recorder)
			if body["outcome"] != "invalid_request" || body["error"].(map[string]any)["message"] != messageInvalidRequest {
				t.Fatalf("body = %v", body)
			}
		})
	}
}

func TestMethodNotAllowedNamesPost(t *testing.T) {
	handler := newTestHandler(t, compiles, executes(run.Execution{}, nil))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodPut, runPath, nil))
	if recorder.Header().Get("Allow") != http.MethodPost {
		t.Fatalf("Allow = %q, want POST", recorder.Header().Get("Allow"))
	}
}

func TestAcceptsJSONWithCharset(t *testing.T) {
	handler := newTestHandler(t, compiles, executes(run.Execution{}, nil))
	recorder := post(t, handler, "application/json; charset=utf-8", `{"language":"c","source":"int main;"}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
}

func TestSuccessBody(t *testing.T) {
	store := &fakeStore{}
	ports := run.Ports{
		Compilers: map[run.Language]run.Compiler{"c": fakeCompiler(compiles)},
		Runtime:   executes(run.Execution{Stdout: []byte("hello, world\n")}, nil),
		Uploader:  fakeUploader(uploads),
		ShortURLs: store,
	}
	handler := newHandlerWithPorts(t, ports, time.Minute, filepath.Join(t.TempDir(), "workspaces"))
	recorder := post(t, handler, jsonMediaType, `{"language":"c","source":"int main;"}`)
	want := `{"outcome":"success","run":{"exit_code":0,"limit":null,"trap":null,"stdout":"hello, world\n","stderr":"","truncated":false},` +
		`"share":{"cid":"` + testCID + `","ipfs_url":"http://ipfs.lgtm.local/ipfs/` + testCID +
		`","short_url":"http://lgtm.local/s/` + store.inserted + `"}}`
	if recorder.Code != http.StatusOK || strings.TrimSpace(recorder.Body.String()) != want {
		t.Fatalf("got %d %s\nwant 200 %s", recorder.Code, recorder.Body, want)
	}
	requireSecurityHeaders(t, recorder)
}

func TestUploadFailureBody(t *testing.T) {
	failing := fakeUploader(func(context.Context, []run.File) (string, error) { return "", errors.New("kubo down") })
	ports := run.Ports{
		Compilers: map[run.Language]run.Compiler{"c": fakeCompiler(compiles)},
		Runtime:   executes(run.Execution{Stdout: []byte("hi")}, nil),
		Uploader:  failing,
	}
	handler := newHandlerWithPorts(t, ports, time.Minute, filepath.Join(t.TempDir(), "workspaces"))
	recorder := post(t, handler, jsonMediaType, `{"language":"c","source":"int main;"}`)
	want := `{"outcome":"partial_success","run":{"exit_code":0,"limit":null,"trap":null,"stdout":"hi","stderr":"",` +
		`"truncated":false},"warning":"ipfs_upload_failed"}`
	if recorder.Code != http.StatusOK || strings.TrimSpace(recorder.Body.String()) != want {
		t.Fatalf("got %d %s\nwant 200 %s", recorder.Code, recorder.Body, want)
	}
}

func TestProgramFailuresAreResults(t *testing.T) {
	limitOutput := run.Execution{Stdout: []byte("ok\xff\xe2\x82"), Stderr: []byte("e"), Truncated: true}
	tests := []struct {
		name     string
		compiler fakeCompiler
		runtime  fakeRuntime
		want     string
	}{
		{"compile error", func(context.Context, string, string) ([]byte, error) {
			return nil, &run.CompileError{Diagnostics: "main.c:1:1: error: x"}
		}, executes(run.Execution{}, nil),
			`{"outcome":"compile_error","compile":{"diagnostics":"main.c:1:1: error: x"}}`},
		{"output limit", compiles, executes(run.Execution{}, &run.RuntimeError{Limit: run.LimitOutput, Execution: limitOutput}),
			`{"outcome":"runtime_error","run":{"exit_code":0,"limit":"output","trap":null,"stdout":"ok\ufffd","stderr":"e","truncated":true}}`},
		{"trap", compiles, executes(run.Execution{}, &run.RuntimeError{Trap: "unreachable"}),
			`{"outcome":"runtime_error","run":{"exit_code":0,"limit":null,"trap":"unreachable","stdout":"","stderr":"","truncated":false}}`},
		{"exit status", compiles, executes(run.Execution{ExitCode: 3}, nil),
			`{"outcome":"runtime_error","run":{"exit_code":3,"limit":null,"trap":null,"stdout":"","stderr":"","truncated":false}}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := newTestHandler(t, test.compiler, test.runtime)
			recorder := post(t, handler, jsonMediaType, `{"language":"c","source":""}`)
			var got, want any
			if err := errors.Join(json.Unmarshal(recorder.Body.Bytes(), &got), json.Unmarshal([]byte(test.want), &want)); err != nil {
				t.Fatal(err)
			}
			if recorder.Code != http.StatusOK || !jsonEqual(got, want) {
				t.Fatalf("got %d %s\nwant 200 %s", recorder.Code, recorder.Body, test.want)
			}
		})
	}
}

func jsonEqual(got, want any) bool {
	gotJSON, gotErr := json.Marshal(got)
	wantJSON, wantErr := json.Marshal(want)
	return gotErr == nil && wantErr == nil && string(gotJSON) == string(wantJSON)
}

func TestUnmatchedRoutesCarryTheSecurityHeaders(t *testing.T) {
	handler := newTestHandler(t, compiles, executes(run.Execution{}, nil))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/unknown", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404", response.Code)
	}
	if got := response.Header().Get("Content-Security-Policy"); got != "default-src 'self'" {
		t.Errorf("Content-Security-Policy %q", got)
	}
	if got := response.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options %q", got)
	}
}

func TestCrossOriginRequestsGetNoCORSHeaders(t *testing.T) {
	handler := newTestHandler(t, compiles, executes(run.Execution{}, nil))
	for _, method := range []string{http.MethodOptions, http.MethodPost} {
		request := httptest.NewRequestWithContext(t.Context(), method, "/api/run",
			strings.NewReader(`{"language":"c","source":""}`))
		request.Header.Set("Content-Type", jsonMediaType)
		request.Header.Set("Origin", "http://evil.example")
		if method == http.MethodOptions {
			request.Header.Set("Access-Control-Request-Method", http.MethodPost)
			request.Header.Set("Access-Control-Request-Headers", "content-type")
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		for name := range response.Header() {
			if strings.HasPrefix(name, "Access-Control-") {
				t.Errorf("%s: header %s is set; the API is same-origin only (S6)", method, name)
			}
		}
	}
}
