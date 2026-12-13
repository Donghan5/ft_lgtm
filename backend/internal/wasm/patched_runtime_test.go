package wasm

import (
	"os"
	"regexp"
	"testing"
)

// patchedRuntimeVersion is the Wasmtime C API that backend/wasmtime-binding.sh installs. 51.0.0, which the published
// binding embeds, has two critical sandbox escapes that govulncheck cannot see (poc/wasmtime-go/RESULTS.md §6).
const patchedRuntimeVersion = "51.0.1"

func TestPatchedRuntimeIsLinked(t *testing.T) {
	binary, err := os.ReadFile("/proc/self/exe")
	if err != nil {
		t.Fatal(err)
	}
	versions := regexp.MustCompile(`version: (\d+\.\d+\.\d+)\n\nThis is a bug in Wasmtime`).FindAllSubmatch(binary, -1)
	if len(versions) == 0 {
		t.Fatal("no Wasmtime version found in the test binary")
	}
	for _, version := range versions {
		if found := string(version[1]); found != patchedRuntimeVersion {
			t.Errorf("linked Wasmtime %s, want %s: run backend/wasmtime-binding.sh", found, patchedRuntimeVersion)
		}
	}
}
