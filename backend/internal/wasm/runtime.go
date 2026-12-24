package wasm

import (
	"bytes"
	"context"
	"encoding/gob"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"time"

	"ft_lgtm/backend/internal/run"
)

const (
	maxChildReport = 64 << 10
	maxChildStderr = 4 << 10
	selfExecutable = "/proc/self/exe"
)

var (
	errInitTimeout    = errors.New("runtime initialization timed out")
	errExecutionStuck = errors.New("child missed its execution deadline")
	errExitStuck      = errors.New("child did not exit after its report")
	errChildFailed    = errors.New("wasm child failed")
	errProfileSize    = errors.New("guest profile exceeds the size limit")
	errProfileMissing = errors.New("child reported no profile")
)

// Config configures the WASI runtime adapter (application.md §5, §6.1).
type Config struct {
	Limits         Limits
	ChildDataBytes uint64
	Initialization time.Duration
	Grace          time.Duration
	// ProfileBytes bounds the raw profile that the backend reads from the child; 0 turns profiling off
	// (application.md §10).
	ProfileBytes int64
	// OnCleanupFailure counts a profile pipe that fails to close (rules/clean-code.md R6); nil counts nothing.
	OnCleanupFailure func(context.Context)
	// Logger records such a failure; nil discards the record.
	Logger *slog.Logger
}

// Runtime runs each module in a new child process that it kills on initialization timeout, missed deadline or
// cancellation (A9, A10). It never creates Wasmtime objects itself (R4).
type Runtime struct {
	config Config
}

func NewRuntime(config Config) *Runtime {
	if config.Logger == nil {
		config.Logger = slog.New(slog.DiscardHandler)
	}
	return &Runtime{config: config}
}

type childProcess struct {
	command *exec.Cmd
	events  *json.Decoder
	stderr  *childStderr
	profile *os.File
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
	running, kill := context.WithCancelCause(ctx)
	defer kill(nil)
	child, err := r.start(running, kill, module)
	if err != nil {
		return run.Execution{}, err
	}
	report, followErr := r.follow(child)
	if followErr == nil && r.config.ProfileBytes > 0 {
		return r.finishProfiled(ctx, child, report)
	}
	if followErr != nil {
		kill(followErr)
	}
	exitErr := child.exit(r.config.Grace)
	r.closeProfile(ctx, child)
	if errors.Is(followErr, errExecutionStuck) {
		return run.Execution{}, &run.RuntimeError{Limit: run.LimitTime, Execution: run.Execution{Profile: r.stuckProfile()}}
	}
	if followErr != nil {
		return run.Execution{}, errors.Join(context.Cause(running), exitErr)
	}
	if exitErr != nil {
		return run.Execution{}, errors.Join(errChildFailed, exitErr)
	}
	return toExecution(report)
}

// finishProfiled collects the profile of a reported run. The report stands: from here on a failure of the child loses
// only the profile (application.md §10).
func (r *Runtime) finishProfiled(ctx context.Context, child *childProcess, report guestRun) (run.Execution, error) {
	raw, err := child.readProfile(r.config.ProfileBytes, r.config.Grace)
	r.closeProfile(ctx, child)
	if err != nil {
		child.kill(err)
	}
	return toProfiledExecution(report, raw, errors.Join(err, child.exit(r.config.Grace)))
}

// toProfiledExecution adds the profile to the reported run; lost is why there is none. A refused module never ran, so it
// has no profile to lose.
func toProfiledExecution(report guestRun, raw []byte, lost error) (run.Execution, error) {
	var profile *run.Profile
	switch {
	case report.Ending == endingRefused:
	case lost != nil:
		profile = &run.Profile{Err: lost}
	default:
		profile = newProfile(raw, report.Usage)
	}
	execution, err := toExecution(report)
	execution.Profile = profile
	var runtimeErr *run.RuntimeError
	if errors.As(err, &runtimeErr) {
		runtimeErr.Execution.Profile = profile
	}
	return execution, err
}

func (r *Runtime) stuckProfile() *run.Profile {
	if r.config.ProfileBytes <= 0 {
		return nil
	}
	return &run.Profile{Err: errExecutionStuck}
}

// childEnvironment bounds the helper threads of the Go and Tokio runtimes. Their number otherwise follows the CPUs of the
// machine, and their memory counts against the child's limit (application.md §5).
func childEnvironment() []string {
	return []string{"GOMAXPROCS=2", "TOKIO_WORKER_THREADS=1"}
}

func (r *Runtime) start(ctx context.Context, kill context.CancelCauseFunc, module []byte) (*childProcess, error) {
	var request bytes.Buffer
	encoder := gob.NewEncoder(&request)
	if err := encoder.Encode(childRequest{Limits: r.config.Limits, DataBytes: r.config.ChildDataBytes,
		Profiling: r.config.ProfileBytes > 0, Module: module}); err != nil {
		return nil, fmt.Errorf("encode child request: %w", err)
	}
	command := exec.CommandContext(ctx, selfExecutable, ChildCommand)
	command.Env = childEnvironment()
	command.Stdin = &request
	command.WaitDelay = r.config.Grace
	stderr := &childStderr{}
	command.Stderr = stderr
	profile, err := r.openProfilePipe(command)
	if err != nil {
		return nil, err
	}
	child := &childProcess{command: command, stderr: stderr, profile: profile, kill: kill}
	output, err := command.StdoutPipe()
	if err == nil {
		err = command.Start()
	}
	closeErr := closeFiles(command.ExtraFiles)
	if err != nil {
		r.closeProfile(ctx, child)
		return nil, errors.Join(fmt.Errorf("start child: %w", err), closeErr)
	}
	if closeErr != nil {
		kill(closeErr)
		exitErr := child.exit(r.config.Grace)
		r.closeProfile(ctx, child)
		return nil, errors.Join(closeErr, exitErr)
	}
	child.events = json.NewDecoder(io.LimitReader(output, maxChildReport))
	return child, nil
}

func closeFiles(files []*os.File) error {
	var err error
	for _, file := range files {
		err = errors.Join(err, file.Close())
	}
	return err
}

// openProfilePipe gives the command the writing end and returns the backend's end, or nil when profiling is off.
func (r *Runtime) openProfilePipe(command *exec.Cmd) (*os.File, error) {
	if r.config.ProfileBytes <= 0 {
		return nil, nil
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("open profile pipe: %w", err)
	}
	command.ExtraFiles = []*os.File{writer}
	return reader, nil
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

// readProfile returns everything the child writes to the profile pipe until it closes its end.
func (c *childProcess) readProfile(limit int64, timeout time.Duration) ([]byte, error) {
	if err := c.profile.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return nil, fmt.Errorf("bound profile read: %w", err)
	}
	raw, err := io.ReadAll(io.LimitReader(c.profile, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read profile: %w", err)
	}
	if int64(len(raw)) > limit {
		return nil, errProfileSize
	}
	return raw, nil
}

// closeProfile logs a close failure: neither the run nor a profile already read depends on it (rules/clean-code.md R6).
func (r *Runtime) closeProfile(ctx context.Context, child *childProcess) {
	if child.profile == nil {
		return
	}
	if err := child.profile.Close(); err != nil {
		r.config.Logger.WarnContext(ctx, "profile pipe not closed", slog.String("error", err.Error()))
		if r.config.OnCleanupFailure != nil {
			r.config.OnCleanupFailure(ctx)
		}
	}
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
