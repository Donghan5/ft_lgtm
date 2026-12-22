package compiler

import (
	"path/filepath"

	"golang.org/x/sys/unix"
)

// rustcPanicStatus is the exit status of rustc after an internal error; an ordinary error exits with 1.
const rustcPanicStatus = 101

// NewRust compiles Rust with rustc, which starts its own linker (S3). rustc keeps its temporary directories in the
// workspace.
func NewRust(config Config) (*Compiler, error) {
	compile := []string{filepath.Join(config.ToolchainDir, "bin", "rustc"), wasmTarget, "--edition=2024", "--crate-name=main",
		"-Copt-level=2", "-Ccodegen-units=1", "-Cstrip=debuginfo", "-Clink-arg=--threads=1", "-o", moduleFile, "main.rs"}
	if config.Profiling {
		for _, argument := range countingLinkArguments(config.ToolchainDir) {
			compile = append(compile, "-Clink-arg="+argument)
		}
	}
	return newCompiler(config, strategy{
		sourceFile:      "main.rs",
		environment:     []string{"TMPDIR=.", "RUSTC_ICE=0"},
		workspaceAccess: unix.LANDLOCK_ACCESS_FS_MAKE_DIR | unix.LANDLOCK_ACCESS_FS_REMOVE_DIR,
		crashed:         func(status stepStatus) bool { return status.exitCode == rustcPanicStatus },
		steps:           func(string) ([][]string, error) { return [][]string{compile}, nil },
	})
}
