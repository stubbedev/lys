# github.com/gen2brain/jxl

- **Upstream:** github.com/gen2brain/jxl v0.2.3, sources and assembly without tests
- **Licence:** BSD 3-Clause (`LICENSE`), with libjxl's patent grant (`PATENTS`)
- **Used by:** `desktop/imagedecode`, for JPEG XL pictures

## Differences from upstream

- Tables are built on first use, not when the program starts.
- Quantization tables and natural coefficient orders are computed when a block first uses
  them.
- `Register` registers the format with `image`; importing the package does not.
- Float products are rounded before they are added, except in the assembly.
- `Cos`, `Exp`, `Log`, `Log2`, `Pow`, `Cbrt` and `Hypot` come from `gomath`.

`decode_test.go` compares decodes with libjxl's samples of upstream's test streams, in
`testdata`.
