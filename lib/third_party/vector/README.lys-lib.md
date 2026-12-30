# golang.org/x/image/vector

- **Upstream:** golang.org/x/image v0.47.0's `vector`, without tests and generator
- **Licence:** BSD 3-Clause (`LICENSE`)
- **Used by:** `render` and `third_party/rasterx`, for glyphs, clips and SVG paths

## Differences from upstream

- `QuadTo`, `CubeTo` and `lerp` round products before they are added, so curves flatten
  the same on every architecture.
- `Draw` paints a non-uniform source into an `*image.RGBA` in place, with the same result.
- Importing the package runs no code: `haveAccumulateSIMD` is a function.
