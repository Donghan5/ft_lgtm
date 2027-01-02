# Milestones

Status as of 2026-12-25. MS0-MS8 approved on 2026-12-11, MS9-MS14 on 2026-12-16.
Completion criteria are owned by [`rules/testing.md`](../rules/testing.md) §4; manual results by
[`validation.md`](validation.md). The prefix is MS because M1–M10 are manual checklist items.

## 1. Overview

| # | Milestone | Done when | Status |
|---|---|---|---|
| MS0 | Design and rules | Architecture, specifications and rules approved | Done |
| MS1 | Blocking PoCs (TS24) | A2, A8, A9, A10, R4 and B5 pass | Done (2026-12-11) |
| MS2 | Foundation | Gate targets and the agent permission file exist; `make` deploys a skeleton | Done (2026-12-17, with MS8) |
| MS3 | Backend execution | `POST /api/run` compiles and runs C under every limit | Done (2026-12-14) |
| MS4 | IPFS | A successful run returns a CID for a directory with source and output | Done (2026-12-14; L1, adapter checked against the PoC Kubo; end-to-end in the cluster at MS7) |
| MS5 | Frontend | The seven items of the subject, V.1.1, work (M7) | Done (2026-12-17, with MS8; M7 pass) |
| MS6 | Observability | Both dashboards, logs for a span and exemplars work (M3–M6) | Done (2026-12-17, with MS8; M3–M6 pass) |
| MS7 | Deployment | `make` installs and deploys everything; `make check` passes | Done (2026-12-17, with MS8; M1 pass) |
| MS8 | Mandatory validated (TS8) | Fresh VM: `make`, `make check`, M1–M10 all pass | Done (2026-12-17; fresh VM on `main` revision `31c9aae`: `make`, `make check` with 0 failures, M1–M10 and N1–N3 pass, `validation.md`) |
| MS9 | Polyglot Platform (bonus) | C, Rust, Go and AssemblyScript run under the same limits, each with examples and telemetry | Done (2026-12-17): merged into `main` after review; every gate passes on the development VM; one review finding carried over (§3) |
| MS10 | Social Sharing (bonus) | A persistent short URL opens the IPFS directory of a run | Done (2026-12-17): merged into `main`; share panel checked in a browser by the human; one review finding carried over (§3) |
| MS11 | Infrastructure Observability (bonus) | The five panels of `observability.md` §5.3 show live data | Done (2026-12-19): merged into `main` after two review cycles (Codex and Gemini); every gate passes on the development VM; MS11-M1–M5 pass (`validation.md` §1.1) |
| MS12 | Deep IPFS Integration (bonus) | DI1-DI5 pass, then Kubo spans join the application trace | Done (2026-12-21): merged into `main` after two review cycles (Codex and Gemini); every gate passes on the development VM; MS12-M1–M5 pass (`validation.md` §1.2); cause of the 4 discovery timeouts of 2026-12-20 not determined, risk accepted (§6, MS12-D3) |
| MS13 | Performance Profiling (bonus) | PF1-PF6 pass | Merged into `main` (2026-12-23) after review; MS13-M1–M5 and PF1–PF6 pass (`validation.md` §1.3, §3); `make scan` passes on the merged tree (2026-12-28) |
| MS14 | Pre-evaluation (TS8) | Fresh VM: TS8 and every included bonus pass on the submitted revision | In progress: MS14-C, candidate `ec71890`; every gate passes on a new VM on the school network (2027-01-01, §6) |

MS2 notes (2026-12-12): Makefile, install and deploy scripts, namespaces with default-deny ingress,
hosts entries, `make check`, the gate targets and `.claude/settings.json`; parts without inputs then reported NOT
CONFIGURED. Images and Node.js approved 2026-12-12 (`infrastructure.md` §3.1). Frontend lint, Vitest, `npm audit` and the
third-party image report were wired before their inputs existed.

MS3 notes (2026-12-13): `backend/` with the core, the C compiler adapter, the wasm child runtime and
the HTTP handler; unit tests (L1) pass; `make test-integration` builds the `test` stage of `backend/Dockerfile` and the L2 tests pass
there as UID 10050 (toolchain and wasm child inside the image); `make scan` passes on the backend image after the targeted package upgrade (§3).
Decided 2026-12-13: Docker Engine as the image builder, single-threaded `wasm-ld`
with `RLIMIT_NPROC` raised after an MS7 measurement, gosec G103 excluded for `landlock.go` only, workspace root `0700`
(B3), host clock and randomness for guests, no idempotency key for short URLs.

MS5 notes (2026-12-14): `frontend/` with the editor, Run, result panel and sharing links; Vitest (L1),
`make lint` with every TypeScript, ESLint, stylelint, Prettier and contrast check, the J1 wire-name contract test; the
frontend image (`frontend/Dockerfile`, `nginx.conf`) serves the build as UID 101 on a read-only root with the S6
headers. Checked through a temporary proxy with the backend image and the PoC Kubo: success (CID), compilation error,
time limit, exit code and invalid request responses. Decided 2026-12-14: the editor is mounted in a shadow root so
CodeMirror's styles pass `default-src 'self'` (S6 unchanged), busybox upgraded in the frontend runtime stage, public
gateway `ipfs.orbitor.dev` (`DESIGN.md` §7), `@lezer/highlight` for the token-based highlight style, with the `--color-syntax-*` tokens of `DESIGN.md` §3. The shadow-root
styling under the CSP passed a browser check (human, 2026-12-14).

## 2. Decisions needed first

Every item is **D** (human decision). Details are in the linked specifications.

| Milestone | Decisions |
|---|---|
| MS2 | Decided 2026-12-12 (`infrastructure.md` §2, §3.1, §4.1, §9) |
| MS3 | Decided 2026-12-13: A3 schema, status codes and size caps, A4 slot count, server and frontend timeouts ([`application.md`](specifications/application.md) §3, §6); KSV-0125 trusted registries and the frontend runtime image ([`rules/security.md`](../rules/security.md) §7, [`infrastructure.md`](specifications/infrastructure.md) §3.1) |
| MS4 | Decided 2026-12-13: A12 pins left in place, directory files `main.c` / `stdout.txt` / `stderr.txt`, swarm 4001 through `hostPort` ([`application.md`](specifications/application.md) §6.1, §8.1, §11; [`rules/security.md`](../rules/security.md) K6, §9) |
| MS6 | Decided 2026-12-14: span names, error status on the root span, instrument names and units, rejection reasons, IPFS upload counter, duration panel sources and interval, O6 export failure policy, Loki labels and log fields, OTLP gRPC on 4317, dashboard provisioning, OTel Go modules ([`observability.md`](specifications/observability.md) §2–§8, [`infrastructure.md`](specifications/infrastructure.md) §3.3) |
| MS7 | Decided 2026-12-14: workload kinds and manifest form, ports and Service types, storage, resource values and probes, run mode and retention, Grafana admin password, workspace `sizeLimit`, names and import of the images built on the VM ([`infrastructure.md`](specifications/infrastructure.md) §3, §3.1, §4.2, §5, §7.1; [`rules/security.md`](../rules/security.md) §4, §7) |

Runtime dependencies and base images also need approval before use (`AGENTS.md` §3).

## 3. Carried over

