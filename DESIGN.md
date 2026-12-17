# DESIGN.md

Frontend design constraints for the ft_lgtm playground. This is a developer tool, not a marketing site: every element
must help a user write, run and share code. Stack (React + TypeScript, Vite, CodeMirror 6, CSS Modules + CSS custom
properties, no UI component library) is recorded in `docs/specifications/application.md` §1.1.

Rule levels: **MUST** / **SHOULD** / **MAY**. Enforcement: §11.

## 1. Anti-patterns (AI-generated look) — MUST NOT

| Pattern | Instead |
|---|---|
| Gradients (backgrounds, buttons, text), glows, neon shadows | Flat token colors |
| Glassmorphism (`backdrop-filter`), decorative blobs, background images | Solid layered panels |
| Every block wrapped in a rounded, shadowed card; nested cards | Panels only where the layout defines them (§2) |
| Icons inside colored circles/tiles, decorative icons next to every label | Icons only on icon buttons and status lines |
| Emoji in UI text; "New", "Beta", "✨" or other decorative badges | Plain text |
| Uppercase labels with wide letter-spacing | Sentence case |
| Pulsing, bouncing or looping animations other than the loading spinner | §9 |
| Hero sections, taglines, marketing copy ("Unleash", "Seamlessly", "Blazing fast") | Functional labels ("Run", "Copy CID") |
| Fake progress (staged "Compiling… Running…" without backend data, progress bars) | Elapsed time (§5) |
| Ad-hoc values: raw hex colors, arbitrary px sizes, extra font weights | Tokens (§3) |

## 2. Layout

- MUST: top toolbar (fixed height) + two panels: editor (left) and result (right).
- MUST: below 900 px viewport width, stack the result panel under the editor. Minimum supported width: 360 px.
- MUST: panels separated by a uniform gap (`--space-2`) with one radius (`--radius`); no other containers.
- Toolbar, left to right: product name (text, no logo graphic), language selector, example selector,
  publication notice (§7), Run button.
- MUST: the result panel is one area without tabs; it shows only the state that applies (§6).
- Information density over whitespace: compact controls (`--size-control`), no decorative padding.

## 3. Design tokens

All colors, spacing, radii, sizes and font values MUST come from these CSS custom properties, defined once in a global
`tokens.css`. Component styles live in CSS Modules and reference tokens with `var()`. Single dark theme; a light theme
is out of scope, but nothing may hard-code values that prevent adding one.
`color-scheme: dark` makes the browser draw scrollbars and native controls dark too.

The visual tone is inspired by LeetCode's dark editor (layered dark grays, compact toolbar, orange accent); its logo,
exact colors and brand assets MUST NOT be reproduced.

### Color

Contrast ratios are WCAG 2.x, computed against each background.

| Token | Value | Use | vs base `#1a1a1a` | vs panel `#262626` | vs elevated `#333333` |
|---|---|---|---:|---:|---:|
| `--color-bg-base` | `#1a1a1a` | App background, gaps | — | — | — |
| `--color-bg-panel` | `#262626` | Editor and result panels, toolbar | — | — | — |
| `--color-bg-elevated` | `#333333` | Hover, select menus, tooltips | — | — | — |
| `--color-border` | `#404040` | Panel and control borders (decorative) | 1.68 | 1.46 | 1.22 |
| `--color-text` | `#ebebeb` | Primary text, code, output | 14.60 | 12.69 | 10.60 |
| `--color-text-secondary` | `#a6a6a6` | Labels, metadata | 7.15 | 6.22 | 5.19 |
| `--color-text-muted` | `#8c8c8c` | Placeholders, hints | 5.18 | 4.50 | **3.76** |
| `--color-accent` | `#f0883e` | Run button background, focus ring, links | 6.88 | 5.98 | 4.99 |
| `--color-accent-hover` | `#f5a05f` | Run button hover | — | — | — |
| `--color-on-accent` | `#1a1a1a` | Text on accent (6.88 on accent, 8.35 on hover) | — | — | — |
| `--color-success` | `#4cc274` | Success status | 7.69 | 6.68 | 5.58 |
| `--color-error` | `#f47067` | Failure status | 6.10 | 5.30 | **4.43** |
| `--color-warning` | `#e2c044` | Partial success / sharing warnings | 9.83 | 8.54 | 7.13 |
| `--color-syntax-keyword` | `#c586c0` | Editor: keywords, modifiers, preprocessor directives | 6.25 | 5.44 | 4.54 |
| `--color-syntax-type` | `#82aaff` | Editor: type names | 7.58 | 6.59 | 5.50 |
| `--color-syntax-string` | `#e8a5d0` | Editor: strings and characters | 8.89 | 7.73 | 6.45 |
| `--color-syntax-number` | `#9cdcfe` | Editor: numbers and booleans | 11.67 | 10.15 | 8.47 |

