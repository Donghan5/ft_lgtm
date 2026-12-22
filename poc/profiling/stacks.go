package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// firefoxProfile holds the parts of the Firefox processed profile format that the guest profiler writes and the PoC needs.
type firefoxProfile struct {
	Threads []struct {
		StringArray []string `json:"stringArray"`
		FuncTable   struct {
			Name []int `json:"name"`
		} `json:"funcTable"`
		FrameTable struct {
			Func []int `json:"func"`
		} `json:"frameTable"`
		StackTable struct {
			Prefix []*int `json:"prefix"`
			Frame  []int  `json:"frame"`
		} `json:"stackTable"`
		Samples struct {
			Stack    []*int     `json:"stack"`
			CPUDelta []*float64 `json:"threadCPUDelta"`
		} `json:"samples"`
	} `json:"threads"`
}

type hotFunction struct {
	Name        string
	Self, Total int
}

// hotFunctions counts the samples in which a function runs itself (Self) or is anywhere on the stack (Total).
func hotFunctions(data []byte, limit int) ([]hotFunction, error) {
	var profile firefoxProfile
	if err := json.Unmarshal(data, &profile); err != nil {
		return nil, fmt.Errorf("parse profile: %w", err)
	}
	var functions []hotFunction
	for _, thread := range profile.Threads {
		counts := make([]hotFunction, len(thread.FuncTable.Name))
		seen := make([]int, len(counts))
		for i, name := range thread.FuncTable.Name {
			counts[i].Name = thread.StringArray[name]
		}
		for sample, stack := range thread.Samples.Stack {
			for at := stack; at != nil; at = thread.StackTable.Prefix[*at] {
				function := thread.FrameTable.Func[thread.StackTable.Frame[*at]]
				if at == stack {
					counts[function].Self++
				}
				if seen[function] != sample+1 {
					seen[function] = sample + 1
					counts[function].Total++
				}
			}
		}
		functions = append(functions, counts...)
	}
	slices.SortStableFunc(functions, func(a, b hotFunction) int {
		return cmp.Or(b.Self-a.Self, b.Total-a.Total, strings.Compare(a.Name, b.Name))
	})
	return functions[:min(limit, len(functions))], nil
}
