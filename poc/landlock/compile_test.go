package landlock

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestKernelSupport(t *testing.T) {
	version, err := ABI()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("landlock ABI %d", version)
}

func TestBuildsMatchUnrestricted(t *testing.T) {
	built := 0
	sources := fixtureSources(t)
	for path, source := range sources {
		locked := buildC(t, source, true, Limits{})
		requireSameBuild(t, path, buildC(t, source, false, Limits{}), locked)
		if len(locked.wasm) > 0 {
			built++
		}
	}
	t.Logf("%d sources, %d modules built", len(sources), built)
}

func TestHelperFailsClosed(t *testing.T) {
	workspace := newWorkspace(t)
	marker := filepath.Join(workspace, "ran")
	rules := append(compilerRules(workspace), Rule{selfPath(), readFile | unix.LANDLOCK_ACCESS_FS_EXECUTE})
	spec := Spec{Rules: append(rules, Rule{"/missing", readTree}), Landlock: true,
		Argv: []string{selfPath(), probeCommand, "write", marker}}
	result := run(t, workspace, spec)
	if result.status != helperFailed || !strings.Contains(result.output, "allow /missing") {
		t.Errorf("status %d: %s", result.status, result.output)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("command ran although the rules could not be applied: %v", err)
	}
	spec.Rules = rules
	if result := run(t, workspace, spec); result.status != 0 {
		t.Errorf("control with valid rules failed: %s", result.output)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Errorf("control did not run: %v", err)
	}
}

func TestHelperRejectsEmptyCommand(t *testing.T) {
	if err := RunHelper(`{"Argv":[]}`); err == nil {
		t.Error("expected an error")
	}
}

func TestOverhead(t *testing.T) {
	const source = "#include <stdio.h>\nint main(void){puts(\"hi\");}\n"
	for _, landlocked := range []bool{false, true} {
		var samples []time.Duration
		for range 20 {
			result := buildC(t, source, landlocked, Limits{})
			samples = append(samples, result.compile.elapsed+result.link.elapsed)
		}
		slices.Sort(samples)
		t.Logf("landlock=%v median compile+link %v", landlocked, samples[len(samples)/2])
	}
}

func TestDirectLinkerMatchesDriver(t *testing.T) {
	compared := 0
	for path, source := range fixtureSources(t) {
		workspace := newWorkspace(t)
		if err := os.WriteFile(filepath.Join(workspace, "main.c"), []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
		spec := Spec{Rules: compilerRules(workspace), Landlock: true, Argv: compileArgv()}
		if run(t, workspace, spec).status != 0 {
			continue
		}
		driver, driverOK := link(t, workspace, spec, driverLinkArgv())
		direct, directOK := link(t, workspace, spec, linkArgv())
		if driverOK != directOK || !bytes.Equal(driver, direct) {
			t.Errorf("%s: driver ok=%v, direct ok=%v, modules differ", path, driverOK, directOK)
		}
		if directOK && len(direct) > 0 {
			compared++
		}
	}
	t.Logf("%d identical modules compared", compared)
	if compared < 25 {
		t.Errorf("only %d modules compared", compared)
	}
}

func link(t *testing.T, workspace string, spec Spec, argv []string) ([]byte, bool) {
	t.Helper()
	module := filepath.Join(workspace, "main.wasm")
	if err := os.Remove(module); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	spec.Argv = argv
	if run(t, workspace, spec).status != 0 {
		return nil, false
	}
	wasm, err := os.ReadFile(module)
	if err != nil {
		t.Fatal(err)
	}
	return wasm, true
}

func zombies(t *testing.T) int {
	t.Helper()
	statuses, err := filepath.Glob("/proc/[0-9]*/stat")
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, path := range statuses {
		stat, err := os.ReadFile(path)
		if err == nil && bytes.Contains(stat, []byte("(wasm-ld) Z 1 ")) {
			count++
		}
	}
	return count
}

func TestKilledDriverLeavesZombie(t *testing.T) {
	const kills = 5
	for _, test := range []struct {
		direct bool
		want   int
	}{{false, kills}, {true, 0}} {
		before := zombies(t)
		for range kills {
			killLinker(t, test.direct)
		}
		time.Sleep(200 * time.Millisecond)
		left := zombies(t) - before
		t.Logf("direct linker=%v: %d wasm-ld zombies after %d killed links", test.direct, left, kills)
		if left != test.want {
			t.Errorf("direct linker=%v left %d zombies", test.direct, left)
		}
	}
}

func killLinker(t *testing.T, direct bool) {
	t.Helper()
	workspace := newWorkspace(t)
	argv := driverLinkArgv()
	if direct {
		argv = linkArgv()
	}
	if err := unix.Mkfifo(filepath.Join(workspace, "main.o"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	result := runContext(t, ctx, workspace, Spec{Rules: compilerRules(workspace), Landlock: true, Argv: argv})
	if !result.timedOut || result.signal != unix.SIGKILL || result.peak.residentMB == 0 {
		t.Errorf("link was not killed: %+v", result)
	}
}
