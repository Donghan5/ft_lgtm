package compiler

import (
	"bytes"
	"path/filepath"
)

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

// NewC compiles C with wasi-sdk: compile and link are separate steps with fixed argv (B1, S3). linkCommand is the
// `clang -###` output recorded when the backend image was built; the wasm-ld argv is derived from it.
func NewC(config Config, linkCommand string) (*Compiler, error) {
	link, err := parseLinkCommand(linkCommand, filepath.Join(config.ToolchainDir, "bin", "wasm-ld"))
	if err != nil {
		return nil, err
	}
	if config.Profiling {
		link = append(link, countingLinkArguments(config.ToolchainDir)...)
	}
	compile := []string{filepath.Join(config.ToolchainDir, "bin", "clang"), wasmTarget, "-O2", "-std=gnu23",
		"-fno-crash-diagnostics", "-D_WASI_EMULATED_PROCESS_CLOCKS", "-c", "main.c", "-o", objectFile}
	return newCompiler(config, strategy{
		sourceFile: "main.c",
		crashed:    func(status stepStatus) bool { return hasCrashMarker(status.output) },
		steps:      func(string) ([][]string, error) { return [][]string{compile, link}, nil },
	})
}

func hasCrashMarker(output []byte) bool {
	for _, marker := range crashMarkers() {
		if bytes.Contains(output, marker) {
			return true
		}
	}
	return false
}
