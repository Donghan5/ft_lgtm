# Application Specification

Diagram: [`../architecture/application-flow-chart.mmd`](../architecture/application-flow-chart.mmd)
Related: [infrastructure.md](infrastructure.md) (deployment, ports, storage) ·
[observability.md](observability.md) (spans, metrics, logs, profiling)

## Status legend

| Tag | Meaning |
|---|---|
| **C** | Confirmed decision (present in the approved architecture diagrams or required by the subject) |
| **P** | Proposed solution, not yet approved for implementation |
| **V** | Requires Technical Validation before it can be treated as a capability |
| **D** | Deferred: not decided; no value exists in the source architecture |

Values marked **D** must not be filled in without a recorded decision.

## 1. Requirement coverage

| Subject requirement | Kind | Where specified |
|---|---|---|
| Selected technologies | — | §1.1 |
| Code editor, pre-loaded example, Run button, loading feedback, error display, output display, IPFS link | Mandatory | §2 |
| Receive code via API, compile to WASM, execute in WASI runtime, capture output | Mandatory | §3, §4, §5 |
| No network / no filesystem / memory / time / output limits | Mandatory | §5 |
| Upload source + output directory to IPFS, return link | Mandatory | §8 |
| Instrument all operations with OpenTelemetry | Mandatory | [observability.md](observability.md) |
| Polyglot Platform (Rust, C, Go, AssemblyScript) | Bonus | §4 |
| Social Sharing via short URLs | Bonus | §9 |
| Deep IPFS Integration (incl. content availability verification, decided 2026-12-09) | Bonus | §8.2, §8.3 and [observability.md §3.3](observability.md#33-deep-ipfs-integration) |
| Performance Profiling | Bonus | §10 and [observability.md §7](observability.md#7-profiling) |

### 1.1 Selected technologies

Status of every row: **C** (decision approved 2026-12-09).

| Concern | Selection | Consequence |
|---|---|---|
| Backend language | Go | Wasmtime is embedded through its Go bindings (cgo); see A8–A11 |
| Mandatory baseline guest language | C (clang + wasi-sdk) | Rust, Go and AssemblyScript are the Polyglot bonus (started 2026-12-16 before the mandatory part was validated, human decision: [milestones §5](../milestones.md)) |
| Frontend | React + TypeScript; editor: CodeMirror 6; build: Vite; styling: CSS Modules + CSS custom properties, no UI component library | Design constraints: `DESIGN.md` |
| WASI runtime | Wasmtime | Resolves A1 |
| Execution time enforcement | Wasmtime epoch interruption | Limits of the mechanism: A9, A10 |
| Kubernetes distribution | k3s | See [infrastructure.md §2](infrastructure.md#2-vm-and-cluster) |

## 2. Frontend

| Element | Behaviour | Status |
|---|---|---|
| Framework | React + TypeScript (§1.1) | C |
| Code editor | CodeMirror 6 (decision approved 2026-12-09) | C |
| Pre-loaded example | Example that demonstrates the selected language | C (subject) |
| Example selector | Successful, failing and limit-exceeding programs; catalog with expected results in `frontend/src/examples/` (`DESIGN.md` §4) | C (human decision 2026-12-15) |
| Reset, example description, sandbox limits, links to the Grafana dashboards | Restores the chosen example; the rest is static text and links (`DESIGN.md` §2, §4) | C (human decision 2026-12-23) |
| Language selector | C, Rust, Go, AssemblyScript | C |
| Run | Sends `POST /api/run` with source and language | C |
| Loading state | Shown from request start until response is parsed | C |
| Result handling | See §3.2; every outcome returns the user to the editor (repeat or retry) | C |

## 3. API contracts

### 3.1 Endpoints

| Endpoint | Purpose | Status |
|---|---|---|
| `POST /api/run` | Accept source code and language; compile, execute, share; return result | C |
| `GET /s/<short_id>` (bonus) | Resolve short URL to the IPFS directory (§9.3) | C |

Request and response bodies: §3.3. The response must carry the information elements below.

### 3.2 `POST /api/run` response semantics

| Outcome | Condition | Response must contain | Frontend display | Status |
|---|---|---|---|---|
| Success | Execution succeeded, IPFS upload succeeded, short URL created | output, CID / IPFS URL, short URL | Output, IPFS link, short URL | C |
| Partial success — IPFS upload failed | Execution succeeded, IPFS upload failed | output | Output plus sharing warning | C |
| Partial success — short URL unavailable | Execution and IPFS upload succeeded, short URL retries exhausted or storage error | output, CID / IPFS URL | Output, **IPFS link**, sharing warning | C |
| Failure — invalid request | Request validation failed or language unsupported | error details | Error details | C |
| Failure — service busy | No execution slot before wait timeout (§6) | error details | Error details | C |
| Failure — compilation error | Compilation failed or module incompatible (§4) | compiler diagnostics | Error details | C |
| Failure — runtime / resource limit | Non-successful exit, trap, or limit exceeded (§5) | error details and the output written before the failure (2026-12-13) | Error details and that output | C |
| Failure — internal error | Failure after admission that prevents successful execution and is not one of the above | error details | Error details | C |

The short URL conditions and fields belong to Social Sharing (bonus, §9), implemented 2026-12-16.

Failed executions are not uploaded to IPFS.

HTTP status codes (C, 2026-12-13). A compilation or runtime failure is a result about the user's program, not a failed
request, so it returns 200; 4xx and 5xx mean the request or the service failed. OpenTelemetry HTTP server conventions
mark only 5xx server spans as errors, so the HTTP error rate reflects service health and program results are counted by
the execution counter.

| Outcome | Status |
|---|---|
| Success, partial success, compilation error, runtime / resource limit | 200 |
| Invalid request | 400; 413 above the body cap (§3.3); 415 when `Content-Type` is not `application/json`; 405 for another method |
| Service busy | 503 with `Retry-After: 1` |
| Internal error, including the HTTP request timeout (§6.1) | 500 |
Response outcomes are not execution-counter outcomes; their classification is defined only in
[observability.md §2.2](observability.md#22-execution-counter-policy).

### 3.3 Request and response bodies

Status: **C** (2026-12-13). JSON, UTF-8.

Request (`Content-Type: application/json`); unknown fields are rejected as an invalid request:

```json
{ "language": "c", "source": "#include <stdio.h>\n..." }
```

`language` is `c`, `rust`, `go` or `assemblyscript` (C, 2026-12-16).

Response; a field is absent when it does not apply. Success:

```json
{
  "outcome": "success",
  "run":   { "exit_code": 0, "limit": null, "trap": null,
             "stdout": "hello, world\n", "stderr": "", "truncated": false },
  "share": { "cid": "bafy...", "ipfs_url": "http://ipfs.lgtm.local/ipfs/bafy...",
             "short_url": "http://lgtm.local/s/0aB9zZ4xYk" }
}
```

Other outcomes carry these fields instead of `share`:

| Outcome | Fields |
|---|---|
| `partial_success` | `run`, `warning`; `share` without `short_url` too when only the short URL failed |
| `compile_error` | `compile` |
| `runtime_error` | `run` (output written before the failure) |
| `invalid_request`, `busy`, `internal_error` | `error` |

| Field | Values |
|---|---|
| `outcome` | `success`, `partial_success`, `invalid_request`, `busy`, `compile_error`, `runtime_error`, `internal_error` (one per row of §3.2; the two partial rows share `partial_success` and differ by `warning`) |
| `run.limit` | `time`, `memory`, `output` or `null`; set only with `runtime_error` |
| `run.trap` | Trap kind when the guest trapped for a reason other than a limit, else `null` |
| `run.stdout`, `run.stderr` | Guest output; invalid UTF-8 (including a character split by the 10 kB cap) is replaced by U+FFFD. The IPFS upload keeps the raw bytes |
| `compile.diagnostics` | Compiler output as text (S3 applies). A structured `markers` field for per-line editor markers may be added later without changing this one |
| `warning` | `ipfs_upload_failed`, `short_url_unavailable` |
| `share.short_url` | `http://lgtm.local/s/<short_id>`, built from a configured base address, never from the request's `Host` (C, 2026-12-16) |
| `error` | Fixed message per outcome, plus `trace_id` for an internal error ([`rules/security.md`](../../rules/security.md) S2) |

Size caps ([`rules/security.md`](../../rules/security.md) S1): source 64 KiB, measured after JSON decoding; request body
512 KiB. JSON escaping can grow a source up to six times (`\u0000` for one control byte), so every source under the
source cap fits under the body cap.

## 4. Compilation

| Item | Specification | Status |
|---|---|---|
| Interface | One common compiler interface; one strategy per language (C, Rust, Go, AssemblyScript), selected from the request language | C |
| Isolation | Compiler runs as an isolated process inside a per-request temporary workspace; fixed argv, environment allowlist, resource limits, Landlock: [`rules/security.md`](../../rules/security.md) §1 | C (2026-12-09; Landlock 2026-12-11) |
| Compiler limits | CPU, memory, wall time, process count; configured independently of WASI runtime limits. CPU 15 s, memory (`RLIMIT_DATA`) 1 GiB, file size 16 MiB, open files 64, processes and threads 128; wall time: §6.1. 4 concurrent builds exceed 64 when `wasm-ld` starts one thread per CPU, so the link runs with `-Wl,--threads=1`. The backend pod peaked at 61 tasks under 4 concurrent requests (MS7 measurement, fresh VM, 2026-12-14), so the limit is about twice that peak | C (initial, 2026-12-11; `--threads=1` and the raise approved 2026-12-13; 128 decided 2026-12-14) |
| Output check | Module must target the expected WASM target and import only allowed WASI functions; otherwise → compilation error naming the denied import. Allowlist: [`rules/security.md`](../../rules/security.md) I1 (list confirmed for C, 2026-12-10) | C (2026-12-09) |
| Toolchain (C) | wasi-sdk 34.0, target `wasm32-wasip1`; compile and link as separate steps ([`rules/security.md`](../../rules/security.md) S3); the link step runs `wasm-ld` directly, not through the clang driver, so a killed link leaves no zombie (R3, §4.2). Link arguments are derived from `clang -###` when the backend image is built, and a test checks that the module matches a clang-driver link; linker stack size 1 MiB, inside the 10 MB memory limit; `clock()` enabled through the wasi-libc process-clock emulation. `signal.h` and `setjmp.h` are not supported | C (2026-12-10; direct `wasm-ld` link 2026-12-11) |
| Toolchain (Rust) | `rustc` 1.100.1, target `wasm32-wasip1`, edition 2024, called directly: no cargo and no crates. rustc starts its own linker `rust-lld`; after a failed or killed step the backend kills and reaps the process group, so no zombie linker stays (R3) | C (2026-12-16) |
| Toolchain (Go) | Standard Go 1.27.5 (`wasip1/wasm`), `compile` and `link` called directly against a precompiled standard library; no modules. The image build patches four WASI imports that I1 denies (`backend/toolchains/go/wasi-imports.patch`): `poll_oneoff` becomes a busy wait, so `time.Sleep` uses CPU and stays under the execution limit; the other three return errors. `internal/` packages are not offered. TinyGo, which the subject suggests, took 6-20 s per build and kept three denied imports (PoC) | C (2026-12-16) |
| Toolchain (AssemblyScript) | `asc` 0.28.21 on Node.js 26.15.0. `@assemblyscript/wasi-shim` 0.1.0 replaces the globals that need a JavaScript host. Accepted risk: the shim was last modified on npm in 2022. Node runs with `--liftoff-only --v8-pool-size=1`: without them the slowest of 4 concurrent builds took 12.6 s of the 15 s limit | C (2026-12-16) |

### 4.1 A2 PoC observations for C (2026-12-10)

Code: `poc/a2-toolchain/` at commit `31f011c` (removed 2026-12-15, TS22). Versions: wasi-sdk 34.0
(clang 23.1.0), Wasmtime CLI 51.0.1, target `wasm32-wasip1`, project VM. Not covered: the Go bindings and the backend container.

| Item | Observation |
|---|---|
| Ordinary programs | 12 samples at `-O0` and `-O2` import only functions in I1 and run with no preopens under a 10 MB memory cap; `fd_prestat_*` appears only when a filesystem function is used |
| Forbidden programs | File, sleep / poll, socket receive and hand-declared imports are caught by the import check; `fork`, `socket` and unresolved symbols fail to build. `pthread_create` passes the check but only returns an error at run time |
| Imports observed | `fd_write`, `fd_read`, `fd_close`, `fd_seek`, `fd_fdstat_get`, `proc_exit`, `args_get`, `args_sizes_get`, `environ_get`, `environ_sizes_get`, `clock_time_get`, `random_get`, `sched_yield` |
| Stack | The default stack traps on a 400 kB local array and on recursion 5000 deep; both run with `-z stack-size=1048576`, which leaves about 9 MB of heap under the 10 MB cap |
| Memory | A 20 MB static array is refused at instantiation; a 20 MB `malloc` returns `NULL` |
| Standard library gaps | `clock()` and `signal.h` fail to build without the wasi-libc emulation flags; `setjmp.h` needs wasm exception handling |
| Diagnostics | Toolchain paths and `/tmp/main-*.o` linker paths appear in diagnostics, so B3 alone does not satisfy S3. Separate compile and link steps remove the `/tmp` paths; toolchain header paths remain and must be stripped |

### 4.2 B5 PoC observations (2026-12-11)

Results: [`../poc/landlock.md`](../poc/landlock.md) (code removed 2026-12-15, TS22). Versions: Linux 6.8.0-86 (Landlock ABI 4), k3s v1.37.3, wasi-sdk 34.0, Go 1.27.5,
`golang.org/x/sys` v0.50.0, in a pod under the K1 security context. Not covered: the toolchain inside the backend image.

| Item | Observation |
|---|---|
| File leaks | Without Landlock, `#include`, `#embed` and `.incbin` each leak other workspaces and backend-readable files (also through `../` and `/proc/<pid>/root`); with Landlock none does |
| Ordinary builds | 34 sources give identical modules, diagnostics and exit codes with and without Landlock; median compile and link time differs by about 2 ms of 125 ms |
| Limits | 34 sources build identically under the §4 resource limits (the 15 s wall deadline was not tested), and three resource-exhausting sources are stopped |
| Linking through clang | Killing the process group leaves a `wasm-ld` zombie unless PID 1 reaps it (5 of 5 kills), which would exhaust `RLIMIT_NPROC`. Running `wasm-ld` directly leaves none and gives identical modules |
| Crash output | A crashing clang prints its command line with toolchain paths, even with `-fno-crash-diagnostics` ([`rules/security.md`](../../rules/security.md) S3) |

### 4.3 Polyglot PoC observations (2026-12-16)

Results: [`../poc/polyglot.md`](../poc/polyglot.md). Project VM, containers with 4 CPUs.

| Item | Observation |
|---|---|
| Landlock and limits | All three toolchains build under the B5 rules and the §4 limits; rustc also needs to create and remove directories inside its workspace |
| Go module start | Go modules are 2-6 MB. With Cranelift, one start took 1.2-2.4 s, but four at once took 16-40 s against the 5 s initialization timeout; single-threaded Cranelift still took 4-11 s |
| Winch | Four concurrent starts took 0.6-1.2 s, inside the 256 MB child limit. Outcomes, traps and the time limit matched Cranelift on every guest tried |
| Deployed backend pod | 16 runs in groups of four: peak memory 628 MB, peak 61 tasks, no zombie |

## 5. Sandbox restrictions (WASI runtime)

One sandbox configuration is shared by all languages. No capability is granted unless listed.

| Restriction | Value | Status |
|---|---|---|
| Network access | Disabled | C |
| Filesystem access | Disabled (no preopened directories) | C |
| Memory | 10 MB | C |
| Execution time | 5 s, enforced by Wasmtime epoch interruption (§6.1) | C |
| Output size | 10 kB (10,240 bytes, 2026-12-11), shared cap across stdout + stderr | C |
| Limit exceeded | Terminate execution → runtime / resource-limit error | C |
| WASI runtime | Wasmtime, embedded via Go bindings | C (2026-12-09) |
| Module compiler | Winch, single-threaded, for every language (§4.3). The Go binding has no constant for it, so `internal/wasm` passes the value of `wasmtime/config.h` and a test detects a change. Winch does not support every WebAssembly proposal; a module that needs one fails as an internal error | C (2026-12-16; replaces Cranelift) |
| Memory exhaustion | `limit: memory` is reported when the module is refused at instantiation. A guest that runs out while growing sees a failed allocation and ends its own way: C gets `NULL`, Rust and AssemblyScript trap `unreachable`, Go exits with code 2. It is not guessed from text or exit codes | C (2026-12-16) |
| Process isolation | Module compilation, instantiation and guest execution run in one child process per request, so they can be killed together | C (2026-12-10) |
| Child process memory | 256 MB, `RLIMIT_DATA` set by the child before it compiles the module; separate from the 10 MB guest limit. Thread stacks count against it: the backend lowers the soft `RLIMIT_STACK` that its processes inherit to 8 MB, and the child runs with `GOMAXPROCS=2` and `TOKIO_WORKER_THREADS=1` (human decision 2026-12-22) | C (initial, 2026-12-10) |
| Output cap enforcement | The 10 kB cap must be enforced while output is written, not after the guest exits | C; mechanism: A8 |
| Clock and randomness | `clock_time_get` and `random_get` use the host clock and host randomness; runs are not deterministic, so the same source may produce different output | C (2026-12-13) |
| Imports and runtime configuration | `poll_oneoff`, `path_*`, `fd_prestat_*`, `fd_readdir`, `sock_*` denied at the import check; no inherited stdin / environment / arguments; profiling never changes this configuration: [`rules/security.md`](../../rules/security.md) §2 | C (2026-12-09) |

## 6. Concurrency and resource lifecycle

| Stage | Rule | Status |
|---|---|---|
| Admission | Validate request and language **before** acquiring a slot | C |
| Slot | Bounded semaphore in the API server; acquisition wait per §6.1 (initial value: immediate rejection) | C; 4 slots (initial, 2026-12-13). Worst case per slot: 1 GiB compiler + 256 MB Wasm child. `RLIMIT_NPROC` counts every process and thread of the backend UID; with single-threaded linking the pod peaked at 61 tasks under 4 concurrent builds; the limit is 128 (§4, 2026-12-14) |
| Busy | Timeout → "service busy" response; no slot held, no workspace created | C |
| Workspace | Created after slot acquisition; holds source and build artifacts | C |
| Cleanup | On every path after slot acquisition (compilation error, runtime error, IPFS failure, short URL success or failure): delete workspace and release slot **before** building the response. A killed process cannot do so, so the backend deletes the workspaces left in its root when it starts (2026-12-25) | C |
| Background work | Availability verification (§8.2, bonus) runs as a bounded background task outside the response path | C; independent of the execution slots: at most 4 at once, a fifth is not queued and is recorded as `skipped` (human decision 2026-12-19, `docs/milestones.md` §5.4) |
| Replicas | Single backend replica; the semaphore is process-local | C — see [infrastructure.md §3](infrastructure.md#3-workloads) |

### 6.1 Timeouts

Single source for timeout values. Status: **C (initial, 2026-12-09)** — initial values to be revised after measurement.
The values are set in `backend/cmd/server/config.go` and passed to the packages as configuration; changing one needs a new
build.

| Timeout | Initial value | Purpose | On expiry |
|---|---:|---|---|
| Admission (slot wait) | 0 — reject immediately | Prevent unbounded waiting | Service busy (§3.2) |
| Compilation | 15 s | Bound compiler resource usage | Compilation error |
| Runtime initialization | 5 s | Bound WASM preparation (child start, module compilation) | Internal error; the child process (§5) is killed (A10) |
| WASI execution | 5 s | Bound user code execution (subject), including instantiation, which can run the guest start section (2026-12-10) | Runtime / resource-limit error |
| IPFS upload | 5 s | Bound external dependency latency | Partial success (upload failed) |
| Short URL generation (bonus) | 1 s | Bound the whole stage, retries included (C, 2026-12-16) | Partial success (short URL unavailable) |
| Short URL resolution (bonus) | 1 s | Bound the lookup of `GET /s/<short_id>` (C, 2026-12-16) | 503 (§9.3) |
| HTTP request (`POST /api/run`) | 35 s | Bound the whole synchronous request, reading the body included | Internal error |
| Availability verification (bonus) | 180 s | Bound the asynchronous provider discovery (human decision 2026-12-19, MS12 PoC `docs/poc/deep-ipfs.md`) | Verification failure recorded |

| Rule | Status |
|---|---|
| Sum of stage timeouts (15 + 5 + 5 + 5 s, plus 1 s with short URLs) stays below the HTTP request timeout | C |
| Ingress, backend HTTP server write timeout and frontend request timeout must each exceed the HTTP request timeout. Each outer layer outlasts the inner one, so the most specific error reaches the user: request 35 s < server write 40 s < ingress 45 s < frontend 50 s | C; ingress 45 s (2026-12-12); server write 40 s and frontend 50 s (2026-12-13) |
| Other backend HTTP server timeouts: `ReadHeaderTimeout` 5 s, `ReadTimeout` 10 s (512 KiB body), `IdleTimeout` 60 s. `WriteTimeout` does not cancel the handler; the 35 s request context does. Shutdown: requests in progress get 35 s, are then cancelled and awaited for 3 s, and the telemetry flush gets 5 s, together below the 45 s termination grace period (2026-12-25) | C (initial, 2026-12-13) |
| SQLite busy timeout for short URL generation: 250 ms | C (A11, 2026-12-16) |
| Pins left on the IPFS node after an upload timeout | Left in place; the timeout is recorded (span error, counter, log) and listed as a residual risk ([`rules/security.md`](../../rules/security.md) §9). C (A12, 2026-12-13) |

## 7. Error handling

| Failure | Handling | Affects response? |
|---|---|---|
| Invalid request / unsupported language | Reject before slot | Yes — failure |
| Slot wait timeout | Reject, no slot held | Yes — failure |
| Compilation or module incompatibility | Cleanup → failure | Yes — failure |
| Runtime failure / resource limit | Terminate → cleanup → failure | Yes — failure |
| Internal failure after admission | Cleanup → failure | Yes — failure |
| IPFS upload failure | Keep output; skip short URL | Partial success |
| Short URL retries exhausted or storage error | Keep output, CID, IPFS URL | Partial success |
| Availability verification timeout / failure | Recorded only | No |
| Profiling failure (bonus) | Profile discarded, status attribute on the execution span and a warning log (§10) | No |

## 8. IPFS integration

### 8.1 Upload

| Item | Specification | Status |
|---|---|---|
| Trigger | Only after successful execution | C |
| Content | One directory containing the source code and the execution output | C |
| Operation | Upload and pin the directory through the IPFS node RPC API (cluster-internal) | C |
| Trace context | Active trace context injected into the RPC request | C |
| Code identifier | Resulting CID recorded in the trace as an additional identifier ([observability.md §3.4](observability.md#34-source-code-identification)) | C |
| Link | `ipfs.lgtm.local/ipfs/<CID>`; same CID must resolve on public gateways | C (subject) |
| File names inside the directory | `main.c`, `main.rs`, `main.go` or `main.ts` (the source name of the language strategy, as in the compiler workspace), `stdout.txt`, `stderr.txt`; all three always present, possibly empty; raw bytes; a truncated output is uploaded truncated; no metadata file (S5) | C (2026-12-13) |
| Public reachability | Node must be reachable from the public IPFS network; NAT limits must be explained at evaluation | C (subject); see [infrastructure.md §6](infrastructure.md#6-ipfs-network-exposure-and-verification-peer-isolation) |

### 8.2 Content availability verification

Part of Deep IPFS Integration (bonus); implemented when that bonus starts (decided 2026-12-09). The mandatory
public-gateway requirement is validated by the manual external check ([infrastructure.md §6](infrastructure.md#6-ipfs-network-exposure-and-verification-peer-isolation)).

| Item | Specification | Status |
|---|---|---|
| Trigger | Bounded background task started only after the directory upload and pin succeeded | C |
| Steps | Record start time → provider discovery via the independent peer, repeated until the IPFS node's peer ID is returned or the bound (§6.1) expires; a failed query or lookup of the IPFS node's peer ID is repeated too. One query is bounded at 20 s and followed by a pause of 2 s. No content retrieval: a fresh CID has no other holder, so retrieval needs a connection to the IPFS node | C (human decision 2026-12-19, MS12 PoC `docs/poc/deep-ipfs.md`) |
| Trace context | Propagated with each provider discovery RPC; telemetry in [observability.md §3](observability.md#3-traces) | C (human decision 2026-12-19, MS12 PoC `docs/poc/deep-ipfs.md`) |
| Result | IPFS node found as provider before timeout (§6.1) → record provider discovery latency; timeout or failure → record verification failure | C (human decision 2026-12-19, MS12 PoC `docs/poc/deep-ipfs.md`) |
| Isolation | Never changes the execution result or the API response | C |
| Bound | Background task is bounded: at most 4 at once, never queued, 180 s each | C (human decision 2026-12-19, `docs/milestones.md` §5.4) |
| Peer | Independent Kubo peer with no connection to the IPFS node before discovery completes and no in-cluster path to it | C — see [infrastructure.md §6](infrastructure.md#6-ipfs-network-exposure-and-verification-peer-isolation) |
| Meaning of measured latency | Public provider discovery latency: the time until an independent peer finds the IPFS node as a provider through public routing (the DHT and the delegated HTTP router). Not retrieval time, not global propagation time — single source for this question: A7 | C (human decision 2026-12-19, MS12 PoC `docs/poc/deep-ipfs.md`) |

### 8.3 Deep IPFS Integration (bonus)

Linking Kubo internal spans to application traces relies on Kubo accepting propagated trace context and exporting
its own spans. Both are version-specific: C for Kubo v0.43.2 (DI1–DI5 pass 2026-12-19, `docs/validation.md` §3); a Kubo
upgrade repeats the check. Telemetry details: [observability.md §3.3](observability.md#33-deep-ipfs-integration).

## 9. Short URLs (bonus)

### 9.1 Generation

| Item | Specification | Status |
|---|---|---|
| Trigger | After successful IPFS upload (requires CID) | C |
| ID | Random short ID: 10 characters of Base62 (`0-9A-Za-z`, about 59.5 bits) from `crypto/rand` | C (2026-12-16) |
| Persistence | SQLite table mapping short ID → full CID with a `UNIQUE` constraint on the short ID | C |
| Collision | `UNIQUE` violation → regenerate while retries remain: 3 retries after the first attempt. Any other storage error fails at once | C (2026-12-16) |
| Failure | Retries exhausted, storage error, or an insertion that succeeds after the bound (§6.1; its mapping stays) → short URL unavailable (partial success, §3.2) | C |
| Format | `lgtm.local/s/<short_id>` | C |
| Repeated requests | No idempotency key or deduplication: each Run creates a new short ID, even for the same source | C (2026-12-13) |
| Alongside the CID | The short URL is added next to the CID, never in its place: the response keeps `cid` and `ipfs_url`, and the page keeps the CID and both gateway links, so the redirect target (§9.3) can be checked against the CID shown | C (human decision 2026-12-15) |

### 9.2 Persistence

SQLite file on a persistent volume; implies single writer replica. See [infrastructure.md §5](infrastructure.md#5-persistent-storage).
When the store cannot be opened at startup, the backend still starts: runs and IPFS uploads work, short URLs are unavailable
(partial success, `503` on resolution) and the store is opened again later (C, 2026-12-16).

### 9.3 Resolution — `GET /s/<short_id>`

| Condition | Response |
|---|---|
| Short ID format invalid | `404 Not Found` (no database query) |
| Mapping not found | `404 Not Found` |
| Storage error | `503 Service Unavailable` |
| Mapping found, but the stored CID fails re-validation ([`rules/security.md`](../../rules/security.md) S4) | `503 Service Unavailable`, no `Location`; a storage error, counted as `error` (2026-12-16) |
| Mapping found | `302 Found`, `Location: ipfs.lgtm.local/ipfs/<full_CID>`; the existing IPFS gateway serves the directory |

Status: C.

## 10. Profiling lifecycle (bonus)

Design: **C** (human decision 2026-12-22, `docs/milestones.md` §6.1). PF1–PF6 pass in the
backend image and in the product (2026-12-23, [`rules/testing.md` §6.2](../../rules/testing.md#62-performance-profiling-pinned-wasmtime-version)).

| Stage | Rule | Status |
|---|---|---|
| Enablement | Global setting of the backend, on unless `LGTM_PROFILING` is `off`. Off: no profiler, no counters in the module, the epoch trap of §5 | C |
| Compilation | On: C, Rust and AssemblyScript modules get allocation counters, without an added import; function names are kept (Go: linked without `-s`) | C, toolchain changes included (human decision 2026-12-23): `toolchains/c/allocations.c`, linked with `--wrap` into C and Rust; a copy of the AssemblyScript runtime with counters |
| Collection | In the child process, during guest execution, every 10 ms. The epoch callback that samples also enforces the 5 s limit, and the parent's kill stays (§5, §6.1). Sampling stops once it has added 32 MB to the child's data segment or less than 32 MB of its limit is left (reserve: human decision 2026-12-22); the guest goes on | C, both values included (human decision 2026-12-23) |
| Finalisation | After every outcome that the child reports: success, trap, time or output limit. A module refused at instantiation, an initialization timeout or a killed child has no profile; a child killed after the 5 s limit reports a lost one | C |
| Transfer | The child returns the raw profile next to its report, through a bounded channel of its own. The parent parses it: parsing in the child exceeded its memory limit in the PoC. Bounds: 8 MiB, and 1 s after the report | C, bounds included (human decision 2026-12-23) |
| Export | As attributes of the execution span, before it ends ([observability.md §7](observability.md#7-profiling)); no profile is stored | C |
| Failure | Profile discarded, status attribute and warning log. The result, the response, the execution counter and the status of the span do not change, also when the child fails after its report | C |

This table is the single source for profiling failure isolation.

## 11. Open questions

| # | Question | Status |
|---|---|---|
| A1 | Which WASI runtime is used | Resolved → Wasmtime (§1.1) |
| A2 | Toolchains, WASM targets and versions per language, including AssemblyScript WASI bridging | C: resolved → §4, §4.1 (C, 2026-12-10), §4.3 (Rust, Go, AssemblyScript, 2026-12-16) |
| A3 | `POST /api/run` schema and HTTP status mapping. Requirements from `DESIGN.md`: distinguish limit types (time, memory, output) and runtime exit code; stdout and stderr separately with a truncation flag; diagnostics in a form that does not preclude per-line editor markers | C: resolved → §3.2, §3.3 (2026-12-13) |
| A4 | Slot count, verification bound, short ID length and retry limit (timeouts resolved → §6.1) | Slot count C: 4 (§6, 2026-12-13); short ID length and retry limit C: 10 characters, 3 retries (§9.1, 2026-12-16); verification bound C: at most 4 at once, never queued; 180 s each (§6.1, human decision 2026-12-19) |
| A5 | Code identifier in traces for executions that never produce a CID | Resolved → [observability.md §3.4](observability.md#34-source-code-identification) |
| A6 | Guest profiling feasibility and overhead within the 5 s / 10 MB limits. PoC on a school computer (2026-12-22, `docs/poc/profiling.md`): the Go binding does not expose the guest profiler, its C API works through cgo; repeated in the backend image with the four languages, PF1–PF5 pass (2026-12-22) | C: resolved → feasible; PF1–PF6 pass in the product (§10, human decision 2026-12-23) |
| A7 | Whether availability latency measured from the in-cluster peer reflects public-network propagation | C: resolved → the peer measures public provider discovery, not retrieval (§8.2) (human decision 2026-12-19, MS12 PoC `docs/poc/deep-ipfs.md`) |
| A8 | How the Wasmtime Go bindings enforce the 10 kB output cap during writes | C: resolved → the host replaces `fd_write` with its own implementation, which counts bytes across stdout and stderr and traps beyond the cap ([`../poc/wasmtime-go.md`](../poc/wasmtime-go.md), tested with 10 kB as 10,240 bytes; status approved 2026-12-11) |
| A9 | Whether epoch interruption terminates a guest blocked in a host call; otherwise an outer wall-clock watchdog is required | C: resolved → epochs do not interrupt a blocked host call, but no tested call of the 14 imports allowed by [`rules/security.md`](../../rules/security.md) I1 blocked in the §5 configuration (stdin not inherited, `fd_write` replaced as in A8): every tested loop, 12 at a time included, ended within 5.3 s. No separate watchdog: the parent process kills a child that misses its deadline (§5). Re-test if I1, A8 or the stdin setting changes ([`../poc/wasmtime-go.md`](../poc/wasmtime-go.md), not tested in the backend container; status approved 2026-12-11) |
| A10 | How the runtime initialization timeout is enforced, since host-side module compilation is not covered by epoch interruption | C: resolved → run in a child process and kill it on expiry (§5, 2026-12-10) |
| A11 | SQLite busy timeout for short URL generation | C: 250 ms (§6.1, 2026-12-16) |
| A12 | Handling of pins created by an IPFS upload that timed out on the backend side. MUST be decided before the IPFS upload stage is implemented (human request 2026-12-09) | C (2026-12-13): pins are left; no cleanup. Validated 2026-12-14 and kept after review (human, 2026-12-14): (Kubo v0.43.2, 100 MB adds through the PoC node): a client that disconnects after the body is sent does not stop the add, and the content is pinned; a disconnect during the body upload leaves nothing pinned |
