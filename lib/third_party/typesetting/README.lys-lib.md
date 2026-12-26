# github.com/go-text/typesetting v0.3.5, patched for lys-lib

A copy of github.com/go-text/typesetting v0.3.5 (BSD 3-Clause or
Unlicense, LICENSE; harfbuzz/LICENSE for the HarfBuzz port; v0.3.5 is
the latest release and upstream main parses fonts the same way as of
2026-10-29), its non-test sources (and harfbuzz's Ragel machines, the
source of the generated `ot_shape_*_machine.go`), carried as packages of
the lys-lib module and imported as
`github.com/stubbedev/lys/lib/third_party/typesetting/...`: `bidi`,
`di`, `font`, `font/cff`, `font/cff/interpreter`, `font/opentype`,
`font/opentype/tables`, `fontscan`, `harfbuzz`, `internal/unicodedata`,
`language`, `segmenter` and `shaping`, every package lys-lib and lys-ui
import directly or through those.

## Why it lives inside the module

As with `third_party/oksvg`: Go ignores a dependency's `replace`
directives, so a patched copy wired in through go.mod would reach
lys-lib's own builds and none of its consumers'. The fork has to cover
every package that names `font.Face`, since `render`, `text` and lys-ui
pass faces between `font`, `fontscan`, `shaping` and `harfbuzz`, and a
face from one copy is not a face of the other.

## Patches

Drop the copy once upstream carries every change below.

### Glyph outlines are decoded on demand

`font/opentype/tables/glyphs_glyf_src.go` (with `glyphs_glyf_gen.go`,
whose `ParseGlyph` moved to the source file) and `font/font.go`,
`glyphs.go`, `metrics.go`, `renderer.go`, `variations.go`: upstream's
`NewFont` decoded every `glyf` outline into `tables.Glyf` (`[]Glyph`
with parsed points) and kept the raw table the glyphs alias, about 3x a
TrueType file in heap per face (JetBrainsMono Nerd Font Regular, 2.53 MB:
8.9 MB per `Face`, 3.3 MB with this patch). `tables.Glyf` now holds
the raw table and the `loca` offsets: `Glyph` decodes one glyph when
the outline is asked for, and `Header` reads the 10-byte header that
unvaried extents need. Glyph
offsets are checked per glyph: upstream sliced out of range (a panic)
on a bad `loca` and dropped the whole table when one glyph failed to
parse; a malformed glyph now reads as one without outline, the others
are unaffected. Outlines are not cached: a glyph is decoded each time
its outline is asked for, which render's glyph atlas already caches.
Parsing the font above takes 0.8 ms instead of 12.5 ms.
Pinned by `font/opentype/tables/lys_glyf_test.go`,
`font/lys_glyf_test.go` (every glyph of DejaVu Sans: the header from
the raw bytes matches the decoded glyph) and
`font/lys_heap_test.go` (a DejaVu Sans `Face`, 3.5x its file upstream,
holds at most 1.6x).

### Glyph variations are decoded on demand

`font/opentype/tables/xvar_src.go` (with `xvar_gen.go`'s `ParseGvar`)
and `font/variations.go`: upstream's `NewFont` decoded the tuple
variations (headers, point numbers and deltas) of every glyph in `gvar`
up front, the bulk of a variable face's heap (Noto Sans Mono's variable
TTF, 1.69 MB: 6.5 MB per `Face`, 1.65 MB with this patch; Quicksand VF,
125 KB: 3.1x its file, 2.0x). `tables.Gvar` now holds the raw table, its
shared tuples and the per-glyph offsets: `GlyphVariationData` decodes one
glyph's headers when its outline or extents are asked for at
non-default coordinates, and the face decodes that glyph's point
numbers and deltas against the point count of the outline being varied.
Nothing is cached: render's glyph atlas already keeps drawn glyphs.
The offsets are checked at load, as upstream did; a glyph whose
variation data fails to decode now draws unvaried, where upstream
dropped `gvar` for every glyph, and a point number past the glyph's
points is rejected where upstream indexed out of range (a panic).
`Glyf.PointNumbersCount`, which only fed the eager decode, is gone.
Outlines, extents, advances and vertical origins of every glyph of the
93 variable faces of nixpkgs' noto-fonts, at each axis's minimum, 0.4 of
the way to it, and 0.7 of the way to and at its maximum, are identical
to the eager decode's.
Pinned by `font/opentype/tables/lys_gvar_test.go`, `font/lys_gvar_test.go`
(every glyph of `render/testdata/Quicksand-VF.ttf` at wght 300, 580 and
700: outline, extents and advance hash to what the eager decode gave)
and `font/lys_heap_test.go` (a Quicksand VF `Face` holds at most 2.2x
its file).

