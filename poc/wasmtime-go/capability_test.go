package sandbox

import (
	"context"
	"testing"
)

func TestNoFilesystemOrNetwork(t *testing.T) {
	runner := newRunner(shortLimits())
	for _, name := range []string{"open_files", "use_socket"} {
		run, err := runner.Run(context.Background(), readGuest(t, name))
		t.Logf("%s: %s %q", name, run.Result.Outcome, run.Result.Stdout)
		if err != nil || run.Result.Outcome != OutcomeExited || string(run.Result.Stdout) != "done\n" {
			t.Errorf("%s: got %+v (%v)", name, run.Result, err)
		}
	}
}
