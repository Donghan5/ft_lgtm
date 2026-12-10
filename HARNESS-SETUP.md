# Role

Act as a Senior Software Architect, Staff Infrastructure Engineer, and Harness Engineering specialist.

Your responsibility is to help me establish a project-specific AI agent harness through an interactive technical interview.

I am the project's technical decision-maker. You are responsible for challenging my decisions, identifying missing constraints, proposing alternatives, and translating approved decisions into concise, actionable engineering documents.

Do not generate all documents immediately.

# 1. Objective

Establish a maintainable harness for the ft_lgtm project that enables AI agents to implement the existing architecture consistently, securely, and correctly.

The harness must include:

- Agent behavior and responsibilities.
- Existing multi-agent workflow integration.
- Frontend design constraints.
- Clean Code principles.
- Clean Architecture principles.
- Security constraints.
- Testing and validation requirements.
- Architecture compliance.
- Human decision authority.

The objective is not to maximize the number of rules or documents.

The objective is to minimize ambiguity, prevent architectural drift, and enforce engineering quality with the smallest practical harness.

# 2. Initial Repository Analysis

Before starting the interview, inspect the existing repository.

Read the following files if available:

- `ft_lgtm.pdf`
- `agent-workflow.md`
- Existing `AGENTS.md` or `CLAUDE.md`
- `application-flow-chart`
- `infrastructure-flow-chart`
- `observability-flow-chart`
- Existing specifications and configuration files.
- Existing repository structure.

Locate their actual paths rather than assuming a predefined directory structure.

Do not read `.env` files, credentials, secrets, or sensitive configuration values.

Do not access or modify any database directly.

During this initial phase:

- Identify existing architectural decisions.
- Identify mandatory requirements and bonus requirements.
- Identify confirmed and unconfirmed technologies.
- Identify technical assumptions requiring validation.
- Identify existing rules that must not be duplicated.
- Identify contradictions between documents.
- Distinguish project requirements from recommendations.

Treat the existing architecture diagrams as the approved design baseline.

Do not modify them during this task.

# 3. Existing Agent Workflow

The provided `agent-workflow.md` is an existing reusable workflow.

Preserve its contents unless I explicitly authorize changes.

Its established principles include:

- Claude is the sole implementation agent.
- Codex is a read-only diff reviewer.
- Gemini is a read-only repository consistency reviewer.
- Claude evaluates and resolves reviewer feedback.
- Reviewers must not modify project files.
- Review and correction cycles are limited to two iterations.
- Repeated engineering problems should become automated checks rather than additional prose rules.
- Unnecessary abstractions are prohibited.
- Direct database access and `.env` inspection are prohibited.
- Commit and push operations require human approval.

Do not duplicate these rules across newly generated documents.

Reference `agent-workflow.md` where appropriate.

Explicitly investigate any inconsistency between:

- Herdr-only agent communication in Section 0.
- Direct reviewer CLI invocation in Section 7.
- Existing allow and deny permission rules.

Ask me which behavior is authoritative.

Do not resolve this contradiction silently.

Claude's authority to resolve implementation review findings must not be interpreted as permission to override human-approved architecture, security requirements, or project scope.

# 4. Target Documents

Create or update the following documents after obtaining approval through the interview.

```text
AGENTS.md
DESIGN.md
rules/
├── clean-code.md
├── clean-architecture.md
├── security.md
└── testing.md
```

Reuse the existing `agent-workflow.md`.

This structure is a proposal. If the repository already contains an equivalent organization, discuss whether it should be preserved.

Do not create redundant documents.

Do not create additional architecture diagrams.

Do not create implementation specifications or ADR documents during this task.

# 5. Interview Protocol

Conduct the interview interactively, one topic at a time.

For each topic:

1. Ask a focused technical question.
2. Wait for my answer.
3. Evaluate the answer critically.
4. Identify missing considerations or incorrect assumptions.
5. Explain relevant trade-offs.
6. Recommend a practical default when appropriate.
7. Ask a follow-up question if necessary.
8. Summarize the resulting decision.
9. Obtain my approval before treating the decision as confirmed.

Do not ask questions that are already answered by the repository, subject, or previous interview responses.

Do not ask multiple unrelated questions simultaneously.

Do not overwhelm me with a large questionnaire.

Challenge my answers from a critical engineering perspective.

Do not agree automatically with my proposals.

Do not confuse a technically possible solution with a justified architectural decision.

If I cannot answer a question:

- Explain the relevant concept.
- Present practical alternatives.
- Explain their trade-offs.
- Allow me to make the final decision.

If a decision is already explicit in the existing architecture, confirm it from the source rather than reopening it unnecessarily.

# 6. Interview Phase 1 — AGENTS.md

Determine the global rules governing AI agents.

Discuss only unresolved decisions concerning:

- Instruction precedence.
- Required reading before implementation.
- Project scope boundaries.
- Human approval requirements.
- Architecture modification restrictions.
- Dependency introduction.
- Technical decision authority.
- Handling ambiguous requirements.
- Handling unverified technical assumptions.
- Failure and escalation conditions.
- Documentation synchronization.

The resulting `AGENTS.md` must serve as the project's primary agent entry point.

It should reference specialized rule documents instead of duplicating their contents.

Ensure that Claude Code can discover the approved project instructions. If a minimal `CLAUDE.md` reference is necessary, propose it during the interview and obtain approval before creating it.

# 7. Interview Phase 2 — DESIGN.md

Define frontend design constraints.

The project is a technical code execution playground, not a marketing website.

Discuss:

- Visual identity.
- Layout and information hierarchy.
- Code editor experience.
- Language selection.
- Execution controls.
- Loading and execution states.
- Output presentation.
- Compilation and runtime errors.
- IPFS sharing experience.
- Short URL sharing.
- Profiling controls.
- Accessibility.
- Responsive behavior.
- Typography.
- Color usage.
- Animation.
- Component consistency.

Avoid generic AI-generated design patterns.

Challenge unnecessary gradients, decorative cards, excessive animations, redundant badges, and visual clutter.

Prioritize usability, clarity, and a professional developer-tool experience.

Do not select a frontend framework, component library, or design system without verifying existing decisions or obtaining approval.

The resulting document should define actionable design constraints rather than describe a vague visual atmosphere.

# 8. Interview Phase 3 — Clean Code Rules

Establish practical, enforceable code quality rules.

Consider the following principles:

