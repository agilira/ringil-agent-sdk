#!/usr/bin/env bash
# build.sh: ffmpeg as Ringil ships it, built from FFmpeg's signed release
#
# Copyright (c) 2026 AGILira - A. Giordano
# SPDX-License-Identifier: MPL-2.0
#
# Usage: build.sh <version> <target> <out-dir>
#   target: linux-amd64 linux-arm64 windows-amd64 darwin-arm64 darwin-amd64
#
# LGPL only: FFmpeg's own code and one library, dav1d (VideoLAN, BSD),
# since FFmpeg alone does not decode AV1; never --enable-gpl nor
# --enable-nonfree. No network protocols (file and pipe alone), and
# none of the demuxers that open other files (playlists, concat, image
# sequences): a file ffmpeg reads names nothing else it may read. What it
# keeps is what Ringil asks of it (package ffmpeg): reading the common
# sound and video files, cutting their sound into AAC pieces, taking JPEG
# frames. The Creative suite will build a richer one.
#
# The source is FFmpeg's release tarball, taken only when its signature
# is by FFmpeg's release key: kept beside this script (ffmpeg-devel.asc,
# from ffmpeg.org) and pinned here by fingerprint, no key server asked.
# dav1d's is taken only when it is the SHA-256 pinned here.
set -euo pipefail

version=${1:?version}
target=${2:?target}
out=${3:?out-dir}

# FFmpeg release signing key <ffmpeg-devel@ffmpeg.org>
release_key=FCF986EA15E6E293A5644F10B4322F04D67658D8

# dav1d, the AV1 decoder: https://code.videolan.org/videolan/dav1d
dav1d_version=1.5.5
dav1d_sha256=ca96b1d0ba3f01f55de7231d775892b64994ba061aaeeaaa4f662a390b3abf9e

case "$version" in
  *[!0-9.]*|'') echo "a version is digits and dots" >&2; exit 2 ;;
esac

here=$(cd "$(dirname "$0")" && pwd)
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
  gpg --batch --quiet --import "$here/ffmpeg-devel.asc"
  # the signature is good AND made by the pinned key (or a subkey of it), nothing else
  local status
  status=$(gpg --batch --status-fd 1 --verify "$work/$tar.asc" "$work/$tar" 2>/dev/null || true)
  awk -v k="$release_key" '$1=="[GNUPG:]" && $2=="VALIDSIG" && ($3==k || $12==k) { found=1 } END { exit !found }' <<< "$status" \
    || { echo "ffmpeg-$version is not signed by FFmpeg's release key: refused" >&2; exit 1; }
  tar -xJf "$work/$tar" -C "$work"
  echo "source sha256: $(sha256sum "$work/$tar" 2>/dev/null || shasum -a 256 "$work/$tar")"
}

sha256_of() { { sha256sum "$1" 2>/dev/null || shasum -a 256 "$1"; } | cut -d' ' -f1; }

# build_dav1d installs dav1d, static, where FFmpeg's configure finds it.
build_dav1d() {
  local tar="dav1d-$dav1d_version.tar.xz" cross=()
  curl --fail --silent --show-error --location --proto '=https' --tlsv1.2 \
    -o "$work/$tar" "https://downloads.videolan.org/pub/videolan/dav1d/$dav1d_version/$tar"
  [ "$(sha256_of "$work/$tar")" = "$dav1d_sha256" ] \
    || { echo "dav1d-$dav1d_version is not the one pinned: refused" >&2; exit 1; }
  tar -xJf "$work/$tar" -C "$work"
  local dir="$work/dav1d-$dav1d_version"
  case "$target" in
    windows-amd64)
      cat > "$work/cross.meson" <<'EOF'
[binaries]
c = 'x86_64-w64-mingw32-gcc'
ar = 'x86_64-w64-mingw32-ar'
strip = 'x86_64-w64-mingw32-strip'
windres = 'x86_64-w64-mingw32-windres'
[host_machine]
system = 'windows'
cpu_family = 'x86_64'
cpu = 'x86_64'
endian = 'little'
EOF
      cross=(--cross-file "$work/cross.meson") ;;
    darwin-amd64)
      cat > "$work/cross.meson" <<'EOF'
[binaries]
c = ['clang', '-arch', 'x86_64']
ar = 'ar'
strip = 'strip'
[host_machine]
system = 'darwin'
cpu_family = 'x86_64'
cpu = 'x86_64'
endian = 'little'
EOF
      cross=(--cross-file "$work/cross.meson") ;;
  esac
  meson setup "$dir/build" "$dir" ${cross[@]+"${cross[@]}"} --prefix "$work/deps" --libdir lib \
    --buildtype release --default-library static -Db_staticpic=true \
    "-Dc_args=$dep_cflags" \
    -Denable_tools=false -Denable_tests=false -Denable_examples=false
  meson install -C "$dir/build"
}

