# Reminders

Conditions attached to validated results. Check this list before changing anything it names.

## A9: execution time limit (validated 2026-12-11)

Evidence: `poc/wasmtime-go/RESULTS.md` §3.1. Decision: [`application.md` §11](specifications/application.md#11-open-questions).

Re-run the A9 tests when any of these changes:

| Change | Why |
|---|---|
| Import allowlist (`rules/security.md` I1) | Epoch interruption does not stop a guest blocked in a host call. The result covers only the 14 imports allowed today; `poll_oneoff` stays denied for this reason |
| Output cap mechanism (A8, the `fd_write` replacement) | Writing to a full pipe blocks and is not interrupted |
| stdin setting | stdin is not inherited, so reads return EOF at once. A real stdin could block |

Not validated yet:

- [ ] A9 inside the backend container (K1 security context). Check during backend implementation.
