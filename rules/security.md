# Security Rules

Security constraints for untrusted code handling, the cluster, data and agents. Rule levels: **MUST** / **SHOULD** /
**MAY**. Enforcement status: §10. Status tags (**C** / **P** / **V** / **D**): `docs/specifications/application.md`.
Changing a rule here, or Kubernetes security posture, RBAC or network policies, requires approval (`AGENTS.md` §5).

Threat model: anyone who can reach `lgtm.local` submits arbitrary source code, which is processed twice — by the
compiler (an ordinary process in the backend container) and by the WASI runtime. The deployment is a single local VM.

| Layer | Protects against | Section |
|---|---|---|
| Compiler isolation | File reads and embedding at compile time, inherited environment, resource exhaustion | §1 |
| WASI runtime | Network, filesystem, memory, time and output abuse at run time (subject V.1.3) | §2 |
| Application | Information leaks in responses, open redirects, unintended publication | §3 |
| Kubernetes | Privilege, exposure and lateral movement after an escape | §4, §5 |
| Data and telemetry | Secret and user-content leaks | §6 |
| Supply chain | Vulnerable or tampered dependencies | §7 |
| Agent execution | Damage or leaks caused by agents while developing | §8 |

Optional profiling and every bonus feature operate inside these rules; none of them may relax a mandatory restriction.

## 1. Compiler isolation

| ID | Rule | Level |
|---|---|---|
| B1 | The backend builds the compiler argv; the request can choose only the language. No user-supplied flags | MUST |
| B2 | `cmd.Env` is an explicit allowlist; the backend environment is never inherited | MUST |
| B3 | The workspace has a random name and mode `0700` under a parent directory with mode `0700` (2026-12-13: the compiler runs under the backend's own UID, so the others' search bit is not needed); the compiler cwd is the workspace and the source is passed as the fixed relative path of its language: `main.c`, `main.rs`, `main.go` or `main.ts` (2026-12-16) | MUST |
| B4 | Resource limits (`RLIMIT_CPU`, `RLIMIT_DATA`, `RLIMIT_FSIZE`, `RLIMIT_NOFILE`, `RLIMIT_NPROC`) are applied by re-executing the backend binary as a helper subcommand that calls `setrlimit` and then `exec`s the compiler. `RLIMIT_AS` is not used: it also counts address space that the Go runtime of the helper only reserves, and the helper can fail before `exec`. `RLIMIT_NPROC` counts every process and thread of the UID on the VM (backend threads and other pods included), hence the dedicated UID in K1. Values: `application.md` §4 (**C**, initial, 2026-12-11). Process group and reaping: R3 | MUST |
| B5 | Landlock restricts the compiler to read-only toolchain paths and read / write on its own workspace (this also blocks `/proc` and other workspaces). Implemented with `golang.org/x/sys/unix`; if the rules cannot be applied, the compiler is not started. Landlock does not revoke files that are already open, so the helper passes only the standard streams to the compiler (2026-12-11). Not a network control: UDP and MPTCP pass (N2). Validated by the B5 PoC (**C**, 2026-12-11; `application.md` §4.2) | MUST |
| B6 | Bubblewrap, nsjail and per-slot UIDs are not used (they need user namespaces or `CAP_SETUID`, contradicting K1) | MUST |

## 2. WASI runtime

Two layers: the post-compile import check (`application.md` §4) and the runtime configuration (`application.md` §5).

| ID | Rule | Level |
|---|---|---|
| I1 | Allowed imports, from `wasi_snapshot_preview1` only: fd I/O (`fd_write`, `fd_read`, `fd_close`, `fd_seek`, `fd_fdstat_get`), `proc_exit`, `args_get`, `args_sizes_get`, `environ_get`, `environ_sizes_get`, `clock_time_get`, `clock_res_get`, `random_get`, `sched_yield`. Only function imports are allowed. Denied: `path_*`, `fd_prestat_*`, `fd_readdir` (filesystem), `sock_*` (network), `poll_oneoff` (a blocking host call is not interrupted by epochs, A9). Any other import is rejected. The rejection names the denied import. The list is a single source of truth (J1); confirmed for C by the A2 PoC (**C**, 2026-12-10; `application.md` §4.1) | MUST |
| I2 | Wasmtime `Config`, `Linker`, `WasiConfig` and store limits are built at one construction point in `internal/wasm` | MUST |
| I3 | Memory is capped at 10 MB by the store limiter; a module declaring a larger initial memory is a resource-limit error. Table elements and instance counts are bounded too | MUST |
| I4 | No inherited stdin, environment or arguments (arguments: program name only); no on-disk module cache; unneeded wasm features (threads, component model) disabled | MUST |
| I5 | Profiling (bonus, MS13) never adds or relaxes capabilities, preopens, imports or limits; the sandbox configuration is identical with and without profiling | MUST |

