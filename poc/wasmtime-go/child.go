package sandbox

import (
	"encoding/gob"
	"encoding/json"
	"fmt"
	"io"
	"syscall"
)

const ChildCommand = "wasm-child"

type stage string

const (
	stageInitialized stage = "initialized"
	stageFinished    stage = "finished"
)

type childRequest struct {
	Limits    Limits
	DataBytes uint64
	Wasm      []byte
}

type childEvent struct {
	Stage  stage
	Result Result
}

func RunChild(input io.Reader, output io.Writer) error {
	var request childRequest
	if err := gob.NewDecoder(input).Decode(&request); err != nil {
		return fmt.Errorf("read request: %w", err)
	}
	if err := restrictProcess(request.DataBytes); err != nil {
		return err
	}
	sandbox, err := New(request.Limits)
	if err != nil {
		return err
	}
	defer sandbox.Close()
	module, err := sandbox.Compile(request.Wasm)
	if err != nil {
		return fmt.Errorf("compile module: %w", err)
	}
	defer module.Close()
	events := json.NewEncoder(output)
	if err := events.Encode(childEvent{Stage: stageInitialized}); err != nil {
		return fmt.Errorf("report initialization: %w", err)
	}
	return events.Encode(childEvent{Stage: stageFinished, Result: sandbox.Run(module)})
}

func restrictProcess(dataBytes uint64) error {
	_, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, syscall.PR_SET_DUMPABLE, 0, 0)
	if errno != 0 {
		return fmt.Errorf("disable core dumps: %w", errno)
	}
	if err := syscall.Setrlimit(syscall.RLIMIT_DATA, &syscall.Rlimit{Cur: dataBytes, Max: dataBytes}); err != nil {
		return fmt.Errorf("limit memory: %w", err)
	}
	return nil
}
