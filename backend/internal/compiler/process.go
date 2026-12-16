package compiler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"syscall"
	"time"
)

// selfExecutable re-executes the backend binary as the helper (rules/security.md B4).
const selfExecutable = "/proc/self/exe"

// stepConfig is how compiler steps are started.
type stepConfig struct {
	Environment []string
	OutputLimit int
	WaitDelay   time.Duration
}

// stepStatus is how a compiler step ended.
type stepStatus struct {
	exitCode int
	signaled bool
	output   []byte
}

func (s stepStatus) succeeded() bool {
	return !s.signaled && s.exitCode == 0
}

// stepEnvironment is the whole environment of a compiler step: the common part and the language's fixed additions
// (rules/security.md B2).
func stepEnvironment(language []string) []string {
	return append([]string{"PATH=/nonexistent", "LC_ALL=C"}, language...)
}

// runStep runs one compiler step through the helper in its own process group, in the workspace. On cancellation the
// whole group is killed and reaped (rules/clean-code.md R3), and the context's cause is returned.
func runStep(ctx context.Context, step stepConfig, workspace string, spec stepSpec) (stepStatus, error) {
	encoded, err := json.Marshal(spec)
	if err != nil {
		return stepStatus{}, fmt.Errorf("encode step: %w", err)
	}
	output := newCappedBuffer(step.OutputLimit)
	command := exec.CommandContext(ctx, selfExecutable, HelperCommand)
	command.Stdin = bytes.NewReader(encoded)
	command.Dir = workspace
	command.Env = stepEnvironment(step.Environment)
	command.Stdout = output
	command.Stderr = output
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }
	command.WaitDelay = step.WaitDelay
	err = command.Run()
	if groupErr := endGroup(command); groupErr != nil {
		return stepStatus{}, errors.Join(err, groupErr)
	}
	if ctx.Err() != nil {
		return stepStatus{}, context.Cause(ctx)
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return stepStatus{}, fmt.Errorf("run compiler step: %w", err)
	}
	status := stepStatus{exitCode: command.ProcessState.ExitCode(), output: output.Bytes()}
	if wait, isWaitStatus := command.ProcessState.Sys().(syscall.WaitStatus); isWaitStatus {
		status.signaled = wait.Signaled()
	}
	return status, nil
}

// endGroup kills and reaps what a step left in its process group. A compiler that is killed while its linker runs
// orphans the linker; the backend is PID 1 of its container, so the orphan becomes its child and would stay a zombie.
// Wait4 finds nothing when another process is the reaper.
func endGroup(command *exec.Cmd) error {
	if command.ProcessState == nil || command.ProcessState.Success() {
		return nil
	}
	group := -command.Process.Pid
	if err := syscall.Kill(group, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("kill compiler group: %w", err)
	}
	for {
		_, err := syscall.Wait4(group, nil, 0, nil)
		switch {
		case errors.Is(err, syscall.ECHILD):
			return nil
		case err != nil && !errors.Is(err, syscall.EINTR):
			return fmt.Errorf("reap compiler group: %w", err)
		}
	}
}
