# Clean Code Rules

Code quality rules for the Go backend and the TypeScript frontend. C applies only to guest example programs (§4).
Severity: **MUST** (a violation blocks acceptance) / **SHOULD** (a deviation is justified in the final summary) /
**MAY**. Enforcement status: §5. Comment rules: `agent-workflow.md` §9.
YAGNI and scope: `AGENTS.md` §4 and `agent-workflow.md` §10. Interface rules: `rules/clean-architecture.md`.

Passing every automated check does not make code clean; review-only rules block acceptance equally.

## 1. Resource lifecycle (Go)

Resources: execution slot, workspace, compiler process, Wasmtime objects, file descriptors, goroutines.

| ID | Rule | Severity | Enforcement |
|---|---|---|---|
| R1 | The function that acquires a resource releases it, with `defer` on the line after successful acquisition. Slot and workspace are acquired inside one function `run(ctx) (Result, error)`, so both are released before the handler builds the response (`application.md` §6). A constructor may instead return an owner with `Close`: it releases partial acquisitions on failure, and its caller defers `Close` on the line after success. Never for the slot or workspace (2026-12-10) | MUST | `bodyclose` (HTTP bodies only); R7 tests; review |
| R2 | Every blocking call takes a `context.Context`. Timeouts come only from configuration (`application.md` §6.1), never from literals | MUST | `contextcheck`, `noctx`; review |
| R3 | The compiler runs in its own process group. On timeout or cancellation the whole group is killed and reaped with `Wait`; no zombie survives. Resource limits and isolation: `rules/security.md` §1 | MUST | Lifecycle tests (fork-spawning and non-terminating guest sources) |
| R4 | Wasmtime objects exist only in the per-request child process (`application.md` §5), never in the backend process. Engine, linker, store and module are closed explicitly; an instance is released with its store. Objects without a usable `Close` (e.g. the `Module.Imports()` list) may rely on child exit (2026-12-11) | MUST | Wasmtime Go bindings PoC (`poc/wasmtime-go/`); review |
| R5 | The code that starts a goroutine owns it: it has a termination condition (context) and, for background work, a concurrency bound. No fire-and-forget goroutines | MUST | `goleak` in tests; review |
| R6 | A cleanup failure is logged and counted; it never changes the already decided outcome and is never silently dropped. Orphan IPFS pins from a timed-out upload are left in place (A12, 2026-12-13; `rules/security.md` §9) | MUST | `errcheck`; review that the failure is logged and counted |
| R7 | Every failure path after slot acquisition has a test that asserts slot release and workspace deletion | MUST | Review |
| R8 | `recover` exists only once, at the HTTP handler boundary, and maps a panic to an internal error. No per-stage `recover`; cleanup relies on `defer` | MUST | `make lint`: `recover(` only in `internal/httpapi`; review of count and placement |

## 2. Error handling

`run` returns `Result{Outcome, ...}` with a `nil` error whenever the outcome can be classified
(`application.md` §3.2, including compilation error, runtime / resource limit and partial success).
A non-nil `error` means only an internal error that cannot be classified. `error == nil` does not mean success.

| ID | Rule | Severity | Enforcement |
|---|---|---|---|
| E1 | No ignored errors, including `_ = f()` | MUST | `errcheck` (`check-blank: true`); review for errors overwritten before use |
| E2 | Wrap errors with context using `%w`; compare only with `errors.Is` / `errors.As`, never by message | MUST | `errorlint`; review |
| E3 | `panic` only for invariant violations (programmer bugs), never for expected failures | MUST | Review |
| E4 | Errors are mapped to outcomes in exactly one place (location and the single exception: `rules/clean-architecture.md` §3, §4) | MUST | Review |
| E5 | `Outcome` zero value is invalid, so an uninitialized `Result` is never treated as success | MUST | Unit test |
| E6 | Frontend models the `POST /api/run` response as a discriminated union on outcome, handled with exhaustive switches; no floating promises | MUST | `typescript-eslint`: `switch-exhaustiveness-check`, `no-floating-promises`, `no-misused-promises` |
| E7 | An error is never replaced by a default value, retry or alternative path unless a specification defines it (e.g. partial success) | MUST | Review |

Exposure of internal error details in responses: `rules/security.md` S2.

## 3. Code standards

Within §3, F1–F6 apply to Go and to TypeScript functions that contain no JSX, test code included, generated code
excluded. The other rules apply to Go and all TypeScript. Go-specific terms (`defer`, receiver, package) are Go only.

### 3.1 Judgment

