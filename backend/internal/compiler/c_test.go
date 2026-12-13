package compiler

import (
	"errors"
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
	compiler := &C{config: Config{ToolchainDir: testToolchain}}
	output := "/work/ws-1/main.c:2:10: fatal error: 'nope.h' file not found\n" +
		"In file included from /opt/wasi-sdk/share/wasi-sysroot/include/wasm32-wasip1/stdio.h:3:\n" +
		"/opt/wasi-sdk/bin/wasm-ld: error: main.o: undefined symbol: main\n"
	got := compiler.withoutHostPaths([]byte(output), "/work/ws-1")
	if strings.Contains(got, "/opt") || strings.Contains(got, "/work") {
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
	if !hasCrashMarker([]byte(crashed)) {
		t.Fatal("clang crash output not recognised")
	}
	if hasCrashMarker([]byte("main.c:1:1: error: unknown type name 'x'\n")) {
		t.Fatal("ordinary error taken for a crash")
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

func TestNewCRequiresAnAbsoluteToolchain(t *testing.T) {
	if _, err := NewC(Config{ToolchainDir: "wasi-sdk", LinkCommand: driverOutput}); err == nil {
		t.Fatal("NewC accepted a relative toolchain directory")
	}
	compiler, err := NewC(Config{ToolchainDir: testToolchain, LinkCommand: driverOutput})
	if err != nil {
		t.Fatal(err)
	}
	if compiler.compileArgv[0] != testToolchain+"/bin/clang" || !slices.Contains(compiler.compileArgv, "-fno-crash-diagnostics") {
		t.Fatalf("compile argv = %q", compiler.compileArgv)
	}
}
