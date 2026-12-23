# Performance Profiling PoC (MS13, 2026-12-22, agent run)

Question: can the Wasmtime guest profiler give CPU time, memory, allocations and hot functions of every run inside the
unchanged sandbox, without an added import? The PoC code was removed after the implementation (TS22); it is at commit
`25f4098` under `poc/profiling/`. Its parts live on in `backend/internal/wasm/profiler.*`, `backend/toolchains/` and
`backend/cmd/server/profiling_integration_test.go`. Product design: [`observability.md` §7](../specifications/observability.md#7-profiling),
[`application.md` §10](../specifications/application.md#10-profiling-lifecycle-bonus).

Versions: `wasmtime-go` v51.0.0 with the patched 51.0.1 library, wasi-sdk 34, Go 1.27.5. School computer (i7-12700), not the
VM. First two rounds outside the backend image; third round in the test stage of `backend/Dockerfile` (UID 10050, 4 CPUs,
6 GiB, read-only root, no capability, no network, 8 MB stacks), where its unit and integration tests were not run.

| Gate | Observation in the backend image | Verdict (human, 2026-12-22) |
|---|---|---|
| PF1 | The Go binding has no guest profiler; the C API works through cgo, for the four languages. It needs the engine, module and store pointers, which the binding keeps private | pass |
| PF2 | `cpu_heavy`: C `__original_main` 52 %, `mix` 48 %; Rust `spin_hot`, Go `main.spinHot`, AssemblyScript `~start` 100 % (its function is inlined). Runs under 10 ms: 0 samples, no ranking | pass |
| PF3 | 7 of 7 runs sent through the Collector to Tempo read back equal through Grafana. A decimal CPU time is found with `> 200.0` but not `> 200`, hence whole microseconds | pass |
| PF4 | 46 of 46 modules without an added import. Known C guest: 5 allocations, 2,107,000 bytes, as expected; loops of 1,000,000 count 1,000,001 (Rust) and 1,000,002 (AssemblyScript). Initial and peak memory correct in all four | pass |
| PF5 | 46 of 46 programs with the same ending, exit code and output (`time_near_limit` prints the time: ending and exit code only). Overhead below | pass |
| PF6 | Product test | not part of the PoC |

Median of 20 alternating pairs, pinned to one core each:

| Program | Whole child, off → on | Guest, off → on |
|---|---|---|
| `cpu_heavy` C / Rust / Go / AssemblyScript | -0.5 % / +0.1 % / -1.0 % / +0.3 % | -0.6 % / -0.2 % / -3.0 % / +0.2 % |
| `memory_heavy.c` | 393 → 395 ms (+0.6 %) | 386 → 390 ms (+0.9 %) |
| `memory_two_mb.go` | 202 → 202 ms (+0.3 %) | 0.99 → 0.98 ms |
| `language_tour` C / Rust / Go / AssemblyScript | +2.8 % / +2.2 % / +0.6 % / +1.3 % (at most +1.2 ms) | within 0.03 ms |
| Only allocations (outside the 10 %): C / Rust / AssemblyScript | +14.9 % (+8.2 ms) / +8.7 % (+3.2 ms) / +1.3 % | +16.2 % / +11.5 % / +1.1 % |

## Findings that shaped the implementation

- **Time limit.** The callback replaces the epoch trap and ends the guest with an error, so the outcome comes from the
  callback's own flag. 36 endless runs, 12 at once on 4 CPUs: at most 5.08 s with the profiler, 6.90 s without.
- **Parsing outside the child.** Parsing the profile in the child crashed it against `RLIMIT_DATA`; the child returns the
  raw profile only.
- **Hostile stacks.** `branching_recursion` gives every sample a new 5000-frame stack: without a bound, 1 ms sampling
  crashed the child and 10 ms reached 235 of 256 MB. Sampling stops after 32 MB of growth and the guest goes on. In the
  image: 162 samples, 1.9 MB of raw profile, 36 ms to parse.
- **Child memory.** At most 182 MB with 8 MB stacks. With 16 MB stacks a Go guest reached 233 MB.
- **Interval.** 10 ms; programs under 10 ms usually have no sample, only CPU time and memory.
- **Names.** Go needs its names kept (no `-s`): +46 KB per module. Rust names carry a crate hash. `-O2` inlines small
  functions into their caller, so those do not appear.
- **Memory size.** The store limiter of the C API reports nothing. Linear memory never shrinks, so the final size is the
  peak; allocations inside it are not visible, hence the counters.

## Allocation counting

Counters linked into the guest, read by the host after the run. Loops that do nothing but allocate, median of 9, outside
the image:

| Language | How | Guest time | Counted |
|---|---|---|---|
| C, 3,000,000 allocations | `wasm-ld --wrap` and one object file | 49 → 57 ms (+15 %) | 3,000,000 |
| Rust, 1,000,000 | The same object file through `-Clink-arg` | 25 → 30 ms (+21 %) | 1,000,002 |
| AssemblyScript, 1,000,000 | Copy of its runtime with two counters | 73 → 68 ms (noise) | 1,000,002 |
| Go, 1,000,000 | Counters in `mallocgc`; needs `GOEXPERIMENT=nosizespecializedmalloc`, else 52 counted | 61 → 87 ms (+42 %) | 1,000,058 |

- Go was left out of the product for that cost (`rules/testing.md` §6.2 PF4).
- Also tracking the bytes in use cost +58 % in C and +55 % in Rust; not used.
- `calloc` is not counted twice, and a `malloc` inside libc is counted. Allocations that `-O2` proves useless do not happen
  and are not counted. A program with its own `malloc` links and runs as before; its allocations are not counted.
- A guest can forge the counters, for its own run only.
- Codex recommended these counters; Gemini recommended the linear memory only, because counters can be forged, cost time
  and need one patch per language. The human chose both figures (`docs/milestones.md` §6.1 D9).
