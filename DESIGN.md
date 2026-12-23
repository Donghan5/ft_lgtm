# DESIGN.md

Frontend design constraints for the ft_lgtm playground. This is a developer tool, not a marketing site: every element
must help a user write, run and share code. Stack (React + TypeScript, Vite, CodeMirror 6, CSS Modules + CSS custom
properties, no UI component library) is recorded in `docs/specifications/application.md` §1.1.

Rule levels: **MUST** / **SHOULD** / **MAY**. Enforcement: §11.

## 1. Anti-patterns (AI-generated look) — MUST NOT

| Pattern | Instead |
|---|---|
| Gradients, glows or shadows other than the `--gradient-*` and `--shadow-*` tokens (§3); gradient text | The tokens of §3 |
| Glassmorphism (`backdrop-filter`), background images | Solid layered panels |
| Every block wrapped in a rounded, shadowed card; nested cards | Panels only where the layout defines them (§2) |
| Decorative icons next to every label | Icons only for the product mark, Run, the initial help and the result status |
| Emoji in UI text; "New", "Beta", "✨" or other decorative badges | Plain text |
| Uppercase labels with wide letter-spacing | Sentence case |
| Pulsing, bouncing or looping animations other than the loading spinner | §9 |
| Hero sections, marketing copy ("Unleash", "Seamlessly", "Blazing fast") | Functional labels ("Run", "Copy CID") |
| Fake progress (staged "Compiling… Running…" without backend data, progress bars) | Elapsed time (§5) |
| Ad-hoc values: raw hex colors, arbitrary px sizes, extra font weights | Tokens (§3) |

## 2. Layout

- MUST: header, two panels (editor left, result right) and a one-line footer, at most 1360 px wide.
- MUST: at 1000 px viewport width and below, stack the result panel under the editor. Minimum supported width: 360 px.
- MUST: panels separated by a uniform gap (`--space-4`), radius `--radius-lg`; blocks inside a panel use `--radius-md`.
- Header: product mark and name, one line that says what the service does, links to the four Grafana dashboards.
- Editor panel, top to bottom: file name, language selector, example selector and Reset; description of the chosen example;
  editor; sandbox limits, publication notice (§7) and Run button.
- MUST: the result panel is one area without tabs; it shows only the state that applies (§6).
- Information density over whitespace: compact controls (`--size-control`), no decorative padding.

## 3. Design tokens

All colors, spacing, radii, sizes and font values MUST come from these CSS custom properties, defined once in a global
`tokens.css`, the only file with raw colors, gradients and shadows. Component styles live in CSS Modules and reference tokens with `var()`. Single dark theme; a light theme
is out of scope, but nothing may hard-code values that prevent adding one.
`color-scheme: dark` makes the browser draw scrollbars and native controls dark too.

The look is that of the team's earlier wasm-playground (human decision 2026-12-23, agreed within the team, gradients
included): near-black blue panels, a violet accent and a green second tone. Colors that missed 4.5:1 there are adjusted:
the Run gradient is darker, comments and line numbers are lighter.

### Color

Contrast ratios are WCAG 2.x, computed against each background.

| Token | Value | Use | vs base `#0b0e14` | vs panel `#131722` | vs inset `#0f131c` |
|---|---|---|---:|---:|---:|
| `--color-bg-base` | `#0b0e14` | Page | — | — | — |
| `--color-bg-panel` | `#131722` | Panels, header links | — | — | — |
| `--color-bg-inset` | `#0f131c` | Editor, controls, block headers | — | — | — |
| `--color-bg-output` | `#090c12` | Output text | — | — | — |
| `--color-border` | `#232838` | Panel and control borders (decorative) | 1.32 | 1.22 | 1.27 |
| `--color-text` | `#e6e9f0` | Primary text, code, output | 15.89 | 14.73 | 15.29 |
| `--color-text-secondary` | `#8992a8` | Labels, metadata, hints | 6.20 | 5.74 | 5.96 |
| `--color-text-muted` | `#7d88a3` | Comments, line numbers | 5.45 | 5.05 | 5.24 |
| `--color-accent` | `#7c5cff` | Hover borders, spinner of the running state | 4.44 | 4.12 | 4.28 |
| `--color-link` | `#a996ff` | Links, focus outline, caret, active line number, compiler notes | 7.81 | 7.24 | 7.51 |
| `--color-on-accent` | `#ffffff` | Text on the Run button and the product mark | 19.32 | 17.90 | 18.58 |
| `--color-on-status` | `#0b0e14` | Icon on a status color | — | — | — |
| `--color-success` | `#33d6a6` | Success status | 10.40 | 9.64 | 10.01 |
| `--color-error` | `#ff5c7c` | Failure status, diagnostics | 6.51 | 6.03 | 6.26 |
| `--color-error-text` | `#ffc2cf` | stderr | 12.76 | 11.82 | 12.27 |
| `--color-warning` | `#ffb454` | Sharing warnings, compiler warnings | 10.95 | 10.15 | 10.54 |
| `--color-syntax-keyword` | `#c792ea` | Editor: keywords, modifiers, preprocessor directives | 8.03 | 7.44 | 7.72 |
| `--color-syntax-type` | `#ffcb6b` | Editor: type names | 12.88 | 11.94 | 12.39 |
| `--color-syntax-string` | `#c3e88d` | Editor: strings and characters | 14.03 | 13.00 | 13.49 |
| `--color-syntax-number` | `#f78c6c` | Editor: numbers and booleans | 8.21 | 7.60 | 7.89 |
| `--color-syntax-function` | `#82aaff` | Editor: functions and macros | 8.41 | 7.79 | 8.09 |
| `--color-language-c` | `#659ad2` | Language dot (decorative) | — | — | — |
| `--color-language-rust` | `#f74c00` | Language dot (decorative) | — | — | — |
| `--color-language-go` | `#00add8` | Language dot (decorative) | — | — | — |
| `--color-language-assemblyscript` | `#3178c6` | Language dot (decorative) | — | — | — |