- MUST: text meets 4.5:1. Therefore `--color-text-muted` and `--color-error` text MUST NOT be placed on `--color-bg-elevated`.
- MUST: the accent is used only for the Run button, focus indication and links. One accent; no second brand color.
- MUST: status colors are used only for status. Status is never conveyed by color alone: always an icon and text
  (✓ / ✕ / ⚠ as SVG icons, plus a label).
- MUST: `--color-syntax-*` colors are used only for syntax highlighting inside the editor, never for UI elements,
  status or links. Comments use `--color-text-secondary` in italics. Syntax text sits on the panel and, when selected,
  on `--color-bg-elevated`, so each syntax color meets 4.5:1 on both (approved 2026-12-14).
- MUST: borders are decorative only; no control relies on the border alone to be identifiable.
- Changing a color value MUST update the contrast table.

### Spacing, size, radius, type

| Token | Value |
|---|---|
| `--space-1` … `--space-4` | 4, 8, 12, 16 px |
| `--size-control` | 32 px (buttons, selects) |
| `--size-toolbar` | 44 px |
| `--size-icon` | 16 px (status icons, spinner) |
| `--size-min-width` | 360 px (minimum supported width, §2) |
| `--radius` | 6 px (single radius for panels and controls) |
| `--border-width` / `--focus-width` | 1 / 2 px (borders; focus outline and spinner stroke) |
| `--duration` | 150 ms (state transitions, §9) |
| `--font-ui` | system sans-serif stack |
| `--font-mono` | system monospace stack |
| `--text-sm` / `--text-md` / `--text-lg` | 12 / 14 / 16 px |
| `--weight-regular` / `--weight-medium` | 400 / 500 |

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
- MUST: each example opens with one comment line saying what it shows, and has an expected result in
  `frontend/src/examples/examples.json`, which `make check` verifies.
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
- Language selector: always present in the toolbar. Each language keeps its own edited source while the page is open.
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

Profiling UI (profiling is **P** / **V**), light theme, Cancel control, multi-file editing, user accounts.
Adding any of these requires approval (`AGENTS.md` §5).

## 11. Enforcement

Configured in `frontend/` and run by `make lint` (2026-12-14), except where marked.

| Rule | Mechanism | Status |
|---|---|---|
| Tokens only (no raw colors / px for color, spacing, radius, font) | stylelint (`frontend/stylelint.config.js`): `color-no-hex`, `color-named`, `unit-allowed-list` without `px` outside `tokens.css`, token-only value lists per property. Breakpoints use `em` (`56.25em` = 900 px at the 16 px browser default) | Configured |
| No gradients, `backdrop-filter`, decorative shadows, uppercase + letter-spacing | stylelint: `function-disallowed-list`, `property-disallowed-list` | Configured |
| No `dangerouslySetInnerHTML` | ESLint core `no-restricted-syntax` on `JSXAttribute[name.name='dangerouslySetInnerHTML']` (no `eslint-plugin-react`) | Configured |
| No emoji in UI strings | ESLint `no-restricted-syntax` on string literals and JSX text with an emoji regex | Configured |
| CSS Module class typos | Generated `.d.ts` for CSS Modules, checked by `tsc` — check candidate; generator not approved, add only on recurrence | Check candidate |
| Contrast table stays correct | `scripts/contrast-table.mjs` recomputes every ratio of the §3 color table from `tokens.css` and fails on a differing value or ratio | Configured |
