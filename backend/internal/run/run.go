package run

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"
)

const (
	workspaceRootMode = 0o700
	workspacePattern  = "ws-"
)

// Compiler builds a WebAssembly module from the source in a workspace. A compilation failure is a *CompileError.
type Compiler interface {
	Compile(ctx context.Context, workspace string, source string) ([]byte, error)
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
	WorkspaceRoot string
}

// Pipeline runs POST /api/run requests: admission, slot, workspace, compilation and execution.
type Pipeline struct {
	config    Config
	compilers map[Language]Compiler
	runtime   Runtime
	logger    *slog.Logger
	slots     chan struct{}
}

// New creates the workspace root with mode 0700, or refuses an existing root with any other mode (rules/security.md
// B3).
func New(config Config, compilers map[Language]Compiler, runtime Runtime, logger *slog.Logger) (*Pipeline, error) {
	if config.Slots <= 0 || config.SourceLimit <= 0 || config.WorkspaceRoot == "" {
		return nil, fmt.Errorf("invalid pipeline configuration: %+v", config)
	}
	if err := prepareWorkspaceRoot(config.WorkspaceRoot); err != nil {
		return nil, err
	}
	return &Pipeline{
		config:    config,
		compilers: compilers,
		runtime:   runtime,
		logger:    logger,
		slots:     make(chan struct{}, config.Slots),
	}, nil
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
// before Run returns (rules/clean-code.md R1).
func (p *Pipeline) Run(ctx context.Context, request Request) (Result, error) {
	compiler, err := p.admit(request)
	if err != nil {
		return classify(err)
	}
	release, err := p.acquireSlot(ctx)
	if err != nil {
		return classify(err)
	}
	defer release()
	workspace, err := os.MkdirTemp(p.config.WorkspaceRoot, workspacePattern)
	if err != nil {
		return Result{}, fmt.Errorf("create workspace: %w", err)
	}
	defer p.removeWorkspace(workspace)
	module, err := compile(ctx, compiler, workspace, request.Source)
	if err != nil {
		return classify(err)
	}
	execution, err := p.execute(ctx, module)
	if err != nil {
		return classify(err)
	}
	return Result{Outcome: OutcomeSuccess, Execution: execution}, nil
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
	release := func() { <-p.slots }
	select {
	case p.slots <- struct{}{}:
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
		return release, nil
	case <-wait.Done():
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("wait for slot: %w", err)
		}
		return nil, ErrBusy
	}
}

func (p *Pipeline) removeWorkspace(workspace string) {
	if err := os.RemoveAll(workspace); err != nil {
		p.logger.Error("workspace cleanup failed", slog.String("error", err.Error()))
	}
}

func compile(ctx context.Context, compiler Compiler, workspace string, source string) ([]byte, error) {
	module, err := compiler.Compile(ctx, workspace, source)
	if err != nil {
		return nil, err
	}
	if err := checkImports(module); err != nil {
		return nil, err
	}
	return module, nil
}

func (p *Pipeline) execute(ctx context.Context, module []byte) (Execution, error) {
	execution, err := p.runtime.Execute(ctx, module)
	if err != nil {
		return Execution{}, err
	}
	if execution.ExitCode != 0 {
		return Execution{}, &RuntimeError{Execution: execution}
	}
	return execution, nil
}
