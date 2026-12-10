package sandbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/bytecodealliance/wasmtime-go/v51"
)

const (
	helperModuleVariable  = "POC_COMPILE_MODULE"
	helperOptVariable     = "POC_COMPILE_OPT"
	helperMemoryVariable  = "POC_MEMORY_LIMIT"
	helperExecuteVariable = "POC_EXECUTE"
	initTimeout           = 5 * time.Second
	observationTimeout    = 60 * time.Second
	overheadSamples       = 21
	megabyte              = 1 << 20
)

func TestMain(m *testing.M) {
	if slices.Contains(os.Args, ChildCommand) {
		exitWith(RunChild(os.Stdin, os.Stdout))
	}
	path := os.Getenv(helperModuleVariable)
	if path == "" {
		os.Exit(m.Run())
	}
	exitWith(runHelper(path))
}

func exitWith(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func runHelper(path string) error {
	if err := limitMemory(os.Getenv(helperMemoryVariable)); err != nil {
		return err
	}
	if os.Getenv(helperExecuteVariable) == "true" {
		return executeToStdout(path)
	}
	return compileToStdout(path)
}

func limitMemory(value string) error {
	limit, err := strconv.ParseUint(value, 10, 64)
	if err != nil || limit == 0 {
		return err
	}
	return syscall.Setrlimit(syscall.RLIMIT_AS, &syscall.Rlimit{Cur: limit, Max: limit})
}

func executeToStdout(path string) error {
	wasm, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	sandbox, err := New(specLimits())
	if err != nil {
		return err
	}
	defer sandbox.Close()
	module, err := sandbox.Compile(wasm)
	if err != nil {
		return err
	}
	defer module.Close()
	result := sandbox.Run(module)
	_, err = fmt.Printf("%s %q", result.Outcome, result.Stdout)
	return err
}

func optLevel(name string) wasmtime.OptLevel {
	if name == "none" {
		return wasmtime.OptLevelNone
	}
	return wasmtime.OptLevelSpeed
}

func compileToStdout(path string) error {
	wasm, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	engine := NewEngine(optLevel(os.Getenv(helperOptVariable)))
	defer engine.Close()
	module, err := wasmtime.NewModule(engine, wasm)
	if err != nil {
		return err
	}
	defer module.Close()
	artifact, err := module.Serialize()
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(artifact)
	return err
}

type helperRun struct {
	elapsed   time.Duration
	peakBytes int64
	killed    bool
	artifact  []byte
	err       error
}

type helperTask struct {
	module      string
	opt         string
	memoryLimit uint64
	executes    bool
}

func (task helperTask) environment() []string {
	return []string{
		helperModuleVariable + "=" + task.module,
		helperOptVariable + "=" + task.opt,
		helperMemoryVariable + "=" + strconv.FormatUint(task.memoryLimit, 10),
		helperExecuteVariable + "=" + strconv.FormatBool(task.executes),
	}
}

func compileInHelper(task helperTask, timeout time.Duration) helperRun {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	command := exec.CommandContext(ctx, os.Args[0])
	command.Env = task.environment()
	command.Stdout, command.Stderr = &stdout, &stderr
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }
	began := time.Now()
	err := command.Run()
	run := helperRun{elapsed: time.Since(began), artifact: stdout.Bytes(), killed: ctx.Err() != nil}
	if usage, isRusage := command.ProcessState.SysUsage().(*syscall.Rusage); isRusage {
		run.peakBytes = usage.Maxrss * 1024
	}
	if err != nil && !run.killed {
		run.err = errors.Join(err, errors.New(stderr.String()))
	}
	return run
}

func generatedModules(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(os.Getenv("GUEST_DIR"), "a10", "*.wasm"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no generated modules: %v", err)
	}
	return paths
}

func TestA10CompileTimes(t *testing.T) {
	for _, path := range generatedModules(t) {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, opt := range []string{"speed", "none"} {
			run := compileInHelper(helperTask{module: path, opt: opt}, observationTimeout)
			t.Logf("%-22s opt=%-5s wasm=%8d B time=%6.2fs peak=%5d MB artifact=%9d B killed=%v err=%v",
				filepath.Base(path), opt, info.Size(), run.elapsed.Seconds(), run.peakBytes>>20,
				len(run.artifact), run.killed, run.err)
		}
	}
}

func generatedModule(name string) string {
	return filepath.Join(os.Getenv("GUEST_DIR"), "a10", name+".wasm")
}

