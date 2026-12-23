//go:build integration

package main

import (
	"bytes"
	"embed"
	"slices"
	"strings"
	"testing"

	"ft_lgtm/backend/internal/run"
)

// Programs with one hot function, spinHot or spin_hot, that runs for about 100 ms, and one with a known allocation.
var profiledPrograms = map[run.Language]struct {
	hot         string
	path        []string
	source      string
	allocations bool
}{
	"c": {"spin_hot", []string{"main", "spin_hot"}, `#include <stdio.h>
#include <stdlib.h>
__attribute__((noinline)) unsigned spin_hot(unsigned x) {
  for (unsigned i = 0; i < 2000000; i++) x = ((x ^ i) * 16777619u) << 5 | x >> 27;
  return x;
}
int main(void) {
  unsigned x = 1;
  char *volatile kept = malloc(2000000);
  for (int i = 0; i < 50; i++) x = spin_hot(x);
  printf("%u %d\n", x, kept != NULL);
}
`, true},
	"rust": {"main::spin_hot", []string{"main::main", "main::spin_hot"}, `#[inline(never)]
fn spin_hot(seed: u32) -> u32 {
    (0..2_000_000u32).fold(seed, |x, i| (x ^ i).wrapping_mul(16777619).rotate_left(5))
}
fn main() {
    let kept = std::hint::black_box(vec![1u8; 2_000_000]);
    println!("{} {}", (0..50).fold(1, |x, _| spin_hot(x)), kept.len());
}
`, true},
	"go": {"main.spinHot", []string{"main.main", "main.spinHot"}, `package main

import "fmt"

var kept []byte

//go:noinline
func spinHot(x uint32) uint32 {
	for i := range uint32(2000000) {
		x = (x ^ i) * 16777619
		x = x<<5 | x>>27
	}
	return x
}

func main() {
	kept = make([]byte, 2000000)
	x := uint32(1)
	for range 50 {
		x = spinHot(x)
	}
	fmt.Println(x, len(kept))
}
`, false},
	"assemblyscript": {"~start", []string{"~start"}, `const kept = new Uint8Array(2000000);
let x: u32 = 1;
for (let i: u32 = 0; i < 100000000; i++) x = rotl<u32>((x ^ i) * 16777619, 5);
console.log(x.toString() + " " + kept.length.toString());
`, true},
}

// TestProfilesOfEveryLanguage covers rules/testing.md PF2 and PF4 in the product.
func TestProfilesOfEveryLanguage(t *testing.T) {
	pipeline := newIntegration(t).pipeline(t)
	for language, program := range profiledPrograms {
		t.Run(string(language), func(t *testing.T) {
			result := runSource(t, pipeline, language, program.source)
			profile := result.Execution.Profile
			if result.Outcome != run.OutcomeSuccess || profile == nil || profile.Err != nil {
				t.Fatalf("outcome %v, profile %+v: %s", result.Outcome, profile, result.Diagnostics)
			}
			t.Logf("%+v allocations %+v", *profile, profile.Allocations)
			requireUsage(t, profile, program.hot)
			if len(profile.HotPaths) == 0 || !slices.Equal(profile.HotPaths[0].Functions, program.path) {
				t.Errorf("hot paths %v, want %v first", profile.HotPaths, program.path)
			}
			requireAllocations(t, profile.Allocations, program.allocations)
		})
	}
}

func requireUsage(t *testing.T, profile *run.Profile, hot string) {
	t.Helper()
	if len(profile.HotFunctions) == 0 || profile.HotFunctions[0].Name != hot || profile.Samples == 0 || profile.CPUTime <= 0 {
		t.Errorf("hot functions %v of %d samples in %v, want %s first", profile.HotFunctions, profile.Samples, profile.CPUTime, hot)
	}
	if profile.InitialMemoryBytes <= 0 || profile.PeakMemoryBytes-profile.InitialMemoryBytes < 1<<20 {
		t.Errorf("memory %d to %d, want growth for 2 MB", profile.InitialMemoryBytes, profile.PeakMemoryBytes)
	}
}