| Item | Milestone |
|---|---|
| The 45 s ingress timeout is deployed as the `app/backend` ServersTransport (checked 2026-12-14); the backend Service must carry its annotation (`infrastructure.md` §4.1) | MS7 |
| Backend runtime image: the 7 fixable HIGH in `debian:trixie-20261123-slim` are fixed by upgrading only the affected packages in the runtime stage (2026-12-13, `infrastructure.md` §3.1); drop the upgrade when a newer base build is pinned. Manifest images name their registry (`docker.io/…`) for KSV-0125 | MS5 / MS7 |
| Wasmtime must be pinned to 51.0.1: the bindings v51.0.0 ship two critical vulnerabilities (`docs/poc/wasmtime-go.md` §6). Pinned by `backend/wasmtime-binding.sh`; `TestPatchedRuntimeIsLinked` checks the linked version | MS3 |
| `LGTM_WORKSPACE_ROOT` must name a subdirectory of the workspace emptyDir, not its mount point: the backend refuses an existing root whose mode is not `0700`, and kubelet creates emptyDir mounts `0777` (`infrastructure.md` §5) | MS7 |
| Frontend runtime image `nginx:1.30.9-alpine`: the 3 fixable HIGH (busybox) are fixed by upgrading only those packages in the runtime stage (2026-12-14, `infrastructure.md` §3.1); drop the upgrade when a newer stable base build is pinned | MS7 |
| Public gateway: `make check` confirms the run's CID on `ipfs.lgtm.local`; resolution from another network is M2 | MS8 |

Resolved 2026-12-24, both pass in the cluster (2026-12-27): `make check` gives every language its own number of runs, so swapped
metric labels fail (MS9); `make check-failures` waits until each counter has a series (MS10).

Resolved 2026-12-14: trace context into the Kubo RPC request and the `ipfs.cid` span attribute, counted cleanup
failures, `trace_id` required on `internal_error`, exemplars on both series (p50, p95) of the duration graph, the full
N1–N3 / TS19 deny tests and A9 under K1 in `make check`, the `ipfs.lgtm.local` end-to-end check, `RLIMIT_NPROC` raised from 64 to 128 (measured peak 61 tasks under 4 concurrent requests), the VM disk peak
(16.5 GB of 31 GB during the `make deploy` image builds, 10.5 GB before), `README.md` rewritten for subject ch. VI
(M8 still to be recorded), and the temporary `make preview` targets removed now that `lgtm.local` serves the
application.

Resolved 2026-12-15: `make` on a host without root (42 school computers) runs every target inside the VM
(`infrastructure.md` §2); the Traefik CRD wait no longer fails on a fresh cluster; `make test-integration` no longer
fails goleak on telemetry exports left running after the shutdown flush; the share panel shows the local and public
gateway addresses on their own rows (`DESIGN.md` §7).

The Landlock PoC must not be run again (G2). PoC Ingresses use the product hostnames (`grafana.lgtm.local`,
`ipfs.lgtm.local`); remove the PoC namespaces before product routes are deployed.
Each PoC is deleted once its implementation lands (TS22); done 2026-12-15, `poc/wasmtime-go/` on 2027-01-02
(results: `docs/poc/wasmtime-go.md`).

## 4. MS8 plan

Written by Codex (`agent-workflow.md` §11), approved by the human on 2026-12-16; replaces the plan of 2026-12-15, whose
tasks 1-6 stay done. The product changed after the last fresh-VM run, so its evidence no longer counts. MS8 now injects
dependency failures into the development cluster before the final validation on a fresh VM. Injection adds evidence; it
replaces no item of TS8.

