# Validation Record

Human-recorded evidence for manual (M) items and PoC verdicts. Rules: [`rules/testing.md`](../rules/testing.md)
(TS2: only the human fills in Result and Date; agents propose procedures and expected results).

Result values: `pass`, `fail`, `not run`.

## 1. Manual checklist — mandatory (`rules/testing.md` §4)

| # | Item | Procedure | Expected result | Result | Date |
|---|---|---|---|---|---|
| M1 | Fresh-VM deployment | New VM → `make` → `kubectl get pods -A` | Completes without manual steps; all pods Ready | not run | — |
| M2 | Public gateway | Run a program; open `https://ipfs.orbitor.dev/ipfs/<CID>` from a different device and network | Directory with source and output, same content as `ipfs.lgtm.local` | not run | — |
| M3 | Dashboard 1 data | Open the metrics dashboard after `make check` | Successful, failed and total execution panels show data | not run | — |
| M4 | Dashboard 2 data | Open the traces dashboard after `make check` | Trace duration over time, slowest executions, mean and longest duration panels show data | not run | — |
| M5 | Logs for this span | Open a trace from M4 → a span → "Logs for this span" | Correlated logs of that span are shown | not run | — |
| M6 | Exemplar → trace | Click an exemplar on a duration graph | The corresponding trace opens | not run | — |
| M7 | Frontend | Load `lgtm.local` and run the pre-loaded example, a compile error and a runtime error | Editor, pre-loaded example, Run button, execution feedback, error display, output display and IPFS link all present and working | not run | — |
| M8 | README | Compare `README.md` with subject ch. VI | Italic first line, Description, Instructions, Resources with AI usage | not run | — |
| M9 | No cloud services | Review manifests, configuration and Makefile for external service dependencies | Everything runs inside the VM; only the public IPFS swarm is external | not run | — |
| M10 | Repository content | Compare the repository with `infrastructure.md` §10 | Every listed file and directory present | not run | — |

The results recorded for revision `39bd508` (2026-12-15) were reset the same day because the product changed afterwards.
The human performs and records M1–M10 on a new VM.

## 2. Gate runs

| Gate | Scope | Result | Date | Notes |
|---|---|---|---|---|
| Mandatory validated (TS8) | Fresh VM: `make` → `make check` → §1 | not run | — | — |
| Pre-evaluation (TS8) | Fresh VM: `make` → `make check` → §1 | not run | — | — |

## 3. Technical validation (PoC) verdicts

Details live in the owning specification section; this table is the summary.
A2, A9 and R4 were recorded by the agent on the human's explicit delegation after reviewing the results (2026-12-11).
N1–N3 were reset with the manual checklist (§1) and wait for `make check` on the next new VM.

| Item | Specification | Result | Date |
|---|---|---|---|
| A2 C toolchain (wasi-sdk) and exact WASI import list (I1) | `application.md` §11 | pass | 2026-12-10 |
| A8 10 kB output cap | `application.md` §11 | pass | 2026-12-10 |
| A9 epoch interruption vs blocking host calls | `application.md` §11 | pass | 2026-12-11 |
| A10 runtime initialization timeout | `application.md` §11 | pass | 2026-12-10 |
| R4 explicit Wasmtime `Close` | `rules/clean-code.md` §1 | pass | 2026-12-11 |
| B5 Landlock for the compiler | `rules/security.md` §1 | pass | 2026-12-11 |
| O4 end-to-end exemplar path | `observability.md` §9 | pass | 2026-12-11 |
| K1 Kubo image under the security context | `rules/security.md` §4 | pass | 2026-12-10 |
| NetworkPolicy enforcement (N1–N3) | `infrastructure.md` §7 | not run | — |
| Deep IPFS DI1–DI5 | `observability.md` §3.3 | not run | — |
| Profiling PF1–PF6 | `observability.md` §7 | not run | — |
