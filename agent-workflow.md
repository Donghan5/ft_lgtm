# Agent Workflow

This document defines the roles of Claude, Codex and Gemini in coding work, the review flow between them, and who
plans the milestones (Section 11).
All agents follow this document as a priority rule.

> **⚠ Reviewers (Codex, Gemini) are READ-ONLY, without exception.** This includes Codex acting as the planner.
> Reviewers never create, modify or delete files, and never execute commands
> (only exception: file-reading commands by Codex inside the disposable copy, Section 7).
> This constraint is enforced by launch arguments and an isolated copy, not by prompts (Section 7).
> If the enforcement cannot be applied, do not launch the reviewer.

---

## 0. Execution environment

- In a Herdr-managed environment, use the Herdr skill automatically.
- Start review requests according to Section 2 without waiting for a separate user instruction.
- Agents communicate only through the Herdr CLI. Never launch another agent's CLI directly
  as a subprocess.
  (enforced: `.claude/settings.json` deny, `rules/security.md` G4)
- If the Herdr skill is unavailable, refer to the output of `herdr --skill`.

---

## 1. Roles

| Agent | Role | Scope |
|---|---|---|
| **Claude** | Implementer + final decision-maker | Entire task |
| **Codex** (planner) | Milestone planner: owns the content of every milestone plan (Section 11) | Entire repository |
| **Codex** (reviewer) | Precise diff reviewer | The current change (diff) only |
| **Gemini** | Repository consistency reviewer | Entire repository / all related modules |

- **Only Claude** modifies project files. Reviewers are **READ-ONLY** (enforced in Section 7).
- **Claude always decides** whether to apply a finding. Reviewer findings are recommendations, not commands.
- **Codex always writes** the milestone plan. Claude does not draft, rewrite or replace one (Section 11).
- When reviewers disagree, Claude compares the evidence, decides, and records the reason in one line.

---

## 2. When to call reviewers

| Situation | Reviewer |
|---|---|
| Small change, bug fix, refactoring | Codex |
| Business logic change, performance optimization | Codex |
| Test additions | Codex |
| New module, structural / interface change | Gemini (with Codex if needed) |
| Large refactoring | Gemini + Codex in parallel |
| Analysis of long logs, traces or specification documents | Gemini |
| Memory, concurrency, IPC or security-related code | Codex + Gemini in parallel |
| DB schema change, deployment / infrastructure change | Codex + Gemini in parallel |
| Right before merge / right before evaluation | Codex + Gemini in parallel |

Proceed without review for:
- Typos, comments, formatting changes
- Minor documentation edits
- Simple lookups and questions that do not change code

---

## 3. Default pipeline

```
1. Claude: understand the task and existing code → implement the simplest correct solution
2. Claude: run lint, type check and relevant tests
3. Codex: diff review (when reporting a bug, include a test that reproduces it)
4. Claude: add the reproduction test → fix the root cause (until the test passes)
5. [structural change / right before merge] Gemini: repository consistency review
6. Claude: decide what to apply → lint, type check, regression tests → final summary (Section 8)
```

- Review → fix cycles are limited to **2**. Findings remaining after 2 cycles are listed and handed to the human.
- If the root cause cannot be fixed, do not work around it: stop and report.
- If a reviewer cannot be called, state that in the final summary.

---

## 4. Review output format (Codex and Gemini)

Write every finding in the format below, sorted by severity.

```
- [severity] file:line — problem summary
  Evidence: reproduction condition (input or state → wrong result), impact
  Suggestion: fix direction (code only when necessary)
```

Severity:
- `high` — crash, memory leak / corruption, data loss, security problem, requirement violation
- `med` — missed edge case, insufficient error handling, real maintainability problem
- `nit` — minor improvement

- State on the last line whether it is safe to merge / submit (`safe to ship: yes/no`).
- If a finding is of the same kind as one from a previous review, tag it `[check candidate]`
  and propose a lint rule, compiler flag or CI check that would prevent it.

**If there are no problems, output the single line `No issues found.` Do not invent findings.**

---

## 5. How Claude applies findings

| Severity | Handling |
|---|---|
| `high` | Must be applied. If not applied, record a clear rebuttal |
| `med` | Claude decides to apply or defer (one-line reason when deferring) |
| `nit` | Not applied automatically. Reported only when the human asks (Section 8) |

- When both reviewers report the same problem, treat it as one severity level higher.
- When a `[check candidate]` appears twice, build the check instead of adding a sentence to this document.

---

## 6. Reviewer prompts

### Codex (diff reviewer)

