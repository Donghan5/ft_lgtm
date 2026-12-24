package run

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	workspaceRootMode = 0o700
	workspacePrefix   = "ws-"
	stdoutFile        = "stdout.txt"
	stderrFile        = "stderr.txt"
)

// Compiler builds a WebAssembly module from the source in a workspace. A compilation failure is a *CompileError.
// SourceName is the file name of the source, in the workspace and in the shared directory (application.md §8.1).
type Compiler interface {
	Compile(ctx context.Context, workspace string, source string) ([]byte, error)
	SourceName() string
}

// File is one file of the shared directory.
type File struct {
	Name string
	Data []byte
}

// Uploader adds and pins one directory on the IPFS node and returns its CID (application.md §8.1).
type Uploader interface {
	Upload(ctx context.Context, files []File) (string, error)
}

// Runtime executes a module in the WASI sandbox (application.md §5). Exceeded limits and traps are a *RuntimeError;
// a non-zero exit status is returned as a normal Execution.
type Runtime interface {
	Execute(ctx context.Context, module []byte) (Execution, error)
}

// Config holds the core's limits (application.md §3.3, §6, §6.1). Values come from cmd/server.
type Config struct {
	SourceLimit   int
	Slots         int
	AdmissionWait time.Duration
	UploadTimeout time.Duration
	// ShortURLTimeout bounds one short URL generation, retries included, and one resolution.
	ShortURLTimeout time.Duration
	ShortIDRetries  int
	WorkspaceRoot   string
	// VerificationTimeout bounds one availability verification and VerificationLimit the verifications at once
	// (application.md §6.1, §8.2). Both are needed only with a Verifier.
	VerificationTimeout time.Duration
	VerificationLimit   int
}

// Pipeline runs POST /api/run requests: admission, slot, workspace, compilation, execution and sharing. It also
// resolves the short URLs it created.
type Pipeline struct {
	config    Config
	compilers map[Language]Compiler
	runtime   Runtime
	uploader  Uploader
	shortURLs ShortURLStore
	logger    *slog.Logger
	metrics   instruments
	slots     chan struct{}

	verifier       Verifier
	verifications  chan struct{}
	verifying      sync.WaitGroup
	background     context.Context
	stopBackground context.CancelFunc
}

// Ports are the adapters the pipeline drives.
type Ports struct {
	Compilers map[Language]Compiler
	Runtime   Runtime
	Uploader  Uploader
	ShortURLs ShortURLStore
	// Verifier is nil when availability verification is off.
	Verifier Verifier
}

// New creates the workspace root with mode 0700, or refuses an existing root with any other mode (rules/security.md
// B3).
func New(config Config, ports Ports, telemetry Telemetry, logger *slog.Logger) (*Pipeline, error) {
	if err := config.validate(ports.Verifier); err != nil {
		return nil, err
	}
	if err := prepareWorkspaceRoot(config.WorkspaceRoot); err != nil {
		return nil, err
	}
	metrics, err := newInstruments(telemetry)
	if err != nil {
		return nil, err
	}
	background, stopBackground := context.WithCancel(context.Background())
	pipeline := &Pipeline{
		metrics:   metrics,
		config:    config,
		compilers: ports.Compilers,
		runtime:   ports.Runtime,
		uploader:  ports.Uploader,
		shortURLs: ports.ShortURLs,
		logger:    logger,
		slots:     make(chan struct{}, config.Slots),

		verifier:       ports.Verifier,
		verifications:  make(chan struct{}, config.VerificationLimit),
		background:     background,
		stopBackground: stopBackground,
	}
	if err := pipeline.removeLeftWorkspaces(background); err != nil {
		stopBackground()
		return nil, err
	}
	return pipeline, nil
}

// removeLeftWorkspaces deletes the workspaces of a killed process: the emptyDir outlives its container, and exceeding
// its size limit evicts the pod (infrastructure.md §5). No other process uses the root.
func (p *Pipeline) removeLeftWorkspaces(ctx context.Context) error {
	entries, err := os.ReadDir(p.config.WorkspaceRoot)
	if err != nil {
		return fmt.Errorf("find left workspaces: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), workspacePrefix) {
			p.removeWorkspace(ctx, filepath.Join(p.config.WorkspaceRoot, entry.Name()))
		}
	}
	return nil
}

func (c Config) validate(verifier Verifier) error {
	if c.Slots <= 0 || c.SourceLimit <= 0 || c.UploadTimeout <= 0 || c.ShortURLTimeout <= 0 || c.WorkspaceRoot == "" {
		return fmt.Errorf("invalid pipeline configuration: %+v", c)
	}
	if c.VerificationLimit < 0 || (verifier != nil && (c.VerificationTimeout <= 0 || c.VerificationLimit == 0)) {
		return fmt.Errorf("invalid verification configuration: %+v", c)
	}
	return nil
}

