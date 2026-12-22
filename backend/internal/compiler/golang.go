package compiler

import (
	"path/filepath"
	"regexp"
)

// goCrash matches a line that the Go compiler or linker prints when it fails itself. Anchored at the line start, or
// after the position, it does not match a program that only quotes such a text.
const goCrash = `(?m)^(\S+: )?internal compiler error: |^(fatal error|panic|runtime): `

// NewGo compiles Go with the standard compiler and linker, without the go command, against the standard library that
// the backend image builds from backend/toolchains/go. -trimpath keeps the workspace out of diagnostics and panics.
func NewGo(config Config) (*Compiler, error) {
	tool := func(name string) string { return filepath.Join(config.ToolchainDir, name) }
	link := []string{tool("link"), "-importcfg", tool("importcfg.link"), "-buildmode=exe", "-w"}
	if !config.Profiling {
		// -s removes the function names.
		link = append(link, "-s")
	}
	link = append(link, "-o", moduleFile, objectFile)
	crash := regexp.MustCompile(goCrash)
	return newCompiler(config, strategy{
		sourceFile:  "main.go",
		environment: []string{"GOOS=wasip1", "GOARCH=wasm", "GOMAXPROCS=2"},
		crashed:     func(status stepStatus) bool { return crash.Match(status.output) },
		steps: func(workspace string) ([][]string, error) {
			compile := []string{tool("compile"), "-p", "main", "-complete", "-trimpath", workspace,
				"-importcfg", tool("importcfg"), "-o", objectFile, "main.go"}
			return [][]string{compile, link}, nil
		},
	})
}
