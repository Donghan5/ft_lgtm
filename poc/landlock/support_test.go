package landlock

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"
)

const (
	toolchain    = "/opt/wasi-sdk"
	clang        = toolchain + "/bin/clang"
	fixtures     = "/opt/b5/fixtures"
	workRoot     = "/work"
	runDeadline  = 60 * time.Second
	helperFailed = 125
)

func TestMain(m *testing.M) {
	if len(os.Args) > 2 {
		switch os.Args[1] {
		case HelperCommand:
			fmt.Fprintln(os.Stderr, "helper:", RunHelper(os.Args[2]))
			os.Exit(helperFailed)
		case probeCommand:
			runProbe(os.Args[2], os.Args[3:])
		}
	}
	os.Exit(m.Run())
}

func selfPath() string {
	path, err := os.Executable()
	if err != nil {
		panic(err)
	}
	return path
}

func compilerRules(workspace string) []Rule {
	return []Rule{
		{toolchain, execTree},
		{"/usr/lib", execTree},
		{"/usr/lib64", execTree},
		{"/etc/ld.so.cache", readFile},
		{"/dev/null", readFile | useFile},
		{workspace, useTree},
	}
}

func newWorkspace(t *testing.T) string {
	t.Helper()
	parent := filepath.Join(workRoot, "workspaces")
	if err := os.MkdirAll(parent, 0o711); err != nil {
		t.Fatal(err)
	}
	workspace, err := os.MkdirTemp(parent, "w")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(workspace); err != nil {
			t.Error(err)
		}
	})
	return workspace
}

type outcome struct {
	timedOut bool
	status   int
	signal   syscall.Signal
	output   string
	elapsed  time.Duration
	peak     memoryPeak
	cpu      time.Duration
}

func run(t *testing.T, workspace string, spec Spec) outcome {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), runDeadline)
	defer cancel()
	return runContext(t, ctx, workspace, spec)
}

func runContext(t *testing.T, ctx context.Context, workspace string, spec Spec) outcome {
	t.Helper()
	encoded, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	command := exec.CommandContext(ctx, selfPath(), HelperCommand, string(encoded))
	command.Dir, command.Env = workspace, []string{"PATH=/nonexistent"}
	command.Stdout, command.Stderr = &output, &output
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }
	started := time.Now()
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	stop, peaks := make(chan struct{}), make(chan memoryPeak, 1)
	go func() { peaks <- watchMemory(command.Process.Pid, stop) }()
	err = command.Wait()
	close(stop)
	peak := <-peaks
	elapsed := time.Since(started)
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	status := command.ProcessState.Sys().(syscall.WaitStatus)
	result := outcome{
		status: status.ExitStatus(), output: output.String(), elapsed: elapsed,
		peak: peak,
		cpu:  command.ProcessState.UserTime() + command.ProcessState.SystemTime(),
	}
	result.timedOut = ctx.Err() != nil
	if status.Signaled() {
		result.signal = status.Signal()
	}
	return result
}

type memoryPeak struct {
	residentMB, virtualMB int
}

// Rusage.Maxrss is unusable here: it inherits the peak of the parent that forked the process.
func watchMemory(pid int, stop <-chan struct{}) memoryPeak {
	var peak memoryPeak
	for {
		status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
		if err == nil && (bytes.HasPrefix(status, []byte("Name:\tclang")) || bytes.HasPrefix(status, []byte("Name:\twasm-ld"))) {
			peak.residentMB = max(peak.residentMB, statusMB(status, "VmHWM:"))
			peak.virtualMB = max(peak.virtualMB, statusMB(status, "VmPeak:"))
		}
		select {
		case <-stop:
			return peak
		case <-time.After(2 * time.Millisecond):
		}
	}
}

func statusMB(status []byte, field string) int {
	_, rest, _ := bytes.Cut(status, []byte(field))
	line, _, _ := bytes.Cut(rest, []byte(" kB"))
	kilobytes, err := strconv.Atoi(string(bytes.TrimSpace(line)))
	if err != nil {
		return 0
	}
	return kilobytes >> 10
}

func compileArgv() []string {
	return []string{clang, "--target=wasm32-wasip1", "-O2", "-std=gnu23", "-fno-crash-diagnostics",
		"-D_WASI_EMULATED_PROCESS_CLOCKS", "-c", "main.c", "-o", "main.o"}
}

func driverLinkArgv() []string {
	return []string{clang, "--target=wasm32-wasip1", "main.o", "-o", "main.wasm",
		"-lwasi-emulated-process-clocks", "-Wl,-z,stack-size=1048576"}
}

func linkArgv() []string {
	const (
		sysroot  = toolchain + "/share/wasi-sysroot/lib/wasm32-wasip1"
		builtins = toolchain + "/lib/clang/23/lib/wasm32-unknown-wasip1"
	)
	return []string{toolchain + "/bin/wasm-ld", "-m", "wasm32", "-L" + builtins, "-L" + sysroot + "/noeh", "-L" + sysroot,
		sysroot + "/crt1-command.o", "main.o", "-lwasi-emulated-process-clocks", "-z", "stack-size=1048576",
		"-lc", builtins + "/libclang_rt.builtins.a", "-o", "main.wasm"}
}

type build struct {
	compile, link outcome
	wasm          []byte
}

func buildC(t *testing.T, source string, landlocked bool, limits Limits) build {
	t.Helper()
	workspace := newWorkspace(t)
	if err := os.WriteFile(filepath.Join(workspace, "main.c"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	spec := Spec{Rules: compilerRules(workspace), Landlock: landlocked, Limits: limits, Argv: compileArgv()}
	var result build
	result.compile = run(t, workspace, spec)
	if result.compile.status != 0 {
		return result
	}
	spec.Argv = linkArgv()
	result.link = run(t, workspace, spec)
	wasm, err := os.ReadFile(filepath.Join(workspace, "main.wasm"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	result.wasm = wasm
	return result
}

func fixtureSources(t *testing.T) map[string]string {
	t.Helper()
	paths, err := filepath.Glob(fixtures + "/*/*.c")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) < 30 {
		t.Fatalf("only %d fixtures", len(paths))
	}
	sources := map[string]string{}
	for _, path := range paths {
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sources[path] = string(source)
	}
	return sources
}

func requireSameBuild(t *testing.T, name string, want, got build) {
	t.Helper()
	if want.compile.status != got.compile.status || want.compile.output != got.compile.output ||
		want.link.status != got.link.status || want.link.output != got.link.output {
		t.Errorf("%s differs\nwant: %+v %+v\ngot: %+v %+v", name, want.compile, want.link, got.compile, got.link)
	}
	if !bytes.Equal(want.wasm, got.wasm) {
		t.Errorf("%s: module differs", name)
	}
}
