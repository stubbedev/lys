# github.com/gen2brain/folio v0.3.1, patched for lys

A copy of github.com/gen2brain/folio v0.3.1 (Apache License 2.0,
LICENSE; NOTICE names the work it carries from PDF.js, PDFium,
tiny-skia and OpenJPEG), its non-test sources and assembly, carried as
packages of the lys module and imported as
`github.com/stubbedev/lys/lib/third_party/folio/...`: `doc`, `font`,
`gfx`, `html`, `jpx`, `pdf`, `raster`, `svg` and `syntax`, every
package `desktop/docrender` imports directly or through those, and
`jpx`, which `desktop/imagedecode/confined` decodes JPEG 2000
pictures with.

It parses untrusted documents, so only `lys-docthumb` links it, in the
sandboxed, memory-capped helper `desktop/dochelper` runs;
`dochelper.LinksRenderer` reads a binary's function table for its
packages, and the tests of the helper, the thumbnailer and lys-viewer
hold every other program to linking none of them.

## Why it lives inside the module

As with `third_party/oksvg`: Go ignores a dependency's `replace`
directives, and Quick Look's fidelity work (#820) changes folio's
OOXML readers throughout. The fork covers every package that names
`gfx.Device` or `html.Document`, since `doc` hands both between them.

## Patches

Drop the copy once upstream carries every change below.

### No fused multiply-add

Every package: a float product, and a float quotient by a constant
(which the compiler turns into a product), is wrapped in a conversion
to its own type, as is the result of `*=` and of `/=` by a constant.
The Go specification lets a compiler fuse a product with an addition
into one instruction, which arm64 does and amd64 does not, so a page
drew differently on the two; a conversion rounds the product and
prevents the fusion. `no-fused` holds the copy to none, as it does the
rest of lys. The conversions were made mechanically over the typed
syntax tree and change no result on amd64.

### No architecture-dependent math

Every package: `Sin`, `Cos`, `Sincos`, `Tan`, `Atan`, `Atan2`, `Asin`,
`Acos`, `Exp`, `Exp2`, `Log`, `Log2`, `Log10`, `Pow`, `Cbrt`, `Hypot`,
`Erf` and `Erfc` are called from `third_party/gomath`, not `math`.
`math`'s portable code is fused on arm64, and some of it is assembly on
amd64, so its results differ between the two: an SVG arc, flattened
through `math.Cos` and `math.Sin`, moved 106 pixels of a sunburst
chart's golden on arm64. `gomath` gives the same bits everywhere. Its
results equal `math`'s on amd64 but for `Exp`, `Pow` and `Erfc` (blurs,
lighting, PDF functions), by the last bits. `lib/.golangci.yml` exempts
`third_party/` from every linter but forbidigo, which holds every fork
in the module to this rule.

### A workbook's hyperlinks are links

`html/xlsx.go`, `html/xlsxlink.go`: upstream wrote a cell's value and
nothing of where it leads. A sheet's `<hyperlinks>` now put an anchor
on each cell they cover (ranges cell by cell, at most `xlsxMaxLinked`
a sheet): an external relationship's address, with the location as its
fragment when both are given, or the place a location names. So does
a `HYPERLINK` formula whose first argument is a literal (`"#..."` for a
place in the workbook). A place (`Sheet!A1`, `'My sheet'!$B$3:$C$4`, a
cell of the same sheet, or a name `definedNames` gives) leads to the
row it starts in, every row of a sheet's page carrying the id
`r<number>`; a place on a sheet the workbook does not have is no link.
Links take Excel's hyperlink colour, `#0563c1`.

### A sheet wears its cells' styles