## 3. Application

| ID | Rule | Level |
|---|---|---|
| S1 | Two size caps: HTTP body cap in `internal/httpapi`, source size cap in `internal/run`; the body cap exceeds the source cap. Values: source 64 KiB, body 512 KiB (`application.md` §3.3, 2026-12-13) | MUST |
| S2 | A response carries only the outcome, guest stdout / stderr and truncation flag, compiler diagnostics, limit kind, trap kind, exit code, sharing warning, CID / IPFS URL and short URL (bonus) (fields: `application.md` §3.3). Never Go error strings, host paths or wrapped internal messages. An invalid request or busy response returns a fixed message; an internal error returns a fixed message and the `trace_id` | MUST |
| S3 | Diagnostics contain no host path. Paths are relative to the workspace (B3). C and Go compile and link in separate steps; rustc links by itself with its temporary files in the workspace, and asc has no link step (2026-12-16). Crash diagnostics are disabled, Go also trims the workspace from panics, and the workspace and toolchain prefixes are removed before the response (A2 PoC, 2026-12-10). When the compiler or linker crashes, its output is discarded and the response carries a fixed message (2026-12-11). A crash is not recognisable by exit status alone: clang can crash with status 1, like an ordinary compile error (B5 PoC) | MUST |
| S4 | `GET /s/:short_id` builds `Location` from the configured gateway base and the re-validated CID, never from a stored string (bonus; applies when implemented) | MUST |
| S5 | The IPFS directory contains only the source and the execution output | MUST |
| S6 | Frontend and API share the origin `lgtm.local`; no CORS headers. Responses set `Content-Security-Policy: default-src 'self'` and `X-Content-Type-Options: nosniff` (where they are set: decided at implementation) | MUST |
| S7 | The UI states that Run publishes code and output publicly and permanently on IPFS (`DESIGN.md` §7) | MUST |

## 4. Kubernetes

| ID | Rule | Level |
|---|---|---|
| K1 | Frontend, backend, IPFS node and verification peer: `runAsNonRoot`, `allowPrivilegeEscalation: false`, `capabilities.drop: [ALL]`, `seccompProfile: RuntimeDefault`, `readOnlyRootFilesystem: true`. Writable paths only through emptyDir or PVC; the workspace emptyDir has a `sizeLimit`. The backend runs as UID 10050, which no other workload uses (B4, 2026-12-11). The Kubo image runs under these settings (**C**, 2026-12-11; `docs/poc/ipfs-k8s.md`) | MUST |
| K2 | Third-party workloads (Grafana, Loki, Tempo, Mimir, Collector, kube-state-metrics, Node Exporter) keep upstream defaults; every setting weaker than K1 is listed in the table below with its reason | MUST |
| K3 | `automountServiceAccountToken: false`, except the Collector and kube-state-metrics | MUST |
| K4 | RBAC verbs are `get`, `list`, `watch` only; no wildcards; no access to `secrets`. Only the two bindings in `infrastructure.md` §7 exist | MUST |
| K5 | `ipfs.lgtm.local` routes to the gateway port 8080 only; the RPC API (`/api/v0`, port 5001) is never exposed by any route. The gateway stays read-only | MUST |
| K6 | No NodePort or LoadBalancer Service. Swarm 4001 is exposed with `hostPort` 4001 TCP and UDP on the Kubo pod, as in the IPFS PoC (2026-12-13); any Trivy finding for it is listed in the K2 table with this reason | MUST |

K2 exceptions (filled in when manifests are written):

