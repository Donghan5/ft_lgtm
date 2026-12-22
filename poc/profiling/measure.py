#!/usr/bin/env python3
"""PF5 and PF6 measurements of the profiling PoC: outcomes, the 5 s limit and the overhead. Run build.sh first."""
import json, pathlib, statistics, subprocess, sys, time
from concurrent.futures import ThreadPoolExecutor

WORK = pathlib.Path(__file__).parent / "work"
PAIRS = 20


def run(name, *flags, core=None):
    pin = ["taskset", "-c", str(core)] if core is not None else []
    begun = time.monotonic()
    done = subprocess.run([*pin, WORK / "profiling", *flags, WORK / f"{name}.wasm"], capture_output=True, text=True, timeout=30)
    if done.returncode:
        return {"Ending": f"CRASH {done.returncode} {done.stderr[-300:]}", "ExitCode": 0, "Output": "", "wall": 0}
    return json.loads(done.stdout) | {"wall": time.monotonic() - begun}


def outcomes():
    names = sorted(p.stem for p in WORK.glob("*.wasm"))
    variants = {"off": [], "off again": [], "10ms": ["-profile"], "1ms": ["-profile", "-tick=1ms"]}
    with ThreadPoolExecutor(6) as pool:
        jobs = {(n, v): pool.submit(run, n, *f) for n in names for v, f in variants.items()}
    for name in names:
        rows = {v: jobs[name, v].result() for v in variants}
        key = {v: (r["Ending"], r["ExitCode"], r["Output"]) for v, r in rows.items()}
        stable = key["off"] == key["off again"]
        same = all((k if stable else k[:2]) == (key["off"] if stable else key["off"][:2]) for k in key.values())
        print(f"{'SAME' if same else 'DIFF'}{'' if stable else ' (output varies without profiling)'}  {name}: "
              + "; ".join(f"{v} {r['Ending']}/{r['ExitCode']} {r.get('RunMicros', 0) / 1000:.0f}ms"
                          f" end {r.get('EndMicros', 0) / 1000:.1f}ms n={r.get('Samples', 0)}" for v, r in rows.items() if v != "off again"))


def overhead(job):
    core, name = job
    flags = {"off": [], "10ms": ["-profile"], "1ms": ["-profile", "-tick=1ms"], "off again": []}
    times = {k: [] for k in flags}
    for i in range(PAIRS):
        order = list(flags)
        for k in order[i % 4:] + order[:i % 4]:
            r = run(name, *flags[k], core=core)
            times[k].append((r["SetupMicros"] + r["RunMicros"] + r["EndMicros"]) / 1000)
    base = statistics.median(times["off"])
    return f"{name}: off {base:.1f} ms; " + "; ".join(
        f"{k} {statistics.median(v):.1f} ms ({100 * (statistics.median(v) / base - 1):+.1f} %)" for k, v in times.items() if k != "off")


if __name__ == "__main__":
    if sys.argv[1] == "outcomes":
        outcomes()
    else:
        with ThreadPoolExecutor(4) as pool:
            print(*pool.map(overhead, zip((2, 4, 6, 8), ("cpu_heavy", "memory_heavy", "language_tour", "host_calls"))), sep="\n")