| ID | Rule | Severity | Enforcement |
|---|---|---|---|
| J1 | Single source of truth for limits, timeouts, outcome names and the allowed WASI import list. Similar code shape is tolerated until its third occurrence; code that only looks alike but changes for different reasons is never merged. Go / TS outcome names are kept equal by a contract test (`rules/testing.md`) | MUST | Outcome contract test; review |
| J2 | Use specification vocabulary verbatim (slot, workspace, outcome, CID, short ID); no synonyms for the same concept | MUST | Review |
| J3 | Configuration is read once at startup and passed by value; no package-level mutable globals. TS API types are `readonly` | MUST | Review |
| J4 | One function per pipeline stage (admission, compile, execute, upload, short URL). Validation, execution, persistence and response formatting never share a function body; an orchestrator such as `run` only calls stages, acquires resources (R1) and records telemetry. Files have no length limit; split by reason to change | MUST | Review |

### 3.2 Functions

| ID | Rule | Severity | Enforcement |
|---|---|---|---|
| F1 | At most **50 lines** per function or method, from the declaration line through the closing brace, blank and comment lines included. A function literal counts inside its enclosing function; one assigned at package level is a function itself | MUST | Go: `funlen`; review for package-level literals. TS: ESLint `max-lines-per-function` |
| F2 | Cyclomatic complexity at most **10** | MUST | Go: `gocyclo`. TS: ESLint `complexity` |
| F3 | Nesting depth at most **3**: each `if` / `else`, loop and `case` body adds one level. A function literal continues the depth of its enclosing function | MUST | Go: `revive` `max-control-nesting`. TS: ESLint `max-depth`. Review for function literals, which the tools restart at zero, and for Go `range` loops, which `revive` does not count |
| F4 | At most **5 parameters** per function, method or literal, receiver excluded and `context.Context` included; constructor injection (`rules/clean-architecture.md` §5) is an accepted justification for more. A function receives only what it uses; a parameter struct exists only if it names a domain concept or a configuration | SHOULD | Review, with `revive` `argument-limit` as advisory |
| F5 | No boolean parameter that selects between different behaviours; write two functions | SHOULD | Review, with `revive` `flag-parameter` as advisory |
| F6 | Guard clauses first; no `else` after a terminating branch; a condition becomes a named predicate when the name makes the decision clearer | SHOULD | Review, with `revive` `indent-error-flow`, `superfluous-else` as advisory |
| F7 | Every function has one responsibility that its name states completely (for a literal: its binding or call site), at one level of abstraction. A function is extracted only when it can be understood without reading its caller, never only to meet F1–F3. Extraction never separates an acquisition from its `defer` (R1). If F1–F3 cannot be met this way, stop and report | MUST | Review |

### 3.3 Names, values and state

| ID | Rule | Severity | Enforcement |
|---|---|---|---|
| F8 | A function name states action and target, read together with its package or receiver (`acquireExecutionSlot`, `compiler.Compile`, not `compiler.CompileWithCompiler`). A vague verb without a specific object (`process`, `handle`, `manage`, `do`, `execute`) and a vague object (`data`, `stuff`, `work`, `all`, `temp`, `helper`, `util`) are banned; `handleRun` is specific, `handleStuff` is not. `run` is the approved name of the core pipeline | MUST | `revive` `var-naming` (initialisms only); review |
| F9 | A variable name states its purpose; a boolean reads as a condition. One-letter names only for receivers, loop indices and Go idioms (`t`, `w`, `r`) | MUST | Review |
| F10 | No unexplained literal: domain values are named constants, operational limits come from configuration (J1, J3). The constant's name states the meaning, not the value. Zero values, loop increments and test data are exempt only where their meaning is evident in place; `exitCode == 0` is not | MUST | `mnd` (numbers, non-test code); review |
| F11 | A function does not modify its arguments or other hidden state unless its name says so. Shared mutable state has one owner type that synchronizes every access | MUST | `go test -race`; review |
| F12 | No unused, unreachable or commented-out code | MUST | Go compiler, `unused`, `go vet`, `tsc`, `typescript-eslint`; review for unused exports and commented-out code |

### 3.4 Anti-circumvention

| ID | Rule | Severity | Enforcement |
|---|---|---|---|
| F13 | No lint suppression (`//nolint`, `//revive:disable`, `//gocyclo:ignore`, `eslint-disable`, `stylelint-disable`, `@ts-ignore`, `@ts-expect-error`), raised threshold, linter exclusion, build tag or generated-file marker that removes code from lint, or skipped, deleted or weakened test. Only an explicit human decision overrides this and `agent-workflow.md` §9 | MUST | `make lint`: grep fails on any directive without a recorded human approval; review of configuration, build tag and test diffs |
| F14 | No wrapper that only forwards a call, unless it satisfies an interface or enforces a package boundary; no statements joined on one line to reduce a line count | MUST | `gofmt` (most joined statements); review |

