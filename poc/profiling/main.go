// Command profiling runs one WASI module under the product's sandbox settings (backend/internal/wasm/sandbox.go), with
// or without the guest profiler, and prints one JSON report. MS13 PoC, docs/milestones.md §6.
package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"os"
	"runtime"
	"syscall"
	"time"

	"github.com/bytecodealliance/wasmtime-go/v51"
)

const (
	strategyWinch wasmtime.Strategy = 2
	memoryLimit                     = 10 << 20
	outputLimit                     = 10 << 10
	childData                       = 256 << 20
	wasiModule                      = "wasi_snapshot_preview1"
)

type report struct {
	Ending                            string
	ExitCode                          int32
	Output                            string
	SetupMicros, RunMicros, EndMicros int64
	CPUMicros                         int64
	InitialMemory, PeakMemory         uint64
	Allocations, AllocatedBytes       uint64
	Counted                           bool
	DataPeak                          uint64
	Samples                           int
	SamplingStopped                   bool
	ProfileBytes                      int
	Growth                            []growth
}

func main() {
	profiled := flag.Bool("profile", false, "attach the guest profiler")
	cranelift := flag.Bool("cranelift", false, "compile with Cranelift instead of Winch")
	tick := flag.Duration("tick", 10*time.Millisecond, "epoch tick, also the sampling interval")
	limit := flag.Duration("limit", 5*time.Second, "execution limit")
	raw := flag.String("raw", "", "write the raw profile here")
	parse := flag.Bool("parse", false, "print the hot functions of a raw profile instead of running a module")
	flag.Parse()
	if *parse {
		data, err := os.ReadFile(flag.Arg(0))
		check(err)
		top, err := hotFunctions(data, 5)
		check(err)
		check(json.NewEncoder(os.Stdout).Encode(top))
		return
	}
	module, err := os.ReadFile(flag.Arg(0))
	check(err)
	check(syscall.Setrlimit(syscall.RLIMIT_DATA, &syscall.Rlimit{Cur: childData, Max: childData}))
	runtime.LockOSThread()

	config := wasmtime.NewConfig()
	config.SetEpochInterruption(true)
	config.SetWasmThreads(false)
	config.SetWasmComponentModel(false)
	if !*cranelift {
		config.SetStrategy(strategyWinch)
	}
	config.SetParallelCompilation(false)
	engine := wasmtime.NewEngineWithConfig(config)
	linker := wasmtime.NewLinker(engine)
	linker.AllowShadowing(true)
	check(linker.DefineWasi())
	check(linker.FuncWrap(wasiModule, "fd_write", writeGuestOutput))
	compiled, err := wasmtime.NewModule(engine, module)
	check(err)
	go func() {
		for range time.Tick(*tick) {
			engine.IncrementEpoch()
		}
	}()

	output := newCappedOutput(outputLimit)
	store := wasmtime.NewStoreWithData(engine, output)
	wasi := wasmtime.NewWasiConfig()
	wasi.SetArgv([]string{"main"})
	store.SetWasi(wasi)
	store.Limiter(memoryLimit, 10_000, 1, 1, 1)

	var result report
	setup := time.Now()
	var p *profiler
	if *profiled {
		p = attachProfiler(engine, store, compiled, *limit, *tick)
	} else {
		store.SetEpochDeadline(uint64(*limit / *tick))
	}
	started, cpu := time.Now(), threadCPU()
	result.SetupMicros = started.Sub(setup).Microseconds()
	instance, err := linker.Instantiate(store, compiled)
	refused := err != nil
	var memory *wasmtime.Memory
	if err == nil {
		if export := instance.GetExport(store, "memory"); export != nil {
			memory = export.Memory()
			result.InitialMemory = uint64(memory.DataSize(store))
		}
		if p != nil {
			p.started, p.memory = started, memory
			p.observeMemory()
		}
		_, err = instance.GetFunc(store, "_start").Call(store)
	}
	ended := time.Now()
	result.CPUMicros = (threadCPU() - cpu).Microseconds()
	result.DataPeak = dataSegment()
	result.RunMicros = ended.Sub(started).Microseconds()
	result.Ending, result.ExitCode = classify(err, output.exceeded, p != nil && p.timedOut)
	if refused && result.Ending == "failed" {
		result.Ending = "refused"
	}
	if memory != nil {
		result.PeakMemory = uint64(memory.DataSize(store))
		result.Allocations, result.AllocatedBytes, result.Counted = allocations(store, instance, memory)
	}
	if p != nil {
		p.observeMemory()
		profile, err := p.finish()
		check(err)
		if *raw != "" {
			check(os.WriteFile(*raw, profile, 0o600))
		}
		// Only collected here: parsing needs more memory than the child's limit leaves (RESULTS.md).
		result.Samples, result.ProfileBytes, result.Growth = p.samples, len(profile), p.growth
		result.SamplingStopped = p.stopped
		result.DataPeak = max(result.DataPeak, p.dataPeak, dataSegment())
	}
	result.EndMicros = time.Since(ended).Microseconds()
	sum := sha256.New()
	sum.Write(output.stdout)
	sum.Write([]byte{0})
	sum.Write(output.stderr)
	result.Output = hex.EncodeToString(sum.Sum(nil))[:12]
	check(json.NewEncoder(os.Stdout).Encode(result))
}

func classify(err error, exceeded, timedOut bool) (string, int32) {
	var trap *wasmtime.Trap
	var failure *wasmtime.Error
	switch {
	case exceeded:
		return "output_exceeded", 0
	case timedOut:
		return "timed_out", 0
	case err == nil:
		return "exited", 0
	case errors.As(err, &trap):
		if code := trap.Code(); code != nil && *code == wasmtime.Interrupt {
			return "timed_out", 0
		} else if code != nil {
			return "trap_" + string(rune('0'+int(*code)/10)) + string(rune('0'+int(*code)%10)), 0
		}
		return "trap_unknown", 0
	case errors.As(err, &failure):
		if status, exited := failure.ExitStatus(); exited {
			return "exited", status
		}
	}
	return "failed", 0
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

// allocations reads the guest's counters: two globals (AssemblyScript), or the address of a struct {uint64 count, bytes}
// (C and Rust). The guest can write them, so the address is checked and the values are untrusted.
func allocations(store *wasmtime.Store, instance *wasmtime.Instance, memory *wasmtime.Memory) (uint64, uint64, bool) {
	global := func(name string) (uint64, bool) {
		export := instance.GetExport(store, name)
		if export == nil || export.Global() == nil {
			return 0, false
		}
		switch value := export.Global().Get(store).Get().(type) {
		case int32:
			return uint64(uint32(value)), true
		case int64:
			return uint64(value), true
		}
		return 0, false
	}
	if count, ok := global("lgtm_allocation_count"); ok {
		bytes, ok := global("lgtm_allocation_bytes")
		return count, bytes, ok
	}
	address, ok := global("lgtm_allocations")
	data := memory.UnsafeData(store)
	if !ok || address+16 > uint64(len(data)) {
		return 0, 0, false
	}
	return binary.LittleEndian.Uint64(data[address:]), binary.LittleEndian.Uint64(data[address+8:]), true
}
