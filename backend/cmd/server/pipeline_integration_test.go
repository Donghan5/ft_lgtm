//go:build integration

package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"go.uber.org/goleak"

	"ft_lgtm/backend/internal/compiler"
	"ft_lgtm/backend/internal/run"
	"ft_lgtm/backend/internal/wasm"
)

// L2 tests (rules/testing.md TS12): real wasi-sdk, Wasmtime, Landlock and rlimits. Run as a non-root user inside the
// VM or the backend image build stage, with LGTM_TOOLCHAIN_DIR naming wasi-sdk. Fixtures are built only for the wasm
// target and run only in the sandbox (rules/security.md G1).
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && (os.Args[1] == compiler.HelperCommand || os.Args[1] == wasm.ChildCommand) {
		os.Exit(runSubcommand(os.Args[1:]))
	}
	goleak.VerifyTestMain(m)
}

type integration struct {
	env      environment
	compiler compiler.Config
}

func newIntegration(t *testing.T) integration {
	t.Helper()
	toolchain := os.Getenv("LGTM_TOOLCHAIN_DIR")
	if toolchain == "" {
		t.Fatal("LGTM_TOOLCHAIN_DIR must name the wasi-sdk directory")
	}
	if os.Geteuid() == 0 {
		t.Fatal("integration tests must run as a non-root user: RLIMIT_NPROC does not bind root")
	}
	linkCommand, err := exec.CommandContext(t.Context(), "../../link-command.sh").Output()
	if err != nil {
		t.Fatalf("derive link command: %v", err)
	}
	directory := t.TempDir()
	writeFile(t, directory, "link-command", linkCommand)
	env := environment{
		workspaceRoot:     filepath.Join(t.TempDir(), "workspaces"),
		toolchainDir:      toolchain,
		linkCommandFile:   filepath.Join(directory, "link-command"),
		systemLibraryDirs: []string{"/usr/lib", "/usr/lib64"},
	}
	settings, err := compilerConfig(env)
	if err != nil {
		t.Fatal(err)
	}
	return integration{env: env, compiler: settings}
}

func (i integration) pipeline(t *testing.T) *run.Pipeline {
	t.Helper()
	return i.pipelineWith(t, runtimeConfig())
}

func (i integration) pipelineWith(t *testing.T, runtime wasm.Config) *run.Pipeline {
	t.Helper()
	cCompiler, err := compiler.NewC(i.compiler)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ports := run.Ports{
		Compilers: map[run.Language]run.Compiler{"c": cCompiler},
		Runtime:   wasm.NewRuntime(runtime),
		Uploader:  noKubo{},
	}
	pipeline, err := run.New(pipelineConfig(i.env), ports, run.Telemetry{}, logger)
	if err != nil {
		t.Fatal(err)
	}
	return pipeline
}

// noKubo stands in for the IPFS node, which the image build stage cannot reach; the real node is checked in the cluster.
type noKubo struct{}

func (noKubo) Upload(context.Context, []run.File) (string, error) {
	return "bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi", nil
}

func runC(t *testing.T, pipeline *run.Pipeline, source string) run.Result {
	t.Helper()
	result, err := pipeline.Run(t.Context(), run.Request{Language: "c", Source: source})
	if err != nil {
		t.Fatalf("Run() internal error: %v", err)
	}
	return result
}

// requireNoChildren fails when a compiler, linker or wasm child process of this test process is left, zombies
// included (rules/clean-code.md R3).
func requireNoChildren(t *testing.T) {
	t.Helper()
	proc, err := os.OpenRoot("/proc")
	if err != nil {
		t.Fatal(err)
	}
	defer closeRoot(t, proc)
	entries, err := os.ReadDir("/proc")
	if err != nil {
		t.Fatal(err)
	}
	parent := strconv.Itoa(os.Getpid())
	for _, entry := range entries {
		stat, err := proc.ReadFile(entry.Name() + "/stat")
		if err != nil {
			continue
		}
		_, afterName, found := bytes.Cut(stat, []byte(") "))
		if fields := strings.Fields(string(afterName)); found && len(fields) > 1 && fields[1] == parent {
			t.Errorf("child process left: %s", stat)
		}
	}
}

func TestExampleOutcomes(t *testing.T) {
	pipeline := newIntegration(t).pipeline(t)
	tests := []struct {
		name     string
		source   string
		outcome  run.Outcome
		exitCode int32
		stdout   string
	}{
		{"hello", "#include <stdio.h>\nint main(void) { puts(\"hello, world\"); return 0; }\n",
			run.OutcomeSuccess, 0, "hello, world\n"},
		{"exit status", "#include <stdio.h>\nint main(void) { puts(\"before\"); return 3; }\n",
			run.OutcomeRuntimeError, 3, "before\n"},
		{"clock and rand", "#include <stdio.h>\n#include <stdlib.h>\n#include <time.h>\n" +
			"int main(void) { srand((unsigned)time(0)); printf(\"%d\\n\", clock() >= 0 && rand() >= 0); }\n",
			run.OutcomeSuccess, 0, "1\n"},
		{"stdin is empty", "#include <stdio.h>\nint main(void) { printf(\"%d\\n\", getchar() == EOF); }\n",
			run.OutcomeSuccess, 0, "1\n"},
		{"only argv[0] and no environment", "#include <stdio.h>\nextern char **environ;\n" +
			"int main(int argc, char **argv) { int n = 0; while (environ[n]) n++; " +
			"printf(\"%d %s %d\\n\", argc, argv[0], n); }\n",
			run.OutcomeSuccess, 0, "1 main 0\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := runC(t, pipeline, test.source)
			if result.Outcome != test.outcome || result.Execution.ExitCode != test.exitCode ||
				string(result.Execution.Stdout) != test.stdout {
				t.Fatalf("got %v exit %d stdout %q (%s); want %v exit %d stdout %q", result.Outcome,
					result.Execution.ExitCode, result.Execution.Stdout, result.Diagnostics, test.outcome, test.exitCode, test.stdout)
			}
		})
	}
	requireNoChildren(t)
}

func writeFile(t *testing.T, directory, name string, content []byte) {
	t.Helper()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer closeRoot(t, root)
	if err := root.WriteFile(name, content, 0o600); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, directory, name string) []byte {
	t.Helper()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer closeRoot(t, root)
	content, err := root.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func closeRoot(t *testing.T, root *os.Root) {
	t.Helper()
	if err := root.Close(); err != nil {
		t.Error(err)
	}
}
