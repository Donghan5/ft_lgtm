package sandbox

import (
	"encoding/binary"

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

type CappedOutput struct {
	stdout   []byte
	stderr   []byte
	capacity int
	exceeded bool
}

func NewCappedOutput(capacity int) *CappedOutput {
	return &CappedOutput{capacity: capacity}
}

func (o *CappedOutput) Append(fd int32, chunk []byte) bool {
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

func writeGuestOutput(caller *wasmtime.Caller, fd, vectors, vectorCount, written int32) (int32, *wasmtime.Trap) {
	if fd != stdoutFD && fd != stderrFD {
		return errnoBadFD, nil
	}
	memory, found := exportedMemory(caller)
	if !found {
		return errnoFault, nil
	}
	output, isCapped := caller.Data().(*CappedOutput)
	if !isCapped {
		return 0, wasmtime.NewTrap("store has no output")
	}
	total, errno, withinCap := appendVectors(output, memory, fd, uint32(vectors), uint32(vectorCount))
	if !withinCap {
		return 0, wasmtime.NewTrap("output limit exceeded")
	}
	if errno != errnoSuccess {
		return errno, nil
	}
	destination, inBounds := slice(memory, uint32(written), wordSize)
	if !inBounds {
		return errnoFault, nil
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

func appendVectors(output *CappedOutput, memory []byte, fd int32, vectors, count uint32) (uint32, int32, bool) {
	table, inBounds := slice(memory, vectors, uint64(count)*ioVectorSize)
	if !inBounds {
		return 0, errnoFault, true
	}
	total := uint32(0)
	for ; len(table) > 0; table = table[ioVectorSize:] {
		address := binary.LittleEndian.Uint32(table)
		length := binary.LittleEndian.Uint32(table[wordSize:])
		chunk, inBounds := slice(memory, address, uint64(length))
		if !inBounds {
			return 0, errnoFault, true
		}
		if !output.Append(fd, chunk) {
			return 0, errnoSuccess, false
		}
		total += length
	}
	return total, errnoSuccess, true
}

func slice(memory []byte, address uint32, length uint64) ([]byte, bool) {
	end := uint64(address) + length
	if end > uint64(len(memory)) {
		return nil, false
	}
	return memory[address:end], true
}
