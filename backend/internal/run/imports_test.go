package run

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func TestCheckImportsAcceptsEveryAllowedFunction(t *testing.T) {
	allowed := []string{"fd_write", "fd_read", "fd_close", "fd_seek", "fd_fdstat_get", "proc_exit", "args_get",
		"args_sizes_get", "environ_get", "environ_sizes_get", "clock_time_get", "clock_res_get", "random_get",
		"sched_yield"}
	var imports []testImport
	for _, function := range allowed {
		imports = append(imports, wasi(function))
	}
	if err := checkImports(testModule(imports...)); err != nil {
		t.Fatalf("checkImports() = %v, want nil", err)
	}
	if err := checkImports(testModule()); err != nil {
		t.Fatalf("checkImports(no imports) = %v, want nil", err)
	}
}

func TestCheckImportsNamesEveryDeniedImport(t *testing.T) {
	tests := []struct {
		name   string
		module []byte
		want   []string
	}{
		{"filesystem", testModule(wasi("fd_write"), wasi("path_open"), wasi("fd_prestat_get")),
			[]string{"wasi_snapshot_preview1.fd_prestat_get", "wasi_snapshot_preview1.path_open"}},
		{"poll", testModule(wasi("poll_oneoff")), []string{"wasi_snapshot_preview1.poll_oneoff"}},
		{"socket", testModule(wasi("sock_recv")), []string{"wasi_snapshot_preview1.sock_recv"}},
		{"other module", testModule(testImport{module: "env", name: "fd_write"}), []string{"env.fd_write"}},
		{"memory import", testModule(testImport{module: wasiModule, name: "memory", kind: 2}),
			[]string{"wasi_snapshot_preview1.memory"}},
		{"allowed name as memory", testModule(testImport{module: wasiModule, name: "fd_write", kind: 2}),
			[]string{"wasi_snapshot_preview1.fd_write"}},
		{"function after denied functions", testModule(wasi("path_open"), wasi("sock_send"), wasi("fd_write")),
			[]string{"wasi_snapshot_preview1.path_open", "wasi_snapshot_preview1.sock_send"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var compileErr *CompileError
			if err := checkImports(test.module); !errors.As(err, &compileErr) {
				t.Fatalf("checkImports() = %v, want *CompileError", err)
			}
			for _, denied := range test.want {
				if !strings.Contains(compileErr.Diagnostics, denied) {
					t.Errorf("diagnostics %q do not name %s", compileErr.Diagnostics, denied)
				}
			}
		})
	}
}

// TestCheckImportsRejectsEveryOtherPreview1Function covers each wasi_snapshot_preview1 function outside the I1 allowlist.
func TestCheckImportsRejectsEveryOtherPreview1Function(t *testing.T) {
	denied := []string{"fd_advise", "fd_allocate", "fd_datasync", "fd_fdstat_set_flags", "fd_fdstat_set_rights",
		"fd_filestat_get", "fd_filestat_set_size", "fd_filestat_set_times", "fd_pread", "fd_prestat_get",
		"fd_prestat_dir_name", "fd_pwrite", "fd_readdir", "fd_renumber", "fd_sync", "fd_tell",
		"path_create_directory", "path_filestat_get", "path_filestat_set_times", "path_link", "path_open",
		"path_readlink", "path_remove_directory", "path_rename", "path_symlink", "path_unlink_file", "poll_oneoff",
		"proc_raise", "sock_accept", "sock_recv", "sock_send", "sock_shutdown"}
	for _, function := range denied {
		var compileErr *CompileError
		if err := checkImports(testModule(wasi(function))); !errors.As(err, &compileErr) ||
			!strings.Contains(compileErr.Diagnostics, wasiModule+"."+function) {
			t.Errorf("checkImports(%s) = %v, want a *CompileError naming it", function, err)
		}
	}
}

func TestCheckImportsRejectsMalformedModules(t *testing.T) {
	valid := helloModule()
	tests := map[string][]byte{
		"empty":             nil,
		"not wasm":          []byte("#!/bin/sh\necho hi\n"),
		"component version": append([]byte{0, 'a', 's', 'm', 0x0d, 0, 1, 0}, valid[len(wasmHeader):]...),
		"truncated":         valid[:len(valid)-3],
		"oversized section": append(append([]byte{}, wasmHeader...), importSectionID, 0xff, 0xff, 0xff, 0xff, 0x0f),
		"endless integer":   append(append([]byte{}, wasmHeader...), importSectionID, 0x80, 0x80, 0x80, 0x80, 0x80, 0x01),
	}
	for name, module := range tests {
		t.Run(name, func(t *testing.T) {
			var compileErr *CompileError
			if err := checkImports(module); !errors.As(err, &compileErr) {
				t.Fatalf("checkImports() = %v, want *CompileError", err)
			}
		})
	}
}

func TestULEB128Holds32Bits(t *testing.T) {
	largest := moduleReader{data: []byte{0xff, 0xff, 0xff, 0xff, 0x0f}}
	if value, err := largest.uleb128(); value != math.MaxUint32 || err != nil {
		t.Fatalf("uleb128() = %d, %v; want %d", value, err, uint32(math.MaxUint32))
	}
	tooLarge := moduleReader{data: []byte{0x80, 0x80, 0x80, 0x80, 0x10}}
	if value, err := tooLarge.uleb128(); !errors.Is(err, errMalformedSection) {
		t.Fatalf("uleb128() = %d, %v; want a malformed section", value, err)
	}
}
