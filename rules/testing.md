# Testing Rules

Validation levels, gate targets, test layers, the mandatory Definition of Done and the bonus validation gates.
Rule levels: **MUST** / **SHOULD** / **MAY**. Enforcement status: §8. Status tags (**C** / **P** / **V** / **D**):
`docs/specifications/application.md`. Human-recorded results and manual checklists: `docs/validation.md`.

No coverage percentage is required: tests protect subject requirements and failure paths, not line counts.
Trivial code (getters, wiring in `cmd/server`, plain data types) needs no dedicated test.

## 1. Validation levels

Each level includes the previous one.

| Level | Name | Reached when | Does not prove |
|---|---|---|---|
| L0 | Builds | Go build, `tsc` and `make lint` pass | Behaviour |
| L1 | Tested | `make test` passes (fake ports, `-race`, `goleak`, Vitest) | Behaviour with real dependencies |
| L2 | Integrated | `make test-integration` passes against real clang / wasi-sdk and Wasmtime; real Kubo and Collector through `make check` | Deployment and subject-level behaviour |
| L3 | Requirement complete | Deployed by `make` on the VM cluster and every evidence item of the requirement in §4 is satisfied | Reproducibility on a fresh VM, operational quality |
| L4 | Production-ready | L3 + failure-path tests (§3) + `make scan` clean + residual risks stated in README | — |

| ID | Rule | Level |
|---|---|---|
| TS1 | Every work report states the reached level and what is not yet validated (e.g. "L1; real Kubo not validated"). This is the content of the Verification line of the final `[DONE]` report (`agent-workflow.md` §8) | MUST |
| TS2 | An agent never marks a manual (M) evidence item as done. It supplies the procedure and expected result; the item counts only after the human records the result with a date in `docs/validation.md` | MUST |
| TS3 | Individual L3 uses the development VM. A clean `make` on a fresh VM is required for "mandatory validated" (`AGENTS.md` §4, bonus start condition) and right before evaluation | MUST |
| TS4 | Passing tests with a host toolchain (e.g. local clang) does not count as L2 | MUST |

## 2. Gate targets

Makefile targets are the single gate entry point for agents, the human and evaluators. Wherever another document
says "CI", it means these targets until a CI pipeline exists (Deferred); a future CI calls the same targets.

| Target | Contents | Level |
|---|---|---|
| `make lint` | `gofmt`, `go vet`, `golangci-lint` (incl. `goimports`), `tsc`, ESLint, stylelint, Prettier check, `CGO_ENABLED=0 go build ./internal/run/...`, `recover(` only in `internal/httpapi`, unapproved lint suppression directives (`rules/clean-code.md` F13), contrast table script (`DESIGN.md` §11) | L0 |
| `make test` | `go test -race ./...` with `goleak`, Vitest, J1 outcome fixture diff | L1 |
| `make test-integration` | `go test -tags=integration ./...` inside a build stage of the backend Dockerfile | L2 |
| `make scan` | `govulncheck`, `npm audit --omit=dev`, Trivy image / misconfiguration / secret scan (thresholds: `rules/security.md` §7) | Security gate |
| `make check` | Cluster smoke script and NetworkPolicy deny tests against the deployed cluster (§5) | L3 automated part |
| `make check-failures` | Injects one infrastructure fault at a time in the deployed cluster: a stopped or frozen dependency, a short URL volume that refuses writes, a deleted or killed backend; checks the specified behaviour and restores each ([`docs/milestones.md`](../docs/milestones.md) §4, 2026-12-16; extended 2026-12-24). Development VM only, after `make check` | L3 automated part |

| ID | When | Required targets | Level |
|---|---|---|---|
| TS5 | Before calling a reviewer (`agent-workflow.md` §3 step 2) | `lint`, `test`; plus `test-integration` when compiler or wasm adapters, the backend Dockerfile or sandbox configuration changed | MUST |
| TS6 | Before requesting commit approval | `lint`, `test`, `test-integration`, `scan` | MUST |
| TS7 | After changing manifests, Helm values or the Makefile | Deploy, then `check` | MUST |
| TS8 | "Mandatory validated" and pre-evaluation | Fresh VM: `make` → `check` → manual checklist in `docs/validation.md` | MUST |
| TS9 | The default `make` target (install and deploy, subject ch. IV) never depends on a test target | MUST |

No pre-commit hooks: commits already require approval after TS6.

