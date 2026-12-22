package wasm

// #cgo CFLAGS: -I${SRCDIR}/../../third_party/wasmtime-go/build/include
// #include "profiler.h"
import "C"

import (
	"errors"
	"fmt"
	"math"
	"os"
	"runtime/cgo"
	"time"

	"github.com/bytecodealliance/wasmtime-go/v51"
	"golang.org/x/sys/unix"
)

// sampleMemoryBytes is what samples may add to the child's data segment: a guest whose stacks all differ would otherwise use
// up the child's memory limit. guestReserveBytes is what they must leave of that limit. Sampling then stops and the guest
// goes on (application.md §10).
const (
	sampleMemoryBytes = 32 << 20
	guestReserveBytes = 32 << 20
)

var (
	errNoProfiler   = errors.New("guest profiler not created")
	errProfileWrite = errors.New("guest profile not written")
)

// guestProfiler samples the guest's stack at every epoch tick. Its callback replaces the epoch trap, so while it is
// attached it also enforces the execution time limit (application.md §10). It serves one run.
type guestProfiler struct {
	native     C.uintptr_t
	handle     cgo.Handle
	store      *wasmtime.Store
	deadline   time.Time
	startedCPU time.Duration
	sampledCPU time.Duration
	// sampleMemory is what samples may add to the data segment; memoryEnd is where that ends.
	sampleMemory uint64
	memoryEnd    uint64
	memoryInUse  func() (uint64, error)
	samples      int
	truncated    bool
	timedOut     bool
	err          error
}

func newGuestProfiler(engine *wasmtime.Engine, module *wasmtime.Module, interval time.Duration) (*guestProfiler, error) {
	native := C.profiler_new(C.uintptr_t(engine.NativeAddress()), C.uintptr_t(module.NativeAddress()),
		C.uint64_t(interval.Nanoseconds()))
	if native == 0 {
		return nil, errNoProfiler
	}
	profiler := &guestProfiler{native: native, sampleMemory: sampleMemoryBytes, memoryInUse: dataSegmentBytes}
	profiler.handle = cgo.NewHandle(profiler)
	return profiler, nil
}

// Close releases what writeProfile has not consumed. The store must be closed or idle.
func (p *guestProfiler) Close() {
	if p.native != 0 {
		C.profiler_delete(p.native)
		p.native = 0
	}
	p.handle.Delete()
}

// attach starts the time limit and the sampling of a store. The caller stays on its thread until usage is read: CPU time
// is that of the thread that runs the guest.
func (p *guestProfiler) attach(store *wasmtime.Store, limit time.Duration) error {
	started, err := threadCPUTime()
	if err != nil {
		return err
	}
	used, err := p.memoryInUse()
	if err != nil {
		return err
	}
	var data unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_DATA, &data); err != nil {
		return fmt.Errorf("read memory limit: %w", err)
	}
	p.store, p.deadline, p.memoryEnd = store, time.Now().Add(limit), sampleMemoryEnd(used, p.sampleMemory, data.Cur)
	p.startedCPU, p.sampledCPU = started, started
	C.profiler_attach(C.uintptr_t(store.NativeAddress()), C.uintptr_t(p.handle))
	store.SetEpochDeadline(1)
	return nil
}

func sampleMemoryEnd(used, growth, limit uint64) uint64 {
	if limit <= guestReserveBytes {
		return 0
	}
	return min(used+growth, limit-guestReserveBytes)
}

//export profilerTick
func profilerTick(handle C.uintptr_t) C.int {
	profiler, isProfiler := cgo.Handle(handle).Value().(*guestProfiler)
	if !isProfiler || !profiler.tick() {
		return 0
	}
	return 1
}

// tick reports whether the guest may go on.
func (p *guestProfiler) tick() bool {
	if !p.truncated && p.err == nil {
		p.truncated, p.err = p.sample()
	}
	p.timedOut = !time.Now().Before(p.deadline)
	return !p.timedOut
}

// sample takes no sample and reports full once the memory for samples is used up.
func (p *guestProfiler) sample() (full bool, err error) {
	used, err := p.memoryInUse()
	if err != nil || used >= p.memoryEnd {
		return err == nil, err
	}
	now, err := threadCPUTime()
	if err != nil {
		return false, err
	}
	C.profiler_sample(p.native, C.uintptr_t(p.store.NativeAddress()), C.uint64_t((now - p.sampledCPU).Nanoseconds()))
	p.sampledCPU = now
	p.samples++
	return false, nil
}

func (p *guestProfiler) cpuTime() (time.Duration, error) {
	now, err := threadCPUTime()
	if err != nil {
		return 0, err
	}
	return now - p.startedCPU, nil
}

// writeProfile writes the raw profile in the Firefox profile format. The parent parses it: that needs more memory than
// the child's limit leaves (application.md §10).
func (p *guestProfiler) writeProfile(output *os.File) error {
	if p.err != nil {
		return p.err
	}
	native := p.native
	p.native = 0
	if status := C.profiler_write(native, C.int(output.Fd())); status != 0 {
		return errProfileWrite
	}
	return nil
}

func threadCPUTime() (time.Duration, error) {
	var now unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_THREAD_CPUTIME_ID, &now); err != nil {
		return 0, fmt.Errorf("read thread CPU time: %w", err)
	}
	return time.Duration(now.Nano()), nil
}

// dataSegmentBytes is the memory that RLIMIT_DATA bounds.
func dataSegmentBytes() (uint64, error) {
	content, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return 0, fmt.Errorf("read memory use: %w", err)
	}
	var total, resident, shared, text, library, data uint64
	if _, err := fmt.Sscan(string(content), &total, &resident, &shared, &text, &library, &data); err != nil {
		return 0, fmt.Errorf("parse memory use: %w", err)
	}
	pageSize := uint64(max(os.Getpagesize(), 1))
	if data > math.MaxUint64/pageSize {
		return 0, errors.New("memory use out of range")
	}
	return data * pageSize, nil
}