func TestA10HelperKilledAtTimeout(t *testing.T) {
	run := compileInHelper(helperTask{module: generatedModule("branch100000"), opt: "speed"}, initTimeout)
	t.Logf("killed=%v after %v", run.killed, run.elapsed)
	if !run.killed || run.elapsed > initTimeout+slack {
		t.Error("helper was not stopped in time")
	}
}

func processCPU(t *testing.T) time.Duration {
	t.Helper()
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		t.Fatal(err)
	}
	return time.Duration(usage.Utime.Nano() + usage.Stime.Nano())
}

func TestA10AbandonedInProcess(t *testing.T) {
	wasm, err := os.ReadFile(generatedModule("branch10000"))
	if err != nil {
		t.Fatal(err)
	}
	engine := NewEngine(wasmtime.OptLevelSpeed)
	defer engine.Close()
	finished := make(chan error, 1)
	began := time.Now()
	go func() {
		module, err := wasmtime.NewModule(engine, wasm)
		if err == nil {
			module.Close()
		}
		finished <- err
	}()
	time.Sleep(initTimeout)
	cpuAtTimeout := processCPU(t)
	err = <-finished
	t.Logf("abandoned at 5 s; finished at %v (err=%v), %v CPU burnt after the timeout",
		time.Since(began), err, processCPU(t)-cpuAtTimeout)
}

func median(durations []time.Duration) time.Duration {
	slices.Sort(durations)
	return durations[len(durations)/2]
}

func TestA10HelperOverhead(t *testing.T) {
	sandbox := newSandbox(t, specLimits())
	path := filepath.Join(os.Getenv("GUEST_DIR"), "hello.wasm")
	wasm := readGuest(t, "hello")
	var inProcess, helper []time.Duration
	for range overheadSamples {
		began := time.Now()
		module, err := sandbox.Compile(wasm)
		if err != nil {
			t.Fatal(err)
		}
		inProcess = append(inProcess, time.Since(began))
		module.Close()
		helper = append(helper, compileViaHelper(t, sandbox, path))
	}
	t.Logf("median: in process %v, helper + deserialize %v", median(inProcess), median(helper))
}

func compileViaHelper(t *testing.T, sandbox *Sandbox, path string) time.Duration {
	t.Helper()
	began := time.Now()
	run := compileInHelper(helperTask{module: path, opt: "speed"}, initTimeout)
	module, err := wasmtime.NewModuleDeserialize(sandbox.engine, run.artifact)
	if err != nil {
		t.Fatal(errors.Join(run.err, err))
	}
	defer module.Close()
	elapsed := time.Since(began)
	if result := sandbox.Run(module); result.Outcome != OutcomeExited {
		t.Errorf("deserialized module: %s", result.Outcome)
	}
	return elapsed
}

func TestA10MemoryLimitedHelper(t *testing.T) {
	hello := filepath.Join(os.Getenv("GUEST_DIR"), "hello.wasm")
	for _, executes := range []bool{false, true} {
		for _, megabytes := range []uint64{512, 1024, 1536, 2048, 3072, 4096, 6144, 8192, 16384} {
			run := compileInHelper(helperTask{hello, "speed", megabytes * megabyte, executes}, initTimeout)
			t.Logf("hello, executes=%v, RLIMIT_AS=%d MB: exited normally=%v output=%.90q", executes, megabytes, run.err == nil, printable(run, executes))
		}
	}
	heavy := helperTask{module: generatedModule("branch400000"), opt: "speed", memoryLimit: 2048 * megabyte}
	run := compileInHelper(heavy, observationTimeout)
	t.Logf("branch400000, RLIMIT_AS=2048 MB: peak=%d MB err=%.160v", run.peakBytes/megabyte, run.err)
}

func TestA10ChildCompilesAndExecutes(t *testing.T) {
	task := helperTask{module: filepath.Join(os.Getenv("GUEST_DIR"), "hello.wasm"), opt: "speed", executes: true}
	var durations []time.Duration
	var last helperRun
	for range overheadSamples {
		last = compileInHelper(task, initTimeout)
		durations = append(durations, last.elapsed)
	}
	t.Logf("median %v, last output %s", median(durations), last.artifact)
	if last.err != nil || string(last.artifact) != `exited "hello, world\n"` {
		t.Errorf("child failed: %v", last.err)
	}
}

func printable(run helperRun, executes bool) string {
	if !executes {
		return fmt.Sprintf("%d bytes", len(run.artifact))
	}
	return string(run.artifact)
}
