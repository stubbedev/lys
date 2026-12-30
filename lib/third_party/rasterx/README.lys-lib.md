# github.com/srwiley/rasterx

- **Upstream:** github.com/srwiley/rasterx v0.0.0-20220730225603-2ab79fcdd4ef, non-test
  sources
- **Licence:** BSD 3-Clause (`LICENSE`)
- **Used by:** `render` and `third_party/oksvg`, for strokes, dashes and transforms

## Differences from upstream

- Float products are rounded before they are added, for the same pixels on every
  architecture.
- `ColorFunc` returns `color.NRGBA`, so a gradient pixel allocates nothing.
- `ColorFuncImage` and `ClipImage` answer `RGBA64At` from the gradient, not from the
  uniform colour behind it.
- `third_party/vector` replaces golang.org/x/image/vector.
