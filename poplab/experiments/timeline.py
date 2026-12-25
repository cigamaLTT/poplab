#!/usr/bin/env python3
"""The curves and shares shown on the slides, from the raw k6 logs (mean of all runs of a folder).

  python3 experiments/timeline.py hit    results/addserver/ring-4   HIT % every 5 s, 0 = a server is added
  python3 experiments/timeline.py errors results/select/load        errors % every 5 s, 0 = Hanoi gets 440 requests/s
  python3 experiments/timeline.py share  results/points/100         share of the requests of each cache server
"""
import gzip
import json
import sys
from collections import defaultdict
from datetime import datetime
from multiprocessing import Pool
from pathlib import Path

STEP = 5  # seconds
what = sys.argv[1]


def samples(file, metric):
    """(time, value, tags) of every sample of one k6 metric."""
    for line in gzip.open(file, "rt"):
        if f'"metric":"{metric}"' in line and '"Point"' in line:
            data = json.loads(line)["data"]
            date, fraction = data["time"].rstrip("Z").split(".")
            time = datetime.fromisoformat(date + "+00:00").timestamp() + float("0." + fraction)
            yield time, data["value"], data["tags"]


def measure(run):
    """Share in % of each group: 5 s steps from the event, or cache servers."""
    part, total = defaultdict(float), defaultdict(int)
    if what == "errors":
        event = int((run / "events").read_text().split()[1])
        for user in "hanoi", "hanoi-hot", "bangkok":
            for time, waited, tags in samples(run / f"user-{user}.json.gz", "request"):
                step = int((time - waited / 1000 - event) // STEP * STEP)  # when the request started
                part[step] += tags["status"] != "200"
                total[step] += 1
    else:
        event = int((run / "events").read_text().split()[0]) if what == "hit" else 0
        for time, hit, tags in samples(run / "run.json.gz", "cache_hit"):
            group = int((time - event) // STEP * STEP) if what == "hit" else tags["server"].split(".")[0]
            part[group] += hit
            total[group] += 1
    if what == "share":
        return {g: 100 * n / sum(total.values()) for g, n in total.items()}
    return {g: 100 * part[g] / n for g, n in total.items()}


if __name__ == "__main__":
    with Pool(2) as pool:
        for folder in sys.argv[2:]:
            runs = pool.map(measure, sorted(Path(folder).glob("run-*")))
            print(folder)
            for group in sorted(set.intersection(*(set(r) for r in runs))):
                if what == "share" or -25 <= group < 90:
                    print("  %s: %.1f%%" % (group, sum(r[group] for r in runs) / len(runs)))
