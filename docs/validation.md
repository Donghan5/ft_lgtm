# Validation Record

Human-recorded evidence for manual (M) items and PoC verdicts. Rules: [`rules/testing.md`](../rules/testing.md)
(TS2: only the human fills in Result and Date; agents propose procedures and expected results).

Result values: `pass`, `fail`, `not run`.

## 1. Manual checklist — mandatory (`rules/testing.md` §4)

| # | Item | Procedure | Expected result | Result | Date |
|---|---|---|---|---|---|
| M1 | Fresh-VM deployment | New VM → `make` → `kubectl get pods -A` | Completes without manual steps; all pods Ready | pass | 2026-12-17 |
| M2 | Public gateway | Run a program; open `https://ipfs.orbitor.dev/ipfs/<CID>` from a different device and network | Directory with source and output, same content as `ipfs.lgtm.local` | pass | 2026-12-28 |
| M3 | Dashboard 1 data | Open the metrics dashboard after `make check` | Successful, failed and total execution panels show data | pass | 2026-12-28 |
| M4 | Dashboard 2 data | Open the traces dashboard after `make check` | Trace duration over time, slowest executions, mean and longest duration panels show data | pass | 2026-12-28 |
| M5 | Logs for this span | Open a trace from M4 → a span → "Logs for this span" | Correlated logs of that span are shown | pass | 2026-12-28 |
| M6 | Exemplar → trace | Click an exemplar on a duration graph | The corresponding trace opens | pass | 2026-12-28 |
| M7 | Frontend | Load `lgtm.local` and run the pre-loaded example, a compile error and a runtime error | Editor, pre-loaded example, Run button, execution feedback, error display, output display and IPFS link all present and working | pass | 2026-12-28 |
| M8 | README | Compare `README.md` with subject ch. VI | Italic first line, Description, Instructions, Resources with AI usage | pass | 2026-12-17 |
| M9 | No cloud services | Review manifests, configuration and Makefile for external service dependencies | Everything runs inside the VM; only the public IPFS swarm is external | pass | 2026-12-17 |
| M10 | Repository content | Compare the repository with `infrastructure.md` §10 | Every listed file and directory present | pass | 2026-12-17 |

The results recorded for revision `39bd508` (2026-12-15) were reset the same day because the product changed afterwards.
The human performs and records M1–M10 on a new VM.
M1–M10 pass for revision `31c9aae` on a new VM (2026-12-17): the human checked M2–M7 manually; the agent checked M1
(`make`, all pods Ready) and M8–M10 and recorded every result on the human's explicit delegation.
M3, M4, M6 and M7 pass again after the frontend and dashboard changes (`docs/milestones.md` §6.2), checked by the human on
the development VM with `2b9690d` deployed; recorded by the agent on the human's explicit delegation (2026-12-27).
M2–M7 pass again on the candidate `ac27798` (2026-12-28), checked by the human with the team member on the development VM and
recorded by the agent on the human's report. The same check covered the bonuses in short form, all passed: a run in each of
the four languages (MS9), opening a short URL (MS10), data in every kind of *Infrastructure* panel (MS11), Kubo spans under
`ipfs.upload` and the provider discovery latency (MS12), data in the three *Profiling* tables and the trace link (MS13). The rows
of §1.1–§1.3 keep the dates of their full checks.

## 1.1 Manual checklist — Infrastructure Observability (bonus, MS11)

Procedure: after `make check`, open the *Infrastructure* dashboard at `grafana.lgtm.local` (last 1 hour)
(`docs/milestones.md` §5.3 DEC-10).
MS11-M1–M5 were recorded by the agent on the human's explicit delegation after the human checked the dashboard
(2026-12-19); `make check` and `make check-failures` passed on the same tree.