- MUST: text meets 4.5:1. Therefore `--color-accent` is never a text color; links use `--color-link`.
- MUST: the accent is used only for the Run button, focus indication, links, hover borders, the running state, the initial help and the
  product mark.
- MUST: white text sits only on the `--gradient-run*` and `--gradient-brand` tokens; every stop of `--gradient-run*` meets 4.5:1.
- MUST: status colors are used only for status. Status is never conveyed by color alone: always an icon and text
  (✓ / ✕ / ⚠ as SVG icons, plus a label).
- MUST: `--color-syntax-*` colors are used only for syntax highlighting inside the editor, never for UI elements,
  status or links. Comments use `--color-text-muted` in italics. Syntax text sits on
  `--color-bg-inset`.
- MUST: borders are decorative only; no control relies on the border alone to be identifiable.
- Changing a color value MUST update the contrast table.

### Spacing, size, radius, type

| Token | Value |
|---|---|
| `--space-1` … `--space-6` | 4, 8, 12, 16, 20, 30 px |
| `--size-control` | 32 px (buttons, selects) |
| `--size-run` / `--size-run-width` | 42 / 148 px (Run button) |
| `--size-brand` / `--size-badge` / `--size-hero` / `--size-dot` | 44 / 26 / 54 / 9 px (product mark, status icon, initial help icon, language dot) |
| `--size-panel` / `--size-output` | 560 / 340 px (minimum panel height, maximum height of an output block) |
| `--size-page` / `--size-readable` | 1360 / 430 px (page width, initial help width) |
| `--size-icon` | 16 px (status icons, spinner) |
| `--radius-xs` … `--radius-lg`, `--radius-pill` | 4, 8, 11, 14, 999 px |
| `--border-width` / `--focus-width` | 1 / 2 px (borders; focus outline and spinner stroke) |
| `--duration` | 150 ms (state transitions, §9) |
| `--font-ui` | system sans-serif stack |
| `--font-mono` | system monospace stack |
| `--text-sm` / `--text-md` / `--text-lg` / `--text-xl` / `--text-brand` | 12 / 14 / 16 / 20 / 26 px |
| `--weight-regular` / `--weight-medium` / `--weight-bold` | 400 / 600 / 700 |

- MUST: code, output, diagnostics and CIDs use `--font-mono`; everything else `--font-ui`.
- MUST NOT: load fonts from external CDNs (no cloud services; evaluation network not guaranteed). Self-host if a font is
  ever added, with approval.

## 4. Editor (CodeMirror 6)

- MUST: editor theme built from the tokens above (no bundled third-party theme).
- MUST: the pre-loaded example demonstrates the language (subject V.1.1): structs, function pointers, sorting, strings and
  heap memory, printing `hello, world` first (human decision 2026-12-15).
- MUST: an example selector offers programs that succeed, fail and are stopped by the sandbox, including runs near and
  beyond the time and memory limits, and exactly at and one byte over the output limit (human decision 2026-12-15).
  Choosing one replaces the editor content as one undoable edit, so a single undo restores the previous code; it never
  starts a run. The selector shows "Choose an example" once the code is edited.
- MUST: each example opens with one comment line saying what it shows, which the page shows as its description, and has an expected result in
  `frontend/src/examples/examples.json`, which `make check` verifies.
- MUST: Reset restores the example chosen last in that language as one undoable edit; it is disabled while the code is unchanged.
- MUST: keyboard users can leave the editor: `Esc` then `Tab` moves focus out; state this in the editor's accessible
  description.
- Mandatory phase: compiler diagnostics shown in the result panel (§6). SHOULD (after mandatory validation): per-line
  diagnostic markers in the editor.

## 5. Execution controls

- MUST: Run is the only primary (accent) button on the page.
- MUST: `Ctrl/Cmd + Enter` runs; the shortcut is shown in the button's tooltip.
- MUST: while a request is in flight, Run is disabled and shows a spinner; duplicate requests are impossible.
- MUST: the result panel shows "Running…" with elapsed seconds. No stage indicators, no progress bar.
- MUST: no Cancel control (there is no cancellation API; aborting client-side would misreport).
- MUST: the editor stays editable during a run; if the source changed after the run started, the result shows
  "edited since run".