### post glyph names are decoded on lookup

`font/opentype/tables/post_src.go` and `font/post.go`, `font/font.go`:
upstream decoded every format 2.0 `post` name into a string at load
(0.23 MB of the font above, which now holds 3.0 MB per `Face`), for
`GlyphName`, which shaping and rendering never call.
`PostNames20.Strings` is now the raw Pascal string data; the first
`GlyphName` indexes it once (`sync.OnceValue`, a `Font` stays safe for
concurrent use) and each lookup decodes one name. An index past the
names or in the reserved 32768..65535 range names nothing; upstream
rejected the whole names table for either, and a truncated string table
took the underline metrics and `isFixedPitch` with it. Pinned by
`font/lys_post_test.go`, and by `font/lys_heap_test.go`'s budget, now
1.45x.

### IsMonospace accepts multiple-cell glyphs

`font/metadata.go`, `IsMonospace`: upstream called a font proportional
at its second distinct non-zero advance. Noto Sans Mono's hmtx has
advances 600 x3309, 1200 x241 and 1800 x9, so it failed (its OS/2
panose proportion is 9, monospaced; fontconfig 2.18 gives it generic
family monospace). A font is now monospace when every non-zero advance
past `.notdef` is about a whole multiple, up to 3, of the narrowest one:
fontconfig's dual-width rule (stubbedev/lys-lib#47) extended to
triple-width glyphs, still within upstream's 1/33 tolerance. Pinned by
`font/metadata_test.go`.

### The system index is written only when it changed

A start that found every font file up to date left the index alone only after
gzipping and rewriting it, so each application start paid a fifth of the scan's
CPU and raced other starts on the same file. Now it writes only when a file was
added, removed or rescanned, and through a rename. The directory search error
now wraps its cause.

### Font files are mapped, not read

A font's tables were parsed through pread on the open file, thousands of small
reads for a collection such as Inter.ttc. The scanner and loadFromDisk now map
the file: a scan unmaps it after the footprints, and a loaded face keeps it, as
its tables stay in place. The mappings, and the views of the index's records in
theirs, are `github.com/stubbedev/memory-go`'s: read-only for a font, private
for the index.

### The system font index is read in place

`fontscan/serialize.go`, `scan.go`, `scandir.go`, `fontmap.go`,
`fontconfig.go`, `footprint.go`, `rune_coverage.go`, `langset.go`:
upstream gzips a stream of length-prefixed records, so every start
gunzips it and allocates each path, family, rune set and script set,
then walks the font tree and parses a whole font to check that one
loads, after parsing all of fontconfig's XML. Format 8 is a flat file of
native-endian tables (`font_index_v8.cache`) mapped privately for the
life of the process: loading checks the header, a CRC-32 and every
offset, then points slices and strings into the mapping, one array of
`Footprint`s being the only table built. A rune set or script set the
faces of a family share is stored once, and a process that had to scan
keeps the index it built rather than the scan's own footprints, so it
shares them too. The mapping is writable and
private, so a caller editing a `RuneSet` in place gets what a heap copy
gave it. The file is only ever replaced by a rename, so a reader keeps
the file it mapped. Truncating it from outside faults, as with a mapped
font; see below for why that stays.

An index of another format, byte order or checksum, a truncated one and
one holding an offset out of range are errors that `refreshSystemFontsIndex`
logs and answers by rescanning and replacing the file. The previous
format's file is deleted when the new one is written.

