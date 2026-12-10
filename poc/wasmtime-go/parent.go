package sandbox

import (
	"bytes"
	"context"
	"encoding/gob"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"syscall"
	"time"
)

const (
	maxChildReport = 64 << 10
	pipeCloseDelay = time.Second
)

var (
	ErrInitTimeout    = errors.New("initialization timed out")
	ErrExecutionStuck = errors.New("execution did not stop at its deadline")
	ErrExitStuck      = errors.New("child did not exit after its result")
	ErrChildFailed    = errors.New("child failed")
)

type Runner struct {
	Executable     string
	Limits         Limits
	DataBytes      uint64
	Initialization time.Duration
	Grace          time.Duration
}

type ChildRun struct {
	Result         Result
	Initialization time.Duration
	Execution      time.Duration
	PeakBytes      int64
}

type childProcess struct {
	command *exec.Cmd
	events  *json.Decoder
	kill    context.CancelCauseFunc
}

func (r Runner) Run(ctx context.Context, wasm []byte) (ChildRun, error) {
	ctx, kill := context.WithCancelCause(ctx)
	defer kill(nil)
	began := time.Now()
	child, err := r.start(ctx, kill, wasm)
	if err != nil {
		return ChildRun{}, err
	}
	run, err := r.follow(child, began)
	if err != nil {
		kill(err)
	}
	waitErr := child.exit(r.Grace)
	if usage, isRusage := child.command.ProcessState.SysUsage().(*syscall.Rusage); isRusage {
		run.PeakBytes = usage.Maxrss * 1024
	}
	return run, describe(context.Cause(ctx), waitErr)
}

func describe(cause, waitErr error) error {
	if cause == nil && waitErr == nil {
		return nil
	}
	if cause == nil {
		cause = ErrChildFailed
	}
	return errors.Join(cause, waitErr)
}

func (r Runner) start(ctx context.Context, kill context.CancelCauseFunc, wasm []byte) (*childProcess, error) {
	var request bytes.Buffer
	err := gob.NewEncoder(&request).Encode(childRequest{Limits: r.Limits, DataBytes: r.DataBytes, Wasm: wasm})
	if err != nil {
		return nil, fmt.Errorf("encode request: %w", err)
	}
	command := exec.CommandContext(ctx, r.Executable, ChildCommand)
	command.Env = []string{}
	command.Stdin = &request
	command.WaitDelay = pipeCloseDelay
	output, err := command.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("open child output: %w", err)
	}
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("start child: %w", err)
	}
	return &childProcess{command, json.NewDecoder(io.LimitReader(output, maxChildReport)), kill}, nil
}

func (r Runner) follow(child *childProcess, began time.Time) (ChildRun, error) {
	var run ChildRun
	if _, err := child.await(stageInitialized, r.Initialization, ErrInitTimeout); err != nil {
		return run, err
	}
	initialized := time.Now()
	run.Initialization = initialized.Sub(began)
	event, err := child.await(stageFinished, r.Limits.Execution+r.Grace, ErrExecutionStuck)
	if err != nil {
		return run, err
	}
	if !event.Result.Outcome.reportable() {
		return run, fmt.Errorf("%w: outcome %d", ErrChildFailed, event.Result.Outcome)
	}
	run.Execution = time.Since(initialized)
	run.Result = event.Result
	return run, nil
}

func (c *childProcess) exit(timeout time.Duration) error {
	timer := time.AfterFunc(timeout, func() { c.kill(ErrExitStuck) })
	err := c.command.Wait()
	if !timer.Stop() {
		return errors.Join(ErrExitStuck, err)
	}
	return err
}

func (c *childProcess) await(expected stage, timeout time.Duration, timeoutErr error) (childEvent, error) {
	timer := time.AfterFunc(timeout, func() { c.kill(timeoutErr) })
	var event childEvent
	err := c.events.Decode(&event)
	if !timer.Stop() {
		return childEvent{}, timeoutErr
	}
	if err != nil {
		return childEvent{}, errors.Join(ErrChildFailed, err)
	}
	if event.Stage != expected {
		return childEvent{}, fmt.Errorf("%w: unexpected stage %q", ErrChildFailed, event.Stage)
	}
	return event, nil
}
