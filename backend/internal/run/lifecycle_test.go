package run

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var errInjected = errors.New("injected /host/path failure")

// TestRunReleasesSlotAndWorkspaceOnEveryPath covers rules/clean-code.md R7.
func TestRunReleasesSlotAndWorkspaceOnEveryPath(t *testing.T) {
	tests := []struct {
		name     string
		compiler fakeCompiler
		runtime  fakeRuntime
		want     Outcome
		wantErr  bool
	}{
		{"success", compiles(helloModule()), executes(Execution{Stdout: []byte("hi")}, nil), OutcomeSuccess, false},
		{"compile error", func(context.Context, string, string) ([]byte, error) {
			return nil, &CompileError{Diagnostics: "main.c:1:1: error"}
		}, executes(Execution{}, nil), OutcomeCompileError, false},
		{"denied import", compiles(testModule(wasi("path_open"))), executes(Execution{}, nil), OutcomeCompileError, false},
		{"trap", compiles(helloModule()), executes(Execution{}, &RuntimeError{Trap: "unreachable"}), OutcomeRuntimeError, false},
		{"time limit", compiles(helloModule()), executes(Execution{}, &RuntimeError{Limit: LimitTime}), OutcomeRuntimeError, false},
		{"non-zero exit", compiles(helloModule()), executes(Execution{ExitCode: 3}, nil), OutcomeRuntimeError, false},
		{"compiler internal error", func(context.Context, string, string) ([]byte, error) {
			return nil, errInjected
		}, executes(Execution{}, nil), 0, true},
		{"runtime internal error", compiles(helloModule()), executes(Execution{}, errInjected), 0, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pipeline := newTestPipeline(t, Config{}, test.compiler, test.runtime)
			result, err := pipeline.Run(t.Context(), Request{Language: "c", Source: "int main(void) {}"})
			if (err != nil) != test.wantErr || result.Outcome != test.want {
				t.Fatalf("Run() = %v, %v; want %v, error %v", result.Outcome, err, test.want, test.wantErr)
			}
			requireNoWorkspace(t, pipeline)
			requireSlotFree(t, pipeline)
		})
	}
}

func TestRunReturnsRuntimeErrorDetails(t *testing.T) {
	output := Execution{Stdout: []byte("partial"), Stderr: []byte("e"), Truncated: true}
	tests := []struct {
		name    string
		runtime fakeRuntime
		want    Result
	}{
		{"output limit", executes(Execution{}, &RuntimeError{Limit: LimitOutput, Execution: output}),
			Result{Outcome: OutcomeRuntimeError, Limit: LimitOutput, Execution: output}},
		{"trap", executes(Execution{}, &RuntimeError{Trap: "stack_overflow", Execution: output}),
			Result{Outcome: OutcomeRuntimeError, Trap: "stack_overflow", Execution: output}},
		{"exit status", executes(Execution{ExitCode: 7, Stdout: []byte("x")}, nil),
			Result{Outcome: OutcomeRuntimeError, Execution: Execution{ExitCode: 7, Stdout: []byte("x")}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pipeline := newTestPipeline(t, Config{}, compiles(helloModule()), test.runtime)
			result, err := pipeline.Run(t.Context(), Request{Language: "c"})
			if err != nil {
				t.Fatal(err)
			}
			if result.Outcome != test.want.Outcome || result.Limit != test.want.Limit || result.Trap != test.want.Trap ||
				result.Execution.ExitCode != test.want.Execution.ExitCode ||
				string(result.Execution.Stdout) != string(test.want.Execution.Stdout) ||
				result.Execution.Truncated != test.want.Execution.Truncated {
				t.Fatalf("Run() = %+v, want %+v", result, test.want)
			}
		})
	}
}

