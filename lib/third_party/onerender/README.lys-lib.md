# recursiveai.org/go/onerender

- **Upstream:** recursiveai.org/go/onerender v1.5.0: the root package and `raster`,
  non-test sources
- **Licence:** MIT or Apache-2.0 (`LICENSE-MIT`, `LICENSE-APACHE`)
- **Used by:** `desktop/htmlview`, for HTML mail and previews

It reads HTML and CSS through `third_party/onehtml`.

## Options for the host

| Name | Effect |
| --- | --- |
| `Options.Whole` | Shows all of a page: fixed and sticky boxes scroll with it |
| `Options.NoMotion` | Shows a changed style at once, without animation |
| `Options.Pictures` | Takes every picture's size and pixels from the host. `Page.PicturesCame` and `Page.PictureDamage` handle late ones |
| `Options.HostCanvas` | Leaves a page without a background to the host's colour |
| `Options.HostControls` | Draws form controls in the host's style sheet |
| `Options.WordClaim` | How wide a breakable word may make a table column |
| `PaintOptions.Part` | Paints one part of the page |
| `PaintOptions.Selection` | The fill and ink of selected text |
| `PaintOptions.DevicePixelRatio` | Paints at another scale than the layout's |

With `Options.Pictures`, `@font-face` fonts and pictures in `shape-outside` do not load,
and an SVG document that contains pictures is not drawn.

## Differences from upstream

Fonts and text:

- Glyphs are drawn by `render`, with its hinting, caches and blending.
- A grapheme cluster is drawn from one font, as text or emoji as the cluster asks.
- A character no font has shows the missing-glyph shape; spaces, tabs and controls do not.
- `SystemFonts` describes the faces of a family, and only the matched one is opened.
- `SystemFonts.Default` and `Fonts.SetAlias` name the host's fonts.
- Text in Symbol, Wingdings or Webdings is drawn as the Unicode characters it looks like.
  Private use characters come only from the fonts the style names.
- An installed variable font has the full range of its axes.
- The bounds of a text run hold all of its ink.

Layout:

- A long word breaks before a forced line break too.
- Table borders and `align` follow the cascade, and `align` moves tables and pictures.
- `border-image` is read from its longhands.
- Bevelled borders use browsers' shades.
- The border of a `fieldset` stops for its legend.
- A missing picture's alternative text stands in a box of the picture's size.

Interaction:

- A hover, press or focus change restyles only the elements it can reach, and a change of
  colour lays nothing out. `Page.RepaintCount` counts repaints.
- `Page.Resize` keeps the page and its style options. `Page.ViewportState` and
  `Page.MediaState` tell which sizes share styles.
- Hit tests, selections and part paints search only what they touch. `Page.Under` and
  `Page.RangeRects` answer for the host.
- `Page.InkBottom` and `Page.PlainCanvas` tell where only the canvas shows.
- `Page.TrimWorkspace` and `Page.ReleaseWorkspace` give memory back.

Numbers:

- Float products are rounded before they are added, and `math`'s inexact functions come
  from `gomath`.
- Solid rectangles are filled by covered area, without a path.
- A number too large for its field is refused.

Memory:

- Styles, text runs, font instances and selection data are shared or reused between
  elements and paints.
- A repeated part finds free item ids past the 65536 of its owner.
