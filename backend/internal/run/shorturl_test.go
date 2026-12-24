package run

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func fails(context.Context, int) error { return errInjected }

func waitsForContext(ctx context.Context, _ int) error {
	<-ctx.Done()
	return ctx.Err()
}

func succeedsLate(ctx context.Context, _ int) error {
	<-ctx.Done()
	return nil
}

func collidesLate(ctx context.Context, _ int) error {
	<-ctx.Done()
	return ErrShortIDTaken
}

func takenUntil(attempt int) func(context.Context, int) error {
	return func(_ context.Context, current int) error {
		if current < attempt {
			return ErrShortIDTaken
		}
		return nil
	}
}

func sharingPorts(store ShortURLStore) Ports {
	return Ports{
		Compilers: map[Language]Compiler{"c": compiles(helloModule())},
		Runtime:   executes(Execution{Stdout: []byte("hi")}, nil),
		Uploader:  uploads(testCID, nil),
		ShortURLs: store,
	}
}

func TestEveryRunGetsItsOwnShortURL(t *testing.T) {
	store := &fakeStore{}
	pipeline := newSharingPipeline(t, Config{}, sharingPorts(store))
	seen := map[string]bool{}
	for range 2 {
		result, err := pipeline.Run(t.Context(), Request{Language: "c", Source: "x"})
		if err != nil || result.Outcome != OutcomeSuccess || !IsShortID(result.ShortID) || seen[result.ShortID] {
			t.Fatalf("Run() = %+v, %v; want success with a new short ID", result, err)
		}
		seen[result.ShortID] = true
		cid, resolution, err := pipeline.ResolveShortURL(t.Context(), result.ShortID)
		if cid != testCID || resolution != ResolutionFound || err != nil {
			t.Fatalf("ResolveShortURL() = %q, %v, %v", cid, resolution, err)
		}
	}
}

func TestShortIDCollisionsAreRetried(t *testing.T) {
	store := &fakeStore{insert: takenUntil(4)}
	pipeline := newSharingPipeline(t, Config{ShortIDRetries: 3}, sharingPorts(store))
	result, err := pipeline.Run(t.Context(), Request{Language: "c", Source: "x"})
	if err != nil || result.Outcome != OutcomeSuccess || result.ShortID != store.inserted[3] {
		t.Fatalf("Run() = %+v, %v; want the 4th short ID of %v", result, err, store.inserted)
	}
	if slices.Contains(store.inserted[:3], result.ShortID) {
		t.Fatalf("a taken short ID was tried again: %v", store.inserted)
	}
}

func TestShortURLFailuresAreAPartialSuccess(t *testing.T) {
	tests := map[string]struct {
		insert   func(context.Context, int) error
		attempts int
		result   string
	}{
		"retries exhausted": {takenUntil(99), 4, generationCollision},
		"storage error":     {fails, 1, generationError},
		"timeout":           {waitsForContext, 1, generationTimeout},
		"late success":      {succeedsLate, 1, generationTimeout},
		"late collision":    {collidesLate, 1, generationTimeout},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			store := &fakeStore{insert: test.insert}
			o := newObservedPipeline(t, Config{ShortURLTimeout: 20 * time.Millisecond, ShortIDRetries: 3}, sharingPorts(store))
			result, err := o.pipeline.Run(t.Context(), Request{Language: "c", Source: "x"})
			if err != nil || result.Outcome != OutcomePartialSuccess || result.Warning != WarningShortURLUnavailable ||
				string(result.Execution.Stdout) != "hi" || result.CID != testCID || result.ShortID != "" {
				t.Fatalf("Run() = %+v, %v; want partial success keeping output and CID", result, err)
			}
			if len(store.inserted) != test.attempts {
				t.Errorf("%d insertions, want %d", len(store.inserted), test.attempts)
			}
			requireCounts(t, o.counts(t), map[string]int64{"code_executions{c}{success}": 1, "ipfs_uploads{success}": 1,
				"short_url_generations{" + test.result + "}": 1})
			requireNoWorkspace(t, o.pipeline)
			requireSlotFree(t, o.pipeline)
		})
	}
}

func TestRequestEndDuringShortURLIsAnInternalError(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	store := &fakeStore{insert: func(generation context.Context, attempt int) error {
		cancel()
		return waitsForContext(generation, attempt)
	}}
	pipeline := newSharingPipeline(t, Config{}, sharingPorts(store))
	if result, err := pipeline.Run(ctx, Request{Language: "c", Source: "x"}); err == nil {
		t.Fatalf("Run() = %+v, nil; want an internal error", result)
	}
	requireNoWorkspace(t, pipeline)
	requireSlotFree(t, pipeline)
}

