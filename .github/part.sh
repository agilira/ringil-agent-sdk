#!/usr/bin/env bash
# part.sh I N: the tests of the package here, with the race detector, one
# part of N (I from 1). Compiled once, then every Nth test by name: a new
# test falls in a part by itself, and every test is in one. A part runs as
# four programs at once (1/1): its tests wait more than they work, and one
# after the other they took two to four minutes.
set -euo pipefail
part=$1 parts=$2 together=4
bin="./part$part.test$(go env GOEXE)"
logs=$(mktemp -d)
trap 'rm -rf "$bin" "$logs"' EXIT
go test -race -c -o "$bin" .
all=$("$bin" -test.list '.*' | tr -d '\r' | grep -E '^(Test|Example|Fuzz)')
mine=$(awk -v i="$part" -v n="$parts" 'NR % n == i % n' <<<"$all")
echo "part $part of $parts: $(wc -l <<<"$mine") of $(wc -l <<<"$all") tests"
running=()
for ((g = 0; g < together; g++)); do
  some=$(awk -v g="$g" -v n="$together" 'NR % n == g' <<<"$mine")
  "$bin" -test.paniconexit0 -test.timeout 15m -test.run "^($(paste -sd'|' - <<<"$some"))\$" >"$logs/$g" 2>&1 &
  running+=($!)
done
failed=0
for g in "${!running[@]}"; do
  wait "${running[$g]}" || failed=1
  echo "== group $((g + 1)) of $together, after ${SECONDS}s"
  cat "$logs/$g"
done
exit "$failed"
