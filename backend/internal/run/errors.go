package run

import (
	"context"
	"errors"
	"fmt"
)

var (
	ErrUnsupportedLanguage = errors.New("unsupported language")
	ErrSourceTooLarge      = errors.New("source exceeds the size limit")
	ErrBusy                = errors.New("no execution slot available")
)

// CompileError is a compilation failure or an incompatible module. Diagnostics are shown to the user and must not
// contain host paths (rules/security.md S3).
type CompileError struct {
	Diagnostics string
}

func (e *CompileError) Error() string {
	return "compilation failed"
}

// RuntimeError is a non-successful exit, a trap or an exceeded limit. Execution holds the output written before it.
type RuntimeError struct {
	Limit     Limit
	Trap      string
	Execution Execution
}

func (e *RuntimeError) Error() string {
	if e.Limit != LimitNone {
		return fmt.Sprintf("execution exceeded the %s limit", e.Limit)
	}
	if e.Trap != "" {
		return "execution trapped: " + e.Trap
	}
	return fmt.Sprintf("execution exited with status %d", e.Execution.ExitCode)
}

// UploadError is a failed or late IPFS upload of a successful run; the run itself stands (partial success).
type UploadError struct {
	Execution Execution
	Err       error
}

func (e *UploadError) Error() string {
	return "ipfs upload failed: " + e.Err.Error()
}

func (e *UploadError) Unwrap() error {
	return e.Err
}

// ShortURLError is a failed short URL generation for an uploaded run; the run and its CID stand (partial success).
type ShortURLError struct {
	Execution Execution
	CID       string
	Err       error
}

func (e *ShortURLError) Error() string {
	return "short URL generation failed: " + e.Err.Error()
}

func (e *ShortURLError) Unwrap() error {
	return e.Err
}

// classify maps an error kind to an outcome (rules/clean-architecture.md §3 ②). An error it cannot classify is
// returned unchanged and means an internal error.
func classify(err error) (Result, error) {
	var compileErr *CompileError
	var runtimeErr *RuntimeError
	var uploadErr *UploadError
	var shortURLErr *ShortURLError
	switch {
	case errors.As(err, &shortURLErr):
		return Result{Outcome: OutcomePartialSuccess, Execution: shortURLErr.Execution, CID: shortURLErr.CID,
			Warning: WarningShortURLUnavailable}, nil
	case errors.As(err, &uploadErr):
		return Result{Outcome: OutcomePartialSuccess, Execution: uploadErr.Execution, Warning: WarningIPFSUploadFailed}, nil
	case errors.Is(err, ErrUnsupportedLanguage), errors.Is(err, ErrSourceTooLarge):
		return Result{Outcome: OutcomeInvalidRequest}, nil
	case errors.Is(err, ErrBusy):
		return Result{Outcome: OutcomeBusy}, nil
	case errors.As(err, &compileErr):
		return Result{Outcome: OutcomeCompileError, Diagnostics: compileErr.Diagnostics}, nil
	case errors.As(err, &runtimeErr):
		return Result{
			Outcome:   OutcomeRuntimeError,
			Execution: runtimeErr.Execution,
			Limit:     runtimeErr.Limit,
			Trap:      runtimeErr.Trap,
		}, nil
	}
	return Result{}, err
}

// ErrorKind names an error for telemetry without its message, which can quote host paths or Kubo responses
// (rules/security.md X5).
func ErrorKind(err error) string {
	var compileErr *CompileError
	var runtimeErr *RuntimeError
	var uploadErr *UploadError
	var shortURLErr *ShortURLError
	switch {
	case errors.As(err, &compileErr):
		return "compile_error"
	case errors.As(err, &runtimeErr):
		return "runtime_error"
	case errors.As(err, &uploadErr):
		return "upload_error"
	case errors.As(err, &shortURLErr):
		return "short_url_error"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline_exceeded"
	case errors.Is(err, context.Canceled):
		return "canceled"
	}
	return "internal"
}
