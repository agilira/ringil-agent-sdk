#!/usr/bin/env bash
# build.sh: ffmpeg as Ringil ships it, built from FFmpeg's signed release
#
# Copyright (c) 2026 AGILira - A. Giordano
# SPDX-License-Identifier: MPL-2.0
#
# Usage: build.sh <version> <target> <out-dir>
#   target: linux-amd64 linux-arm64 windows-amd64 darwin-arm64 darwin-amd64
#
# LGPL only: FFmpeg's own code, no external library, never --enable-gpl
# nor --enable-nonfree. No network protocols (file and pipe alone), and
# none of the demuxers that open other files (playlists, concat, image
# sequences): a file ffmpeg reads names nothing else it may read. What it
# keeps is what Ringil asks of it (package ffmpeg): reading the common
# sound and video files, cutting their sound into AAC pieces, taking JPEG
# frames. The Creative suite will build a richer one.
#
# The source is FFmpeg's release tarball, taken only when its signature
# is by FFmpeg's release key, pinned here by fingerprint.
set -euo pipefail

version=${1:?version}
target=${2:?target}
out=${3:?out-dir}

# FFmpeg release signing key <ffmpeg-devel@ffmpeg.org>
release_key=FCF986EA15E6E293A5644F10B4322F04D67658D8

case "$version" in
  *[!0-9.]*|'') echo "a version is digits and dots" >&2; exit 2 ;;
esac

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$out"

fetch_verified() {
  local tar="ffmpeg-$version.tar.xz"
  curl --fail --silent --show-error --location --proto '=https' --tlsv1.2 \
    -o "$work/$tar" "https://ffmpeg.org/releases/$tar"
  curl --fail --silent --show-error --location --proto '=https' --tlsv1.2 \
    -o "$work/$tar.asc" "https://ffmpeg.org/releases/$tar.asc"
  export GNUPGHOME="$work/gnupg"
  mkdir -m 700 "$GNUPGHOME"
  gpg --batch --quiet --keyserver hkps://keys.openpgp.org --recv-keys "$release_key"
  # the signature is good AND made by the pinned key, nothing else
  gpg --batch --status-fd 1 --verify "$work/$tar.asc" "$work/$tar" 2>/dev/null \
    | grep -q "^\[GNUPG:\] VALIDSIG $release_key " \
    || { echo "ffmpeg-$version is not signed by FFmpeg's release key: refused" >&2; exit 1; }
  tar -xJf "$work/$tar" -C "$work"
  echo "source sha256: $(sha256sum "$work/$tar" 2>/dev/null || shasum -a 256 "$work/$tar")"
}

# What Ringil's ffmpeg reads, writes and does: everything else is off.
components=(
  --disable-everything
  --enable-protocol=file,pipe
  --enable-demuxer=mov,matroska,mp3,wav,flac,ogg,aac,aiff,avi,asf,mpegts,mpegps,amr,w64,caf,mjpeg
  --enable-decoder=h264,hevc,vp8,vp9,mpeg4,mpeg2video,mpeg1video,h263,mjpeg,prores,theora,wmv1,wmv2,wmv3,vc1
  --enable-decoder=aac,aac_latm,mp3,mp3float,mp2,mp1,opus,vorbis,flac,alac,ac3,eac3,wmav1,wmav2,amrnb,amrwb
  --enable-decoder=pcm_s16le,pcm_s16be,pcm_s24le,pcm_s24be,pcm_s32le,pcm_f32le,pcm_f64le,pcm_u8,pcm_alaw,pcm_mulaw
  --enable-parser=h264,hevc,vp8,vp9,mpeg4video,mpegvideo,mjpeg,aac,aac_latm,mpegaudio,opus,vorbis,flac,ac3,vc1
  --enable-encoder=aac,mjpeg,pcm_s16le,wrapped_avframe
  --enable-muxer=ipod,mp4,segment,image2,wav,null
  --enable-filter=aresample,aformat,anull,scale,fps,format,null,trim,atrim
)

common=(
  --disable-network --disable-autodetect --disable-doc --disable-debug
  --disable-ffplay --disable-ffprobe --disable-shared --enable-static
  --disable-avdevice --disable-iconv
)

# flags_for sets target_flags: the system and the hardening of target.
flags_for() {
  case "$target" in
    linux-amd64|linux-arm64)
      # FFmpeg's hardened toolchain: stack protector, PIE, full RELRO
      target_flags=(--toolchain=hardened --extra-ldflags=-static-pie --pkg-config-flags=--static) ;;
    windows-amd64)
      target_flags=(--target-os=mingw32 --arch=x86_64 --cross-prefix=x86_64-w64-mingw32-
        --extra-cflags=-fstack-protector-strong "--extra-ldflags=-static -fstack-protector-strong") ;;
    darwin-arm64)
      target_flags=(--arch=arm64 --extra-cflags=-mmacosx-version-min=12.0 --extra-ldflags=-mmacosx-version-min=12.0) ;;
    darwin-amd64)
      target_flags=(--arch=x86_64 --enable-cross-compile --target-os=darwin
        "--extra-cflags=-arch x86_64 -mmacosx-version-min=12.0" "--extra-ldflags=-arch x86_64 -mmacosx-version-min=12.0") ;;
    *) echo "unknown target $target" >&2; exit 2 ;;
  esac
}

flags_for
fetch_verified
src="$work/ffmpeg-$version"
(cd "$src" && ./configure "${common[@]}" "${components[@]}" "${target_flags[@]}" \
  && make -j"$(getconf _NPROCESSORS_ONLN 2>/dev/null || sysctl -n hw.ncpu)")

exe=ffmpeg
[ "$target" = windows-amd64 ] && exe=ffmpeg.exe
name="ffmpeg-$version-$target"
[ "$target" = windows-amd64 ] && name="$name.exe"
cp "$src/$exe" "$out/$name"
# what the build is, beside it: the license asks for the configuration
"$src/$exe" -hide_banner -buildconf > "$out/$name.buildconf.txt" 2>/dev/null || true
echo "built $out/$name"