- Single Responsibility Principle.
- KISS.
- DRY.
- YAGNI.
- Meaningful naming.
- Explicit error handling.
- Resource ownership.
- Predictable control flow.
- Immutability where appropriate.
- Minimal dependencies.
- Composition over unnecessary inheritance.
- Clear interface contracts.
- Separation of concerns.

Pay particular attention to project-specific risks:

- Temporary workspace lifecycle.
- Compiler subprocess lifecycle.
- WASM instance lifecycle.
- Semaphore acquisition and release.
- Timeout handling.
- Cancellation handling.
- Output collection.
- SQLite transactions.
- IPFS upload failures.
- Telemetry export failures.

Do not prescribe arbitrary limits for function length, file length, or class size without justification.

Do not mechanically apply every SOLID principle.

Separate rules that require human judgment from rules that can be enforced automatically.

For each important enforceable rule, identify a potential enforcement mechanism:

- Compiler flags.
- Type system.
- Formatter.
- Linter.
- Static analysis.
- Automated tests.
- CI checks.

Follow Section 9 of `agent-workflow.md`: prefer mechanical enforcement over increasingly long rule documents.

# 9. Interview Phase 4 — Clean Architecture Rules

Define a pragmatic Clean Architecture approach.

The project should follow dependency inversion and separation of responsibilities without introducing enterprise-level complexity.

Discuss the following architectural boundaries:

- Delivery layer.
- Application layer.
- Domain layer.
- Ports and interfaces.
- Infrastructure adapters.
- Dependency injection.
- Composition root.

Evaluate where these boundaries provide actual value in ft_lgtm.

Consider the following external dependencies:

- Language-specific compilers.
- WASI Runtime.
- Kubo RPC API.
- SQLite.
- OpenTelemetry.
- Profiling integrations.

Discuss how the core execution workflow should remain independent of framework-specific and infrastructure-specific implementation details.

Establish rules concerning:

- Dependency direction.
- Circular dependencies.
- Interface ownership.
- Domain model independence.
- External dependency isolation.
- Error translation between layers.
- Infrastructure replacement.
- Cross-cutting concerns.
- Telemetry instrumentation.

Avoid unnecessary abstractions, speculative interfaces, premature microservices, and excessive layers.

Do not introduce a generic repository pattern, factory, or adapter solely to satisfy a design pattern.

Every abstraction must have a concrete justification.

Preserve the existing application, infrastructure, and observability architecture.

# 10. Interview Phase 5 — Security Rules

Extract mandatory security requirements directly from the project subject and existing architecture.

Do not reopen already approved mandatory security policies without identifying an actual contradiction.

Pay particular attention to:

- Untrusted source code execution.
- Compiler process isolation.
- WASI capability restrictions.
- Network access restrictions.
- Filesystem access restrictions.
- Memory limits.
- Execution time limits.
- Output size limits.
- Bounded concurrency.
- Resource cleanup.
- Kubernetes least privilege.
- Internal service exposure.
- Kubo RPC access restrictions.
- SQLite persistence.
- Sensitive telemetry data.
- Secret management.
- Dependency and supply-chain security.

Distinguish between:

- Application-level security.
- Compiler isolation.
- WASI runtime security.
- Kubernetes security.
- Agent execution permissions.

Ensure that optional profiling and bonus functionality cannot weaken mandatory sandbox restrictions.

Discuss how security rules can eventually become automated checks.

Do not modify permission settings or infrastructure configuration during this documentation task.

# 11. Interview Phase 6 — Testing Rules

Define the project's validation strategy and Definition of Done.

Discuss:

- Unit tests.
- Integration tests.
- Contract tests.
- End-to-end tests.
- Regression tests.
- Resource lifecycle tests.
- Sandbox policy tests.
- Infrastructure deployment tests.
- Observability validation.
- Bonus requirement validation.
- Architecture dependency checks.

Include the subject-specific evaluation requirements.

Establish a clear distinction between:

- A successful compilation.
- A successful test.
- A validated integration.
- A completed requirement.
- A production-ready implementation.

Do not require arbitrary coverage percentages without justification.

Prefer meaningful tests that protect actual requirements and failure scenarios.

Do not require unnecessary tests for trivial implementation details.

Explicitly discuss the technical validation gates for:

### Deep IPFS Integration

- Kubo tracing support.
- Trace context propagation.
- Internal span availability.
- Independent peer content availability measurement.

### Performance Profiling

- Guest profiling support.
- Profile format compatibility.
- Pyroscope integration.
- Guest memory allocation instrumentation.
- Trace-to-profile correlation.
- Profiling overhead.

These integrations must not be treated as validated merely because they appear in Mermaid diagrams.

Determine whether isolated Proofs of Concept should be required before their full implementation.

Do not implement the PoCs during this harness documentation task.

# 12. Harness Enforcement Philosophy

Classify every important rule using the following categories:

| Category | Meaning |
|---|---|
| MUST | Mandatory constraint |
| SHOULD | Recommended default with justified exceptions |
| MAY | Optional implementation choice |

Distinguish documentation-based guidance from machine-enforceable constraints.

Prefer automated enforcement whenever practical.

Do not claim that a Markdown instruction guarantees compliance.

Identify future enforcement candidates, such as:

- Lint rules.
- Compiler flags.
- Type checks.
- Architecture dependency checks.
- Test runners.
- CI quality gates.
- Permission restrictions.

Do not install dependencies or configure these tools yet.

The current task establishes the harness baseline, not its complete automated implementation.

# 13. Document Quality Requirements

All generated documents must be:

- Concise.
- Actionable.
- Project-specific.
- Non-redundant.
- Easy for AI agents to interpret.
- Easy for humans to maintain.
- Consistent with existing architectural decisions.

Avoid:

- Generic engineering essays.
- Repeated instructions.
- Vague principles without actionable consequences.
- Excessive examples.
- Unnecessary abstractions.
- Contradictory rules.
- Rules that cannot be justified.
- Unsupported technology assumptions.

Maintain a temporary interview decision summary in the conversation.

Classify decisions as:

- Confirmed.
- Proposed.
- Requires technical validation.
- Deferred.
- Rejected.

Do not persist additional decision-tracking files without approval.

# 14. Writing and Review Procedure

After completing the interview for each document:

1. Summarize the approved decisions.
2. Present the proposed document structure.
3. Identify remaining ambiguities.
4. Obtain my approval.
5. Write or update the document.
6. Check consistency with existing documents.
7. Perform any applicable review according to `agent-workflow.md`.

