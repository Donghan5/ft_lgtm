package compiler

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
)

const testToolchain = "/opt/wasi-sdk"

const driverOutput = `clang version 23.1.0
Target: wasm32-unknown-wasip1
Thread model: posix
InstalledDir: /opt/wasi-sdk/bin
 "/opt/wasi-sdk/bin/wasm-ld" "-m" "wasm32" "-L/opt/wasi-sdk/share/wasi-sysroot/lib/wasm32-wasip1" ` +
	`"/opt/wasi-sdk/share/wasi-sysroot/lib/wasm32-wasip1/crt1-command.o" "main.o" "-lwasi-emulated-process-clocks" ` +
	`"-z" "stack-size=1048576" "-lc" "-o" "main.wasm"
`

func TestParseLinkCommand(t *testing.T) {
	argv, err := parseLinkCommand(driverOutput, testToolchain+"/bin/wasm-ld")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/opt/wasi-sdk/bin/wasm-ld", "-m", "wasm32", "-L/opt/wasi-sdk/share/wasi-sysroot/lib/wasm32-wasip1",
		"/opt/wasi-sdk/share/wasi-sysroot/lib/wasm32-wasip1/crt1-command.o", "main.o", "-lwasi-emulated-process-clocks",
		"-z", "stack-size=1048576", "-lc", "-o", "main.wasm"}
	if !slices.Equal(argv, want) {
		t.Fatalf("argv = %q\nwant %q", argv, want)
	}
}

func TestParseLinkCommandUnescapes(t *testing.T) {
	line := ` "/l/wasm-ld" "a\"b" "c\\d" "\$e" "main.o" "-o" "main.wasm"`
	argv, err := parseLinkCommand(line, "/l/wasm-ld")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"/l/wasm-ld", `a"b`, `c\d`, "$e", "main.o", "-o", "main.wasm"}; !slices.Equal(argv, want) {
		t.Fatalf("argv = %q, want %q", argv, want)
	}
}

