package compiler

import (
	"fmt"
	"os"
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == HelperCommand {
		err := RunHelper(os.Stdin)
		fmt.Fprintln(os.Stderr, err)
		os.Exit(HelperFailedStatus)
	}
	goleak.VerifyTestMain(m)
}