| Workload | Setting weaker than K1 | Reason |
|---|---|---|
| Node Exporter | Host PID namespace (Trivy KSV-0010), read-only `/proc` and `/sys` host mounts (Trivy KSV-0023, KSV-0121) | Host metrics (`infrastructure.md` §3, §8); approved values `docs/milestones.md` §5.3 DEC-06/07 |
| IPFS node | `hostPort` 4001 TCP and UDP (Trivy KSV-0024) | K6: public swarm reachability without a NodePort (2026-12-13) |

Every row with a Trivy ID is mirrored in `scripts/trivy-data/k2-exceptions.yaml`, the ignore file of `make scan`
(2026-12-14). Mimir, Loki, Tempo, the Collector and Grafana run under the K1 settings, with UIDs above 10000, so they
have no row.

## 5. Network policies

Enforcement by the k3s network policy controller is **C** (human decision 2026-12-15); verified by deny tests (`rules/testing.md` §5).

| ID | Rule | Level |
|---|---|---|
| N1 | The application namespace has a default-deny ingress policy plus explicit allows (ingress controller → frontend / backend / IPFS gateway; backend → IPFS RPC and verification peer RPC) | MUST |
| N2 | Backend egress is limited to IPFS RPC, verification peer RPC (Deep IPFS bonus), the Collector and DNS. IPFS node egress is unrestricted (public swarm). Verification peer egress is limited to DNS, its Collector traces receiver and public addresses (no private range) | MUST |
| N3 | Mimir, Loki and Tempo accept ingress only from the Collector (write) and Grafana (query); the Collector accepts OTLP only from in-cluster producers: the backend on 4317, and each Kubo peer only on its own traces receiver (4319 IPFS node, 4320 verification peer) | MUST |

The verification peer is kept from connecting to the IPFS node by its egress policy, `Swarm.AddrFilters` on every private range and mDNS off (`infrastructure.md` §6) (human decision 2026-12-19, `docs/milestones.md` §5.4).

## 6. Secrets, data and telemetry

| ID | Rule | Level |
|---|---|---|
| X1 | The backend holds no secret in environment variables, files or mounts. The compiler runs under the same UID and can read `/proc/1/environ` until B5 is implemented | MUST |
| X2 | The Kubo RPC API has no auth token (it would violate X1); it is protected by N1 only | MUST |
| X3 | Secrets are never committed. The Makefile generates them at deploy time into Kubernetes Secrets; values are never printed or logged. Exception (human decision 2026-12-22): `make`, `make re` and `make password`, run by the user on the host, show the Grafana password on a terminal; output that is not a terminal never gets it | MUST |
| X4 | SQLite stores only short ID → CID. Queries are parameterized; no SQL built from strings. Database file mode `0600`; the PVC is mounted by the backend only | MUST |
| X5 | Compiler diagnostics and guest stdout / stderr are never recorded in logs, spans or metrics (diagnostics quote source lines). Only sizes, truncation flag, exit code and outcome are recorded | MUST |
| X6 | Client IP and User-Agent are not recorded; HTTP instrumentation defaults (`client.address`, `user_agent.original`) are removed (where: decided at implementation) | MUST |
| X7 | Collector, Mimir, Loki and Tempo endpoints are unauthenticated, protected by N3, and never exposed outside the cluster | MUST |
| X8 | Grafana requires login; anonymous access is disabled; the admin password is generated per X3 | MUST |

## 7. Supply chain

| ID | Rule | Level |
|---|---|---|
| SC1 | Everything is pinned: `go.sum`; committed npm lockfile installed with `npm ci`; base images by digest; Helm chart versions; Kubo version | MUST |
| SC2 | Binaries and archives downloaded in Dockerfiles (wasi-sdk, clang) are verified by checksum; no `curl \| sh` | MUST |
| SC3 | Gate tools (Makefile targets) and, once CI exists, CI actions are pinned by commit SHA or checksum, never by mutable tag | MUST |
| SC4 | A runtime dependency approval request (`AGENTS.md` §3) includes a known-vulnerability lookup | MUST |

Pre-approved security scanners (`AGENTS.md` §3), each pinned per SC3:

