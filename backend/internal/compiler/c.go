package compiler

import (
	"path/filepath"
	"regexp"
)

// cCrash matches a line that clang or wasm-ld prints when it crashes or aborts; a crash can end with status 1, like an
// ordinary error (application.md §4.2), so the exit status alone does not identify it. Anchored at the line start, or
// after the name of the driver, it does not match a program that only quotes such a text.
const cCrash = `(?m)^(PLEASE submit a bug report to |Stack dump:$|LLVM ERROR: )` +
	`|^(\S*/)?clang[^:\s]*: error: (.* frontend command failed|unable to execute command)`

// cDiagnostic matches a diagnostic with a source location. Its file name comes from the program, through #line.
const cDiagnostic = `(?m)^.*:\d+:\d+: (fatal error|error|warning|note): .*$`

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
		crashed:    func(status stepStatus) bool { return cCrashed(status.output) },
		steps:      func(string) ([][]string, error) { return [][]string{compile, link}, nil },
	})
}

func cCrashed(output []byte) bool {
	messages := regexp.MustCompile(cDiagnostic).ReplaceAll(output, nil)
	return regexp.MustCompile(cCrash).Match(messages)
}
