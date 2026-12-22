//go:build integration

package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"ft_lgtm/backend/internal/run"
)

// TestEveryLimitHasAViolationFixture covers rules/testing.md §4 (Security) and rules/security.md I2-I4.
func TestEveryLimitHasAViolationFixture(t *testing.T) {
	pipeline := newIntegration(t).pipeline(t)
	tests := []struct {
		name   string
		source string
		limit  run.Limit
		trap   string
	}{
		{"time", "int main(void) { volatile unsigned long n = 0; for (;;) n++; }\n", run.LimitTime, ""},
		{"output", "#include <stdio.h>\nint main(void) { for (;;) putchar('x'); }\n", run.LimitOutput, ""},
		{"memory", "char big[12 << 20];\nint main(void) { volatile char *end = big + sizeof big - 1; *end = 1; return *end - 1; }\n",
			run.LimitMemory, ""},
		{"abort", "#include <stdlib.h>\nint main(void) { abort(); }\n", run.LimitNone, "unreachable"},
		{"division by zero", "int main(void) { volatile int zero = 0, seven = 7; return seven / zero; }\n", run.LimitNone,
			"integer_division_by_zero"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			began := time.Now()
			result := runC(t, pipeline, test.source)
			if result.Outcome != run.OutcomeRuntimeError || result.Limit != test.limit || result.Trap != test.trap {
				t.Fatalf("got %v limit %q trap %q (%s); want runtime_error limit %q trap %q", result.Outcome,
					result.Limit, result.Trap, result.Diagnostics, test.limit, test.trap)
			}
			t.Logf("%s ended after %v", test.name, time.Since(began))
		})
	}
	requireNoChildren(t)
}

func TestOutputLimitKeepsTheFirst10KiB(t *testing.T) {
	pipeline := newIntegration(t).pipeline(t)
	result := runC(t, pipeline, "#include <stdio.h>\nint main(void) { fputs(\"err\", stderr); for (;;) putchar('x'); }\n")
	if result.Limit != run.LimitOutput || !result.Execution.Truncated ||
		len(result.Execution.Stdout)+len(result.Execution.Stderr) != guestOutputBytes ||
		string(result.Execution.Stderr) != "err" {
		t.Fatalf("limit %q, truncated %v, stdout %d B, stderr %q; want output, true, %d B in total", result.Limit,
			result.Execution.Truncated, len(result.Execution.Stdout), result.Execution.Stderr, guestOutputBytes)
	}
}

func TestTimeLimitEndsAtTheDeadline(t *testing.T) {
	pipeline := newIntegration(t).pipeline(t)
	began := time.Now()
	result := runC(t, pipeline, "#include <stdio.h>\nint main(void) { puts(\"started\"); fflush(stdout); for (;;) {} }\n")
	elapsed := time.Since(began)
	if result.Limit != run.LimitTime || string(result.Execution.Stdout) != "started\n" {
		t.Fatalf("limit %q, stdout %q; want time and the output written before", result.Limit, result.Execution.Stdout)
	}
	if elapsed < executionTimeout || elapsed > executionTimeout+initTimeout {
		t.Fatalf("time limit ended the run after %v, want about %v", elapsed, executionTimeout)
	}
}

func TestCanceledRequestKillsTheChild(t *testing.T) {
	pipeline := newIntegration(t).pipeline(t)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	began := time.Now()
	_, err := pipeline.Run(ctx, run.Request{Language: "c", Source: "int main(void) { for (;;) {} }\n"})
	if err == nil || time.Since(began) > executionTimeout {
		t.Fatalf("Run() = %v after %v; want an internal error before the time limit", err, time.Since(began))
	}
	requireNoChildren(t)
}

func TestFourConcurrentRuns(t *testing.T) {
	pipeline := newIntegration(t).pipeline(t)
	results := make(chan run.Result, executionSlots)
	for range executionSlots {
		go func() {
			result, err := pipeline.Run(t.Context(), run.Request{Language: "c",
				Source: "#include <stdio.h>\nint main(void) { puts(\"ok\"); }\n"})
			if err != nil {
				t.Error(err)
			}
			results <- result
		}()
	}
	for range executionSlots {
		if result := <-results; result.Outcome != run.OutcomeSuccess {
			t.Errorf("concurrent run: %v %s", result.Outcome, strings.TrimSpace(result.Diagnostics))
		}
	}
	requireNoChildren(t)
}

// TestInitializationTimeoutIsAnInternalError: a child that does not report ready within the initialization timeout
// is killed, and the request fails as an internal error, not as a time limit (application.md §6.1 A10).
func TestInitializationTimeoutIsAnInternalError(t *testing.T) {
	setup := newIntegration(t)
	config := runtimeConfig(setup.env)
	config.Initialization = time.Nanosecond
	pipeline := setup.pipelineWith(t, config, setup.compilers(t))
	result, err := pipeline.Run(t.Context(), run.Request{Language: "c", Source: "int main(void) { return 0; }\n"})
	if err == nil {
		t.Fatalf("got %v, want an internal error", result.Outcome)
	}
	requireNoChildren(t)
}
