//go:build integration

package wasm

import (
	"errors"
	"testing"
)

func runWat(t *testing.T, box *sandbox, text string, profiled bool) (guestRun, *guestProfiler) {
	t.Helper()
	module, err := compileWat(t, box, text)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(module.Close)
	if !profiled {
		return box.run(module, nil), nil
	}
	profiler, err := newGuestProfiler(box.engine, module, box.limits.EpochTick)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(profiler.Close)
	result := box.run(module, profiler)
	if profiler.err != nil {
		t.Fatal(profiler.err)
	}
	return result, profiler
}

// TestProfilingKeepsTheSandbox runs one guest per limit with and without the profiler (rules/security.md I5,
// rules/testing.md PF6).
func TestProfilingKeepsTheSandbox(t *testing.T) {
	tests := map[string]struct {
		text   string
		ending ending
	}{
		"memory over 10 MiB":   {`(module (memory 161) (func (export "_start")))`, endingRefused},
		"growth over 10 MiB":   {`(module (memory 160) (func (export "_start") (if (i32.ne (memory.grow (i32.const 1)) (i32.const -1)) (then unreachable))))`, endingExited},
		"table elements":       {`(module (table 10001 funcref) (func (export "_start")))`, endingRefused},
		"second table":         {`(module (table 1 funcref) (table 1 funcref) (func (export "_start")))`, endingRefused},
		"denied import":        {`(module (import "env" "steal" (func)) (func (export "_start")))`, endingRefused},
		"endless loop":         {`(module (func (export "_start") (loop (br 0))))`, endingTimedOut},
		"endless start":        {`(module (func $f (loop (br 0))) (start $f) (func (export "_start")))`, endingTimedOut},
		"trap":                 {`(module (func (export "_start") unreachable))`, endingTrapped},
		"no entry point":       {`(module)`, endingTrapped},
		"output over the cap":  {outputLoop, endingOutputExceeded},
		"recursion of a guest": {`(module (func $f (export "_start") (call $f)))`, endingTrapped},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			plain, _ := runWat(t, newTestSandbox(t), test.text, false)
			profiled, _ := runWat(t, newTestSandbox(t), test.text, true)
			if plain.Ending != test.ending || profiled.Ending != test.ending || plain.Trap != profiled.Trap ||
				plain.ExitCode != profiled.ExitCode || string(plain.Stdout) != string(profiled.Stdout) {
				t.Fatalf("without profiler %+v, with profiler %+v; want ending %d", plain, profiled, test.ending)
			}
		})
	}
}

const outputLoop = `(module
  (import "wasi_snapshot_preview1" "fd_write" (func $write (param i32 i32 i32 i32) (result i32)))
  (memory (export "memory") 1) (data (i32.const 0) "\08\00\00\00\05\00\00\00hello")
  (func (export "_start") (loop (drop (call $write (i32.const 1) (i32.const 0) (i32.const 1) (i32.const 16))) (br 0))))`

func TestUsageReportsMemoryAndCounters(t *testing.T) {
	tests := map[string]struct {
		text        string
		allocations *guestAllocations
	}{
		"no counters": {`(module (memory (export "memory") 1) (func (export "_start") (drop (memory.grow (i32.const 2)))))`, nil},
		"struct": {`(module (memory (export "memory") 1) (global (export "__lgtm_allocations") i32 (i32.const 8))
			(func (export "_start") (drop (memory.grow (i32.const 2))) (i64.store (i32.const 8) (i64.const 3)) (i64.store (i32.const 16) (i64.const 90))))`,
			&guestAllocations{Count: 3, RequestedBytes: 90}},
		"struct outside the memory": {`(module (memory (export "memory") 1) (global (export "__lgtm_allocations") i32 (i32.const 196600))
			(func (export "_start") (drop (memory.grow (i32.const 2)))))`, nil},
		"negative address": {`(module (memory (export "memory") 1) (global (export "__lgtm_allocations") i32 (i32.const -8))
			(func (export "_start") (drop (memory.grow (i32.const 2)))))`, nil},
		"globals": {`(module (memory (export "memory") 1) (global (export "__lgtm_allocation_count") i64 (i64.const 4))
			(global (export "__lgtm_allocation_bytes") i64 (i64.const 50)) (func (export "_start") (drop (memory.grow (i32.const 2)))))`,
			&guestAllocations{Count: 4, RequestedBytes: 50}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			result, _ := runWat(t, newTestSandbox(t), test.text, true)
			usage := result.Usage
			if usage == nil || usage.InitialMemoryBytes != 1<<16 || usage.PeakMemoryBytes != 3<<16 {
				t.Fatalf("usage %+v, want 1 and 3 pages", usage)
			}
			if (usage.Allocations == nil) != (test.allocations == nil) ||
				(usage.Allocations != nil && *usage.Allocations != *test.allocations) {
				t.Fatalf("allocations %+v, want %+v", usage.Allocations, test.allocations)
			}
		})
	}
}

func TestSamplingStopsAtItsMemoryBound(t *testing.T) {
	box := newTestSandbox(t)
	module, err := compileWat(t, box, `(module (func (export "_start") (loop (br 0))))`)
	if err != nil {
		t.Fatal(err)
	}
	defer module.Close()
	profiler, err := newGuestProfiler(box.engine, module, box.limits.EpochTick)
	if err != nil {
		t.Fatal(err)
	}
	defer profiler.Close()
	profiler.sampleMemory = 0
	result := box.run(module, profiler)
	if result.Ending != endingTimedOut || result.Usage == nil || !result.Usage.Truncated {
		t.Fatalf("got ending %d, usage %+v; want the time limit and a truncated profile", result.Ending, result.Usage)
	}
}

func TestAFailedMeasurementLosesTheProfile(t *testing.T) {
	box := newTestSandbox(t)
	module, err := compileWat(t, box, `(module (func (export "_start") (loop (br 0))))`)
	if err != nil {
		t.Fatal(err)
	}
	defer module.Close()
	profiler, err := newGuestProfiler(box.engine, module, box.limits.EpochTick)
	if err != nil {
		t.Fatal(err)
	}
	defer profiler.Close()
	errMeasure, calls := errors.New("no measurement"), 0
	profiler.memoryInUse = func() (uint64, error) {
		if calls++; calls > 2 {
			return 0, errMeasure
		}
		return 0, nil
	}
	result := box.run(module, profiler)
	if result.Ending != endingTimedOut || result.Usage != nil || !errors.Is(profiler.err, errMeasure) {
		t.Fatalf("got ending %d, usage %+v, error %v; want the time limit and the error", result.Ending, result.Usage, profiler.err)
	}
}
