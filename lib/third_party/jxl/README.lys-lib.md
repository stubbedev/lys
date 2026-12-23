# github.com/gen2brain/jxl v0.2.3, patched for lys

A copy of github.com/gen2brain/jxl v0.2.3 (BSD 3-Clause, LICENSE, with
libjxl's patent grant, PATENTS), its sources and assembly without its
tests, imported as `github.com/stubbedev/lys/lib/third_party/jxl`.
`desktop/imagedecode` decodes JPEG XL pictures through it, and its tests
encode theirs.

## Why it lives inside the module

As with `third_party/oksvg`: Go ignores a dependency's `replace`
directives. Upstream builds every table it may need when a program that
links it starts: the 17 library quantization tables, the 13 natural
coefficient orders, the Brotli commands and the transforms' constants, 2
MB on the heap of every lys program that opens a picture, one that never
meets a JPEG XL file too (#1044). v0.2.3, the newest release, still does.

## Patches

Drop the copy once upstream carries every change below.

### Nothing built at start

- `tables.go`: `table` is a slice its first use builds, once for every
  goroutine. `setupKernels` picks the CPU's kernels and fills the small
  constants, `setupEncoder` those only an encode reads.
  `newDecoder`, `newBytesDecoder` and `Encode` call them first;
  `DecodeConfig` needs neither.
- `quantweights.go`, `vardct_write.go`: a library quantization table is
  computed when a block first uses it. A frame's `dequantMatrices` holds
  only the tables it carries itself, nil for the library's.
- `transform.go`, `vardct.go`, `vardct_write.go`, `encoder.go`: a natural
  order is computed when a block first uses its shape. `coeffOrders`
  holds only the orders a pass permutes, nil for the natural ones.
- `brotli.go`: the command table is built by the first Brotli stream.
- `dct.go`, `dsp.go`, `dsp_amd64.go`, `encoder.go`, `histogram_write.go`:
  package variables and `init` functions that computed constants are
  functions the setups call.
- `jxl.go`: `Register` registers the format with `image`, which upstream
  does in `init`.

### No fused multiply-add

Every file: a float product that reaches an addition or a subtraction is
wrapped in a conversion to its own type, `float32(x*y) + z`, as
`ci/fusefix` rewrites it, so arm64 rounds the product as amd64 does.
Where the product meets the addition only once a call is inlined
(`idct4`, `point.mul`, `point.div`, `quantFieldScale`), the conversion is
in the callee by hand. The assembly is upstream's.

### No architecture-dependent math

Every file: `Cos`, `Exp`, `Log`, `Log2`, `Pow`, `Cbrt` and `Hypot` are
called from `third_party/gomath`, not `math`, as `lib/.golangci.yml`'s
forbidigo requires of every fork.

`decode_test.go` compares decodes, the first of them from several
goroutines at once, with libjxl's own samples of upstream's test streams
(`testdata/`), and holds the package to no initialisation. Upstream's own
tests, given a `setupEncoder` before they start and the accessors in
place of the table variables they name, pass against the copy, with the
assembly and its stream references with `noasm` too.