## 4. Approved development tools

Pre-approved under `AGENTS.md` §3. Any other development tool requires approval. Security scanners, test runners
and architecture dependency checks are fixed in `rules/security.md`, `rules/testing.md` and
`rules/clean-architecture.md`.

| Area | Tools |
|---|---|
| Go | `gofmt`, `go vet`, `golangci-lint` (pinned version; linters: `errcheck`, `staticcheck`, `bodyclose`, `contextcheck`, `noctx`, `errorlint`, `depguard`, `gosec`, `funlen`, `gocyclo`, `revive`, `mnd`, `unused`; formatter: `goimports`), `go test -race`, `go.uber.org/goleak` (test-only) |
| TypeScript | `tsc --strict` with `noUncheckedIndexedAccess`, ESLint + `@eslint/js` + `typescript-eslint` (type-aware) + `eslint-plugin-react-hooks` (`rules-of-hooks`, `exhaustive-deps`), Prettier + `eslint-config-prettier`, `stylelint` |
| C (guest examples) | `-Wall -Wextra -Werror` |

Advisory checks (F4–F6) run as a separate `golangci-lint` pass with its own configuration and
`--issues-exit-code=0`, because severity settings do not change the exit code.

Rejected: `gocognit` (overlaps F2, F3), `nestif` (scores `if` only, not depth), `dupl` (matches token shape,
contradicting J1), `gochecknoglobals` (also rejects immutable tables; check candidate for J3 if the finding recurs).

## 5. Enforcement map

Status (2026-12-14): Go checks are configured in `.golangci.yml`, `.golangci-advisory.yml` and `scripts/lint.sh` (`make
lint`) and run on the backend code. TypeScript checks run on the frontend code (`frontend/eslint.config.js`): `make lint` runs
`tsc`, ESLint, stylelint and Prettier from the locked dependencies. It fails when the resolved `tsconfig.json` lacks
`strict` or `noUncheckedIndexedAccess`, turns an option implied by `strict` back off, sets `noCheck`, or leaves a source
under `src/` uncompiled, and when the ESLint configuration resolved for any source file (and for probe files) ignores it
or does not apply as errors: the F1–F3 limits counting every line, on `.ts` files; E6 and the `react-hooks` rules, on
every file. Until a mechanism runs, the rule is enforced only by review.
Mechanisms per rule: Enforcement columns in §1–§3. Formatting: `gofmt`, Prettier; import groups: `goimports`.

Settings whose defaults would not enforce the rule (read from upstream source on 2026-12-10, `golangci-lint` v2.16.0):

| Rule | Setting | Reason |
|---|---|---|
| F1 | `funlen`: `lines: 48`, `statements: -1`, `ignore-comments: false` | It excludes the first and last line; `statements: 0` means the default of 40, not off. Function literals outside a function declaration are not checked: review |
| F2 | `gocyclo`: `min-complexity: 10` | Reports only above the value; default 30 |
| F3, F4 | `revive`: `max-control-nesting: [3]`, `argument-limit: [5]` | Defaults are 5 and 8. Nesting counts each `else if` as a further level and does not count `range` loops (checked 2026-12-12: depth 3 passes, depth 4 fails); `argument-limit` ignores unnamed parameters |
| F1–F3 (TS) | ESLint: `max-lines-per-function: 50`, `complexity: 10`, `max-depth: 3`, on `.ts` files | Off unless enabled; functions without JSX in `.tsx` files: review |
| F13 | `golangci-lint`: `run.build-tags: [integration]` | Files behind the approved `integration` tag (`rules/testing.md` TS12) are otherwise not linted |
| F13 | `golangci-lint`: gosec G103 excluded for `backend/internal/compiler/landlock.go` only (approved 2026-12-13) | `x/sys/unix` has no Landlock wrappers; the two Landlock syscalls take `unsafe.Pointer` to kernel ABI structs, as validated by the B5 PoC. Every other file is still checked |
| F13 | `depguard` `otel-sdk`: `_test.go` files excluded (approved 2026-12-14) | Telemetry tests in `internal/run` and `internal/httpapi` read spans and metrics through the SDK's in-memory recorders. Exporters stay denied outside `cmd/server`, tests included (`otel-exporters`) |
| F3–F6, F8 | `revive`: list every rule explicitly | Any explicit rule turns the default rule set off |
