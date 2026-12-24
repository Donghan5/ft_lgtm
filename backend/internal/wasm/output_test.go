package wasm

import "testing"

func TestFailedWriteLeavesTheOutputUnchanged(t *testing.T) {
	memory := make([]byte, 17)
	memory[0], memory[4] = 16, 1
	memory[8], memory[12] = 17, 1
	memory[16] = 'x'
	output := newCappedOutput(64)
	if _, errno, _ := appendVectors(output, memory, stdoutFD, 0, 2); errno != errnoFault || len(output.stdout) != 0 {
		t.Fatalf("errno = %d, stdout = %q; want %d and no output", errno, output.stdout, errnoFault)
	}
	if total, errno, withinCap := appendVectors(output, memory, stdoutFD, 0, 1); total != 1 || errno != errnoSuccess ||
		!withinCap || string(output.stdout) != "x" {
		t.Fatalf("appendVectors() = %d, %d, %v with stdout %q; want one byte written", total, errno, withinCap, output.stdout)
	}
}