## 3. Test layers

| ID | Rule | Level |
|---|---|---|
| TS10 | Go tests use the standard `testing` package only (table-driven, `errors.Is` / `errors.As`); no assertion libraries | MUST |
| TS11 | L1 replaces ports with fakes and runs anywhere. Failure injection goes through ports (`rules/clean-architecture.md` §2) | MUST |
| TS12 | L2 tests run inside the VM as a non-root user (rlimits such as `RLIMIT_NPROC` do not bind root; G1), carry `//go:build integration` and cover `internal/compiler` (real clang / wasi-sdk) and `internal/wasm` (real Wasmtime). `internal/ipfs` against real Kubo is covered by `make check`, not by a separate L2 test | MUST |
| TS13 | Frontend tests use Vitest without DOM (`@testing-library/react`, `jsdom` are not used). Testable logic — `src/api/` response union parsing and execution state transitions — lives in pure functions or a reducer outside components | MUST |
| TS14 | J1 contract test: a Go test generates the outcome-name JSON fixture; `make test` fails when it differs from the committed fixture; a Vitest test checks the TS union against the same fixture | MUST |
| TS15 | Malicious and resource-exhaustion fixtures follow `rules/security.md` G1 (wasm target only, never native) | MUST |

Required test sets owned by other documents (not repeated here):

| Source | Tests |
|---|---|
| `rules/clean-code.md` R7, E5 | Slot / workspace release on every post-slot failure path; `Outcome` zero value |
| `rules/clean-architecture.md` §2 | Verifier failure never changes the outcome (Deep IPFS bonus) |
| `rules/security.md` §10 | B1–B4, S3 compiler adapter; I1 import check; I2–I5 sandbox and configuration comparison; S1, S2, S4, S6 `httpapi`; X5, X6 telemetry absence |
| `agent-workflow.md` §3 | Reproduction test for every reviewer-reported bug before the fix |

## 4. Mandatory Definition of Done

A requirement is complete (L3) only when every evidence item in its row is satisfied. A = automated by
`make check` unless the row names another target; M = manual, recorded by the human in `docs/validation.md` (TS2).

| Area | Requirement (subject) | Evidence | Kind |
|---|---|---|---|
| Infrastructure | `make` installs and deploys everything on a new VM | Fresh-VM clean run; all pods Ready (TS3) | M |
| Infrastructure | `lgtm.local`, `grafana.lgtm.local`, `ipfs.lgtm.local` | Each hostname answers over HTTP | A |
| Backend | Receive code, compile to WASM, run in WASI, capture output, return results | `POST /api/run` with success, compile-error and runtime-trap examples returns the expected outcomes | A |
| Security | No network, no filesystem, 10 MB memory, 5 s time, 10 kB output | One violation fixture per limit returns the expected outcome | A |
| IPFS | Directory with source and output; link `ipfs.lgtm.local/ipfs/<CID>` | Gateway listing of the CID holds exactly `main.c`, `stdout.txt` and `stderr.txt` with matching content | A |
| IPFS | Same CID resolves on public gateways | `ipfs.orbitor.dev/ipfs/<CID>` opened from a different device or network | M |
| Traces | Root, compilation, execution and IPFS upload spans; errors marked; code identifier | Tempo through Grafana (TS16): span names, error status on a failing run, `source.hash` on every run including failures, `ipfs.cid` on successful uploads | A |
| Traces | An error of a failing service is marked too, e.g. IPFS being down (subject 1.2) | `make check-failures`: with Kubo stopped, only the `ipfs.upload` span has the error status | A |
| Metrics | Successful, failed and total executions | Mimir through Grafana (TS16): values change by the expected delta across the smoke runs | A |
| Dashboards | Dashboard 1 (3 panels, 2 by language, 2 for short URLs, 2 for Deep IPFS verification, 4 of 2026-12-23), Dashboard 2 (4 panels, 2 of 2026-12-23) | Dashboards provisioned (A); every panel shows data (M) | A + M |
| Correlation | "Logs for this span"; exemplar on a duration graph opens the trace | Through Grafana (TS16): every backend span of the smoke traces has a log record with its span ID (Kubo spans have no log record and are checked apart: at least one IPFS node span is a child of `ipfs.upload`, DEC-09, 2026-12-19), and an exemplar of the duration histogram leads to its trace (A); both clicked in Grafana (M) | A + M |
| Stack | Grafana, Loki, Tempo, Mimir and OpenTelemetry Collector deployed | All five workloads Ready | A |
| Constraints | No cloud services; everything runs inside the VM | Manual checklist | M |
| Delivery | Repository contains Makefile, README, manifests and configuration, frontend and backend source, dashboards | Manual checklist (`infrastructure.md` §10) | M |
| Frontend | Editor, pre-loaded example, Run button, execution feedback, error display, output display, IPFS link | Manual checklist | M |
| README | Subject ch. VI format | Manual checklist | M |

