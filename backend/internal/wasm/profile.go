package wasm

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"ft_lgtm/backend/internal/run"
)

const (
	hotFunctionLimit  = 5
	functionNameLimit = 64
	firstPrintable    = ' '
	lastPrintable     = '~'
)

var errMalformedProfile = errors.New("malformed guest profile")

// crateHash is what rustc adds to a crate name in a symbol, for example main[f62895c4d347203b]::spin.
var crateHash = regexp.MustCompile(`\[[0-9a-f]{8,16}\]`)

// firefoxProfile holds the parts of the Firefox processed profile format needed to find the function that each sample
// was taken in. Every table refers to the next one by index.
type firefoxProfile struct {
	Threads []profileThread `json:"threads"`
}

type profileThread struct {
	Strings   []string `json:"stringArray"`
	Functions struct {
		Name []int `json:"name"`
	} `json:"funcTable"`
	Frames struct {
		Function []int `json:"func"`
	} `json:"frameTable"`
	Stacks struct {
		Frame []int `json:"frame"`
	} `json:"stackTable"`
	Samples struct {
		Stack []*int `json:"stack"`
	} `json:"samples"`
}

func newProfile(raw []byte, usage *guestUsage) *run.Profile {
	if usage == nil {
		return &run.Profile{Err: errProfileMissing}
	}
	functions, err := hotFunctions(raw)
	if err != nil {
		return &run.Profile{Err: err}
	}
	profile := &run.Profile{
		Truncated:          usage.Truncated,
		CPUTime:            time.Duration(usage.CPUNanos),
		Samples:            usage.Samples,
		HotFunctions:       functions,
		InitialMemoryBytes: clampToInt64(usage.InitialMemoryBytes),
		PeakMemoryBytes:    clampToInt64(usage.PeakMemoryBytes),
	}
	if usage.Allocations != nil {
		profile.Allocations = &run.Allocations{
			Count:          clampToInt64(usage.Allocations.Count),
			RequestedBytes: clampToInt64(usage.Allocations.RequestedBytes),
		}
	}
	return profile
}

func clampToInt64(value uint64) int64 {
	return int64(min(value, math.MaxInt64))
}

func hotFunctions(raw []byte) ([]run.HotFunction, error) {
	var profile firefoxProfile
	if err := json.Unmarshal(raw, &profile); err != nil {
		return nil, errMalformedProfile
	}
	samples, total := map[string]int{}, 0
	for _, thread := range profile.Threads {
		for _, stack := range thread.Samples.Stack {
			if stack == nil {
				continue
			}
			name, err := thread.functionAt(*stack)
			if err != nil {
				return nil, err
			}
			samples[displayName(name)]++
			total++
		}
	}
	functions := make([]run.HotFunction, 0, len(samples))
	for name, count := range samples {
		functions = append(functions, run.HotFunction{Name: name, Share: float64(count) / float64(total)})
	}
	slices.SortFunc(functions, func(a, b run.HotFunction) int {
		return cmp.Or(cmp.Compare(b.Share, a.Share), strings.Compare(a.Name, b.Name))
	})
	return functions[:min(hotFunctionLimit, len(functions))], nil
}

func (t profileThread) functionAt(stack int) (string, error) {
	index := stack
	for _, table := range [][]int{t.Stacks.Frame, t.Frames.Function, t.Functions.Name} {
		if index < 0 || index >= len(table) {
			return "", fmt.Errorf("%w: index out of range", errMalformedProfile)
		}
		index = table[index]
	}
	if index < 0 || index >= len(t.Strings) {
		return "", fmt.Errorf("%w: name out of range", errMalformedProfile)
	}
	return t.Strings[index], nil
}

// displayName bounds a name, which the guest chooses: printable ASCII, at most functionNameLimit characters
// (observability.md §7).
func displayName(name string) string {
	printable := strings.Map(func(char rune) rune {
		if char < firstPrintable || char > lastPrintable {
			return '?'
		}
		return char
	}, crateHash.ReplaceAllString(name, ""))
	return printable[:min(functionNameLimit, len(printable))]
}
