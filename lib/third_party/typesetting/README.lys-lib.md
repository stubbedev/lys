# github.com/go-text/typesetting

- **Upstream:** github.com/go-text/typesetting v0.3.5, non-test sources
- **Licence:** BSD 3-Clause or Unlicense (`LICENSE`); `harfbuzz/LICENSE` for the HarfBuzz
  port
- **Used by:** `text`, `render`, `sysfont` and the toolkit
- **Packages:** `bidi`, `di`, `font`, `fontscan`, `harfbuzz`, `language`, `segmenter`,
  `shaping` and the ones they import

## Differences from upstream

Loading fonts:

- Glyph outlines, glyph variations and `post` names are decoded when asked for. A malformed
  glyph reads as one without outline.
- Font files are mapped, not read. A table read in place is never used as a buffer.
- `IsMonospace` accepts glyphs two or three cells wide.
- Bitmap index formats 2 and 5 read each glyph's own image.
- `fvar` instances are read at their record size. `Font.NamedInstances` and
  `Font.StyleName` give their names.
- CFF outlines leave out zero-length lines, as FreeType does.

Damaged fonts:

- Bad offsets in `cmap` format 4, `GDEF` and script lists fail the table instead of
  panicking.
- Long metrics are capped at the glyph count.
- Null coverage and class offsets read as empty tables.
- A script list decodes at most eight entries per byte, and at least 16384.

Finding fonts (`fontscan`):

- The system index is a mapped file, `font_index_v8.cache`. It is written only when a font
  or fontconfig file changed, through a rename.
- Without a writable cache directory, every start scans the fonts.
- `FONTCONFIG_PATH` is searched, then `/etc/fonts`.
- A missing include marked `ignore_missing` is not logged.
- Linked directories are walked, and an unreadable font is skipped.
- `AddFont` parses a font when a query first needs it. The font must stay readable.
- `Footprint.Aliases` holds every family name of a face.
- `StandIns` gives fontconfig's metric substitutes for a family.
- `FontMap.ResolveFaceForAny` finds one face for several characters.

Added for hinting and writing:

- `Face.AppendGlyphContours` gives a glyph's TrueType points as FreeType loads them.
- `harfbuzz/lys_layout.go` answers OpenType layout queries: script tags, lookups, their
  glyphs, and `Font.WouldSubstitute`.
- `Font.HasColorGlyphs` and `Font.NumGlyphs`.
- `WriteFont`, in place of `WriteTTF`, takes the flavor, aligns the tables and sums them
  correctly.

All packages:

- Float products are rounded before they are added.
- Shaping allocates less.
- Importing a package runs no code.
- Only Linux is supported.

## Tests

`LYS_TEST_DEJAVU_SANS` names the DejaVu Sans file some tests read. The dev shell sets it;
without it they skip.
