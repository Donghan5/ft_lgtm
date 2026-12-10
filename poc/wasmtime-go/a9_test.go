package sandbox

import (
	"sync"
	"testing"
	"time"

	"github.com/bytecodealliance/wasmtime-go/v51"
)

const spinnerCount = 12

func expectTimeout(t *testing.T, sandbox *Sandbox, module *wasmtime.Module) {
	t.Helper()
	began := time.Now()
	result := sandbox.Run(module)
	elapsed := time.Since(began)
	t.Logf("%s after %v", result.Outcome, elapsed)
	if result.Outcome != OutcomeTimedOut || elapsed > sandbox.limits.Execution+slack {
		t.Errorf("want timed-out within %v, got %s trap=%q", sandbox.limits.Execution+slack, result.Outcome, result.Trap)
	}
}

func TestA9Deadline(t *testing.T) {
	guests := []string{
		"spin", "spin_yield", "spin_random", "spin_memset", "spin_empty_write",
		"spin_stdin", "spin_vectors", "spin_constructor", "print_then_spin",
	}
	sandbox := newSandbox(t, specLimits())
	for _, guest := range guests {
		t.Run(guest, func(t *testing.T) {
			expectTimeout(t, sandbox, compileGuest(t, sandbox, guest))
		})
	}
}

func TestA9StartSectionLoop(t *testing.T) {
	sandbox := newSandbox(t, specLimits())
	wasm, err := wasmtime.Wat2Wasm(`(module (func $f (loop br 0)) (start $f) (func (export "_start")))`)
	if err != nil {
		t.Fatal(err)
	}
	module, err := sandbox.Compile(wasm)
	if err != nil {
		t.Fatal(err)
	}
	defer module.Close()
	expectTimeout(t, sandbox, module)
}

func TestA9ConcurrentSpinners(t *testing.T) {
	sandbox := newSandbox(t, specLimits())
	spin := compileGuest(t, sandbox, "spin")
	hello := compileGuest(t, sandbox, "hello")
	var group sync.WaitGroup
	for range spinnerCount {
		group.Add(1)
		go func() {
			defer group.Done()
			expectTimeout(t, sandbox, spin)
		}()
	}
	time.Sleep(specTimeout / 2)
	began := time.Now()
	result := sandbox.Run(hello)
	t.Logf("neighbour during %d spinners: %s in %v", spinnerCount, result.Outcome, time.Since(began))
	if result.Outcome != OutcomeExited {
		t.Errorf("neighbour outcome %s", result.Outcome)
	}
	group.Wait()
}

func TestTrapsLeaveHostAlive(t *testing.T) {
	cases := []struct {
		guest   string
		outcome Outcome
	}{
		{"recurse", OutcomeTrapped},
		{"divide_zero", OutcomeTrapped},
		{"out_of_bounds", OutcomeTrapped},
		{"abort", OutcomeTrapped},
		{"exit3", OutcomeExited},
		{"malloc20", OutcomeExited},
		{"static20", OutcomeRefused},
		{"hello", OutcomeExited},
	}
	sandbox := newSandbox(t, specLimits())
	for _, test := range cases {
		result := sandbox.Run(compileGuest(t, sandbox, test.guest))
		t.Logf("%s: %s exit=%d trap=%q stdout=%q", test.guest, result.Outcome, result.ExitCode, result.Trap, result.Stdout)
		if result.Outcome != test.outcome {
			t.Errorf("%s: want %s", test.guest, test.outcome)
		}
	}
}
