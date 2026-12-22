package main

// #cgo CFLAGS: -I${SRCDIR}/../../backend/third_party/wasmtime-go/build/include
// #cgo LDFLAGS: -L${SRCDIR}/../../backend/third_party/wasmtime-go/build/linux-x86_64 -lwasmtime -lm -ldl -pthread
// #include <stdlib.h>
// #include "bridge.h"
import "C"

import (
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"runtime/cgo"
	"time"
	"unsafe"

	"github.com/bytecodealliance/wasmtime-go/v51"
)

// native returns the C object behind a binding type: the binding exposes no accessor for it.
func native(object any) unsafe.Pointer {
	return reflect.ValueOf(object).Elem().FieldByName("_ptr").UnsafePointer()
}

// sampleBytes bounds what the samples may add to the data segment: a guest whose stacks all differ would otherwise use up
// the child's memory limit. Sampling then stops and the guest goes on.
const sampleBytes = 32 << 20

// dataSegment returns the size that RLIMIT_DATA bounds, or the maximum when it cannot be read.
func dataSegment() uint64 {
	var pages [6]uint64
	content, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return math.MaxUint64
	}
	if _, err := fmt.Sscan(string(content), &pages[0], &pages[1], &pages[2], &pages[3], &pages[4], &pages[5]); err != nil {
		return math.MaxUint64
	}
	return pages[5] * uint64(os.Getpagesize())
}

// growth is one observed change of the linear memory size.
type growth struct {
	AtMillis int64
	Bytes    uint64
}

type profiler struct {
	store    *wasmtime.Store
	native   unsafe.Pointer
	handle   cgo.Handle
	memory   *wasmtime.Memory
	started  time.Time
	limit    time.Duration
	lastCPU  C.uint64_t
	timedOut bool
	samples  int
	budget   uint64
	stopped  bool
	growth   []growth
	dataPeak uint64
}

func threadCPU() time.Duration { return time.Duration(C.thread_cpu_nanos()) }

func attachProfiler(engine *wasmtime.Engine, store *wasmtime.Store, module *wasmtime.Module, limit, tick time.Duration) *profiler {
	name := C.CString("guest")
	defer C.free(unsafe.Pointer(name))
	p := &profiler{store: store, limit: limit, started: time.Now(), lastCPU: C.thread_cpu_nanos()}
	p.native = C.profiler_new(native(engine), native(module), name, C.uint64_t(tick.Nanoseconds()))
	p.budget = dataSegment() + sampleBytes
	p.handle = cgo.NewHandle(p)
	C.profiler_attach(native(store), C.uintptr_t(p.handle))
	store.SetEpochDeadline(1)
	return p
}

//export goTick
func goTick(handle C.uintptr_t) C.int {
	p := cgo.Handle(handle).Value().(*profiler)
	used := dataSegment()
	p.dataPeak = max(p.dataPeak, used)
	if p.stopped = p.stopped || used > p.budget; !p.stopped {
		now := C.thread_cpu_nanos()
		C.profiler_sample(p.native, native(p.store), now-p.lastCPU)
		p.lastCPU = now
		p.samples++
	}
	p.observeMemory()
	if time.Since(p.started) >= p.limit {
		p.timedOut = true
		return 0
	}
	return 1
}

func (p *profiler) observeMemory() {
	if p.memory == nil {
		return
	}
	size := uint64(p.memory.DataSize(p.store))
	if last := len(p.growth) - 1; last < 0 || p.growth[last].Bytes != size {
		p.growth = append(p.growth, growth{time.Since(p.started).Milliseconds(), size})
	}
}

func (p *profiler) finish() ([]byte, error) {
	defer p.handle.Delete()
	var size C.size_t
	data := C.profiler_finish(p.native, &size)
	if data == nil {
		return nil, errors.New("finish profile")
	}
	defer C.free(unsafe.Pointer(data))
	return C.GoBytes(unsafe.Pointer(data), C.int(size)), nil
}
