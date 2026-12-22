package wasm

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"ft_lgtm/backend/internal/run"
)

// sampledProfile has two samples in alpha, one in beta and one without a stack.
const sampledProfile = `{"threads":[{"stringArray":["beta","alpha"],"funcTable":{"name":[1,0]},
"frameTable":{"func":[0,1]},"stackTable":{"frame":[0,1]},"samples":{"stack":[0,1,null,0]}}]}`

func TestHotFunctionsRankBySamples(t *testing.T) {
	functions, err := hotFunctions([]byte(sampledProfile))
	want := []run.HotFunction{{Name: "alpha", Share: 2.0 / 3}, {Name: "beta", Share: 1.0 / 3}}
	if err != nil || !slices.Equal(functions, want) {
		t.Fatalf("got %v, %v; want %v", functions, err, want)
	}
	functions, err = hotFunctions([]byte(`{"threads":[{"samples":{"stack":[]}}]}`))
	if err != nil || len(functions) != 0 {
		t.Fatalf("no samples: %v, %v", functions, err)
	}
}

func TestHotFunctionsKeepFiveOrderedByNameOnATie(t *testing.T) {
	raw := `{"threads":[{"stringArray":["f","e","d","c","b","a"],"funcTable":{"name":[0,1,2,3,4,5]},
"frameTable":{"func":[0,1,2,3,4,5]},"stackTable":{"frame":[0,1,2,3,4,5]},"samples":{"stack":[0,1,2,3,4,5]}}]}`
	functions, err := hotFunctions([]byte(raw))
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
	} {
		if _, err := hotFunctions([]byte(raw)); !errors.Is(err, errMalformedProfile) {
			t.Errorf("%s: %v, want errMalformedProfile", name, err)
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