| Tool | Scope | Fails on |
|---|---|---|
| `govulncheck` | Go dependencies, reachable vulnerabilities | Any finding |
| `gosec` (golangci-lint linter) | Go security patterns (X4, file modes, `exec`) | Any finding |
| `npm audit --omit=dev` | Frontend production dependencies | High or above |
| Trivy | Image CVEs; Kubernetes manifest misconfiguration (K1–K6); repository secrets (X3) | CVE: HIGH / CRITICAL with a fix available, in images built from this repository (backend, frontend); in third-party images the same findings are reported, not failed, and are resolved by upgrading the pinned version (SC4) (2026-12-12). Misconfiguration not listed in the K2 table; any secret. KSV-0125 (untrusted registry) reads the trusted list from `scripts/trivy-data/trusted-registries.json` (`docker.io`, 2026-12-13; `ft-lgtm.local`, the name of the backend and frontend images built on the VM, 2026-12-14; `registry.k8s.io`, the only publisher of the official kube-state-metrics image, 2026-12-17), so manifest images name their registry (`docker.io/grafana/grafana:…`, `docker.io/library/nginx:…`). The rule matches registries by suffix and skips names without `/`, so `make scan` also compares each manifest image's registry host exactly with that list. SC1 for `ft-lgtm.local` images: the tag is the Docker image ID set by `make deploy`, and the images are scanned from their Dockerfiles instead of the registry (2026-12-14) |

## 8. Agent execution

Reviewer isolation: `agent-workflow.md` §7.

| ID | Rule | Level |
|---|---|---|
| G1 | Malicious or resource-exhausting fixtures (fork loops, endless loops, `/proc` or path includes) are built only for the wasm target and run only in the project sandbox or the backend container inside the VM; never compiled or run natively | MUST |
| G2 | Sandbox settings (§1, §2, K1, §5, limits) are never relaxed, even temporarily, for debugging or tests. If relaxation seems necessary, stop and report (`AGENTS.md` §6) | MUST |
| G3 | Agents never read Kubernetes Secret resources or print secret values; only existence and metadata may be checked | MUST |
| G4 | Target `.claude/settings.json` rules: deny `kubectl get secret*` / `kubectl describe secret*`, reads of `**/.env*`, direct `codex` / `agy` / `claude` execution, database CLIs (e.g. `sqlite3`); ask for `git commit` / `git push`. Path- and pattern-based denies can be bypassed and do not replace G1–G3. Changes require approval | Implemented (2026-12-12) |

## 9. Residual risks

| Risk | Condition | Handling |
|---|---|---|
| Compiler reads other concurrent workspaces or `/proc/1/environ` | Until B5 is implemented | Mitigated by B3 and X1 |
| A compromised compiler process signals the backend (same UID), changes modes or checks existence of other workspaces' files, or sends UDP / MPTCP | Always: not covered by Landlock ABI 4 | No way to do this from C source alone was found (B5 PoC); network: N2 |
| IPFS storage exhaustion through repeated runs (every upload is pinned) | Always | Per-upload size bounded by S1; stated in README. Rate limiting is revisited when bonus work starts |
| Content pinned but its CID never shown to the user | An IPFS upload that times out on the backend side after Kubo already pinned it (A12, 2026-12-13) | Pin left in place; the timeout is recorded. The UI states that every Run publishes the code publicly and permanently (S7), so nothing is published that the user did not agree to |
| Network policies not enforced | Until §5 enforcement is validated | Deny tests; do not claim isolation before they pass |

## 10. Enforcement map

Status (2026-12-15): `make lint`, `make test`, `make test-integration` and `make scan` run on the backend and the frontend code.
Until a mechanism is configured, the rule is enforced only by review; "Partly" names what review still covers.

