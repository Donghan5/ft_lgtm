package compiler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"

	"golang.org/x/sys/unix"
)

// HelperCommand is the subcommand under which the backend binary re-executes itself to restrict and exec a compiler
// step (rules/security.md B4, B5).
const HelperCommand = "compile-helper"

// HelperFailedStatus is the exit status of a helper that could not start the compiler.
const HelperFailedStatus = 125

// ProcessLimits are the compiler resource limits (application.md §4). RLIMIT_AS is not used (B4).
type ProcessLimits struct {
	CPUSeconds uint64
	DataBytes  uint64
	FileBytes  uint64
	OpenFiles  uint64
	Processes  uint64
}

type stepSpec struct {
	Rules  []pathRule
	Limits ProcessLimits
	Argv   []string
}

// RunHelper reads a step from input, restricts the current thread with Landlock and resource limits, then replaces
// the process with the compiler. It returns only on failure; the compiler is never started unrestricted.
func RunHelper(input io.Reader) error {
	var spec stepSpec
	if err := json.NewDecoder(input).Decode(&spec); err != nil {
		return fmt.Errorf("read step: %w", err)
	}
	if len(spec.Argv) == 0 {
		return errors.New("step has no command")
	}
	runtime.LockOSThread()
	if err := restrictThread(spec.Rules); err != nil {
		return fmt.Errorf("landlock: %w", err)
	}
	if err := applyLimits(spec.Limits); err != nil {
		return err
	}
	return fmt.Errorf("exec compiler: %w", unix.Exec(spec.Argv[0], spec.Argv, os.Environ()))
}

func applyLimits(limits ProcessLimits) error {
	for _, limit := range []struct {
		name     string
		resource int
		value    uint64
	}{
		{"cpu", unix.RLIMIT_CPU, limits.CPUSeconds},
		{"data", unix.RLIMIT_DATA, limits.DataBytes},
		{"file size", unix.RLIMIT_FSIZE, limits.FileBytes},
		{"open files", unix.RLIMIT_NOFILE, limits.OpenFiles},
		{"processes", unix.RLIMIT_NPROC, limits.Processes},
	} {
		if limit.value == 0 {
			return fmt.Errorf("limit %s is not configured", limit.name)
		}
		if err := unix.Setrlimit(limit.resource, &unix.Rlimit{Cur: limit.value, Max: limit.value}); err != nil {
			return fmt.Errorf("limit %s: %w", limit.name, err)
		}
	}
	return nil
}