- MUST: the client request timeout exceeds the HTTP request timeout (`application.md` §6.1); on expiry show a failure state.
- Language selector: always present in the editor panel. Each language keeps its own edited source while the page is open.
  Every language is highlighted with the same `--color-syntax-*` tokens; AssemblyScript uses the TypeScript grammar
  (2026-12-17).

## 6. Result panel

| Outcome (`application.md` §3.2) | Status line | Body | Sharing area |
|---|---|---|---|
| Success | ✓ Success · elapsed time | Output | IPFS link + short URL |
| Partial — IPFS upload failed | ✓ Success | Output | ⚠ Sharing unavailable: IPFS upload failed |
| Partial — short URL unavailable | ✓ Success | Output | IPFS link + ⚠ Short URL unavailable |
| Compilation error | ✕ Compilation error | Compiler diagnostics, verbatim | — |
| Runtime / resource limit | ✕ Specific kind: time limit (5 s), memory limit (10 MB), output limit (10 kB), runtime error (exit code N) | Error details and the output written before the failure | — |
| Service busy / invalid request / internal error | ✕ Specific kind | What the user can do (e.g. try again) | — |

- The status line is a banner: icon, label, elapsed time. Output blocks show their size and a copy button; diagnostics are colored by line.
- MUST: user output and diagnostics are rendered as plain text only: no HTML interpretation
  (`dangerouslySetInnerHTML` forbidden), no ANSI escape interpretation. They are untrusted input.
- MUST: stdout and stderr are shown as separately labelled blocks; empty blocks are hidden.
- MUST: when output hit the 10 kB cap, show "Output truncated at 10 kB".
- MUST: output preserves whitespace and scrolls inside the panel; the page itself does not grow.
- Exact wording is refined during implementation; the information in this table is mandatory.

## 7. Sharing

- MUST: primary link `ipfs.lgtm.local/ipfs/<CID>`, opened in a new tab, on its own "Local gateway" row that shows the
  address (CID middle-truncated) (human decision 2026-12-15).
- MUST: the CID is shown middle-truncated with the full value in a tooltip, plus a copy button with transient
  "Copied" feedback.
- MUST: secondary public gateway link `ipfs.orbitor.dev/ipfs/<CID>`, shown as its address on a "Public gateway" row (the public gateway of `infrastructure.md` §6; `ipfs.io`
  cannot reach the node from the school network, 2026-12-10) with a note that public propagation may take time
  (human decision 2026-12-14).
- MUST: near the Run button, one line states that running publishes the code and its output publicly and permanently on
  IPFS (`rules/security.md` S7).
- Short URL (bonus): same row pattern (value as a link + copy), below the CID rows; it never replaces the CID
  or the gateway links ([`application.md`](docs/specifications/application.md) §9.1, human decision 2026-12-15).

## 8. Accessibility

- MUST: every action is keyboard reachable in a logical order; focus is always visible (accent outline).
- MUST: the result status is announced through an `aria-live="polite"` region.
- MUST: icon-only buttons have accessible labels.
- MUST: respect `prefers-reduced-motion` (§9).

## 9. Motion

- Allowed: the loading spinner; state transitions (color, opacity) ≤ 150 ms.
- MUST NOT: any other animation. With `prefers-reduced-motion: reduce`, transitions are removed and the spinner is
  replaced by static text.

## 10. Out of scope

Profiling UI (the profile is shown in Grafana), light theme, Cancel control, multi-file editing, user accounts.
Adding any of these requires approval (`AGENTS.md` §5).

## 11. Enforcement

Configured in `frontend/` and run by `make lint` (2026-12-14), except where marked.

| Rule | Mechanism | Status |
|---|---|---|
| Tokens only (no raw colors / px for color, spacing, radius, font) | stylelint (`frontend/stylelint.config.js`): `color-no-hex`, `color-named`, `unit-allowed-list` without `px` outside `tokens.css`, token-only value lists per property. Breakpoints use `em` (`62.5em` = 1000 px at the 16 px browser default) | Configured |
| No gradients or shadows outside the tokens, no `backdrop-filter`, uppercase + letter-spacing | stylelint: `function-disallowed-list`, `property-disallowed-list`, value lists for `background` and `box-shadow` | Configured |
| No `dangerouslySetInnerHTML` | ESLint core `no-restricted-syntax` on `JSXAttribute[name.name='dangerouslySetInnerHTML']` (no `eslint-plugin-react`) | Configured |
| No emoji in UI strings | ESLint `no-restricted-syntax` on string literals and JSX text with an emoji regex | Configured |
| CSS Module class typos | Generated `.d.ts` for CSS Modules, checked by `tsc` — check candidate; generator not approved, add only on recurrence | Check candidate |
| Contrast table stays correct | `scripts/contrast-table.mjs` recomputes every ratio of the §3 color table from `tokens.css` and fails on a differing value or ratio | Configured |
