# Milestones

> **To do (human, on the VM):** delete the PoC namespaces `ipfs-poc` and `o4-poc`. Since 2026-12-14 their
> Deployments run 0 replicas and their Ingresses are gone, so they no longer conflict with `make deploy` (hostPort 4001,
> `grafana.lgtm.local`, `ipfs.lgtm.local`). Check what is left, then delete:
>
> ```sh
> vagrant ssh -c 'sudo k3s kubectl get all,pvc,ingress -n ipfs-poc; sudo k3s kubectl get all,pvc,ingress -n o4-poc'
> vagrant ssh -c 'sudo k3s kubectl delete namespace ipfs-poc o4-poc'
> ```
>
> Their PVC data is lost. Remove this note afterwards.

Status as of 2026-12-13. Milestones and their order approved on 2026-12-11.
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
| MS5 | Frontend | The seven items of the subject, V.1.1, work (M7) | In progress (2026-12-14, uncommitted) |
| MS6 | Observability | Both dashboards, logs for a span and exemplars work (M3–M6) | In progress (2026-12-14, uncommitted; TS16 passes in the cluster, M3–M6 not yet checked by hand) |
| MS7 | Deployment | `make` installs and deploys everything; `make check` passes | In progress (2026-12-14, uncommitted; `make deploy` and `make check` pass on the existing VM, fresh-VM `make` not yet run) |
| MS8 | Mandatory validated (TS8) | Fresh VM: `make`, `make check`, M1–M10 all pass | Not started |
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

MS5 so far (2026-12-14, uncommitted): `frontend/` with the editor, Run, result panel and sharing links; Vitest (L1),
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
| The wasm child and the toolchain pass in the image's `test` stage (2026-12-13); A9 under the K1 pod security context is still untested ([`reminders.md`](reminders.md)) | MS7 |
| `LGTM_WORKSPACE_ROOT` must name a subdirectory of the workspace emptyDir, not its mount point: the backend refuses an existing root whose mode is not `0700`, and kubelet creates emptyDir mounts `0777` (`infrastructure.md` §5) | MS7 |
| Trace context injection into the Kubo RPC request and the CID span attribute (`application.md` §8.1) need the OTel setup | MS6 |
| Cleanup failures (workspace removal, Kubo response close) are logged but not counted (`rules/clean-code.md` R6) | MS6 |
| End-to-end check: a run through the deployed backend returns a CID that resolves on `ipfs.lgtm.local` and a public gateway | MS7 |
| VM disk is 31 GB: `make test-integration` and `make scan` now remove Docker build storage when they finish (2026-12-14). Check the peak during the MS7 image builds | MS7 |
| `RLIMIT_NPROC` stays 64 with single-threaded `wasm-ld` until the backend pod's peak task count under 4 concurrent requests is measured (`application.md` §4) | MS7 |
| Frontend runtime image `nginx:1.30.9-alpine`: the 3 fixable HIGH (busybox) are fixed by upgrading only those packages in the runtime stage (2026-12-14, `infrastructure.md` §3.1); drop the upgrade when a newer stable base build is pinned | MS7 |
| Exemplars were tested on one p95 panel; the subject requires them on the duration graphs | MS6 |
| The frontend accepts an `internal_error` without `trace_id`, because the backend sends none until the OTel setup; require it then (`application.md` §3.3, `rules/security.md` S2) | MS6 |
| NetworkPolicy N1–N3: only the Kubo RPC deny / allow pair was tested | MS7 |
| `make preview` / `make preview-stop` (`scripts/preview.sh`, 2026-12-14) serve the frontend and backend images on `192.168.56.10:18080` against the PoC Kubo until the cluster deploys them; remove them once `lgtm.local` serves the application | MS7 |
| `README.md` does not meet subject ch. VI yet (italic first line, three sections) | MS8 |

The Landlock PoC must not be run again (G2). PoC Ingresses use the product hostnames (`grafana.lgtm.local`,
`ipfs.lgtm.local`); remove the PoC namespaces before product routes are deployed.
Each PoC is deleted once its implementation lands (TS22).
