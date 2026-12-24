package run

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

const (
	wasiModule         = "wasi_snapshot_preview1"
	importSectionID    = 2
	functionImportKind = 0
	uleb128PayloadBits = 7
	uleb128Continue    = 0x80
	uleb128Payload     = 0x7f
	uleb128MaxShift    = 28
)

var (
	wasmHeader          = []byte{0x00, 'a', 's', 'm', 0x01, 0x00, 0x00, 0x00}
	errMalformedSection = errors.New("malformed module")
)

// isAllowedImport is the single source of the WASI import allowlist (rules/security.md I1).
func isAllowedImport(name string) bool {
	switch name {
	case "fd_write", "fd_read", "fd_close", "fd_seek", "fd_fdstat_get",
		"proc_exit", "args_get", "args_sizes_get", "environ_get", "environ_sizes_get",
		"clock_time_get", "clock_res_get", "random_get", "sched_yield":
		return true
	}
	return false
}

// checkImports accepts a wasm32 core module whose imports are all allowed WASI functions. Otherwise it returns a
// *CompileError naming every denied import.
func checkImports(module []byte) error {
	if !bytes.HasPrefix(module, wasmHeader) {
		return &CompileError{Diagnostics: "The compiler did not produce a WebAssembly core module."}
	}
	denied, err := deniedImports(module[len(wasmHeader):])
	if err != nil {
		return &CompileError{Diagnostics: "The compiler produced a malformed WebAssembly module."}
	}
	if len(denied) > 0 {
		return &CompileError{Diagnostics: "The program uses functions that the sandbox does not allow: " +
			strings.Join(denied, ", ") + "."}
	}
	return nil
}

func deniedImports(sections []byte) ([]string, error) {
	reader := moduleReader{data: sections}
	var denied []string
	for !reader.done() {
		id, payload, err := reader.section()
		if err != nil {
			return nil, err
		}
		if id != importSectionID {
			continue
		}
		names, err := deniedInImportSection(payload)
		if err != nil {
			return nil, err
		}
		denied = append(denied, names...)
	}
	slices.Sort(denied)
	return slices.Compact(denied), nil
}

func deniedInImportSection(payload []byte) ([]string, error) {
	reader := moduleReader{data: payload}
	count, err := reader.uleb128()
	if err != nil {
		return nil, err
	}
	var denied []string
	for range count {
		module, name, kind, err := reader.importHeader()
		if err != nil {
			return nil, err
		}
		if kind != functionImportKind {
			return append(denied, module+"."+name), nil
		}
		if _, err := reader.uleb128(); err != nil {
			return nil, err
		}
		if module != wasiModule || !isAllowedImport(name) {
			denied = append(denied, module+"."+name)
		}
	}
	return denied, nil
}

// moduleReader reads the WebAssembly binary format. Only function import descriptors (a type index) are parsed: the
// walk of an import section stops at the first import of another kind, which is denied anyway.
type moduleReader struct {
	data []byte
}

func (r *moduleReader) done() bool {
	return len(r.data) == 0
}

func (r *moduleReader) section() (byte, []byte, error) {
	id, err := r.byte()
	if err != nil {
		return 0, nil, err
	}
	payload, err := r.vector()
	return id, payload, err
}

func (r *moduleReader) importHeader() (string, string, byte, error) {
	module, err := r.vector()
	if err != nil {
		return "", "", 0, err
	}
	name, err := r.vector()
	if err != nil {
		return "", "", 0, err
	}
	kind, err := r.byte()
	return string(module), string(name), kind, err
}

func (r *moduleReader) vector() ([]byte, error) {
	length, err := r.uleb128()
	if err != nil {
		return nil, err
	}
	if uint64(len(r.data)) < uint64(length) {
		return nil, errMalformedSection
	}
	vector := r.data[:length]
	r.data = r.data[length:]
	return vector, nil
}

func (r *moduleReader) byte() (byte, error) {
	if len(r.data) == 0 {
		return 0, errMalformedSection
	}
	value := r.data[0]
	r.data = r.data[1:]
	return value, nil
}

func (r *moduleReader) uleb128() (uint32, error) {
	var value uint64
	for shift := 0; shift <= uleb128MaxShift; shift += uleb128PayloadBits {
		next, err := r.byte()
		if err != nil {
			return 0, err
		}
		value |= uint64(next&uleb128Payload) << shift
		if value > math.MaxUint32 {
			break
		}
		if next&uleb128Continue == 0 {
			return uint32(value), nil
		}
	}
	return 0, fmt.Errorf("%w: integer longer than 32 bits", errMalformedSection)
}
