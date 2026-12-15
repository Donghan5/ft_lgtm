# Milestones

Status as of 2026-12-15. Milestones and their order approved on 2026-12-11.
Completion criteria are owned by [`rules/testing.md`](../rules/testing.md) §4; manual results by
[`validation.md`](validation.md). The prefix is MS because M1–M10 are manual checklist items.

## 1. Overview

| # | Milestone | Done when | Status |
|---|---|---|---|
| MS0 | Design and rules | Architecture, specifications and rules approved | Done |
| MS1 | Blocking PoCs (TS24) | A2, A8, A9, A10, R4 and B5 pass | Done (2026-12-11) |
| MS2 | Foundation | Gate targets and the agent permission file exist; `make` deploys a skeleton | In progress (2026-12-12) |
| MS3 | Backend execution | `POST /api/run` compiles and runs C under every limit | Done (2026-12-14) |
| MS4 | IPFS | A successful run returns a CID for a directory with source and output | Done (2026-12-14; L1, adapter checked against the PoC Kubo; end-to-end in the cluster at MS7) |
| MS5 | Frontend | The seven items of the subject, V.1.1, work (M7) | In progress (2026-12-14; served by the cluster at `lgtm.local`, M7 not yet recorded) |
| MS6 | Observability | Both dashboards, logs for a span and exemplars work (M3–M6) | In progress (2026-12-14; TS16 passes in the cluster, M3–M6 not yet checked by hand) |
| MS7 | Deployment | `make` installs and deploys everything; `make check` passes | In progress (2026-12-15; on a fresh VM, `make` run from the host starts the VM and deploys; `make check` and every gate pass, 0 failures, agent run; open: M1 recorded by the human) |
| MS8 | Mandatory validated (TS8) | Fresh VM: `make`, `make check`, M1–M10 all pass | In progress (2026-12-15; plan in §4) |
| MS9 | Bonus | Starts only after MS8 | Blocked by MS8 |

MS2 so far: Makefile, install and deploy scripts, namespaces with default-deny ingress,
hosts entries, `make check`, the gate targets and `.claude/settings.json`; parts without inputs yet report NOT
CONFIGURED. Images and Node.js approved 2026-12-12 (`infrastructure.md` §3.1). Frontend lint, Vitest, `npm audit` and the
third-party image report are wired and run once their inputs exist.

MS3 so far (2026-12-13, uncommitted): `backend/` with the core, the C compiler adapter, the wasm child runtime and
the HTTP handler; unit tests (L1) pass; `make test-integration` builds the `test` stage of `backend/Dockerfile` and the L2 tests pass
there as UID 10050 (toolchain and wasm child inside the image); `make scan` passes on the backend image after the targeted package upgrade (§3).
Decided 2026-12-13: Docker Engine as the image builder, single-threaded `wasm-ld`
with `RLIMIT_NPROC` raised after an MS7 measurement, gosec G103 excluded for `landlock.go` only, workspace root `0700`
(B3), host clock and randomness for guests, no idempotency key for short URLs.

