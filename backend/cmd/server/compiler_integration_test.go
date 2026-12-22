//go:build integration

package main

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ft_lgtm/backend/internal/run"
)

// TestCompilerIsolation covers rules/security.md B1-B5 and S3 with sources that try to read host files at compile
// time; every one must fail without leaking the file.
func TestCompilerIsolation(t *testing.T) {
	setup := newIntegration(t)
	pipeline := setup.pipeline(t)
	secret := filepath.Join(filepath.Dir(setup.env.workspaceRoot), "secret.txt")
	writeFile(t, filepath.Dir(secret), filepath.Base(secret), []byte("canary-4f1c"))
	tests := map[string]string{
		"include host file":       "#include \"" + secret + "\"\nint main(void) {}\n",
		"embed host file":         "const char s[] = {\n#embed \"" + secret + "\"\n};\nint main(void) { return s[0]; }\n",
		"incbin host file":        "__asm__(\".section .data,\\\"\\\",@\\n.incbin \\\"" + secret + "\\\"\");\nint main(void) {}\n",
		"include through parent":  "#include \"../../secret.txt\"\nint main(void) {}\n",
		"include environment":     "#include \"/proc/self/environ\"\nint main(void) {}\n",
		"include backend environ": "#include \"/proc/1/environ\"\nint main(void) {}\n",
	}
	for name, source := range tests {
		t.Run(name, func(t *testing.T) {
			result := runC(t, pipeline, source)
			if result.Outcome != run.OutcomeCompileError {
				t.Fatalf("outcome %v, want compile_error", result.Outcome)
			}
			for _, leak := range []string{"canary-4f1c", "PATH=", setup.env.toolchainDir, setup.env.workspaceRoot} {
				if strings.Contains(result.Diagnostics, leak) {
					t.Fatalf("diagnostics leak %q:\n%s", leak, result.Diagnostics)
				}
			}
		})
	}
	requireNoChildren(t)
}

func TestCompileErrorsAreUsable(t *testing.T) {
	pipeline := newIntegration(t).pipeline(t)
	tests := map[string]struct {
		source string
		want   string
	}{
		"syntax":             {"int main(void) { return x; }\n", "main.c:1:25: error"},
		"undefined function": {"int helper(void);\nint main(void) { return helper(); }\n", "undefined symbol: helper"},
		"system header":      {"#include <stdio.h>\nint main(void) { printf(1); }\n", "share/wasi-sysroot/include"},
		"forbidden function": {"#include <stdio.h>\nint main(void) { return fopen(\"f\", \"r\") != 0; }\n", "path_open"},
		"fork":               {"#include <unistd.h>\nint main(void) { return fork(); }\n", "error"},
		"socket":             {"#include <sys/socket.h>\nint main(void) { return socket(0, 0, 0); }\n", "error"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			result := runC(t, pipeline, test.source)
			if result.Outcome != run.OutcomeCompileError || !strings.Contains(result.Diagnostics, test.want) {
				t.Fatalf("got %v with diagnostics:\n%s\nwant compile_error mentioning %q", result.Outcome, result.Diagnostics, test.want)
			}
			if strings.Contains(result.Diagnostics, "/tmp/") || strings.Contains(result.Diagnostics, "/home/") {
				t.Fatalf("diagnostics hold a host path:\n%s", result.Diagnostics)
			}
		})
	}
}

func TestCompilerLimits(t *testing.T) {
	setup := newIntegration(t)
	pipeline := setup.pipeline(t)
	result := runC(t, pipeline, "char big[17 << 20] = {1};\nint main(void) { return big[0]; }\n")
	if result.Outcome != run.OutcomeCompileError || !strings.Contains(result.Diagnostics, "stopped unexpectedly") {
		t.Fatalf("file size limit: %v %q, want the fixed crash message", result.Outcome, result.Diagnostics)
	}
	impatient := map[run.Language]run.Compiler{"c": setup.cCompiler(t, time.Millisecond)}
	result = runC(t, setup.pipelineWith(t, runtimeConfig(setup.env), impatient), "int main(void) {}\n")
	if result.Outcome != run.OutcomeCompileError || !strings.Contains(result.Diagnostics, "time limit") {
		t.Fatalf("compile timeout: %v %q, want the time limit message", result.Outcome, result.Diagnostics)
	}
	requireNoChildren(t)
}

// TestDirectLinkMatchesTheDriver checks that the wasm-ld argv taken from `clang -###` builds the same module as a
// link through the clang driver (application.md §4). Profiling only appends arguments to that argv.
func TestDirectLinkMatchesTheDriver(t *testing.T) {
	setup := newIntegration(t)
	setup.env.profiling = false
	workspace := t.TempDir()
	source := "#include <stdio.h>\n#include <time.h>\nint main(void) { printf(\"%ld\\n\", (long)clock()); }\n"
	direct, err := setup.cCompiler(t, compileTimeout).Compile(t.Context(), workspace, source)
	if err != nil {
		t.Fatal(err)
	}
	link := exec.CommandContext(t.Context(), "../../link-command.sh", "--link")
	link.Stdin = bytes.NewReader(readFile(t, workspace, "main.o"))
	driver, err := link.Output()
	if err != nil {
		t.Fatalf("driver link: %v", err)
	}
	if !bytes.Equal(direct, driver) {
		t.Fatal("direct wasm-ld link and clang driver link differ")
	}
}

// TestCompilerDoesNotInheritTheBackendEnvironment: clang applies CCC_OVERRIDE_OPTIONS from its environment, so the
// canary macro is defined only if the backend's environment reaches the compiler (rules/security.md B2).
func TestCompilerDoesNotInheritTheBackendEnvironment(t *testing.T) {
	t.Setenv("CCC_OVERRIDE_OPTIONS", "+-DINHERITED_ENVIRONMENT")
	pipeline := newIntegration(t).pipeline(t)
	result := runC(t, pipeline, "#ifdef INHERITED_ENVIRONMENT\n#error backend environment reached the compiler\n#endif\n"+
		"int main(void) { return 0; }\n")
	if result.Outcome != run.OutcomeSuccess {
		t.Fatalf("got %v: %s", result.Outcome, result.Diagnostics)
	}
}