| Step | Owner | Task | Done when |
|---|---|---|---|
| A | Claude | Record the plan; compare subject 1.2 and the changes since the last approval with the specifications and `rules/testing.md` §4 | Done (2026-12-16): subject 1.2 also requires the error of a failing service to be marked, e.g. IPFS being down; F17 is its evidence |
| B | Claude | Extend `make check` (below), add `make check-failures`, compare the Go failure tests with F8-F16; gates and review | Done (2026-12-16) |
| C | Claude | Development VM: `make lint`, `test`, `test-integration`, `scan`, `deploy`, `check` | Every target exits 0. Done (2026-12-16) |
| D | Claude | Development VM: `make check-failures` (F17, F18) | Both scenarios pass; every workload restored and a normal run succeeds. Done (2026-12-16): 4 of 4 runs |
| E | Claude, human | Fix approved defects with a reproduction test; repeat the affected gates; the human approves the commit | One revision to validate, tested before its commit |
| F | Human, Claude | Fresh VM: the human runs `make` and `kubectl get pods -A`; Claude runs `make check`; the human records N1-N3 in `validation.md` §3 | All pods Ready; 0 failures, nothing NOT CONFIGURED. Done (2026-12-17, revision `31c9aae`; recorded by the agent on the human's delegation) |
| G | Human | Same VM: M1-M10, recorded in `validation.md` §1 | Every item has a result and a date. Done (2026-12-17) |
| H | Claude, human | Compare the evidence with `rules/testing.md` §4; the human records the gate in `validation.md` §2 and approves closing MS2 and MS5-MS8 | TS8 recorded as passed; documents agree. Done (2026-12-17; closing approved by the human) |

Failure scenarios:

| ID | Failure | Where | Expected |
|---|---|---|---|
| F1-F7 | Compile error, trap, time, memory, output, denied `path_open`, denied `sock_recv` | The existing requests of `make check`; TS16 delta unchanged (+1 success, +7 failure) | Outcome, HTTP 200, error on the failing span only, `source.hash`, a log record per span |
| F8-F16 | Upload error, timeout, cancellation, deadline; busy; internal error; panics; no Collector | Go tests with fakes (`make test`) | As specified; not repeated in the cluster |
| F17 | Kubo stopped (`deployment/ipfs` scaled to 0) | `make check-failures` | 200 `partial_success` with the output and no `share`; success +1, failure +0, one upload counted as `failure` or `timeout`; error on `ipfs.upload` only |
| F18 | Collector stopped (`deployment/collector` scaled to 0) | `make check-failures` | Runs and uploads are unaffected; a new run's trace, metrics and logs arrive after the recovery |
| F19 | All execution slots taken | Not in scope; covered by Go tests | - |
| F20 | Upload held beyond 5 s in the cluster | Deferred: needs its own injection method and approval | - |

Decided with the plan (2026-12-16):

- Failures are injected on the development VM only, one at a time, after `make check` has ended. `make check-failures`
  restores the workload on every exit. No security setting, network policy or product code changes for it, and no new tool.
- `make check` also verifies the HTTP status, the listing and all three files of the IPFS directory, and the trace and logs
  of all eight smoke runs. The deny tests still report every result before the gate fails.
- The added latency during a Collector outage and the recovery times are reported without a limit. Telemetry of the outage
  itself may be lost (`observability.md` §8).
- The revision to validate is fixed after steps C and D pass. A later product change moves it, and C-G are repeated.
- MS2, MS5, MS6 and MS7 close together with MS8, on the evidence of the same fresh-VM run.
- The public gateway stays `ipfs.orbitor.dev`. Deleting the development VM needs a separate approval.

Kept from 2026-12-15: the example selector (`DESIGN.md` §4) and, until 2027-01-02, `poc/wasmtime-go/` for the A9
re-tests; results of the removed PoCs are in `docs/poc/`.

No run request is sent from a browser while `make check` or `make check-failures` runs: both compare exact counter changes.

## 5. Bonus roadmap

Written by Codex, approved by the human on 2026-12-16 with one change by the human: Polyglot comes first.

Exception to `AGENTS.md` §4 and TS24 (human decision 2026-12-16): bonus work starts before MS8 is closed, on its own branch
(`bonus/polyglot` first). During bonus work only the gates that a change affects are run. Changed 2026-12-17 (human): the
mandatory part was validated on `main` at `31c9aae`, which closed MS8 on its own; bonus branches are rebased on `main` and
merged after review, and MS14 repeats the fresh-VM run on the final revision.

| Rule | Reason |
|---|---|
| Each bonus gets its own plan and approval before it starts; its **D** and **V** items and its dependencies are decided then | `AGENTS.md` §3, §5 |
| A bonus that fails its PoC stops, and the human decides | TS25 |
| Accepted risk: a mandatory defect found in the final run is fixed on the final revision, and no bonus counts until it is | Subject ch. VII |

### 5.1 MS9 decisions

Plan written by Codex, approved by the human on 2026-12-16.

| Decision | Value |
|---|---|
| Toolchains | Patched standard Go 1.27.5, Rust 1.100.1, AssemblyScript 0.28.21 with `wasi-shim` 0.1.0 and Node.js 26.15.0, all in the backend image (`infrastructure.md` §3.1) |
| Wasm compiler | Winch for every language instead of Cranelift, because Go modules exceeded the initialization timeout (`application.md` §4.3) |
| Wasm child memory | Stays 256 MB: the approved raise to 384 MB is not needed with Winch |
| Rules | B3 and S3 generalised to four languages; I1 and the guest limits unchanged |
| Telemetry | `language` on the execution counter; two panels by language from existing metrics |
| Editor | Highlighting for C only; other CodeMirror packages would need approval. Changed 2026-12-17 (human): every language is highlighted (`infrastructure.md` §3.2) |

### 5.2 MS10 plan and decisions

Plan written by Codex, approved by the human on 2026-12-16. Work happens on `bonus/social-share`, branched from
`bonus/polyglot` at `92cb687` and rebased on `main` (`83eb8d4`, with Polyglot merged) on 2026-12-17.

| Decision | Value |
|---|---|
| DEC-01, DEC-02 | Short ID of 10 Base62 characters, 3 retries after a collision (`application.md` §9.1) |
| DEC-03, DEC-04 | SQLite busy timeout 250 ms; 1 s each for generation and resolution (`application.md` §6.1) |
| DEC-05 | `modernc.org/sqlite` v1.64.0 (`infrastructure.md` §3.4) |
| DEC-06 | PVC of 256Mi, mounted by the backend only (`infrastructure.md` §5) |
| DEC-07 | A store that cannot be opened disables sharing by short URL only, and recovers (`application.md` §9.2) |
| DEC-08 | `share.short_url`, built from the configured `http://lgtm.local` (`application.md` §3.3) |
| DEC-09 | A stored CID that fails re-validation answers 503 without `Location` (`application.md` §9.3) |
| DEC-10 | Claude may update the S4 status row of `rules/security.md` §10, and nothing else there, once the test runs |

| Step | Task | Done when |
|---|---|---|
| A | Driver research and approval; record the decisions | Every decision has a value |
| B | Store port in `internal/run`, SQLite adapter in `internal/shorturl`, `depguard` rules for both, startup and recovery | Tests on a real SQLite file pass; a forbidden import is reported by `make lint` |
| C | Generation after the upload; failure classes and response | Every failure keeps the output and the CID and releases slot and workspace |
| D | `GET /s/<short_id>`; S4 test and its status row | 302 to the configured gateway and the re-validated CID only; an invalid ID never reaches the store |
| E | J1 names, response parsing, share panel with a copy button | Success and both partial successes are told apart |
| F | Spans, counters and logs; two panels in `executions.json`, 5 to 7 in `dashboards_are_provisioned` | Names agree in code, dashboard and checks |
| G | PVC, `/s/` route, deployment | Pod Ready without weaker security settings |
| H | `make check` (short URLs in all four languages, backend pod replaced) and `make check-failures` (F17, F18) extended; affected gates run | Every target exits 0 |
| I | Documents; Codex and Gemini reviews; report | The human approves the commit |

State on 2026-12-17: steps A–H are done. On a fresh VM, `make`, `make check` and `make check-failures` pass, and
`make lint`, `make test` and `make test-integration` pass on the development VM. Two review cycles ran (Codex and
Gemini); every `high` and `med` finding is fixed. Open:

| Item | State |
|---|---|
| CVE-2026-150246 (HIGH, `login.defs` and `passwd` 1:4.17.4-2, fixed in 1:4.17.5-0+deb13u1) in the backend runtime base | Resolved 2026-12-17 on `main` by option A (human decision, `infrastructure.md` §3.1). After the rebase, `make lint`, `make test`, `make deploy`, `make check` and `make scan` pass with 0 failures on the development VM |
| Share panel | The short URL row and its copy button checked in a browser by the human (2026-12-17) |
| Review | Rebased on `main` and reviewed again before the merge (2026-12-17): Codex and Gemini, then Codex on the fixes. Every finding but one is fixed; that one is carried over (§3) |

### 5.3 MS11 plan and decisions

Plan written by Codex, approved by the human on 2026-12-17. Work happens on `bonus/infra-observability`, branched from
`main` at `ea3ab78`.

| Decision | Value |
|---|---|
| DEC-01 | Start MS11 on its own branch |
| DEC-02 | Infrastructure series allow-list (human decision 2026-12-18): the 13 metric names listed in `observability.md` §2.3, nothing else; the `scrape_*` series of each target are dropped too. `job` is allowed; of `kube_deployment_status_condition` only the `status="true"` series are stored |
| DEC-03 | Separate label policy for `source=infrastructure` (`observability.md` §2.3, human decision 2026-12-17) |
| DEC-04 | Object health and restarts: pod Ready and phase first, Deployment conditions as a supplement; restarts from `kube_pod_container_status_restarts_total` (human decision 2026-12-18) |
| DEC-05 | `prom/node-exporter` v1.13.1 (distroless) and `kube-state-metrics` v2.21.0, pinned by digest (`infrastructure.md` §3.1); `registry.k8s.io` added to the trusted registries (human decision 2026-12-17) |
| DEC-06, DEC-07 | Kubelet 10250 over verified HTTPS with a dedicated ServiceAccount and read-only RBAC; ingress to the exporters from the Collector only; read-only ClusterRole: `nodes/metrics` get, pods and nodes list and watch, no Secrets; Node Exporter with host PID and read-only `/proc` and `/sys`, no host network, UID 65534 (human decision 2026-12-18). Resources and probes start from the PoC values |
| DEC-08 | Scrape interval 15 s (human decision 2026-12-18, after 15 s and 30 s were measured) |
| DEC-09 | Every source is verified in an isolated PoC (`poc/infra-observability/`, TS22) before the product changes: namespace `poc-infra` on the development VM, a PoC Collector, a temporary read-only ClusterRole (with `nodes/metrics`, no Secrets), Node Exporter within K2; everything removed afterwards (human decision 2026-12-17) |
| DEC-10 | `make check` verifies real data, freshness and access limits; the human checks the five panels. Decided 2026-12-18 (human): `up` = 1 for all three sources with data newer than 60 s, every panel query returns data, the Collector cannot read Secrets |

| Step | Owner | Task | Done when |
|---|---|---|---|
| A | Human, Claude | Approve the plan, create the branch, record the plan | Branch and plan exist |
| B | Claude, human | Images, permissions and scrape contract: research, then approval | Every dependency and PoC permission is approved |
| C | Claude, human | PoC C1–C6: Node Exporter, kube-state-metrics, Kubelet/cAdvisor, Prometheus receiver in Collector 0.167.0, Mimir series, cost | The human records a verdict per item (TS23, TS25) |
| D | Human, Claude | Fix the series allow-list, panel meaning, interval, resources, probes, RBAC, TLS and NetworkPolicy | Every product decision has a value |
| E | Claude | Exporters, RBAC, NetworkPolicy; `scripts/deploy.sh` applies cluster-scoped objects and waits for the DaemonSet | `make deploy` succeeds and the new workloads are Ready |
| F | Claude | Infrastructure metrics pipeline in the Collector with `source=infrastructure` and the allow-list | The approved series are in Mimir; application series keep `source=application` |
| G | Claude | `dashboards/infrastructure.json` with the five panels | Grafana has 7, 4 and 5 panels |
| H | Claude | `make check` and `make check-failures` extended | Missing data or workloads fail the gate |
| I | Claude | Every gate on the development VM | All exit 0; no unapproved exception |
| J | Human, Claude | README and specifications; manual checks MS11-M1 to M5 | The human records the results |
| K | Claude, human | Codex and Gemini reviews; merge | The human approves the merge |

State on 2026-12-17: steps A and B are done; the PoC (step C) ran on the development VM and was removed afterwards.
Observations: `docs/poc/infra-observability.md` (the PoC code was removed after step J, TS22). Open before step D:

| Item | State |
|---|---|
| C1–C6 verdicts | Pass, approved by the human 2026-12-18 (`docs/poc/infra-observability.md`, `validation.md` §3); steps E–H unblocked |
| `job` label, `status` of `kube_deployment_status_condition`, scrape interval | Decided 2026-12-18: DEC-02, DEC-08 |
| NetworkPolicy evidence | Re-run 2026-12-18 (human decision): the earlier failures came from a probe bug (`docs/poc/infra-observability.md`); the control reaches the exporters and `app=query` is refused. The deny test and its control go into `make check` in step H |

Steps E–H (2026-12-18, uncommitted): exporters in namespace `observability` (`k8s/observability/node-exporter.yaml`, `kube-state-metrics.yaml`), the two
ClusterRoles and bindings (`rbac.yaml`, Collector `get` dropped), NetworkPolicies `node-exporter` and `kube-state-metrics`;
`scripts/deploy.sh` applies the cluster-scoped objects and waits for the DaemonSet; Collector pipeline
`metrics/infrastructure` with its own remote write exporter (`target_info` off, the application pipeline unchanged);
`dashboards/infrastructure.json`; `make check` checks DEC-10 (freshness, allow-list, panel queries, no Secrets for both
service accounts, including rules limited to named Secrets) and the exporter deny tests with their controls; the
Collector pods carry `role: server`, which its Service selects, so the Collector-labelled probe never becomes an
endpoint (TS19, checked); `make check-failures` checks that infrastructure metrics return after the Collector restore. Trivy
KSV-0010, KSV-0023 and KSV-0121 on Node Exporter are mirrored in `scripts/trivy-data/k2-exceptions.yaml` under the
existing K2 row (`rules/security.md` §4, IDs added with human approval 2026-12-18).
Step I (2026-12-18, development VM, uncommitted tree): `make lint`, `make test`, `make test-integration`, `make check`
(0 failures) and `make check-failures` (0 failures) exit 0; `make scan` fails one step only, the report of the
unchanged `grafana/grafana:13.4.0` image, where Trivy hit its analysis timeout. Step J: README, `observability.md` §5.3,
`infrastructure.md` §9 and the MS11-M1 to M5 procedures in `docs/validation.md` §1.1.
Step K (2026-12-19): Codex and Gemini, two cycles. Applied: the Node Exporter manifest split so its Trivy exceptions
cover it alone; Secret rules checked per namespace, including rules limited to named Secrets; F18 recovery requires
samples newer than the restore; `role: server` on the Collector (TS19); no zero fallback on the health panel, which also
counts Ready `unknown` as not Ready; the allow-list and the interval in `observability.md`; the PoC removed (TS22). After
the last fixes `make deploy` and `make check` pass (0 failures); `make check-failures` passed after the first cycle.
Final run (2026-12-19, development VM): every gate exits 0, `make scan` included after the Trivy image timeout was
raised to 15 minutes (`scripts/scan.sh`); an 8-hour soak kept the three sources up with samples under 16 s old.

Work without further approval until the verdicts (Codex, 2026-12-18): NetworkPolicy diagnosis inside the PoC;
observations in the PoC results with empty verdicts; syncing approved D values into the specifications (done 2026-12-18);
PoC cleanup and the procedures for C1–C6 and MS11-M1 to M5. Blocked (C1–C6 recorded 2026-12-18, so steps E–H are open):
declaring the NetworkPolicy check passed or working around it; RBAC beyond DEC-06/07 (the PoC Collector's `get` on pods
and nodes is not carried over); steps I–K, merge, commit and push without approval.

### 5.4 MS12 plan and decisions

Plan written by Codex, approved by the human on 2026-12-19 (DEC-01). Work happens on `bonus/deep-ipfs`, branched from
`main` at `f8fec8a`. No product change before DI1–DI5 pass and the human approves (TS25).

| Decision | Value |
|---|---|
| DEC-01 | Start MS12 on its own branch, with an isolated PoC first (human decision 2026-12-19) |
| DEC-02 | PoC environment (human decision 2026-12-19): namespace `poc-deep-ipfs` with its own Kubo peers, Collector and Tempo; the existing NetworkPolicies, the product Kubo, its data and hostPort 4001 stay unchanged; DI4 and DI5 run first |
| DEC-03 | PoC dependencies (human decision 2026-12-19): only the images already pinned in `k8s/` (Kubo v0.43.2, Collector contrib 0.167.0, Tempo 3.1.2); temporary NetworkPolicies inside the PoC namespace; no RBAC; everything removed afterwards (TS22) |
| DEC-04 | Preventing direct peering: both, a NetworkPolicy and `Swarm.AddrFilters` with mDNS off (human decision 2026-12-19, after DI4) |
| DEC-05 | Verification peer: an always-on Deployment with an ephemeral repository, RPC 5001 inside the cluster only; requests 100m / 128 Mi, limits 500m / 512 Mi (human decision 2026-12-19) |
| DEC-06 | Verification bound independent of the execution slots: at most 4 at once, a submission beyond that is not queued and is recorded as `skipped` (human decision 2026-12-19) |
| DEC-07 | Trace context on every provider discovery RPC; no retrieval (human decision 2026-12-19, specification change) |
| DEC-08 | Success: the IPFS node's peer ID among the providers within 180 s; every run has a fresh CID, so no cache control (human decision 2026-12-19) |
| DEC-09 | The backend spans keep the exact list and the log pairing; Kubo spans are checked separately, at least one child of `ipfs.upload`, with no log pairing (human decision 2026-12-19) |
| DEC-10 | Histogram `ipfs_provider_discovery_duration` in seconds, `result` = `success`, `timeout`, `error`, `skipped`; two Executions panels (p50 / p95 with exemplars, results); verification peer egress to DNS, the Collector and public addresses, ingress 5001 from the backend; Collector OTLP from both Kubo peers; `OTEL_TRACES_SAMPLER=parentbased_always_off` on both (human decision 2026-12-19) |

| Step | Owner | Task | Done when |
|---|---|---|---|
| A | Human, Claude | A1–A4: approve the plan, create the branch, record the plan, check VM clock, disk and cluster, research Kubo tracing, peer isolation and Collector compatibility. A5: the human approves the PoC (DEC-02, DEC-03). A6–A9: PoC DI1–DI5 in `poc/deep-ipfs/` on the development VM, then removed, results in `docs/poc/deep-ipfs.md`. A10: the human records the verdicts | Each DI item has a verdict (TS23, TS25) |
| B | Claude, human | Compare the PoC with `application.md` §8.2 and §11, `infrastructure.md` §6, `observability.md` §3.3; the human decides | DEC-04–10 decided and recorded |
| C | Claude | Kubo tracing, verification peer and NetworkPolicy, Verifier port and bounded jobs, verification trace with span link, histogram and exemplar, panels, check extensions, README and procedures | `make check` and `make check-failures` cover the new behaviour |
| D | Claude, human | Gates on the development VM, manual checks MS12-M1 to M5 by the human, Codex and Gemini reviews, PoC removal (TS22), commit, merge and push after approval | The human approves the merge |

Status (2026-12-20), branch `bonus/deep-ipfs`:

- Done: step C; gates on the development VM after the review fixes (`make lint`, `test`, `test-integration`, `deploy`,
  `check`, `check-failures`, `scan`, all exit 0); Codex and Gemini review, one cycle, every high and med finding
  applied except the diagram edits (MS14, decision above).
- Overnight soak on the development network (2026-12-20, 48 fresh C runs, one every 10 min): every run answered
  success; discovery 44 success, 4 timeout. Successes: median 1.5 s, p95 22 s, max 22 s. The 4 timeouts came in a row
  in one window of about 30 minutes, with the pods up for over 2 hours and no restart; cause not known yet. No restart;
  verification peer 90–110 Mi; IPFS node 151 → 238 Mi over 8 h (limit 1 Gi); Tempo storage flat; disk 45 %.
- What was open then is planned in the table below.

Remaining work of step D, plan written by Codex, approved by the human on 2026-12-21:

| Step | Owner | Task | Done when |
|---|---|---|---|
| D1–D2 | Claude | Branch and VM state: clock, disk, cluster, PoC tools | The VM can run the PoC |
| D3 | Claude | Cause of the 4 consecutive timeouts of 2026-12-20, from the stored telemetry | Cause, or what cannot be determined, is stated |
| D4 | Claude | `discovery.sh 5` on the school network, then `cleanup.sh` | 5 fresh CIDs judged one by one; namespace removed |
| D5 | Human | Verdict on the school-network run | Recorded in `validation.md` §3 |
| D6 | Claude | Log policy of the verification spans | Code, tests and `observability.md` §3.2, §6.2 agree |
| D7 | Claude | Observations into the documents, remaining risk in the README, PoC removal | TS22, TS23 |
| D8 | Claude | Every gate on the development VM | All exit 0 |
| D9 | Human | MS12-M1 to M5 | All pass, peer restored |
| D10 | Claude | Final Codex and Gemini review of the diff against `main` | Findings handled, at most 2 cycles in total |
| D11 | Claude, human | Commit, push, merge after approval | Merged into `main` |

Decisions (human, 2026-12-21): the school-network run passes only with 5 of 5 CIDs found within 180 s and no earlier
connection to the source, otherwise stop and ask (TS25); the timeouts are explained from evidence before the risk is
accepted, never attributed to the outside network without it; the `ipfs.provider_discovery` stage log stays and
`observability.md` §3.2 is corrected in D6.

State on 2026-12-21: D1, D2 and D4–D11 done (D5: DI4–DI5 pass on the school network,
recorded on the human's delegation, `validation.md` §3); D3 not possible on this VM.

- D3: the VM of the school computer was off from 2026-12-18 15:53 UTC to 2026-12-21 and holds no telemetry of the soak,
  so the timeouts can only be examined on the VM that ran it, before its 7-day retention ends (about 2026-12-27).
- D4: 5 of 5 fresh CIDs found within 180 s, with controls; observations in `docs/poc/deep-ipfs.md`.
- D6: `observability.md` §3.2 and §6.2 corrected, log records tested; `make lint` and `make test` exit 0.
- D7: observations in the documents, the timeout risk in the README, `poc/deep-ipfs/` removed (TS22).
- D8: `make deploy`, `lint`, `test`, `check`, `check-failures`, `scan` exit 0. `make test-integration` failed twice with
  the VM disk on the network storage (`/sgoinfre`): slow synchronous writes pushed short URL creation over its 1 s limit.
  With the disk on the local storage (`/goinfre`) `make check` and `make test-integration` exit 0; product limit and tests
  unchanged. Every gate was rerun there in D10.
- D9: MS12-M1 to M5 pass, reported by the human (`validation.md` §1.2), before the D10 fixes.
- D10: second and last review cycle. Fixed: only the 180 s bound counts as `timeout`, not the deadline of one RPC; a
  skipped verification no longer breaks the span and log pairing of `make check`; the DI4 check selects the peer by role.
  Not applied: limiting the image cleanup of `make clean` (high, Codex), because the VM serves this project only and
  `make deploy` already does the same cleanup. Every gate exits 0 after the fixes.
- D11: merged into `main` with the human's approval; D3 was closed afterwards (§6).
- The PoC namespace was removed.

Conflicts to settle before the product changes (Codex, 2026-12-19): the smoke check requires the trace's span list to
equal the backend list and pairs every span with a Loki log (`scripts/check/cluster.sh`), and the application
Collector receiver and the IPFS NetworkPolicies admit only the backend.

Step A (2026-12-19). A3, development VM: the VM clock is within seconds of the host, but NTP is inactive and the clock is
not synchronised (an offset of about 80 minutes was seen during the night, not reproduced); disk 13 of 31 GB used
(44 %); every pod Running. A4, Kubo v0.43.2 at its tag (not yet observed on the VM): traces are off unless
`OTEL_TRACES_EXPORTER=otlp`; the OTLP protocol defaults to `http/protobuf` in boxo v0.43.0 code (its doc says `grpc`), so
the gRPC-only Collector receiver needs `OTEL_EXPORTER_OTLP_PROTOCOL=grpc`; the RPC API handler is wrapped by `otelhttp`
and `cmd/ipfs/kubo/start.go` sets the `autoprop` propagator, so an incoming `traceparent` is expected to be extracted
(DI2); span names follow `<Component>.<Span>` and are documented as experimental (DI3); `Swarm.AddrFilters` refuses
connections by remote address before the handshake, while `Peering.Peers` does the opposite (DI4).
A6–A9 (2026-12-19): PoC run four times on the development VM and removed; observations in `docs/poc/deep-ipfs.md`.
A10: DI1–DI5 pass, recorded on the human's delegation (2026-12-19, `docs/validation.md` §3).
Direction (human decision 2026-12-19, after the PoC): MS12 measures propagation as public DHT provider discovery
latency, by an independent peer with no in-cluster path to the IPFS node (`docs/poc/deep-ipfs.md`).
Specification change (human decision 2026-12-19): provider discovery only, bound 180 s, enforcement by NetworkPolicy,
`Swarm.AddrFilters` and mDNS off, metric "public provider discovery latency" (`application.md` §6.1, §8.2, A7;
`observability.md` §2.1, §3, §3.3, §5; `infrastructure.md` §6; `rules/testing.md` DI4–DI5). Priority for the
remaining MS12 choices (human, 2026-12-19): whatever makes the bonus most certain to count.
Diagrams (human decision 2026-12-20): the remaining `.mmd` edits (Kubo span export drawn as validated in
`infrastructure-flow-chart.mmd` and `observability-flow-chart.mmd`, the panel renamed to public provider discovery latency)
are made in MS14 together with the PNG regeneration.

## 6. Plan after MS12

Plan written by Codex on 2026-12-21 after MS12 was merged into `main` (`b6bf1bd`), approved by the human the same day.
Approving the plan decides none of the decisions listed at the end: each one is still the human's to make.

| Order | Work | Gate to the next step |
|---|---|---|
| 1 | MS12-D3: cause of the 4 consecutive discovery timeouts of 2026-12-20 | Cause, or what cannot be determined, reported; the human decides what follows |
| 2 | Development environment: backup of the VM on `/goinfre`, untracked `poc/infra-observability/` | Recovery path for the VM; decision on the old PoC results |
| 3 | MS13 Performance Profiling | Stay deferred, or a separate start approval |
| 4 | MS14-A: submission scope and consistency of documents, diagrams and code | Included features, open findings and diagram edits decided |
| 5 | MS14-B: every gate and a Codex and Gemini review on the development VM | Submission candidate revision fixed |
| 6 | MS14-C: fresh VM before the evaluation | TS8 and every included bonus pass; the human records the results |

MS12-D3, in order (evidence expires about 2026-12-27; a new test does not replace it):

| ID | Owner | Task | Done when |
|---|---|---|---|
| D3.1 | Human | Open the VM of the computer that ran the soak and give Claude a session there | The VM is the one that ran the soak |
| D3.2 | Claude | Revision and images deployed, `date -u`, `timedatectl`, `df -h`, `kubectl get pods -A`; sync `main` only if safe | Time window, clock offset, version and data access known |
| D3.3 | Claude | Read Mimir, Tempo and Loki for the window through Grafana; keep the evidence outside Git | Time, CID, trace ID, duration and error of the 4 timeouts and of runs before and after; gaps marked |
| D3.4 | Claude | Compare the failing window with the healthy one; Gemini reviews the long analysis | Each hypothesis has evidence, is refuted or cannot be judged |
| D3.5 | Claude | Compare the soak's code with the D10 fix (`verify.go`, `peer.go`, `config.go`) | For each timeout: whether 180 s really passed, or a misclassification |
| D3.6 | Claude | Report against the D3 criterion of §5.4 | Cause or unexplained part, evidence, impact, recommendation |
| D3.7 | Human | Fix, more observation, or accept the risk | Explicit decision |
| D3.8 | Claude | Only the approved action; specifications, README and this file kept in step | No unconfirmed cause written as fact |

Hypotheses for D3.4: misclassified timeout (a duration under 180 s), verification peer RPC errors or delays, the IPFS
node, VM resources, gaps in the telemetry, outside routing (judged only as far as direct evidence goes).

Development environment: E1–E2 (human) locate the current VM and the `/sgoinfre` copy and choose how to back up the VM;
E3 (Claude) checks whether `poc/infra-observability/` holds results found nowhere else (`docs/poc/infra-observability.md`);
E4 cleans it up only with the human's approval (TS22); E5 (Claude) runs `make test-integration` and `make check` after
any VM move. Not in scope: relaxing the 1 s short URL limit or the SQLite settings, deleting the old VM copy,
`poc/wasmtime-go/` (A9 exception).

MS14-A: A1 (human) evaluation date and included bonuses; A2–A3 (Claude) record the approved plan and compare `lgtm.pdf`,
README, specifications, `rules/testing.md` §4 and the code; A4–A5 diagram edits approved by the human, then PNG
regeneration (`infrastructure-flow-chart.mmd` 49–50 and `observability-flow-chart.mmd` 7, 36: Kubo span export drawn as
validated; `observability-flow-chart.mmd` 27: public provider discovery latency; `infra-flow-chart.png` named
differently from its source); A6–A8 analysis and approved fixes of the carried-over MS9 and MS10 check gaps (§3) and of
the D3 follow-up, each with a reproduction test first; A9 README and procedures, with an empty record area for the final
candidate.

MS14-B: B1 VM state; B2 `make lint`, `test`, `test-integration`; B3 `make scan`; B4 `make deploy`, `make check`; B5
`make check-failures`; B6–B7 Codex and Gemini review and fixes, at most two cycles; B8 (human) the candidate revision;
B9 its SHA matches what will be deployed. No browser runs while `make check` or `make check-failures` runs; no relaxed
NetworkPolicy, sandbox or security setting to pass a test.

MS14-C, once the date is known: C1–C2 (human) a fresh VM, `make`, every pod Ready; C3 (Claude) `make check`; C4–C8
(human) M1–M10, MS9 and MS10 browser checks, MS11-M1–M5, MS12-M1–M5, profiling checks if MS13 is included; C9 (Claude)
compare with `rules/testing.md` §4 and §6; C10 (human) records the Pre-evaluation row of `validation.md` §2.
`make check-failures` stays on the development VM.

Decisions still needed, in order, with Codex's recommendation:

| # | Decision | Recommendation |
|---|---|---|
| 1 | Access to the soak VM | Now (2026-12-21) |
| 2 | Action after D3 | Fix a confirmed defect; more observation if the evidence is short and time allows; accept the risk only after reviewing the findings |
| 3 | Keeping the development VM | Run on local storage with a recent backup of the stopped VM; keep the `/sgoinfre` copy until the backup is proven |
| 4 | Evaluation date and MS13 | Keep MS13 deferred; an isolated PoC only if time allows and the human wants another bonus |
| 5 | Diagrams and carried-over check gaps | Fix the diagrams and the MS9 and MS10 gaps before the submission |
| 6 | Submission candidate | Fixed after every gate and the review pass |
| 7 | Ready for the evaluation | After TS8 and every included bonus pass on the fresh VM |

Status (2026-12-25):

- Step 1, MS12-D3: done. Result, follow-up and accepted risk are below.
- Step 2, development environment: closed. The development VM now runs from the local disk of the human's laptop, and
  the working tree there holds no `poc/infra-observability/`. Codex recommended a backup on separate storage with a
  restore test; the human decided to skip it, because `make` rebuilds the VM (validated on a fresh VM, 2026-12-17).
  Accepted risk: losing the VM loses its short URLs, IPFS data and telemetry. Checking the school computers for an old
  VM copy or leftover PoC files is deferred to the next visit.
- Step 3, MS13: the human approved an isolated PoC only (2026-12-22; about two weeks to the evaluation), without
  Pyroscope and without a product change, on `bonus/profiling`. Results: `docs/poc/profiling.md`.
  Decision (human, 2026-12-22): implement it without Pyroscope. CPU time, peak linear memory and the hottest functions go
  into the existing traces; no flame graph. Pyroscope was refused for its risk, stopping after the PoC was refused too.
  Plan written by Codex, its decisions D1–D9 and the document changes approved by the human (2026-12-22), §6.1. The PoC
  passed PF1–PF5 in the backend image and the human approved the start of the product change (2026-12-22).
- Step 4, MS14-A: in progress. A1: the evaluation is on one day between 2027-01-04 and 2027-01-07 (human,
  2026-12-28); all five bonuses are included: MS9–MS13 (human, 2026-12-25).

Review before the tests (2026-12-25): documents compared with the code, one Codex and one Gemini review, `make lint` and
`make test` with 0 failures. Committed to the branch before `make test-integration` and `make scan` (human exception to
TS6, 2026-12-25).

`2b9690d` deployed on the development VM (2026-12-27): `make check` and `make check-failures`, all ten faults included, with
0 failures.

M3, M4, M6 and M7 pass again (human, 2026-12-27, `validation.md` §1). Merged into `main` on the human's instruction
(2026-12-27) before `make test-integration` and `make scan`.

`9862ba5` plus the package index update in `scripts/install-tools.sh`, on a new VM of a school computer (2026-12-28): `make`,
`check` (155 checks), `tools`, `test-integration`, `lint` and `scan` exit 0. The VM disk must be on `/goinfre`: on the network
storage `/sgoinfre` writes stalled for up to 36 s, `make test-integration` failed twice and the file system of the VM broke.
VirtualBox puts a new VM in its default machine folder: `VBoxManage setproperty machinefolder /goinfre/<login>` before `make`.

`33da321` on the same VM (2026-12-28): `make check` (155 checks) and `make check-failures` (116 checks) with 0 failures; every
pod is Ready afterwards.

Review of the candidate `16f58b7` (2026-12-28): Gemini, whole repository against the subject: no issues. Codex, changes since
`e87e8b8`: two findings applied (a test compared an error by its message; the *Failed executions* panel now says that it lists
internal errors after a successful run). Not applied:

| Finding (Codex) | Reason |
|---|---|
| high: the startup cleanup can delete outside the workspace root when the root is a path like `link/..` | Rejected: the root is the constant `/tmp/workspaces` of `k8s/app/backend.yaml`, no user input reaches it |
| med: a request that ignores its cancellation for 3 s is still running when the shared resources close | Deferred: the process exits right after, and a longer wait would run into the grace period of the pod |
| med: the success rate includes the previous backend process | Deferred: only while its last samples are in the lookback window of Mimir, some minutes after a restart; the count panels do the same |
| med: undoing the choice of an example also moves the target of Reset | Deferred: Reset then belongs to the example that the editor shows |

B8: the submission candidate was `ac27798` (human, 2026-12-28). `make lint` and `make test` pass on it. The other gates passed on the revisions just before it, which differ in documents, a dashboard description and
one test, and run again in MS14-C.

The candidate was `d422cfd` (human, 2026-12-29). It adds `make browser` for Firefox and
Chrome: only `scripts/browser.sh`, `Makefile` and `README.md` differ in it, so the images and manifests are those of `ac27798`. No
gate ran on it; `shellcheck` passes on the script. Checked by the agent on the development VM with both browsers headless: a C run,
its local IPFS link, Grafana and an outside site open. Not checked: a school computer, and the dashboard panels in Firefox, where the
WebSocket of Grafana does not connect.

The candidate is now `ec71890` (human, 2026-12-30); later commits change documents only. It removes 14 decorative section
dividers and 2 redundant or inaccurate comments in `scripts/check.sh`, `scripts/check-failures.sh`, `scripts/check/faults.sh`
and `scripts/check/cluster.sh` (`AGENTS.md` §10), leaving images, manifests and application code identical to `ac27798`.
Reviewed by Codex (diff: no issues) and Claude (consistency: no diff findings). Host checks pass (`bash -n`,
`shellcheck -S error -x`, `git diff --check`, R8/F13/contrast checks); VM gates (`make lint`, `test`, `test-integration`,
`scan`, `check`, `check-failures`) did not run on the WSL2 host (TS6 exception approved by the human, 2026-12-30) and run in
MS14-C on a new VM.

School network test complete (human, 2027-01-01): `f9c30b6`, which differs from `ec71890` in documents only, on a new VM of a
school computer with its disk on `/goinfre`. `make`, `tools`, `lint`, `test`, `test-integration`, `scan`, `check` (155 checks)
and `check-failures` (116 checks) exit 0 with 0 failures; every pod is Ready afterwards. This closes the TS6 exception of
2026-12-30. Not covered: `make browser` on a school computer and the manual checklist (`validation.md` §1).

PoC code removed (human, 2027-01-02): `poc/wasmtime-go/` is deleted and its results are in `docs/poc/wasmtime-go.md`. Three
backend files change in the path of one comment each, so the candidate has to move from `ec71890` to a revision with this
change. Committed before the gates on the human's instruction (TS6 exception, 2027-01-02); they have not run on it yet.

Next task: MS14-C: the manual checks by the human; `make` and `make check` run again on the VM used for the evaluation.

#### Speed of the telemetry and of the build (2026-12-28)

Asked by the human after a test with the team. From the configuration and earlier logs; the delay per language was not
measured.

| Step until a run is visible in Grafana | Traces, *Profiling* | Metrics |
|---|---|---|
| Backend export interval | 5 s (SDK default) | 10 s (`metricInterval`) |
| Collector `batch` | 1 s | 1 s |
| Storage until a search finds it | Tempo: presumably the longest step, not measured | Not measured |
| Dashboard refresh | 10 s | 10 s |

One run (2026-12-22) was not found by a Tempo search after about 26 s and was found after about 40 s.

Build: a repeated `make deploy` takes about 113 s, because `free_docker_storage` removes the build cache each time to keep the
31 GB VM disk below the eviction threshold (`infrastructure.md` §3.1). A kept cache would not help a new VM, where `make`
takes about 4 minutes. Recommendation: no change.

Telemetry delay: option A, no change (human, 2026-12-29).

| Option | Gain | Cost |
|---|---|---|
| A. No change (chosen) | No new candidate for it | Up to about 40 s of waiting in a demonstration |
| B. Export every 1 s (traces) and 5 s (metrics), refresh every 5 s | Up to about 10 s | A new candidate: gates and manual checks again |
| C. B and the Tempo settings | Possibly the most | Measurement and tests first; the highest risk |

### MS12-D3 result (2026-12-21)

Examined on the VM that ran the soak, from Tempo, Mimir and Loki; Gemini reviewed the analysis. Cause not determined.

- The 4 timeouts are the first 4 soak runs (01:15–01:47 UTC); a run at 01:00, before the soak, timed out too. No run had
  been made since 15:20 UTC the day before. Every run from 01:53 on succeeded.

| Hypothesis | Finding |
|---|---|
| Misclassified timeout | Refuted: all 5 lasted 180 s |
| Verification peer | Not the cause in 3 of the 5 runs: their lookups completed and found no provider record. In the other 2, 4 queries were cut after 1 MiB of lookup events (the defect fixed below); their completed lookups found no record either, but a contribution of the cuts cannot be excluded |
| IPFS node | Not confirmed: what remains is the announcement of the CID, which no trace, log or metric shows |
| VM resources | Refuted: CPU at most 15 % busy, over 70 % of the memory available, no restart |
| Telemetry gaps | None in the application traces and node metrics; the announcement is not covered |
| Outside routing | Not judged for the IPFS node; the verification peer reached the public network throughout |

D3.7 (human, 2026-12-21): fix the 1 MiB cut and accept the remaining risk, stated in the README. Telemetry for
the announcement was the third option and is not started. The fix is not claimed to prevent these timeouts.

#### Follow-up (2026-12-22)

After the fix was deployed, 2 uploaded CIDs were again not found: one, already uploaded on earlier days, timed out at
00:48 and 00:55 UTC; the other, new, was still searched for after 81 s when its backend pod was replaced. An observation from 01:51 to 09:23 UTC followed, with the `dht/provider`
log level raised.

| Point | Finding |
|---|---|
| Mechanism | Confirmed in the source (go-libp2p-kad-dht v0.42.2, used by Kubo v0.43.2): with no public or relay address, `batchProvide` takes the CID off the queue and returns without requeueing it or counting an error. The CID waits for the next scheduled round (22 h interval) |
| State | Observed: no relay address at 01:51 and 02:01, the warning `no self addresses available` at 02:07, 13 relay addresses from 02:11 on |
| The 2 failures of 2026-12-22 | Likely this cause, not observed directly: the count of announced CIDs stood still from 00:55 to 02:21 with an empty queue and no error, but neither the addresses nor the warning were recorded at the time of the uploads |
| The timeouts of 2026-12-20 | Not determined: no evidence for that period |
| Idle time | 6.5 h without uploads did not reproduce a failure: 6 of 6 new CIDs were then found, all with relay addresses present |
| Loss of the relay addresses | Cause not known |

Decision (human, 2026-12-22): log the `dht/provider` warnings of the IPFS node permanently, so that the next failure can
be attributed. This does not prevent the failure.

### 6.1 MS13 plan and decisions

Plan written by Codex, approved by the human on 2026-12-22. Target: done by 2026-12-28, then MS14.

| Decision | Value (human, 2026-12-22) |
|---|---|
| D1 | Verification on the VM of the human's laptop |
| D2 | Global setting, on by default; the path without profiling stays |
| D3 | C first, all four languages as the target; the human decides about a language that fails |
| D4 | PF5 is judged on the median wall time of the whole child process, at most 10 %; the guest time and the absolute difference are published too |
| D5 | 10 ms interval; the five functions with the most samples of their own, and the number of samples; ties, name length and characters bounded |
| D6 | `backend/wasmtime-binding.sh` adds a minimal accessor to the installed copy of the pinned binding |
| D7 | A profiling failure is a bounded status attribute and a warning log; the result, the success rate and the span status do not change |
| D8 | PF1–PF6 pass in the isolated PoC before the product changes (TS21), then again in the product |
| D9 | Memory allocation: allocation count and requested bytes counted inside the guest for C, Rust and AssemblyScript, without an added import, plus initial, peak and grown linear memory for every language. Go shows the linear memory only. `rules/testing.md` §6.2 changed accordingly. Codex advised the counters, Gemini the linear memory only; the experiment is in `docs/poc/profiling.md` |

| Step | Owner | Task | Target |
|---|---|---|---|
| 1 | Claude, human | Specifications, `rules/testing.md` §6.2 (PF2, PF3, PF5), `rules/security.md` I5 status; diagram proposal without Pyroscope, approved by the human | 12-23 |
| 2 | Claude, human | PoC in the backend image (UID 10050, same limits), PF1–PF6; the human records the verdicts | 12-24 |
| 3 | Claude | Product: accessor, profiler in `internal/wasm`, separate bounded channel and parsing in the parent, attributes on the execution span, tests, `make check` | 12-26 |
| 4 | Claude, human | Evidence to `docs/poc/`, PoC removed (TS22), every gate, MS13-M1–M5 by the human, Codex and Gemini review | 12-28 |
| 5 | Human | Merge approval | 12-28 |

Progress: steps 1 and 2 done and step 3 implemented on 2026-12-22. In the test stage of the backend image on a school
computer, the unit and integration tests pass and the overhead of the whole child process is +0.3 % to +3.7 % (programs that
only allocate: C +14.5 %, Rust +10.3 %, AssemblyScript +1.2 %). A Go guest could
exceed the child's 256 MB when the host allows 16 MB stacks (10 of 120 runs, with and without profiling); with stacks bounded
to 8 MB, none of 120 did.

VM of the school computer, 2026-12-22: `make lint`, `test`, `test-integration`, `scan`, `check` and `check-failures` exit 0;
60 of 60 runs succeed four at a time (Go, AssemblyScript, Rust); the soft stack limit of the pod is 8 MB. Overhead of the
whole child process: -1.0 % to +4.1 % (only allocations: C +13.7 %, Rust +9.1 %, AssemblyScript +2.4 %).
`test-integration` first failed twice: once with the VM disk on `/sgoinfre`, where synchronous writes took over 1 s (moved
to `/goinfre`), once because a test program printed a number of lines that depends on the CPU speed (corrected).

VM of the human's laptop (D1), 2026-12-23, `25f4098` plus the uncommitted review fixes: `make lint`, `test`,
`test-integration`, `deploy`, `check` (149 checks) and `check-failures` (42 checks) exit 0. Of `make scan`, only the manifest, secret,
`govulncheck` and `npm audit` steps were run there, and pass. The overhead was not measured again. A development VM set up before this branch needs `make tools` once: the Wasmtime binding
changed. The PoC is removed, its results are in `docs/poc/profiling.md`.

Review (Codex two cycles, Gemini one). Applied: a profile without a thread is refused, the error of closing the profile pipe
after a missed deadline is kept, a test read memory after `free`, the dashboard says that the allocation counts come from
the guest, `observability.md` §3.4 names the call paths. Not applied:

| Finding | Reason |
|---|---|
| Codex, high: a guest that loops in a WebAssembly start section loses its profile | Rejected: the compilers emit no start section (checked in C and AssemblyScript modules, 2026-12-23) |
| Codex, med: a profile with an empty thread counts as complete | Deferred: Wasmtime writes the profile, not the guest |
| Codex, med: a failure to close the profile pipe after a missed deadline is logged, not counted (`rules/clean-code.md` R6) | Fixed (human decision, 2026-12-25): counted as `cleanup_failures{profile_pipe}`; a profile already read is kept |
| Gemini, med: the import comparison test scans bytes instead of parsing the import section | Deferred: the import check of the product already refuses other modules |
| Gemini: the Profiling dashboard in the observability diagram, outdated PNG files | Done (2026-12-23), §6.3 |

MS13-M1–M5 and PF1–PF6 of the product pass (`validation.md` §1.3, §3).
Exception to TS6 (human, 2026-12-23): merged before the image steps of `make scan`, which download 2 to 3 GB and are
planned on the school network. A finding is fixed on `main`. The **V** tags became C and I5 configured on the human's decision (2026-12-23).

Out of scope: Pyroscope, flame graph, pprof, host profiling, a per-request switch, added imports, relaxed limits.
Changed by the human on 2026-12-22: a Profiling dashboard (`observability.md` §5.4), and the call paths next to the ranking of
functions (`profile.hot_paths`), which was an accepted risk before.

### 6.2 Integration of wasm-playground (2026-12-23)

Plan written by Codex, approved by the human on 2026-12-23 as an extension of MS14-A: the UI, dashboard features and Rust
examples of the team's earlier wasm-playground, on `feat/playground-integration`, without any change of the architecture. The other team
member agreed to the use of the source and to the gradients. The features are rewritten for this code base, not copied.

| Decision | Value (human, 2026-12-23) |
|---|---|
| UI depth | The original look, gradients included; CID, local gateway, public gateway and short URL all stay (`DESIGN.md`) |
| Prometheus and Mimir | Selectable data source, Mimir by default; no Prometheus server (`observability.md` §5) |
| Dashboards | Executions and Traces extended with existing telemetry; UIDs and earlier panels kept |
| Rust examples | Five added: prime sieve, exit code, endless allocation, 6 MB of output, use the network; the other five of the source repeat existing ones |

Left out because each needs a decision:

| Feature of the source | What it would change |
|---|---|
| Stage progress (queue, compile, execute, publish) | The API answers once, at the end: a streamed response is needed |
| Stage durations, WASM size and fuel in the result | New fields in the response of `POST /api/run` |
| Recent runs on the page | A new endpoint and stored run data; Grafana lists the latest executions |
| Opening a shared program from its CID | A read path from IPFS to the page |
| Link to the trace of each run | The trace ID in every response, today only for an internal error |
| Draft kept in the browser | User code in `localStorage` |
| Sharing failed runs | The contract that only successful runs are published |
| Failures by reason; compile, execution and publish durations as metrics | A new metric label and new histograms |
| Scatter plot, mean per stage and per-minute maximum in Traces | TraceQL metrics, not validated with the deployed Tempo |
| A Prometheus server next to Mimir | Architecture diagram, collection path, network policy, memory of the 8 GB VM |

`make deploy` and `check` pass with this change, and M3, M4, M6 and M7 pass again (2026-12-27).
`make test-integration` and `scan` pass on `main` (2026-12-28, §6).
Exception to TS6 (human, 2026-12-23): committed and pushed on the branch before `test-integration` and `scan`. The merge into
`main` did not wait for them either (human, 2026-12-27, §6).

### 6.3 Diagrams (MS14-A4, A5; 2026-12-23)

Started by the human on 2026-12-23. The sources now match the deployed system; no component or data path of the system changed.

| Diagram | Correction |
|---|---|
| Infrastructure | Kubo span export drawn as validated (DI1–DI5); the volumes of Mimir, Loki and Tempo added (`infrastructure.md` §5) |
| Observability | Kubo span export and profiler drawn as validated; Profiling dashboard, LogQL from the dashboards (backend logs panel) and the name public provider discovery latency added |
| Application | Source unchanged; image regenerated |

The three PNG files are regenerated from the sources; `infra-flow-chart.png` is now `infrastructure-flow-chart.png`.