The index also holds what decides whether it is current without a walk:
the directories walked, a stamp per font file and directory, and the
parse of the fontconfig configuration with the environment it applies
to and a stamp per file it read or looked for. A start stats those and
opens nothing unless one differs; `DefaultFontDirectories` itself still
parses. A stamp mixes mtime, size and inode, since a Nix store fixes
every mtime and an upgrade replaces a font at the same path; upstream
compared the mtime alone. A file whose mtime falls within 2 s of the
scan is stamped as never matching, since a coarse clock could hide its
next change, and a file that could not be read forces a walk each
start. `assertValid` runs only when the index changed, and unmaps what
it parsed. A failure to write the index, or no cache directory (a
system user with no home), is logged and scans on every start, where
upstream returned no fonts at all.

`SystemFonts` returns the shared table instead of a copy, and a
`FontMap`'s first footprints share it too.

Run by `sysfont.Weighted("sans-serif", ...)` on a warm index:

| faces | | before | after |
|---|---|---|---|
| 762 (this host) | time | 21.5 ms | 3.7 ms |
| | allocations | 111.7k | 31.3k |
| | bytes | 11.6 MB | 3.0 MB |
| 1485 in 1000 files (fixture) | time | 19.9 ms | 5.6 ms |
| | allocations | 120.1k | 32.3k |
| | bytes | 15.4 MB | 3.8 MB |
| | openat / getdents64 / read | 261 / 152 / 113 | 159 / 2 / 36 |

Loading the fixture's index alone: gunzip and decode 5.5 ms, 11575
allocations, 3.4 MB; mapped 0.26 ms, 10 allocations, 0.33 MB, for a file
of 618 KB instead of 147 KB. Reading it onto the heap instead of mapping
takes 0.45 ms and 0.95 MB, so it is mapped. Moving the `Footprint` table
off the heap saves about 100 us of a full GC at this size, not worth a
dependency here, so the table stays a plain slice. Pinned by
`fontscan/lys_index_test.go`, which fails if parsing allocates more for
2000 fonts than for 10.

A mapped index truncated in place from outside the process ends it with
SIGBUS at the next read of a lost page (tried: to 0 bytes and to half, and the
same for a mapped font). This is left as it is. fontscan only ever replaces the
file by a rename, as package managers do fonts, so only someone truncating a cache
file by hand under a running application gets there, and the next start finds the
wrong size, rescans and replaces the file. Reading the file onto the heap costs
every application 0.4 MB more for 0.15 ms more on this host's 404 KB index, and would
still leave the fonts, which cannot be copied, open to the same fault, so the process
gains no guarantee from it. Checking the file at load cannot help a truncation that
comes later. debug.SetPanicOnFault is per goroutine and needs a recover around every
read of a Footprint, in every caller. fontconfig maps its own caches the same way.
An in-place rewrite that keeps the length only gives wrong coverage: a slice's bounds
are the mapping's, so it stays memory safe.

### Products round the same on every architecture

`font/variations.go`, `font/glyphs.go`, `font/cff/charstring.go`,
`font/opentype/tables/`, `harfbuzz/font.go`: upstream's `a*b + c` on deltas, scales
and hinting may fuse into an FMA on arm64 and not on amd64, so a varied outline
differed by the last bit between them. An explicit conversion rounds each product
first, as the Go spec provides, and a varied font now hashes to the same outlines
everywhere. Pinned by `font/lys_gvar_test.go` and by `just no-fused`.

### FONTCONFIG_PATH is honoured

`fontscan/fontconfig.go`: upstream looked the variable up as `"$FONTCONFIG_PATH"`, with
the dollar sign, so it was never found and a relative `FONTCONFIG_FILE` or include
resolved in `/etc/fonts` alone. Its directories are now searched, empty entries skipped,
then `/etc/fonts`, which fontconfig also always searches last. Pinned by
`fontscan/lys_fontconfig_test.go`.

### An include that may be missing is passed over in silence

