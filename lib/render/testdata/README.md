# Fixtures of render

Keep each licence file beside the files it covers.

| File | Source | Licence |
| --- | --- | --- |
| `Cantarell-Regular.ttf` | [google/fonts, ofl/cantarell](https://github.com/google/fonts/tree/main/ofl/cantarell) | OFL 1.1, `LICENSE-Cantarell.txt` |
| `NotoSansHebrew-Regular.ttf` | [notofonts/hebrew](https://github.com/notofonts/hebrew) | OFL 1.1, `LICENSE-NotoSansHebrew.txt` |
| `Quicksand-VF.ttf` | [google/fonts, ofl/quicksand](https://github.com/google/fonts/tree/main/ofl/quicksand) | OFL 1.1, `LICENSE-Quicksand.txt` |
| `color/twemoji_smiley-*.ttf`, `color/test_glyphs-glyf_colr_1.ttf` | [googlefonts/color-fonts](https://github.com/googlefonts/color-fonts) | Apache-2.0, `LICENSE-color-fonts.txt`; Twemoji artwork CC-BY 4.0, Twitter, Inc. and contributors |
| `color/BungeeColor-Regular.ttf` | [google/fonts, ofl/bungeecolor](https://github.com/google/fonts/tree/main/ofl/bungeecolor) | OFL 1.1, `LICENSE-BungeeColor.txt` |
| `images/*.webp` | golang.org/x/image v0.46.0's testdata | BSD, `LICENSE-x-image.txt` |

The fonts are complete and unmodified:

| Font | SHA-256 |
| --- | --- |
| Cantarell | `840a255779258a2b24b5e3d1f32a821ed641fdd5ef1e47c4dc180064db9ccfa1` |
| Noto Sans Hebrew | `cdefaf8efd47045f6820928eba84db5bed7557539328952b5f828315485e02ee` |
| Quicksand | `39c9b64223561f56aaff6062a6f04063c4fc86809ad6768722c06614d977e1cc` |

To update a font, replace the file, change its SHA-256 here, rewrite the goldens and review
the diff.

## Written by lys

| Files | Made by |
| --- | --- |
| `golden/` | `just goldens` |
| `bitmap/mono-strike.otb` | `UPDATE_GOLDEN=1 go test ./render`, a font with one black-and-white strike |
| `svgref/*.png` | `just svg-refs`, with rsvg-convert. `UPDATE_GOLDEN=1` never rewrites them |

rsvg-convert clips the children of a group one by one, so avoid overlapping clipped children
in an SVG fixture.
