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
	hotPathLimit      = 3
	pathFunctionLimit = 8
	functionNameLimit = 64
	firstPrintable    = ' '
	lastPrintable     = '~'
	cMain             = "main"
)

// pathSeparator cannot occur in a display name.
const pathSeparator = "\n"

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
		Frame  []int  `json:"frame"`
		Prefix []*int `json:"prefix"`
	} `json:"stackTable"`
	Samples struct {
		Stack []*int `json:"stack"`
	} `json:"samples"`
}

func newProfile(raw []byte, usage *guestUsage) *run.Profile {
	if usage == nil {
		return &run.Profile{Err: errProfileMissing}
	}
	samples, err := parseProfile(raw)
	if err != nil {
		return &run.Profile{Err: err}
	}
	functions, err := samples.hotFunctions()
	if err != nil {
		return &run.Profile{Err: err}
	}
	paths, err := samples.hotPaths()
	if err != nil {
		return &run.Profile{Err: err}
	}
	profile := &run.Profile{
		Truncated:          usage.Truncated,
		CPUTime:            time.Duration(usage.CPUNanos),
		Samples:            usage.Samples,
		HotFunctions:       functions,
		HotPaths:           paths,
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

func parseProfile(raw []byte) (*firefoxProfile, error) {
	profile := &firefoxProfile{}
	if err := json.Unmarshal(raw, profile); err != nil {
		return nil, errMalformedProfile
	}
	if len(profile.Threads) == 0 {
		return nil, fmt.Errorf("%w: no thread", errMalformedProfile)
	}
	for _, thread := range profile.Threads {
		for i, name := range thread.Strings {
			thread.Strings[i] = displayName(name)
		}
	}
	return profile, nil
}

func (p *firefoxProfile) hotFunctions() ([]run.HotFunction, error) {
	ranked, err := p.rankSamples(hotFunctionLimit, profileThread.functionAt)
	if err != nil {
		return nil, err
	}
	functions := make([]run.HotFunction, len(ranked))
	for i, entry := range ranked {
		functions[i] = run.HotFunction{Name: entry.key, Share: entry.share}
	}
	return functions, nil
}

func (p *firefoxProfile) hotPaths() ([]run.HotPath, error) {
	ranked, err := p.rankSamples(hotPathLimit, profileThread.pathTo)
	if err != nil {
		return nil, err
	}
	paths := make([]run.HotPath, len(ranked))
	for i, entry := range ranked {
		paths[i] = run.HotPath{Functions: strings.Split(entry.key, pathSeparator), Share: entry.share}
	}
	return paths, nil
}

type rankedKey struct {
	key   string
	share float64
}

// rankSamples counts the samples by the key of their stack and returns the most frequent keys, ties by key.
func (p *firefoxProfile) rankSamples(limit int, keyOf func(profileThread, int) (string, error)) ([]rankedKey, error) {
	counts, total := map[string]int{}, 0
	for _, thread := range p.Threads {
		for _, stack := range thread.Samples.Stack {
			if stack == nil {
				continue
			}
			key, err := keyOf(thread, *stack)
			if err != nil {
				return nil, err
			}
			counts[key]++
			total++
		}
	}
	ranked := make([]rankedKey, 0, len(counts))
	for key, count := range counts {
		ranked = append(ranked, rankedKey{key: key, share: float64(count) / float64(total)})
	}
	slices.SortFunc(ranked, func(a, b rankedKey) int {
		return cmp.Or(cmp.Compare(b.share, a.share), strings.Compare(a.key, b.key))
	})
	return ranked[:min(limit, len(ranked))], nil
}

// pathTo joins the functions from the program's main function, or the entry point outside it, to the sampled one. A function that calls itself appears once: every
// depth of a recursion would otherwise be a path of its own. A longer path keeps its innermost functions.
func (t profileThread) pathTo(stack int) (string, error) {
	var path []string
	for {
		name, err := t.functionAt(stack)
		if err != nil {
			return "", err
		}
		if len(path) == 0 || path[len(path)-1] != name {
			path = append(path, name)
		}
		if len(path) > pathFunctionLimit {
			path[pathFunctionLimit] = run.OmittedCallers
			break
		}
		caller, err := t.callerOf(stack)
		if err != nil {
			return "", err
		}
		if caller == nil || isMain(name) {
			break
		}
		stack = *caller
	}
	slices.Reverse(path)
	return strings.Join(path, pathSeparator), nil
}

// callerOf returns nil for the entry point. A caller precedes its callees in the table, which also ends every walk.
func (t profileThread) callerOf(stack int) (*int, error) {
	if stack >= len(t.Stacks.Prefix) {
		return nil, fmt.Errorf("%w: caller out of range", errMalformedProfile)
	}
	caller := t.Stacks.Prefix[stack]
	if caller != nil && *caller >= stack {
		return nil, fmt.Errorf("%w: caller after its callee", errMalformedProfile)
	}
	return caller, nil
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

// isMain knows the main function of C, Rust and Go by its display name. Its callers belong to the language's runtime.
func isMain(name string) bool {
	return name == cMain || name == "main::main" || name == "main.main"
}

// displayName bounds a name, which the guest chooses: printable ASCII, at most functionNameLimit characters
// (observability.md §7). clang renames main, depending on its parameters.
func displayName(name string) string {
	if name == "__original_main" || name == "__main_argc_argv" {
		return cMain
	}
	printable := strings.Map(func(char rune) rune {
		if char < firstPrintable || char > lastPrintable {
			return '?'
		}
		return char
	}, crateHash.ReplaceAllString(name, ""))
	return printable[:min(functionNameLimit, len(printable))]
}
