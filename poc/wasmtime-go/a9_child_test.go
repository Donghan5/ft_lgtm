package sandbox

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bytecodealliance/wasmtime-go/v51"
)

const (
	memoryPages   = memoryCap / 65536
	maxVectors    = memoryCap / ioVectorSize
	resultAddress = 64
)

type hostCall struct {
	label     string
	function  string
	types     string
	arguments string
	first     int32
	repeated  int32
}

const (
	errnoInvalidSeek  = 70
	unexpectedErrno   = 99
	neighbourDeadline = slack
)

func allowedImports() map[string]bool {
	names := []string{
		"fd_write", "fd_read", "fd_close", "fd_seek", "fd_fdstat_get", "proc_exit", "args_get", "args_sizes_get",
		"environ_get", "environ_sizes_get", "clock_time_get", "clock_res_get", "random_get", "sched_yield",
	}
	allowed := make(map[string]bool, len(names))
	for _, name := range names {
		allowed[name] = true
	}
	return allowed
}

func allowedHostCalls() []hostCall {
	const result = resultAddress
	i32 := func(values ...int) string {
		var text strings.Builder
		for _, value := range values {
			fmt.Fprintf(&text, "(i32.const %d) ", value)
		}
		return text.String()
	}
	clock := func(id int) string { return i32(id) + "(i64.const 1) " + i32(result) }
	seek := func(fd int) string { return i32(fd) + "(i64.const 0) " + i32(0, result) }
	const four = "i32 i32 i32 i32"
	return []hostCall{
		{"write max vectors", "fd_write", four, i32(1, ioVectorSize, maxVectors-1, result), errnoSuccess, errnoSuccess},
		{"write max bad vectors", "fd_write", four, i32(1, 8, maxVectors, result), errnoFault, errnoFault},
		{"read stdin 10 MB", "fd_read", four, i32(0, 0, 1, result), errnoSuccess, errnoSuccess},
		{"read stdin max vectors", "fd_read", four, i32(0, 0, maxVectors, result), errnoSuccess, errnoSuccess},
		{"read stdout", "fd_read", four, i32(1, 0, 1, result), errnoBadFD, errnoBadFD},
		{"read unknown fd", "fd_read", four, i32(3, 0, 1, result), errnoBadFD, errnoBadFD},
		{"close stdin", "fd_close", "i32", i32(0), errnoSuccess, errnoBadFD},
		{"close stdout", "fd_close", "i32", i32(1), errnoSuccess, errnoBadFD},
		{"seek stdin", "fd_seek", "i32 i64 i32 i32", seek(0), errnoInvalidSeek, errnoInvalidSeek},
		{"seek stdout", "fd_seek", "i32 i64 i32 i32", seek(1), errnoInvalidSeek, errnoInvalidSeek},
		{"fdstat stdin", "fd_fdstat_get", "i32 i32", i32(0, result), errnoSuccess, errnoSuccess},
		{"fdstat stdout", "fd_fdstat_get", "i32 i32", i32(1, result), errnoSuccess, errnoSuccess},
		{"args", "args_get", "i32 i32", i32(result, 2*result), errnoSuccess, errnoSuccess},
		{"args sizes", "args_sizes_get", "i32 i32", i32(result, 2*result), errnoSuccess, errnoSuccess},
		{"environ", "environ_get", "i32 i32", i32(result, 2*result), errnoSuccess, errnoSuccess},
		{"environ sizes", "environ_sizes_get", "i32 i32", i32(result, 2*result), errnoSuccess, errnoSuccess},
		{"clock realtime", "clock_time_get", "i32 i64 i32", clock(0), errnoSuccess, errnoSuccess},
		{"clock monotonic", "clock_time_get", "i32 i64 i32", clock(1), errnoSuccess, errnoSuccess},
		{"clock resolution", "clock_res_get", "i32 i32", i32(1, result), errnoSuccess, errnoSuccess},
		{"random 10 MB", "random_get", "i32 i32", i32(0, memoryCap), errnoSuccess, errnoSuccess},
		{"yield", "sched_yield", "", "", errnoSuccess, errnoSuccess},
	}
}

func (c hostCall) module(t *testing.T, body string) []byte {
	t.Helper()
	if !allowedImports()[c.function] {
		t.Fatalf("import outside I1: %s", c.function)
	}
	parameters := ""
	if c.types != "" {
		parameters = "(param " + c.types + ")"
	}
	text := fmt.Sprintf(`(module
		(import %q "proc_exit" (func $exit (param i32)))
		(import %q %q (func $call %s (result i32)))
		(memory (export "memory") %d)
		(data (i32.const 0) "\00\00\00\00\00\00\a0\00")
		(func (export "_start") %s))`,
		wasiModule, wasiModule, c.function, parameters, memoryPages, fmt.Sprintf(body, c.arguments))
	wasm, err := wasmtime.Wat2Wasm(text)
	if err != nil {
		t.Fatal(err)
	}
	return wasm
}

