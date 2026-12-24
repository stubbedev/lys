# recursiveai.org/go/onerender v1.5.0, patched for lys

A copy of recursiveai.org/go/onerender v1.5.0 (MIT or Apache License
2.0, LICENSE-MIT and LICENSE-APACHE), the non-test sources of its root
package and of `raster`, carried as packages of the lys module and
imported as `github.com/stubbedev/lys/lib/third_party/onerender` and
`.../onerender/raster`. `desktop/htmlview` lays out and draws HTML mail
and previews through them. Its sibling onehtml is
`third_party/onehtml`; onefont and oneimage stay ordinary requirements
in go.mod.

## Why it lives inside the module

As with `third_party/oksvg`: Go ignores a dependency's `replace`
directives, and a message body is text like any other in lys (#983):
its glyphs, its selection and its links have to come from the code that
draws an entry's, which onerender has no hooks for.

## Patches

Drop the copy once upstream carries every change below.

### No fused multiply-add

Every file: a float product that reaches an addition or a subtraction is
wrapped in a conversion to its own type, `float64(x*y) + z`, as
`ci/fusefix` rewrites it, so arm64 rounds the product as amd64 does.
Where the product meets the addition only once a call is inlined
(`round64`, `shapePt.scale`, `roundHalfUp`, the `in` and `fits`
closures of `paint_controls.go` and `shapes.go`, the corner transform of
`raster.matrixBounds`, which no longer calls oneimage's `Matrix3x2.Apply`),
the conversion is at the call or in the callee by hand. `no-fused` holds
the copy to none, as it does the rest of lys. amd64's results are
unchanged.

### No architecture-dependent math

Every file: `Sin`, `Cos`, `Sincos`, `Tan`, `Atan`, `Atan2`, `Asin`,
`Acos`, `Exp`, `Exp2`, `Log`, `Log2`, `Log10`, `Pow`, `Cbrt`, `Hypot`,
`Erf` and `Erfc` are called from `third_party/gomath`, not `math`, as
`lib/.golangci.yml`'s forbidigo requires of every fork.

### Glyphs drawn by lib/render

`fonts_lys.go`, `fonts.go`, `fontface.go`, `fontload.go`, `fontsys.go`,
`fontpalette.go`, `raster/lysglyphs.go`, `raster/text.go`: a face keeps
the font file it was read from and its index there, and
`FontFace.Typeface` is lib/render's typeface of that face at the face's
variation instance. The rasterizer draws a glyph run through it, as an
entry or a label draws its text: autofit hinting, quarter pixel pens,
baselines on whole device rows, the same glyph and colour glyph caches,
the same source-over arithmetic. Synthesised bold widens each glyph's
coverage by the growth `embolden` gives its outline; an italic
synthesised at CSS's 14 degrees is lib/render's `Oblique`. A blurred
shadow, a transform beyond a uniform scale and a move, another slant and
a palette of font-palette are still filled from the outlines.

### A missing glyph shows only for a character that does

`raster/text.go`, `raster/lysglyphs.go`: one function, `drawnGlyph`, says
whether a glyph is drawn, for the outlines and for lib/render's glyphs. A
tab, a line break, a space and a default ignorable character draw nothing
where the face has no glyph for them, and any other character the face's
missing-glyph shape, which upstream left out except for controls.

### A grapheme cluster is drawn from one font, in the form it asks for

`clusterfonts_lys.go`, `fontmatch.go`, `fontsys.go`, `text.go`: a chain
picks a font for each grapheme cluster through `render.FaceFor`, which
prefers one with every character of it (CSS Fonts 4 section 5.3), where
onefont's `FallbackChain` asks for the first character only and drew a mark
the font lacks as a box over the letter (#1177). `SystemFonts.Fallback` is
asked for a cluster, not a character, and a font it answers with is kept
only when it draws the cluster better than those there are. A space takes
the font of its marks the same way, so `fallbackSegments` is gone.
`text.PresentationOf` says whether a cluster is text or emoji (UTS #51), by
default as with a selector, and a font of the other kind counts as not
having it, where onefont preferred a colour font for sequences only and took
any font a page had loaded for a single emoji (#1174).

### The host names the default font

`fonts.go`, `fontmatch.go`, `fontsys.go`: text of no installed family, and a
character the list lacks, went to serif first. `SystemFonts.Default` names the
generic family to try before it, by the list the author wrote, and
`Fonts.SetAlias` a registered family for a name, for the interface fonts of
other systems. A family `SetGeneric` or `SetAlias` names may be the
provider's, not only a registered one (#1178).

### Symbol fonts and private use characters

`symbolfonts_lys.go`, `fontmatch.go`, `text.go`: text set in Symbol,
Wingdings or Webdings is drawn as the Unicode characters it looks like
(`lib/symbolfont`) where the font is not installed, whether it is written
with letters or with private use characters. The document keeps the text it
has. `clusterfonts_lys.go`, `fontsys.go`: a private use character is drawn by
the fonts the style names and by no other, since each means something else by
it (#1179).

### Selection painted as the host says

`paint.go`, `paged_paint.go`, `paint_text.go`: `PaintOptions.Selection`
is the fill under selected text, replacing Chrome's fixed `#3390ff`, and
an ink the selected glyphs are drawn again in, clipped to the selection,
as a lys text widget inks them.

### Fewer allocations

`fontmatch.go`: a variable face's instance is looked up by a key built
in a buffer the face keeps, not a new string per run per paint.
`selection.go`: the selectable text nodes are listed once per layout,
not on every selection query.
`selection.go`: the text source maps the selection is read through are
kept per layout, and the selection view and its span buffer are the
page's own, not new per query and per paint. `text_skipink.go`: the
glyph outlines skip-ink reads are kept per page, not per paint.
`layout_line.go`: a line's words are appended to its glyph run in place,
not through a run of their own merged after. `text.go`: a sliced piece
and its cuts are allocated at their size. `raster/border.go`: the border
geometry lives on the stack.
`form_input.go`: an event the page makes is not built when no listener
and no observer can hear it.
`style_share.go`: style classes, which copy one parse of a computed
style to every element with the same parent class and declarations,
hold at a device pixel ratio other than one too; the border widths an
element declares, which `fixBorderWidths` snaps to device pixels, are
part of the class key there. `page.go`, `scrollbutton.go`,
`scrollmarker.go`: a pseudo-element's typed style is parsed only when it
can generate a box: a `::before`, `::after` or scroll button with
content, a marker of a list item.

### Item ids of a part that repeats

`paint.go`: the search for a free item id goes on from where the part's
last one ended, and past the 65536 a part has room for takes ids of an
owner no node has. It began at the repeat's own index each time, which
cost the square of the lines of a selected text.

### Restyles that follow the interaction state

`form_input.go`, `page_sync.go`: a hover, press or focus move restyles
the elements `onehtml`'s `Styles.WithInteraction` lists, not every
element of the document (#986).

`anim_comp.go`: `Page.RepaintCount` tells a press that restyled something
from one that only pressed it (#1216).

### Restyles that change only paint lay nothing out

`restyle_paint.go`, `page_sync.go`, `change.go`, `paint.go`, `page.go`:
one table, `paintOnly`, names the style fields only painting reads
(color, -webkit-text-fill-color, background-color, the border colours
outside a table, column-rule-color, text-decoration, outline, box-shadow,
text-shadow) and where one of them feeds layout after all (a table part's
border colours, which a collapsed table's model holds). A restyle that
changes nothing else gives the element's boxes, and the text boxes that
share its style, the new style in place and reports a repaint, not a
layout (#992). An element whose boxes cannot be followed so (a split
inline, an anonymous box that copied its style, a `::first-line` or
`::first-letter` above it, a logical style view, `wbr`) is laid out as
before.
`style_eq.go`: two decorations whose underline offsets are both auto
(NaN) compare equal; they compared unequal, so every style with one
counted as changed.
`hit.go`, `form_act.go`, `selection.go`: a caret lookup reads the text
source maps the selection keeps per layout instead of building one per
pointer move.

### Rectangles filled as lys fills them

`raster/rect.go`, `raster/fill.go`, `raster/border.go`: a solid
rectangle, and a border side that is one, on a layer that keeps it a
rectangle under a clip that is one, is filled with each pixel's covered
area, blended source-over by lib/render's arithmetic, building no path
through oneimage.

### Pictures decoded by the host

`pictures_lys.go`, `page.go`, `paint_misc.go`, `replaced_more.go`,
`shapes.go`, `fontface.go`, `raster/raster.go`, `raster/image.go`: with
`Options.Pictures` set, every picture a document names, in an `img`, a
background, a list marker, a border image or generated content, is the
host's: the page asks it for the natural size to lay out with, and the
rasterizer for the pixels at the size they are drawn at, which may not be
there yet (`Page.PictureToDraw`). `Page.PictureDamage` is where a picture is
drawn, for when they are. The page then decodes nothing itself: an SVG
image, an `@font-face` font, whose glyphs may be pictures, and an image in
`shape-outside`, whose pixels the layout would wait for, do not load.
Without the option nothing changes. A picture averaged down for the size it is
drawn at is kept for the next drawing in the host's `raster.Reductions`, which
the host drops with the pixels (#1198).

### A long word breaks before a forced break too

`layout_inline.go`: a word wider than its line that `overflow-wrap` or
`word-break` lets break is broken where a `<br>` or a preserved line feed
ends the line as it is everywhere else (CSS Text 3 section 5.5). It
overflowed there, whole (#1152).

### How much a word that breaks anywhere claims

`intrinsic.go`, `page.go`: under `overflow-wrap: anywhere` a word counts one
letter towards the min-content width of what holds it, so a table column
beside a wide one is a letter wide; under `break-word` it counts whole, so a
URL widens the table. `Options.WordClaim` is a limit between the two: a word
counts whole up to it (#1154). Without the option nothing changes.

### The host paints the canvas

`page.go`, `paint.go`: `Options.HostCanvas` has a root in the dark scheme
paint no #121212 of its own where it has no background, for a host that chose
the paper itself (#1155). Without the option nothing changes.

### Installed faces are described before they are opened

`fontsys.go`, `fonts.go`, `fontmatch.go`, `fonts_lys.go`: `SystemFonts` hands
out the faces of a family as their weight, style and stretch
(`SystemFace`), and only the face matched is opened and parsed, once for
every page a host gives the same `SystemFace` (#1194). It handed out the bytes
of every file of the family, which each page parsed again. `SetGeneric` may
name an installed family, so a host registers nothing. A face whose file is
gone or broken leaves its place to the next best one, and the face found for a
character is the one of its collection the provider names. A `local()` source
of `@font-face` still looks among registered faces only.

### SVG pictures beside the host's

`pictures_lys.go`, `paint_misc.go`, `replaced_more.go`, `paint_svg.go`,
`tree.go`: with `Options.Pictures` set the page still draws SVG documents
itself, which the host does not decode (#1162). Pictures inside a drawing are
bounded by nothing there: a document with one is not drawn, and a drawing in
the page goes without them.

### Pictures that come later

`pictures_lys.go`, `replaced_more.go`, `paint_misc.go`, `generated.go`:
a picture of a `PictureSource` may have no size yet. An `img` whose style
gives its size keeps its box, empty, and any other shows as a missing one.
`Page.PicturesCame` takes the sizes up and says whether the page has to
be made again (#1199). A mask whose picture is not there masks nothing
where a host serves the pictures, so a blocked one hides no text.

### A missing picture keeps its place

`pictures_lys.go` (`altBoxStyle`), `box.go`, `replaced_more.go`: the
alternative text of a picture whose size is known stands in a box of that
size, cut to it and with an edge, where it took the text's own size (#1164).
The gap for an icon that nothing drew is gone.

### The host colours the controls of forms

`page.go`, `page_sync.go`: `Options.HostControls` has form controls drawn in
the background and border of the host's user style sheet, not in a native face,
which knows no theme (#1162).

### A page that is resized, not made again

`interaction_options.go`, `page_sync.go`, `page.go`: `Page.Resize`
restyled the document without the style options it was loaded with, so its
user style sheets were lost, and after `SetViewport` the first move of the
pointer lost them too (#1201). A new size now lays the page out, and
cascades it only where a rule or a length reads the difference: the
document's `@media` conditions are asked one by one, and
`Page.ViewportState` names their answers, so a host knows which sizes share
their styles; `Page.MediaState` names them alone. A new device pixel ratio loads the
document again under the options it had.
`text.go`: the shaped text of the last two layouts is kept however long it
is, not 65536 glyphs in texts of 512 bytes, so a new width shapes nothing
again. `page.go`: `Page.TrimWorkspace` lets go of that, and of the working
memory of a long text's layout, once a host has the layout it wants: 1 MB of
text in a `pre` then holds 96 MB, not 328. `Page.ReleaseWorkspace` does so
whatever the text, for a page that no longer shows (#1195).
`paint.go`, `paint_box.go`: `PaintOptions.DevicePixelRatio` paints a page at
another scale than it is laid out for.
`anim_engine.go`, `page_sync.go`, `page.go`: with `Options.NoMotion` a
changed style shows at once and nothing animates, for a host that never
moves the clock, where a transition stayed at its start for ever.

### A page shown whole

`page.go`, `style.go`, `scroll.go`, `hit.go`: `Options.Whole` is for a host
that shows all of a page, not a viewport that moves over it, as a mail reader
does (#1185). Nothing is held in place there: a fixed or sticky box is a
relative one without offsets, a fixed background moves with its box, the root
does not scroll and a point below the viewport hits what is drawn there.
`paint.go`: `PaintOptions.Part` paints any part of a page without scrolling it
there, so what a host draws at a time is no longer the viewport that `vh` and a
height of 100% read.

### A part is painted from what shows in it

`paint_part.go`, `paint.go`, `fragment.go`: `PaintOptions.Part` of a page shown
whole visits only the fragments that may paint in it (#1192). How far up and
down each fragment and all that hangs from it paint is found once for a layout
and its paint styles, kept with the document order and the blending contexts
that every paint found again, and `buildContext` leaves out the children that
lie beside the part, by binary search. What is drawn elsewhere than its fragment
lies, such as a transformed or filtered box, is painted in every part, and a
page with a backdrop filter, or with a positioned box whose stacking context
lies deeper than its containing block, is painted whole. `part_test.go` holds
the parts of many pages to what a page painted from all of itself shows there.

### A hit test looks only at what its point may lie in

`hit.go`, `interaction_pointer.go`: `buildContext` of a hit test leaves out, by
the same spans, the children whose rows the point is not in, and the walk is
kept for the next question about the same point until a layout or a scroll (#1197), so
that `Page.Under`, which tells the element and whether the point is on text of
it, `Page.Pointer` and `Page.CursorOf` for one move of the pointer search the
page once. `hit_part_test.go` holds what is found over the pages of
`part_test.go` to what a walk of the whole page finds.

### A step of a selection costs what it passes

`selection.go`, `selection_input.go`, `hit.go`: `Page.RangeRects` are the
rectangles from one position to another, which for the old and the new focus are
what a step of a selection changes, and `SelectionRects` is made of them. The
fragments of a text node a range ends in, and the lines a point may be nearest
to, are found by binary search in lists made once for a layout and a scroll, and
`CaretFromPoint` looks at the lines about its point (#1198).
`selection_part_test.go` holds each to a look at every fragment.

### A host draws the canvas where nothing else shows

`paint.go`, `paint_part.go`: `Page.InkBottom` is how far down a page shown whole
paints anything but its canvas, and `Page.PlainCanvas` the one colour of that,
unless it is a picture or a gradient, so that a host fills the rest of its
window without a raster of it (#1202).

### Integers parsed at the width they are stored in

`style_paint.go` (`--host-scope`), `paged_links.go` (`parseLeaderKey`)
and `fontface.go` (`parseHexRune`): a number stored in an `int32` is
parsed with that bit size, so a value out of its range is rejected
instead of wrapping around.

### Borders of a table

`style_hints.go`: the borders of a table and its cells are those the
cascade computes, with nothing worked out from attributes here, and a
rule of `size=1` is one line (#1182, #1190).

### Alignment that moves blocks

`style_computed.go`, `style_hints.go`: `Style.WebkitAlign` is the
computed `text-align`, with nothing worked out from attributes here, and
`startShift` places a table, a block or a block picture by it in both
directions (#1180, #1181).

### Border images read from their longhands

`style_paint.go`: the cascade expands `border-image`, so
`parseBorderImage` reads the longhands alone and the code that read the
declared shorthand again (`style_declared.go`, `style_relunits.go`,
`style_shorthand_text.go`) is gone (#1206).

### Styles shared inside tables

`style_share.go`, `page_sync.go`: `table`, `center`, `font` and `img` share
their computed style with those that look the same, and so does the first
of each look, so a message of layout tables holds a style for each look
and not for each element (#1211). Whether a value is the user agent's is
part of what is the same, for an attribute gives way to an author's
declaration only (#1210).

### Bevelled borders in the shades browsers give them

`raster/border.go`: an inset, outset, groove or ridge border has a shadow
and a lit edge a third of the way to black and to full brightness, but
for the darkest and lightest colours, where a colour and two thirds of it
made black borders flat. `style_computed.go`: one without a colour is
light grey except on the parts of a table. `paint_box.go`: a collapsed
border draws inset as ridge and outset as groove, as `paint_gap.go` and
`paint_marker.go` did already. `style_share.go`: a border colour taken
with `inherit` from the text's follows the element's own text, as CSS
Color 4 has it (#1190).

### A legend in the border of its fieldset

`layout_block.go`, `paint_box.go`: the border and background of a
fieldset start halfway down a legend that is taller than the border, and
the border stops for the legend's width. `paint.go`: a fieldset that
clips or scrolls its content does neither to its legend (#1190). A
height that is said includes what the legend pushes the content down by,
as browsers have it (`edgeSet.contentHeight`, #1213).

### A run's bounds hold its ink

`runink_lys.go`, `displaylist_items.go`, `paint_text.go`,
`paint_controls.go`, `text_emphasis.go`: `DrawGlyphRun` bounds a run by
what its glyphs draw, which it reads from `render.Typeface.GlyphInk`, and
`GlyphRunSpec` has no `Bounds`. Upstream's painters gave the run's advance
by the ascent and descent of the line's first font, and what reached past
that was cut off and left out of the damage: the hook of an italic f, a
second mark over a letter, a symbol of a taller font (#1176).
`paint_part.go`: whether a line shows in a part goes by the same ink.

### An installed variable font has every value of its axes

`fonts.go`, `fontface.go`, `fontmatch.go`: `takeAxisRanges` gives a face the
ranges of its font's `wght`, `wdth` and `slnt` axes, and the style of an
`ital` one, unless the font was registered with a value or an @font-face
descriptor states it (CSS Fonts 4 sections 4.4 and 5.2). Upstream did so for
@font-face alone and kept an installed font at its file's default, which is
the thinnest weight of Noto Sans CJK (#1175). A slope an axis gives is not
synthesised on top of it.
