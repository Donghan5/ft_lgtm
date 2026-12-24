package wasm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"ft_lgtm/backend/internal/run"
)

// sampledProfile has two samples in alpha, one in beta, which alpha called, and one without a stack.
const sampledProfile = `{"threads":[{"stringArray":["beta","alpha"],"funcTable":{"name":[1,0]},
"frameTable":{"func":[0,1]},"stackTable":{"frame":[0,1],"prefix":[null,0]},"samples":{"stack":[0,1,null,0]}}]}`

func parseHotFunctions(raw string) ([]run.HotFunction, error) {
	profile, err := parseProfile([]byte(raw))
	if err != nil {
		return nil, err
	}
	return profile.hotFunctions()
}

func TestHotFunctionsRankBySamples(t *testing.T) {
	functions, err := parseHotFunctions(sampledProfile)
	want := []run.HotFunction{{Name: "alpha", Share: 2.0 / 3}, {Name: "beta", Share: 1.0 / 3}}
	if err != nil || !slices.Equal(functions, want) {
		t.Fatalf("got %v, %v; want %v", functions, err, want)
	}
	functions, err = parseHotFunctions(`{"threads":[{"samples":{"stack":[]}}]}`)
	if err != nil || len(functions) != 0 {
		t.Fatalf("no samples: %v, %v", functions, err)
	}
}

func TestHotFunctionsKeepFiveOrderedByNameOnATie(t *testing.T) {
	raw := `{"threads":[{"stringArray":["f","e","d","c","b","a"],"funcTable":{"name":[0,1,2,3,4,5]},
"frameTable":{"func":[0,1,2,3,4,5]},"stackTable":{"frame":[0,1,2,3,4,5],"prefix":[null,null,null,null,null,null]},"samples":{"stack":[0,1,2,3,4,5]}}]}`
	functions, err := parseHotFunctions(raw)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, function := range functions {
		names = append(names, function.Name)
	}
	if got := strings.Join(names, ""); got != "abcde" {
		t.Fatalf("got %q, want abcde", got)
	}
}

func TestHotFunctionsRejectBrokenProfiles(t *testing.T) {
	for name, raw := range map[string]string{
		"truncated JSON":  sampledProfile[:40],
		"stack index":     strings.Replace(sampledProfile, "[0,1,null,0]", "[2]", 1),
		"negative index":  strings.Replace(sampledProfile, "[0,1,null,0]", "[-1]", 1),
		"frame index":     strings.Replace(sampledProfile, `"frame":[0,1]`, `"frame":[7,1]`, 1),
		"function index":  strings.Replace(sampledProfile, `"func":[0,1]`, `"func":[7,1]`, 1),
		"name index":      strings.Replace(sampledProfile, `"name":[1,0]`, `"name":[7,0]`, 1),
		"empty transport": "",
		"no profile":      "null",
		"no thread table": "{}",
		"no thread":       `{"threads":[]}`,
	} {
		if _, err := parseHotFunctions(raw); !errors.Is(err, errMalformedProfile) {
			t.Errorf("%s: %v, want errMalformedProfile", name, err)
		}
	}
}