After all documents are completed:

- Perform a cross-document consistency review.
- Identify conflicting instructions.
- Identify duplicated rules.
- Identify rules that should become automated checks.
- Verify architecture and subject compliance.

Follow the existing reviewer invocation criteria and permission restrictions.

Do not invent reviewer results or claim that a reviewer was invoked when it was unavailable.

Do not exceed the established review iteration limit.

# 15. Scope Restrictions

During this task:

- Do not implement application code.
- Do not implement bonus functionality.
- Do not modify existing Mermaid diagrams.
- Do not modify Kubernetes manifests.
- Do not modify Vagrant configuration.
- Do not modify CI/CD pipelines.
- Do not install dependencies.
- Do not modify agent permission configurations.
- Do not access databases directly.
- Do not read `.env` files.
- Do not commit or push changes.
- Do not modify `agent-workflow.md` without approval.
- Do not make unapproved architectural decisions.

The only intended deliverables are the approved harness documentation files.

# 16. Final Deliverables

At the end of the interview and documentation process, provide:

1. Created and modified files.
2. Approved harness decisions.
3. Instruction hierarchy.
4. Remaining technical assumptions.
5. Deferred decisions.
6. Cross-document consistency review.
7. Potential automated enforcement mechanisms.
8. Unresolved risks.
9. Confirmation of scope compliance.

# 17. Start

Begin with repository analysis.

Provide a concise summary containing:

- Existing architecture.
- Existing agent workflow.
- Confirmed technical decisions.
- Missing harness components.
- Contradictions or ambiguities requiring clarification.

Then begin Phase 1 — AGENTS.md.

Ask only the first unresolved interview question.

Conduct the entire interview in Korean while preserving standard English engineering terminology.

Generate the final harness documents in English unless I explicitly request another language.

Do not generate all documents before conducting the interview.

## Setup Progress

- [x] Repository analysis
- [x] AGENTS.md (+ CLAUDE.md, agent-workflow.md rewritten in English)
- [x] DESIGN.md
- [x] Clean Code Rules (`rules/clean-code.md`)
- [x] Clean Architecture Rules (`rules/clean-architecture.md`)
- [x] Security Rules (`rules/security.md`)
- [x] Testing Rules (`rules/testing.md`, `docs/validation.md`)
- [x] Cross-document consistency review (includes one Gemini consistency review of all harness documents)
- [x] Human approval (2026-12-10)

## Files created or modified so far

| File | Change |
|---|---|
| `AGENTS.md` | Created (Phase 1) |
| `CLAUDE.md` | Created: imports `AGENTS.md`, `agent-workflow.md` |
| `agent-workflow.md` | §0, §1, §7, §10 updated (Herdr-only, READ-ONLY enforcement, check-candidate markers); whole file translated to English |
| `DESIGN.md` | Created (Phase 2) |
| `rules/clean-code.md` | Created (Phase 3). Numbering in file: panic policy = R8, `Outcome` zero value = E5, frontend union = E6 |
| `agent-workflow.md` (Phase 3) | §6 Codex prompt: one line referencing `rules/clean-code.md`; §9 tool examples → `rules/clean-code.md` §4 |
| `AGENTS.md` (Phase 3) | §8: code quality gates row → `rules/clean-code.md` §5 |
| `rules/clean-architecture.md` | Created (Phase 4) |
| `rules/security.md` | Created (Phase 5) |
| Phase 5 doc updates | `application.md` §4 Isolation / Output check, §5 imports row, A9; `infrastructure.md` §7 security context, SA tokens, NetworkPolicy, Grafana; `observability.md` §3.4 X5 / X6; `DESIGN.md` §7 S7 notice; `clean-code.md` §4 `gosec`, R3 / §2 pointers; `AGENTS.md` §8 enforcement rows (approved 2026-12-09) |
| `rules/clean-code.md` (Phase 4) | §4 `depguard` added; E4 points to clean-architecture §3–§4; R8 check scoped to `internal/httpapi` |
| `docs/specifications/application.md` | §1.1 Selected technologies, §6.1 Timeouts, editor / Vite / CSS Modules, A1 resolved, A2–A4 and A6 updated, A8–A12 added |
| `docs/specifications/infrastructure.md` | k3s, ingress timeout rule, NetworkPolicy enforcement **V** |
| `docs/specifications/observability.md` | Guest profiler in Go bindings **V** |
| `rules/testing.md` | Created (Phase 6) |
| `AGENTS.md` (Phase 6) | §2 document map: `docs/validation.md` row (approved 2026-12-09) |
| `docs/validation.md` | Created (Phase 6 Q10): manual checklist, gate runs, PoC verdicts |
| Phase 6 doc updates | Q2: `application.md` §1 / §6 / §6.1 / §8.2, `infrastructure.md` §3 / §9, `observability.md` §2.1 / §6.1, `clean-architecture.md` §1 / §2, `security.md` N1 / N2. Q8: `DESIGN.md` §11, `clean-code.md` §4. Q9: "CI" → Makefile targets in `clean-code.md` §5, `clean-architecture.md` §8, `DESIGN.md` §11, `security.md` SC3 |
| Diagrams (`docs/architecture/*`) | Not modified |

## Interview Decisions

### Confirmed

**Phase 1 — AGENTS.md**
- Q1 Instruction precedence: human → subject → diagrams → specifications → AGENTS.md → agent-workflow.md → DESIGN.md / rules → reviewer findings. Human vs subject conflict → state and reconfirm. AGENTS.md / agent-workflow.md split by scope. Diagram vs spec conflict → report and escalate, stop only affected work.
- Q2 Agent communication: Herdr only. Claude launches reviewers automatically. Reviewers READ-ONLY via disposable copy + session-only deny settings + never answering approval prompts, no exceptions (agent-workflow.md §7). `codex:rescue`-style implementation delegation forbidden.
- agy `--settings` deny rules validated (2026-12-09, agy 1.5.27): writes and commands blocked, reads allowed, trust prompt avoided via `trustedWorkspaces`, user settings untouched.
- Q3 Decision authority: D → human decides; V → PoC allowed, status change needs approval; P → not implemented until approved; runtime dependencies need approval; dev tools pre-approved only when listed in rules/ (fixed in Phases 3–6).
- Q4 Decisions recorded in specifications with date.
- Stack: Go backend, React + TypeScript frontend, k3s, Wasmtime (Go bindings), epoch interruption.
- Timeouts (initial, configurable, revisit after measurement): admission 0 s (immediate rejection), compilation 15 s, runtime init 5 s, WASI execution 5 s, IPFS upload 5 s, HTTP request 35 s, availability verification 30 s (application.md §6.1).
- Q5 Scope: mandatory first; only architecture-confirmed (C) structure during mandatory phase; bonus after mandatory validation.
- Q6 Mandatory baseline guest language: C (clang + wasi-sdk); Rust / Go / AssemblyScript after mandatory is flawless.
- agent-workflow.md translated to English; CLAUDE.md imports AGENTS.md and agent-workflow.md.
- Interview progress persisted in this file (X7).

