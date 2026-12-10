package sandbox

import (
	"errors"
	"fmt"
	"time"

	"github.com/bytecodealliance/wasmtime-go/v51"
)

const (
	wasiModule    = "wasi_snapshot_preview1"
	tableElements = 10000
	instanceLimit = 1
	tableLimit    = 1
	memoryLimit   = 1
)

type Outcome int

const (
	OutcomeInvalid Outcome = iota
	OutcomeExited
	OutcomeTrapped
	OutcomeTimedOut
	OutcomeOutputExceeded
	OutcomeRefused
)

func (o Outcome) String() string {
	names := []string{"invalid", "exited", "trapped", "timed-out", "output-exceeded", "refused"}
	return names[o]
}

func (o Outcome) reportable() bool {
	return o > OutcomeInvalid && o <= OutcomeRefused
}

type Limits struct {
	MemoryBytes int64
	OutputBytes int
	Execution   time.Duration
	EpochTick   time.Duration
}

type Result struct {
	Outcome  Outcome
	ExitCode int32
	Trap     string
	Stdout   []byte
	Stderr   []byte
}

type Sandbox struct {
	limits  Limits
	engine  *wasmtime.Engine
	linker  *wasmtime.Linker
	stop    chan struct{}
	stopped chan struct{}
}

func NewEngine(optLevel wasmtime.OptLevel) *wasmtime.Engine {
	config := wasmtime.NewConfig()
	config.SetEpochInterruption(true)
	config.SetWasmThreads(false)
	config.SetWasmComponentModel(false)
	config.SetCraneliftOptLevel(optLevel)
	config.SetParallelCompilation(true)
	return wasmtime.NewEngineWithConfig(config)
}

func New(limits Limits) (*Sandbox, error) {
	engine := NewEngine(wasmtime.OptLevelSpeed)
	linker, err := newCappedLinker(engine)
	if err != nil {
		engine.Close()
		return nil, err
	}
	sandbox := &Sandbox{
		limits:  limits,
		engine:  engine,
		linker:  linker,
		stop:    make(chan struct{}),
		stopped: make(chan struct{}),
	}
	go sandbox.advanceEpochs()
	return sandbox, nil
}

func newCappedLinker(engine *wasmtime.Engine) (*wasmtime.Linker, error) {
	linker := wasmtime.NewLinker(engine)
	linker.AllowShadowing(true)
	if err := linker.DefineWasi(); err != nil {
		linker.Close()
		return nil, fmt.Errorf("define wasi: %w", err)
	}
	if err := linker.FuncWrap(wasiModule, "fd_write", writeGuestOutput); err != nil {
		linker.Close()
		return nil, fmt.Errorf("define fd_write: %w", err)
	}
	return linker, nil
}

func (s *Sandbox) advanceEpochs() {
	defer close(s.stopped)
	ticker := time.NewTicker(s.limits.EpochTick)
	defer ticker.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-ticker.C:
			s.engine.IncrementEpoch()
		}
	}
}

func (s *Sandbox) Close() {
	close(s.stop)
	<-s.stopped
	s.linker.Close()
	s.engine.Close()
}

func (s *Sandbox) Compile(wasm []byte) (*wasmtime.Module, error) {
	return wasmtime.NewModule(s.engine, wasm)
}

func (s *Sandbox) Run(module *wasmtime.Module) Result {
	output := NewCappedOutput(s.limits.OutputBytes)
	store := wasmtime.NewStoreWithData(s.engine, output)
	defer store.Close()
	s.restrict(store, wasmtime.NewWasiConfig())

	result := start(store, s.linker, module)
	if output.exceeded {
		result.Outcome = OutcomeOutputExceeded
	}
	result.Stdout = output.stdout
	result.Stderr = output.stderr
	return result
}

func (s *Sandbox) restrict(store *wasmtime.Store, wasi *wasmtime.WasiConfig) {
	wasi.SetArgv([]string{"main"})
	store.SetWasi(wasi)
	store.Limiter(s.limits.MemoryBytes, tableElements, instanceLimit, tableLimit, memoryLimit)
	store.SetEpochDeadline(uint64(s.limits.Execution / s.limits.EpochTick))
}

func start(store *wasmtime.Store, linker *wasmtime.Linker, module *wasmtime.Module) Result {
	instance, err := linker.Instantiate(store, module)
	if err != nil {
		return classifyInstantiation(err)
	}
	entry := instance.GetFunc(store, "_start")
	if entry == nil {
		return Result{Outcome: OutcomeRefused, Trap: "no _start export"}
	}
	_, err = entry.Call(store)
	return classify(err)
}

func classifyInstantiation(err error) Result {
	var failure *wasmtime.Error
	if errors.As(err, &failure) {
		defer failure.Close()
		return Result{Outcome: OutcomeRefused, Trap: failure.Error()}
	}
	return classify(err)
}

func classify(err error) Result {
	if err == nil {
		return Result{Outcome: OutcomeExited}
	}
	var trap *wasmtime.Trap
	if errors.As(err, &trap) {
		defer trap.Close()
		return classifyTrap(trap)
	}
	var failure *wasmtime.Error
	if errors.As(err, &failure) {
		defer failure.Close()
		if status, isExit := failure.ExitStatus(); isExit {
			return Result{Outcome: OutcomeExited, ExitCode: status}
		}
		return Result{Outcome: OutcomeTrapped, Trap: failure.Error()}
	}
	return Result{Outcome: OutcomeInvalid, Trap: err.Error()}
}

func classifyTrap(trap *wasmtime.Trap) Result {
	code := trap.Code()
	if code == nil {
		return Result{Outcome: OutcomeTrapped, Trap: trap.Message()}
	}
	if *code == wasmtime.Interrupt {
		return Result{Outcome: OutcomeTimedOut}
	}
	return Result{Outcome: OutcomeTrapped, Trap: fmt.Sprintf("code %d", *code)}
}