func (c hostCall) once(t *testing.T) []byte {
	return c.module(t, "(call $exit (call $call %[1]s))")
}

func (c hostCall) forever(t *testing.T) []byte {
	check := func(errno int32) string {
		return fmt.Sprintf("(if (i32.ne (call $call %%[1]s) (i32.const %d)) (then (call $exit (i32.const %d))))", errno, unexpectedErrno)
	}
	return c.module(t, check(c.first)+"(loop $again "+check(c.repeated)+"(br $again))")
}

func expectChildTimeout(t *testing.T, runner Runner, label string, wasm []byte) ChildRun {
	t.Helper()
	run, err := runner.Run(context.Background(), wasm)
	t.Logf("%-24s %-15s execution=%v peak=%d MB", label, run.Result.Outcome, run.Execution, run.PeakBytes/megabyte)
	if err != nil || run.Result.Outcome != OutcomeTimedOut || run.Execution > specTimeout+slack {
		t.Errorf("%s: want timed-out within %v, got %s (%v)", label, specTimeout+slack, run.Result.Outcome, err)
	}
	return run
}

func TestChildA9AllAllowedImportsHaveFixtures(t *testing.T) {
	missing := allowedImports()
	delete(missing, "proc_exit")
	for _, call := range allowedHostCalls() {
		delete(missing, call.function)
	}
	if len(missing) > 0 {
		t.Errorf("I1 imports without a fixture: %v", missing)
	}
}

func TestChildA9HostCallReturns(t *testing.T) {
	runner := newRunner(specLimits())
	for _, call := range allowedHostCalls() {
		run, err := runner.Run(context.Background(), call.once(t))
		t.Logf("%-24s %s errno=%d trap=%q execution=%v", call.label, run.Result.Outcome, run.Result.ExitCode, run.Result.Trap, run.Execution)
		if err != nil || run.Result.Outcome != OutcomeExited || run.Result.ExitCode != call.first || run.Execution > slack {
			t.Errorf("%s: want errno %d promptly, got %s errno=%d (%v)", call.label, call.first, run.Result.Outcome, run.Result.ExitCode, err)
		}
	}
	requireNoChildren(t)
}

func TestChildA9HostCallLoop(t *testing.T) {
	runner := newRunner(specLimits())
	for _, call := range allowedHostCalls() {
		expectChildTimeout(t, runner, call.label, call.forever(t))
	}
	requireNoChildren(t)
}

func TestChildA9Deadline(t *testing.T) {
	runner := newRunner(specLimits())
	guests := []string{
		"spin", "spin_yield", "spin_random", "spin_memset", "spin_empty_write",
		"spin_stdin", "spin_vectors", "spin_constructor", "print_then_spin",
	}
	for _, guest := range guests {
		expectChildTimeout(t, runner, guest, readGuest(t, guest))
	}
	start, err := wasmtime.Wat2Wasm(`(module (func $f (loop br 0)) (start $f) (func (export "_start")))`)
	if err != nil {
		t.Fatal(err)
	}
	expectChildTimeout(t, runner, "start section", start)
	requireNoChildren(t)
}

func TestChildA9Concurrent(t *testing.T) {
	runner := newRunner(specLimits())
	for _, call := range allowedHostCalls() {
		if call.label != "random 10 MB" && call.label != "write max vectors" && call.label != "yield" {
			continue
		}
		wasm := call.forever(t)
		var group sync.WaitGroup
		launched := time.Now()
		started, ended := make([]time.Time, spinnerCount), make([]time.Time, spinnerCount)
		for spinner := range spinnerCount {
			group.Go(func() {
				run := expectChildTimeout(t, runner, call.label, wasm)
				started[spinner] = time.Now().Add(-run.Execution)
				ended[spinner] = launched.Add(run.Execution)
			})
		}
		time.Sleep(specTimeout / 2)
		began := time.Now()
		run, err := runner.Run(context.Background(), readGuest(t, "hello"))
		finished := time.Now()
		t.Logf("neighbour during %d x %s: %s in %v", spinnerCount, call.label, run.Result.Outcome, finished.Sub(began))
		if err != nil || run.Result.Outcome != OutcomeExited || finished.Sub(began) > neighbourDeadline {
			t.Errorf("neighbour: %s in %v (%v)", run.Result.Outcome, finished.Sub(began), err)
		}
		group.Wait()
		for spinner := range spinnerCount {
			if started[spinner].After(began) || ended[spinner].Before(finished) {
				t.Errorf("%s: spinner %d did not overlap the neighbour", call.label, spinner)
			}
		}
	}
	requireNoChildren(t)
}