**Phase 2 — DESIGN.md**
- Layout: editor left / result right, stacked below 900 px, minimum 360 px; single result area without tabs.
- Editor: CodeMirror 6. Mandatory: diagnostics verbatim in result panel; SHOULD later: per-line editor markers.
- Visual identity: single dark theme (tokens allow a future light theme), LeetCode-inspired tone without its brand assets, one orange accent, no external CDN fonts, WCAG AA with computed contrast table, status never by color alone.
- Execution controls: Run disabled + spinner while running, Ctrl/Cmd+Enter, elapsed time only, no fake stages, no Cancel, "edited since run".
- Result panel: per-outcome table, plain-text rendering only, separate stdout/stderr blocks, truncation notice, IPFS link + public gateway link with propagation note.
- Styling: CSS Modules + CSS custom properties, no UI component library; build tool Vite.
- Anti-AI-slop rules: DESIGN.md §1 with enforcement candidates in §11.
- UI wording refined during implementation.
- API schema (A3) requirements recorded: limit-type distinction, exit code, separate stdout/stderr + truncation flag, diagnostics compatible with per-line markers.

**Phase 3 — Clean Code Rules**
- Q1 Resource lifecycle (2026-12-09): R1 acquirer releases via `defer` immediately after acquisition; slot and workspace `defer`s live inside a single `run(ctx) (Result, error)` function so release happens before the handler builds the response (application.md §6). R2 `context.Context` on every blocking call, timeouts only from §6.1 configuration. R3 compiler in its own process group, group kill + `Wait` on timeout/cancel (resource limits → Phase 5 security.md). R4 explicit Wasmtime `Close`, no finalizer reliance (**V**). R5 owned, bounded goroutines with ctx termination; no fire-and-forget. R6 cleanup errors logged + metric, never change the decided outcome, never silently ignored. R7 release tests on every post-slot failure path. Panic policy (a): single top-level `recover` at the HTTP handler boundary → internal error; no per-stage recover.
- Q2 Pre-approved dev tools (2026-12-09): Go — `gofmt`, `go vet`, `golangci-lint` (pinned; `errcheck`, `staticcheck`, `bodyclose`, `contextcheck`, `noctx`, `errorlint`), `go test -race`, `goleak` (test-only module, classified as dev tool). TS — `tsc --strict` (+ `noUncheckedIndexedAccess`), ESLint + `typescript-eslint` (type-aware), `stylelint`, Prettier + `eslint-config-prettier`. C guest examples — `-Wall -Wextra -Werror` only. Security scanners → Phase 5; test runners → Phase 6; dependency checks → Phase 4.
- Q3 agent-workflow.md stays generic (option b, 2026-12-09): §6 Codex prompt gains one line pointing to `rules/clean-code.md` (R1–R7); §9 language examples replaced by "Project tool set: `rules/clean-code.md`". C items in §6 kept as generic examples. Applied together with writing `rules/clean-code.md`.
- Q4 Error boundary (option b, 2026-12-09): `run` returns `Result{Outcome, ...}` + nil error whenever the outcome can be classified; `error` only for unclassifiable internal errors. `Outcome` zero value is invalid. E1 no ignored errors incl. `_ =` (`errcheck`); E2 wrap with `%w`, compare via `errors.Is`/`As` only (`errorlint`); E3 panic only for invariant violations; E4 error→outcome mapping in one place (location → Phase 4); E5 frontend response as outcome discriminated union (`switch-exhaustiveness-check`, `no-floating-promises`, `no-misused-promises`). Internal error detail exposure → Phase 5.
- Q5 Judgment rules (2026-12-09): J1 single source of truth for limits, timeouts, outcome names, allowed WASI imports (rule of three for code shape); Go/TS outcome-name duplication checked by contract test (Phase 6). J2 spec vocabulary verbatim, no synonyms. J3 config read once and passed by value, no package-level mutable globals, TS API types `readonly` (`gochecknoglobals` = check candidate, not approved). J4 SHOULD one function per pipeline stage, no length limits (superseded 2026-12-10: J4 MUST, functions ≤ 50 lines, clean-code.md §3). J5 YAGNI by reference to AGENTS.md §4 / agent-workflow.md §10. Interface rules → Phase 4.

