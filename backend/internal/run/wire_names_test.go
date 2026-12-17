package run

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

// The frontend checks its response union against this file (rules/testing.md TS14). Regenerate it with
// LGTM_UPDATE_WIRE_NAMES=1 go test ./internal/run -run TestWireNamesMatchTheFixture.
const wireNamesFixture = "testdata/wire-names.json"

type wireNames struct {
	Outcomes []string `json:"outcomes"`
	Limits   []string `json:"limits"`
	Warnings []string `json:"warnings"`
}

func currentWireNames() wireNames {
	var names wireNames
	for outcome := OutcomeSuccess; outcome <= OutcomeInternalError; outcome++ {
		names.Outcomes = append(names.Outcomes, outcome.String())
	}
	for limit := LimitTime; limit <= LimitOutput; limit++ {
		names.Limits = append(names.Limits, limit.String())
	}
	for warning := WarningIPFSUploadFailed; warning <= WarningShortURLUnavailable; warning++ {
		names.Warnings = append(names.Warnings, warning.String())
	}
	return names
}

func TestWireNamesMatchTheFixture(t *testing.T) {
	generated, err := json.MarshalIndent(currentWireNames(), "", "  ")
	if err != nil {
		t.Fatalf("marshal wire names: %v", err)
	}
	generated = append(generated, '\n')
	if os.Getenv("LGTM_UPDATE_WIRE_NAMES") == "1" {
		if err := os.WriteFile(wireNamesFixture, generated, 0o600); err != nil {
			t.Fatalf("write %s: %v", wireNamesFixture, err)
		}
	}
	committed, err := os.ReadFile(wireNamesFixture)
	if err != nil {
		t.Fatalf("read %s: %v", wireNamesFixture, err)
	}
	if !bytes.Equal(generated, committed) {
		t.Fatalf("%s is stale; regenerate it and update frontend/src/api/runResponse.ts:\ngot  %s\nwant %s",
			wireNamesFixture, committed, generated)
	}
}

func TestEveryWireNameIsDefined(t *testing.T) {
	names := currentWireNames()
	for _, group := range [][]string{names.Outcomes, names.Limits, names.Warnings} {
		for _, name := range group {
			if name == "" || name == "invalid" {
				t.Fatalf("undefined wire name in %v", names)
			}
		}
	}
	if outcomeAfterLast := (OutcomeInternalError + 1).String(); outcomeAfterLast != "invalid" {
		t.Fatalf("outcome after OutcomeInternalError is %q; extend currentWireNames", outcomeAfterLast)
	}
	if limitAfterLast := (LimitOutput + 1).String(); limitAfterLast != "" {
		t.Fatalf("limit after LimitOutput is %q; extend currentWireNames", limitAfterLast)
	}
	if warningAfterLast := (WarningShortURLUnavailable + 1).String(); warningAfterLast != "" {
		t.Fatalf("warning after WarningShortURLUnavailable is %q; extend currentWireNames", warningAfterLast)
	}
}
