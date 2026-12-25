#!/usr/bin/env python3
"""How often the users of the Hanoi PoP (Hanoi, Bangkok) changed PoP during a fault, from the raw k6 logs.

  python3 experiments/moves.py flaky results/bgptimers/bfd    bad cable, 60 s
  python3 experiments/moves.py busy  results/busy/bfd         overloaded router, 30 s and the 45 s after

One line per run, then the median of all runs:
moves = PoP changes, p50 = median latency, under 1 s = share of the good answers.
"""
import gzip
import json
import sys
from datetime import datetime
from multiprocessing import Pool
from pathlib import Path
from statistics import median


def requests(file):
    """(start time, PoP, latency in ms) of every request answered 200."""
    for line in gzip.open(file, "rt"):
        if '"metric":"request"' not in line or '"Point"' not in line:
            continue
        data = json.loads(line)["data"]
        if data["tags"]["status"] == "200":
            date, fraction = data["time"].rstrip("Z").split(".")  # end of the request
            end = datetime.fromisoformat(date + "+00:00").timestamp() + float("0." + fraction)
            yield end - data["value"] / 1000, data["tags"]["pop"], data["value"]


def measure(run):
    events = [int(t) for t in (run / "events").read_text().split()]
    start = events[1]
    seconds = events[2] - start if sys.argv[1] == "flaky" else 75
    latencies = []
    pops = [[] for _ in range(seconds)]  # which PoP answered, for every second
    for user in "hanoi", "bangkok":
        for time, pop, latency in requests(run / f"user-{user}.json.gz"):
            if start <= time < start + seconds:
                latencies.append(latency)
                pops[int(time - start)].append(pop)
    # Each second belongs to Hanoi if Hanoi gave at least half of the answers.
    home = [2 * p.count("hanoi") >= len(p) for p in pops if p]
    moves = sum(a != b for a, b in zip(home, home[1:]))
    return moves, median(latencies), 100 * sum(ms < 1000 for ms in latencies) / len(latencies)


if __name__ == "__main__":
    with Pool(2) as pool:
        for folder in sys.argv[2:]:
            results = pool.map(measure, sorted(Path(folder).glob("run-*")))
            for name, values in [*enumerate(results, 1), ("median", [median(v) for v in zip(*results)])]:
                print("%s %s: moves=%g p50=%.0f ms under 1 s=%.0f%%" % (folder, name, *values))
