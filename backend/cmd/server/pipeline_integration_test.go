//go:build integration

package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.uber.org/goleak"

	"ft_lgtm/backend/internal/compiler"
	"ft_lgtm/backend/internal/run"
	"ft_lgtm/backend/internal/shorturl"
	"ft_lgtm/backend/internal/wasm"
)

// L2 tests (rules/testing.md TS12): real toolchains, Wasmtime, Landlock and rlimits. Run as a non-root user in the
// test stage of the backend image, where the LGTM_*_DIR variables name the toolchains. Fixtures are built only for the wasm
// target and run only in the sandbox (rules/security.md G1).
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && (os.Args[1] == compiler.HelperCommand || os.Args[1] == wasm.ChildCommand) {
		os.Exit(runSubcommand(os.Args[1:]))
	}
	if err := boundThreadStacks(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(failedStatus)
	}
	goleak.VerifyTestMain(m)
}

type integration struct {
	env environment
}

func newIntegration(t *testing.T) integration {
	t.Helper()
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
		toolchainDir:      toolchainVariable(t, "LGTM_TOOLCHAIN_DIR"),
		rustDir:           toolchainVariable(t, "LGTM_RUST_DIR"),
		goDir:             toolchainVariable(t, "LGTM_GO_DIR"),
		assemblyScriptDir: toolchainVariable(t, "LGTM_ASSEMBLYSCRIPT_DIR"),
		linkCommandFile:   filepath.Join(directory, "link-command"),
		systemLibraryDirs: []string{"/usr/lib", "/usr/lib64"},
		profiling:         true,
	}
	return integration{env: env}
}

func toolchainVariable(t *testing.T, name string) string {
	t.Helper()
	directory := os.Getenv(name)
	if directory == "" {
		t.Fatalf("%s must name a toolchain directory", name)
	}
	return directory
}

// cCompiler returns the C strategy with another compile timeout.
func (i integration) cCompiler(t *testing.T, timeout time.Duration) *compiler.Compiler {
	t.Helper()
	config := compilerConfig(i.env, i.env.toolchainDir)
	config.Timeout = timeout
	c, err := compiler.NewC(config, string(readFile(t, filepath.Dir(i.env.linkCommandFile), filepath.Base(i.env.linkCommandFile))))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (i integration) pipeline(t *testing.T) *run.Pipeline {
	t.Helper()
	return i.pipelineWith(t, runtimeConfig(i.env), i.compilers(t))
}

func (i integration) compilers(t *testing.T) map[run.Language]run.Compiler {
	t.Helper()
	compilers, err := newCompilers(i.env)
	if err != nil {
		t.Fatal(err)
	}
	return compilers
}

func (i integration) pipelineWith(t *testing.T, runtime wasm.Config, compilers map[run.Language]run.Compiler) *run.Pipeline {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	shortURLs := shorturl.New(filepath.Join(t.TempDir(), "short-urls.db"), shortURLBusyTimeout, nil, logger)
	t.Cleanup(func() {
		if err := shortURLs.Close(); err != nil {
			t.Error(err)
		}
	})
	ports := run.Ports{
		Compilers: compilers,
		Runtime:   wasm.NewRuntime(runtime),
		Uploader:  noKubo{},
		ShortURLs: shortURLs,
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
	return runSource(t, pipeline, "c", source)
}

func runSource(t *testing.T, pipeline *run.Pipeline, language run.Language, source string) run.Result {
	t.Helper()
	result, err := pipeline.Run(t.Context(), run.Request{Language: language, Source: source})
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