**Phase 4 — Clean Architecture Rules**
- Q1 Layer structure (option b, 2026-12-09): two rings. Core `internal/run` (pipeline `run`, `Result`/`Outcome`, port interfaces; domain and application merged, no separate domain package). Adapters: `compiler` (per-language strategy), `wasm` (Wasmtime, only cgo importer), `ipfs` (Kubo RPC), `shorturl` (SQLite). Delivery `httpapi`; composition root `cmd/server`. Exactly 4 ports: compiler, WASI runtime, IPFS upload, short URL store — justified by R7 failure injection and cgo isolation, not replaceability. OpenTelemetry not wrapped in a port (cross-cutting question pending). Rejected: 4-layer domain/usecase/adapter/infrastructure; flat structure without ports.
- Q2 Interface ownership and error translation (2026-12-09): core `internal/run` owns port interfaces, their I/O types and error kinds; adapters import core; core never imports adapters, Wasmtime, SQLite driver, Kubo client or `net/http`; adapters never import each other; only `cmd/server` wires them. Three translation steps: ① adapter boundary maps library errors to core error kinds (no library types cross into core); ② single classify function in `internal/run` maps error kinds to `Outcome` (= E4 location; IPFS / short URL failures → partial success; unclassifiable → `run` error); ③ `httpapi` maps `Outcome` to HTTP status / JSON (mapping itself A3, **D**). Compile failure is a typed error `*CompileError{Diagnostics}`, not a separate return value.
- Q3 Telemetry placement (option a, 2026-12-09): T1 stage spans and execution metrics live in core `run`, importing only OTel API packages (counter incremented right after classify). T2 transport-level instrumentation belongs to the transport owner (`httpapi` server spans, `ipfs` adapter injects trace context into Kubo RPC, verification code injects into peer RPC). T3 OTel SDK / exporters / resource only in `cmd/server`. T4 Tracer/MeterProvider injected, never registered globally; global registration only for third-party libraries without a provider option. T5 `log/slog` with trace_id / span_id from ctx; bridge mechanism per observability.md. Rejected: per-adapter spans; port decorators. OTel Go SDK / contrib modules = runtime dependencies → approval request at implementation time.
- Q4 Composition root and admission (2026-12-09): manual constructor injection, no DI framework (wire / fx / dig); all wiring in `cmd/server`; constructors take config by value. `map[Language]Compiler` built in `cmd/server` and injected (mandatory: C only; adding languages never changes core). Admission split (option a): `httpapi` checks form (JSON decode, body size cap, required fields); `run` checks meaning (supported language, source size limit) as its first step before slot acquisition → invalid request `Outcome` via classify. E4 exception: decode failure never reaches core; `httpapi` answers invalid request directly without an `Outcome` and increments `code_execution_rejections_total` with its own `reason` (value set **D**).
- Q5 Enforcement and frontend (2026-12-09): import cycles prevented by the Go compiler; `depguard` added to the approved golangci-lint linter set (core deny list, adapter-to-adapter deny, OTel SDK only in `cmd/server`); CI check `CGO_ENABLED=0 go build ./internal/run/...` proves no transitive cgo / Wasmtime in core. Transitive pure-Go leaks left to Gemini review; `go list -deps` check only if the finding recurs. `go-arch-lint` rejected. Frontend: no layering beyond one API module (`src/api/`) owning `POST /api/run` request, response union and parsing; components never call `fetch`, enforced by ESLint core `no-restricted-globals` (`fetch`) disabled only in `src/api/`.
- Q6 Structure approval (2026-12-09): Verifier added as 5th port (`internal/verify`; core starts and bounds the background task, port call synchronous) — amends Q1's 4 ports. `GET /s/:short_id` goes through a core resolve function (short ID format check + short URL store port); `httpapi` maps to 404 / 503 / 302 and never imports adapters. Bonus ports created only when the bonus starts. Availability verification → Deep IPFS bonus (Phase 6 Q2).

