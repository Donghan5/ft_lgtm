package wasm

import (
	"errors"
	"time"

	"github.com/bytecodealliance/wasmtime-go/v51"
)

const (
	wasiModule      = "wasi_snapshot_preview1"
	guestEntryPoint = "_start"
	guestProgram    = "main"
	tableElements   = 10000
	instanceLimit   = 1
	tableLimit      = 1
	memoryLimit     = 1

	// strategyWinch is WASMTIME_STRATEGY_WINCH of wasmtime/config.h; the Go binding has no constant for it. Cranelift
	// needs longer than the initialization timeout for Go modules (application.md §4.3).
	strategyWinch wasmtime.Strategy = 2
)

// Limits are the guest limits (application.md §5).
type Limits struct {
	MemoryBytes int64
	OutputBytes int
	Execution   time.Duration
	EpochTick   time.Duration
}

// ending is how a guest run ended, as reported by the child process.
type ending int

const (
	endingInvalid ending = iota
	endingExited
	endingTrapped
	endingTimedOut
	endingOutputExceeded
	endingRefused
)

func (e ending) reportable() bool {
	return e > endingInvalid && e <= endingRefused
}

// guestRun is the child's report of one guest run. Trap is a fixed trap kind, never a Wasmtime message.
type guestRun struct {
	Ending   ending
	ExitCode int32
	Trap     string
	Stdout   []byte
	Stderr   []byte
}

// sandbox is the single construction point of the Wasmtime configuration, linker and store limits
// (rules/security.md I2). It exists only in the per-request child process (rules/clean-code.md R4).
type sandbox struct {
	limits  Limits
	engine  *wasmtime.Engine
	linker  *wasmtime.Linker
	stop    chan struct{}
	stopped chan struct{}
}

func newSandbox(limits Limits) (*sandbox, error) {
	config := wasmtime.NewConfig()
	config.SetEpochInterruption(true)
	config.SetWasmThreads(false)
	config.SetWasmComponentModel(false)
	config.SetStrategy(strategyWinch)
	config.SetParallelCompilation(false)
	engine := wasmtime.NewEngineWithConfig(config)
	linker, err := newCappedLinker(engine)
	if err != nil {
		engine.Close()
		return nil, err
	}
	box := &sandbox{limits: limits, engine: engine, linker: linker, stop: make(chan struct{}), stopped: make(chan struct{})}
	go box.advanceEpochs()
	return box, nil
}

// newCappedLinker defines WASI and replaces fd_write with the capped writer (A8).
func newCappedLinker(engine *wasmtime.Engine) (*wasmtime.Linker, error) {
	linker := wasmtime.NewLinker(engine)
	linker.AllowShadowing(true)
	if err := linker.DefineWasi(); err != nil {
		linker.Close()
		return nil, errors.Join(errors.New("define wasi"), err)
	}
	if err := linker.FuncWrap(wasiModule, "fd_write", writeGuestOutput); err != nil {
		linker.Close()
		return nil, errors.Join(errors.New("define fd_write"), err)
	}
	return linker, nil
}

func (s *sandbox) advanceEpochs() {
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

func (s *sandbox) Close() {
	close(s.stop)
	<-s.stopped
	s.linker.Close()
	s.engine.Close()
}

func (s *sandbox) compile(module []byte) (*wasmtime.Module, error) {
	return wasmtime.NewModule(s.engine, module)
}

// run instantiates and starts the module in a fresh store: no preopens, no inherited stdin, environment or
// arguments (rules/security.md I4).
func (s *sandbox) run(module *wasmtime.Module) guestRun {
	output := newCappedOutput(s.limits.OutputBytes)
	store := wasmtime.NewStoreWithData(s.engine, output)
	defer store.Close()
	wasi := wasmtime.NewWasiConfig()
	wasi.SetArgv([]string{guestProgram})
	store.SetWasi(wasi)
	store.Limiter(s.limits.MemoryBytes, tableElements, instanceLimit, tableLimit, memoryLimit)
	store.SetEpochDeadline(s.deadlineTicks())
	result := start(store, s.linker, module)
	if output.exceeded {
		result = guestRun{Ending: endingOutputExceeded}
	}
	result.Stdout = output.stdout
	result.Stderr = output.stderr
	return result
}

// deadlineTicks is the execution limit in epoch ticks; at least one, so a guest always gets a deadline.
func (s *sandbox) deadlineTicks() uint64 {
	ticks := s.limits.Execution / s.limits.EpochTick
	if ticks < 1 {
		return 1
	}
	return uint64(ticks)
}

func start(store *wasmtime.Store, linker *wasmtime.Linker, module *wasmtime.Module) guestRun {
	instance, err := linker.Instantiate(store, module)
	if err != nil {
		return classifyInstantiation(err)
	}
	entry := instance.GetFunc(store, guestEntryPoint)
	if entry == nil {
		return guestRun{Ending: endingTrapped, Trap: trapNoEntryPoint}
	}
	_, err = entry.Call(store)
	return classifyCall(err)
}

// classifyInstantiation treats an instantiation failure that is not a trap from the start section as a refused
// resource: imports are already checked, so what remains is a store limit (rules/security.md I3).
func classifyInstantiation(err error) guestRun {
	var failure *wasmtime.Error
	if errors.As(err, &failure) {
		defer failure.Close()
		return guestRun{Ending: endingRefused}
	}
	return classifyCall(err)
}

func classifyCall(err error) guestRun {
	if err == nil {
		return guestRun{Ending: endingExited}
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
			return guestRun{Ending: endingExited, ExitCode: status}
		}
		return guestRun{Ending: endingTrapped, Trap: trapUnknown}
	}
	return guestRun{Ending: endingInvalid}
}

func classifyTrap(trap *wasmtime.Trap) guestRun {
	code := trap.Code()
	if code == nil {
		return guestRun{Ending: endingTrapped, Trap: trapUnknown}
	}
	if *code == wasmtime.Interrupt {
		return guestRun{Ending: endingTimedOut}
	}
	return guestRun{Ending: endingTrapped, Trap: trapName(*code)}
}