`html/xlsx.go`, `html/xlsxstyle.go`, `html/ooxmltheme.go`: upstream
drew every cell in a fixed `1px solid #bbb` grid with only RGB fonts
and solid RGB fills. Now theme colours (from the workbook's theme
part, with SpreadsheetML's tint) and palette colours (the default
indexed palette or the workbook's own) resolve everywhere; fonts take
bold, italic, underline, strike-through, superscript and subscript and
theme fonts; pattern fills draw as tiled pictures in their two colours
and gradient fills as stretched ones; each side of a border takes its
style, width and colour, and sides without one keep a thinner gridline
only where the sheet shows gridlines; alignment covers horizontal
(General aligning by the value's kind), vertical, wrapping, indent and
vertical text; rich text runs keep their own fonts; a sheet's
default and custom row heights and column widths hold, hidden rows and
columns are left out (spans shortened to match), and the rows a part
skips are laid out empty. `ooxmlTheme` is shared with the other OOXML
readers.

### Number formats are Excel's

`html/xlsxnum.go`: upstream wrote only a format's first section's
decimals, grouping, percent and leading literal, and dates through a
time layout. A format code is now parsed into its sections (positive,
negative, zero, text, or by condition), with colours (`[Red]`,
`[Color N]`), currency and locale codes, literals, `_` spacing and `*`
fills, digit placeholders (`0 # ?`, grouping, trailing-comma scaling),
percentages, scientific and engineering notation, fractions (fixed or
best denominators), dates and times (month and day names, `AM/PM`,
`A/P`, sub-seconds) and elapsed time (`[h] [mm] [ss]`); General writes
as Excel's, and the text section writes text.

### Tables lay out fixed, keep row heights and do not wrap pre

`html/table.go`, `html/css_value.go`, `html/layout.go`:
`table-layout: fixed` sizes a table's columns by its first row alone;
a row's `height` is the least it takes; and `white-space: pre` no
longer breaks lines where the text has none, as CSS has it.

### A collapsed table's borders draw over its cells, and cells draw their diagonals

`html/draw.go`: a table whose cells share their borders painted them
before its cells, so a cell's background covered the border it shares
with its neighbour; CSS paints them over the cells' backgrounds, and
now so does folio. `html/xlsxstyle.go`, `html/xlsx.go`: a border's
diagonals (`diagonalUp`, `diagonalDown`) draw, in their style's width,
dash and colour, over the cell's fill in a picture the cell's own size.

### A sheet's notes and threaded comments show

`html/xlsxnote.go`, `html/xlsx.go`, `html/xlsxstyle.go`: upstream
dropped a sheet's comments. A sheet's threaded comments (their authors
from the workbook's people) and the legacy notes on cells no thread is
on (Excel writes a legacy copy of every thread) are listed under its
table in the order of their cells, each by its cell, every reply by its
author; a cell with a note carries Excel's red marker in its top right
corner, drawn with its fill and diagonals in the cell's picture, and
the cells and rows a note falls on are laid out even where the part
leaves them out. `ooxml.targetsOfType` finds a part's related parts by
type, in the order of their identifiers.

### Conditional formatting draws

`html/xlsxcf.go`, `html/xlsx.go`, `html/xlsxstyle.go`: upstream
ignored a sheet's conditional formatting. Its rules now apply in
priority order, a rule taking only what no rule before it set and
`stopIfTrue` ending a cell's rules: two- and three-colour scales,
data bars (drawn in the cell's picture), Excel's icon sets (drawn as
small pictures before the value), and rules by value (`cellIs` against
numbers, texts or cell references), text, blanks, errors, rank
(`top10`), average (with standard deviations) and duplicates, each
dressing its cells in the font and fill of its differential format.
Thresholds take min, max, numbers, percents and percentiles
(interpolated as PERCENTILE.INC). Rules by formula and by time period
are not evaluated. A row's cells are laid out in the order of their
columns, whatever order the part writes them in.

### Pivot tables, form controls and slicers

`html/xlsxtable.go`, `html/pivotstyles.xml`: a pivot table's cached
values take its pivot table style, the built-in ones from ECMA-376's
presets: its header rows, row headers, grand totals and stripes (its
column stripes from its first data column), its subtotal rows and
columns, row and column subheadings and blank rows by the level of
the field they belong to (`rowItems`, `colItems`), and its page
fields' labels and values above it. `html/xlsxcontrol.go`: a sheet's
form controls (check boxes, option buttons, buttons, drop-downs,
lists, group boxes, labels, spin buttons, scroll bars, edit boxes)
draw in their state, from their `ctrlProp` parts or their legacy
drawing alone, labelled in the fonts their legacy drawing gives each
run. `html/xlsxslicer.go`: a pivot table's slicer draws from its
cache: its caption and its items, in the cache's order and named by
the pivot cache's field, the selected ones filled and those with no
data greyed, in its built-in style's colours (a workbook's own slicer
style draws in the first light one). A table's slicer, whose items
its cache does not keep, draws Excel's fallback.

### A sheet's pictures lie where they are anchored

`html/xlsxdrawing.go`, `html/xlsx.go`: upstream ignored a sheet's
drawing part. Its pictures now lie over the sheet's table where their
anchors put them (between two cells, from a cell at a size, or at a
place), at the anchor's size, each a link where its `hlinkClick`
carries one (out of the workbook, or to a place in it). The workbook's
media are served as parts of the document. Charts, shapes and groups
are later patches. `xnode.content` reads an element's text whether or
not the element is there.

### Charts draw from their cached values

`html/chart.go`, `html/ooxmltheme.go`, `html/xlsxdrawing.go`: upstream
drew no chart. A DrawingML chart part (`c:chartSpace`) is now drawn as
an SVG picture from the values its series cache: bar and column charts
(clustered, stacked, percent stacked; horizontal bars with the first
category at the bottom), line charts (markers, a blank breaking the
line unless the chart spans blanks), area charts (stacked, percent
stacked, edge to edge on a `midCat` axis), pie and doughnut charts,
scatter charts (points joined unless their line is off), bubble charts
(areas standing for sizes) and radar charts (standard, marker, filled),
stock charts (high-low lines, up and down bars, or a tick at the
close), bar of pie and pie of pie (split by position, value, percentage
or by name), surface charts seen from above in bands as Excel's contour
draws them, trendlines (linear, exponential, logarithmic, polynomial,
power, moving average; fitted by least squares as Excel fits them,
reaching forward and back, the axes widened to show it), error bars
(x and y; fixed, percentage, standard deviation about the mean,
standard error, custom; both sides, plus or minus; capped or not, the
axes widened to show them), logarithmic value axes and date category
axes in their formats,
each with its title, value axis (round ticks, its bounds, number format
and gridlines; a plot naming a second value axis is measured by it, its
labels on the far side, so combination charts draw), category labels, data labels and legend, coloured by
the series' own fills or the theme's accents cycled as Office cycles
them. DrawingML colours (`srgbClr`, `schemeClr`, `sysClr`, `prstClr`
with `lumMod`, `lumOff`, `tint`, `shade`, `alpha`) are read once for
every format. A sheet's charts lie where their anchors put them. The
renderer is shared: a Word document's charts draw inline at their
extent, and a slide's at their frame, each in its document's theme (a
slide's through its layout's master); 3D views are drawn flat.

### Office 2016 charts draw from their data

`html/chartex.go`, `html/xlsxdrawing.go`: a chartex part
(`cx:chartSpace`) draws from the data it keeps: waterfalls (subtotals,
connectors, increase, decrease and total colours), histograms (bin
size, bin count or Scott's rule; underflow and overflow bins; bins
closed as the part says) and Pareto charts (sorted, the cumulative
percentage on a second axis), funnels, box and whisker plots (exclusive
or inclusive quartiles, mean, whiskers to 1.5 box lengths, outliers),
treemaps (squarified) and sunbursts, and region maps (`html/regionmap.go`)
as choropleths from the geography their cache keeps in the clear
(`cx:clear`, its polygons in Bing's Point Compression Algorithm). A
drawing's `mc:AlternateContent` stands for its Choice, so the chartex
anchor Office writes beside its fallback picture draws; where the
Choice draws nothing (a region map cached only in Bing's unpublished
binary form), its Fallback draws instead.

### A slide draws its background, its master's shapes and its themed shapes

`html/pptx.go`, `html/dmlshape.go`, `html/ooxmltheme.go`: upstream drew
a slide's text and pictures only. A slide now draws its background (its
own, its layout's or its master's: a solid or gradient fill, a picture,
or the theme's background style a `bgRef` names in its colour), then
the shapes its master and layout carry outside placeholders (unless
`showMasterSp` turns them off), then its own. A shape draws its
geometry (rectangle, rounded rectangle, ellipse so far) filled and
outlined from its properties or, through its style's references, from
the theme's fill and line styles in the reference's colour, as a
picture behind its text. Colours resolve through the master's colour
map and a slide's override of it; text defaults to the theme's body
font and its style's font colour. The theme now keeps its format
scheme. `html/box.go`: a picture set `display: block` lays out as a
block, without the line's descent under it, which had pushed a shape at
a slide's foot onto a page of its own.

### Slide text casts its shadows

`html/pptxtext.go`, `html/dmleffect.go`, `html/css_value.go`,
`html/draw.go`: a run's outer or preset shadow (`a:effectLst`) is
carried onto its text as CSS `text-shadow`, its offset, blur and colour,
and drawn behind the run's glyphs as a blurred coverage mask so text
extraction keeps only the run once.

### Slide tables take PowerPoint's built-in table styles

`html/pptxtable.go`, `html/pptxtablestyles.xml`, `html/ooxmltheme.go`:
a table naming a style its presentation does not define, by id in
`a:tableStyleId` or as the `tblStyleLst` default, takes PowerPoint's
built-in style of that id: the fifteen base styles of [MS-OE376] Part 4
§5.1.6.10, and the 59 it derives from them by swapping one scheme
colour for another in their cell styles (`tcStyle`, never the text's),
Dark Style 2's header row on its own accent and its total row's top
line kept. A presentation's own definition of an id wins; an id neither
defines draws the grid. A table style's fill keeps its opacity, and a
compound line (`cmpd`) draws double.

### The font search can leave the machine's fonts out

`font/system.go`: `SearchSystemDirs` replaces the directories the font
search looks in for the system's fonts (none for nil). The `html`
package's tests call it with nil, so their goldens draw text in the
bundled faces on every host: a CI runner with `/usr/share/fonts` drew
the chart labels in DejaVu Sans and failed two goldens.

### Shapes draw their geometry, turned, grouped and connected

`html/dmlgeom.go`, `html/dmlshape.go`, `html/pptx.go`: a custom
geometry (`custGeom`) evaluates its guides with every formula of
ECMA-376 20.1.10.29 and draws its paths (moves, lines, arcs, cubic and
quadratic curves, unfilled or unstroked paths); the preset geometries
Office draws most are written out from their definitions (rectangles
rounded and snipped, ellipses, triangles, parallelograms, trapezoids,
regular polygons, stars of 4 to 32 points, block arrows, chevrons,
callouts, cans, cubes, frames, donuts, hearts, lightning, arcs, pies,
chords, block arcs, brackets, folded corners, plaques, the flowchart
shapes and the straight, bent and curved connectors); other presets
draw as their box. A shape turns by its `rot` and flips about its
centre, its picture widened to cover it; a group's children lie where
its transform (`chOff`, `chExt` onto `off`, `ext`) puts them;
connectors (`cxnSp`) draw, and a line's ends carry their arrowheads.

### A slide's text takes its styles, bullets, spacing and links

`html/pptxtext.go`, `html/pptx.go`, `html/link.go`: upstream took a
placeholder's size, alignment and boldness from its layout and nothing
more. A slide's text now cascades as PowerPoint's does: the paragraph
and run, the shape's list style, its placeholder's on the layout and
the master, the master's title, body or other text style, and the
presentation's default text style, level by level. Paragraphs take
their alignment, margins, hanging indents, line spacing and spacing
before and after (shrunk by `normAutofit`), and their bullets:
characters in their font, colour and size (symbol fonts' bullets drawn
as pictures of what they show), or numbers in every autonumbering
scheme, counted by level. Runs take their size (scaled by autofit),
weight, slant, underline, strike-through, colour, theme font, baseline
and capitals. A text box is inset, anchored (top, middle, bottom),
written vertically and kept unwrapped as its body properties say.
Clicks link: a run, a shape or a picture out of the presentation, to a
slide of it, or to the first, last, next or previous slide; linked runs
take the theme's hyperlink colour. A picture laid out as a block inside
an anchor is a link of the page. Font families fall back to a sans-serif
face, as Office substitutes.

### A box given a height takes its room on a page

`html/layout.go`: a block taller than what it holds (its `height`, or a
minimum height) gave its empty room no part of a page, so a page's
breaks never counted it and a slide with nothing on it but its
background laid out as no page at all. That room now paginates as
content does.

### A Word document's pages carry their headers, footers and fields

`html/running.go`, `html/page.go`, `html/html.go`, `html/docx.go`,
`html/docxfield.go`: a page can now be set up with a margin on each side
(`LayoutOptions.Margins`), as a Word section sets it up, and a document
can repeat headers and footers on its pages (`runningMatter`): laid out
across the column at their distances from the page's edges, the first
page and even pages taking their own where the section says so, the page
number and count filled in on each page. A Word document's section
gives its page size, margins, headers and footers. Its fields work:
`HYPERLINK` (out, or to a bookmark with `\l`), `REF`, `PAGEREF` and
`NOTEREF` with `\h` link to their bookmarks (drawn as plain text, as
Word draws them), `PAGE`, `NUMPAGES` and `SECTIONPAGES` in a header or
footer show the page's own numbers, every other field shows the result
the document caches, and a field's instruction is never shown; simple
fields (`fldSimple`) too. A page break (`w:br type="page"`) breaks the
page, the paragraph carrying over it. Headers, footers and their
pictures name the relationships of their own parts.

A Word document's body is a part per section (a paragraph's `sectPr`
ends one, the body's last ends the last), each laid out on the page
its section sets up (`laidPart.opt`, read through `Page.options`), with
the headers and footers it names, carrying on those of the section
before for any kind it does not name. `w:evenAndOddHeaders` in
`settings.xml` gives even pages their own, blank where a section has
none; `w:pgNumType start` restarts the count (`countPages`), and
`SECTIONPAGES` is the section's page count. A link to a bookmark leads
to the section's part it is in. Headers and footers read with the
page's text (`Page.Text`, and `StructuredText` through `Run`) and their
links are the page's (`Page.Links`), where they are drawn.

### A Word document's anchored drawings lie where they are anchored

`html/docxanchor.go`, `html/docx.go`, `html/docxfield.go`,
`html/running.go`, `html/page.go`, `html/link.go`, `html/ooxml.go`: a
drawing a `wp:anchor` places is positioned against the area its
`positionH` and `positionV` name on its section's page (offset, share or
alignment), as its wrapping says: beside the text (`wrapSquare`,
`wrapTight`, `wrapThrough`) a float on the side of the column it lies
on, above and below it (`wrapTopAndBottom`) a block, and not at all
(`wrapNone`) placed absolutely: against its paragraph where its vertical
position is the paragraph's or line's, else pinned to the page its
paragraph lands on (`pin`), under the text for `behindDoc`; from a
header or footer, on every page that shows it. A hidden drawing is not
drawn. Headers, footers and pins are one list of laid out matter per
page (`Page.matter`), drawn, read and linked in their layers. `round2`
rounds negative lengths to the nearest hundredth, as it does positive
ones, not towards zero.

### Word shapes and text boxes, styles that cascade, cells that centre

`html/docxshape.go`, `html/docx.go`, `html/docxanchor.go`,
`html/docxfield.go`, `html/running.go`, `html/pptxtext.go`,
`html/layout.go`, `html/box.go`, `html/table.go`: a Word shape
(`wps:wsp`) draws its geometry as a slide's shape does, and lays out the
paragraphs of its text box in it as its body properties say
(`textCell`, shared with slides); a markup compatibility choice in a
run takes its first branch, so a shape is not lost to, nor doubled by,
its VML fallback. A paragraph cannot hold a text box's paragraphs, so a
drawing holding one goes before its paragraph. Drawings placed against
the page or against their paragraph with no wrapping are pinned to the
page their paragraph (given an id) lands on, so a page's end does not
cut them from it. A Word paragraph starts without the margins HTML
gives one and without a heading's size and weight, takes the document's
default paragraph properties and its default paragraph style when it
names none, and a style takes the properties of the styles it is based
on; the sheet lists the styles in order. A table cell's vertical
alignment centres its content, not the height it is given
(`box.stretch`), so a slide's centred text box centres.

### Word lists number as Word numbers them

`html/docxlist.go`, `html/docx.go`, `html/docxshape.go`,
`html/docxfield.go`, `html/page.go`: a Word list paragraph is no longer
an HTML list item but a paragraph starting with its number or bullet,
hung in the indent its level gives (`listMarker`). The numbering part
is read whole (`readWordLists`): each level's format, level text
(`%1.%2)`), start, `lvlRestart`, suffix, alignment, legal numbering and
its paragraph and run properties; a list's level and start overrides.
Lists on one abstract list share its count, a lower level starting
again after a higher one is used; a paragraph takes its numbering from
its style when it has none of its own, and `numId` 0 takes it away.
Symbol font bullets show as the characters they look like
(`wordSymbols`). Paragraph indents read `start`, `end`, `hanging` and
negative values (`indentAt`). `Page.Text` reads an inline block where
it stands in its line instead of after the line.

### Tabs go to their stops

`html/css_value.go`, `html/layout.go`, `html/box.go`, `html/draw.go`,
`html/page.go`, `html/docxtab.go`, `html/docx.go`: two inherited
properties of lys's, `-lys-tab-stops` (positions from the content's
left, each aligned left, right, center or decimal with a leader of
none, dot, hyphen, underscore, heavy or middle-dot) and
`-lys-tab-interval` (default stops every so far, from an origin left of
the content), make a tab in a box's text an item of its own, as wide as
its stop makes it where the line lays it (`inlineCtx.tabWidth`); a box
without them keeps a tab as white space. A tab's leader draws as marks,
not text, so `Page.Text` and the text device read a tab. A Word
paragraph with tabs writes its styles' and its own stops, cleared ones
taken away, from its left indent, and the default stops of
`settings.xml`'s `defaultTabStop`, which `readSettings` reads with
`evenAndOddHeaders`.

### Word equations draw

`html/docxmath.go`, `html/docx.go`, `html/layout.go`, `font/system.go`:
an Office Math zone (`m:oMath`) in a paragraph's runs, and a display
equation (`m:oMathPara`), centred on a line of its own, are written as
inline blocks: fractions (bar, no bar, linear), scripts, prescripts,
radicals, n-ary operators with limits under and over or beside them,
delimiters, matrices, accents, bars, functions, lower and upper limits,
group characters, boxes and equation arrays; a math run's letters in
italic unless its math style is plain, bold or normal text. Moved text
(`w:moveTo`), custom XML and bidirectional runs are read through, as
inserted text was. Shrink-to-fit widths (`widest`) count the margins,
padding and borders of nested blocks, so a block's content no longer
wraps in the width measured for it. The font fallback ends at the
bundled Symbol font, so Greek letters and mathematical symbols draw
where the machine has no font with them.

### Word tables, borders and shading

`html/docxtable.go`, `html/docx.go`, `html/draw.go`: a Word table no
longer draws a grey border round every cell. It takes its own and its
table style's properties (`tableProp`): its borders, the inside ones
between its cells and a cell's own over them, its cell margins, width,
alignment and indent; its rows' heights; each cell's shading, width,
vertical alignment, span across and, merged (`w:vMerge`), span down
(`tableGrid`). A paragraph draws its borders (`w:pBdr`) and shading, a
run its shading and its highlight in Word's colours. An inline
element's background draws behind its text on each line
(`painter.line`); a run's emphasis elements wrap its styled span rather
than sit in it, and superscript and subscript come from the run's
style alone, so they are not made smaller twice. An empty paragraph
keeps its line.

### Word pages take their background and borders; tables their style's parts

`html/docxpage.go`, `html/docxtable.go`, `html/running.go`,
`html/docxfield.go`, `html/docx.go`: the document's background colour
(`w:background`) fills every page under everything, and a section's
page borders (`w:pgBorders`) lie at their space from the page's edge or
the text, on every page, the first or the rest, under or over the text
(`pageDecoration`, drawn as a section's page-wide pins, `pageSet`). A
table takes the conditional formatting of its style (`w:tblStylePr`)
that its look (`w:tblLook`, attributes or legacy bits) shows: whole
table, column and row bands (`tblStyleRowBandSize`), first and last
columns and rows and corners, least binding first (`tableLook.kinds`),
their shading, borders and text properties on its cells.

### Word shape groups and legacy VML shapes

`html/docxshape.go`, `html/docxvml.go`, `html/docx.go`: a group of Word
shapes and pictures (`wpg:wgp`) places each member by its transform and
those of the groups it is nested in (`groupMembers`, through the
slides' `groupOf` and `frameOf`), each shape drawn and its text box
laid out as a shape alone is (`shapeContent`, `drawingBox`). A legacy
VML drawing (`w:pict`) draws its rectangle, rounded rectangle, ellipse
or shape at the size its style gives, filled and outlined as its
attributes say, its picture and its text box (`vml`); one holding a
text box goes before its paragraph, as a DrawingML one does.

### A Word document shows its review

`html/docxreview.go`, `html/docx.go`, `html/running.go`: tracked
changes show as Word shows them with all markup: inserted text
underlined and deleted text (`w:delText`) struck through in their
author's colour, moved text so in green, a change bar in the left
margin beside each changed paragraph. Comments (`word/comments.xml`)
highlight their ranges in their author's tint, and each shows in a
balloon, its author and its paragraphs, in a pane the page is laid out
wider by (`commentPane`), beside the words it is on, pinned to them
(`pin.stack` keeps balloons on a page from overlapping, by a pin's
reach rather than its in-flow height).

### Columns

`html/columns.go`, `html/css_value.go`, `html/css_cascade.go`,
`html/layout.go`, `html/table.go`, `html/box.go`, `html/draw.go`,
`html/docxpage.go`, `html/docx.go`, `html/docxfield.go`,
`html/docxanchor.go`: a block box lays its blocks out in columns
(`column-count`, `column-gap`, `column-rule`, `column-fill`): laid out
as wide as one column, then cut between lines into rows of columns, a
row filling the rest of the page it starts on and each one after a
page, the last balanced unless the fill is auto, a forced break
starting the next column; a table moves whole. `shift` moves a
collapsed table's edges and a box's column rows with it. A Word
section (and one a continuous break ends) is written in its columns
(`w:cols`), balanced where a section follows on the same page, as Word
lays them; a column break breaks the column. Whether a page break
follows a section is the next section's type (`bodySections`), as
`w:type` says how a section starts, not how it ends.

### Word 97–2003 documents

`html/doc.go`, `html/html.go`, `doc/kind.go`: a Compound File Binary file
(`lib/cfb`) holding a WordDocument stream opens as a Word 97–2003
document (`KindDOC`; Word 95 and older, and encrypted documents, are
refused as unsupported). Its File Information Block names the table
stream and the structures read from it: the piece table (`readPieces`,
UTF-16 and Windows-1252 pieces), the formatted disk pages of character
and paragraph runs (`readRuns`), their property modifiers (`sprms`), the
stylesheet with its styles' bases (`readStyles`), the font table
(`readFonts`) and the first section's page setup (`pageSetup`). The
main text is written as HTML: paragraphs in their style's class and
their own properties, headings by built-in style or outline level, runs
in the properties that differ from their paragraph's style, tables
gathered from cell and row marks with their widths and borders, fields
showing their results, a HYPERLINK field a link, breaks, tabs and
special hyphens. `doc.Open` takes a compound file for a book, so the
html package reads it. `html/wordtest` writes .doc files for tests. Its
first section's header and footer (PlcfHdd: default, even where the
Dop lays out facing pages, first where the section has a title page)
repeat on its pages at their distances, their PAGE and NUMPAGES fields
counting the page, and its endnotes follow its text, each found by its
reference, a superscript link (`html/docstory.go`). Its lists (`html/doclist.go`: PlfLst, its levels and PlfLfo, each
list format override a list on its list) number their paragraphs
through the counting and markers of Word lists (`markerBox`, shared
with .docx), and its inline pictures (`html/docpic.go`: the PICF and
the first bitmap blip of its Office Art records in the Data stream:
PNG, JPEG, TIFF, or a DIB made a BMP) show at their size, served from
media/. Its review shows as a .docx's does (`html/docreview.go`): runs
with revision marks (sprmCFRMarkIns, sprmCFRMarkDel, their authors from
SttbfRMark) underlined or struck through in their author's colour, a
change bar beside a changed paragraph, and comments (PlcfandRef,
PlcfandTxt, their authors from GrpXstAtnOwners, their ranges from their
bookmarks) highlighted and in balloons in a pane the page is widened
by (`balloonPin` and `reviewerColor`, shared with .docx). Its title and
author come from its summary information (`readSummary`).

### Metafile pictures draw

`html/image.go`, `html/docpic.go`: a picture that is a Windows Metafile
or an Enhanced Metafile, in any document, draws as the SVG
`lib/metafile` plays it as. A .doc's EMF and WMF blips (their
OfficeArtMetafileHeader, deflated or not) are kept as such pictures. `doc.Open` opens a standalone metafile as that drawing
(`doc/doc.go`, `openMetafile`).

### Footnotes at the foot of their page

`html/running.go`, `html/page.go`, `html/docxnotes.go`, `html/docx.go`,
`html/docxfield.go`, `html/docstory.go`, `html/doc.go`: a part's
running matter may hold footnotes, each the markup of a note and the
id of its reference. Layout paginates such a part again round them
(`runningMatter.paginate`, over the line spans the part keeps): a page
holds its lines and the notes their references call for, under a rule,
and a line whose notes would not fit starts the next page; each page
draws its notes stacked at the foot of its column (`placedNotes`). Word
documents, .docx and .doc, put their footnotes there, numbered 1, 2,
3, and their endnotes after the text, numbered i, ii, iii and linked to,
as Word does by default.

### .doc floating shapes and pictures

`html/docart.go`, `html/docxanchor.go`: a .doc's floating drawings, its
shape anchors (PlcfSpa, of the main text and of the headers) and the
Office Art drawings they name (DggInfo), lie and wrap as a .docx's
anchored drawings do, through the placement both now share
(`floating.place`): beside, above and below, or pinned to the page or
against the paragraph, behind the text or over it. A shape draws its
preset geometry or its freeform path through the DrawingML shape
renderer (`shapeProps` builds its shape properties), filled and
outlined, turned and flipped; a picture frame its blip, from the blip
store or the WordDocument stream; a text box its story's paragraphs
(PlcftxbxTxt); a group its members in its coordinates.

### Excel 97–2003 workbooks

`html/xls.go`, `html/ooxml.go`, `html/doc.go`: a compound file holding
a Workbook stream is read as a BIFF8 workbook (`openXLS`) and translated
into the SpreadsheetML parts the .xlsx reader lays out, served from
memory (`ooxml.mem`): its fonts, number formats, cell formats (fills,
borders, alignment), palette and shared strings (continued across
records, with their formatting runs) as a styles part and a shared
strings part, and each worksheet's cells (numbers, RK values, strings,
logicals, errors, formulas' cached results), rows, columns, gridlines,
merged ranges and hyperlinks as a worksheet part. The document is
`KindXLS`, its title from its summary information. An Excel 5 workbook
and an encrypted one are unsupported.

### Embedded fonts, obfuscated and compressed

`font/mtx.go`, `font/sfntbuild.go`, `html/eot.go`, `html/docxfont.go`:
a Word document's embedded fonts (`.odttf`) are de-obfuscated with the
GUID key their font table names (ECMA-376 Part 1, 17.8.1), and a
presentation's (`.fntdata`) read as Embedded OpenType (W3C
SUBM-EOT-20080305), XORed back where flagged. An Embedded OpenType font
compressed with MicroType Express (W3C SUBM-MTX-20080305) is
decompressed in Go: its LZCOMP blocks (adaptive Huffman trees, the
preloaded history, copy items, one-byte copies and run-length data)
and its Compact Table Format rebuilt into a TrueType font, its glyphs
from their triplets (WOFF2's triplet code), a long glyph index and its
control values; its hinting instructions and its hdmx and VDMX tables,
which only a hinting rasterizer reads, are left out. Both readers
declare the fonts as `@font-face` rules, through the font path every
book font takes. The sfnt assembly WOFF2 and MTX share is
`buildSFNT`.

### A glyph by every name it goes by

`font/font.go`: a named (Type 1 or CFF) font finds a character's glyph
by every name the Adobe Glyph List gives the character, not by one
alone, and the List's double-mapped names (Omega, Delta, mu and the
rest, `aglDoubleMapped`) stand for both their characters. Symbol's
Omega so draws a Greek capital omega in a run whose font lacks it.

### Hidden sheets

`html/xlsxlink.go`: a workbook's hidden and very hidden sheets, .xlsx
and .xls, are left out of its pages and outline, as Excel shows them.

### Test binaries search none of the machine's fonts

`font/system.go`: in a test binary (`testing.Testing`) the font search
looks in no directory of the machine's unless `SearchSystemDirs` names
some, so every package's drawings hold on every host without a
`TestMain` of its own; the html package's is gone.

### PowerPoint 97–2003 presentations

`html/ppt.go`, `html/docart.go`, `html/doc.go`: a compound file holding
a PowerPoint Document stream is read as a binary presentation
(`openPPT`): its current edit's persist directory, over the earlier
edits', leads to its document (slide size, fonts, default text
properties, blip store, slide lists with their outline texts), its
masters (colour scheme, text styles by text type, drawing) and its
slides. Each slide is a page of its background, its master's shapes
that fill no placeholder where it takes them, and its own shapes,
drawn by the Office Art painter the .doc reader shares (`artPainter`;
scheme colours resolved), each shape's text, its own or its outline's,
in its master's level styles with its own paragraph and run properties
over them: alignment, margins and indents, bullets, spacing, fonts,
sizes, bold, italic, underline, colours. The document is `KindPPT`,
its title from its summary information; an encrypted presentation is
unsupported. The slides' stylesheet is shared with .pptx
(`slidesSheet`).

### Excel binary workbooks

`html/xlsb.go`, `html/xls.go`, `html/ooxml.go`: a zip holding
`xl/workbook.bin` is an Excel binary workbook (`openXLSB`, `KindXLSB`):
its BIFF12 workbook, styles, shared strings and worksheets are made the
SpreadsheetML parts the .xlsx reader lays out, held in memory over the
archive under the binary parts' own names, its themes, drawings,
pictures, core properties and relationships read as they are. The .xls
and .xlsb readers write their worksheets through one `gridSheet`.

### RTF documents

`html/rtf.go`, `html/html.go`: a file opening `{\rtf` is an RTF
document (`openRTF`, `KindRTF`): its groups' destinations (font and
colour tables, information, fields, pictures, footnotes, headers and
footers, bookmarks; `\*` destinations it does not know skipped) are
read into a document of paragraphs and runs in their properties, text
decoded in its fonts' code pages (`golang.org/x/text`'s HTML encoding
index) or as `\u` Unicode, tables from their row definitions, fields'
results with hyperlinks, PNG, JPEG, EMF, WMF and DIB pictures, footnotes
at the foot of their page and headers and footers as running matter.

