# Golden vectors from dav1d's C

The dav1d DSP packages are tested against dav1d 1.5.3's own C kernels. For
each package, a C harness under `<package>/testdata/harness` links
dav1d's C, built with assembly disabled. For every case it seeds an `Rng`,
generates the kernel's inputs from it, runs the kernel and writes one line:
the case's parameters, its seed, then the 32-bit digest (`fold`) of the
`Hash` of its inputs and of its outputs. The files are gzipped and
committed as `<package>/testdata/<family><bitdepth>.txt.gz`. The Go test
regenerates the inputs from the same seed with `dsptest.Rng`, checks
their digest, runs the Go kernel and compares the output digest. Nothing
here is built or run by the repository's build. The harnesses are used
only to regenerate the fixtures.

`dsptest.h` is the C side of `dsptest.Rng` and `dsptest.Hash`, and
`dsptest_main`, which runs a harness's generators for 8-, 10- and 12-bit
pictures. A harness that includes dav1d's `common/bitdepth.h` before it
also gets `hash_pixels`, which hashes `pixel`s as `dsptest.Pixels` does,
and `HBD(x)`, which passes `bitdepth_max` only to the 16-bit kernels. Every harness includes it, so they all stay byte-compatible with
the Go side. C leaves unsequenced the order of two `rng_*` calls in one
expression, an argument list or an initializer list, so a harness makes
every such call its own statement.

## Regenerating

Run from the repository root, with `$scratch` an empty directory outside
the repository:

```sh
src=$(nix build --no-link --print-out-paths nixpkgs#dav1d.src)   # dav1d 1.5.3
cp -r "$src" "$scratch/dav1d" && chmod -R u+w "$scratch/dav1d"
nix shell nixpkgs#meson nixpkgs#ninja -c sh -c "
  meson setup $scratch/build $scratch/dav1d -Denable_asm=false \
    -Denable_tools=false -Denable_tests=false -Ddefault_library=static \
    -Dbitdepths=8,16 --buildtype=release &&
  ninja -C $scratch/build"
pkg=lib/third_party/dav1d/internal/itx        # or .../ipred
mkdir "$scratch/out"
lib/third_party/dav1d/internal/dsptest/testdata/build.sh \
  "$pkg/testdata/harness" "$scratch/dav1d" "$scratch/build" "$scratch/out"
"$scratch/out/golden" "$scratch/out"
gzip -9 -n "$scratch"/out/*.txt
cp "$scratch"/out/*.txt.gz "$pkg/testdata/"
```

`build.sh` compiles each `*_tmpl.c` of the harness twice, with
`BITDEPTH=8` and with `BITDEPTH=16`, as dav1d compiles its templates. It
compiles every other `.c` once and links them all against `libdav1d.a`.
