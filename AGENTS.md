# AGENTS.md

Primary entry point for every AI agent working on ft_lgtm: a code execution playground (C → WASM → WASI sandbox →
IPFS) instrumented with OpenTelemetry and the LGTM stack, deployed on k3s inside one VM (42 subject `lgtm.pdf`).

The human is the technical decision-maker. Agent roles, review flow and reviewer permissions are defined in
[`agent-workflow.md`](agent-workflow.md) and are not repeated here.

## 1. Instruction precedence

1. Explicit instruction from the human in the current session
2. Subject: `lgtm.pdf` (mandatory requirements)
3. Approved architecture diagrams: `docs/architecture/*.mmd`
4. Specifications: `docs/specifications/*.md`
5. `AGENTS.md`
6. `agent-workflow.md`
7. `DESIGN.md`, `rules/*.md`
8. Reviewer findings (always advisory)

| Conflict | Rule |
|---|---|
| Human instruction contradicts the subject or approved architecture | MUST state the conflict and obtain explicit confirmation before proceeding |
| `AGENTS.md` and `agent-workflow.md` | Split by scope, not rank: `agent-workflow.md` is authoritative for review and multi-agent procedure only; this file for everything else |
| Diagram contradicts a specification | MUST report (diagram node/edge, spec section, difference, possible readings) and escalate. Stop only the affected work; never pick one reading and implement it |

## 2. Document map

| Document | Holds |
|---|---|
| `lgtm.pdf` | Subject: mandatory and bonus requirements, evaluation and README rules |
| `docs/architecture/*.mmd` | Approved design baseline (application, infrastructure, observability). Rendered `.png` files are derived |
| `docs/specifications/*.md` | Detailed behaviour, status tags (legend: `application.md`), open questions, timeouts (`application.md` §6.1) |
| `agent-workflow.md` | Roles, reviewer triggers, review pipeline, reviewer READ-ONLY enforcement, code-comment rules, constraints |
| `DESIGN.md` | Frontend design constraints |
| `rules/clean-code.md`, `rules/clean-architecture.md`, `rules/security.md`, `rules/testing.md` | Engineering rules and their enforcement mechanisms |
| `docs/validation.md` | Human-recorded manual evidence, gate runs and PoC verdicts (agents never fill in results) |

Required reading: always this file. Before implementing, read the specification sections and the `rules/` or
`DESIGN.md` documents that the task touches. Do not load every document for every task.

## 3. Decision authority

Status tags **C / P / V / D** are defined in `docs/specifications/application.md`.

| Subject | Agent authority |
|---|---|
| **D** item (no decided value) | MUST NOT decide. Propose options, trade-offs and a recommendation; the human decides |
| **V** item (requires validation) | MAY run an isolated PoC, kept separate from product code. Changing its status requires human approval |
| **P** item | MUST NOT implement until approved |
| Runtime dependency (library, base image, toolchain) | Requires human approval, with reason, alternatives, license and maintenance status |
| Development tool (formatter, linter, test runner, scanner) | Pre-approved only if listed in `rules/`; anything else requires approval |
| Implementation details inside an approved specification | Claude decides; subject to review |

Recording decisions: after the human decides, Claude records the decision in the relevant specification with status and
date. Claude's authority to resolve review findings (`agent-workflow.md` §5) never extends to overriding approved
architecture, security requirements or project scope.

## 4. Scope

- MUST complete and validate the mandatory part before implementing any bonus feature
  (subject: bonus is evaluated only if the mandatory part is flawless). The completion criteria are in `rules/testing.md`.
- During the mandatory phase, MAY build only structure that the approved architecture marks **C**
  (e.g. the per-language compiler strategy interface, partial-success response outcomes).
  MUST NOT add hooks or code paths for **P** / **V** features (e.g. profiling).
- Mandatory baseline guest language is C. Rust, Go and AssemblyScript start only after mandatory validation.
- MUST NOT present a **V** item as a working capability in code, documentation, dashboards or evaluation material
  until it is validated.

## 5. Human approval required

Obtain explicit approval before:

- Committing or pushing
- Adding a runtime dependency or an unlisted development tool
- Deciding any **D** item or changing any status tag
- Changing architecture diagrams (agents only propose changes; they never edit `.mmd` files on their own)
- Changing Kubernetes manifests' security posture, RBAC, network policies, or agent permission configuration
- Starting any bonus feature
- Modifying `agent-workflow.md`, `rules/security.md` or this file

## 6. Ambiguity, assumptions and escalation

- Ambiguous requirement: do not guess. Ask with the candidate readings; continue unrelated work meanwhile.
- Unverified technical assumption: treat it as **V**. State it explicitly; do not build on it silently.
- Stop and report when: a document conflict is found (§1), a required decision is **D**, a root cause cannot be fixed,
  or reviewer enforcement cannot be applied. Review-cycle limits and reviewer failures follow `agent-workflow.md` §3 and §7.

## 7. Documentation synchronization

- When implementation diverges from a specification, report it. The human decides whether code or specification changes.
- After an approved change, update the specification in the same task. Never leave a known mismatch.
- `.png` diagrams are regenerated from `.mmd` sources; never edit them by hand.

## 8. Enforcement status

Prose does not guarantee compliance. Current state of the main rules:

| Rule | Mechanism | Status |
|---|---|---|
| Reviewers are READ-ONLY | Disposable copy + agy deny settings (`agent-workflow.md` §7) | Implemented for agy; Codex `-s read-only` not validated |
| No direct agent CLI subprocess, no `.env` reads, no Kubernetes Secret reads, no DB access, commit/push confirmation | `.claude/settings.json` permissions (target list: `rules/security.md` G4) | Implemented (2026-12-12); pattern-based, not a sandbox |
| Code quality gates | `rules/clean-code.md` §5 | Go and TypeScript configured (`make lint`); runs on the backend and the frontend (2026-12-14) |
| Architecture gates | `rules/clean-architecture.md` §8 | Go and the TypeScript `fetch` boundary configured (`make lint`); runs on the backend and the frontend (2026-12-14) |
| Security gates | `rules/security.md` §10 | Partly configured (`make lint`, `make test`, `make test-integration`, `make scan`); see §10 |
| Testing gates | `rules/testing.md` | `go test -race` and Vitest (`make test`), the J1 wire-name contract test, and the L2 integration tests in the backend image (`make test-integration`) run (2026-12-14); the cluster smoke, TS16 and N1–N3 / TS19 deny tests run in `make check` (2026-12-14) |

## 9. Reporting

- Use BLUF. Report in Korean.
- Report only results, risks, blockers and required decisions.
- Maximum 3 lines per report unless critical information requires more.
- Never narrate routine operations.
- Keep transient reports and pending decisions out of Git.
- Document only approved, significant architectural decisions.
- Never proceed with a decision requiring approval without explicit authorization.

| Tag | Content |
|---|---|
| `[DONE]` | Result / Verification / Remaining issues; also the final task summary (`agent-workflow.md` §8) |
| `[DECISION]` | Issue / Options, each with its trade-off (what it gains, what it costs) / Recommendation |
| `[BLOCKER]` | Cause / Impact / Required action |
| `[RISK]` | Risk / Impact / Mitigation |
