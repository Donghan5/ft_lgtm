# Clean Architecture Rules

Package boundaries, dependency direction, ports and error translation for the Go backend, plus the single frontend
boundary. Rule levels: **MUST** / **SHOULD** / **MAY**. Enforcement status: §8. Code-level rules (R*, E*, J*, F*):
`rules/clean-code.md`. YAGNI and scope: `AGENTS.md` §4.

The backend is one Go binary with two rings: a core (`internal/run`) and adapters around it. There is no separate
domain package and no generic repository, factory or DI framework.

## 1. Package layout and dependency direction

| Package | Responsibility | May import | MUST NOT import |
|---|---|---|---|
| `cmd/server` | Composition root (§5): configuration, OTel SDK and exporters, wiring | Every package below | — |
| `internal/httpapi` | Delivery: routing, form validation (§4), `Outcome` → HTTP status and JSON, the single top-level `recover` (R8) | `internal/run`, `net/http`, OTel API and HTTP instrumentation | Adapters, OTel SDK |
| `internal/run` | Core: pipeline `run`, `Result` / `Outcome`, port interfaces and error kinds, classify (§3), short URL resolve | Standard library except `net/http` and `database/sql`; OTel API | `internal/httpapi`, adapters, Wasmtime, SQLite driver, Kubo / HTTP clients, OTel SDK, anything requiring cgo |
| `internal/compiler` | Compiler port: one strategy per language, process group lifecycle (R3) | `internal/run`, `os/exec` | Other adapters |
| `internal/wasm` | WASI runtime port: Wasmtime; the only package that imports cgo | `internal/run`, Wasmtime Go bindings | Other adapters |
| `internal/ipfs` | IPFS upload port: Kubo RPC, trace context injection | `internal/run`, HTTP client, OTel propagation | Other adapters |
| `internal/verify` | Verifier port (Deep IPFS bonus, P2): verification peer RPC (provider discovery), trace context injection | `internal/run`, HTTP client, OTel propagation | Other adapters |
| `internal/shorturl` | Short URL store port: SQLite | `internal/run`, `database/sql`, SQLite driver | Other adapters |

- MUST: dependencies point inward. Adapters and `internal/httpapi` import `internal/run`; `internal/run` imports none of them.
- MUST: adapters never import each other; they are connected only in `cmd/server`.
- Import cycles are rejected by the Go compiler; no extra rule.

## 2. Ports

The core owns every port interface, its input / output types and its error kinds (consumer-defined interfaces).

| Port | Adapter | Concrete justification |
|---|---|---|
| Compiler | `internal/compiler` | Per-language strategy (`application.md` §4, **C**); R7 failure injection |
| WASI runtime | `internal/wasm` | cgo isolation; R7 failure injection (trap, time / memory / output limit) |
| IPFS upload | `internal/ipfs` | R7 failure injection (upload failure → partial success) |
| Verifier (Deep IPFS bonus) | `internal/verify` | Test that verification failure never changes the outcome (`application.md` §8.2) |
| Short URL store | `internal/shorturl` | R7 failure injection (collision, storage error → partial success) |

| ID | Rule | Level |
|---|---|---|
| P1 | A new port requires a concrete justification: failure injection for a required test, or isolation of cgo / infrastructure from the core. Replaceability alone is not a justification | MUST |
| P2 | A port belonging to a bonus feature (e.g. short URL store, Verifier) is created when that feature starts, not earlier (`AGENTS.md` §4). No port or hook for **P** / **V** features such as profiling | MUST |
| P3 | Port signatures use only core types and the standard library; no library type (Wasmtime, SQLite, Kubo, `net/http`) crosses a port | MUST |
| P4 | Ports are synchronous. Background work (availability verification) is started and bounded by the core (R5); the Verifier call itself is synchronous. Bound: at most 4 at once, never queued, 180 s each (A4, `application.md` §6.1, 2026-12-19) | MUST |

## 3. Error translation

