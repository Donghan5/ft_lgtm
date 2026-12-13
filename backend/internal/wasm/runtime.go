package wasm

import (
	"bytes"
	"context"
	"encoding/gob"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"time"

	"ft_lgtm/backend/internal/run"
)

const (
	maxChildReport = 64 << 10
	maxChildStderr = 4 << 10
	// selfExecutable re-executes the backend binary as the wasm child (application.md §5).
	selfExecutable = "/proc/self/exe"
)

var (
	errInitTimeout    = errors.New("runtime initialization timed out")
	errExecutionStuck = errors.New("child missed its execution deadline")
	errExitStuck      = errors.New("child did not exit after its report")
	errChildFailed    = errors.New("wasm child failed")
)

// Config configures the WASI runtime adapter (application.md §5, §6.1).
type Config struct {
	Limits         Limits
	ChildDataBytes uint64
	Initialization time.Duration
	Grace          time.Duration
}

// Runtime runs each module in a new child process that it kills on initialization timeout, missed deadline or
// cancellation (A9, A10). It never creates Wasmtime objects itself (R4).
type Runtime struct {
	config Config
}

func NewRuntime(config Config) *Runtime {
	return &Runtime{config: config}
}

type childProcess struct {
	command *exec.Cmd
	events  *json.Decoder
	stderr  *childStderr
	kill    context.CancelCauseFunc
}

// childStderr keeps the start of the child's own error output (not the guest's) for the internal error log.
type childStderr struct {
	data []byte
}

func (s *childStderr) Write(chunk []byte) (int, error) {
	room := maxChildStderr - len(s.data)
	s.data = append(s.data, chunk[:min(len(chunk), max(room, 0))]...)
	return len(chunk), nil
}

// Execute implements run.Runtime.
func (r *Runtime) Execute(ctx context.Context, module []byte) (run.Execution, error) {
	ctx, kill := context.WithCancelCause(ctx)
	defer kill(nil)
	child, err := r.start(ctx, kill, module)
	if err != nil {
		return run.Execution{}, err
	}
	report, followErr := r.follow(child)
	if followErr != nil {
		kill(followErr)
	}
	exitErr := child.exit(r.config.Grace)
	if errors.Is(followErr, errExecutionStuck) {
		return run.Execution{}, &run.RuntimeError{Limit: run.LimitTime}
	}
	if followErr != nil {
		return run.Execution{}, errors.Join(context.Cause(ctx), exitErr)
	}
	if exitErr != nil {
		return run.Execution{}, errors.Join(errChildFailed, exitErr)
	}
	return toExecution(report)
}

func (r *Runtime) start(ctx context.Context, kill context.CancelCauseFunc, module []byte) (*childProcess, error) {
	var request bytes.Buffer
	encoder := gob.NewEncoder(&request)
	if err := encoder.Encode(childRequest{Limits: r.config.Limits, DataBytes: r.config.ChildDataBytes, Module: module}); err != nil {
		return nil, fmt.Errorf("encode child request: %w", err)
	}
	command := exec.CommandContext(ctx, selfExecutable, ChildCommand)
	command.Env = []string{}
	command.Stdin = &request
	command.WaitDelay = r.config.Grace
	stderr := &childStderr{}
	command.Stderr = stderr
	output, err := command.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("open child output: %w", err)
	}
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("start child: %w", err)
	}
	return &childProcess{
		command: command,
		events:  json.NewDecoder(io.LimitReader(output, maxChildReport)),
		stderr:  stderr,
		kill:    kill,
	}, nil
}

func (r *Runtime) follow(child *childProcess) (guestRun, error) {
	if _, err := child.await(stageInitialized, r.config.Initialization, errInitTimeout); err != nil {
		return guestRun{}, err
	}
	event, err := child.await(stageFinished, r.config.Limits.Execution+r.config.Grace, errExecutionStuck)
	if err != nil {
		return guestRun{}, err
	}
	if !event.Run.Ending.reportable() {
		return guestRun{}, fmt.Errorf("%w: ending %d", errChildFailed, event.Run.Ending)
	}
	return event.Run, nil
}

func (c *childProcess) await(expected stage, timeout time.Duration, timeoutErr error) (childEvent, error) {
	timer := time.AfterFunc(timeout, func() { c.kill(timeoutErr) })
	var event childEvent
	err := c.events.Decode(&event)
	if !timer.Stop() {
		return childEvent{}, timeoutErr
	}
	if err != nil {
		return childEvent{}, errors.Join(errChildFailed, err)
	}
	if event.Stage != expected {
		return childEvent{}, fmt.Errorf("%w: unexpected stage %q", errChildFailed, event.Stage)
	}
	return event, nil
}

func (c *childProcess) exit(timeout time.Duration) error {
	timer := time.AfterFunc(timeout, func() { c.kill(errExitStuck) })
	err := c.command.Wait()
	if !timer.Stop() {
		return errors.Join(errExitStuck, err)
	}
	if err != nil {
		return fmt.Errorf("wait for child: %w: %q", err, c.stderr.data)
	}
	return nil
}

// toExecution maps the child's report to the core's error kinds (rules/clean-architecture.md §3 ①).
func toExecution(report guestRun) (run.Execution, error) {
	execution := run.Execution{ExitCode: report.ExitCode, Stdout: report.Stdout, Stderr: report.Stderr}
	switch report.Ending {
	case endingExited:
		return execution, nil
	case endingTrapped:
		return run.Execution{}, &run.RuntimeError{Trap: report.Trap, Execution: execution}
	case endingTimedOut:
		return run.Execution{}, &run.RuntimeError{Limit: run.LimitTime, Execution: execution}
	case endingOutputExceeded:
		execution.Truncated = true
		return run.Execution{}, &run.RuntimeError{Limit: run.LimitOutput, Execution: execution}
	case endingRefused:
		return run.Execution{}, &run.RuntimeError{Limit: run.LimitMemory, Execution: execution}
	}
	return run.Execution{}, fmt.Errorf("%w: ending %d", errChildFailed, report.Ending)
}
