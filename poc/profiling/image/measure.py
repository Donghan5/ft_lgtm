#!/usr/bin/env python3
"""PF1, PF2, PF4, PF5 inside the backend test image, after build.sh. "off" is the product's module without a profiler,
"on" is the instrumented module with the profiler. Usage: measure.py outcomes|overhead|limit"""
import json, os, pathlib, statistics, subprocess, sys, time
from concurrent.futures import ThreadPoolExecutor

WORK = pathlib.Path("/tmp/work")
PAIRS = 20


def run(name, mode, core=None):
    pin = ["taskset", "-c", core] if core else []
    raw = WORK / f"{name}.{os.urandom(4).hex()}.raw"
    flags = ["-profile", f"-raw={raw}"] if mode == "on" else []
    begun = time.monotonic()
    done = subprocess.run([*pin, WORK / "profiling", *flags, WORK / mode / f"{name}.wasm"], capture_output=True, text=True, timeout=30)
    wall = (time.monotonic() - begun) * 1000
    if done.returncode:
        return {"Ending": f"CRASH {done.returncode} {done.stderr[-200:]}", "ExitCode": 0, "Output": "", "wall": wall}
    result = json.loads(done.stdout) | {"wall": wall}
    if mode == "on":
        begun = time.monotonic()
        parsed = subprocess.run([WORK / "profiling", "-parse", raw], capture_output=True, text=True)
        result |= {"parse": (time.monotonic() - begun) * 1000, "hot": json.loads(parsed.stdout) or []}
        raw.unlink()
    return result


def names():
    return sorted(p.stem for p in (WORK / "off").glob("*.wasm"))


def outcomes():
    with ThreadPoolExecutor(4) as pool:
        jobs = {(n, m): pool.submit(run, n, m.split()[0]) for n in names() for m in ("off", "off again", "on")}
    same = 0
    for n in names():
        off, again, on = (jobs[n, m].result() for m in ("off", "off again", "on"))
        key = lambda r: (r["Ending"], r["ExitCode"], r["Output"])
        stable = key(off) == key(again)
        equal = key(on) == key(off) if stable else key(on)[:2] == key(off)[:2]
        same += equal
        hot = ", ".join(f"{h['Name'][:40]} {h['Self']}" for h in on.get("hot", [])[:3] if h["Self"])
        print(f"{'SAME' if equal else 'DIFF'}{'' if stable else '*'} {n}: {off['Ending'][:60]}/{off['ExitCode']} {off.get('RunMicros', 0) / 1000:.0f} ms"
              + ("" if equal else f" -> {on['Ending'][:200]}/{on['ExitCode']}")
              + f" | on {on.get('RunMicros', 0) / 1000:.0f} ms cpu {on.get('CPUMicros', 0) / 1000:.0f} n={on.get('Samples')}{' stopped' if on.get('SamplingStopped') else ''}"
              f" mem {on.get('InitialMemory', 0) >> 10}->{on.get('PeakMemory', 0) >> 10} KiB"
              f" alloc {str(on.get('Allocations')) + '/' + str(on.get('AllocatedBytes')) if on.get('Counted') else '-'}"
              f" data {off.get('DataPeak', 0) >> 20}->{on.get('DataPeak', 0) >> 20} MB raw {on.get('ProfileBytes', 0) >> 10} KB parse {on.get('parse', 0):.0f} ms | {hot}")
    print(f"{same} of {len(names())} same (* output varies without profiling: ending and exit code compared)")


def overhead(job):
    core, fixtures = job
    lines = []
    for name in fixtures:
        times = {"off": [], "on": []}
        for i in range(PAIRS):
            for mode in ("off", "on") if i % 2 else ("on", "off"):
                r = run(name, mode, core)
                times[mode].append((r["wall"], r["RunMicros"] / 1000))
        median = {m: [statistics.median(c) for c in zip(*v)] for m, v in times.items()}
        lines.append(f"{name}: " + "; ".join(
            f"{label} {median['off'][i]:.2f} -> {median['on'][i]:.2f} ms ({100 * (median['on'][i] / median['off'][i] - 1):+.1f} %, {median['on'][i] - median['off'][i]:+.2f} ms)"
            for i, label in enumerate(("whole child", "guest"))))
    return "\n".join(lines)


def limit():
    for mode in ("off", "on"):
        with ThreadPoolExecutor(12) as pool:
            rows = list(pool.map(lambda i: run(("infinite_loop.c", "branching_recursion.c", "infinite_loop.go", "infinite_loop.rs")[i % 4], mode), range(36)))
        print(mode, "36 runs, 12 at once, slowest guest", max(r.get("RunMicros", 0) for r in rows) / 1000, "ms;", {r["Ending"][:200] for r in rows},
              "peak data", max(r.get("DataPeak", 0) for r in rows) >> 20, "MB")


if sys.argv[1] == "overhead":
    groups = [["cpu_heavy.c", "language_tour.c", "churn.rs", "cpu_heavy.ts"], ["memory_heavy.c", "language_tour.rs", "churn.ts", "language_tour.go"],
              ["churn.c", "language_tour.ts", "cpu_heavy.rs", "memory_two_mb.go", "cpu_heavy.go"]]
    with ThreadPoolExecutor(3) as pool:
        print(*pool.map(overhead, zip(sys.argv[2].split(","), groups)), sep="\n")
else:
    {"outcomes": outcomes, "limit": limit}[sys.argv[1]]()
