package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"ft_lgtm/backend/internal/run"
)

func sharingPorts(store run.ShortURLStore) run.Ports {
	return run.Ports{
		Compilers: map[run.Language]run.Compiler{"c": fakeCompiler(compiles)},
		Runtime:   executes(run.Execution{Stdout: []byte("hi")}, nil),
		Uploader:  fakeUploader(uploads),
		ShortURLs: store,
	}
}

func newSharingHandler(t *testing.T, store run.ShortURLStore) http.Handler {
	t.Helper()
	return newHandlerWithPorts(t, sharingPorts(store), time.Minute, filepath.Join(t.TempDir(), "workspaces"))
}

func request(t *testing.T, handler http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), method, target, nil))
	return recorder
}

func TestShortURLFailureBody(t *testing.T) {
	handler := newSharingHandler(t, &fakeStore{insertErr: errors.New("disk I/O error on /host/path")})
	recorder := post(t, handler, jsonMediaType, `{"language":"c","source":"int main;"}`)
	want := `{"outcome":"partial_success","run":{"exit_code":0,"limit":null,"trap":null,"stdout":"hi","stderr":"",` +
		`"truncated":false},"share":{"cid":"` + testCID + `","ipfs_url":"http://ipfs.lgtm.local/ipfs/` + testCID +
		`"},"warning":"short_url_unavailable"}`
	if recorder.Code != http.StatusOK || strings.TrimSpace(recorder.Body.String()) != want {
		t.Fatalf("got %d %s\nwant 200 %s", recorder.Code, recorder.Body, want)
	}
}

// TestRedirectTarget covers rules/security.md S4: Location is the configured gateway and a validated CID, or absent.
func TestRedirectTarget(t *testing.T) {
	found := &fakeStore{cid: testCID}
	tests := []struct {
		name     string
		store    *fakeStore
		target   string
		status   int
		location string
		lookups  int
	}{
		{"found", found, "/s/" + testShortID, http.StatusFound, "http://ipfs.lgtm.local/ipfs/" + testCID, 1},
		{"query is dropped", &fakeStore{cid: testCID}, "/s/" + testShortID + "?next=//evil.example", http.StatusFound,
			"http://ipfs.lgtm.local/ipfs/" + testCID, 1},
		{"unknown", &fakeStore{lookupErr: run.ErrShortIDUnknown}, "/s/" + testShortID, http.StatusNotFound, "", 1},
		{"invalid", &fakeStore{cid: testCID}, "/s/..%2f..%2fapi", http.StatusNotFound, "", 0},
		{"dot segment", &fakeStore{cid: testCID}, "/s/..", http.StatusNotFound, "", 0},
		{"dot segments to the API", &fakeStore{cid: testCID}, "/s/../api/run", http.StatusNotFound, "", 0},
		{"empty", &fakeStore{cid: testCID}, "/s/", http.StatusNotFound, "", 0},
		{"deeper path", &fakeStore{cid: testCID}, "/s/" + testShortID + "/x", http.StatusNotFound, "", 0},
		{"storage error", &fakeStore{lookupErr: errors.New("disk I/O error on /host/path")}, "/s/" + testShortID,
			http.StatusServiceUnavailable, "", 1},
		{"stored URL", &fakeStore{cid: "//evil.example"}, "/s/" + testShortID, http.StatusServiceUnavailable, "", 1},
		{"stored path", &fakeStore{cid: testCID + "/../x"}, "/s/" + testShortID, http.StatusServiceUnavailable, "", 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := request(t, newSharingHandler(t, test.store), http.MethodGet, test.target)
			header := recorder.Header()
			if recorder.Code != test.status || header.Get("Location") != test.location {
				t.Fatalf("got %d, Location %q; want %d, %q", recorder.Code, header.Get("Location"), test.status, test.location)
			}
			if header.Get("Content-Security-Policy") == "" || header.Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("headers = %v", header)
			}
			if body := recorder.Body.String(); strings.Contains(body, "/host/path") || strings.Contains(body, "evil") {
				t.Errorf("body quotes an internal value: %s", body)
			}
			if len(test.store.lookups) != test.lookups {
				t.Errorf("lookups = %v, want %d", test.store.lookups, test.lookups)
			}
		})
	}
}