| # | Panel | Expected result | Result | Date |
|---|---|---|---|---|
| MS11-M1 | Node CPU and memory usage | One CPU and one memory line for node `ft-lgtm`, between 0 % and 100 %, moving over time | pass | 2026-12-19 |
| MS11-M2 | Kubernetes object health | Pod counts by phase (Running above 0); 0 Running pods not Ready and 0 Deployments not Available, in green | pass | 2026-12-19 |
| MS11-M3 | Container resource usage | One row per container of the `app` and `observability` namespaces with CPU cores and memory | pass | 2026-12-19 |
| MS11-M4 | Deployment desired vs available replicas | Every Deployment listed; Desired equals Available | pass | 2026-12-19 |
| MS11-M5 | Pod and container restarts | One row per container; after `make check-failures` the restored Kubo and Collector pods are new pods, not restarts | pass | 2026-12-19 |

## 1.2 Manual checklist — Deep IPFS Integration (bonus, MS12)

Procedure: after `make check`, run the C example in the editor, then open Grafana at `grafana.lgtm.local`
(`docs/milestones.md` §5.4).
MS12-M1–M5 were recorded by the agent after the human reported that all of them had passed in an earlier test. The date
is the day of that report; the day of the test was not stated.

| # | Check | Expected result | Result | Date |
|---|---|---|---|---|
| MS12-M1 | Open the run's trace in Tempo | Under `ipfs.upload`, Kubo spans of service `ipfs` (`POST /api/v0/`, `CoreAPI.UnixfsAPI.Add`, `CoreUnix.Adder.*`) | pass | 2026-12-21 |
| MS12-M2 | Find the `ipfs.verification` trace of the same CID (search by `ipfs.cid`) | A separate trace whose link opens the run's `ipfs.upload` span; `ipfs.provider_discovery` with spans of service `verification-peer` under it | pass | 2026-12-21 |
| MS12-M3 | *Executions* dashboard, last 1 hour | *Public provider discovery latency* shows p50 and p95; *Availability verifications by result* counts the run as `success` | pass | 2026-12-21 |
| MS12-M4 | Click a point of the latency panel | The exemplar opens the verification trace | pass | 2026-12-21 |
| MS12-M5 | Stop the verification peer (`kubectl -n app scale deploy/verification-peer --replicas=0`), run again, wait 3 minutes, scale back to 1 | The run succeeds with its CID and short URL; the verification is counted as `error` or `timeout`; the next run after the restore is counted as `success` | pass | 2026-12-21 |

## 1.3 Manual checklist — Performance Profiling (bonus, MS13)

Procedure: after `make check`, open the *Profiling* dashboard at `grafana.lgtm.local` (last 1 hour)
(`docs/specifications/observability.md` §5.4, §7). Procedures and expected results proposed by the agent (2026-12-23).
MS13-M1–M5 were recorded by the agent on the human's explicit delegation (2026-12-23) after the human reported that all of
them had passed on a school computer on 2026-12-22, before the review fixes of 2026-12-23 (`docs/milestones.md` §6.1).

| # | Check | Expected result | Result | Date |
|---|---|---|---|---|
| MS13-M1 | *Recent runs* | Runs in C, Rust, Go and AssemblyScript with CPU time, linear memory and, except for Go, allocations | pass | 2026-12-22 |
| MS13-M2 | Run the C example *Infinite loop* in the editor, then look at *Hot paths of the runs with the most CPU time* | The run is listed with about 5 s of CPU time and a hot path that starts with `main` | pass | 2026-12-22 |
| MS13-M3 | *Most memory* | At most ten runs, largest linear memory first, none above 10 MB | pass | 2026-12-22 |
| MS13-M4 | Click the *Trace* column of a run | The `execution` span of that run opens and its `profile.*` attributes equal the row | pass | 2026-12-22 |
| MS13-M5 | Run the C examples *Compilation error* and *12 MB of memory* in the editor | Both are reported as before; a run that never started has no profile and no row in the dashboard | pass | 2026-12-22 |

## 2. Gate runs

