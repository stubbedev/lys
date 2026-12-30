# github.com/gen2brain/folio

- **Upstream:** github.com/gen2brain/folio v0.3.1, non-test sources and assembly
- **Licence:** Apache-2.0 (`LICENSE`); `NOTICE` names the work it carries from PDF.js,
  PDFium, tiny-skia and OpenJPEG
- **Used by:** `desktop/docrender`, for documents in previews and thumbnails;
  `desktop/imagedecode/confined` decodes JPEG 2000 with `jpx`
- **Packages:** `doc`, `font`, `gfx`, `html`, `jpx`, `pdf`, `raster`, `svg`, `syntax`

It parses untrusted files, so only the sandboxed `lys-docthumb` may link it. Tests hold
every other program to that.

## Kinds of file added

| File | Shows |
| --- | --- |
| Word 97–2003 (`.doc`) | Text, styles, lists, tables, pictures, shapes, notes, comments and tracked changes |
| Excel 97–2003 (`.xls`), Excel binary (`.xlsb`) | Sheets, laid out as `.xlsx` is; `.xls` pictures, not its shapes or charts |
| PowerPoint 97–2003 (`.ppt`) | Slides with backgrounds, shapes and text |
| OpenDocument text, spreadsheet, presentation, drawing | Pages, sheets or slides, packaged or flat |
| RTF and RTFD | Text, tables, pictures, footnotes, headers and footers |
| Pages, Numbers, Keynote | Their content, else the preview they carry |
| Safari web archives | The page, from the archive alone |
| Calendars (`.ics`) and contacts (`.vcf`) | Events; cards with photos |
| Link files (`.webloc`, `.url`, desktop entries) | The name and the address |
| Certificates and keys | Subject, issuer, validity and fingerprints; never key material |
| Property lists | Their XML |
| Metafiles (WMF, EMF) | The drawing |
| EPS | The preview it carries |

Not opened: encrypted Office 97–2003 files, Word 95 and older, Excel 5, and EPS files
without a preview.

## Differences from upstream

Workbooks:

- Cells wear their fonts, fills, borders, diagonals, alignment and theme colours.
- Number formats follow Excel's rules.
- Hyperlinks, notes, threaded comments, pictures and charts show.
- Conditional formatting draws, except rules by formula or time period.
- Pivot tables, slicers and form controls draw.
- Hidden sheets are left out.

Charts:

- Bar, line, area, pie, doughnut, scatter, bubble, radar, stock and surface charts draw
  from their cached values, with trendlines and error bars. 3D views are drawn flat.
- Waterfall, histogram, Pareto, funnel, box, treemap, sunburst and region map charts draw.

Presentations:

- Slides draw their background, master, layout, themed shapes, groups and connectors.
- Text takes its styles, bullets, spacing, links and shadows from the slide, layout and
  master.
- Tables take PowerPoint's built-in styles.

Word documents:

- Sections set the page size, margins, columns, borders, headers and footers.
- Fields, bookmarks, footnotes and endnotes work.
- Anchored drawings, shapes, groups, VML shapes and text boxes lie where Word puts them.
- Lists number as Word numbers them, and tabs go to their stops.
- Tables take their style's borders, shading and bands.
- Equations draw.
- Tracked changes and comments show with all markup.

HTML and CSS:

- `table-layout: fixed`, row heights, `white-space: pre`, `tab-size`, `overflow`, columns
  and `text-shadow` work.
- `-lys-tab-stops` and `-lys-tab-interval` set tab stops.
- Collapsed borders draw over cell backgrounds, and a box with a set height takes its room
  on a page.
- Tiles of a repeated background meet at whole pixels.
- A space between elements keeps the style of the element that holds it.
- A loose HTML file reads pictures and stylesheets from its own directory; nothing comes
  from the network.

Fonts:

- Embedded fonts of Word and PowerPoint files are read, obfuscated or compressed.
- A Type 1 or CFF font finds a glyph by every name the Adobe Glyph List gives it.
- `SearchSystemDirs` replaces the font directories. Test binaries search none.
- Noto Sans for Greek and Cyrillic, and Noto Sans Hebrew, are included (OFL 1.1,
  `font/fallback/OFL.txt`).

Colour and numbers:

- ICC profiles are read by `lib/icc`, tables too.
- The JPEG 2000 decoder is its own package, `jpx`, with a limit the caller sets.
- Float products are rounded before they are added, and `math`'s inexact functions come
  from `gomath`.