func TestShortURLsAcceptOnlyReads(t *testing.T) {
	store := &fakeStore{cid: testCID}
	recorder := request(t, newSharingHandler(t, store), http.MethodPost, "/s/"+testShortID)
	if recorder.Code != http.StatusMethodNotAllowed || recorder.Header().Get("Location") != "" || len(store.lookups) != 0 {
		t.Fatalf("got %d %v, lookups %v; want 405", recorder.Code, recorder.Header(), store.lookups)
	}
}

func TestResolutionSpans(t *testing.T) {
	for target, want := range map[string]struct{ result, shortID string }{
		testShortID: {"found", testShortID},
		"SECRET":    {"invalid", ""},
	} {
		t.Run(want.result, func(t *testing.T) {
			o := newObservedHandler(t, compiles, executes(run.Execution{}, nil))
			request(t, o.handler, http.MethodGet, "/s/"+target)
			spans := o.spans.GetSpans()
			if len(spans) != 1 || spans[0].Name != SpanShortURL || spans[0].Parent.IsValid() {
				t.Fatalf("spans = %+v, want one root span %s", spans, SpanShortURL)
			}
			result, _ := spanAttribute(spans[0], attributeResult)
			shortID, _ := spanAttribute(spans[0], run.AttributeShortID)
			if result != want.result || shortID != want.shortID || spans[0].SpanKind != trace.SpanKindServer ||
				spans[0].Status.Code == codes.Error {
				t.Errorf("span = %+v, want result %q and short ID %q", spans[0], want.result, want.shortID)
			}
		})
	}
}

func TestResolutionTelemetryIsBounded(t *testing.T) {
	o := newObservedHandler(t, compiles, executes(run.Execution{}, nil))
	request(t, o.handler, http.MethodGet, "/s/"+testShortID)
	request(t, o.handler, http.MethodGet, "/s/SECRET")
	if logs := o.logs.String(); strings.Contains(logs, "SECRET") || strings.Count(logs, `"event":"resolution"`) != 2 {
		t.Errorf("logs = %s", logs)
	}
	got := o.metricLabels(t)
	slices.Sort(got)
	if want := []string{"short_url_resolutions result=found", "short_url_resolutions result=invalid"}; !slices.Equal(got, want) {
		t.Errorf("metric attributes = %q, want %q", got, want)
	}
}

type panickingStore struct{}

func (*panickingStore) Lookup(context.Context, string) (string, error) { panic("SECRET") }

func (*panickingStore) Insert(context.Context, string, string) error { panic("SECRET") }

func TestAPanicDuringAGenerationIsCounted(t *testing.T) {
	o := newObservedHandlerWithPorts(t, sharingPorts(&panickingStore{}))
	recorder := post(t, o.handler, jsonMediaType, `{"language":"c","source":"int main;"}`)
	if recorder.Code != http.StatusInternalServerError || strings.Contains(recorder.Body.String(), "SECRET") {
		t.Errorf("got %d %s; want 500", recorder.Code, recorder.Body)
	}
	if got := o.metricLabels(t); !slices.Contains(got, "short_url_generations result=error") {
		t.Errorf("metric attributes = %q, want a generation error", got)
	}
}

func TestAPanicDuringAnUploadIsCounted(t *testing.T) {
	ports := sharingPorts(&fakeStore{})
	ports.Uploader = fakeUploader(func(context.Context, []run.File) (string, error) { panic("SECRET") })
	o := newObservedHandlerWithPorts(t, ports)
	recorder := post(t, o.handler, jsonMediaType, `{"language":"c","source":"int main;"}`)
	if recorder.Code != http.StatusInternalServerError || strings.Contains(recorder.Body.String(), "SECRET") {
		t.Errorf("got %d %s; want 500", recorder.Code, recorder.Body)
	}
	if got := o.metricLabels(t); !slices.Contains(got, "ipfs_uploads result=failure") {
		t.Errorf("metric attributes = %q, want an upload failure", got)
	}
}

func TestAPanicDuringAResolutionIs503(t *testing.T) {
	o := newObservedHandlerWithPorts(t, sharingPorts(&panickingStore{}))
	recorder := request(t, o.handler, http.MethodGet, "/s/"+testShortID)
	if got := o.metricLabels(t); !slices.Equal(got, []string{"short_url_resolutions result=error"}) {
		t.Errorf("metric attributes = %q, want one resolution error", got)
	}
	if recorder.Code != http.StatusServiceUnavailable || strings.Contains(recorder.Body.String(), "SECRET") {
		t.Fatalf("got %d %s; want 503", recorder.Code, recorder.Body)
	}
}
