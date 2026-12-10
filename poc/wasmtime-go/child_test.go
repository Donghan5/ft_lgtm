package sandbox

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sync"
	"syscall"
	"testing"
	"time"
)

const (
	childDataBytes    = 256 * megabyte
	childGrace        = time.Second
	childVariable     = "POC_CHILD"
	concurrentAttacks = 6
	reportScript      = `echo '{"Stage":"initialized"}{"Stage":"finished","Result":{"Outcome":1}}'; `
)

func newRunner(limits Limits) Runner {
	executable := os.Getenv(childVariable)
	if executable == "" {
		executable = "/proc/self/exe"
	}
	return Runner{executable, limits, childDataBytes, initTimeout, childGrace}
}

func readGenerated(t *testing.T, name string) []byte {
	t.Helper()
	wasm, err := os.ReadFile(generatedModule(name))
	if err != nil {
		t.Fatal(err)
	}
	return wasm
}

func requireNoChildren(t *testing.T) {
	t.Helper()
	pid, err := syscall.Wait4(-1, nil, syscall.WNOHANG, nil)
	if !errors.Is(err, syscall.ECHILD) {
		t.Errorf("child left behind: pid=%d err=%v", pid, err)
	}
}

func TestChildMatchesInProcess(t *testing.T) {
	inProcess := newSandbox(t, shortLimits())
	runner := newRunner(shortLimits())
	guests := []string{"hello", "exit3", "abort", "recurse", "divide_zero", "out_of_bounds", "malloc20", "static20",
		"exact_cap", "cap_plus_one", "flood", "flood_both", "huge_write", "spin", "spin_constructor", "spin_stdin",
		"print_then_spin", "print_then_trap"}
	for _, name := range guests {
		expected := inProcess.Run(compileGuest(t, inProcess, name))
		run, err := runner.Run(context.Background(), readGuest(t, name))
		t.Logf("%-17s %-15s init=%v execution=%v", name, run.Result.Outcome, run.Initialization, run.Execution)
		if err != nil || !sameResult(run.Result, expected) {
			t.Errorf("%s: got %+v (%v), want %+v", name, run.Result, err, expected)
		}
	}
	requireNoChildren(t)
}

func sameResult(got, want Result) bool {
	if want.Outcome == OutcomeTimedOut || want.Outcome == OutcomeOutputExceeded {
		return got.Outcome == want.Outcome && len(got.Stdout)+len(got.Stderr) == len(want.Stdout)+len(want.Stderr)
	}
	got.Stdout, want.Stdout = append([]byte{}, got.Stdout...), append([]byte{}, want.Stdout...)
	got.Stderr, want.Stderr = append([]byte{}, got.Stderr...), append([]byte{}, want.Stderr...)
	return reflect.DeepEqual(got, want)
}

func TestChildLatency(t *testing.T) {
	runner := newRunner(specLimits())
	var total []time.Duration
	for range overheadSamples {
		began := time.Now()
		if _, err := runner.Run(context.Background(), readGuest(t, "hello")); err != nil {
			t.Fatal(err)
		}
		total = append(total, time.Since(began))
	}
	t.Logf("hello median %v", median(total))
}

func TestChildDataLimitSweep(t *testing.T) {
	for _, name := range []string{"hello", "malloc20", "functions12", "macro12-O2", "linear10000", "linear100000", "branch400000"} {
		wasm, err := os.ReadFile(filepath.Join(os.Getenv("GUEST_DIR"), name+".wasm"))
		if err != nil {
			wasm = readGenerated(t, name)
		}
		for _, megabytes := range []uint64{64, 96, 128, 192, 256, 384, 512, 1024} {
			runner := newRunner(shortLimits())
			runner.DataBytes = megabytes * megabyte
			run, err := runner.Run(context.Background(), wasm)
			t.Logf("%-13s wasm=%7d RLIMIT_DATA=%4d MB: %-8s init=%6.2fs peak=%4d MB err=%.110v", name, len(wasm),
				megabytes, run.Result.Outcome, run.Initialization.Seconds(), run.PeakBytes/megabyte, err)
		}
	}
}

