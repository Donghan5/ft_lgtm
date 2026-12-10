package sandbox

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bytecodealliance/wasmtime-go/v51"
)

const (
	outputCap   = 10240
	memoryCap   = 10485760
	epochTick   = 10 * time.Millisecond
	specTimeout = 5 * time.Second
	slack       = 500 * time.Millisecond
)

func specLimits() Limits {
	return Limits{MemoryBytes: memoryCap, OutputBytes: outputCap, Execution: specTimeout, EpochTick: epochTick}
}

func shortLimits() Limits {
	limits := specLimits()
	limits.Execution = time.Second
	return limits
}

func newSandbox(t *testing.T, limits Limits) *Sandbox {
	t.Helper()
	sandbox, err := New(limits)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sandbox.Close)
	return sandbox
}

func readGuest(t *testing.T, name string) []byte {
	t.Helper()
	wasm, err := os.ReadFile(filepath.Join(os.Getenv("GUEST_DIR"), name+".wasm"))
	if err != nil {
		t.Fatal(err)
	}
	return wasm
}

func compileGuest(t *testing.T, sandbox *Sandbox, name string) *wasmtime.Module {
	t.Helper()
	module, err := sandbox.Compile(readGuest(t, name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(module.Close)
	return module
}

func statusKilobytes(t *testing.T, field string) int {
	t.Helper()
	status, err := os.ReadFile("/proc/self/status")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(status), "\n") {
		value, found := strings.CutPrefix(line, field+":")
		if !found {
			continue
		}
		kilobytes, err := strconv.Atoi(strings.Fields(value)[0])
		if err != nil {
			t.Fatal(err)
		}
		return kilobytes
	}
	t.Fatalf("no %s in /proc/self/status", field)
	return 0
}
