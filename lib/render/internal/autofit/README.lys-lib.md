# FreeType's light autohinter

A Go port of FreeType's auto-fitter as it runs for `FT_LOAD_TARGET_LIGHT`, the
`hintslight` of GTK and Qt.

- **Upstream:** FreeType 2.14.3, `src/autofit`
- **Licence:** FreeType Project License (`LICENSE`)
- **Used by:** `render`

Portions of this software are copyright © 2026 The FreeType Project
(https://freetype.org). All rights reserved.

| Writing system | Hinting |
| --- | --- |
| Latin | Vertical only, with blue zones, x-height scaling and accent separation |
| CJK | Both axes; also for glyphs no script covers |
| Indic | As CJK, without blue zones |

| File | FreeType source |
| --- | --- |
| `fixed.go` | `FT_MulFix`, `FT_DivFix`, `FT_MulDiv`, `ft_corner_is_flat` (`base/ftcalc.c`) |
| `hints.go` | `afhints.c`, `FT_Outline_Get_Orientation` (`base/ftoutln.c`) |
| `metrics.go` | `af_latin_metrics_init_widths`, `af_latin_metrics_init_blues` (`aflatin.c`) |
| `latin.go` | segments, links, edges, blue edges and edge hinting (`aflatin.c`) |
| `adjust.go` | tilde stretching and vertical separation (`aflatin.c`, `afadjust.c`) |
| `cjk.go` | the CJK and Indic writing systems (`afcjk.c`, `afindic.c`), run on both axes by transposing the hint points |
| `face.go` | style coverage (`afglobal.c`), metric scaling and `af_latin_hints_apply` |
| `layout.go` | the HarfBuzz side of `afshaper.c` (OpenType feature coverage of styles, shaping of the blue and standard character clusters), `afgsub.c` and the GSUB half of `af_reverse_character_map_new` (`afadjust.c`) |
| `fthash.go` | `FT_Hash` for numbers (`base/fthash.c`), whose bucket order decides which character a substituted glyph inherits |
| `tables.go` | `afranges.c`, `afblue.c`, `afscript.h` (with each script's HarfBuzz script and hinting direction), `afstyles.h` (with each style's OpenType feature), `afadjust.c`'s database, extracted unchanged |

## Differences from upstream

- `third_party/typesetting/harfbuzz` answers what FreeType asks HarfBuzz, always for the
  language `c`.
- HarfBuzz's limits on what one lookup visits are left out.
- Horizontal Latin hinting, stem snapping, stem darkening, and the monochrome and LCD modes
  are left out.
- FreeType's quirks are kept, so hinted points are identical to FreeType's.
