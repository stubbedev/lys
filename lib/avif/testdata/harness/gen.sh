#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -ne 1 ]; then
	echo "usage: $0 out-dir" >&2
	exit 2
fi
here="$(cd "$(dirname "$0")" && pwd)"
out="$1"
mapfile -t store < <(nix build --no-link --print-out-paths nixpkgs#libavif nixpkgs#libavif.dev)
lib="${store[0]}"
dev="${store[1]}"
enc="$lib/bin/avifenc"
src="$out/src"
work="$out/work"
fixtures="$out/testdata"
mkdir -p "$src" "$work" "$fixtures/ref"

gcc -O1 -Wall -o "$out/avifref" "$here/avifref.c" -I"$dev/include" -L"$lib/lib" -lavif -Wl,-rpath,"$lib/lib"

magick -seed 7 -size 37x23 plasma:fractal -depth 8 "PNG24:$src/rgb8.png"
magick -seed 7 -size 37x23 plasma:fractal -depth 16 "PNG48:$src/rgb16.png"
magick -seed 9 -size 37x23 plasma:fractal \( -size 37x23 gradient:white-black \) -alpha off -compose copy_opacity -composite -depth 8 "PNG32:$src/rgba8.png"
magick -seed 9 -size 37x23 plasma:fractal \( -size 37x23 gradient:white-black \) -alpha off -compose copy_opacity -composite -depth 16 "PNG64:$src/rgba16.png"
magick -seed 11 -size 128x128 plasma:fractal -depth 8 "PNG24:$src/grid.png"
for i in 0 1 2; do
	magick -size 32x24 xc:none -fill "rgba(255,40,40,0.8)" -draw "circle $((6 + 9 * i)),12 $((6 + 9 * i)),4" \
		-fill "rgb(40,40,255)" -draw "rectangle 0,20 31,23" -depth 8 "PNG32:$src/anim$i.png"
done

cd "$fixtures"
e=("$enc" -j 1 -s 8)
"${e[@]}" -y 420 -d 8 -q 60 --cicp 1/13/6 -r full "$src/rgb8.png" yuv420-8-bt601.avif
"${e[@]}" -y 420 -d 8 -q 60 --cicp 1/1/1 -r limited "$src/rgb8.png" yuv420-8-bt709-limited.avif
"${e[@]}" -y 422 -d 10 -q 60 --cicp 9/16/9 -r limited "$src/rgb16.png" yuv422-10-bt2020-limited.avif
"${e[@]}" -y 444 -d 12 -q 60 --cicp 1/13/1 -r full "$src/rgb16.png" yuv444-12-bt709.avif
"${e[@]}" -y 400 -d 8 -q 60 "$src/rgb8.png" yuv400-8.avif
"${e[@]}" -y 400 -d 10 -q 60 -r limited "$src/rgb16.png" yuv400-10-limited.avif
"${e[@]}" -y 444 -d 8 -q 60 --cicp 1/13/8 -r full "$src/rgb8.png" ycgco.avif
"${e[@]}" -y 444 -d 8 -q 60 --cicp 1/13/12 -r full "$src/rgb8.png" chroma-derived.avif
"${e[@]}" -l "$src/rgba8.png" lossless-alpha.avif
"${e[@]}" -y 420 -q 70 --qalpha 80 "$src/rgba8.png" alpha-420.avif
"${e[@]}" -y 444 -q 70 --qalpha 80 -p "$src/rgba8.png" alpha-premultiplied.avif
"${e[@]}" -y 420 -d 10 -q 70 --qalpha 80 "$src/rgba16.png" alpha-10.avif
"${e[@]}" -y 420 -q 60 --grid 2x2 "$src/grid.png" grid.avif
"${e[@]}" -l --crop 3,2,30,18 --irot 1 --imir 0 "$src/rgb8.png" transformed.avif
"${e[@]}" -l --imir 1 "$src/rgb8.png" mirrored.avif
"${e[@]}" -y 420 -q 60 --progressive "$src/grid.png" progressive.avif
"${e[@]}" -y 420 -q 70 --qalpha 80 --timescale 10 --repetition-count 2 --creation-time 1700000000 --modification-time 1700000000 \
	--duration 1 "$src/anim0.png" --duration 3 "$src/anim1.png" --duration 2 "$src/anim2.png" animated.avif

for f in *.avif; do
	name="${f%.avif}"
	"$out/avifref" "$f" "$work/$name"
done
for pam in "$work"/*.rgba.pam; do
	name="$(basename "$pam" .rgba.pam)"
	python3 -I "$here/pam2png.py" "$pam" "ref/$name.png"
	if ! cmp -s "$pam" "$work/$name.shown.pam"; then
		python3 -I "$here/pam2png.py" "$work/$name.shown.pam" "ref/$name.shown.png"
	fi
	gzip -9 -n -c "$work/$name.planes" >"ref/$name.planes.gz"
done
