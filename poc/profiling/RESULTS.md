# MS13 PoC results: Wasmtime guest profiler

2026-12-22, agent run on a school computer (not in the VM or the backend image): Fedora 44, i7-12700, Go 1.27.5,
`wasmtime-go` v51.0.0 with the patched 51.0.1 library, wasi-sdk 34. Scope approved by the human on 2026-12-22: C guests,
no product change, no Pyroscope. Verdicts are proposals; the human records them.

The program repeats the product's sandbox settings (Winch, 10 MB guest memory, 10 kB output, 5 s, 10 ms epoch tick,
`RLIMIT_DATA` 256 MB) and adds the profiler on request. Reproduce: `build.sh <wasi-sdk directory>`, then
`measure.py outcomes` and `measure.py overhead`, with `ulimit -s 8192`.

| Question | Answer |
|---|---|
| Function names under Winch | Yes. `cpu_heavy`: `mix` and `__original_main` (`main`) about half each; `memory_heavy`: `fill`. `-O2` inlines small functions into their caller, so those do not appear |
| 5 s limit kept | Yes. Infinite loop: 5000-5001 ms with and without the profiler; 24 at once on 6 CPUs: at most 5013 ms (off: 5012 ms) |
| Overhead at most 10 % | Yes for the programs over 100 ms: within -0.4 % and +0.4 % at 10 ms, within +1.8 % at 1 ms (median of 20). `language_tour` runs 0.2 ms and gains under 0.2 ms: 20-70 % of the guest run, 0.02 ms of the 6 ms of the whole child process |
| Same outcomes | 22 of 22 programs (every C example that compiles, and four guests of this PoC): same ending, exit code and output |

| Gate | Proposal |
|---|---|
| PF1 | Pass, through cgo: the Go binding has no guest profiler. Needs the store, engine and module pointers, which the binding keeps private (read by reflection here; the product would need an accessor in the installed copy) |
| PF2 | Names pass; no conversion to pprof and no flame graph were made |
| PF3 | Not tried (Pyroscope excluded) |
| PF4 | Pass: the memory size is read at every sample and at the end, without an added import. The store limiter of the C API reports nothing, so growth between two samples is seen only at the next one; the final size is the peak, because linear memory never shrinks. Allocations inside the memory are not visible |
| PF5 | Pass for the programs over 100 ms. Decide whether the typical fixture is judged on the guest run (fails) or on the whole child process (passes) |
| PF6 | Not tried: it is a product test. The callback replaces the epoch trap, so the time limit moves into profiler code while profiling |

## Findings that shape an implementation

- **Time limit.** The callback ends the guest with an error instead of the `Interrupt` trap; the outcome must come from
  the callback's own flag.
- **Parsing outside the child.** Parsing the profile in the child crashed it (Go's garbage collector threads against
  `RLIMIT_DATA`). The child must only return the raw profile.
- **Hostile guests.** `branching_recursion` gives every sample a new 5000-frame stack. Without a bound, sampling at 1 ms
  crashed the child, and at 10 ms the data segment reached 235 of 256 MB. Sampling now stops after 32 MB of growth and the
  guest goes on: 36 of 36 runs, 12 at once, ended normally. Threads count towards the 32 MB, so a Go guest can stop early.
- **Memory margin.** The data segment includes thread stacks. With 8 MB stacks a Go guest reached 159 MB without and
  179 MB with the profiler. With this computer's default of 16 MB, runs at 1 ms crashed twice (a Go guest and
  `time_near_limit`). The product must be measured in the backend image. Keep 10 ms.
- **Short programs.** Under 10 ms there is usually no sample; only the CPU time and the final memory size are left.
- **Go guests.** The product links with `-s -w`, which leaves `<wasm function 1670>`; with `-w` alone the names appear
  (`main.spin`) and the module grows by 2 %. Rust and AssemblyScript were not tried.
- **Profile size.** Up to 7.5 MB before the bound, 1.8 MB with it; names come from the guest, so a consumer must limit
  their number and length.

## Allocation counting (2026-12-22, second experiment)

Question: can the trace show real allocations, not only the linear memory size? Codex and Gemini were asked separately.
Codex recommended counters linked into the guest; Gemini recommended more figures about the linear memory only, because
the counters can be forged, cost time and need one patch per language. The experiment (`alloc/`) counts allocations
(C and Rust: successful ones; AssemblyScript and Go: every request) and requested bytes inside the guest; the host reads them after the run. No import is added.

| Language | How | A loop of 1,000,000 allocations (C: 3,000,000) | Counted |
|---|---|---|---|
| C | `wasm-ld --wrap=malloc` and the other allocation functions, plus one object file | 49 → 57 ms (+15 %) | 3,000,000 |
| Rust | the same object file through `-Clink-arg` | 25 → 30 ms (+21 %) | 1,000,002 |
| AssemblyScript | copy of its runtime with two counters, `--runtime` | 73 → 68 ms (noise) | 1,000,002 |
| Go | two counters in `mallocgc`; needs `GOEXPERIMENT=nosizespecializedmalloc`, otherwise most allocations are missed (52 counted) | 61 → 87 ms (+42 %, nearly all from the experiment setting) | 1,000,058 |