func prepareWorkspaceRoot(root string) error {
	if err := os.MkdirAll(root, workspaceRootMode); err != nil {
		return fmt.Errorf("create workspace root: %w", err)
	}
	info, err := os.Lstat(root)
	if err != nil {
		return fmt.Errorf("inspect workspace root: %w", err)
	}
	if info.Mode() != os.ModeDir|workspaceRootMode {
		return fmt.Errorf("workspace root %s has mode %v; want a directory with mode %v", root, info.Mode(),
			os.FileMode(workspaceRootMode))
	}
	return nil
}

// Run returns a classified Result with a nil error, or an internal error. The slot and the workspace are released
// before Run returns (rules/clean-code.md R1). Rejections and admitted executions are counted once each
// (observability.md §2.2). Whether the execution succeeded is settled before the upload: a request that ends or panics
// later is an internal error with a successful execution.
func (p *Pipeline) Run(ctx context.Context, request Request) (Result, error) {
	compiler, err := p.admit(request)
	if err != nil {
		p.CountRejection(ctx, rejectionReason(err))
		return classify(err)
	}
	release, err := p.acquireSlot(ctx)
	if errors.Is(err, ErrBusy) {
		p.CountRejection(ctx, ReasonBusy)
	}
	if err != nil {
		return classify(err)
	}
	defer release()
	return p.runAdmitted(ctx, compiler, request)
}

func (p *Pipeline) runAdmitted(ctx context.Context, compiler Compiler, request Request) (Result, error) {
	workspace, err := os.MkdirTemp(p.config.WorkspaceRoot, workspacePrefix)
	if err != nil {
		p.countExecution(ctx, request.Language, executionFailure)
		return Result{}, fmt.Errorf("create workspace: %w", err)
	}
	defer p.removeWorkspace(ctx, workspace)
	code := []attribute.KeyValue{
		attribute.String(AttributeSourceHash, sourceHash(request.Source)),
		attribute.String(AttributeLanguage, string(request.Language)),
	}
	execution, err := p.compileAndExecute(ctx, code, compiler, workspace, request)
	if err != nil {
		return classify(err)
	}
	cid, err := p.upload(ctx, code, []File{
		{Name: compiler.SourceName(), Data: []byte(request.Source)},
		{Name: stdoutFile, Data: execution.Stdout},
		{Name: stderrFile, Data: execution.Stderr},
	}, execution)
	if err != nil {
		return classify(err)
	}
	shortID, err := p.createShortURL(ctx, code, execution, cid)
	if err != nil {
		return classify(err)
	}
	return Result{Outcome: OutcomeSuccess, Execution: execution, CID: cid, ShortID: shortID}, nil
}

// compileAndExecute counts the execution, a panic as a failure.
func (p *Pipeline) compileAndExecute(ctx context.Context, code []attribute.KeyValue, compiler Compiler, workspace string,
	request Request) (Execution, error) {
	status := executionFailure
	defer func() { p.countExecution(ctx, request.Language, status) }()
	module, err := p.compile(ctx, code, compiler, workspace, request.Source)
	if err != nil {
		return Execution{}, err
	}
	execution, err := p.execute(ctx, code, module)
	if err != nil {
		return Execution{}, err
	}
	status = executionSuccess
	return execution, nil
}

// sourceHash identifies the executed code in telemetry without recording it (observability.md §3.4).
func sourceHash(source string) string {
	sum := sha256.Sum256([]byte(source))
	return hex.EncodeToString(sum[:])
}

// upload shares the directory of a successful run. A failure, or a CID that arrives after the upload deadline, is an
// *UploadError; a pin that Kubo completes after the deadline is left in place (A12). The request deadline is not an
// upload failure and stays an internal error. Every upload is counted once, a panic as a failure.
func (p *Pipeline) upload(ctx context.Context, code []attribute.KeyValue, files []File, execution Execution) (string,
	error) {
	ctx, stage := p.startStage(ctx, SpanIPFSUpload, code)
	defer stage.end()
	upload, cancel := context.WithTimeout(ctx, p.config.UploadTimeout)
	defer cancel()
	result := uploadFailure
	defer func() { p.countUpload(ctx, result) }()
	cid, err := p.uploader.Upload(upload, files)
	if err == nil && ctx.Err() == nil {
		err = upload.Err()
	}
	result = uploadResult(errors.Join(err, ctx.Err()))
	if err == nil && ctx.Err() == nil {
		stage.span.SetAttributes(attribute.String(AttributeCID, cid))
		p.endStage(ctx, stage, nil, slog.String(AttributeCID, cid))
		p.startVerification(ctx, cid)
		return cid, nil
	}
	if ctx.Err() != nil {
		err = fmt.Errorf("upload: %w", errors.Join(err, context.Cause(ctx)))
	} else {
		err = &UploadError{Execution: execution, Err: err}
	}
	p.endStage(ctx, stage, err)
	return "", err
}

// Supports reports whether a language has a compiler; telemetry uses it to keep the language label bounded.
func (p *Pipeline) Supports(language Language) bool {
	_, supported := p.compilers[language]
	return supported
}

