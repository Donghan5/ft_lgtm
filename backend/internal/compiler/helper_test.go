//go:build integration

package compiler

import (
	"bytes"
	"encoding/json"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

var procLimitsRules = []pathRule{
	{Path: "/usr", Access: accessExecTree},
	{Path: "/etc/ld.so.cache", Access: accessReadFile},
	{Path: "/proc", Access: accessReadTree},
}

func runTestHelper(t *testing.T, limits ProcessLimits) (string, int) {
	t.Helper()
	spec, err := json.Marshal(stepSpec{Rules: procLimitsRules, Limits: limits, Argv: []string{"/usr/bin/cat", "/proc/self/limits"}})
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), selfExecutable, HelperCommand)
	command.Env = []string{}
	command.Stdin = bytes.NewReader(spec)
	output, err := command.CombinedOutput()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return string(output), exitErr.ExitCode()
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(output), 0
}

// TestHelperAppliesEveryLimit covers rules/security.md B4: the compiler starts with each limit as soft and hard value.
func TestHelperAppliesEveryLimit(t *testing.T) {
	limits := ProcessLimits{CPUSeconds: 15, DataBytes: 1 << 30, FileBytes: 16 << 20, OpenFiles: 63, Processes: 65}
	output, status := runTestHelper(t, limits)
	if status != 0 {
		t.Fatalf("helper exit %d: %s", status, output)
	}
	want := map[string]uint64{
		"Max cpu time":   limits.CPUSeconds,
		"Max data size":  limits.DataBytes,
		"Max file size":  limits.FileBytes,
		"Max open files": limits.OpenFiles,
		"Max processes":  limits.Processes,
	}
	for name, value := range want {
		if !hasLimit(output, name, value) {
			t.Errorf("%s is not %d in:\n%s", name, value, output)
		}
	}
}

func TestHelperRefusesAnUnconfiguredLimit(t *testing.T) {
	output, status := runTestHelper(t, ProcessLimits{CPUSeconds: 15, DataBytes: 1 << 30, FileBytes: 16 << 20, OpenFiles: 64})
	if status != HelperFailedStatus || strings.Contains(output, "Max cpu time") {
		t.Fatalf("helper exit %d, output %q; want %d before the compiler starts", status, output, HelperFailedStatus)
	}
}

func hasLimit(limits, name string, value uint64) bool {
	for line := range strings.Lines(limits) {
		rest, found := strings.CutPrefix(line, name+" ")
		if !found {
			continue
		}
		fields := strings.Fields(rest)
		want := strconv.FormatUint(value, 10)
		return len(fields) >= 2 && fields[0] == want && fields[1] == want
	}
	return false
}
