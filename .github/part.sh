#!/usr/bin/env bash
# part.sh I N: the tests of the package here, with the race detector, one
# part of N (I from 1): every Nth test by name, so that a new test falls in
# a part by itself, and every test is in one. By go test, which keeps the
# results: with nothing changed neither is run again.
set -euo pipefail
part=$1 parts=$2
all=$(go test -race -list '.*' . | tr -d '\r' | grep -E '^(Test|Example|Fuzz)')
mine=$(awk -v i="$part" -v n="$parts" 'NR % n == i % n' <<<"$all")
echo "part $part of $parts: $(wc -l <<<"$mine") of $(wc -l <<<"$all") tests"
go test -race -timeout 15m -run "^($(paste -sd'|' - <<<"$mine"))\$" .