| Gate | Scope | Result | Date | Notes |
|---|---|---|---|---|
| Mandatory validated (TS8) | Fresh VM: `make` → `make check` → §1 | pass | 2026-12-17 | Revision `31c9aae`; `make check`: 73 checks, 0 failures |
| Pre-evaluation (TS8) | Fresh VM: `make` → `make check` → §1 | not run | — | — |

## 3. Technical validation (PoC) verdicts

Details live in the owning specification section; this table is the summary.
A2, A9 and R4 were recorded by the agent on the human's explicit delegation after reviewing the results (2026-12-11).
N1–N3 pass in `make check` on a new VM (revision `31c9aae`, 2026-12-17), recorded by the agent on the human's explicit
delegation. The A2 row for Rust, Go and AssemblyScript was recorded by the agent on the human's explicit delegation
(2026-12-17) from the Polyglot PoC results. MS11 C1–C6 were recorded by the agent on the human's explicit delegation
after the human reviewed the PoC observations (2026-12-18). MS12 DI1–DI5 were recorded by the agent on the human's
explicit delegation (2026-12-19); DI5 was measured on the development network only. The
school-network verdict on DI4–DI5 was recorded the same way (2026-12-21). MS13 PF1–PF5 of the PoC were recorded by the agent on
the human's explicit delegation; the human checked PF3 in Grafana (2026-12-22). PF1–PF6 of the product were recorded the
same way (2026-12-23).

| Item | Specification | Result | Date |
|---|---|---|---|
| A2 C toolchain (wasi-sdk) and exact WASI import list (I1) | `application.md` §11 | pass | 2026-12-10 |
| A2 Rust, Go and AssemblyScript toolchains under the compiler limits and the unchanged sandbox (Polyglot PoC) | `application.md` §4.3, [`poc/polyglot.md`](poc/polyglot.md) | pass | 2026-12-16 |
| A8 10 kB output cap | `application.md` §11 | pass | 2026-12-10 |
| A9 epoch interruption vs blocking host calls | `application.md` §11 | pass | 2026-12-11 |
| A10 runtime initialization timeout | `application.md` §11 | pass | 2026-12-10 |
| R4 explicit Wasmtime `Close` | `rules/clean-code.md` §1 | pass | 2026-12-11 |
| B5 Landlock for the compiler | `rules/security.md` §1 | pass | 2026-12-11 |
| O4 end-to-end exemplar path | `observability.md` §9 | pass | 2026-12-11 |
| K1 Kubo image under the security context | `rules/security.md` §4 | pass | 2026-12-10 |
| NetworkPolicy enforcement (N1–N3) | `infrastructure.md` §7 | pass | 2026-12-17 |
| MS11 infrastructure metric sources C1–C6 (Node Exporter, kube-state-metrics, Kubelet/cAdvisor, Prometheus receiver, Mimir series, cost) | `infrastructure.md` §8, [`poc/infra-observability.md`](poc/infra-observability.md) | pass | 2026-12-18 |
| Deep IPFS DI1–DI5 (Kubo v0.43.2; DI4–DI5 against the 2026-12-19 criteria, development network only) | `observability.md` §3.3, `rules/testing.md` §6.1, [`poc/deep-ipfs.md`](poc/deep-ipfs.md) | pass | 2026-12-19 |
| Deep IPFS DI4–DI5 on the school network (Kubo v0.43.2, 5 of 5 CIDs within 180 s) | `observability.md` §3.3, `rules/testing.md` §6.1, [`poc/deep-ipfs.md`](poc/deep-ipfs.md) | pass | 2026-12-21 |
| Profiling PF1–PF5 in the isolated PoC (backend image, four languages, school computer) | `observability.md` §7, `rules/testing.md` §6.2, [`poc/profiling.md`](poc/profiling.md) | pass | 2026-12-22 |
| Profiling PF1–PF6 in the product (PF5: overhead -1.0 % to +4.1 %, measured on the VM of the school computer on 2026-12-22, not measured again) | `observability.md` §7, `rules/testing.md` §6.2, `docs/milestones.md` §6.1 | pass | 2026-12-23 |