## 5. Cluster checks (`make check`)

| ID | Rule | Level |
|---|---|---|
| TS16 | The smoke script uses shell, `curl` and `jq` only. Tempo, Mimir and Loki are queried through the Grafana HTTP API by a one-shot in-cluster Job (`curlimages/curl`, K1) in Grafana's namespace; the Grafana password reaches the Job only as a Secret reference and is never printed, and the host parses the Job output with `jq`. `kubectl port-forward` is not used: it can bypass network policies | MUST |
| TS17 | Every deny check is paired with a positive control on the same target through an allowed path; a deny check without its control does not count | MUST |
| TS18 | Deny checks run from a one-shot probe pod (`curlimages/curl` pinned by digest, K1 security context) deleted after the test | MUST |
| TS19 | The backend Service selector requires one label beyond the backend NetworkPolicy selector, so a probe carrying only the policy labels never becomes a Service endpoint | MUST |
| TS26 | `make check` runs every example of `frontend/src/examples/examples.json` through the ingress and compares the response with the expected result there. It runs after the TS16 counter check, whose exact delta it would change | MUST |
| TS20 | A failing deny test stops the work and is reported; network policies are never relaxed to make it pass (`rules/security.md` G2) | MUST |

| Rule | Deny | Positive control |
|---|---|---|
| N1 | Unlabeled probe → backend, Kubo RPC (5001) | Backend: `lgtm.local/api` through the ingress; Kubo RPC: the N2 probe |
| N2 | Probe with backend policy labels → external IP, Grafana | External IP: unlabeled probe; Grafana: through the ingress; same probe → Kubo RPC, Collector, DNS |
| N3 | Unlabeled probe → Mimir, Loki, Tempo | Grafana data source health for all three; the TS16 Job's Tempo / Mimir queries |

N1–N3 enforcement is **C** (human decision 2026-12-15): every deny test and positive control passed in both
`make check` runs on a fresh VM that day.

## 6. Bonus validation gates

Integrations drawn in the Mermaid diagrams are not validated by being drawn.

| ID | Rule | Level |
|---|---|---|
| TS21 | Deep IPFS Integration and Performance Profiling each require an isolated PoC that passes its gates before implementation | MUST |
| TS22 | PoC code lives in `poc/<name>/`, outside the product tree and outside the Makefile build; it runs in a separate cluster namespace without relaxing any security setting (G2); it is deleted once the implementation lands. Exception (human decision 2026-12-15): `poc/wasmtime-go/` stays, because `docs/reminders.md` requires re-running its A9 tests. Results of removed PoCs: `docs/poc/` | MUST |
| TS23 | PoC results (pinned versions, observations, verdict per gate, date) are recorded in the owning specification section and summarised in `docs/validation.md` | MUST |
| TS24 | Bonus PoCs start only after "mandatory validated". PoCs blocking the mandatory part come first: A2, A8, A9, A10, R4, B5 | MUST |
| TS25 | On partial failure the agent presents results and options and stops; the human decides. No agent-chosen workaround, and a half-working bonus is not the default (subject: bonus must be production-quality) | MUST |

### 6.1 Deep IPFS Integration (pinned Kubo version, judged from Tempo)

| Gate | Pass criterion |
|---|---|
| DI1 | Kubo exports OTLP spans through the Collector; they are visible in Tempo |
| DI2 | An add RPC carrying `traceparent` produces Kubo spans with the same trace ID, as children of the application `ipfs upload` span |
| DI3 | Inventory of the Kubo spans that actually exist (add, pin, blockstore, routing, retrieval); documents and dashboards reference only observed spans |
| DI4 | The verification peer has no connection to the IPFS node before discovery completes (peer list) and no in-cluster path to it (`infrastructure.md` §6) |
| DI5 | The verification peer finds the IPFS node as a provider through public routing within the bound (`application.md` §6.1). The metric and panel are labelled "public provider discovery latency", never retrieval or "global propagation time" |

