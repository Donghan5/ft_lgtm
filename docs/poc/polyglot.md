# Polyglot PoC (2026-12-16, agent run)

Question: can Rust, Go and AssemblyScript guests be built under the compiler limits (`application.md` §4) and run in the
unchanged sandbox? The PoC code was removed after the implementation (TS22); its parts live on in `backend/toolchains/` and
`backend/cmd/server/polyglot_integration_test.go`.

| Toolchain | Build time, one run each | Denied imports (I1) | Run in the product sandbox |
|---|---|---|---|
| Rust 1.100.1, `wasm32-wasip1` (sysroot 705 MB) | 0.4-1.2 s | none; file access adds `path_open` and others | passes, 0.1-0.2 s |
| Go 1.27.5 `compile` + `link`, precompiled std (173 MB), WASI imports patched | 0.3-0.7 s | unpatched: `poll_oneoff`, `fd_prestat_get`, `fd_prestat_dir_name`, `fd_fdstat_set_flags`; patched: none | passes, about 0.8 s |
| TinyGo 0.45.0 (about 1.5 GB with its Go) | 6-20 s against the 15 s limit | `poll_oneoff`, `fd_prestat_get`, `fd_prestat_dir_name`; the link stubs tried did not remove them | not run |
| AssemblyScript 0.28.21 + `@assemblyscript/wasi-shim` 0.1.0 (104 MB, plus Node 146 MB) | 1.3-2.9 s | none | passes, about 0.02 s |

- Go patch: `poll_oneoff` becomes a busy wait, so `time.Sleep` uses CPU until the 5 s limit; the others return errors.
- A Go guest importing `encoding/json` (4.3 MB module) aborts the Wasm child at the 256 MB data limit. It passes at 320 MB and
  above. Only that module was measured, so 320 MB is not a proven upper bound.
- Guests that exhaust the 10 MB memory do not report the memory limit: Rust and AssemblyScript end as trap `unreachable`, Go as
  exit code 2. An AssemblyScript `abort` ends as trap `unknown`.
- `wasi-shim` was last modified on npm in 2022.

## Second round: product helper, Landlock, 4 CPUs (2026-12-16, agent run)

Trimmed toolchains: Rust 473 MB, AssemblyScript with Node 249 MB, Go 173 MB. The guests were built through `compiler.runStep`
with Landlock and the rlimits.

| Item | Observation |
|---|---|
| Landlock | All three build. `include_str!` of `/proc/self/environ` and `/etc/hostname` is denied; `go:embed` and an import outside the workspace fail |
| Extra access | Rust ran with directory creation and removal inside its workspace and `TMPDIR` set to it. Node needs `OPENSSL_CONF=/dev/null` and `libatomic.so.1` |
| Host paths | The Go compiler and panics print the workspace path unless `-trimpath` is set |
| Peak memory of one compiler process | 248 MB (AssemblyScript), 114 MB for Rust and Go |
| 4 concurrent builds, slowest | Rust 0.6 s, Go 0.2 s, AssemblyScript 12.6 s; with `--liftoff-only --v8-pool-size=1` a round of four took 4.5 s instead of 14.9 s |
| Time limit | Rust, Go (`time.Sleep`) and AssemblyScript loops stop at 5 s |

Wasm child start, total time of one run in ms (init limit 5 s). `json` imports `encoding/json`; `heavy` adds gzip, xml, big, regexp.

| Wasmtime compiler | fmt x1 | json x1 | heavy x1 | fmt x4 | json x4 | heavy x4 |
|---|---|---|---|---|---|---|
| Cranelift, parallel (product before 2026-12-16) | 1234 | 2064 | 2356 | 16343 | 31237 | 39687 |
| Cranelift, single-threaded | 3320 | 6003 | 7607 | 4218 | 7530 | 10674 |
| Cranelift without optimisation, single-threaded | 2848 | 4720 | 6208 | 3776 | 6566 | 8234 |
| Winch, single-threaded | 545 | 915 | 1117 | 601 | 1037 | 1240 |

- With the product's Cranelift settings and 3 busy guests, one Go start took 5.8-11.4 s, so starting one module at a time does not help.
- Winch passes `json` and `heavy` at the present 256 MB child limit. Outcomes, traps and the time limit matched Cranelift on every guest.
- A sieve in Rust took 242 ms with Winch and 292 ms with single-threaded Cranelift, start included (one run each).
- The Go binding has no Winch constant; the PoC passed `wasmtime.Strategy(2)`, the value in `wasmtime/config.h`.

Covered later by the implementation: C guests with Winch, the orphaned linker of a killed `rustc` (it does stay a zombie unless
reaped) and the final image (561 MB compressed, 446 MB since unused toolchain files are left out).
