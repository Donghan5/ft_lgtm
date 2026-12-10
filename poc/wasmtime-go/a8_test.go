package sandbox

import (
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/bytecodealliance/wasmtime-go/v51"
)

func TestA8OutputCap(t *testing.T) {
	cases := []struct {
		guest   string
		outcome Outcome
		stdout  int
		stderr  int
	}{
		{"hello", OutcomeExited, 13, 0},
		{"exact_cap", OutcomeExited, outputCap, 0},
		{"cap_plus_one", OutcomeOutputExceeded, outputCap, 0},
		{"huge_write", OutcomeOutputExceeded, outputCap, 0},
		{"flood", OutcomeOutputExceeded, outputCap, 0},
		{"flood_both", OutcomeOutputExceeded, outputCap / 2, outputCap / 2},
	}
	sandbox := newSandbox(t, shortLimits())
	for _, test := range cases {
		t.Run(test.guest, func(t *testing.T) {
			module := compileGuest(t, sandbox, test.guest)
			began := time.Now()
			result := sandbox.Run(module)
			t.Logf("%s stdout=%d stderr=%d in %v", result.Outcome, len(result.Stdout), len(result.Stderr), time.Since(began))
			if result.Outcome != test.outcome || len(result.Stdout) != test.stdout || len(result.Stderr) != test.stderr {
				t.Errorf("want %s stdout=%d stderr=%d", test.outcome, test.stdout, test.stderr)
			}
		})
	}
}

func TestA8GuestVisibleBehaviour(t *testing.T) {
	sandbox := newSandbox(t, shortLimits())
	for _, guest := range []string{"bad_fd", "closed_stdout", "print_then_spin", "print_then_trap"} {
		result := sandbox.Run(compileGuest(t, sandbox, guest))
		t.Logf("%s: %s trap=%q stdout=%q stderr=%q", guest, result.Outcome, result.Trap, result.Stdout, result.Stderr)
	}
}

func fileBackedLinker(t *testing.T, engine *wasmtime.Engine) *wasmtime.Linker {
	t.Helper()
	linker := wasmtime.NewLinker(engine)
	t.Cleanup(linker.Close)
	if err := linker.DefineWasi(); err != nil {
		t.Fatal(err)
	}
	return linker
}

func runWithStdoutFile(t *testing.T, sandbox *Sandbox, linker *wasmtime.Linker, module *wasmtime.Module, path string) Result {
	t.Helper()
	store := wasmtime.NewStore(sandbox.engine)
	defer store.Close()
	wasi := wasmtime.NewWasiConfig()
	if err := wasi.SetStdoutFile(path); err != nil {
		wasi.Close()
		t.Error(err)
		return Result{}
	}
	sandbox.restrict(store, wasi)
	return start(store, linker, module)
}

func TestA8CandidateRegularFile(t *testing.T) {
	sandbox := newSandbox(t, shortLimits())
	module := compileGuest(t, sandbox, "flood")
	path := filepath.Join(t.TempDir(), "stdout")
	result := runWithStdoutFile(t, sandbox, fileBackedLinker(t, sandbox.engine), module, path)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("regular file after a 1 s flood: %s, %d bytes written", result.Outcome, info.Size())
}

func TestA9BlockedHostCallOnFullPipe(t *testing.T) {
	sandbox := newSandbox(t, shortLimits())
	module := compileGuest(t, sandbox, "flood")
	linker := fileBackedLinker(t, sandbox.engine)
	path := filepath.Join(t.TempDir(), "fifo")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	reader, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	var tasks sync.WaitGroup
	defer tasks.Wait()
	defer closeReader(t, reader)
	finished := make(chan Result, 1)
	began := time.Now()
	tasks.Go(func() { finished <- runWithStdoutFile(t, sandbox, linker, module, path) })
	select {
	case result := <-finished:
		t.Logf("guest ended by itself after %v: %s", time.Since(began), result.Outcome)
	case <-time.After(4 * time.Second):
		t.Logf("still blocked %v after start, deadline was 1 s: epochs do not interrupt a blocked host call", time.Since(began))
	}
	tasks.Go(func() { drain(reader) })
	select {
	case result := <-finished:
		t.Logf("after draining: %s at %v", result.Outcome, time.Since(began))
	case <-time.After(5 * time.Second):
		t.Error("guest did not end after draining")
	}
}

func closeReader(t *testing.T, reader *os.File) {
	t.Helper()
	if err := reader.Close(); err != nil {
		t.Error(err)
	}
}

func drain(reader *os.File) {
	buffer := make([]byte, 1<<16)
	for {
		if _, err := reader.Read(buffer); err != nil {
			return
		}
	}
}