# What Ringil's ffmpeg reads, writes and does: everything else is off.
components=(
  --disable-everything
  --enable-protocol=file,pipe
  --enable-demuxer=mov,matroska,mp3,wav,flac,ogg,aac,aiff,avi,asf,flv,mpegts,mpegps,amr,w64,caf,mjpeg
  --enable-demuxer=mpegvideo,m4v,h264,hevc,ac3,eac3,dts
  --enable-decoder=h264,hevc,vp8,vp9,mpeg4,mpeg2video,mpeg1video,h263,mjpeg,prores,theora,wmv1,wmv2,wmv3,vc1,flv,msmpeg4v1,msmpeg4v2,msmpeg4v3
  --enable-libdav1d --enable-decoder=libdav1d
  --enable-decoder=aac,aac_latm,mp3,mp3float,mp2,mp1,opus,vorbis,flac,alac,ac3,eac3,wmav1,wmav2,amrnb,amrwb,dca,adpcm_ms,adpcm_ima_wav,adpcm_ima_qt
  --enable-decoder=pcm_s16le,pcm_s16be,pcm_s24le,pcm_s24be,pcm_s32le,pcm_f32le,pcm_f64le,pcm_u8,pcm_alaw,pcm_mulaw
  --enable-parser=h264,hevc,vp8,vp9,av1,mpeg4video,mpegvideo,mjpeg,aac,aac_latm,mpegaudio,opus,vorbis,flac,ac3,dca,vc1
  --enable-encoder=aac,mjpeg,pcm_s16le,wrapped_avframe
  --enable-muxer=ipod,mp4,segment,image2,wav,null
  --enable-filter=aresample,aformat,anull,scale,fps,format,null,trim,atrim,transpose,hflip,vflip
)

common=(
  --disable-network --disable-autodetect --disable-doc --disable-debug
  --disable-ffplay --disable-ffprobe --disable-shared --enable-static
  --disable-avdevice --disable-iconv
  --pkg-config=pkg-config --pkg-config-flags=--static
)

# flags_for sets target_flags (the system and the hardening of target)
# and dep_cflags (the same hardening, for dav1d).
flags_for() {
  dep_cflags="-fstack-protector-strong"
  case "$target" in
    linux-amd64|linux-arm64)
      # FFmpeg's hardened toolchain spelled out (stack protector, PIE,
      # full RELRO), since its -pie undoes -static-pie: nothing of the
      # system's libraries is needed, whatever the distribution
      target_flags=(--enable-pic
        "--extra-cflags=-U_FORTIFY_SOURCE -D_FORTIFY_SOURCE=2 -fno-strict-overflow -fstack-protector-strong -fPIE"
        "--extra-ldexeflags=-static-pie -Wl,-z,relro,-z,now") ;;
    windows-amd64)
      target_flags=(--target-os=mingw32 --arch=x86_64 --cross-prefix=x86_64-w64-mingw32-
        --extra-cflags=-fstack-protector-strong "--extra-ldflags=-static -fstack-protector-strong -Wl,--nxcompat -Wl,--dynamicbase -Wl,--high-entropy-va") ;;
    darwin-arm64)
      dep_cflags="$dep_cflags -mmacosx-version-min=12.0"
      target_flags=(--arch=arm64 "--extra-cflags=-fstack-protector-strong -mmacosx-version-min=12.0" --extra-ldflags=-mmacosx-version-min=12.0) ;;
    darwin-amd64)
      dep_cflags="$dep_cflags -mmacosx-version-min=12.0"
      target_flags=(--arch=x86_64 --enable-cross-compile --target-os=darwin
        "--extra-cflags=-arch x86_64 -fstack-protector-strong -mmacosx-version-min=12.0" "--extra-ldflags=-arch x86_64 -mmacosx-version-min=12.0") ;;
    *) echo "unknown target $target" >&2; exit 2 ;;
  esac
}

flags_for
fetch_verified
build_dav1d
export PKG_CONFIG_LIBDIR="$work/deps/lib/pkgconfig" # ours alone, never the system's
src="$work/ffmpeg-$version"
(cd "$src" && ./configure "${common[@]}" "${components[@]}" "${target_flags[@]}" \
  && make -j"$(getconf _NPROCESSORS_ONLN 2>/dev/null || sysctl -n hw.ncpu)")

exe=ffmpeg
[ "$target" = windows-amd64 ] && exe=ffmpeg.exe
name="ffmpeg-$version-$target"
[ "$target" = windows-amd64 ] && name="$name.exe"
cp "$src/$exe" "$out/$name"
# what the build is, beside it: the license asks for the configuration
# (read from the source tree: a cross build does not run here)
sed -n 's/^#define FFMPEG_CONFIGURATION "\(.*\)"$/\1/p' "$src/config.h" > "$out/$name.buildconf.txt"
[ -s "$out/$name.buildconf.txt" ] || { echo "no configuration found" >&2; exit 1; }
# The sources and their licenses go with the release, once: they are the
# same for every target.
if [ "$target" = linux-amd64 ]; then
  cp "$work/ffmpeg-$version.tar.xz" "$work/ffmpeg-$version.tar.xz.asc" "$work/dav1d-$dav1d_version.tar.xz" "$out/"
  cp "$src/COPYING.LGPLv2.1" "$out/ffmpeg-$version-COPYING.LGPLv2.1.txt"
  cp "$work/dav1d-$dav1d_version/COPYING" "$out/dav1d-$dav1d_version-COPYING.txt"
fi
echo "built $out/$name"