func (p *Pipeline) admit(request Request) (Compiler, error) {
	compiler, supported := p.compilers[request.Language]
	if !supported {
		return nil, ErrUnsupportedLanguage
	}
	if len(request.Source) > p.config.SourceLimit {
		return nil, ErrSourceTooLarge
	}
	return compiler, nil
}

func (p *Pipeline) acquireSlot(ctx context.Context) (func(), error) {
	release := func() {
		<-p.slots
		p.metrics.slotsInUse.Add(ctx, -1)
	}
	select {
	case p.slots <- struct{}{}:
		p.metrics.slotsInUse.Add(ctx, 1)
		return release, nil
	default:
	}
	if p.config.AdmissionWait <= 0 {
		return nil, ErrBusy
	}
	wait, cancel := context.WithTimeout(ctx, p.config.AdmissionWait)
	defer cancel()
	select {
	case p.slots <- struct{}{}:
		p.metrics.slotsInUse.Add(ctx, 1)
		return release, nil
	case <-wait.Done():
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("wait for slot: %w", err)
		}
		return nil, ErrBusy
	}
}

func (p *Pipeline) removeWorkspace(ctx context.Context, workspace string) {
	if err := os.RemoveAll(workspace); err != nil {
		p.logger.ErrorContext(ctx, "workspace cleanup failed", slog.String("error", err.Error()))
		p.metrics.cleanupFailures.Count(ctx, CleanupWorkspace)
	}
}

func (p *Pipeline) compile(ctx context.Context, code []attribute.KeyValue, compiler Compiler, workspace string,
	source string) ([]byte, error) {
	ctx, stage := p.startStage(ctx, SpanCompilation, code)
	defer stage.end()
	module, err := compiler.Compile(ctx, workspace, source)
	if err == nil {
		err = checkImports(module)
	}
	p.endStage(ctx, stage, err, slog.Int("module_bytes", len(module)))
	if err != nil {
		return nil, err
	}
	return module, nil
}

func (p *Pipeline) execute(ctx context.Context, code []attribute.KeyValue, module []byte) (Execution, error) {
	ctx, stage := p.startStage(ctx, SpanExecution, code)
	defer stage.end()
	execution, err := p.runtime.Execute(ctx, module)
	if err == nil && execution.ExitCode != 0 {
		err = &RuntimeError{Execution: execution}
	}
	var runtimeErr *RuntimeError
	if errors.As(err, &runtimeErr) {
		execution = runtimeErr.Execution
	}
	p.recordProfile(ctx, stage, execution.Profile)
	p.endStage(ctx, stage, err, outputAttributes(execution, err)...)
	if err != nil {
		return Execution{}, err
	}
	return execution, nil
}

// outputAttributes describes guest output by size only (rules/security.md X5).
func outputAttributes(execution Execution, err error) []slog.Attr {
	attributes := []slog.Attr{
		slog.Int("exit_code", int(execution.ExitCode)),
		slog.Int("stdout_bytes", len(execution.Stdout)),
		slog.Int("stderr_bytes", len(execution.Stderr)),
		slog.Bool("truncated", execution.Truncated),
	}
	var runtimeErr *RuntimeError
	if errors.As(err, &runtimeErr) && runtimeErr.Limit != LimitNone {
		attributes = append(attributes, slog.String("limit", runtimeErr.Limit.String()))
	}
	return attributes
}

// stage is one pipeline stage span (observability.md §3.1) with what its log record needs.
type stage struct {
	name    string
	span    trace.Span
	started time.Time
	code    []attribute.KeyValue
}

// end ends the span. It is deferred through this method rather than as span.End itself: the SDK's End recovers a
// panic and records its value, which can quote the source, as an exception event (rules/security.md X5).
func (s stage) end() {
	s.span.End()
}

func (p *Pipeline) startStage(ctx context.Context, name string, code []attribute.KeyValue) (context.Context, stage) {
	ctx, span := p.metrics.tracer.Start(ctx, name, trace.WithAttributes(code...))
	return ctx, stage{name: name, span: span, started: time.Now(), code: code}
}

// endStage marks a failing stage span with an error status and writes the stage's log record inside the span, so the
// record carries its trace and span IDs (observability.md §3.2, §6.2). The caller ends the span with defer, so a panic
// still ends it.
func (p *Pipeline) endStage(ctx context.Context, stage stage, err error, extra ...slog.Attr) {
	attributes := []slog.Attr{
		slog.String("event", stage.name),
		slog.Int64("duration_ms", time.Since(stage.started).Milliseconds()),
	}
	for _, attribute := range stage.code {
		attributes = append(attributes, slog.String(string(attribute.Key), attribute.Value.String()))
	}
	attributes = append(attributes, extra...)
	level := slog.LevelInfo
	if err != nil {
		kind := ErrorKind(err)
		stage.span.SetStatus(codes.Error, kind)
		attributes = append(attributes, slog.String("error_kind", kind), slog.String("error", err.Error()))
		level = slog.LevelWarn
	}
	p.logger.LogAttrs(ctx, level, stage.name+" finished", attributes...)
}