func TestChildMemoryIsCapped(t *testing.T) {
	run, err := newRunner(specLimits()).Run(context.Background(), readGenerated(t, "branch400000"))
	t.Logf("peak=%d MB err=%v", run.PeakBytes/megabyte, err)
	var exit *exec.ExitError
	if !errors.Is(err, ErrChildFailed) || !errors.As(err, &exit) || exit.Sys().(syscall.WaitStatus).CoreDump() || run.PeakBytes > childDataBytes+128*megabyte {
		t.Error("memory was not capped")
	}
	requireNoChildren(t)
}

func TestChildInitTimeout(t *testing.T) {
	runner := newRunner(specLimits())
	runner.Initialization = time.Second
	began := time.Now()
	_, err := runner.Run(context.Background(), readGenerated(t, "branch10000"))
	t.Logf("%v after %v", err, time.Since(began))
	if !errors.Is(err, ErrInitTimeout) || time.Since(began) > runner.Initialization+slack {
		t.Error("initialization was not stopped in time")
	}
	requireNoChildren(t)
}

func TestChildStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), slack)
	defer cancel()
	began := time.Now()
	_, err := newRunner(specLimits()).Run(ctx, readGuest(t, "spin"))
	t.Logf("%v after %v", err, time.Since(began))
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(began) > 2*slack {
		t.Error("cancellation did not stop the child")
	}
	requireNoChildren(t)
}

func TestChildMisbehaviour(t *testing.T) {
	cases := map[string]struct {
		script string
		want   error
	}{
		"endless garbage":    {"exec yes", ErrChildFailed},
		"oversized report":   {`printf '{"Stage":"'; exec yes`, ErrChildFailed},
		"silent exit":        {"exit 0", ErrChildFailed},
		"stops after result": {reportScript + "exec sleep 60", ErrExitStuck},
		"fails after result": {reportScript + "exit 3", ErrChildFailed},
		"no result":          {`echo '{"Stage":"initialized"}{"Stage":"finished"}'`, ErrChildFailed},
		"unknown result":     {`echo '{"Stage":"initialized"}{"Stage":"finished","Result":{"Outcome":99}}'`, ErrChildFailed},
		"skips a stage":      {`echo '{"Stage":"finished"}'`, ErrChildFailed},
		"hangs at the end":   {`echo '{"Stage":"initialized"}'; exec sleep 60`, ErrExecutionStuck},
		"hangs at the start": {"exec sleep 60", ErrInitTimeout},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			script := filepath.Join(t.TempDir(), "child")
			if err := os.WriteFile(script, []byte("#!/bin/sh\nPATH=/usr/bin:/bin\n"+testCase.script+"\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			runner := newRunner(shortLimits())
			runner.Executable, runner.Initialization = script, time.Second
			_, err := runner.Run(context.Background(), readGuest(t, "hello"))
			if !errors.Is(err, testCase.want) {
				t.Errorf("got %v, want %v", err, testCase.want)
			}
			requireNoChildren(t)
		})
	}
}

func TestChildAttacksDoNotAffectOthers(t *testing.T) {
	runner := newRunner(specLimits())
	bomb, hello := readGenerated(t, "branch400000"), readGuest(t, "hello")
	var attacks sync.WaitGroup
	for range concurrentAttacks {
		attacks.Go(func() {
			if _, err := runner.Run(context.Background(), bomb); err == nil {
				t.Error("attack finished normally")
			}
		})
	}
	time.Sleep(slack)
	began := time.Now()
	run, err := runner.Run(context.Background(), hello)
	t.Logf("hello during %d attacks: %v (%v)", concurrentAttacks, time.Since(began), err)
	if err != nil || run.Result.Outcome != OutcomeExited {
		t.Errorf("ordinary program failed: %v", err)
	}
	attacks.Wait()
	requireNoChildren(t)
}
