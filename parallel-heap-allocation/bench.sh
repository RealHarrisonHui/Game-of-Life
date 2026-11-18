#!/usr/bin/env bash
# Runs your BenchmarkGol (benchmark_test.go) and saves the output to results/<name>.out
#
# Usage (from the parallel/ or distributed/ folder):
#   ./bench.sh <name>                 benchmark the code as it is now
#   ./bench.sh <name> <commit>        benchmark an OLD version from git history
#
# Options (environment variables):
#   ONLY='size=512/threads=1'   run only the matching sub-benchmarks (a regex)
#   COUNT=10                    repeats per configuration (default: 5)
#   PROFILE=1                   write a CPU profile to results/<name>.prof
#                               (runs size=512/threads=8 once unless ONLY is set)
#   BROKER=1.2.3.4:8080         distributed only: the broker's address
#   BENCH=IO                    run BenchmarkIO (load + save only) instead of BenchmarkGol
#
# Examples:
#   ./bench.sh final
#   ./bench.sh v1 a1b2c3d
#   ONLY='size=512' ./bench.sh final-512
#   PROFILE=1 ./bench.sh profile
#   BROKER=54.1.2.3:8080 ONLY='threads=1$' ./bench.sh dist-w2
set -euo pipefail

name="${1:?give the results a name, e.g. ./bench.sh final}"
commit="${2:-}"
count="${COUNT:-5}"

root="$(pwd)"
mkdir -p "$root/results"
outfile="$root/results/$name.out"

dir="$root"
if [[ -n "$commit" ]]; then
  # Check out the old version in a separate folder so your current code is untouched.
  # Works from inside a subfolder (parallel/ or distributed/) of the repo.
  sub="$(git rev-parse --show-prefix)"
  tmp="$(mktemp -d)/old"
  git worktree add --detach "$tmp" "$commit" >/dev/null
  trap 'git -C "$root" worktree remove --force "$tmp"' EXIT
  dir="$tmp/$sub"
  # Older commits kept the code in the repo root (before it moved into parallel/)
  if [[ ! -f "$dir/go.mod" ]]; then dir="$tmp"; fi
  echo "Benchmarking $commit from: ${dir#$tmp}/"
  cp "$root/benchmark_test.go" "$dir/"   # same benchmark for every version
fi

cd "$dir"
mkdir -p out   # the program writes PGM files here

args=(-run '^$' -benchtime 1x -timeout 0)
if [[ "${PROFILE:-}" == "1" ]]; then
  args+=(-bench "Benchmark${BENCH:-Gol}/${ONLY:-size=512/threads=8\$}" -count 1
         -cpuprofile "$root/results/$name.prof")
else
  args+=(-bench "Benchmark${BENCH:-Gol}/${ONLY:-}" -count "$count")
fi
if [[ -n "${BROKER:-}" ]]; then
  args+=(-args -broker "$BROKER")
fi

go test "${args[@]}" | tee "$outfile"

echo
echo "Saved: results/$name.out"