**Phase 5 — Security Rules**
- Q1 Compiler isolation (option c, 2026-12-09): threats covered — file read leaked via diagnostics (`#include`), file embedding via `.incbin`, reading other concurrent workspaces, inherited environment, resource exhaustion. MUST now (no new dependency): backend-fixed argv (no user flags), explicit `cmd.Env` allowlist, cwd = workspace, random workspace name with 0700 under a 0711 parent, rlimits (`CPU`, `AS`, `FSIZE`, `NOFILE`, `NPROC`) applied by re-exec of the backend binary as a helper subcommand (`setrlimit` → `exec` compiler), backend pod without SA token (`automountServiceAccountToken: false`) and without mounted secrets. Landlock (toolchain read-only + own workspace read/write) is **V**: isolated PoC; MUST once validated; if it fails, cross-workspace read remains a documented residual risk (README / evaluation). `RLIMIT_NPROC` is per UID (backend threads count) → value with margin, ≥ 2 processes (clang + wasm-ld). Rlimit values stay **D** until measured.
- Q2 WASI import allowlist (option c, 2026-12-09): two layers — post-compile import check + runtime config. Allowed: fd I/O (`fd_write`, `fd_read`, `fd_close`, `fd_seek`, `fd_fdstat_get`), `proc_exit`, `args_*`, `environ_*`, `clock_*`, `random_get`, `sched_yield`. Denied: `path_*`, `fd_prestat_*`, `fd_readdir` (filesystem), `sock_*` (network), `poll_oneoff` (blocking host call bypasses epoch interruption → closes the main A9 path). Rejection message names the denied import. Allowlist is a single source of truth (J1); exact list **V** — confirmed by building sample programs (printf, time, rand, malloc) with wasi-sdk (part of A2), incl. whether wasi-libc pulls `fd_prestat_*` without `fopen`. Runtime rules (MUST): W1 Wasmtime `Config` / `Linker` / `WasiConfig` / Store limits built at one construction point in `internal/wasm`; W2 10 MB via Store limiter, declared initial memory above the cap → resource-limit error, tables and instances also bounded; W3 no inherited stdin / env / args (args = program name only), no on-disk module cache, unneeded wasm features (threads, component model) disabled; W4 profiling (**P**) never adds or relaxes capabilities, preopens, imports or limits — sandbox config identical with and without profiling, compared by a test (Phase 6).
- Q3 Application level (2026-12-09): S1 two size caps — `httpapi` body cap > `run` source cap (values A3, **D**). S2 responses carry only outcome, guest stdout/stderr, compiler diagnostics, trap kind / exit code; never Go error strings, host paths or wrapped internal messages; internal errors → fixed message + `trace_id`. S3 compiler receives relative `main.c` (cwd = workspace) so diagnostics carry no host path. S4 `GET /s/:id` `Location` rebuilt from configured gateway base + re-validated CID, never a stored string (bonus; applies when implemented). S5 IPFS directory holds source and output only. S6 same origin `lgtm.local`, no CORS headers, `Content-Security-Policy: default-src 'self'` + `X-Content-Type-Options: nosniff` (where set decided at implementation). S7 UI notice that Run publishes code and output publicly and permanently on IPFS (one line in DESIGN.md). Abuse / IPFS storage exhaustion: option (a) — source cap bounds per-upload size; residual risk documented in README / evaluation. App-level rate limit (c) rejected.
- Q4 Kubernetes least privilege (2026-12-09): K1 own workloads (frontend, backend, Kubo, verification peer): `runAsNonRoot`, `allowPrivilegeEscalation: false`, drop ALL capabilities, `seccompProfile: RuntimeDefault`, `readOnlyRootFilesystem: true`; writable paths only via emptyDir / PVC; workspace emptyDir has `sizeLimit` (Landlock vs RuntimeDefault compatibility is part of Q1 **V**). K2 third-party charts keep upstream defaults; anything weaker than K1 is listed with reason in the `security.md` exception table (e.g. Node Exporter hostPID + read-only host mounts). K3 `automountServiceAccountToken: false` by default; exceptions Collector and kube-state-metrics only. K4 RBAC verbs `get` / `list` / `watch` only, no wildcards, no `secrets`, only the two bindings in infrastructure.md §7. K5 `ipfs.lgtm.local` routes to gateway port 8080 only; `/api/v0` never exposed; gateway read-only. K6 no NodePort / LoadBalancer except swarm 4001 (exposure mechanism stays **D**). NetworkPolicy scope option (b): default-deny ingress in the app namespace with explicit allows; backend egress allowlist = Kubo RPC, verification peer RPC, Collector, DNS; Mimir / Loki / Tempo ingress only from Collector (write) and Grafana (query); Kubo egress unrestricted (public swarm). Verification-peer no-direct-peering mechanism stays **D**; enforcement stays **V**, verified by Phase 6 deny tests. Rejected: (a) targeted only, (c) cluster-wide ingress + egress default-deny.
- Q5 Secrets / SQLite / telemetry (2026-12-09): X1 backend holds no secret in env, files or mounts (compiler under the same UID can `#include "/proc/1/environ"`; generalises Q1 SA-token rule). X2 no Kubo RPC auth token (would violate X1); protection by NetworkPolicy (b) only. X3 secrets never in git; generated by the Makefile at deploy time into Kubernetes Secrets; never printed or logged. X4 SQLite holds only short ID → CID; parameterized queries only; file mode 0600; PVC mounted by backend only. X5 compiler diagnostics and guest stdout / stderr never recorded in logs, spans or metrics (diagnostics quote source lines); only size, truncation flag, exit code, outcome. X6 client IP and User-Agent not recorded; HTTP instrumentation defaults (`client.address`, `user_agent.original`) removed (location decided at implementation). X7 Collector / Mimir / Loki / Tempo receivers unauthenticated, protected by NetworkPolicy (b), never exposed outside the cluster. Grafana access option (a): login required, anonymous disabled, admin password generated per X3. Rejected: (b) anonymous Viewer (Explore needed for span → logs and exemplars), (c) anonymous Admin.
- Q6 Supply chain and scanners (option b, 2026-12-09): P1 everything pinned — `go.sum`, committed npm lockfile + `npm ci`, base images by digest, Helm chart versions, Kubo version. P2 external binaries / tarballs in Dockerfiles (wasi-sdk, clang) verified by checksum; no `curl | sh`. P3 CI actions and tools pinned by commit SHA / checksum, never mutable tags (when CI is introduced). P4 runtime dependency approval requests include a known-vulnerability lookup besides license, maintenance and alternatives. Pre-approved scanners: `govulncheck`, `gosec` (golangci-lint linter), `npm audit --omit=dev`, Trivy (image CVEs, Kubernetes manifest misconfig for K1–K6, repository secret scan for X3), Trivy itself pinned per P3. Fail thresholds: `govulncheck` any finding; Trivy HIGH / CRITICAL with a fix available; misconfig not in the K2 exception table; npm audit high or above. Status: not configured. Rejected: (a) no image / manifest scanning, (c) grype + kube-linter + gitleaks.
- Q7 Agent execution permissions (option b, 2026-12-09): G1 malicious / resource-exhaustion fixtures built only for the wasm target and run only in the project sandbox or the backend container inside the VM; never compiled or run natively. G2 sandbox settings (limits, allowlist, preopens, capabilities, rlimits, Landlock, security context, NetworkPolicy) never relaxed, even temporarily, for debugging or tests; if relaxation seems needed → stop and report. G3 no reading Kubernetes Secret resources or printing secret values via `kubectl`; existence / metadata only. G4 target deny list for `.claude/settings.json` (`kubectl get|describe secret*`, `**/.env*` reads, direct reviewer CLIs, commit / push = ask), status not implemented, path-based deny noted as bypassable; implementation needs separate approval. Rejected: (a) reference only, (c) write `.claude/settings.json` now (out of task scope).
- Rule ID prefixes in `rules/security.md` (to avoid clashes with clean-architecture `P` / `W` and status tags C / P / V / D): B compiler (build) isolation, I WASI imports and runtime (Q2 W1–W4 → I2–I5), S application, K Kubernetes, N NetworkPolicy, X secrets / data / telemetry, SC supply chain (Q6 P1–P4 → SC1–SC4), G agent execution.

