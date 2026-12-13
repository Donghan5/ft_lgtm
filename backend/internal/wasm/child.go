package wasm

import (
	"encoding/gob"
	"encoding/json"
	"fmt"
	"io"
	"syscall"
)

// ChildCommand is the subcommand under which the backend binary re-executes itself to compile and run one module
// (application.md §5: process isolation).
const ChildCommand = "wasm-child"

type stage string

const (
	stageInitialized stage = "initialized"
	stageFinished    stage = "finished"
)

type childRequest struct {
	Limits    Limits
	DataBytes uint64
	Module    []byte
}

type childEvent struct {
	Stage stage
	Run   guestRun
}

// RunChild reads one request from input, reports "initialized" once the module is compiled, then reports the run.
// The parent measures both stages from the arrival time of the reports.
func RunChild(input io.Reader, output io.Writer) error {
	var request childRequest
	if err := gob.NewDecoder(input).Decode(&request); err != nil {
		return fmt.Errorf("read request: %w", err)
	}
	if err := restrictProcess(request.DataBytes); err != nil {
		return err
	}
	box, err := newSandbox(request.Limits)
	if err != nil {
		return err
	}
	defer box.Close()
	module, err := box.compile(request.Module)
	if err != nil {
		return fmt.Errorf("compile module: %w", err)
	}
	defer module.Close()
	events := json.NewEncoder(output)
	if err := events.Encode(childEvent{Stage: stageInitialized}); err != nil {
		return fmt.Errorf("report initialization: %w", err)
	}
	if err := events.Encode(childEvent{Stage: stageFinished, Run: box.run(module)}); err != nil {
		return fmt.Errorf("report run: %w", err)
	}
	return nil
}

// restrictProcess disables core dumps and caps the child's data segment (application.md §5: child process memory).
func restrictProcess(dataBytes uint64) error {
	if _, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, syscall.PR_SET_DUMPABLE, 0, 0); errno != 0 {
		return fmt.Errorf("disable core dumps: %w", errno)
	}
	if err := syscall.Setrlimit(syscall.RLIMIT_DATA, &syscall.Rlimit{Cur: dataBytes, Max: dataBytes}); err != nil {
		return fmt.Errorf("limit memory: %w", err)
	}
	return nil
}
