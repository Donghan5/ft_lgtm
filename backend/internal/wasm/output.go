package wasm

import (
	"encoding/binary"
	"math"
	"slices"

	"github.com/bytecodealliance/wasmtime-go/v51"
)

const (
	stdoutFD = 1
	stderrFD = 2

	errnoSuccess = 0
	errnoBadFD   = 8
	errnoFault   = 21

	ioVectorSize = 8
	wordSize     = 4
)

// cappedOutput counts bytes across stdout and stderr and stops at the shared cap while the guest writes (A8).
type cappedOutput struct {
	stdout   []byte
	stderr   []byte
	capacity int
	exceeded bool
}

func newCappedOutput(capacity int) *cappedOutput {
	return &cappedOutput{capacity: capacity}
}

// appendChunk keeps what fits under the cap and reports whether the whole chunk fitted.
func (o *cappedOutput) appendChunk(fd int32, chunk []byte) bool {
	remaining := o.capacity - len(o.stdout) - len(o.stderr)
	if len(chunk) > remaining {
		chunk = chunk[:remaining]
		o.exceeded = true
	}
	if fd == stdoutFD {
		o.stdout = append(o.stdout, chunk...)
	} else {
		o.stderr = append(o.stderr, chunk...)
	}
	return !o.exceeded
}

// writeGuestOutput replaces WASI fd_write. It traps when the output cap is exceeded, so the limit holds during the
// write and never blocks on a pipe (A8, A9).
func writeGuestOutput(caller *wasmtime.Caller, fd, vectors, vectorCount, written int32) (int32, *wasmtime.Trap) {
	if fd != stdoutFD && fd != stderrFD {
		return errnoBadFD, nil
	}
	memory, found := exportedMemory(caller)
	if !found {
		return errnoFault, nil
	}
	output, isCapped := caller.Data().(*cappedOutput)
	if !isCapped {
		return 0, wasmtime.NewTrap("store has no output")
	}
	destination, inBounds := guestSlice(memory, guestAddress(written), wordSize)
	if !inBounds {
		return errnoFault, nil
	}
	total, errno, withinCap := appendVectors(output, memory, fd, guestAddress(vectors), guestAddress(vectorCount))
	if !withinCap {
		return 0, wasmtime.NewTrap("output limit exceeded")
	}
	if errno != errnoSuccess {
		return errno, nil
	}
	binary.LittleEndian.PutUint32(destination, total)
	return errnoSuccess, nil
}

func exportedMemory(caller *wasmtime.Caller) ([]byte, bool) {
	export := caller.GetExport("memory")
	if export == nil {
		return nil, false
	}
	defer export.Close()
	memory := export.Memory()
	if memory == nil {
		return nil, false
	}
	return memory.UnsafeData(caller), true
}

// appendVectors appends every chunk, or none when an address is out of bounds: the guest may repeat a failed write.
func appendVectors(output *cappedOutput, memory []byte, fd int32, vectors, count uint32) (uint32, int32, bool) {
	table, inBounds := guestSlice(memory, vectors, uint64(count)*ioVectorSize)
	if !inBounds {
		return 0, errnoFault, true
	}
	var total uint64
	for vector := range slices.Chunk(table, ioVectorSize) {
		chunk, inBounds := guestChunk(memory, vector)
		if !inBounds {
			return 0, errnoFault, true
		}
		total += uint64(len(chunk))
	}
	if total > math.MaxUint32 {
		return 0, errnoFault, true
	}
	for vector := range slices.Chunk(table, ioVectorSize) {
		if chunk, _ := guestChunk(memory, vector); !output.appendChunk(fd, chunk) {
			return 0, errnoSuccess, false
		}
	}
	return uint32(total), errnoSuccess, true
}

// guestChunk returns the memory that an I/O vector names: its address, then its length.
func guestChunk(memory, vector []byte) ([]byte, bool) {
	return guestSlice(memory, binary.LittleEndian.Uint32(vector), uint64(binary.LittleEndian.Uint32(vector[wordSize:])))
}

// guestAddress returns a wasm i32 argument as an address. A negative value encodes an address of 2 GiB or more,
// beyond any memory the store limiter allows, so it maps to an address that fails the bounds check.
func guestAddress(value int32) uint32 {
	if value < 0 {
		return math.MaxUint32
	}
	return uint32(value)
}

func guestSlice(memory []byte, address uint32, length uint64) ([]byte, bool) {
	end := uint64(address) + length
	if end > uint64(len(memory)) {
		return nil, false
	}
	return memory[address:end], true
}
