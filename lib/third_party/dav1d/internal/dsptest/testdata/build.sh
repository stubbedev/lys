#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -ne 4 ]; then
    echo "usage: $0 harness-dir dav1d-src dav1d-build out-dir" >&2
    exit 2
fi
here="$(cd "$(dirname "$0")" && pwd)"
harness="$1"
src="$2"
build="$3"
out="$4"

flags=(-O2 -std=gnu11 -Wall -Wextra -Wno-unused-function -Wno-unused-parameter
    -Wno-sign-compare -Wno-missing-field-initializers
    -I"$here" -I"$build" -I"$build/include" -I"$src" -I"$src/include")
objs=()
for c in "$harness"/*.c; do
    name="$(basename "$c" .c)"
    case "$name" in
    *_tmpl)
        for bd in 8 16; do
            gcc "${flags[@]}" -DBITDEPTH="$bd" -c "$c" -o "$out/${name}_$bd.o"
            objs+=("$out/${name}_$bd.o")
        done
        ;;
    *)
        gcc "${flags[@]}" -c "$c" -o "$out/$name.o"
        objs+=("$out/$name.o")
        ;;
    esac
done
gcc "${objs[@]}" "$build/src/libdav1d.a" -lpthread -lm -o "$out/golden"