**Phase 6 — Testing Rules**
- Q1 Validation levels (2026-12-09): L0 Builds (build, `tsc`, lint) → L1 Tested (unit / adapter tests with fake ports, `-race`, `goleak`) → L2 Integrated (real clang / wasi-sdk, Wasmtime, Kubo, Collector, in backend container or cluster) → L3 Requirement complete (deployed by `make` on the VM cluster, evidence in subject terms) → L4 Production-ready (L3 + failure-path tests, security / testing gates green, residual risks in README). Each level includes the previous one. Individual L3 uses the dev VM; clean `make` on a fresh VM is a mandatory gate only for "mandatory validated" (AGENTS.md §4) and right before evaluation. Manual checks (external gateway, Grafana clicks) MUST NOT be marked done by an agent: agent supplies procedure + expected result, L3 only after the human records the result with date. Agents MUST state the reached level in reports; defined in `rules/testing.md` as the content of the agent-workflow.md §8 Validation line (agent-workflow.md unchanged). Rejected: unit / integration / e2e three-tier as completion criteria; coverage percentage.
- Q2 Availability verification scope (option b, 2026-12-09): reclassified as part of Deep IPFS Integration (bonus); design (application.md §8.2 C items) unchanged, only implementation timing moves. Mandatory public-gateway availability proven by the manual L3 external check. Verifier port, `internal/verify`, verification peer workload, NetworkPolicy allows for peer RPC and availability metric / panel created when Deep IPFS starts (P2). Docs updated: application.md §1 / §6 / §6.1 / §8.2, infrastructure.md §3 / §9, clean-architecture.md §1 / §2 P2, security.md N1 / N2, observability.md §2.1 metric row / §6.1 exemplar row. Diagrams unchanged (they mark no bonus components). Rejected: (a) mandatory, (c) backend HTTP check against a public gateway (new mechanism, conflicts with N2 egress allowlist).
- Q3 Mandatory Definition of Done (2026-12-09): requirement → L3 evidence map, A = automated against the deployed cluster, M = manual, human-recorded with date. Infra: fresh-VM `make` + all pods Ready (M, gate only); three hostnames respond (A). Backend: `POST /api/run` success / compile error / runtime trap → expected outcomes (A). Security: violation fixture per limit (network, filesystem, 10 MB, 5 s, 10 kB) → expected outcome, wasm-only per G1 (A). IPFS: gateway CID lists source + output with matching content (A); `ipfs.io/ipfs/<CID>` from another device / network (M). Traces: Tempo API — root / compilation / execution / IPFS upload spans, error status, CID attribute (A). Metrics: Mimir success / failure / total delta (A). Dashboards: provisioned JSON (A) + panels show data (M). Correlation: "Logs for this span", exemplar → trace (M). Frontend: seven elements by checklist (M). README: ch. VI checklist (M). Automated evidence = one shell + `curl` + `jq` cluster smoke script behind a `make` target (e.g. `make check`), querying Tempo / Mimir HTTP APIs; usable live at evaluation. Frontend: manual checklist in mandatory; outcome-union parsing and state transitions protected by L1 unit tests. Rejected: Go tests against the cluster (build-tag overhead); Playwright (unapproved tool + browser binaries; revisit only on recurrence).
- Q4 Test runners and L2 location (2026-12-09): Go — standard `testing` only (table-driven, `errors.Is`); L1 with fake ports runs anywhere via `go test -race ./...`; L2 behind `//go:build integration` (real clang / wasi-sdk in `internal/compiler`, real Wasmtime in `internal/wasm`) MUST run inside a build stage of the backend Dockerfile so toolchain, rlimits and cgo match production; host-toolchain passes do not count as L2. `internal/ipfs` real-Kubo coverage = Q3 smoke script, no separate L2 test in mandatory. TS — Vitest only (pre-approved dev tool), no `@testing-library/react` / `jsdom`; testable logic (`src/api/` union parsing, execution state transitions) kept as pure functions / reducer outside components. J1 contract test: Go test generates the outcome-name JSON fixture, CI diffs it against the committed fixture, Vitest checks the TS union against it. Rejected: `testify`, `go-cmp`; Jest; `node:test`; DOM component tests.
- Q5 NetworkPolicy deny tests (2026-12-09): every deny check MUST be paired with a positive control on the same target through an allowed path. Mechanism: one-shot probe pod (`curlimages/curl` pinned by digest, approved as test tool; K1 security context; deleted after the test). N2 tested by a probe carrying only the backend's NetworkPolicy labels; manifest constraint: the backend Service selector requires one label beyond the policy selector so the probe never becomes an endpoint (recorded in `rules/testing.md`). Pairs: N1 unlabeled probe → backend, Kubo RPC 5001 denied / `lgtm.local` via ingress succeeds; N2 backend-labeled probe → external IP, Grafana denied / Kubo RPC, Collector, DNS succeed; N3 unlabeled probe → Mimir, Loki, Tempo denied / Grafana datasource health + smoke Tempo / Mimir queries succeed. Runs as a separate step of `make check`. First pass → human approves N1–N3 enforcement V → C; failure → stop and report, no workaround. Rejected: `kubectl debug` ephemeral container (permanent pod spec change); review-only N2; `busybox` `wget` (cannot distinguish refusal from timeout reliably).
- Q6 Deep IPFS validation gate (2026-12-09): isolated PoC MUST precede implementation; code in `poc/deep-ipfs/` outside the product tree and outside Makefile / build, run in a separate cluster namespace without relaxing security (G2), results (Kubo version, observed spans, verdict, date) recorded in observability.md §3.3, PoC code deleted once the implementation lands. Pass criteria with a pinned Kubo version, judged from Tempo: D1 Kubo exports OTLP spans visible in Tempo; D2 add RPC with `traceparent` → Kubo spans share the trace ID and are children of the app `ipfs upload` span; D3 inventory of existing Kubo spans, docs / dashboards reference only observed spans; D4 verification peer never directly connected to the IPFS node during measurement (peer list), result decides the enforcement **D**; D5 (A7) record what same-VM / same-NAT peers measure, label metric / panel "independent in-cluster peer retrieval latency", never "global propagation time". Partial failure → agent presents results and options, human decides; no agent-chosen workaround; half-working bonus is not the default. PoC order (Deep IPFS and Profiling): bonus PoCs only after "mandatory validated"; PoCs blocking mandatory first (A2, A8, A9, A10, R4, B5 Landlock).
- Q7 Performance Profiling validation gate (2026-12-09): I5 kept — memory measured only as linear memory growth (`memory.grow` via host Store limiter, no new import), labelled "linear memory growth" in UI / docs; malloc-level allocator instrumentation rejected by default (would need a new host import → I1 / I5 exception, human decision). PoC MUST precede implementation, same form as Q6 (`poc/profiling/`, separate namespace, results in observability.md §7); Pyroscope (new workload / runtime dependency) approved before the PoC starts. Pass criteria with a pinned Wasmtime version: PF1 guest profiler reachable from Go (wasmtime-go, else Wasmtime C API via cgo inside `internal/wasm` only); PF2 converted output (e.g. pprof) shows a flame graph with guest function names (name section kept in C builds); PF3 stored in Pyroscope, Grafana trace-to-profiles opens it by span ID; PF4 linear memory growth recorded without imports; PF5 fixture set (CPU-heavy, memory-heavy, typical) — identical outcomes with / without profiling and median wall-time overhead ≤ 10 % (initial, revisit after PoC); outcome equality required only for fixtures within limit − overhead margin, boundary flips documented as residual risk in README / evaluation; raising limits while profiling rejected (I5); PF6 I5 configuration comparison test passes. Partial failure (e.g. PF1 fails, only host CPU profile) → results + options, human decides.
- Q8 Frontend lint gaps (2026-12-09): `no-danger` via ESLint core `no-restricted-syntax` (`JSXAttribute[name.name='dangerouslySetInnerHTML']`), `eslint-plugin-react` rejected; CSS Modules `.d.ts` generation stays a check candidate (generator not approved, add on recurrence); `eslint-plugin-react-hooks` approved (`rules-of-hooks`, `exhaustive-deps`; React team, MIT, dev-only); contrast table check = small Node script in the repo. Docs updated: DESIGN.md §11, clean-code.md §4.
- Q9 Gate execution points (2026-12-09): Makefile targets are the single gate entry point for agents, human and evaluator — `make lint` (L0: gofmt, go vet, golangci-lint, tsc, ESLint, stylelint, Prettier check, `CGO_ENABLED=0` core build, `recover(` location, contrast script), `make test` (L1: `go test -race ./...` with goleak, Vitest, J1 fixture diff), `make test-integration` (L2: `go test -tags=integration` in the backend Dockerfile build stage), `make scan` (`govulncheck`, `npm audit --omit=dev`, Trivy image / misconfig / secret), `make check` (L3 automated: smoke script + NetworkPolicy deny tests against the deployed cluster). MUST run: before reviewer calls — lint + test (+ test-integration when compiler / wasm adapters, Dockerfile or sandbox config change); before requesting commit approval — lint, test, test-integration, scan; after manifest / Helm / Makefile changes — check after deploy; "mandatory validated" and pre-evaluation — fresh-VM `make` → check → manual checklist. "CI check" wording replaced by Makefile gate target (clean-code §5 R8 row — `recover(` check adopted, no longer candidate; clean-architecture §8; DESIGN.md §11; security.md SC3). Default `make` (install + deploy) never depends on test targets. Rejected: single `make verify`; pre-commit hooks. Deferred: CI (GitHub Actions etc.).
- Q10 Document structure and validation record (2026-12-09): `rules/testing.md` §1 levels, §2 gate targets, §3 test layers (pointer table to other rules' test sets), §4 mandatory DoD, §5 cluster checks, §6 bonus gates, §7 approved test tools, §8 enforcement map; rule IDs TS1–TS25; Deep IPFS gates renamed DI1–DI5 (avoid clash with status tag D). Human-recorded results in new `docs/validation.md` (option a): manual checklist M1–M8, gate runs, PoC verdict summary. Rejected: (b) "Last verified" column in testing.md, (c) README section.

### Proposed

- (none)

### Requires Technical Validation

- Codex `-s read-only` enforcement
- A2 toolchains (C / wasi-sdk first), A6 guest profiling incl. Go bindings, A7 availability latency meaning
- A8 10 kB output cap with wasmtime-go, A9 epoch vs blocked host calls, A10 runtime-initialization timeout enforcement
- Wasmtime Go bindings: explicit `Close` API availability (Phase 3 R4)
- O3 Kubo trace context / spans, O4 end-to-end exemplars, O5 profiling pipeline
- k3s NetworkPolicy enforcement
- Landlock for the compiler process: VM kernel support, containerd default seccomp allowing landlock syscalls, `golang.org/x/sys/unix` sufficiency vs `go-landlock` (runtime dependency → approval) (Phase 5 Q1)
- Exact WASI import allowlist (security.md I1) via wasi-sdk sample builds (part of A2)
- Kubo image under K1 security context (non-root, read-only root filesystem); otherwise K2 exception
- Codex actually reads `rules/clean-code.md` when referenced from the §6 prompt (check on first Codex review: R1–R7-based findings appear)

### Deferred

- **A12 orphan pins after IPFS upload timeout: MUST be decided before the IPFS upload stage is implemented** (human request 2026-12-09; R6 deliberately does not cover it). Recorded in `application.md` A12.
- **Pre-loaded example code: re-review before evaluation.** Currently `hello, world`; the subject asks for an example that "demonstrates the language's capabilities".
- A4 slot count, verification bound, short ID length / retries; A11 SQLite busy timeout
- Ingress controller (k3s default Traefik)
- Rate limiting against IPFS storage exhaustion: revisit when bonus work starts, weighing opportunity cost (Traefik `RateLimit` middleware candidate) (Phase 5 Q3)
- Herdr skill installation; `.claude/settings.json` permissions implementation
- CI pipeline (Makefile targets are the gate entry point until then) (Phase 6 Q9)
- `agent-workflow.md` opening line ("priority rule") kept as-is; interpreted by scope in AGENTS.md §1
- Pre-existing, out of scope: README.md does not yet follow subject ch. VI format; observability.md §3.4 precedes §3.3

### Rejected

- Direct reviewer CLI invocation; hybrid Herdr/CLI
- Manual (human) reviewer pane launch
- agy `--mode plan` / `--sandbox` / `/permissions` alone as read-only guarantee (validation failed)
- Strict (no structure) and parallel bonus development
- Monaco editor; two-theme (system preference) support; Tailwind; UI component libraries
- Cancel control; staged progress indicators
- Compiler isolation via bubblewrap / nsjail / per-slot UID (needs user namespaces or `CAP_SETUID`, conflicts with drop-ALL capabilities) (Phase 5 Q1)
- Biome (ESLint / stylelint plugin ecosystem needed for DESIGN.md §11); `gofumpt`; `clang-tidy` (C is guest example code only)

## Resume Point

- Current phase: harness setup complete (approved 2026-12-10)
- Last confirmed decision: `rules/testing.md` and `docs/validation.md` written (Phase 6 done)
- Cross-document review (2026-12-10): one Gemini review done, `safe to ship: no`, 4 high / 8 med. Applied: allocator wording, rejection counters (T1), DoD rows + `source.hash`, bonus qualifiers, DI5 label, validation.md O4 / K1 rows. Own findings applied: TS12 non-root in VM, deny-test controls per target. Deferred: duplicated security clauses in specifications (drift fixed; approved in Phase 5)
- Approved 2026-12-10 after the review: TS16 queries Tempo / Mimir via a one-shot Job through the Grafana API (Secret reference, no port-forward); S2 adds CID / IPFS URL, truncation flag, short URL (bonus); G4 adds DB CLIs; AGENTS.md §5 adds `rules/security.md`; compile workspace = emptyDir (C), `sizeLimit` **D**
- Pending answer: none
- A2 PoC done for C (2026-12-10): I1 confirmed, stack 1 MiB inside the 10 MB limit, `clock()` enabled, S3 revised (application.md §4.1)
- Clean code rules strengthened (2026-12-10): F1–F14 and E7 added, J4 replaced; R1 allows owner-returning constructors (not slot / workspace); F1–F6 also cover TypeScript functions without JSX; `funlen`, `gocyclo`, `revive`, `mnd`, `unused`, `goimports` approved. Two review cycles used, both reviewers `safe to ship: no`; later fixes not re-reviewed
- Next: remaining blocking PoCs A8, A9, A10, R4 (Wasmtime Go bindings), B5 (Landlock)