### 6.2 Performance Profiling (pinned Wasmtime version)

Revised by the human on 2026-12-22: no Pyroscope and no flame graph; the profile goes into the execution span
(`docs/milestones.md` §6.1). Memory is shown in two ways: the size of the linear memory, read by the host for every
language, and allocations counted inside the guest for C, Rust and AssemblyScript. Counting is allowed only without an
added import: the earlier ban assumed that it needs one, and the PoC showed that it does not. A counter comes from the
guest, so it is untrusted and labelled as such.

| Gate | Pass criterion |
|---|---|
| PF1 | The guest profiler is reachable from Go: Wasmtime Go bindings, otherwise the Wasmtime C API through cgo inside `internal/wasm` only |
| PF2 | The expected guest function leads the hottest functions of a CPU-heavy and a memory-heavy fixture; a program too short for a sample is reported as "no sample", never as a ranking |
| PF3 | An execution span sent through the Collector to Tempo shows CPU time, memory and hottest functions of the same run in Grafana |
| PF4 | Without any added import: initial, peak and grown linear memory match a guest of known size, labelled "linear memory"; allocation count and requested bytes match a guest with a known number of allocations in C, Rust and AssemblyScript. Go shows the linear memory only: exact counting would slow every Go program that allocates (PoC: +42 %) |
| PF5 | Fixture set (CPU-heavy, memory-heavy, typical): at least 20 alternating pairs, identical outcomes with and without profiling, and median wall-time overhead of the whole child process ≤ 10 %; the guest time and the absolute difference are published too. A guest that does nothing but allocate is measured and published, outside the 10 % (PoC: C +15 %, Rust +21 % of the guest time). Outcome equality is required only for fixtures inside limit minus overhead margin; boundary flips are a documented residual risk. Limits are never raised while profiling (I5) |
| PF6 | The I5 configuration comparison test passes |

## 7. Approved test tools

Pre-approved under `AGENTS.md` §3, in addition to `rules/clean-code.md` §4 and the scanners in `rules/security.md` §7.

| Tool | Use |
|---|---|
| Vitest | Frontend L1 tests and the J1 TS side |
| `curl`, `jq` | Cluster smoke script |
| `curlimages/curl` image (8.24.0, pinned by digest: [`infrastructure.md`](../docs/specifications/infrastructure.md) §3.1) | NetworkPolicy probe pod, smoke query Job (TS16) |

## 8. Enforcement map

Status (2026-12-15): the Makefile targets exist. Each target reports any part it cannot run yet as NOT CONFIGURED and
then exits with status 2, so an incomplete gate never passes. Until a mechanism runs, the rule is enforced only by review.

| Rule | Mechanism | Status |
|---|---|---|
| TS1, TS2 | Final summary review; `docs/validation.md` entries by the human | Review only |
| TS3, TS8 | Fresh-VM run recorded in `docs/validation.md` | Not configured |
| TS4, TS12 | `make test-integration` runs only in the Dockerfile build stage | Configured (2026-12-13): the `test` stage of `backend/Dockerfile`, as UID 10050 |
| TS5–TS7 | Agent procedure; reviewer checks that the summary lists the targets run | Review only |
| TS9 | Makefile review | Review only |
| TS10, TS13 | `depguard` deny for assertion libraries; ESLint `no-restricted-imports` for `@testing-library/*` and `jsdom`; Vitest `environment: "node"` | TS13 configured (2026-12-14, `frontend/eslint.config.js`, `frontend/vitest.config.ts`); `depguard` deny for assertion libraries: check candidate |
| TS11, TS14, TS15 | `make test` | `go test -race` runs on the backend (2026-12-13); Vitest runs on the frontend (2026-12-14); J1: `TestWireNamesMatchTheFixture` fails when `backend/internal/run/testdata/wire-names.json` (outcome, limit and warning names) is stale, and `src/api/wireNames.test.ts` checks the TypeScript union against it (2026-12-14) |
| TS16–TS20 | `make check` | Cluster, namespace, hosts and ingress checks configured; the smoke runs, the TS16 Job and the N1–N3 / TS19 deny tests with positive controls run (2026-12-14); N1–N3 enforcement **C** (human decision 2026-12-15) |
| TS21–TS25 | PoC records in specifications and `docs/validation.md`; review | Review only |
