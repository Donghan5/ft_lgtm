package run

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

type fakeCompiler func(ctx context.Context, workspace string, source string) ([]byte, error)

func (f fakeCompiler) Compile(ctx context.Context, workspace string, source string) ([]byte, error) {
	return f(ctx, workspace, source)
}

func (f fakeCompiler) SourceName() string { return "main.c" }

type fakeUploader func(ctx context.Context, files []File) (string, error)

func (f fakeUploader) Upload(ctx context.Context, files []File) (string, error) {
	return f(ctx, files)
}

const testCID = "bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi"

type fakeStore struct {
	mu       sync.Mutex
	mappings map[string]string
	inserted []string
	lookups  int
	insert   func(ctx context.Context, attempt int) error
	lookup   func(ctx context.Context) (string, error)
}

func (f *fakeStore) Insert(ctx context.Context, shortID, cid string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inserted = append(f.inserted, shortID)
	if f.insert != nil {
		if err := f.insert(ctx, len(f.inserted)); err != nil {
			return err
		}
	}
	if f.mappings == nil {
		f.mappings = map[string]string{}
	}
	f.mappings[shortID] = cid
	return nil
}

func (f *fakeStore) Lookup(ctx context.Context, shortID string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lookups++
	if f.lookup != nil {
		return f.lookup(ctx)
	}
	cid, found := f.mappings[shortID]
	if !found {
		return "", ErrShortIDUnknown
	}
	return cid, nil
}

func uploads(cid string, err error) fakeUploader {
	return func(context.Context, []File) (string, error) { return cid, err }
}

type fakeRuntime func(ctx context.Context, module []byte) (Execution, error)

func (f fakeRuntime) Execute(ctx context.Context, module []byte) (Execution, error) {
	return f(ctx, module)
}

func compiles(module []byte) fakeCompiler {
	return func(context.Context, string, string) ([]byte, error) { return module, nil }
}

func executes(execution Execution, err error) fakeRuntime {
	return func(context.Context, []byte) (Execution, error) { return execution, err }
}

func newTestPipeline(t *testing.T, config Config, compiler Compiler, runtime Runtime) *Pipeline {
	t.Helper()
	return newSharingPipeline(t, config, Ports{
		Compilers: map[Language]Compiler{"c": compiler},
		Runtime:   runtime,
		Uploader:  uploads(testCID, nil),
	})
}

func newSharingPipeline(t *testing.T, config Config, ports Ports) *Pipeline {
	t.Helper()
	if config.WorkspaceRoot == "" {
		config.WorkspaceRoot = filepath.Join(t.TempDir(), "workspaces")
	}
	if config.Slots == 0 {
		config.Slots = 1
	}
	if config.SourceLimit == 0 {
		config.SourceLimit = 64
	}
	if config.UploadTimeout == 0 {
		config.UploadTimeout = time.Minute
	}
	if config.ShortURLTimeout == 0 {
		config.ShortURLTimeout = time.Minute
	}
	if ports.ShortURLs == nil {
		ports.ShortURLs = &fakeStore{}
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	pipeline, err := New(config, ports, Telemetry{}, logger)
	if err != nil {
		t.Fatal(err)
	}
	return pipeline
}

func requireNoWorkspace(t *testing.T, pipeline *Pipeline) {
	t.Helper()
	entries, err := os.ReadDir(pipeline.config.WorkspaceRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("workspace root holds %d entries after the run, want 0", len(entries))
	}
}

func requireSlotFree(t *testing.T, pipeline *Pipeline) {
	t.Helper()
	if len(pipeline.slots) != 0 {
		t.Fatalf("%d slots held after the run, want 0", len(pipeline.slots))
	}
}

func TestOutcomeZeroValueIsInvalid(t *testing.T) {
	var result Result
	if result.Outcome == OutcomeSuccess || result.Outcome.String() != "invalid" {
		t.Fatalf("zero Outcome = %v (%q), want an invalid outcome", result.Outcome, result.Outcome)
	}
}

func TestOutcomeNames(t *testing.T) {
	want := map[Outcome]string{
		OutcomeSuccess: "success", OutcomePartialSuccess: "partial_success", OutcomeInvalidRequest: "invalid_request",
		OutcomeBusy: "busy", OutcomeCompileError: "compile_error", OutcomeRuntimeError: "runtime_error",
		OutcomeInternalError: "internal_error",
	}
	for outcome, name := range want {
		if outcome.String() != name {
			t.Errorf("%d.String() = %q, want %q", outcome, outcome.String(), name)
		}
	}
}

func TestRunRejectsBeforeTakingASlot(t *testing.T) {
	called := false
	compiler := fakeCompiler(func(context.Context, string, string) ([]byte, error) {
		called = true
		return helloModule(), nil
	})
	pipeline := newTestPipeline(t, Config{SourceLimit: 4}, compiler, executes(Execution{}, nil))
	for name, request := range map[string]Request{
		"unsupported language": {Language: "cobol", Source: "x"},
		"source too large":     {Language: "c", Source: "12345"},
	} {
		t.Run(name, func(t *testing.T) {
			result, err := pipeline.Run(t.Context(), request)
			if err != nil || result.Outcome != OutcomeInvalidRequest {
				t.Fatalf("Run() = %v, %v; want invalid_request", result.Outcome, err)
			}
			requireNoWorkspace(t, pipeline)
		})
	}
	if called {
		t.Fatal("compiler called for a rejected request")
	}
	result, err := pipeline.Run(t.Context(), Request{Language: "c", Source: "1234"})
	if err != nil || result.Outcome != OutcomeSuccess {
		t.Fatalf("Run(source at the limit) = %v, %v; want success", result.Outcome, err)
	}
}

// TestNewRemovesTheWorkspacesOfAKilledProcess: a killed backend runs no cleanup, and its volume outlives the container.
// The root is a literal path, so "[1]" matches no other directory.
func TestNewRemovesTheWorkspacesOfAKilledProcess(t *testing.T) {
	parent := t.TempDir()
	root, other := filepath.Join(parent, "jobs[1]"), filepath.Join(parent, "jobs1", "ws-other")
	if err := errors.Join(os.Mkdir(root, workspaceRootMode), os.MkdirAll(other, workspaceRootMode)); err != nil {
		t.Fatal(err)
	}
	left, err := os.MkdirTemp(root, workspacePrefix)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(left, "main.c"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	pipeline := newTestPipeline(t, Config{WorkspaceRoot: root}, compiles(helloModule()), executes(Execution{}, nil))
	requireNoWorkspace(t, pipeline)
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("a directory outside the root was removed: %v", err)
	}
}

func TestNewKeepsAFileInTheWorkspaceRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "workspaces")
	file := filepath.Join(root, workspacePrefix+"notes")
	if err := errors.Join(os.Mkdir(root, workspaceRootMode), os.WriteFile(file, []byte("x"), 0o600)); err != nil {
		t.Fatal(err)
	}
	newTestPipeline(t, Config{WorkspaceRoot: root}, compiles(helloModule()), executes(Execution{}, nil))
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("a file that is no workspace was removed: %v", err)
	}
}
