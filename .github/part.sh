#!/usr/bin/env bash
# part.sh I N: the tests of the package here, with the race detector, one
# part of N (I from 1). Compiled once, then every Nth test by name: a new
# test falls in a part by itself, and every test is in one.
set -euo pipefail
part=$1 parts=$2
bin="./part$part.test$(go env GOEXE)"
trap 'rm -f "$bin"' EXIT
go test -race -c -o "$bin" .
all=$("$bin" -test.list '.*' | tr -d '\r' | grep -E '^(Test|Example|Fuzz)')
mine=$(awk -v i="$part" -v n="$parts" 'NR % n == i % n' <<<"$all")
echo "part $part of $parts: $(wc -l <<<"$mine") of $(wc -l <<<"$all") tests"
"$bin" -test.paniconexit0 -test.timeout 15m -test.run "^($(paste -sd'|' - <<<"$mine"))\$"
