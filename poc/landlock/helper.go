package landlock

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"

	"golang.org/x/sys/unix"
)

const HelperCommand = "compile-helper"

type Limits struct {
	CPUSeconds   uint64
	AddressBytes uint64
	DataBytes    uint64
	FileBytes    uint64
	OpenFiles    uint64
	Processes    uint64
}

type Spec struct {
	Rules    []Rule
	Landlock bool
	Limits   Limits
	Argv     []string
}

func RunHelper(encoded string) error {
	var spec Spec
	if err := json.Unmarshal([]byte(encoded), &spec); err != nil {
		return fmt.Errorf("read spec: %w", err)
	}
	if len(spec.Argv) == 0 {
		return errors.New("spec has no command")
	}
	runtime.LockOSThread()
	if spec.Landlock {
		if err := restrictThread(spec.Rules); err != nil {
			return err
		}
	}
	if err := applyLimits(spec.Limits); err != nil {
		return err
	}
	return fmt.Errorf("exec %s: %w", spec.Argv[0], unix.Exec(spec.Argv[0], spec.Argv, os.Environ()))
}

// Zero leaves a limit unchanged. RLIMIT_AS comes last because the Go runtime itself may still map memory.
func applyLimits(limits Limits) error {
	for _, limit := range []struct {
		name     string
		resource int
		value    uint64
	}{
		{"cpu", unix.RLIMIT_CPU, limits.CPUSeconds},
		{"file size", unix.RLIMIT_FSIZE, limits.FileBytes},
		{"open files", unix.RLIMIT_NOFILE, limits.OpenFiles},
		{"processes", unix.RLIMIT_NPROC, limits.Processes},
		{"data", unix.RLIMIT_DATA, limits.DataBytes},
		{"address space", unix.RLIMIT_AS, limits.AddressBytes},
	} {
		if limit.value == 0 {
			continue
		}
		if err := unix.Setrlimit(limit.resource, &unix.Rlimit{Cur: limit.value, Max: limit.value}); err != nil {
			return fmt.Errorf("limit %s: %w", limit.name, err)
		}
	}
	return nil
}
