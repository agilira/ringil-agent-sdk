#!/bin/sh
# make-icons.sh: ringil.ico (Windows) and ringil.icns (macOS) from
# ringil.svg, the one source; small.svg, when there, draws the sizes up
# to 32 px; and ringil.ico in ../icon_windows_amd64.syso, which go build
# puts in the program: 3 is where Wails looks for the icon of the window
# and of the notifications. Needs ImageMagick (magick), Python with Pillow
# and MinGW (x86_64-w64-mingw32-windres). The
# results are committed: a build needs neither.
set -eu
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
for s in 16 24 32 48 64 128 256 512 1024; do
	src=ringil.svg
	if [ "$s" -le 32 ] && [ -f small.svg ]; then src=small.svg; fi
	magick -background none -density 600 "$src" -resize "${s}x${s}" "PNG32:$tmp/$s.png"
done
magick "$tmp/16.png" "$tmp/24.png" "$tmp/32.png" "$tmp/48.png" "$tmp/64.png" "$tmp/128.png" "$tmp/256.png" ringil.ico
python3 -I - "$tmp" <<'PY'
import sys
from PIL import Image
tmp = sys.argv[1]
# each size from its own drawing (Pillow takes the one of each size from
# append_images; 16 and 32 come from small.svg when it is there)
big = Image.open(f"{tmp}/1024.png")
rest = [Image.open(f"{tmp}/{n}.png") for n in (16, 32, 64, 128, 256, 512)]
big.save("ringil.icns", append_images=rest)
PY
echo '3 ICON "ringil.ico"' | x86_64-w64-mingw32-windres -O coff -o ../icon_windows_amd64.syso
