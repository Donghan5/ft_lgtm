package sandbox

import (
	"runtime"
	"runtime/debug"
	"testing"

	"github.com/bytecodealliance/wasmtime-go/v51"
)

const (
	warmUpRuns   = 100
	measuredRuns = 1000
	rounds       = 4
)

func nativeKilobytes(t *testing.T) int {
	t.Helper()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return statusKilobytes(t, "VmRSS") - int(stats.Sys-stats.HeapReleased)/1024
}

func measureGrowth(t *testing.T, runOnce func()) {
	t.Helper()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	measureRounds(t, runOnce)
}

func measureRounds(t *testing.T, runOnce func()) {
	t.Helper()
	for range warmUpRuns {
		runOnce()
	}
	for round := range rounds {
		nativeBefore, mappedBefore := nativeKilobytes(t), statusKilobytes(t, "VmSize")
		for range measuredRuns {
			runOnce()
		}
		t.Logf("round %d, %d runs: native %+d kB, mapped %+d kB, goroutines %d", round+1, measuredRuns,
			nativeKilobytes(t)-nativeBefore, statusKilobytes(t, "VmSize")-mappedBefore, runtime.NumGoroutine())
	}
}

func compileAndRun(t *testing.T, sandbox *Sandbox, wasm []byte) {
	module, err := sandbox.Compile(wasm)
	if err != nil {
		t.Fatal(err)
	}
	defer module.Close()
	sandbox.Run(module)
}

func TestR4SharedEngine(t *testing.T) {
	for _, guest := range []string{"hello", "flood", "divide_zero", "exit3", "static20"} {
		t.Run(guest, func(t *testing.T) {
			sandbox := newSandbox(t, specLimits())
			wasm := readGuest(t, guest)
			measureGrowth(t, func() { compileAndRun(t, sandbox, wasm) })
		})
	}
}

func TestR4EnginePerRun(t *testing.T) {
	measureGrowth(t, runInFreshSandbox(t))
}

func TestR4EnginePerRunWithGC(t *testing.T) {
	measureRounds(t, runInFreshSandbox(t))
}

func TestR4SharedEngineWithGC(t *testing.T) {
	sandbox := newSandbox(t, specLimits())
	wasm := readGuest(t, "hello")
	measureRounds(t, func() { compileAndRun(t, sandbox, wasm) })
}

func runInFreshSandbox(t *testing.T) func() {
	wasm := readGuest(t, "hello")
	return func() {
		sandbox, err := New(specLimits())
		if err != nil {
			t.Fatal(err)
		}
		defer sandbox.Close()
		compileAndRun(t, sandbox, wasm)
	}
}

func TestR4ImportListing(t *testing.T) {
	sandbox := newSandbox(t, specLimits())
	module := compileGuest(t, sandbox, "hello")
	measureGrowth(t, func() {
		if len(module.Imports()) == 0 {
			t.Fatal("no imports")
		}
	})
}

func TestR4ControlWithoutModuleClose(t *testing.T) {
	sandbox := newSandbox(t, specLimits())
	wasm := readGuest(t, "hello")
	measureGrowth(t, func() {
		if _, err := sandbox.Compile(wasm); err != nil {
			t.Fatal(err)
		}
	})
}

func TestR4DoubleCloseAndUseAfterClose(t *testing.T) {
	sandbox := newSandbox(t, specLimits())
	module, err := wasmtime.NewModule(sandbox.engine, readGuest(t, "hello"))
	if err != nil {
		t.Fatal(err)
	}
	module.Close()
	module.Close()
	defer func() { t.Logf("use after close panics with %v", recover()) }()
	module.Imports()
	t.Error("use after close did not panic")
}
