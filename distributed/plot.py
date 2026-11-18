#!/usr/bin/env python3
"""
Turns Go benchmark output into graphs, and prints a summary table
(mean, std dev, speedup) you can quote in the report.

Each series is  label=file  (or  label=pattern-with-*  for --x workers).

  # Parallel scaling (x = threads, 512x512 by default)
  python3 plot.py --x threads --out scaling.png  final=results/final.out
  python3 plot.py --x threads --speedup --out speedup.png  final=results/final.out

  # Comparing versions (one series per version)
  python3 plot.py --x threads --out versions.png  v1=results/v1.out  final=results/final.out

  # Across image sizes at a fixed thread count
  python3 plot.py --x size --threads 8 --out sizes.png  final=results/final.out

  # Distributed: one file per worker count, e.g. results/dist-w1.out, dist-w2.out ...
  python3 plot.py --x workers --threads 1 --out workers.png  "distributed=results/dist-w*.out"

Needs matplotlib:  pip install matplotlib
"""
import argparse
import glob
import re
import statistics
import sys

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt

# Matches your benchmark's names:  BenchmarkGol/size=512/threads=8-12   1   123456 ns/op
LINE = re.compile(
    r"^Benchmark\w+/size=(\d+)/threads=(\d+)(?:-\d+)?\s+\d+\s+([\d.]+) ns/op"
)


def parse(path):
    """Returns {(size, threads): [seconds, ...]}"""
    runs = {}
    with open(path) as f:
        for line in f:
            m = LINE.match(line.strip())
            if m:
                w, threads, ns = m.groups()
                runs.setdefault((int(w), int(threads)), []).append(float(ns) / 1e9)
    if not runs:
        sys.exit(f"No benchmark lines found in {path}")
    return runs


def stats(values):
    mean = statistics.mean(values)
    sd = statistics.stdev(values) if len(values) > 1 else 0.0
    return mean, sd


def series_points(spec, xmode, threads_filter, size):
    label, _, path = spec.partition("=")
    if not path:
        sys.exit(f"Series must be label=file, got: {spec}")
    points = {}
    if xmode == "workers":
        files = sorted(glob.glob(path))
        if not files:
            sys.exit(f"No files match {path}")
        for f in files:
            n = re.findall(r"(\d+)", f.rsplit("/", 1)[-1])
            if not n:
                sys.exit(f"Can't find a worker count in filename {f}")
            runs = parse(f)
            vals = [v for (w, t), vs in runs.items()
                    if w == size and (threads_filter is None or t == threads_filter)
                    for v in vs]
            if vals:
                points[int(n[-1])] = vals
    else:
        for (w, t), vs in parse(path).items():
            if xmode == "threads" and w == size:
                points[t] = vs
            elif xmode == "size" and (threads_filter is None or t == threads_filter):
                points.setdefault(w, []).extend(vs)
    return label, dict(sorted(points.items()))


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("series", nargs="+")
    ap.add_argument("--x", choices=["threads", "size", "workers"], default="threads")
    ap.add_argument("--threads", type=int, help="only use results with this thread count")
    ap.add_argument("--size", type=int, default=512, help="board size for --x threads/workers")
    ap.add_argument("--speedup", action="store_true",
                    help="plot speedup vs the first x value instead of time")
    ap.add_argument("--title", default="")
    ap.add_argument("--out", default="graph.png")
    args = ap.parse_args()

    xlabel = {"threads": "Number of threads", "size": "Image size N (N×N, 1000 turns)",
              "workers": "Number of worker nodes"}[args.x]
    if args.x != "size":
        xlabel += f" ({args.size}×{args.size}, 1000 turns)"

    fig, ax = plt.subplots(figsize=(6, 3.6))
    max_x = 0
    for spec in args.series:
        label, pts = series_points(spec, args.x, args.threads, args.size)
        xs = list(pts)
        means, sds = zip(*(stats(v) for v in pts.values()))
        base = means[0]

        print(f"\n== {label} ==")
        print(f"{'x':>6} {'mean (s)':>10} {'std dev':>9} {'runs':>5} {'speedup':>8}")
        for x, m, s, v in zip(xs, means, sds, pts.values()):
            print(f"{x:>6} {m:>10.3f} {s:>9.3f} {len(v):>5} {base / m:>7.2f}x")

        if args.speedup:
            ys = [base / m for m in means]
            errs = [base / m * (s / m) for m, s in zip(means, sds)]
        else:
            ys, errs = means, sds
        ax.errorbar(xs, ys, yerr=errs, marker="o", markersize=4, capsize=3, label=label)
        max_x = max(max_x, max(xs))

    if args.speedup and args.x != "size":
        ax.plot([1, max_x], [1, max_x], "k--", linewidth=1, label="ideal (linear)")
    if args.x == "size":
        ax.set_xscale("log", base=2)
    ax.set_xlabel(xlabel)
    ax.set_ylabel("Speedup (×)" if args.speedup else "Time (s), mean ± std dev")
    if args.title:
        ax.set_title(args.title)
    ax.grid(True, alpha=0.3)
    ax.legend()
    fig.tight_layout()
    fig.savefig(args.out, dpi=200)
    print(f"\nSaved {args.out}")


if __name__ == "__main__":
    main()