MS5 so far (2026-12-14): `frontend/` with the editor, Run, result panel and sharing links; Vitest (L1),
`make lint` with every TypeScript, ESLint, stylelint, Prettier and contrast check, the J1 wire-name contract test; the
frontend image (`frontend/Dockerfile`, `nginx.conf`) serves the build as UID 101 on a read-only root with the S6
headers. Checked through a temporary proxy with the backend image and the PoC Kubo: success (CID), compilation error,
time limit, exit code and invalid request responses. Decided 2026-12-14: the editor is mounted in a shadow root so
CodeMirror's styles pass `default-src 'self'` (S6 unchanged), busybox upgraded in the frontend runtime stage, public
gateway `ipfs.orbitor.dev` (`DESIGN.md` §7), `@lezer/highlight` for the token-based highlight style, with the `--color-syntax-*` tokens of `DESIGN.md` §3. The shadow-root
styling under the CSP passed a browser check (human, 2026-12-14). Open: the M7 result in `docs/validation.md`.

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
| Wasmtime must be pinned to 51.0.1: the bindings v51.0.0 ship two critical vulnerabilities (`poc/wasmtime-go/RESULTS.md` §6). Pinned by `backend/wasmtime-binding.sh`; `TestPatchedRuntimeIsLinked` checks the linked version | MS3 |
| `LGTM_WORKSPACE_ROOT` must name a subdirectory of the workspace emptyDir, not its mount point: the backend refuses an existing root whose mode is not `0700`, and kubelet creates emptyDir mounts `0777` (`infrastructure.md` §5) | MS7 |
| Frontend runtime image `nginx:1.30.9-alpine`: the 3 fixable HIGH (busybox) are fixed by upgrading only those packages in the runtime stage (2026-12-14, `infrastructure.md` §3.1); drop the upgrade when a newer stable base build is pinned | MS7 |
| Public gateway: `make check` confirms the run's CID on `ipfs.lgtm.local`; resolution from another network is M2 | MS8 |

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
Each PoC is deleted once its implementation lands (TS22); done 2026-12-15 except `poc/wasmtime-go/`.

## 4. MS8 plan

Written by Codex (`agent-workflow.md` §11), approved by the human on 2026-12-15. No new features: MS8 validates the
mandatory part on a fresh VM and collects the evidence.

| # | Owner | Task | Done when |
|---|---|---|---|
| 1 | Human | Approve the plan and the revision to validate | Done (2026-12-15) |
| 2 | Claude | Record the plan; separate the revision from uncommitted changes | Done (2026-12-15) |
| 3 | Claude | Compare the subject, specifications, `DESIGN.md` and `rules/testing.md` §4 with the code, manifests and dashboards | Done (2026-12-15) |
| 4 | Claude | Check the gate scripts and `poc/`; report TS22 cleanup candidates and the N1–N3 record difference | Done (2026-12-15) |
| 5 | Human | Decide the mismatches, the PoC files to keep and the changes needed | Done (2026-12-15) |
| 6 | Claude | Update the AI usage in `README.md`; fix approved mandatory defects only, with review (`agent-workflow.md` §3) | Done (2026-12-15) |
| 7 | Claude | Development VM: `make lint`, `test`, `test-integration`, `scan`; also `deploy` and `check` after a deployment change | Done (2026-12-15); every target exits 0 |
| 8 | Human | Fresh VM: `make` from the host, then `kubectl get pods -A` | Deployed without manual steps; every pod Ready (M1) |
| 9 | Claude | Same VM: `make check` | 0 failures |
| 10 | Human | Perform M1–M10 and record them in `validation.md` §1 | Every item has a result and a date |
| 11 | Claude | Compare the automated and recorded results with `rules/testing.md` §4 | No missing, failed or mixed-revision evidence |
| 12 | Human | Record the "Mandatory validated" gate in `validation.md` §2; approve closing MS2 and MS5–MS8 | TS8 recorded as passed |
| 13 | Claude | Synchronise this file and the related documents | Status and records agree |

Decided with the plan (2026-12-15):

- Revision: `31f011c` plus the approved document changes. A later product change moves the revision, and tasks 7–11 are
  repeated on the new one.
- MS2, MS5, MS6 and MS7 close together with MS8, on the evidence of the same fresh-VM run.
- The human records N1–N3 in `validation.md` §3 from the fresh-VM run of task 9.
- PoC code is removed under TS22; the evidence and references still needed are kept.

Decided in task 5 (2026-12-15):

- The pre-loaded example demonstrates the language, and an example selector adds programs that succeed, fail and reach
  the limits (`DESIGN.md` §4). This product change moves the revision to validate past `31f011c`.
- `poc/wasmtime-go/` stays for the A9 re-tests; the other six PoCs are removed, with their results in `docs/poc/`.
- A new development VM replaces the previous one, whose files are not on this computer.

No run request is sent from a browser while `make check` runs: TS16 compares exact counter changes.
