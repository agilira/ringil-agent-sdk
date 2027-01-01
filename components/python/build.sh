#!/usr/bin/env bash
# Ringil's Python with its libraries inside, one archive per system:
#
#	build.sh lock                          requirements.txt again, from requirements.in
#	build.sh VERSION RELEASE MAKING TARGET OUT
#	                                       OUT/python-VERSION-MAKING-TARGET.tar.gz
#
# TARGET is linux-amd64, linux-arm64, windows-amd64, darwin-arm64 or
# darwin-amd64: any of them is made on Linux, for nothing is compiled. The
# Python is python-build-standalone's RELEASE, checked against its own
# SHA256SUMS; the libraries are PyPI's wheels, each by the digest in
# requirements.txt. The same inputs give the same archive.
#
# Copyright (c) 2026 AGILira - A. Giordano
# SPDX-License-Identifier: MPL-2.0
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)

if [ "${1:-}" = lock ]; then
	exec uv pip compile "$here/requirements.in" -o "$here/requirements.txt" --universal \
		--python-version 3.14 --only-binary :all: --generate-hashes --no-annotate \
		--custom-compile-command "components/python/build.sh lock" \
		--upgrade
fi

version=$1 release=$2 making=$3 target=$4
mkdir -p "$5"
out=$(cd "$5" && pwd)
case "$target" in
linux-amd64) build=x86_64-unknown-linux-gnu platform=x86_64-manylinux_2_28 ;;
linux-arm64) build=aarch64-unknown-linux-gnu platform=aarch64-manylinux_2_28 ;;
windows-amd64) build=x86_64-pc-windows-msvc platform=x86_64-pc-windows-msvc ;;
darwin-arm64) build=aarch64-apple-darwin platform=aarch64-apple-darwin ;;
darwin-amd64) build=x86_64-apple-darwin platform=x86_64-apple-darwin ;;
*) echo "unknown target: $target" >&2 && exit 2 ;;
esac

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"
from=https://github.com/astral-sh/python-build-standalone/releases/download/$release
name=cpython-$version+$release-$build-install_only_stripped.tar.gz
curl -fsSL --retry 3 -o "$name" "$from/${name/+/%2B}"
curl -fsSL --retry 3 -o SHA256SUMS "$from/SHA256SUMS"
grep -F "  $name" SHA256SUMS | sha256sum -c --quiet -
tar xzf "$name"

minor=${version%.*}
lib=python/lib/python$minor
[ "$target" != windows-amd64 ] || lib=python/Lib
UV_LINK_MODE=copy uv pip install --quiet --python-version "$minor" --python-platform "$platform" \
	--only-binary :all: --no-deps --require-hashes --target "$lib/site-packages" -r "$here/requirements.txt"

# Commands that would name this machine's folders, the libraries' own tests,
# and what Python has for a window or for its own making.
rm -rf python/bin/idle* python/bin/pydoc* "$lib/site-packages/bin" "$lib/site-packages/.lock" "$lib/idlelib" "$lib/turtledemo" "$lib/test"
find "$lib/site-packages" -type d \( -name tests -o -name __pycache__ \) -prune -exec rm -rf {} +

# On Windows: python3 is a name of it too, as elsewhere; and others at hand of
# the ways of its own that the sandbox there refuses.
if [ "$target" = windows-amd64 ]; then
	cp python/python.exe python/python3.exe
	cp "$here/../../skills/winpython/sitecustomize.py" "$lib/site-packages/"
fi

tar --sort=name --mode=u+rwX,go+rX,go-w --mtime=@0 --owner=0 --group=0 --numeric-owner --hard-dereference -cf - python |
	gzip -n9 >"$out/python-$version-$making-$target.tar.gz"