func requireAllocations(t *testing.T, allocations *run.Allocations, hasCounters bool) {
	t.Helper()
	if !hasCounters {
		if allocations != nil {
			t.Errorf("allocations %+v of a language without counters", allocations)
		}
		return
	}
	if allocations == nil || allocations.Count < 1 || allocations.Count > 20 ||
		allocations.RequestedBytes < 2000000 || allocations.RequestedBytes > 2100000 {
		t.Errorf("allocations %+v, want about 2,000,000 bytes", allocations)
	}
}

func TestAllocationsAreCountedExactly(t *testing.T) {
	pipeline := newIntegration(t).pipeline(t)
	tests := map[string]struct {
		source string
		want   run.Allocations
	}{
		"every function": {`#include <stdlib.h>
int main(void) {
  void *volatile a = malloc(1000);
  void *volatile b = calloc(10, 100);
  a = realloc(a, 5000);
  void *volatile c = aligned_alloc(64, 640);
  void *d; if (posix_memalign(&d, 64, 128)) return 1;
  void *volatile failed = malloc(100000000);
  free(a), free(b), free(c), free(d);
  return failed != NULL;
}
`, run.Allocations{Count: 5, RequestedBytes: 7768}},
		"none": {"int main(void) { return 0; }\n", run.Allocations{}},
		"own allocator": {`#include <stddef.h>
static char heap[1024]; static size_t used;
void *malloc(size_t n) { void *p = heap + used; used += n; return p; }
void free(void *p) { (void)p; }
int main(void) { char *volatile p = malloc(10); p[0] = 0; int first = p[0]; free(p); return first; }
`, run.Allocations{}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			result := runC(t, pipeline, test.source)
			profile := result.Execution.Profile
			if result.Outcome != run.OutcomeSuccess || profile == nil || profile.Allocations == nil {
				t.Fatalf("outcome %v, profile %+v: %s", result.Outcome, profile, result.Diagnostics)
			}
			if *profile.Allocations != test.want {
				t.Fatalf("got %+v, want %+v", *profile.Allocations, test.want)
			}
		})
	}
}

// cCases also holds the names that the counters could take from a guest.
var cCases = []outcomeCase{
	{language: "c", name: "success", source: "#include <stdio.h>\nint main(void) { puts(\"hello\"); return 3; }"},
	{language: "c", name: "compile error", source: "int main(void) { return x; }"},
	{language: "c", name: "trap", source: "int main(void) { __builtin_trap(); }"},
	{language: "c", name: "time", source: "int main(void) { volatile unsigned long n = 0; for (;;) n++; }"},
	{language: "c", name: "output", source: "#include <stdio.h>\nint main(void) { for (;;) puts(\"x\"); }"},
	{language: "c", name: "memory", source: "static char big[12 << 20];\nint main(void) { ((volatile char *)big)[1] = 1; return big[0]; }"},
	{language: "c", name: "failed allocation", source: "#include <stdio.h>\n#include <stdlib.h>\nint main(void) { int n = 0; while (malloc(100000)) n++; printf(\"%d\\n\", n); }"},
	{language: "c", name: "own counter name", source: "int lgtm_allocations = 1;\nint main(void) { return lgtm_allocations - 1; }"},
	{language: "assemblyscript", name: "own counter name", source: "export const lgtm_allocation_count: i32 = 1; console.log(lgtm_allocation_count.toString());"},
	{language: "c", name: "denied import", source: "#include <stdio.h>\nint main(void) { return fopen(\"/etc/passwd\", \"r\") != NULL; }"},
}

