package compiler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"ft_lgtm/backend/internal/run"
)

const (
	objectFile = "main.o"
	moduleFile = "main.wasm"
	sourceMode = 0o600
	wasmTarget = "--target=wasm32-wasip1"
)

const crashMessage = "The compiler stopped unexpectedly. The program may have exceeded a compiler resource limit."

var errCompileTimeout = errors.New("compilation timed out")

// Config configures one compiler strategy (application.md §4, rules/security.md §1).
type Config struct {
	ToolchainDir      string
	SystemLibraryDirs []string
	Timeout           time.Duration
	Limits            ProcessLimits
	OutputLimit       int
	WaitDelay         time.Duration
	// Profiling keeps function names in the module and counts allocations (application.md §10).
	Profiling bool
	// OnCleanupFailure counts a workspace that fails to close (rules/clean-code.md R6); nil counts nothing.
	OnCleanupFailure func(context.Context)
	// Logger records such a failure; nil discards the record.
	Logger *slog.Logger
}

// strategy is what differs between languages: fixed names, fixed argv and a fixed environment (B1-B3).
type strategy struct {
	sourceFile  string
	environment []string
	// workspaceAccess is granted on the workspace in addition to accessUseTree.
	workspaceAccess uint64
	// crashed reports whether a step that exited by itself with an error crashed instead of refusing the program.
	crashed func(stepStatus) bool
	// steps returns the argv of each step. The workspace is the only request-dependent value.
	steps func(workspace string) ([][]string, error)
}

// Compiler compiles the sources of one language with a toolchain below Config.ToolchainDir.
type Compiler struct {
	config   Config
	strategy strategy
}

func newCompiler(config Config, language strategy) (*Compiler, error) {
	if !filepath.IsAbs(config.ToolchainDir) {
		return nil, fmt.Errorf("toolchain directory must be absolute: %q", config.ToolchainDir)
	}
	if config.Logger == nil {
		config.Logger = slog.New(slog.DiscardHandler)
	}
	return &Compiler{config: config, strategy: language}, nil
}

// SourceName implements run.Compiler.
func (c *Compiler) SourceName() string {
	return c.strategy.sourceFile
}

// Compile writes the source into the workspace, runs the steps of the language on it, and returns the module.
func (c *Compiler) Compile(ctx context.Context, workspace string, source string) ([]byte, error) {
	steps, err := c.strategy.steps(workspace)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return nil, fmt.Errorf("open workspace: %w", err)
	}
	defer c.closeWorkspace(ctx, root)
	if err := root.WriteFile(c.strategy.sourceFile, []byte(source), sourceMode); err != nil {
		return nil, fmt.Errorf("write source: %w", err)
	}
	ctx, cancel := context.WithTimeoutCause(ctx, c.config.Timeout, errCompileTimeout)
	defer cancel()
	for _, argv := range steps {
		if err := c.runStep(ctx, workspace, argv); err != nil {
			return nil, err
		}
	}
	module, err := root.ReadFile(moduleFile)
	if err != nil {
		return nil, fmt.Errorf("read module: %w", err)
	}
	return module, nil
}

// closeWorkspace logs a close failure: the compilation result is already decided (rules/clean-code.md R6).
func (c *Compiler) closeWorkspace(ctx context.Context, workspace io.Closer) {
	if err := workspace.Close(); err != nil {
		c.config.Logger.WarnContext(ctx, "workspace not closed", slog.String("error", err.Error()))
		if c.config.OnCleanupFailure != nil {
			c.config.OnCleanupFailure(ctx)
		}
	}
}

func (c *Compiler) runStep(ctx context.Context, workspace string, argv []string) error {
	spec := stepSpec{Rules: c.rules(workspace), Limits: c.config.Limits, Argv: argv}
	step := stepConfig{Environment: c.strategy.environment, OutputLimit: c.config.OutputLimit, WaitDelay: c.config.WaitDelay}
	status, err := runStep(ctx, step, workspace, spec)
	if errors.Is(err, errCompileTimeout) {
		return &run.CompileError{Diagnostics: fmt.Sprintf("Compilation exceeded the time limit of %s.", c.config.Timeout)}
	}
	if err != nil {
		return err
	}
	if status.succeeded() {
		return nil
	}
	if !status.signaled && status.exitCode == HelperFailedStatus {
		return fmt.Errorf("compiler helper failed: %s", status.output)
	}
	if status.signaled || c.strategy.crashed(status) {
		return &run.CompileError{Diagnostics: crashMessage}
	}
	return &run.CompileError{Diagnostics: c.withoutHostPaths(status.output, workspace)}
}

func (c *Compiler) rules(workspace string) []pathRule {
	rules := []pathRule{
		{Path: c.config.ToolchainDir, Access: accessExecTree},
		{Path: "/etc/ld.so.cache", Access: accessReadFile},
		{Path: "/dev/null", Access: accessUseFile},
		{Path: workspace, Access: accessUseTree | c.strategy.workspaceAccess},
	}
	for _, directory := range c.config.SystemLibraryDirs {
		rules = append(rules, pathRule{Path: directory, Access: accessExecTree})
	}
	return rules
}

// withoutHostPaths removes the workspace and toolchain prefixes from diagnostics (rules/security.md S3).
func (c *Compiler) withoutHostPaths(output []byte, workspace string) string {
	prefixes := []string{workspace, filepath.Join(c.config.ToolchainDir, "bin"), c.config.ToolchainDir}
	if relative, err := filepath.Rel(workspace, c.config.ToolchainDir); err == nil {
		prefixes = append(prefixes, relative)
	}
	for _, prefix := range prefixes {
		output = bytes.ReplaceAll(output, []byte(prefix+"/"), nil)
	}
	return string(output)
}
