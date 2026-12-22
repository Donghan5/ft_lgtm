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