// TestProfilingChangesNoOutcome runs the C and polyglot cases with and without profiling, as many at once as there are slots
// (rules/testing.md PF5, rules/security.md I5).
func TestProfilingChangesNoOutcome(t *testing.T) {
	setup := newIntegration(t)
	profiled := setup.pipeline(t)
	setup.env.profiling = false
	setup.env.workspaceRoot += "-plain"
	plain := setup.pipeline(t)
	turns := make(chan struct{}, executionSlots)
	for _, test := range slices.Concat(cCases, polyglotCases) {
		t.Run(string(test.language)+" "+test.name, func(t *testing.T) {
			t.Parallel()
			turns <- struct{}{}
			defer func() { <-turns }()
			on, off := runSource(t, profiled, test.language, test.source), runSource(t, plain, test.language, test.source)
			if off.Execution.Profile != nil {
				t.Fatal("profile without profiling")
			}
			if on.Outcome != off.Outcome || on.Limit != off.Limit || on.Trap != off.Trap || on.Diagnostics != off.Diagnostics ||
				on.Execution.ExitCode != off.Execution.ExitCode || !bytes.Equal(on.Execution.Stdout, off.Execution.Stdout) {
				t.Fatalf("with profiling %v %q %q %q exit %d stdout %.200q, without %v %q %q %q exit %d stdout %.200q",
					on.Outcome, on.Limit, on.Trap, on.Diagnostics, on.Execution.ExitCode, on.Execution.Stdout,
					off.Outcome, off.Limit, off.Trap, off.Diagnostics, off.Execution.ExitCode, off.Execution.Stdout)
			}
		})
	}
}

// TestProfilingAddsNoImport compares the import sections of both builds of a program (rules/security.md I5, PF6).
func TestProfilingAddsNoImport(t *testing.T) {
	setup := newIntegration(t)
	profiled := setup.compilers(t)
	setup.env.profiling = false
	plain := setup.compilers(t)
	for language, program := range profiledPrograms {
		t.Run(string(language), func(t *testing.T) {
			on, off := importNames(t, profiled[language], program.source), importNames(t, plain[language], program.source)
			if len(off) == 0 || !slices.Equal(on, off) {
				t.Fatalf("imports with profiling %q, without %q", on, off)
			}
		})
	}
}

// importNames returns the WASI functions that the module imports, sorted. An import from another module fails
// TestProfilesOfEveryLanguage, which runs the same programs through the import check.
func importNames(t *testing.T, compiler run.Compiler, source string) []string {
	t.Helper()
	module, err := compiler.Compile(t.Context(), t.TempDir(), source)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	marker := []byte("\x16wasi_snapshot_preview1")
	for rest := module; ; {
		_, after, found := bytes.Cut(rest, marker)
		if !found {
			slices.Sort(names)
			return names
		}
		names = append(names, string(after[1:1+after[0]]))
		rest = after
	}
}

//go:embed testdata
var hostileGuests embed.FS

// TestDivergingStacksStopOnlyTheSampling covers the memory bound of application.md §10.
func TestDivergingStacksStopOnlyTheSampling(t *testing.T) {
	setup := newIntegration(t)
	pipeline := setup.pipeline(t)
	for language, file := range map[run.Language]string{"c": "branching_recursion.c", "go": "branching_recursion.go.txt"} {
		branching, err := hostileGuests.ReadFile("testdata/" + file)
		if err != nil {
			t.Fatal(err)
		}
		result := runSource(t, pipeline, language, string(branching))
		if profile := result.Execution.Profile; result.Limit != run.LimitTime || profile == nil || profile.Err != nil || !profile.Truncated {
			t.Errorf("%s: %v, limit %q, profile %+v; want the time limit and a truncated profile", file, result.Outcome, result.Limit, profile)
		}
	}
}

// TestOversizedProfileIsDropped covers the size bound of application.md §10.
func TestOversizedProfileIsDropped(t *testing.T) {
	setup := newIntegration(t)
	small := runtimeConfig(setup.env)
	small.ProfileBytes = 100
	setup.env.workspaceRoot += "-small"
	result := runC(t, setup.pipelineWith(t, small, setup.compilers(t)), "int main(void) { return 0; }\n")
	if profile := result.Execution.Profile; result.Outcome != run.OutcomeSuccess || profile == nil || profile.Err == nil ||
		!strings.Contains(profile.Err.Error(), "size limit") {
		t.Errorf("oversized profile: %v, %+v; want success and a lost profile", result.Outcome, profile)
	}
	requireNoChildren(t)
}
