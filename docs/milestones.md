# Milestones

Status as of 2026-12-12. Milestones and their order approved on 2026-12-11.
Completion criteria are owned by [`rules/testing.md`](../rules/testing.md) §4; manual results by
[`validation.md`](validation.md). The prefix is MS because M1–M10 are manual checklist items.

## 1. Overview

| # | Milestone | Done when | Status |
|---|---|---|---|
| MS0 | Design and rules | Architecture, specifications and rules approved | Done |
| MS1 | Blocking PoCs (TS24) | A2, A8, A9, A10, R4 and B5 pass | Done (2026-12-11) |
| MS2 | Foundation | Gate targets and the agent permission file exist; `make` deploys a skeleton | In progress (2026-12-12) |
| MS3 | Backend execution | `POST /api/run` compiles and runs C under every limit | Not started |
| MS4 | IPFS | A successful run returns a CID for a directory with source and output | Not started |
| MS5 | Frontend | The seven items of the subject, V.1.1, work (M7) | Not started |
| MS6 | Observability | Both dashboards, logs for a span and exemplars work (M3–M6) | Not started |
| MS7 | Deployment | `make` installs and deploys everything; `make check` passes | Not started |
| MS8 | Mandatory validated (TS8) | Fresh VM: `make`, `make check`, M1–M10 all pass | Not started |
| MS9 | Bonus | Starts only after MS8 | Blocked by MS8 |

No product code exists yet. MS2 so far: Makefile, install and deploy scripts, namespaces with default-deny ingress,
hosts entries, `make check`, the gate targets and `.claude/settings.json`; parts without inputs yet report NOT
CONFIGURED. Images and Node.js approved 2026-12-12 (`infrastructure.md` §3.1). Frontend lint, Vitest, `npm audit` and the
third-party image report are wired and run once their inputs exist. **Next: MS3.**

## 2. Decisions needed first

Every item is **D** (human decision). Details are in the linked specifications.

| Milestone | Decisions |
|---|---|
| MS2 | Decided 2026-12-12 (`infrastructure.md` §2, §3.1, §4.1, §9) |
| MS3 | A3: API schema, HTTP status codes, size caps. A4: slot count. Server and frontend timeout values; ingress 45 s decided 2026-12-12 ([`application.md`](specifications/application.md) §3, §6, §11) |
| MS4 | **A12: pins left by a timed-out upload (must be decided before this milestone starts).** File names in the uploaded directory; swarm 4001 exposure |
| MS6 | Span names, instrument names and units, interval measured by the duration panels, O6: export failure policy, Loki labels and log fields ([`observability.md`](specifications/observability.md)) |
| MS7 | Workload kinds, ports, storage for Mimir / Loki / Tempo, resource limits, probes |

Runtime dependencies and base images also need approval before use (`AGENTS.md` §3).

## 3. Carried over

| Item | Milestone |
|---|---|
| `agent-workflow.md` §0 and §10 still mark the `.claude/settings.json` checks as not implemented; updating them needs approval | MS2 |
| The 45 s ingress timeout is recorded but not applied; Traefik is configured with the product routes | MS3 |
| Trivy misconfiguration check KSV-0125 (untrusted registry) fails every Docker Hub image; decide trusted registries or a K2 entry before the first workload manifest | MS3 |
| `AGENTS.md` §8 and `rules/security.md` §10 do not yet show the frontend checks and the image report; updating them needs approval | MS2 |
| Re-check the backend and frontend images (`infrastructure.md` §3.1) before the first Dockerfile is written (human request, 2026-12-12) | MS3 |
| Wasmtime must be pinned to 51.0.1: the bindings v51.0.0 ship two critical vulnerabilities (`poc/wasmtime-go/RESULTS.md` §6) | MS3 |
| Wasm child process, A9 and the toolchain inside the backend image are untested ([`reminders.md`](reminders.md)) | MS3 |
| The process limit of 64 was tested with sequential builds only | MS3 |
| Exemplars were tested on one p95 panel; the subject requires them on the duration graphs | MS6 |
| NetworkPolicy N1–N3: only the Kubo RPC deny / allow pair was tested | MS7 |
| `README.md` does not meet subject ch. VI yet (italic first line, three sections) | MS8 |

The Landlock PoC must not be run again (G2). PoC Ingresses use the product hostnames (`grafana.lgtm.local`,
`ipfs.lgtm.local`); remove the PoC namespaces before product routes are deployed.
Each PoC is deleted once its implementation lands (TS22).