func TestFailedUploadsGetNoShortURL(t *testing.T) {
	store := &fakeStore{}
	ports := sharingPorts(store)
	ports.Uploader = uploads("", errInjected)
	o := newObservedPipeline(t, Config{}, ports)
	if _, err := o.pipeline.Run(t.Context(), Request{Language: "c", Source: "x"}); err != nil {
		t.Fatal(err)
	}
	if _, found := spanByName(o.spans.GetSpans(), SpanShortURL); found || len(store.inserted) != 0 {
		t.Fatalf("a short URL was generated without a CID: %v", store.inserted)
	}
}

func TestResolutions(t *testing.T) {
	const shortID = "0123456789"
	returns := func(cid string, err error) func(context.Context) (string, error) {
		return func(context.Context) (string, error) { return cid, err }
	}
	waits := func(ctx context.Context) (string, error) { return "", waitsForContext(ctx, 0) }
	tests := []struct {
		name    string
		shortID string
		lookup  func(context.Context) (string, error)
		want    ResolutionResult
		lookups int
	}{
		{"found", shortID, returns(testCID, nil), ResolutionFound, 1},
		{"unknown", shortID, returns("", ErrShortIDUnknown), ResolutionNotFound, 1},
		{"storage error", shortID, returns("", errInjected), ResolutionError, 1},
		{"timeout", shortID, waits, ResolutionError, 1},
		{"stored value is not a CID", shortID, returns("//evil.example", nil), ResolutionError, 1},
		{"empty", "", returns(testCID, nil), ResolutionInvalid, 0},
		{"too short", "012345678", returns(testCID, nil), ResolutionInvalid, 0},
		{"too long", "01234567890", returns(testCID, nil), ResolutionInvalid, 0},
		{"other character", "01234567-9", returns(testCID, nil), ResolutionInvalid, 0},
		{"multi-byte character", "01234567é", returns(testCID, nil), ResolutionInvalid, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := &fakeStore{lookup: test.lookup}
			o := newObservedPipeline(t, Config{ShortURLTimeout: 20 * time.Millisecond}, sharingPorts(store))
			cid, result, err := o.pipeline.ResolveShortURL(t.Context(), test.shortID)
			if result != test.want || (err != nil) != (test.want == ResolutionError) || (cid != "") != (test.want == ResolutionFound) {
				t.Fatalf("ResolveShortURL() = %q, %q, %v; want %q", cid, result, err, test.want)
			}
			if store.lookups != test.lookups {
				t.Errorf("%d lookups, want %d", store.lookups, test.lookups)
			}
			counts := o.counts(t)
			requireCounts(t, counts, map[string]int64{"short_url_resolutions{" + string(test.want) + "}": 1})
			if counts["code_executions{c}{success}"] != 0 {
				t.Errorf("a resolution was counted as an execution: %v", counts)
			}
		})
	}
}

func TestShortIDsUseTheWholeAlphabet(t *testing.T) {
	used := map[rune]bool{}
	for range 2000 {
		shortID := newShortID()
		if !IsShortID(shortID) {
			t.Fatalf("newShortID() = %q", shortID)
		}
		for _, character := range shortID {
			used[character] = true
		}
	}
	if len(used) != len(shortIDAlphabet) || len(shortIDAlphabet) != 62 {
		t.Fatalf("%d of %d characters used", len(used), len(shortIDAlphabet))
	}
}

func TestIsDirectoryCID(t *testing.T) {
	if !IsDirectoryCID(testCID) {
		t.Fatalf("IsDirectoryCID(%q) = false", testCID)
	}
	for _, value := range []string{"", "b", strings.ToUpper(testCID), testCID + "/..", testCID[:58], "z" + testCID[1:],
		"bafkreigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi", "//evil.example"} {
		if IsDirectoryCID(value) {
			t.Errorf("IsDirectoryCID(%q) = true", value)
		}
	}
}

func TestClassifyKeepsShortURLFailuresPartial(t *testing.T) {
	result, err := classify(&ShortURLError{CID: testCID, Err: &UploadError{Err: errors.New("x")}})
	if err != nil || result.Warning != WarningShortURLUnavailable || result.CID != testCID {
		t.Fatalf("classify() = %+v, %v", result, err)
	}
}

func TestLateLookupsAreAnError(t *testing.T) {
	for name, late := range map[string]struct {
		cid string
		err error
	}{
		"found":   {testCID, nil},
		"unknown": {"", ErrShortIDUnknown},
	} {
		t.Run(name, func(t *testing.T) {
			store := &fakeStore{lookup: func(ctx context.Context) (string, error) {
				<-ctx.Done()
				return late.cid, late.err
			}}
			pipeline := newSharingPipeline(t, Config{ShortURLTimeout: 10 * time.Millisecond}, sharingPorts(store))
			cid, result, err := pipeline.ResolveShortURL(t.Context(), "0123456789")
			if cid != "" || result != ResolutionError || !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("ResolveShortURL() = %q, %q, %v; want the deadline as an error", cid, result, err)
			}
		})
	}
}
