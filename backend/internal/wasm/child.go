package wasm

import (
	"encoding/gob"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"

	"github.com/bytecodealliance/wasmtime-go/v51"
)

// ChildCommand is the subcommand under which the backend binary re-executes itself to compile and run one module
// (application.md §5: process isolation).
const ChildCommand = "wasm-child"

// profileDescriptor is the child's end of the profile pipe: the first of exec.Cmd.ExtraFiles.
const profileDescriptor = 3

type stage string

const (
	stageInitialized stage = "initialized"
	stageFinished    stage = "finished"
)

type childRequest struct {
	Limits    Limits
	DataBytes uint64
	Profiling bool
	Module    []byte
}

type childEvent struct {
	Stage stage
	Run   guestRun
}

// RunChild reads one request from input, reports "initialized" once the module is compiled, then reports the run.
// The parent measures both stages from the arrival time of the reports. The raw profile follows the report on a pipe of
// its own, so losing it cannot lose the result (application.md §10).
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
	if !request.Profiling {
		return reportRun(output, box, module, nil)
	}
	// Without a profiler the guest still runs; the error ends the child after its report and loses only the profile.
	profiler, profilerErr := newGuestProfiler(box.engine, module, request.Limits.EpochTick)
	if profilerErr != nil {
		return errors.Join(reportRun(output, box, module, nil), profilerErr)
	}
	defer profiler.Close()
	if err := reportRun(output, box, module, profiler); err != nil {
		return err
	}
	return sendProfile(profiler)
}

func reportRun(output io.Writer, box *sandbox, module *wasmtime.Module, profiler *guestProfiler) error {
	events := json.NewEncoder(output)
	if err := events.Encode(childEvent{Stage: stageInitialized}); err != nil {
		return fmt.Errorf("report initialization: %w", err)
	}
	if err := events.Encode(childEvent{Stage: stageFinished, Run: box.run(module, profiler)}); err != nil {
		return fmt.Errorf("report run: %w", err)
	}
	return nil
}

func sendProfile(profiler *guestProfiler) (err error) {
	output := os.NewFile(profileDescriptor, "profile")
	defer func() { err = errors.Join(err, output.Close()) }()
	return profiler.writeProfile(output)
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
