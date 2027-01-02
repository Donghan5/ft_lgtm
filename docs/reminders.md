# Reminders

Conditions attached to validated results. Check this list before changing anything it names.

## A9: execution time limit (validated 2026-12-11)

Evidence: [`poc/wasmtime-go.md`](poc/wasmtime-go.md) §3.1. Decision: [`application.md` §11](specifications/application.md#11-open-questions).

The PoC code was removed on 2027-01-02. Its A9 tests and guest programs are at commit `3121322`
(`git show 3121322:poc/wasmtime-go/a9_child_test.go`, `guests/`). They test the sandbox of the PoC, not
`backend/internal/wasm`: a re-test runs the guest programs against the product.

Re-test A9 when any of these changes:

| Change | Why |
|---|---|
| Import allowlist (`rules/security.md` I1) | Epoch interruption does not stop a guest blocked in a host call. The result covers only the 14 imports allowed today; `poll_oneoff` stays denied for this reason |
| Output cap mechanism (A8, the `fd_write` replacement) | Writing to a full pipe blocks and is not interrupted |
| stdin setting | stdin is not inherited, so reads return EOF at once. A real stdin could block |

Checked in the cluster:

- [x] A9 inside the backend container (K1 security context): the `limit: time (5 s)` step of `make check` passes
  against the deployed backend pod on a fresh VM (2026-12-14). It covers the busy-loop guest only; the blocking
  host-call cases above were tested in the PoC only.
