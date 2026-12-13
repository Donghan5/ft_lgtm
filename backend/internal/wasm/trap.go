package wasm

import "github.com/bytecodealliance/wasmtime-go/v51"

const (
	trapUnknown      = "unknown"
	trapNoEntryPoint = "missing_entry_point"
)

// trapName maps a Wasmtime trap code to the fixed trap kind returned in run.trap (application.md §3.3).
func trapName(code wasmtime.TrapCode) string {
	names := map[wasmtime.TrapCode]string{
		wasmtime.StackOverflow:          "stack_overflow",
		wasmtime.MemoryOutOfBounds:      "memory_out_of_bounds",
		wasmtime.HeapMisaligned:         "heap_misaligned",
		wasmtime.TableOutOfBounds:       "table_out_of_bounds",
		wasmtime.IndirectCallToNull:     "indirect_call_to_null",
		wasmtime.BadSignature:           "bad_signature",
		wasmtime.IntegerOverflow:        "integer_overflow",
		wasmtime.IntegerDivisionByZero:  "integer_division_by_zero",
		wasmtime.BadConversionToInteger: "bad_conversion_to_integer",
		wasmtime.UnreachableCodeReached: "unreachable",
	}
	if name, known := names[code]; known {
		return name
	}
	return trapUnknown
}
