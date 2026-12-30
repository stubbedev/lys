# github.com/srwiley/oksvg

- **Upstream:** github.com/srwiley/oksvg v0.0.0-20221011165216-be6e8873101c, non-test
  sources
- **Licence:** BSD 3-Clause (`LICENSE`)
- **Used by:** `render`, for SVG icons and OT-SVG glyphs

## Differences from upstream

- Stroke width, dash array and dash offset scale with the transform
  ([pull request](https://github.com/srwiley/oksvg/pull/54)).
- `stroke-width` defaults to 1 and `stroke-linejoin` to miter, as in SVG
  ([pull request](https://github.com/srwiley/oksvg/pull/55)).
- `userSpaceOnUse` gradients follow the path's transform
  ([pull request](https://github.com/srwiley/oksvg/pull/56)). A radial gradient under a
  rotation or skew stays inexact.
- Float products are rounded before they are added.
- `third_party/rasterx` replaces github.com/srwiley/rasterx.
- Importing the package runs no code: `drawFunc` is a switch, and `DefaultStyle` a function.
- `ReadIconStream` reads UTF-8 documents only.
- `SvgPath.Stroked` and `SvgPath.Transform` are exported.
