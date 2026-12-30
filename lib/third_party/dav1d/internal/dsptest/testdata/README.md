# Golden vectors from dav1d's C

The dav1d DSP packages are tested against the C kernels of dav1d 1.5.3, built without
assembly. Each package keeps its results in `testdata/<family><bitdepth>.txt.gz`, written by
the C harness in its `testdata/harness`.

A line holds a case's parameters, its seed, and the digests of its inputs and outputs. The
Go test draws the same inputs from the seed and compares both digests.

## Regenerating

Run from the repository root, with `$scratch` an empty directory outside it:

```sh
src=$(nix build --no-link --print-out-paths nixpkgs#dav1d.src)   # dav1d 1.5.3
cp -r "$src" "$scratch/dav1d" && chmod -R u+w "$scratch/dav1d"
nix shell nixpkgs#meson nixpkgs#ninja -c sh -c "
  meson setup $scratch/build $scratch/dav1d -Denable_asm=false \
    -Denable_tools=false -Denable_tests=false -Ddefault_library=static \
    -Dbitdepths=8,16 --buildtype=release &&
  ninja -C $scratch/build"
pkg=lib/third_party/dav1d/internal/itx        # the package
mkdir "$scratch/out"
lib/third_party/dav1d/internal/dsptest/testdata/build.sh \
  "$pkg/testdata/harness" "$scratch/dav1d" "$scratch/build" "$scratch/out"
"$scratch/out/golden" "$scratch/out"
gzip -9 -n "$scratch"/out/*.txt
cp "$scratch"/out/*.txt.gz "$pkg/testdata/"
```

`build.sh` compiles each `*_tmpl.c` of the harness for 8 and for 16 bits, and links it with
`libdav1d.a`.

## Writing a harness

- Include `dsptest.h`, the C side of `dsptest.Rng` and `dsptest.Hash`. Its `dsptest_main`
  runs the generators for 8, 10 and 12 bits.
- Include dav1d's `common/bitdepth.h` before it to get `hash_pixels` and `HBD(x)`, which
  passes `bitdepth_max` to the 16-bit kernels only.
- Make every `rng_*` call its own statement: C does not order two calls in one expression.