### A space between elements keeps its own element's style

`html/layout.go`: a collapsible space owed between two runs is written
in the style, face and link of the text that held it, before the next
run opens, so an underline, a highlight or a link starts at the next
element's first character rather than at the space before it.

### Faces for Greek, Cyrillic and Hebrew

`font/system.go`, `font/fallback/`: folio carries Noto Sans cut to
Greek and Cyrillic and Noto Sans Hebrew (both Regular, SIL Open Font
License 1.1, `fallback/OFL.txt`), which the fallback reaches after the
machine's fonts and before Symbol, so text in those scripts draws on a
machine without fonts of its own.

### RTFD bundles

`html/rtf.go`, `doc/doc.go`: `html.OpenRTFD` reads an RTFD bundle, a
directory holding its text as `TXT.rtf`, its `\NeXTGraphic` attachments
read through an `os.Root` of the bundle, so none outside it, and drawn at
their size, the attachment character after each dropped. `doc.Open` of a
directory opens it so.

### OpenDocument texts

`html/odt.go`, `html/ooxml.go`, `html/html.go`: a package whose
`mimetype` is an OpenDocument text or text template, and a flat
`office:document`, are read into a document (`KindODT`): its styles by
family, each made CSS with those it is based on (the XSL-FO properties
CSS shares as they are, ODF's own translated), paragraphs, headings,
spans, links, bookmarks, lists numbered and bulleted as their list
styles' levels say, tables with column widths and spans, frames with
pictures (from the package, or base64 in a flat file) and text boxes,
footnotes at the foot of their page and endnotes after the text, its
master page's page layout and headers and footers, and its metadata.

### OpenDocument spreadsheets

`html/ods.go`, `html/odt.go`: an OpenDocument spreadsheet (packaged,
template or flat) is made the SpreadsheetML parts the .xlsx reader lays
out, as the binary workbooks are (`KindODS`): each table a worksheet
through `gridSheet`, each cell the text its application wrote for it,
numbers right-aligned, its cell style a cell format, columns' widths,
rows' heights, hidden rows, columns and tables, spans and links, the
repeated ends of the grid bounded. The ODF readers share their styles
(`odfStyles`), parts and metadata.

### OpenDocument presentations and drawings

`html/odp.go`: an OpenDocument presentation or drawing (packaged,
template or flat; `KindODP`, `KindODG`) is a page of its master page's
page layout for each `draw:page`: its drawing-page background, its
master page's shapes that fill no placeholder, and its own shapes and
groups, each where its frame or transform places it; custom shapes by
their geometry type (as DrawingML presets) or their plain enhanced path,
rectangles, ellipses, lines, polygons, polylines and paths filled and
outlined as their graphic styles say, turned in their pictures; frames'
pictures, tables and text, in their presentation or graphic styles.

### Overflow clips

`html/css_value.go`, `html/layout.go`, `html/draw.go`: an `overflow`
other than visible clips a box (`Style.Clip`): what it holds draws within
it, and takes no room on its pages past it, so a slide's shape off the
slide makes no page of its own.

### Loose HTML files read beside them

`html/txt.go`, `doc/doc.go`: `Document.ReadBeside` lets a loose HTML
file read the pictures and stylesheets it names relatively from its own
directory, through an `os.Root` of it; `doc.Open` of an HTML file does
so. Nothing is fetched from the network.

### iWork documents show their content

`doc/iwork.go`, `doc/doc.go`, `html/iwork.go`, `html/html.go`: a zip or
a package directory holding an iWork document (Pages, Numbers, Keynote)
opens as its own content, its archives (the `Index` folder, or
`Index.zip`) read through `lib/iwa`: a Pages document's body text in its
paragraph and character styles on its page, lists labelled by their
bullets and numbers (`KindPages`), a Numbers document's tables as the
worksheets of a workbook laid out by the XLSX reader, their cells' fills,
borders, grid lines and text styles made its cell formats
(`KindNumbers`), a Keynote document's slides with their shapes (drawn
through the DrawingML preset geometry of `dmlgeom.go`, else their own
paths), text boxes and pictures where they are placed, a group's members
at its place (`KindKeynote`). A document of a kind
or form `lib/iwa` does not read, or one that shows nothing, opens as the
preview it carries: the full `QuickLook/Preview.pdf` of older versions as
a PDF, else `preview.jpg` (or `QuickLook/Thumbnail.jpg`) as a one-page
drawing of its size; one whose archives do not read is damaged.