| Rule | Mechanism | Status |
|---|---|---|
| B1 | Handler rejects unknown request fields such as `flags` (`TestRejectsInvalidRequests`); the argv itself is built in code | Partly: review for the argv |
| B2 | `TestCompilerDoesNotInheritTheBackendEnvironment` (L2) | Configured |
| B3 | `TestRunCreatesPrivateWorkspaces`, `TestNewRefusesAWorkspaceRootWithAnotherMode` | Configured |
| B4 | `TestHelperAppliesEveryLimit` (L2, each limit read back from `/proc/self/limits`), `TestHelperRefusesAnUnconfiguredLimit` (L2); `TestCompilerLimits` (file size, wall time, L2); `TestFourConcurrentRuns` (L2) | Configured |
| S3 | `TestDiagnosticsHaveNoHostPaths`, `TestCrashMarkers`; `TestCompilerIsolation`, `TestPolyglotIsolation` (L2) | Configured |
| B5 | `TestCompilerIsolation` (L2: host file through `#include`, `#embed`, `.incbin`, `../`, `/proc/self/environ`, `/proc/1/environ`), `TestPolyglotIsolation` (L2) | Partly: refusal to start when the rules cannot be applied, write denial on the toolchain and fd passing by review |
| I1 | `TestCheckImportsRejectsEveryOtherPreview1Function` (each preview1 function outside the allowlist), `TestCheckImportsNamesEveryDeniedImport`, `TestCheckImportsAcceptsEveryAllowedFunction` | Configured |
| I2 | `depguard` keeps Wasmtime inside `internal/wasm` | Partly: review for the single construction point inside the package |
| I3 | `TestSandboxRefusesModulesOverTheStoreLimits` (L2: memory, table elements, second table), `TestEveryLimitHasAViolationFixture` (L2) | Configured; the instance count of 1 cannot be exceeded by a core module and is covered by review |
| I4 | `TestExampleOutcomes` (L2: empty stdin, `argv[0]` only, no environment), `TestSandboxRejectsThreads` (L2) | Partly: no on-disk module cache and the component model setting by review |
| I5 | Configuration comparison test, imports of the module included (PF6) | Configured: L2 tests in `make test-integration` (2026-12-23) |
| S1 | `TestRejectsInvalidRequests` (body and source caps), `TestRunRejectsBeforeTakingASlot` | Configured |
| S2 | `TestSuccessBody`, `TestInternalErrorsHideDetails`, `TestProgramFailuresAreResults`; the J1 wire-name test keeps outcome, limit and warning names equal in Go and TypeScript (2026-12-14); `TestInternalErrorCarriesTheTraceID`, and `runResponse.test.ts` requires the `trace_id` in the frontend parser | Partly: the full field list by review |
| S4 | Redirect target test | Configured (`make test`): `TestRedirectTarget` in `backend/internal/httpapi`; `make check` compares the redirect with the CID of the run (2026-12-16) |
| S6 | `TestUnmatchedRoutesCarryTheSecurityHeaders`, `TestCrossOriginRequestsGetNoCORSHeaders`; `frontend/nginx.conf` sets both headers on frontend responses (checked on the built image, 2026-12-14). CodeMirror is mounted in a shadow root so its styles are constructed stylesheets, not `<style>` elements that `default-src 'self'` blocks (human decision 2026-12-14; browser check passed, recorded by the human 2026-12-14: C) | Configured: `make check` verifies both headers and the absence of CORS headers on frontend and API responses through the ingress (2026-12-15) |
| X4 | `gosec` | Configured (`make lint`) |
| X5, X6 | `TestTelemetryOmitsCodeAndOutput`, `TestPanicValueIsNotLogged` (X5), `TestRootSpanOmitsClientDetails` (X6), `TestMetricAttributesAreBounded` (X5, X6): absent from spans, logs and metric attributes | Configured |
| K1–K6, X3 | Trivy misconfiguration and secret scan | Configured (`make scan`) |
| N1–N3 | Network policy deny tests with positive controls in the cluster (`make check`, `rules/testing.md` §5) | Configured; enforcement **C** (human decision 2026-12-15, after passing on a fresh VM) |
| SC1–SC4, dependencies | `govulncheck`, `npm audit`, Trivy image scan; review | Configured (`make scan`): `govulncheck`; `npm audit` with a git-tracked lockfile and no `npm-shrinkwrap.json`; every manifest image pinned by digest; third-party image CVEs reported (§7). scan of the backend image built from this repository (2026-12-13) and of the frontend image (2026-12-14) |
| G4 | `.claude/settings.json` | Implemented (2026-12-12) |
| S5 | `TestRunUploadsTheDirectoryOfASuccessfulRun` (exactly `main.c`, `stdout.txt`, `stderr.txt`), `TestUploadSendsOneDirectoryAndReturnsItsCID` | Configured |
| S7, X1, X2, X7, X8, G1–G3 | Review (Codex diff, Gemini consistency) | Review only |