`fontscan/fontconfig.go`: upstream parsed `ignore_missing` and never read it, so every
`<include ignore_missing="yes">` that is not there (NixOS's `local.conf` and the user's
`~/.config/fontconfig/fonts.conf`) was logged at each start. As in fontconfig, only a
missing include without the mark is logged. Pinned by `fontscan/lys_fontconfig_test.go`.

### A table read in place is not a buffer

`font/opentype/reader.go`, `fontscan/scan.go`: a table of a `Mapped` font comes back as a
sub-slice of the font. Handing that back as the buffer for the next table, as
`font.Describe` and the scanner do, copied the next table over it: a write into the
font, a crash on a read-only mapping. Only a smaller table after a larger one did it,
which a scan's order mostly hid. A buffer inside the font now counts as none, and a
scan keeps no buffer past the file it mapped. Pinned by
`font/opentype/lys_mapped_test.go`.

### AddFont parses a font when a query needs it

`fontscan/fontmap.go`, `footprint.go`: upstream parsed each face and its coverage in
`AddFont`, so lys-ui's two embedded faces were parsed in every process that looked up
any font, nearly always to go unused. `AddFont` now reads the family and aspect, and
leaves the entry's coverage and face for the first query to reach it: a rune or language
check on that candidate, a query with a script, or the arbitrary last resort. The
entry keeps its place in the database, its order in `scriptMap` and its claim on the first
face, so what resolves does not change. A resource that is not a font is still refused
by `AddFont`; one whose tables are damaged is logged when reached and covers nothing,
where `AddFont` used to refuse it. The resource must stay readable. Pinned by
`fontscan/lys_lazy_test.go`, which compares answers with fonts parsed when added.

### The index holds every family name of a face

`fontscan/aliases.go`, `serialize.go`, `footprint.go`: fontscan files a face under one English
family record, so a family fontconfig knows by another record is unknown to it. lys-ui
looked for those by opening every font file and reading its `name` table, on the first
lookup of any family not installed. A scan now records them in `Footprint.Aliases`, read
in place from the index. Decoding `name` moved here from lys-ui. Pinned by
`fontscan/lys_aliases_test.go` and `fontscan/lys_index_test.go`.

Both, run by a fresh process's first lookup on a warm index, 762 faces on this
host, with every family, alias and generic at each weight and style resolving as before
(1460 lookups, same face):

| | | before | after |
|---|---|---|---|
| `sysfont.Weighted("sans-serif", ...)` | time | 4.3 ms | 3.4 ms |
| | allocations | 31.4k | 21.7k |
| | bytes | 3.0 MB | 2.4 MB |
| `sysfont.Weighted("No Such Family", ...)` | time | 18.4 ms | 3.4 ms |
| | allocations | 62.5k | 21.8k |
| | bytes | 6.4 MB | 2.4 MB |
| | openat / read / pread64 | 769 / 16083 / 762 | 7 / 5 / 0 |

Most of the 21.7k left is parsing the resolved face, chiefly its GDEF and GPOS.

### Linux only

`fontscan/fontmap_cache_android.go`, `fontmap_cache_tinygo.go` and
`fontmap_cache_other.go` are gone: the index's default directory is
`os.UserCacheDir`, in `cacheDir`. `fontDirectories` lists the Linux font
directories alone, where upstream switched on `runtime.GOOS` over Windows,
macOS, the BSDs, Android and iOS. lys runs on Linux only (DRM, memfd, logind,
PAM and udev throughout the module), so the other cases were never taken.

### Import path

Every source imports `github.com/stubbedev/lys/lib/third_party/typesetting`
in place of `github.com/go-text/typesetting`, and the copy has no
go.mod of its own. Upstream's tests (which read fonts from the separate
`go-text/typesetting-utils` module), testdata, `testutils`, CI files,
CODEOWNERS and READMEs are not carried. The heap and DejaVu tests read
the font `LYS_TEST_DEJAVU_SANS` names, which the dev shell sets, and
skip without it; the variable-font tests read render's
`testdata/Quicksand-VF.ttf`.

