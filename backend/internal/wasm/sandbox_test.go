//go:build integration

package wasm

import (
	"testing"
	"time"

	"github.com/bytecodealliance/wasmtime-go/v51"
)

func newTestSandbox(t *testing.T) *sandbox {
	t.Helper()
	box, err := newSandbox(Limits{MemoryBytes: 10 << 20, OutputBytes: 64, Execution: time.Second, EpochTick: 10 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(box.Close)
	return box
}

func compileWat(t *testing.T, box *sandbox, text string) (*wasmtime.Module, error) {
	t.Helper()
	binary, err := wasmtime.Wat2Wasm(text)
	if err != nil {
		t.Fatal(err)
	}
	return box.compile(binary)
}

func TestSandboxRefusesModulesOverTheStoreLimits(t *testing.T) {
	box := newTestSandbox(t)
	tests := map[string]string{
		"memory over 10 MiB": `(module (memory 161) (func (export "_start")))`,
		"table elements":     `(module (table 10001 funcref) (func (export "_start")))`,
		"second table":       `(module (table 1 funcref) (table 1 funcref) (func (export "_start")))`,
	}
	for name, text := range tests {
		t.Run(name, func(t *testing.T) {
			module, err := compileWat(t, box, text)
			if err != nil {
				t.Fatal(err)
			}
			defer module.Close()
			if got := box.run(module, nil); got.Ending != endingRefused {
				t.Fatalf("ending %d, want refused", got.Ending)
			}
		})
	}
	module, err := compileWat(t, box, `(module (memory 160) (table 10000 funcref) (func (export "_start")))`)
	if err != nil {
		t.Fatal(err)
	}
	defer module.Close()
	if got := box.run(module, nil); got.Ending != endingExited {
		t.Fatalf("module at the limits: ending %d, want exited", got.Ending)
	}
}

// TestSandboxCompilesWithWinch guards the numeric strategyWinch across Wasmtime upgrades: Cranelift accepts the GC
// proposal's i31 references, Winch does not.
func TestSandboxCompilesWithWinch(t *testing.T) {
	module, err := compileWat(t, newTestSandbox(t), `(module (func (export "_start") (drop (ref.i31 (i32.const 1)))))`)
	if err == nil {
		module.Close()
		t.Fatal("a module that Winch does not support was compiled")
	}
	t.Log(err)
}

func TestSandboxRejectsThreads(t *testing.T) {
	box := newTestSandbox(t)
	module, err := compileWat(t, box, `(module (memory 1 1 shared) (func (export "_start")))`)
	if err == nil {
		module.Close()
		t.Fatal("a module with shared memory compiled; threads must be disabled")
	}
}
