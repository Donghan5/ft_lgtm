package sandbox

import (
	"context"
	"errors"
	"os"
	"runtime"
	"testing"
	"time"
)

const (
	childRounds       = 5
	childRunsPerRound = 300
	cancelledRuns     = 30
	cancelAfter       = 20 * time.Millisecond
	parentGrowthLimit = 2048
)

func openFiles(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func TestChildR4ParentStaysClean(t *testing.T) {
	runner := newRunner(specLimits())
	guests := map[string]Outcome{
		"hello": OutcomeExited, "flood": OutcomeOutputExceeded, "divide_zero": OutcomeTrapped,
		"exit3": OutcomeExited, "static20": OutcomeRefused,
	}
	wasm := map[string][]byte{"spin": readGuest(t, "spin")}
	for name := range guests {
		wasm[name] = readGuest(t, name)
	}
	executing := 0
	runRound := func() {
		for range childRunsPerRound / len(guests) {
			for name, want := range guests {
				run, err := runner.Run(context.Background(), wasm[name])
				if err != nil || run.Result.Outcome != want {
					t.Fatalf("%s: got %s (%v), want %s", name, run.Result.Outcome, err, want)
				}
			}
		}
		for range cancelledRuns {
			ctx, cancel := context.WithTimeout(context.Background(), cancelAfter)
			run, err := runner.Run(ctx, wasm["spin"])
			cancel()
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("want cancellation, got %v", err)
			}
			if run.Initialization > 0 {
				executing++
			}
		}
		requireNoChildren(t)
	}
	runRound()
	settle := func() (int, int, int) {
		runtime.GC()
		return nativeKilobytes(t), openFiles(t), runtime.NumGoroutine()
	}
	firstNative, firstFiles, firstGoroutines := settle()
	executing = 0
	for round := range childRounds {
		runRound()
		native, files, goroutines := settle()
		t.Logf("round %d: native %+d kB, files %d -> %d, goroutines %d -> %d", round+1,
			native-firstNative, firstFiles, files, firstGoroutines, goroutines)
		if native-firstNative > parentGrowthLimit || files > firstFiles || goroutines > firstGoroutines {
			t.Error("parent keeps resources after its children exited")
		}
	}
	t.Logf("%d of %d cancelled runs were cancelled after initialization", executing, childRounds*cancelledRuns)
	if executing == 0 {
		t.Error("no run was cancelled after initialization")
	}
}