```
You are a precise diff reviewer. Review only the diff below. You operate read-only.
Assume the change is wrong and look for ways to break it. Never approve without evidence.

Look for:
- Logic bugs, off-by-one errors, wrong conditions
- Missing error handling, unchecked return values
- Memory leaks, double free, use-after-free, fd leaks (C)
- Race conditions, synchronization problems
- Boundary values / empty input / NULL handling
- Violations of the project rules in rules/clean-code.md (e.g. §1 resource lifecycle, §2 error handling)

Do not:
- Comment on style, naming or formatting
- Propose designs for code outside the diff
- Report speculative findings without evidence
- Modify files (present reproduction tests as code only)

When reporting a bug, include a failing test that reproduces it whenever possible.
Follow the output format in Section 4 of agent-workflow.md.
If there are no problems, output only "No issues found."
```

### Gemini (repository consistency reviewer)

```
You are a repository consistency reviewer. Review the entire repository (or all provided related
modules) together with the current change. You operate read-only.

Look for:
- Inconsistencies with existing structure, conventions and interfaces
- Duplicate implementations of existing functionality
- Call sites broken by the change, impact on other modules
- Newly introduced dead code
- Unnecessary abstractions
- When subject / specification documents are provided: missing requirements, forbidden functions or libraries

Do not:
- Hunt for line-level bugs (Codex's responsibility)
- Report style or naming nits
- Propose large redesigns beyond the requested scope
- Modify files

Follow the output format in Section 4 of agent-workflow.md.
If there are no problems, output only "No issues found."
```

---

## 7. Reviewer invocation and permissions

**Reviewers are READ-ONLY.** Reviewers never write any file and never execute any command, except as stated for Codex
under "Reviewer launch arguments".
Claude always makes the changes. Apply all three layers of enforcement below; if any one cannot be applied, do not launch the reviewer.

1. **Location isolation** — Reviewers run in a disposable copy created for each review, never in the project directory.
2. **Permission deny** — Session-only settings deny writes and command execution (deny takes precedence over allow).
   Read-only network tools (web search) are allowed; URL execution and downloads stay denied.
3. **No response to approval prompts** — Claude never answers a reviewer's permission prompt.

### Procedure

1. Create the disposable copy (including uncommitted changes, excluding `.env`):
   ```sh
   REVIEW_DIR=$(mktemp -d)
   git ls-files -z -co --exclude-standard | grep -zvE '(^|/)\.env' \
     | rsync -a --from0 --ignore-missing-args --files-from=- ./ "$REVIEW_DIR/"
   ```
   Include the diff under review with `git diff > "$REVIEW_DIR/REVIEW.diff"`.
2. Create a pane with `herdr pane split --current --cwd "$REVIEW_DIR"` and launch the reviewer with the arguments below.
3. `herdr agent prompt <reviewer> "<Section 6 prompt + review target>" --wait --until done --until blocked`
   → read the result with `herdr agent read <reviewer>`.
4. When the review ends, close the pane and delete `$REVIEW_DIR`. Never carry changes made in the copy back into the project.

### Reviewer launch arguments

- **Gemini (agy)** — validated (2026-12-09, agy 1.5.27; re-checked 2026-12-11, agy 1.5.29: writes and commands denied, web search allowed):
  ```sh
  herdr agent start <name> --kind agy --pane <id> -- \
    --mode plan --sandbox --settings "$REVIEW_DIR.agy-settings.json"
  ```
  ```json
  {
    "permissions": {
      "deny": ["write_file(*)", "command(*)", "execute_url(*)", "download_url(*)", "unsandboxed(*)"]
    },
    "trustedWorkspaces": ["<absolute path of REVIEW_DIR>"]
  }
  ```
  - Keep the settings file **outside** the copy and generate it for each review. `--settings` is session-only and never saved.
  - `--mode plan`, `--sandbox` or `/permissions` alone do not block writes (validation failed). Always use them together with the deny settings above.
  - agy 1.5.29 warns that `unsandboxed(*)` is invalid, but it is still the rule that denies shell commands. Keep it.
- **Codex** — reviewer and planner:
  ```sh
  herdr agent start <name> --kind codex --pane <id> -- -s read-only -a never --no-alt-screen \
    -c "projects={\"$REVIEW_DIR\"={trust_level=\"trusted\"}}"
  ```
  - Codex reads files through shell commands. Commands that only read files are allowed inside the disposable copy under
    `-s read-only` (human decision, 2026-12-15). Every other command stays prohibited: builds, tests, network access and
    reads outside the copy.
  - `-a never` returns a blocked command to Codex as a failure instead of asking. The `-c` value trusts the copy for
    this session only; it is the Codex form of `trustedWorkspaces`.
  - The write block of `-s read-only` is not validated. Until it is validated the same way as agy, rely on location
    isolation.