- `known.c`: `malloc` 1000, `calloc` 1000, `realloc` to 5000, `malloc` 100000: 4 counted, no double count for `calloc`. A
  `malloc` inside libc (`strdup`, `asprintf`) is counted, and the counters can still be read after `abort`.
- Also tracking the bytes in use (`count_live.c`) costs +58 % in C and +55 % in Rust on the same loops; not proposed.
- These loops do nothing but allocate. `memory_heavy` (32 allocations): 376 → 378 ms, with the live variant.
- `-O2` removes allocations it can prove useless; they are not counted because they do not happen.
- A guest can forge the counters, but only those of its own run, and gains nothing in the sandbox. Its own allocator or a
  direct `memory.grow` is not counted; the linear memory size shows those.
- Not tried: the backend image, compile-time limits, the test that compares the direct link with the driver's link, user
  code that defines `__wrap_malloc` (link error expected), the address used for Go's counters (8192, assumed unused).
- One run set per program (median of 9), on a school computer.

## Backend image, four languages (2026-12-22, third experiment)

`image/`, in the test stage of `backend/Dockerfile` built with Podman on the same school computer (not the VM): UID 10050,
4 CPUs, 6 GiB, read-only root, no capability, no network, 8 MB stacks. "Off" is the module of the product's own compiler
commands without a profiler. "On" adds the profiler, function names (Go without `-s`, AssemblyScript `--debug`) and the
allocation counters. The unit and integration tests of the test stage were not run; the product did not change.

| Gate | Result | Proposal |
|---|---|---|
| PF1 | The guest profiler runs through cgo in the image, for the four languages | Pass |
| PF2 | `cpu_heavy`: C `__original_main` 52 %, `mix` 48 %; Rust `spin_hot` 100 %; Go `main.spinHot` 100 %; AssemblyScript `~start` 100 % (the function is inlined). `memory_heavy.c`: `fill` 100 %. Runs under 10 ms: 0 samples and no ranking | Pass |
| PF3 | Seven runs sent through the pinned Collector (traces pipeline of the product) and Tempo; read back through Grafana's data source, 7 of 7 equal the runs; TraceQL finds them by allocations, samples and memory growth. CPU time was sent as a decimal number: Tempo then finds it with `> 200.0` but not with `> 200`, so the product should send whole microseconds. The page itself was not looked at | Pass once the human has seen it in Grafana |
| PF4 | 46 of 46 modules without an added import. `known.c`: 5 allocations, 2,107,000 bytes, as expected; Rust loop 1,000,001 (1,000,000 expected, one from the runtime), AssemblyScript loop 1,000,002. Memory initial and peak correct in all four languages | Pass |
| PF5 | 46 of 46 programs with the same ending, exit code and output (`time_near_limit` prints the time: ending and exit code). Overhead: table below | Pass |
| PF6 | Product test, not possible yet; the imports are the same set | Open |

Median of 20 alternating pairs, pinned to one core each:

| Program | Whole child off → on | Guest off → on |
|---|---|---|
| `cpu_heavy` C / Rust / Go / AssemblyScript | -0.5 % / +0.1 % / -1.0 % / +0.3 % | -0.6 % / -0.2 % / -3.0 % / +0.2 % |
| `memory_heavy.c` | 393 → 395 ms (+0.6 %) | 386 → 390 ms (+0.9 %) |
| `memory_two_mb.go` | 202 → 202 ms (+0.3 %) | 0.99 → 0.98 ms |
| `language_tour` C / Rust / Go / AssemblyScript | +2.8 % / +2.2 % / +0.6 % / +1.3 % (at most +1.2 ms) | within 0.03 ms |
| Only allocations (outside the 10 %): C / Rust / AssemblyScript | +14.9 % (+8.2 ms) / +8.7 % (+3.2 ms) / +1.3 % | +16.2 % / +11.5 % / +1.1 % |

- **5 s limit.** 36 endless runs, 12 at once on 4 CPUs (the product allows 4): at most 5.08 s with the profiler, 6.90 s
  without: the callback reads the clock, the product's present deadline counts ticks that come late under load.
- **Child memory** (limit 256 MB). At most 182 MB with 8 MB stacks. With 16 MB stacks a Go guest reached 233 MB: check
  the stack limit of the pod before the product change.
- **Hostile stacks.** `branching_recursion`: sampling stopped after 162 samples, 1.9 MB of raw profile, 36 ms to parse;
  the guest ended as without the profiler.
- **Compile time.** No visible difference per program. C and Rust modules grow by less than 0.4 KB, AssemblyScript by less
  than 2 KB, Go by 46 KB (names; the code and data are identical).
- **A program with its own `malloc`** links and runs as before; its allocations are not counted. A forged counter is
  reported as the guest wrote it (`forged.c`).
- Rust names carry a crate hash (`main[f62895c4d347203b]::spin_hot`); the product should remove it.
- An AssemblyScript abort has names in Wasmtime's backtrace; the product never reports that text (`rules/security.md`).

Reproduce: build the `test` stage without its test step, copy the repository's `poc/profiling` and `frontend/src/examples`
below one directory whose `backend` is `/src`, then `image/build.sh`, `image/measure.py outcomes|overhead <cores>|limit`,
`image/imports.py` and `image/span/`.
