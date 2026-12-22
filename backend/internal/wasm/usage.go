package wasm

import (
	"encoding/binary"
	"math"

	"github.com/bytecodealliance/wasmtime-go/v51"
)

// Exports of the allocation counters that the profiling build links into the guest (backend/toolchains): C and Rust
// export the address of a struct {uint64 count, bytes}, AssemblyScript two globals, Go nothing.
const (
	counterStruct      = "__lgtm_allocations"
	counterGlobalCount = "__lgtm_allocation_count"
	counterGlobalBytes = "__lgtm_allocation_bytes"
	counterSize        = 8
	counterStructSize  = 2 * counterSize
)

// guestUsage is what the child measured next to the raw profile. Allocations come from the guest and are untrusted.
type guestUsage struct {
	CPUNanos           int64
	Samples            int
	Truncated          bool
	InitialMemoryBytes uint64
	PeakMemoryBytes    uint64
	Allocations        *guestAllocations
}

type guestAllocations struct {
	Count          uint64
	RequestedBytes uint64
}

// linearMemory returns the guest's exported memory, whose size only grows, or nil.
func linearMemory(store *wasmtime.Store, instance *wasmtime.Instance) []byte {
	export := instance.GetExport(store, "memory")
	if export == nil {
		return nil
	}
	defer export.Close()
	memory := export.Memory()
	if memory == nil {
		return nil
	}
	return memory.UnsafeData(store)
}

// readAllocations returns nil when the module has no counters. It checks the address, which the guest chooses.
func readAllocations(store *wasmtime.Store, instance *wasmtime.Instance, memory []byte) *guestAllocations {
	count, hasCount := globalValue(store, instance, counterGlobalCount)
	bytes, hasBytes := globalValue(store, instance, counterGlobalBytes)
	if hasCount && hasBytes {
		return &guestAllocations{Count: count, RequestedBytes: bytes}
	}
	address, found := globalValue(store, instance, counterStruct)
	if !found || address > math.MaxUint32 {
		return nil
	}
	counters, inBounds := guestSlice(memory, uint32(address), counterStructSize)
	if !inBounds {
		return nil
	}
	return &guestAllocations{
		Count:          binary.LittleEndian.Uint64(counters),
		RequestedBytes: binary.LittleEndian.Uint64(counters[counterSize:]),
	}
}

func globalValue(store *wasmtime.Store, instance *wasmtime.Instance, name string) (uint64, bool) {
	export := instance.GetExport(store, name)
	if export == nil {
		return 0, false
	}
	defer export.Close()
	global := export.Global()
	if global == nil {
		return 0, false
	}
	value := global.Get(store)
	switch number := value.Get().(type) {
	case int32:
		return uint64(guestAddress(number)), true
	case int64:
		return uint64(max(number, 0)), true
	}
	return 0, false
}
