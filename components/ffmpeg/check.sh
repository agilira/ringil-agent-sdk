#!/usr/bin/env bash
# check.sh: a built ffmpeg is what Ringil may ship, and it works
#
# Copyright (c) 2026 AGILira - A. Giordano
# SPDX-License-Identifier: MPL-2.0
#
# Usage: check.sh <ffmpeg executable>
#
# Run on the system the executable is for, before it is published: LGPL
# alone, no network protocol, on Linux nothing of the system's needed, a
# sound really cut into pieces and a picture really taken of a video
# (sample.mp4, AV1: dav1d too), as package ffmpeg asks.
set -euo pipefail

bin=$(cd "$(dirname "${1:?ffmpeg executable}")" && pwd)/$(basename "$1")
work=$(mktemp -d)
here=$(cd "$(dirname "$0")" && pwd)
trap 'cd / && rm -rf "$work"' EXIT
cd "$work"

refuse() { echo "refused: $1" >&2; exit 1; }

"$bin" -hide_banner -buildconf > conf.txt
if grep -E -- '--enable-(gpl|nonfree|version3)' conf.txt; then refuse "not LGPL-2.1 alone"; fi
"$bin" -hide_banner -L > license.txt
grep -q 'GNU Lesser General Public' license.txt || refuse "not under the LGPL"

"$bin" -hide_banner -protocols | tr -d '\r' | sed -n 's/^  *//p' | sort -u > protocols.txt
[ "$(tr '\n' ' ' < protocols.txt)" = "file pipe " ] || { cat protocols.txt; refuse "protocols other than file and pipe"; }

"$bin" -hide_banner -demuxers | tr -d '\r' > demuxers.txt
if awk '$1 ~ /D/ && ($2=="hls" || $2=="concat" || $2=="dash" || $2=="image2") { print; bad=1 } END { exit bad }' demuxers.txt; then
  :
else
  refuse "dangerous file-opening demuxers enabled"
fi

"$bin" -hide_banner -filters > filters.txt
grep -qw transpose filters.txt || refuse "no transpose filter for rotated videos"

if [ "$(uname -s)" = Linux ]; then
  readelf -l "$bin" > headers.txt
  if grep INTERP headers.txt; then refuse "it needs the system's libraries"; fi
fi

# 5 seconds of 16-bit silence: a WAV header and zeros
{
  printf 'RIFF\x24\x71\x02\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\x3e\x00\x00\x00\x7d\x00\x00\x02\x00\x10\x00data\x00\x71\x02\x00'
  head -c 160000 /dev/zero
} > input.wav
"$bin" -hide_banner -nostdin -loglevel error -protocol_whitelist file -i file:input.wav \
  -map 0:a:0 -ac 1 -ar 16000 -c:a aac -b:a 32k \
  -f segment -segment_time 2 -segment_format ipod -reset_timestamps 1 piece-%04d.m4a
set -- piece-*.m4a
[ $# = 3 ] || refuse "$# pieces of a 5 s sound, want 3"

cp "$here/sample.mp4" sample.mp4
"$bin" -hide_banner -nostdin -loglevel error -protocol_whitelist file -ss 1 -i file:sample.mp4 \
  -map 0:V:0 -vf "scale=-2:'min(48,ih)'" -frames:v 1 -q:v 4 frame-%03d.jpg
[ "$(head -c 2 frame-001.jpg | od -An -tx1 | tr -d ' \n')" = ffd8 ] || refuse "no picture of a video"
echo "checked $(basename "$bin")"