No initialisation: importing a package of the copy that lys-ui links runs no
code, which `TestImportingCostsNothing` pins in each (`testbuild.RequireNoInit`).
Upstream's `fontscan` normalized its substitution table in an `init` function
(56 KB and 3053 allocations in every program that links it), `harfbuzz` built
the 834-entry `arabicJoinings` map and the Windows-1256 fallback lookups,
`language` the `ScriptToLang` and `scriptToTag` maps, `font` its style, weight
and stretch name tables and a `strings.Replacer`, and every package-level tag
was a call. Here a tag written from four constant characters is the constant
expression `ot.Tag('a'<<24 | 'b'<<16 | 'c'<<8 | 'd')` wherever
`ot.NewTag('a', 'b', 'c', 'd')` or `ot.MustNewTag("abcd")` stood (the functions
remain, for bytes read from a font); `fontscan`'s table is normalized for the
first family looked up (`substitutions`); the joining map and the fallback
lookups are built for the first Arabic text (`arabicJoiningOf`,
`arabicWin1256GsubLookups`); `language.ScriptToLang` is a function over a map
built on first use, and `scriptToTag` a function; `font`'s name tables and
replacer are made on first use (`constNames`, `rp`); and the CFF interpreter
names `binary.BigEndian` where it had a variable for it.

## Verified against upstream

With the patches applied, upstream's v0.3.5 test suite passed (its
`glyf` tests adapted to the lazy table), and every glyph of the 789
faces in typesetting-utils, render/testdata and DejaVu Sans, plus 325
installed faces (Noto, JetBrainsMono Nerd Font), had the same name,
extents, outline and vertical origin as upstream's, variable fonts at
their default and at 0.7 on every axis.

### A glyph's TrueType contour points are exported