| Step | Location | Rule |
|---|---|---|
| ① Library error → core error kind | Each adapter, at its boundary | Map Wasmtime traps and epoch interruption, compiler failures, Kubo errors and SQLite `UNIQUE` violations to error kinds defined in the core (e.g. time / memory / output limit, `*CompileError{Diagnostics}`, short ID collision). Adapters do not decide outcomes |
| ② Core error kind → `Outcome` | One classify function in `internal/run` (= E4) | `errors.Is` / `errors.As` only. IPFS upload and short URL failures → partial success. Unclassifiable error → `run` returns it as `error` |
| ③ `Outcome` → HTTP status and body | `internal/httpapi` | Mapping values: `application.md` §3.2, §3.3 |

- MUST: a compilation failure is the typed error `*CompileError` carrying diagnostics, not a separate return value.
- MUST: verification failures never reach classify; they are recorded only (`application.md` §7).

## 4. Admission

| Check | Location | Result on failure |
|---|---|---|
| Form: JSON decode, body size cap, required fields | `internal/httpapi` | Invalid request response without an `Outcome`; `code_execution_rejections_total` incremented with its own `reason` (`invalid_request` or `source_too_large`; value set: `observability.md` §2.1). Sole exception to E4 |
| Meaning: supported language (injected strategy map), source size limit | `internal/run`, first step, before slot acquisition | Invalid request `Outcome` via classify |

## 5. Composition root and dependency injection

| ID | Rule | Level |
|---|---|---|
| W1 | Manual constructor injection; no DI framework | MUST |
| W2 | All wiring happens in `cmd/server`. Constructors receive configuration by value (J3) | MUST |
| W3 | The language → compiler strategy map is built in `cmd/server` and injected into the core. Adding a language never changes `internal/run`. Mandatory phase: C only | MUST |

## 6. Telemetry

| ID | Rule | Level |
|---|---|---|
| T1 | Stage spans (compilation, execution, IPFS upload, short URL generation, verification) and execution metrics live in `internal/run`, using only OTel API packages. Right after classify, rejection outcomes (invalid request, service busy) increment `code_execution_rejections_total`; every other terminal outcome increments `code_executions_total` (`observability.md` §2.2) | MUST |
| T2 | Transport-level instrumentation belongs to the transport owner: server spans in `internal/httpapi`, trace context injection into Kubo RPC in `internal/ipfs`, into peer RPC in `internal/verify` | MUST |
| T3 | OTel SDK, exporters and resource configuration are imported only in `cmd/server` | MUST |
| T4 | Tracer and meter providers are injected, never registered globally. Global registration is allowed only for a third-party library that offers no provider option | MUST |
| T5 | Logging uses `log/slog` bridged to the OTel SDK; records carry trace ID and span ID from the context (`observability.md` §6.2) | MUST |

No port or decorator wraps telemetry.

## 7. Frontend

No layering beyond one boundary: `src/api/` owns the `POST /api/run` request, the response discriminated union (E6)
and response parsing. Components never call `fetch` directly. MUST.

## 8. Enforcement map

Status (2026-12-14): `depguard` and the cgo check run on the backend code; the §7 ESLint check runs on the frontend code. Until a mechanism
runs, the rule is enforced only by review.

| Rule | Mechanism | Status |
|---|---|---|
| §1 import cycles | Go compiler | Built in |
| §1 direct imports, T3 | `depguard` (golangci-lint): core deny list, adapter-to-adapter deny, OTel SDK only in `cmd/server` (and in tests, for in-memory recorders; `rules/clean-code.md` §5), OTel exporters only in `cmd/server` | Configured (`.golangci.yml`) |
| §1 no cgo in core (transitive) | `make lint`: `CGO_ENABLED=0 go build ./internal/run/...` | Configured (`scripts/lint.sh`) |
| §1 transitive pure-Go imports into core | Gemini consistency review; `go list -deps` check if the finding recurs (`agent-workflow.md` §5) | Review only |
| §7 | ESLint core `no-restricted-globals` (`fetch`), disabled only in `src/api/`; `make lint` fails when the resolved config outside `src/api/` lacks it | Configured (`scripts/lint.sh`) |
| P1–P4, §3, §4, W1–W3, T1, T2, T4, T5 | Review (Codex diff, Gemini consistency); R7 tests exercise §3 through fakes | Review only |
