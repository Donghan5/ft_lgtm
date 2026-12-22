package compiler

import "path/filepath"

// countingObject is built from backend/toolchains/c/allocations.c by backend/Dockerfile.
const countingObject = "allocations.o"

// countingLinkArguments make wasm-ld send the guest's allocation calls through countingObject, which adds no import
// (rules/security.md I5), and export its counters to internal/wasm.
func countingLinkArguments(toolchainDir string) []string {
	return []string{filepath.Join(toolchainDir, countingObject), "--wrap=malloc", "--wrap=calloc", "--wrap=realloc",
		"--wrap=aligned_alloc", "--wrap=posix_memalign", "--export-if-defined=__lgtm_allocations"}
}
