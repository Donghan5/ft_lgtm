package run

// Outcome is the result class of POST /api/run (application.md §3.2). The zero value is invalid (E5).
type Outcome int

const (
	outcomeInvalid Outcome = iota
	OutcomeSuccess
	OutcomePartialSuccess
	OutcomeInvalidRequest
	OutcomeBusy
	OutcomeCompileError
	OutcomeRuntimeError
	OutcomeInternalError
)

// String returns the outcome name used on the wire (application.md §3.3).
func (o Outcome) String() string {
	switch o {
	case OutcomeSuccess:
		return "success"
	case OutcomePartialSuccess:
		return "partial_success"
	case OutcomeInvalidRequest:
		return "invalid_request"
	case OutcomeBusy:
		return "busy"
	case OutcomeCompileError:
		return "compile_error"
	case OutcomeRuntimeError:
		return "runtime_error"
	case OutcomeInternalError:
		return "internal_error"
	}
	return "invalid"
}

// Limit names the sandbox limit that ended an execution.
type Limit int

const (
	LimitNone Limit = iota
	LimitTime
	LimitMemory
	LimitOutput
)

// String returns the limit name used on the wire, or "" for LimitNone.
func (l Limit) String() string {
	switch l {
	case LimitTime:
		return "time"
	case LimitMemory:
		return "memory"
	case LimitOutput:
		return "output"
	}
	return ""
}

// Warning qualifies a partial success (application.md §3.3).
type Warning int

const (
	WarningNone Warning = iota
	WarningIPFSUploadFailed
	WarningShortURLUnavailable
)

// String returns the warning name used on the wire, or "" for WarningNone.
func (w Warning) String() string {
	switch w {
	case WarningIPFSUploadFailed:
		return "ipfs_upload_failed"
	case WarningShortURLUnavailable:
		return "short_url_unavailable"
	}
	return ""
}

// Language is the guest language selected by the request.
type Language string

// Request is an admitted-or-not POST /api/run request after form validation.
type Request struct {
	Language Language
	Source   string
}

// Execution is what the guest wrote and how it exited. Output is raw bytes, capped by the sandbox.
type Execution struct {
	ExitCode  int32
	Stdout    []byte
	Stderr    []byte
	Truncated bool
	// Profile is nil when profiling is off or the module never ran.
	Profile *Profile
}

// Result is the classified outcome of one request. Execution, Limit and Trap apply to success and runtime errors;
// Diagnostics to compilation errors; CID to uploaded runs; ShortID to success; Warning to partial success.
type Result struct {
	Outcome     Outcome
	Execution   Execution
	Limit       Limit
	Trap        string
	Diagnostics string
	CID         string
	ShortID     string
	Warning     Warning
}