### Web archives

`html/webarchive.go`, `doc/kind.go`: a binary property list holding a
`WebMainResource` is a Safari web archive (`KindWebArchive`, read with
`lib/plist`): its page laid out from the archive alone, each address of
a subresource it names (pictures, stylesheet links, style attributes
and elements, and the stylesheets' own `url()`s) made the path the
archive serves it at; text decoded in its encoding; links kept.

### PostScript and EPS previews

`doc/eps.go`: a PostScript file is not drawn; an EPS file shows the
preview it carries, a DOS EPS file's TIFF or Windows Metafile or an
EPSI file's bitmap, and one carrying none is unsupported.

### Repeated backgrounds meet edge to edge

`html/draw.go`: tiles of a repeated background picture meet at device
pixel boundaries, edges they share rounded to the nearest one and the
outer edges moved outward into the box's clip, so no seam of partly
covered pixels shows between them; a tile that does not repeat on an
axis keeps its place there. `html/layout.go`: a box of a set height
whose top margin was still collapsing when it was placed keeps its whole
height below that margin.

### Calendars

`html/ics.go`, `html/words.go`, over `lib/ical`, which reads the file: an iCalendar file (`.ics`) is
`KindCalendar`: one page of its events by when they start, each its
summary, when it is in the reader's zone (a day or a run of days; a
moment in UTC, in a zone of the tz database its TZID names, or in a zone
the calendar defines in a VTIMEZONE, yearly rules of the nth weekday of
a month; a floating time, or one of a zone neither knows, in the
reader's zone, never the process's own), where, how it repeats (an RRULE
read into `ical.Recurrence`, said by the reader's `Words`, a rule it
cannot say a custom schedule), its organizer and attendees as `mailto:`
links, its description with its escapes undone and its links made links,
and its URL. Components are bounded in number and depth. Its labels and
dates are said by the `html.Options` (`Zone`, `Words`)
`html.NewReaderWith` and `doc.Open` are given; `NewReader` and `Load`
use `html.Plain` (UTC, the properties' own names, RFC 3339 dates).
`html/composed.go` holds what the pages folio composes rather than
reads (a calendar's, a contact's, a certificate's, a shortcut's) share:
the style of their boxes, plain text with its links made links, and a
body undone from its transfer encoding.

### Contacts

`html/vcf.go`: a vCard file (`.vcf`; vCard 2.1, 3.0
and 4.0, which share the iCalendar syntax read by `lib/contentline`, with
vCard 2.1's bare parameters and quoted-printable soft line breaks) is
`KindContacts`: one page of its cards in order, each its photo carried in
the line or a `data:` URI (PNG, JPEG or GIF; one named on the network is
not fetched), its name (FN, or its N's parts), title and organisation,
its phones, email addresses and websites as `tel:`, `mailto:` and web
links, its addresses, birthday and note, each line's place (home, work)
and labels said by the reader's `Words`.

### Link files

`html/shortcut.go`, `html/webarchive.go`, `lib/plist` (`ParseXML`,
`IsXML`): a link file is `KindLink`, a page of its name, where it has
one, over its target as a link: a `.webloc` in a binary or an XML
property list (a binary one of a `WebMainResource` is still a web
archive), a Windows Internet shortcut (`[InternetShortcut]`, `URL=`) and
a desktop entry of `Type=Link` (`URL=`, named by its `Name[locale]` for
the reader's language, chosen by `Words.Localized` over the entry's
keys, else `Name=`). Another
desktop entry, and an XML property list of no `URL`, read as text. A
link to no absolute URL is invalid.

### Certificates

`html/cert.go`, `doc/kind.go`: a file of certificates and keys
(`IsCertificate`: PEM, or a DER sequence) is `KindCertificate`: PEM
blocks, DER certificates, a PKCS #7 bundle's certificates and a PKCS #12
file's unencrypted ones (`encoding/asn1`, `crypto/x509`). One page of
each certificate's subject, issuer, serial number, version, signature
algorithm, validity in the reader's zone, public key, key usages,
alternative names, whether it is an authority, its SHA-256 and SHA-1
fingerprints, and whether it is valid, expired or not yet valid at
`html.Options.Now`, the moment the caller opens it at (folio never reads
the clock; a zero moment tells no status), labelled by the reader's `Words`; a private key and a
request named only, nothing of a key shown; a PKCS #12 part encrypted
with a password said so, never opened.

### Property lists

`html/plistdoc.go`, `lib/plist` (`MarshalXML`): a binary property list
that is neither a web archive nor a link, and any XML one, is
`KindPropertyList`, its XML on one page as Apple's tools write it (a
binary one written so by `plist.MarshalXML`, bounded; an XML one as it
is, even where it is damaged), its tags and declarations highlighted. A
`.webloc` is now told by a dictionary of its `URL` alone.

### Tab size

`html/css_value.go`, `html/layout.go`: `tab-size` (8 initially,
inherited); a tab in preformatted text (`pre`, `pre-wrap`) goes to the
next multiple of that many spaces, where `-lys-tab-interval` sets no
interval, rather than drawing as a character.

### The JPEG 2000 decoder is its own package

`jpx/jpx.go`, moved from `pdf/jpx.go`: `jpx.Decode(data, indexed,
limit)` and `jpx.Components`, with `jpx.Image`, are what `pdf`'s
JPXDecode filter calls, so lys-docthumb decodes JPEG 2000 pictures
(.jp2, .jpx, .j2k) with the same decoder. A resolution level is bounded
by the limit the caller gives rather than the PDF reader's own.

### ICC profiles convert through lys's icc packages

`gfx/icc.go`: upstream's own matrix/TRC reader is gone. An ICCBased
space's profile is read by `lib/icc` (RGB and grey matrix/TRC
profiles, the parser lys also runs in process) and, where that refuses
it, by `lib/icc/lut`, which converts by a profile's perceptual A-to-B
table (lut8, lut16, lutAtoB). So an RGB or grey space whose profile is
a table converts by it rather than by its alternate space. A CMYK
ICCBased space still converts as DeviceCMYK.

### An Excel 97 workbook draws its pictures

`html/xlsdrawing.go`, `html/xls.go`, `html/xlsxdrawing.go`: upstream
drew no picture of a binary workbook. A sheet's Office Art drawing
(MSODRAWING records, their continuations joined) now places each
picture frame's blip from the workbook's store (MSODRAWINGGROUP, its
FBSE entries) at the frame its client anchor gives (MS-XLS 2.5.13
FAnchor): the cell each corner lies in and how far into it, in 1024ths
of the column's width and 256ths of the row's height, measured on the
page the sheet's own cells lie on (`xlsxGridOf`, shared with .xlsx's
drawings). The blip is served as a media part in its own encoding
(PNG, JPEG, TIFF, DIB, EMF or WMF) and the sheet names a drawing part
whose pictures the .xlsx reader places, so a metafile draws through
`lib/metafile` as any other document's does. A picture whose blip the
workbook does not store, and one anchored off the sheet, place
nothing; shapes, text boxes and charts of a binary workbook are later
patches.
