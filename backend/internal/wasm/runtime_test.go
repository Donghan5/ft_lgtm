package wasm

import (
	"errors"
	"math"
	"testing"

	"ft_lgtm/backend/internal/run"
)

func TestCappedOutputSharesTheCap(t *testing.T) {
	output := newCappedOutput(10)
	if !output.appendChunk(stdoutFD, []byte("hello")) || !output.appendChunk(stderrFD, []byte("err")) {
		t.Fatal("writes under the cap were refused")
	}
	if output.appendChunk(stdoutFD, []byte("world")) {
		t.Fatal("write over the shared cap was accepted")
	}
	if string(output.stdout) != "hellowo" || string(output.stderr) != "err" || !output.exceeded {
		t.Fatalf("stdout %q, stderr %q, exceeded %v", output.stdout, output.stderr, output.exceeded)
	}
}

func TestGuestSliceBounds(t *testing.T) {
	memory := make([]byte, 16)
	if _, inBounds := guestSlice(memory, 12, 4); !inBounds {
		t.Fatal("slice ending at the memory end rejected")
	}
	for _, test := range []struct {
		address uint32
		length  uint64
	}{{13, 4}, {math.MaxUint32, 1}, {0, math.MaxUint32 + 1}, {guestAddress(-1), 0}} {
		if _, inBounds := guestSlice(memory, test.address, test.length); inBounds {
			t.Errorf("guestSlice(%d, %d) accepted", test.address, test.length)
		}
	}
	if guestAddress(7) != 7 {
		t.Fatal("positive address changed")
	}
}

func TestToExecutionMapsEveryEnding(t *testing.T) {
	output := guestRun{Stdout: []byte("out"), Stderr: []byte("err")}
	tests := []struct {
		ending ending
		limit  run.Limit
		trap   string
	}{
		{endingTrapped, run.LimitNone, "unreachable"},
		{endingTimedOut, run.LimitTime, ""},
		{endingOutputExceeded, run.LimitOutput, ""},
		{endingRefused, run.LimitMemory, ""},
	}
	for _, test := range tests {
		report := output
		report.Ending, report.Trap = test.ending, test.trap
		_, err := toExecution(report)
		var runtimeErr *run.RuntimeError
		if !errors.As(err, &runtimeErr) || runtimeErr.Limit != test.limit || runtimeErr.Trap != test.trap ||
			string(runtimeErr.Execution.Stdout) != "out" || string(runtimeErr.Execution.Stderr) != "err" {
			t.Errorf("ending %d: error %v", test.ending, err)
			continue
		}
		if runtimeErr.Execution.Truncated != (test.ending == endingOutputExceeded) {
			t.Errorf("ending %d: truncated %v", test.ending, runtimeErr.Execution.Truncated)
		}
	}
}

func TestToExecutionReturnsExitsAndRejectsInvalidReports(t *testing.T) {
	execution, err := toExecution(guestRun{Ending: endingExited, ExitCode: 3, Stdout: []byte("x")})
	if err != nil || execution.ExitCode != 3 || string(execution.Stdout) != "x" {
		t.Fatalf("exited: %+v, %v", execution, err)
	}
	if _, err := toExecution(guestRun{}); !errors.Is(err, errChildFailed) {
		t.Fatalf("invalid ending: %v, want errChildFailed", err)
	}
}

func TestTrapNames(t *testing.T) {
	if trapName(255) != trapUnknown {
		t.Fatal("unknown trap code has a name")
	}
}