func TestRunCreatesPrivateWorkspaces(t *testing.T) {
	var workspaceMode os.FileMode
	compiler := fakeCompiler(func(_ context.Context, workspace string, _ string) ([]byte, error) {
		info, err := os.Stat(workspace)
		if err != nil {
			return nil, err
		}
		workspaceMode = info.Mode().Perm()
		return helloModule(), nil
	})
	pipeline := newTestPipeline(t, Config{}, compiler, executes(Execution{}, nil))
	if _, err := pipeline.Run(t.Context(), Request{Language: "c"}); err != nil {
		t.Fatal(err)
	}
	root, err := os.Stat(pipeline.config.WorkspaceRoot)
	if err != nil {
		t.Fatal(err)
	}
	if root.Mode().Perm() != workspaceRootMode || workspaceMode != 0o700 {
		t.Fatalf("modes: root %v, workspace %v; want %v, 0700", root.Mode().Perm(), workspaceMode, os.FileMode(workspaceRootMode))
	}
}

func TestNewRefusesAWorkspaceRootWithAnotherMode(t *testing.T) {
	for mode, accepted := range map[os.FileMode]bool{0o700: true, 0o600: false, os.ModeSetgid | 0o700: false} {
		root := filepath.Join(t.TempDir(), "workspaces")
		if err := os.Mkdir(root, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(root, mode); err != nil {
			t.Fatal(err)
		}
		config := Config{Slots: 1, SourceLimit: 64, UploadTimeout: time.Second, ShortURLTimeout: time.Second,
			WorkspaceRoot: root}
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		if _, err := New(config, Ports{}, Telemetry{}, logger); (err == nil) != accepted {
			t.Fatalf("New() with a workspace root of mode %v = %v, want accepted %t", mode, err, accepted)
		}
	}
}

func TestRunRejectsWhenNoSlotIsFree(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	compiler := fakeCompiler(func(context.Context, string, string) ([]byte, error) {
		close(entered)
		<-release
		return helloModule(), nil
	})
	pipeline := newTestPipeline(t, Config{}, compiler, executes(Execution{}, nil))
	first := make(chan error, 1)
	go func() {
		_, err := pipeline.Run(t.Context(), Request{Language: "c"})
		first <- err
	}()
	<-entered
	result, err := pipeline.Run(t.Context(), Request{Language: "c"})
	if err != nil || result.Outcome != OutcomeBusy {
		t.Fatalf("Run() while busy = %v, %v; want busy", result.Outcome, err)
	}
	entries, err := os.ReadDir(pipeline.config.WorkspaceRoot)
	if err != nil || len(entries) != 1 {
		t.Fatalf("workspaces while busy: %d (%v), want only the first request's", len(entries), err)
	}
	close(release)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	requireSlotFree(t, pipeline)
}

func TestRunWaitsForASlotWhenConfigured(t *testing.T) {
	entered, release := make(chan struct{}, 2), make(chan struct{})
	compiler := fakeCompiler(func(context.Context, string, string) ([]byte, error) {
		entered <- struct{}{}
		<-release
		return helloModule(), nil
	})
	pipeline := newTestPipeline(t, Config{AdmissionWait: time.Minute}, compiler, executes(Execution{}, nil))
	results := make(chan Outcome, 2)
	for range 2 {
		go func() {
			result, err := pipeline.Run(t.Context(), Request{Language: "c"})
			if err != nil {
				t.Error(err)
			}
			results <- result.Outcome
		}()
	}
	<-entered
	close(release)
	for range 2 {
		if outcome := <-results; outcome != OutcomeSuccess {
			t.Fatalf("outcome = %v, want success for both requests", outcome)
		}
	}
}

func TestRunStopsWaitingWhenTheRequestEnds(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	compiler := fakeCompiler(func(context.Context, string, string) ([]byte, error) {
		close(entered)
		<-release
		return helloModule(), nil
	})
	pipeline := newTestPipeline(t, Config{AdmissionWait: time.Minute}, compiler, executes(Execution{}, nil))
	first := make(chan error, 1)
	go func() {
		_, err := pipeline.Run(t.Context(), Request{Language: "c"})
		first <- err
	}()
	<-entered
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := pipeline.Run(ctx, Request{Language: "c"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Run(canceled) error = %v, want context.Canceled", err)
	}
	close(release)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
}