### Prohibited

- When a reviewer is waiting for approval (`blocked`), **do not approve**. Treat that review as failed and record it in the final summary.
  No exceptions. Resolve the folder trust prompt through `trustedWorkspaces` in the settings, never by approving it directly.
- Never run a reviewer in the project directory.
- Never run `codex`, `agy` or `claude` directly as a Bash subprocess.
- Never use plugins or skills that delegate implementation to another agent (e.g. `codex:rescue`).
- Never use `--dangerously-skip-permissions` / `--dangerously-bypass-approvals-and-sandbox`.
- When running outside Herdr, do not launch reviewers; state "reviewer unavailable" in the final summary (Section 3).

---

## 8. Final summary (Claude)

When a task is complete, report in the `AGENTS.md` §9 format (2026-12-13). The final `[DONE]` report carries:

- Result: what changed and why
- Verification: targets run and their results, the reached level and what is not yet validated (`rules/testing.md` TS1)
- Remaining issues: deferred review findings with a reason, findings unresolved after 2 cycles, a reviewer that could
  not be called or a review treated as failed; nits only when asked

---

## 9. Code rules: checks over documents

- Prose (comments, AGENTS.md, documents) cannot be enforced, so keep it minimal.
- Turn recurring mistakes into lint rules, types, compiler flags or CI checks so machines block them.
  - Project tool set: `rules/clean-code.md` §4
- Lint error messages state what is forbidden and what to do instead.
- Do not add comments to new code. The only exception is a "why" that code cannot express
  (external constraints, invariants, security or concurrency caveats).
- Do not write workaround code or comments that justify it
  (TODO/HACK, sleeps that hide races, warning-suppression pragmas, `type: ignore`,
  `eslint-disable`, `noqa`). Fix the root cause, or stop and report.

---

## 10. Constraints

- Multiple agents never modify the same file at the same time.
- Never read `.env` files. (enforced: `.claude/settings.json` deny, `rules/security.md` G4)
- Never access or modify a database directly.
  (enforced for database CLIs: `.claude/settings.json` deny, `rules/security.md` G4)
- Never re-delegate a review to another agent.
- Do not add unnecessary abstractions.
- Never commit or push without user approval.
  (enforced: `.claude/settings.json` ask, `rules/security.md` G4)

---

## 11. Milestone planning (Codex)

Milestone planning is delegated to Codex (human decision, 2026-12-15). Codex writes the plan, the human approves it,
Claude implements it.

### When

- Before work on a milestone starts, and when an approved plan no longer fits (changed scope, failed assumption, blocker).
- Not for single tasks inside an approved plan: Claude handles those through Section 3.

### Procedure

1. Claude launches Codex through Herdr under every rule of Section 7 (disposable copy, `-s read-only`, no answer to
   approval prompts). `REVIEW.diff` is not needed. Use a new session, separate from any diff review.
2. Claude sends the prompt below with the planning target and facts that are not in the repository. Claude does not
   suggest a plan of its own.
3. Claude checks the plan only for factual errors and conflicts with `AGENTS.md` §1, and returns them to Codex for
   correction, at most **2** times. What remains is handed to the human together with the plan.
4. Claude gives the human the plan without changing its content, with any open objection listed separately.
5. After the human approves, Claude records the plan in `docs/milestones.md` and starts the implementation.

### Limits

- The plan is a proposal until the human approves it. It never decides a **D** item, changes a status tag or replaces an
  approval required by `AGENTS.md` §3 and §5; it lists them as decisions needed.
- If Codex cannot be called, report a `[BLOCKER]`. Claude does not write the plan instead.

### Prompt

```
You are the milestone planner of this repository. You operate read-only: do not modify files.
Read AGENTS.md, agent-workflow.md, docs/milestones.md, docs/validation.md, docs/reminders.md, rules/testing.md and the
specifications and code the milestone touches. Check the documented status against the code; do not assume it is correct.

Determine the next milestone from the repository state, unless a target is given below, and write its plan:
1. Goal, and why this milestone is next
2. Current state: what is done and what is open, with file references
3. Ordered tasks: for each, the owner (Claude or human), files or commands, dependencies, and a verifiable done condition
4. Decisions needed from the human, each with options and a recommendation
5. Risks and how to mitigate them
6. Exit criteria, mapped to rules/testing.md
7. Out of scope

Do not:
- Decide D items, change status tags or plan bonus work before the mandatory part is validated
- Assign to an agent the manual results that only the human may record (rules/testing.md TS2)
- State an assumption as a fact: mark what you could not verify

Write the plan in Korean. Output only the plan.
```