func chainProfile(t *testing.T, names ...string) string {
	t.Helper()
	indices, callers := make([]int, len(names)), make([]*int, len(names))
	for i := range names {
		indices[i] = i
		if i > 0 {
			callers[i] = &indices[i-1]
		}
	}
	raw, err := json.Marshal(map[string]any{"threads": []any{map[string]any{
		"stringArray": names, "funcTable": map[string]any{"name": indices}, "frameTable": map[string]any{"func": indices},
		"stackTable": map[string]any{"frame": indices, "prefix": callers}, "samples": map[string]any{"stack": []int{len(names) - 1}}}}})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestHotPathsFollowTheCallers(t *testing.T) {
	for name, test := range map[string]struct{ chain, want []string }{
		"entry point":      {[]string{"_start"}, []string{"_start"}},
		"C main":           {[]string{"_start", "__original_main", "fill"}, []string{"main", "fill"}},
		"C main with argv": {[]string{"_start", "__main_void", "__main_argc_argv"}, []string{"main"}},
		"Rust main":        {[]string{"_start", "std::rt::lang_start_internal", "main[f62895c4d347203b]::main", "main[f62895c4d347203b]::spin"}, []string{"main::main", "main::spin"}},
		"Go main":          {[]string{"_rt0_wasm_wasip1", "runtime.main", "main.main", "main.spin"}, []string{"main.main", "main.spin"}},
		"outside main":     {[]string{"_rt0_wasm_wasip1", "runtime.gcStart"}, []string{"_rt0_wasm_wasip1", "runtime.gcStart"}},
		"recursion":        {[]string{"main", "solve", "solve", "solve", "place"}, []string{"main", "solve", "place"}},
		"mutual recursion": {[]string{"main", "even", "odd", "even"}, []string{"main", "even", "odd", "even"}},
		"eight functions":  {strings.Split("abcdefgh", ""), strings.Split("abcdefgh", "")},
		"nine functions":   {strings.Split("abcdefghi", ""), append([]string{"…"}, strings.Split("bcdefghi", "")...)},
	} {
		t.Run(name, func(t *testing.T) {
			profile, err := parseProfile([]byte(chainProfile(t, test.chain...)))
			if err != nil {
				t.Fatal(err)
			}
			paths, err := profile.hotPaths()
			if err != nil || len(paths) != 1 || paths[0].Share != 1 || !slices.Equal(paths[0].Functions, test.want) {
				t.Fatalf("got %v, %v; want %v", paths, err, test.want)
			}
		})
	}
}

func TestHotPathsRejectBrokenCallers(t *testing.T) {
	for name, callers := range map[string]string{"missing": "[null]", "itself": "[null,1]", "later": "[5,0]", "negative": "[null,-1]"} {
		profile, err := parseProfile([]byte(strings.Replace(sampledProfile, "[null,0]", callers, 1)))
		if err != nil {
			t.Fatal(err)
		}
		if paths, err := profile.hotPaths(); !errors.Is(err, errMalformedProfile) {
			t.Errorf("%s: %v, %v; want errMalformedProfile", name, paths, err)
		}
	}
}

func TestDisplayNameIsBounded(t *testing.T) {
	for name, want := range map[string]string{
		"main[f62895c4d347203b]::spin_hot": "main::spin_hot",
		"a\nb\x00c\u00e9":                  "a?b?c?",
		"main.items[...]":                  "main.items[...]",
		strings.Repeat("x", 65):            strings.Repeat("x", 64),
	} {
		if got := displayName(name); got != want {
			t.Errorf("displayName(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestNewProfileKeepsWhatTheChildMeasured(t *testing.T) {
	usage := &guestUsage{CPUNanos: 1500, Samples: 4, Truncated: true, InitialMemoryBytes: 10, PeakMemoryBytes: 30,
		Allocations: &guestAllocations{Count: math.MaxUint64, RequestedBytes: 7}}
	profile := newProfile([]byte(sampledProfile), usage)
	want := &run.Profile{Truncated: true, CPUTime: 1500, Samples: 4, InitialMemoryBytes: 10, PeakMemoryBytes: 30,
		HotFunctions: []run.HotFunction{{Name: "alpha", Share: 2.0 / 3}, {Name: "beta", Share: 1.0 / 3}},
		HotPaths:     []run.HotPath{{Functions: []string{"alpha"}, Share: 2.0 / 3}, {Functions: []string{"alpha", "beta"}, Share: 1.0 / 3}},
		Allocations:  &run.Allocations{Count: math.MaxInt64, RequestedBytes: 7}}
	if !reflect.DeepEqual(profile, want) {
		t.Fatalf("got %+v, want %+v with the forged count clamped", profile, want)
	}
}

func TestNewProfileNeedsAReportAndAProfile(t *testing.T) {
	usage := &guestUsage{}
	if newProfile([]byte(sampledProfile), nil).Err == nil || newProfile(nil, usage).Err == nil {
		t.Fatal("a missing report or profile was accepted")
	}
}

// TestChildFailureAfterItsReportLosesOnlyTheProfile covers application.md §10.
func TestChildFailureAfterItsReportLosesOnlyTheProfile(t *testing.T) {
	report := guestRun{Ending: endingExited, Stdout: []byte("out")}
	execution, err := toProfiledExecution(report, nil, errExitStuck)
	if err != nil || string(execution.Stdout) != "out" || !errors.Is(execution.Profile.Err, errExitStuck) {
		t.Fatalf("got %+v, %v; want the output and a lost profile", execution, err)
	}
	report.Ending = endingTimedOut
	var runtimeErr *run.RuntimeError
	if _, err := toProfiledExecution(report, nil, errExitStuck); !errors.As(err, &runtimeErr) ||
		runtimeErr.Limit != run.LimitTime || runtimeErr.Execution.Profile.Err == nil {
		t.Fatalf("got %v; want the time limit with a lost profile", err)
	}
	report.Ending = endingRefused
	if _, err := toProfiledExecution(report, nil, errExitStuck); !errors.As(err, &runtimeErr) ||
		runtimeErr.Limit != run.LimitMemory || runtimeErr.Execution.Profile != nil {
		t.Fatalf("got %v; want the memory limit without a profile", err)
	}
}

func TestSampleMemoryLeavesTheGuestItsReserve(t *testing.T) {
	tests := map[string]struct{ used, limit, want uint64 }{
		"growth ends first":       {100 << 20, 256 << 20, 132 << 20},
		"reserve ends first":      {200 << 20, 256 << 20, 224 << 20},
		"no memory limit":         {100 << 20, math.MaxUint64, 132 << 20},
		"limit below the reserve": {1 << 20, 16 << 20, 0},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if got := sampleMemoryEnd(test.used, sampleMemoryBytes, test.limit); got != test.want {
				t.Fatalf("got %d, want %d", got, test.want)
			}
		})
	}
}

func TestStuckRunLosesItsProfile(t *testing.T) {
	profile := NewRuntime(Config{ProfileBytes: 1}).stuckProfile()
	if profile == nil || !errors.Is(profile.Err, errExecutionStuck) {
		t.Fatalf("got %+v, want the missed deadline", profile)
	}
	if NewRuntime(Config{}).stuckProfile() != nil {
		t.Fatal("a profile was reported although profiling is off")
	}
}

func TestProfilePipeCloseFailureIsLoggedAndCounted(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(reader.Close(), writer.Close()); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	failures := 0
	config := Config{Logger: slog.New(slog.NewTextHandler(&log, nil)),
		OnCleanupFailure: func(context.Context) { failures++ }}
	NewRuntime(config).closeProfile(t.Context(), &childProcess{profile: reader})
	if failures != 1 || !strings.Contains(log.String(), "profile pipe not closed") {
		t.Fatalf("%d failures counted, log %q; want one of each", failures, log.String())
	}
	NewRuntime(config).closeProfile(t.Context(), &childProcess{})
	if failures != 1 {
		t.Fatalf("%d failures counted without a pipe", failures)
	}
}