`font/renderer.go`: `Face.AppendGlyphContours` appends the `glyf` points
of a glyph, variations applied, with their on-curve and end-of-contour
flags, to a caller's buffer: the points `GlyphDataOutline` builds its
segments from, before implied on-curve midpoints are inserted. render's
autohinter, a port of FreeType's, analyses exactly the points FreeType's
loader yields, and those midpoints would add segments and change its
direction analysis. It is false for a CFF or CFF2 face and a glyph past
the table. The points are loaded as FreeType's TrueType loader loads an
unscaled glyph: varied points rounded to whole font units, and a
component's points put through its matrix in 16.16 fixed point with
each product rounded as `FT_MulFix` does, its varied offset rounded, and
a scaled offset multiplied by `FT_Hypot` of the matrix columns
(`FT_Vector_Length`'s CORDIC, ported); `GlyphDataOutline` keeps
upstream's float composition. `tables.AppendSimpleGlyphPoints` decodes a simple glyph's
points straight into the caller's slice, two passes over the flags and
no intermediate `SimpleGlyph`, and `font/glyphs.go` loads simple glyphs
through it into the phantom-padded buffer it returns, allocating the
composite loop guard only for a composite glyph; `AppendGlyphContours`
loads into a pooled buffer. A simple glyph's contours cost no
allocation where upstream took seven. Pinned by
`font/lys_contours_test.go` (every glyph of Quicksand VF: at the default
instance the contours build `GlyphDataOutline`'s segments, at three
varied weights every point is a whole font unit within one of it;
FT_MulFix rounding of a component matrix; the CORDIC length; appending
keeps the buffer's points and allocates nothing)
and `font/lys_gvar_test.go` (outlines unchanged).

### OpenType layout queries are exported

`harfbuzz/lys_layout.go`: what FreeType's autohinter asks HarfBuzz,
answered from the parsed tables: `AppendOTScriptTags`
(`hb_ot_tags_from_script_and_language` without a language, appending to
the caller's buffer), `CollectAllLookups` and `CollectFeatureLookups`
(`hb_ot_layout_collect_lookups` over every language system, feature
variations included), `CollectGSUBOutput` and `CollectGPOSInput`
(`hb_ot_layout_lookup_collect_glyphs`'s output and input sets, nested
contextual lookups followed to HarfBuzz 14's depth of 64, and its
`ClassDef` coverage quirk kept) and `Font.WouldSubstitute`
(`hb_ot_layout_lookup_would_substitute`). `font/opentype/tables` adds
`PairSet.SecondGlyphs` and `font` adds `Font.NumGlyphs`, the maxp glyph
count. `harfbuzz/ot_tag.go` maps `Hrkt` to `kana` as HarfBuzz 14 does.
render's autohinter uses them to give glyphs the styles FreeType gives
them and to build its accent table, which is what lets it match FreeType
built with HarfBuzz without loading libharfbuzz. Pinned by
`harfbuzz/lys_layout_test.go` against libharfbuzz 14 on six faces: every
script and feature collected from GSUB and GPOS, every lookup's glyphs,
and would-substitute for every glyph of every GSUB lookup.

### CFF drops zero-length lines as FreeType does

`font/cff/interpreter/charstrings.go`, `font/cff/charstring.go`: a line
to the current point is left out of the outline unless a `hintmask` came
right before it, as FreeType's CFF engine does, which keeps such lines
only as hint map boundaries; `cntrmask` no longer counts as a hint mask.
render's autohinter analyses the points FreeType loads, and a duplicate
point shifted every point after it. Pinned by
`font/cff/lys_charstring_test.go`.

### Shaping allocates less

`harfbuzz/ot_shape_normalize.go`, `buffer.go`: the normalization context
lives in the `Buffer` and calls the shaper's methods directly instead of
holding them as method values, which saves three allocations per shaped
run. `harfbuzz/ot_layout_gsubgpos.go`: a lookup subtable's accelerator
holds the subtable instead of a closure over it, one allocation fewer
per subtable for every `Font`.

### A face is found for a whole cluster

`fontscan/fontmap.go`, `rune_coverage.go`: `FontMap.ResolveFaceForAny` is
`ResolveFace` for several runes at once, so that a letter and its marks come
from one face (#1177), among the faces its caller accepts, so that an emoji
comes from an emoji font (#1174). It answers nil when no face has them all,
where `ResolveFace` hands out an arbitrary one. `font/font.go`:
`Font.HasColorGlyphs` tells an emoji font by `ColorTables`, which onerender
reads its own faces by too.

## Not patched

Loading tables as subslices of one buffer instead of per-table copies
does not pay for a heap-backed file: the file buffer would be kept whole
(a `Font` of the font above would hold 2.9 MB instead of 2.1 MB). It
pays only over an mmapped file (0.4 MB of heap per `Font`), which needs
a mapping that lives as long as the face and a file nobody truncates.

### The stand-ins of a family are asked for by name

`fontscan/standins.go`: `StandIns` gives the families fontconfig's rules put
in another's place for their metrics, without those only of the same generic
family, and that generic. `FontMap` applies the rules to a query as a whole,
which cannot tell Liberation Sans for Arial from any sans-serif font for it.
Pinned by `fontscan/lys_standins_test.go`.

### A directory linked into a font directory is walked

`fontscan/scandir.go`: `filepath.WalkDir` does not follow links, and a link to a
directory reached `consume` as a file. A Nix profile links each package's fonts
that way. Upstream's parse failed softly and those fonts went unindexed; here it is
walked, once whatever links to it, and so is a font root that is itself a link.
A file that is not regular is skipped, and one unreadable font is logged and
skipped instead of ending the scan.

### Fixed-size bitmap indexes read every glyph's own image

Not upstream yet (lys#760).

`font/bitmaps.go`: index format 5 cut glyph `i`'s image at
`(ImageSize+1)*i` instead of `ImageSize*(i+1)`, so glyph 0 had no image and
glyph `i` had `i` bytes. Index formats 2 and 5 also refused every image format
that carries its own metrics, so Terminus's `.otb` (index format 2, image
format 1), which FreeType reads, lost its whole bitmap table. Both formats now
share `parseFixedSizeImage`: an image format with metrics in its data is read
with them, one without takes the index's. `font/lys_bitmap_test.go` holds the
tests, over constructed EBLC and EBDT tables.

### fvar's named instances are read at their record size, and exported

Not upstream yet (lys#820).

`font/opentype/tables/xvar_src.go`: `Fvar` passed its axis count where
`parseInstances` takes the size of an instance record, so a one-axis
font's instances were read one byte apart and every coordinate past the
first instance was garbage, and the optional PostScript name ID was read
from the next record when a record has none. Each record is now read
within its declared `instanceSize`, and a size too small for the record's
coordinates fails the table, as HarfBuzz's sanitizer rejects it.
`font/font.go` keeps the records, and `font/lys_instances.go` adds
`Font.NamedInstances` (each instance's subfamily name and coordinates,
for Quick Look's specimen of a variable font) and `Font.StyleName` (the
subfamily that goes with `Describe`'s family). Pinned by
`font/opentype/tables/lys_fvar_test.go`, over constructed fvar tables,
and `font/lys_instances_test.go` (Quicksand VF's five instances by name
and weight; Cantarell Regular has none).

### Hostile layout and metrics tables fail instead of panicking or stalling

Not upstream yet (lys#820). Found by `render`'s `FuzzLoadFonts`, every
one a font Quick Look's specimen parses.

- `font/cmap.go`: a format 4 segment whose range offset points before
  `glyphIdArray` sliced at a negative index (a panic); it now fails the
  subtable. Pinned by `font/lys_cmap4_test.go`.
- `font/font.go`, `loadHVtmx`: an `hhea` or `vhea` with more long
  metrics than the font has glyphs asked for a negative number of side
  bearings (a panic); the long metrics are now capped at the glyph count,
  as HarfBuzz caps them, and a header with none for its glyphs leaves the
  direction without metrics, where `Advance` indexed the empty array.
  Pinned by `font/lys_hmtx_test.go`.
- `font/opentype/tables/ot_gdef_src.go`: a GDEF mark glyph sets or item
  variation store offset past the table sliced out of range (a panic); it
  now fails the table. Pinned by `font/opentype/tables/lys_gdef_test.go`.
- `font/opentype/tables/ot_layout_src.go`: scripts and language systems
  may share and overlap, so a 14 KB GSUB script list naming one
  1000-feature language system a million times decoded a billion feature
  indices (a fuzzed font held the loader for over a minute). A script
  list now decodes at most eight entries per byte, at least 16384, as
  HarfBuzz's sanitizer budgets its operations; none of the 1059 faces
  fontconfig listed on a development machine reaches it.
  Pinned by `font/opentype/tables/lys_scriptlist_test.go`.
- `font/opentype/tables/ot_gsub_gen.go`, `ot_gpos_gen.go`,
  `ot_gdef_gen.go`: a null coverage offset in a GSUB, GPOS or GDEF
  subtable left a nil `Coverage`, and a null class definition offset in a
  GSUB or GPOS subtable a nil `ClassDef`, which sanitizing and shaping
  called (a panic). They now read as HarfBuzz's Null tables: a coverage
  of no glyphs and a class definition that classes none. GDEF's own glyph
  and mark attachment class definitions stay nil when absent, as the
  shaper asks whether the font has them. Pinned by
  `font/opentype/tables/lys_nulloffset_test.go`.

### A written font is aligned, summed and of its own flavor

Not upstream yet (lys#820).

`font/opentype/writer.go`: `WriteTTF` wrote every font as a TrueType
one whatever outlines its tables held, laid each table directly after
the last with no four-byte alignment, summed a table whose length is not
a multiple of four over the wrong padding (and padded the caller's
slice in place when it had room), and filled the search fields of an
empty directory from log2(0). It is now `WriteFont`, taking the flavor
(`OpenType` for CFF outlines): each table starts on a four-byte
boundary, zero padded, its checksum sums a last partial word padded with
zeros without touching the caller's bytes, and the search fields come
from the table count's bit length. Quick Look writes a PostScript Type 1
font as an OpenType font with it. Pinned by
`font/opentype/lys_writer_test.go`.