func TestParseLinkCommandRejects(t *testing.T) {
	tests := map[string]string{
		"other linker":  ` "/usr/bin/ld" "main.o" "-o" "main.wasm"`,
		"no object":     ` "/opt/wasi-sdk/bin/wasm-ld" "-o" "main.wasm"`,
		"other output":  ` "/opt/wasi-sdk/bin/wasm-ld" "main.o" "-o" "a.out"`,
		"unquoted":      ` /opt/wasi-sdk/bin/wasm-ld main.o -o main.wasm`,
		"unterminated":  ` "/opt/wasi-sdk/bin/wasm-ld" "main.o`,
		"dangling":      ` "/opt/wasi-sdk/bin/wasm-ld" "main.o\`,
		"empty":         ``,
		"error message": "clang: error: no such file or directory: 'main.o'\n",
	}
	for name, output := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := parseLinkCommand(output, testToolchain+"/bin/wasm-ld"); !errors.Is(err, errLinkCommand) {
				t.Fatalf("parseLinkCommand() error = %v, want errLinkCommand", err)
			}
		})
	}
}

func TestDiagnosticsHaveNoHostPaths(t *testing.T) {
	compiler := &Compiler{config: Config{ToolchainDir: testToolchain}}
	output := "/work/ws-1/main.c:2:10: fatal error: 'nope.h' file not found\n" +
		"In file included from /opt/wasi-sdk/share/wasi-sysroot/include/wasm32-wasip1/stdio.h:3:\n" +
		"/opt/wasi-sdk/bin/wasm-ld: error: main.o: undefined symbol: main\n" +
		"ERROR TS2322 in ../../opt/wasi-sdk/lib.ts(1,1)\n"
	got := compiler.withoutHostPaths([]byte(output), "/work/ws-1")
	if strings.Contains(got, "opt/") || strings.Contains(got, "/work") {
		t.Fatalf("diagnostics keep a host path:\n%s", got)
	}
	for _, kept := range []string{"main.c:2:10:", "share/wasi-sysroot/include/wasm32-wasip1/stdio.h:3:", "wasm-ld: error:"} {
		if !strings.Contains(got, kept) {
			t.Errorf("diagnostics lost %q:\n%s", kept, got)
		}
	}
}

func TestCrashMarkers(t *testing.T) {
	crashed := "PLEASE submit a bug report to https://github.com/llvm/llvm-project/issues/\nStack dump:\n0. Program arguments: /opt/wasi-sdk/bin/clang"
	if !cCrashed([]byte(crashed)) {
		t.Fatal("clang crash output not recognised")
	}
	for _, line := range []string{"LLVM ERROR: out of memory",
		"clang: error: unable to execute command: Segmentation fault",
		"/opt/wasi-sdk/bin/clang-23: error: clang frontend command failed with exit code 139"} {
		if !cCrashed([]byte("main.c:1:1: warning: x\n" + line + "\n")) {
			t.Errorf("%q not recognised as a crash", line)
		}
	}
	for _, ordinary := range []string{
		"main.c:1:1: error: unknown type name 'x'\n",
		"main.c:2:21: error: use of undeclared identifier 'x'\n    2 |   puts(\"Stack dump:\"); x;\n",
		"main.c:1:2: error: unable to execute command\n    1 | #error unable to execute command\n",
		"main.c:1:2: error: LLVM ERROR: PLEASE submit a bug report\n",
		"LLVM ERROR:1:2: error: file named by #line\n",
		"Stack dump:1:2: error: file named by #line\n",
		"PLEASE submit a bug report:1:2: error: file named by #line\n",
		"LLVM ERROR: example:1:2: error: file named by #line\n",
		"PLEASE submit a bug report to example:1:2: fatal error: file named by #line\n",
	} {
		if cCrashed([]byte(ordinary)) {
			t.Errorf("ordinary error taken for a crash: %q", ordinary)
		}
	}
}

func TestCappedBufferKeepsTheStart(t *testing.T) {
	buffer := newCappedBuffer(5)
	for _, chunk := range []string{"abc", "def", "ghi"} {
		if written, err := buffer.Write([]byte(chunk)); written != len(chunk) || err != nil {
			t.Fatalf("Write(%q) = %d, %v", chunk, written, err)
		}
	}
	if got := string(buffer.Bytes()); got != "abcde\n[output truncated]\n" {
		t.Fatalf("Bytes() = %q", got)
	}
	exact := newCappedBuffer(3)
	if _, err := exact.Write([]byte("abc")); err != nil || string(exact.Bytes()) != "abc" {
		t.Fatalf("Bytes() = %q, %v; want abc", exact.Bytes(), err)
	}
}

func TestCompilersRequireAnAbsoluteToolchain(t *testing.T) {
	relative := Config{ToolchainDir: "toolchain"}
	constructors := map[string]func() (*Compiler, error){
		"c": func() (*Compiler, error) {
			return NewC(relative, strings.ReplaceAll(driverOutput, testToolchain, "toolchain"))
		},
		"rust":           func() (*Compiler, error) { return NewRust(relative) },
		"go":             func() (*Compiler, error) { return NewGo(relative) },
		"assemblyscript": func() (*Compiler, error) { return NewAssemblyScript(relative) },
	}
	for name, construct := range constructors {
		t.Run(name, func(t *testing.T) {
			if _, err := construct(); err == nil || !strings.Contains(err.Error(), "must be absolute") {
				t.Fatalf("error = %v, want the relative toolchain directory refused", err)
			}
		})
	}
}

func TestCrashesAreToldFromErrors(t *testing.T) {
	config := Config{ToolchainDir: testToolchain}
	golang, goErr := NewGo(config)
	rust, rustErr := NewRust(config)
	assemblyScript, assemblyScriptErr := NewAssemblyScript(config)
	if err := errors.Join(goErr, rustErr, assemblyScriptErr); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		compiler *Compiler
		exitCode int
		output   string
		crashed  bool
	}{
		{"go internal error", golang, 2, "main.go:5:3: internal compiler error: bad node\n\nPlease file a bug report", true},
		{"go out of memory", golang, 2, "fatal error: runtime: out of memory\n", true},
		{"go error quoting a crash", golang, 2, "main.go:3:9: undefined: x (\"internal compiler error: \")\n", false},
		{"rustc panic", rust, 101, "error: the compiler unexpectedly panicked. this is a bug.\n", true},
		{"rust error quoting a crash", rust, 1, "error: internal compiler error\n --> main.rs:1:13\n", false},
		{"asc crash", assemblyScript, 1, "\n▌ Whoops, the AssemblyScript compiler has crashed during compile :-(\n", true},
		{"node error", assemblyScript, 1, "Error: lost\n    at file:///x.js:1:1\n\nNode.js v26.15.0\n", true},
		{"asc error quoting a crash", assemblyScript, 1, "ERROR TS2322: x\n 1 │ // ▌ Whoops, Node.js v26\n", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			status := stepStatus{exitCode: test.exitCode, output: []byte(test.output)}
			if got := test.compiler.strategy.crashed(status); got != test.crashed {
				t.Fatalf("crashed = %v, want %v", got, test.crashed)
			}
		})
	}
}

type failingCloser struct{}

func (failingCloser) Close() error { return errors.New("injected") }

func TestWorkspaceCloseFailureIsLoggedAndCounted(t *testing.T) {
	failures, logs := 0, &bytes.Buffer{}
	compiler, err := NewRust(Config{ToolchainDir: testToolchain, Logger: slog.New(slog.NewTextHandler(logs, nil)),
		OnCleanupFailure: func(context.Context) { failures++ }})
	if err != nil {
		t.Fatal(err)
	}
	compiler.closeWorkspace(t.Context(), failingCloser{})
	if failures != 1 || !strings.Contains(logs.String(), "workspace not closed") {
		t.Fatalf("%d failures counted, logs %q; want 1 and a record", failures, logs)
	}
}
