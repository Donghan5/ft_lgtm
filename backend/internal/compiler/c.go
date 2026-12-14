package compiler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"ft_lgtm/backend/internal/run"
)

const (
	sourceFile = "main.c"
	objectFile = "main.o"
	moduleFile = "main.wasm"
	sourceMode = 0o600
	wasmTarget = "--target=wasm32-wasip1"
)

const crashMessage = "The compiler stopped unexpectedly. The program may have exceeded a compiler resource limit."

// crashMarkers appear in clang and wasm-ld output when they crash or abort; a crash can end with status 1, like an
// ordinary error (application.md §4.2), so the exit status alone does not identify it.
func crashMarkers() [][]byte {
	return [][]byte{
		[]byte("PLEASE submit a bug report"),
		[]byte("Stack dump:"),
		[]byte("LLVM ERROR:"),
		[]byte("frontend command failed"),
		[]byte("unable to execute command"),
	}
}

var errCompileTimeout = errors.New("compilation timed out")

// Config configures the C compiler strategy (application.md §4, rules/security.md §1).
type Config struct {
	ToolchainDir      string
	LinkCommand       string
	SystemLibraryDirs []string
	Timeout           time.Duration
	Limits            ProcessLimits
	OutputLimit       int
	WaitDelay         time.Duration
}

// C compiles C sources with wasi-sdk: compile and link are separate steps with fixed argv (B1, S3).
type C struct {
	config      Config
	step        stepConfig
	compileArgv []string
	linkArgv    []string
}

// NewC checks the configuration and derives the wasm-ld argv from config.LinkCommand, the `clang -###` output
// recorded when the backend image was built.
func NewC(config Config) (*C, error) {
	if !filepath.IsAbs(config.ToolchainDir) {
		return nil, fmt.Errorf("toolchain directory must be absolute: %q", config.ToolchainDir)
	}
	linkArgv, err := parseLinkCommand(config.LinkCommand, filepath.Join(config.ToolchainDir, "bin", "wasm-ld"))
	if err != nil {
		return nil, err
	}
	return &C{
		config:   config,
		step:     stepConfig{OutputLimit: config.OutputLimit, WaitDelay: config.WaitDelay},
		linkArgv: linkArgv,
		compileArgv: []string{filepath.Join(config.ToolchainDir, "bin", "clang"), wasmTarget, "-O2", "-std=gnu23",
			"-fno-crash-diagnostics", "-D_WASI_EMULATED_PROCESS_CLOCKS", "-c", sourceFile, "-o", objectFile},
	}, nil
}

// SourceName implements run.Compiler.
func (c *C) SourceName() string {
	return sourceFile
}

// Compile writes the source into the workspace, compiles and links it, and returns the module.
func (c *C) Compile(ctx context.Context, workspace string, source string) (module []byte, err error) {
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return nil, fmt.Errorf("open workspace: %w", err)
	}
	defer closeRoot(root, &err)
	if err := root.WriteFile(sourceFile, []byte(source), sourceMode); err != nil {
		return nil, fmt.Errorf("write source: %w", err)
	}
	ctx, cancel := context.WithTimeoutCause(ctx, c.config.Timeout, errCompileTimeout)
	defer cancel()
	if err := c.runStep(ctx, workspace, c.compileArgv); err != nil {
		return nil, err
	}
	if err := c.runStep(ctx, workspace, c.linkArgv); err != nil {
		return nil, err
	}
	module, err = root.ReadFile(moduleFile)
	if err != nil {
		return nil, fmt.Errorf("read module: %w", err)
	}
	return module, nil
}

func closeRoot(root *os.Root, err *error) {
	if closeErr := root.Close(); closeErr != nil {
		*err = errors.Join(*err, fmt.Errorf("close workspace: %w", closeErr))
	}
}

func (c *C) runStep(ctx context.Context, workspace string, argv []string) error {
	spec := stepSpec{Rules: c.rules(workspace), Limits: c.config.Limits, Argv: argv}
	status, err := runStep(ctx, c.step, workspace, spec)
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
	if status.signaled || hasCrashMarker(status.output) {
		return &run.CompileError{Diagnostics: crashMessage}
	}
	return &run.CompileError{Diagnostics: c.withoutHostPaths(status.output, workspace)}
}

func (c *C) rules(workspace string) []pathRule {
	rules := []pathRule{
		{Path: c.config.ToolchainDir, Access: accessExecTree},
		{Path: "/etc/ld.so.cache", Access: accessReadFile},
		{Path: "/dev/null", Access: accessUseFile},
		{Path: workspace, Access: accessUseTree},
	}
	for _, directory := range c.config.SystemLibraryDirs {
		rules = append(rules, pathRule{Path: directory, Access: accessExecTree})
	}
	return rules
}

// withoutHostPaths removes the workspace and toolchain prefixes from diagnostics (rules/security.md S3).
func (c *C) withoutHostPaths(output []byte, workspace string) string {
	for _, prefix := range []string{workspace + "/", filepath.Join(c.config.ToolchainDir, "bin") + "/", c.config.ToolchainDir + "/"} {
		output = bytes.ReplaceAll(output, []byte(prefix), nil)
	}
	return string(output)
}

func hasCrashMarker(output []byte) bool {
	for _, marker := range crashMarkers() {
		if bytes.Contains(output, marker) {
			return true
		}
	}
	return false
}
