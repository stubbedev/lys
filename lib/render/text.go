package render

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"iter"
	"math"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/image/math/fixed"

	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/lib/third_party/typesetting/di"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
	ot "github.com/stubbedev/lys/lib/third_party/typesetting/font/opentype"
	"github.com/stubbedev/lys/lib/third_party/typesetting/segmenter"
	"github.com/stubbedev/lys/lib/third_party/typesetting/shaping"
)

// Font shapes and paints text: a single Typeface, or a Chain that
// falls back across faces for runes the primary face lacks. Widgets
// take a Font, so either works at every text call site.
type Font interface {
	// Metrics reports the face's font-relative metrics as ratios of
	// its font size: the CSS ch, ex, cap, ic and lh unit bases. Widgets
	// feed these to the style engine's unit environment.
	Metrics() FaceMetrics
	// Shape lays text out at the given pixel size, resolving the base
	// paragraph direction from the text's first strong character.
	Shape(s string, px float64) *ShapedText
	// ShapeDir is Shape under an explicit base direction; see
	// text.Direction.
	ShapeDir(s string, px float64, d text.Direction) *ShapedText
	// ShapeRune shapes one rune at the pixel size - the per-rune probe
	// wrap measurement and advance math use. Rune-keyed in the caches,
	// so a probe never builds a one-rune string per call.
	ShapeRune(r rune, px float64) *ShapedText
	// ShapeRunes is Shape over a rune slice - the rune-holding widgets'
	// path, keyed on the runes so a frame's shaping never converts them
	// to a string per call.
	ShapeRunes(rs []rune, px float64) *ShapedText
	// ShapeDirRunes is ShapeDir over a rune slice; see ShapeRunes.
	ShapeDirRunes(rs []rune, px float64, d text.Direction) *ShapedText
	// Draw paints a shaped line with its baseline at logical
	// (x, baselineY).
	Draw(cv *Canvas, s *ShapedText, x, baselineY int, col Color)
	// DrawAligned draws text inside box with the given alignment; start
	// and end mirror for a right-to-left paragraph.
	DrawAligned(cv *Canvas, s string, box Rect, px float64, col Color, h Alignment) *ShapedText
	// DrawAlignedDir is DrawAligned under an explicit base direction.
	DrawAlignedDir(cv *Canvas, s string, box Rect, px float64, col Color, h Alignment, d text.Direction) *ShapedText
	// Loaded reports whether the font holds a face: false for a nil
	// *Typeface or *Chain inside the interface.
	Loaded() bool
	// Family is the family the font shapes with: its primary face's.
	Family() string
	// Primary is the face the font's variants resolve from.
	Primary() *Typeface
	// FallsBack reports whether the font resolves fallback faces for
	// what its own faces do not draw, so PrewarmText has work to do.
	FallsBack() bool
	// PrewarmText resolves now, on the calling goroutine, the fallback
	// faces s needs; a font without fallback faces has none to resolve.
	PrewarmText(s string)
	fallbackGeneration() uint64
	withVariations(vs []Variation) Font
	withFeatureSpec(spec string) Font
}

var (
	_ Font = (*Typeface)(nil)
	_ Font = (*Chain)(nil)
	_ Font = spaced{}
)

// Typeface is a loaded font plus the machinery to shape and rasterize it.
// One instance per font family; it is not safe for concurrent use.
type Typeface struct {
	face   *font.Face
	upem   float64
	shaper shaping.HarfbuzzShaper

	// features shape with OpenType features on (the tnum twin a
	// stylesheet's font-feature-settings asks for); nil shapes plain.
	features []shaping.FontFeature
	// tabular memoizes this face's tnum twin, so the variant keys its
	// own shaping cache entries instead of missing every style pass.
	tabular *Typeface
	// slant shears the outlines, x by slant times y in font units: a
	// synthetic oblique's tan(14°), 0 for an upright face; oblique
	// memoizes the slanted twin.
	slant   float64
	oblique *Typeface

	// strikePpem is the pixels-per-em of the largest embedded bitmap
	// strike (0 when the face has none), and bitmaps caches what each
	// bitmap glyph is (its size, never its pixels: those decode only to
	// scale, and bitmapStrikes keeps the scaled result). Both fill
	// lazily; color emoji faces hit them on every draw.
	strikePpem float64
	strikeRead bool
	bitmaps    map[font.GID]bitmapGlyph

	// familyName memoizes the face's family name once familyRead is
	// set: Describe decodes the name table on every call, and the style
	// pass asks for the family each time it resolves a weight or style.
	familyName string
	familyRead bool

	// base is the default instance a variable-font instance was made
	// from (nil on a default face), vars its settings, and inst the
	// instance bookkeeping they share (variation.go).
	base *Typeface
	vars []Variation
	inst *instances

	// colors memoizes each glyph's color source (colorglyph.go).
	colors map[font.GID]colorSource

	// featured memoizes the WithFeatureSpec twins, keyed by the
	// canonical feature list the variant came from.
	featured map[string]*Typeface

	// metrics memoizes Metrics; metricsRead marks it computed.
	metrics     FaceMetrics
	metricsRead bool

	hints *hinter

	cache *fontCaches
}

// FaceMetrics is a face's font-relative metrics expressed as ratios
// of its font size: the advance of "0" (ch), the x-height (ex), the
// cap height (cap), the ideographic advance (ic), and the natural
// line height (lh). A zero field means the face does not report it
// and the CSS fallback ratio applies.
type FaceMetrics struct {
	Ch, Ex, Cap, Ic, LineHeight float64
}

// Metrics returns the face's metrics, memoized after the first call.
func (t *Typeface) Metrics() FaceMetrics {
	if t.metricsRead {
		return t.metrics
	}
	t.metricsRead = true
	if gid, ok := t.face.NominalGlyph('0'); ok {
		t.metrics.Ch = float64(t.face.HorizontalAdvance(gid)) / t.upem
	}
	if v := t.face.LineMetric(font.XHeight); v > 0 {
		t.metrics.Ex = float64(v) / t.upem
	}
	if v := t.face.LineMetric(font.CapHeight); v > 0 {
		t.metrics.Cap = float64(v) / t.upem
	}
	if gid, ok := t.face.NominalGlyph('\u6c34'); ok {
		t.metrics.Ic = float64(t.face.HorizontalAdvance(gid)) / t.upem
	}
	if ext, ok := t.face.FontHExtents(); ok {
		t.metrics.LineHeight = float64(ext.Ascender-ext.Descender+ext.LineGap) / t.upem
	}
	return t.metrics
}

// Tabular returns the face shaping with the tnum OpenType feature on:
// digits on a uniform advance grid, what a clock or a numeric column
// wants. Memoized; the twin shares nothing the lazy caches fill, so
// the two entries never contend.
func (t *Typeface) Tabular() *Typeface {
	if t.tabular == nil {
		t.tabular = t.twin(func(c *Typeface) {
			c.features = []shaping.FontFeature{{Tag: ot.MustNewTag("tnum"), Value: 1}}
		})
	}
	return t.tabular
}

// SyntheticSlant is a synthetic oblique's shear, tan(14°): CSS's
// default oblique angle, what a browser slants an italic request to
// when the family has no italic face.
const SyntheticSlant float64 = 0x1.fe9fae1181f54p-03

// Oblique returns the face slanted as a synthetic italic, for a family
// that has no italic face of its own: the same glyphs and advances, the
// outlines sheared. Memoized, a distinct face to every cache.
func (t *Typeface) Oblique() *Typeface {
	if t.slant != 0 {
		return t
	}
	if t.oblique == nil {
		t.oblique = t.twin(func(c *Typeface) { c.slant = SyntheticSlant })
	}
	return t.oblique
}

// twin is a variant of t, which derive sets apart: the same face with
// its own shaper, memoized variants and lazy caches, and its own
// identity in the process-wide caches.
func (t *Typeface) twin(derive func(c *Typeface)) *Typeface {
	c := *t
	c.shaper = shaping.HarfbuzzShaper{}
	c.tabular, c.oblique, c.featured = nil, nil, nil
	c.strikePpem, c.strikeRead, c.bitmaps = 0, false, nil
	derive(&c)
	c.cache = newFontCaches()
	return &c
}

// Slanted reports whether the face is a synthetic oblique.
func (t *Typeface) Slanted() bool { return t.slant != 0 }

// LoadFont parses font data (TTF or OTF), which must stay valid and
// unchanged for as long as the typeface is used: its tables are read in
// place.
func LoadFont(data []byte) (*Typeface, error) {
	face, err := font.ParseTTF(ot.NewMapped(data))
	if err != nil {
		return nil, fmt.Errorf("render: parse font: %w", err)
	}
	return newTypeface(face), nil
}

// LoadFonts parses the first limit faces of font data holding one font
// (TTF, OTF) or a collection of them (TTC, OTC), and says how many
// faces the data holds. The data must stay valid and unchanged for as
// long as the typefaces are used, as for LoadFont.
func LoadFonts(data []byte, limit int) ([]*Typeface, int, error) {
	lds, err := ot.NewLoaders(ot.NewMapped(data))
	if err != nil {
		return nil, 0, fmt.Errorf("render: parse font: %w", err)
	}
	faces := make([]*Typeface, min(limit, len(lds)))
	for i := range faces {
		f, err := font.NewFont(lds[i])
		if err != nil {
			return nil, 0, fmt.Errorf("render: parse face %d of %d: %w", i, len(lds), err)
		}
		faces[i] = newTypeface(font.NewFace(f))
	}
	return faces, len(lds), nil
}

// ParseFont parses the face at index of font data, 0 for a file of one
// font. A parsed font is only read, so typefaces for any number of
// goroutines can be made of it. The data must stay valid and unchanged for
// as long as it is used, as for LoadFont.
func ParseFont(data []byte, index int) (*font.Font, error) {
	lds, err := ot.NewLoaders(ot.NewMapped(data))
	if err != nil {
		return nil, fmt.Errorf("render: parse font: %w", err)
	}
	if index >= len(lds) {
		return nil, fmt.Errorf("render: the font data holds %d faces, not face %d", len(lds), index)
	}
	f, err := font.NewFont(lds[index])
	if err != nil {
		return nil, fmt.Errorf("render: parse face %d of %d: %w", index, len(lds), err)
	}
	return f, nil
}

// NewTypeface wraps an already-resolved face, as returned by a font
// matcher.
func NewTypeface(face *font.Face) (*Typeface, error) {
	if face == nil {
		return nil, errors.New("render: nil face")
	}
	return newTypeface(face), nil
}

func newTypeface(face *font.Face) *Typeface {
	t := &Typeface{face: face, upem: float64(face.Upem()), hints: &hinter{}}
	t.cache = newFontCaches()
	return t
}

func (t *Typeface) caches() *fontCaches { return t.cache }

// Family returns the resolved face's family name.
func (t *Typeface) Family() string {
	if !t.familyRead {
		t.familyName, t.familyRead = t.face.Describe().Family, true
	}
	return t.familyName
}

// Style returns the face's style name ("Bold Italic"), the one that
// goes with Family.
func (t *Typeface) Style() string { return t.face.StyleName() }

// Describe returns the face's font description: family, style, weight,
// and stretch. Callers compare it to pin which variant a request
// resolved to.
func (t *Typeface) Describe() font.Description {
	return t.face.Describe()
}

// IsMonospace reports whether the face's glyphs are fixed-width (its
// post table's flag), what a monospace filter asks.
func (t *Typeface) IsMonospace() bool { return t.face.IsMonospace() }

// Covers reports whether the face has a glyph for r. Fallback chains
// consult it per rune to decide where a glyph comes from.
func (t *Typeface) Covers(r rune) bool {
	_, ok := t.face.NominalGlyph(r)
	return ok
}

// ShapedText is one line of text shaped at a fixed pixel size: a
// sequence of runs, each shaped with its own face and embedding
// direction, sharing one baseline, laid out in visual left-to-right
// order (the directional runs internal/text resolves). Glyph positions
// are relative to the line origin. A single face and direction produce
// a single run; fallback chains produce one run per face change.
//
// ShapedText is immutable once built - the process-wide shaping cache
// shares one instance between every caller that shapes the same
// (font, size, string) - so readers may hold and consult it freely but
// never write it.
type ShapedText struct {
	runs []shapedRun
	text string
	px   float64
	// rtl is the paragraph's resolved base direction (text.RTL of the
	// text under the direction it was shaped with), so rune-holding
	// readers take it off the shape instead of converting per frame.
	rtl bool
	// carets is the per-rune-boundary x table carets() serves, built
	// once at shape time so repeated paint passes never rebuild it.
	carets []float64
	// pending marks a line shaped while a rune's fallback face was on
	// its way, the primary standing in for it.
	pending bool
	planMu  sync.Mutex
	plan    glyphPlan
}

// Pending reports whether the line shaped while a rune's fallback face
// was on its way: it shapes anew once the face lands.
func (s *ShapedText) Pending() bool { return s.pending }

// RTL reports whether the line lays out right to left: the resolved
// base direction it was shaped under.
func (s *ShapedText) RTL() bool { return s.rtl }

// shapedRun is one face's shaped slice of the line: the runes of
// Text on [start, end), positioned after the preceding runs'
// advances. rtl marks a right-to-left embedding: its glyphs come back
// in visual order and its caret slots map one up.
type shapedRun struct {
	face       *Typeface
	out        shaping.Output
	start, end int // rune offsets of the run within Text
	rtl        bool
}

// Shape lays text out at the given pixel size, resolving the base
// direction from the text's first strong character. Results are served
// from the process-wide shaping cache: the second Shape of the same
// (face, size, string) is a map hit returning the identical ShapedText,
// so per-frame re-shapes - Entry's selection band, text, and caret, or
// a per-event click mapping - cost a lookup.
func (t *Typeface) Shape(s string, px float64) *ShapedText {
	return t.ShapeDir(s, px, text.DirectionAuto)
}

// ShapeDir lays text out under base direction d; see Shape and
// text.Direction.
func (t *Typeface) ShapeDir(s string, px float64, d text.Direction) *ShapedText {
	return shapeDir(spaced{font: t}, s, px, d)
}

// ShapeRune shapes one rune; see Font.ShapeRune. Identical result to
// Shape(string(r)) - the fill goes through the same uncached path -
// but the cache keys on the rune, so per-rune probes (wrap measurement
// walks one rune at a time) stay allocation-free in the steady state.
func (t *Typeface) ShapeRune(r rune, px float64) *ShapedText {
	return shapeRune(spaced{font: t}, r, px)
}

// ShapeRunes shapes a rune slice; see Font.ShapeRunes.
func (t *Typeface) ShapeRunes(rs []rune, px float64) *ShapedText {
	return t.ShapeDirRunes(rs, px, text.DirectionAuto)
}

// ShapeDirRunes shapes a rune slice under d; see Font.ShapeDirRunes.
func (t *Typeface) ShapeDirRunes(rs []rune, px float64, d text.Direction) *ShapedText {
	return shapeDirRunes(spaced{font: t}, rs, px, d)
}

// shapeUncached does the actual shaping work, bypassing the cache.
func (t *Typeface) shapeUncached(s string, px float64, d text.Direction, sp Spacing) *ShapedText {
	if s == "" {
		return newShapedText(s, px, text.RTL(s, d), []shapedRun{t.shapeRun(nil, px, 0, false, sp)})
	}
	runs := make([]shapedRun, 0, 1)
	bidiPieces(s, d, func(piece []rune, start int, rtl bool) {
		runs = append(runs, t.shapeRun(piece, px, start, rtl, sp))
	})
	return newShapedText(s, px, text.RTL(s, d), runs)
}

func (t *Typeface) heard(s *ShapedText) *ShapedText { return s }

// bidiPieces walks s's directional runs - internal/text.BidiRuns, the
// one resolution every text path shares - in visual order, yielding
// each as a subslice of s's runes, converted once, with its rune start
// and direction for the shaper to consume. Runs never split a grapheme
// cluster, so piece boundaries are caret boundaries too.
func bidiPieces(s string, d text.Direction, yield func(piece []rune, start int, rtl bool)) {
	rs := []rune(s)
	for _, r := range text.BidiRuns(s, d) {
		yield(rs[r.Start:r.End], r.Start, r.RTL)
	}
}

// newShapedText builds an immutable ShapedText, caret table included.
func newShapedText(text string, px float64, rtl bool, runs []shapedRun) *ShapedText {
	s := &ShapedText{text: text, px: px, rtl: rtl, runs: runs}
	s.carets = s.buildCarets()
	return s
}

// shapeRun shapes runes as one run positioned at rune indexes
// [start, end) of the line, shaped right to left when rtl, with sp
// added to the advances.
func (t *Typeface) shapeRun(runes []rune, px float64, start int, rtl bool, sp Spacing) shapedRun {
	dir := di.DirectionLTR
	if rtl {
		dir = di.DirectionRTL
	}
	run := t.shaper.Shape(shaping.Input{
		Text:         runes,
		RunStart:     0,
		RunEnd:       len(runes),
		Direction:    dir,
		Face:         t.face,
		Size:         f266(px),
		FontFeatures: t.features,
	})
	scaleToSize(&run, px)
	if sp.Letter != 0 {
		addLetterSpacing(&run, f266(sp.Letter))
	}
	if sp.Word != 0 {
		addWordSpacing(&run, runes, f266(sp.Word))
	}
	return shapedRun{face: t, out: run, start: start, end: start + len(runes), rtl: rtl}
}

// scaleToSize brings a run go-text shaped to the exact size px. The
// shaper scales the font to the size rounded up to a whole pixel
// (shaping.go: XScale = Size.Ceil() << scaleShift), so an 11.67px run
// came back with 12px advances and line bounds: text a twelfth wider
// and lines taller than the outlines drawn at 11.67px. Its scaling is
// linear in the size (no hinting), so the run at px is the run at the
// ceiling scaled by px / ceiling.
func scaleToSize(run *shaping.Output, px float64) {
	ceil := math.Ceil(px)
	if ceil == px || ceil <= 0 {
		return
	}
	f := px / ceil
	sc := func(v fixed.Int26_6) fixed.Int26_6 { return fixed.Int26_6(math.Round(float64(v) * f)) }
	for i := range run.Glyphs {
		g := &run.Glyphs[i]
		g.Advance = sc(g.Advance)
		g.XOffset, g.YOffset = sc(g.XOffset), sc(g.YOffset)
		g.Width, g.Height = sc(g.Width), sc(g.Height)
		g.XBearing, g.YBearing = sc(g.XBearing), sc(g.YBearing)
	}
	run.LineBounds = shaping.Bounds{
		Ascent:  sc(run.LineBounds.Ascent),
		Descent: sc(run.LineBounds.Descent),
		Gap:     sc(run.LineBounds.Gap),
	}
	run.RecalculateAll()
}

// addLetterSpacing widens the last glyph of every cluster by sp, and
// the run's advance with it.
func addLetterSpacing(run *shaping.Output, sp fixed.Int26_6) {
	gs := run.Glyphs
	for i := range gs {
		if i == len(gs)-1 || gs[i+1].TextIndex() != gs[i].TextIndex() {
			gs[i].Advance += sp
			run.Advance += sp
		}
	}
}

// Runs returns how many faces the line was shaped across. A single
// typeface always returns 1.
func (s *ShapedText) Runs() int { return len(s.runs) }

// NotDefCount returns how many shaped glyphs are the .notdef box
// (glyph 0), i.e. runes no face in the chain could render. Fallback
// chains aim for zero on scripts the system covers.
func (s *ShapedText) NotDefCount() int {
	n := 0
	for i := range s.runs {
		for j := range s.runs[i].out.Glyphs {
			if s.runs[i].out.Glyphs[j].GlyphID == 0 {
				n++
			}
		}
	}
	return n
}

// Advance returns the line width in pixels: the sum over the runs.
func (s *ShapedText) Advance() float64 {
	var adv float64
	for i := range s.runs {
		adv += f64(s.runs[i].out.Advance)
	}
	return adv
}

// Ascent returns the line's ascent above the baseline in pixels: the
// maximum over the runs, so a taller fallback face grows the line.
func (s *ShapedText) Ascent() float64 {
	asc := 0.0
	for i := range s.runs {
		asc = math.Max(asc, f64(s.runs[i].out.LineBounds.Ascent))
	}
	return asc
}

// Descent returns the line's descent below the baseline in pixels
// (positive): the maximum over the runs.
func (s *ShapedText) Descent() float64 {
	desc := 0.0
	for i := range s.runs {
		desc = math.Max(desc, -f64(s.runs[i].out.LineBounds.Descent))
	}
	return desc
}

// LineHeight returns the rounded line height: the smallest integer box
// height that fits the line's ascent and descent. Measure and drawing
// guards must both use this so a label's natural height is never smaller
// than the height its own painter requires.
func (s *ShapedText) LineHeight() int {
	return int(math.Ceil(s.Ascent() + s.Descent()))
}

// buildCarets computes the caret x position for every rune boundary
// 0..n of the line. The x values follow the line visually, not
// logically: boundaries inside a shaping cluster (a base rune plus its
// combining marks) snap to the cluster start, so a caret can never
// land inside a grapheme, and an RTL run maps its cluster edges one
// slot up (the caret before rune c sits at the run's right edge) while
// run junctions keep the position the two runs share, the way Pango
// places them. Runs continue each other's x, like the runs of a rich
// label on one shared baseline. Built once at shape time - the table
// is shared with every reader of the cached ShapedText, which never
// writes it.
func (s *ShapedText) buildCarets() []float64 {
	n := utf8.RuneCountInString(s.text)
	xs := make([]float64, n+1)
	for i := range xs {
		xs[i] = -1
	}
	if n == 0 {
		xs[0] = 0
		return xs
	}
	set := func(slot int, v float64) {
		if slot >= 0 && slot <= n && xs[slot] < 0 {
			xs[slot] = v
		}
	}
	x := 0.0 // origin of the current run
	for i := range s.runs {
		r := &s.runs[i]
		gx := 0.0 // pen within the run
		prev := -1
		for j := range r.out.Glyphs {
			g := &r.out.Glyphs[j]
			ti := r.start + g.TextIndex()
			if ti != prev {
				set(ti+r.rtlSlot(), x+gx)
			}
			prev = ti
			gx += f64(g.Advance)
		}
		if r.rtl {
			set(r.start, x+f64(r.out.Advance)) // before the first rune: the run's right edge
		} else {
			set(r.end, x+f64(r.out.Advance))
		}
		x += f64(r.out.Advance)
	}
	last := 0.0
	for i := range xs {
		if xs[i] < 0 {
			xs[i] = last
		} else {
			last = xs[i]
		}
	}
	return xs
}

// CaretPositions returns the caret x for every rune boundary 0..n at
// once - the table CaretX indexes, shared with every other reader of
// this line: read it, never modify it. Callers composing several runs
// into one line (rich labels) offset each run's table by its line x.
func (s *ShapedText) CaretPositions() []float64 {
	return s.carets
}

// CaretX returns the x offset of the caret placed before rune index
// caret, clamped to [0, rune count]. The x follows the line visually:
// before an RTL run's first rune it sits at that run's right edge.
func (s *ShapedText) CaretX(caret int) float64 {
	xs := s.carets
	if caret < 0 {
		caret = 0
	}
	if caret > len(xs)-1 {
		caret = len(xs) - 1
	}
	return xs[caret]
}

// CaretAt returns the rune boundary nearest x: the inverse of CaretX for
// hit-testing clicks in a text field, direction-agnostic because the
// table already follows the line visually.
func (s *ShapedText) CaretAt(x float64) int {
	xs := s.carets
	best := 0
	bestD := math.Abs(x - xs[0])
	for i := 1; i < len(xs); i++ {
		if d := math.Abs(x - xs[i]); d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

// rtlSlot maps a run's glyph cluster onto its caret slot: an RTL run's
// edges shift one up, because the caret before rune c sits at that
// run's right edge.
func (r *shapedRun) rtlSlot() int {
	if r.rtl {
		return 1
	}
	return 0
}

// AppendCaretBands appends the x spans covering the selected rune range
// [start, end) to buf and returns it: one span per visual run the range
// touches, left to right, so a selection across mixed-direction text
// highlights disjoint spans instead of spanning the middle. Spans are
// line-relative; callers offset them. The buffer is the caller's, kept
// across frames, so the render path stays allocation-free in the
// steady state.
func (s *ShapedText) AppendCaretBands(buf [][2]float64, start, end int) [][2]float64 {
	start = min(max(start, 0), len(s.carets)-1)
	end = min(max(end, start), len(s.carets)-1)
	if start >= end {
		return buf
	}
	x := 0.0 // origin of the current run
	for i := range s.runs {
		r := &s.runs[i]
		adv := f64(r.out.Advance)
		lo, hi := max(start, r.start), min(end, r.end)
		if lo < hi {
			var x0, x1 float64
			if r.rtl {
				// The caret table's junction convention collapses an RTL
				// run's outer edges onto one x; the band reads the run's
				// own geometry instead — visually from the left edge of
				// the last selected rune to the right edge of the first.
				x0 = s.carets[hi]
				x1 = x + adv
				if lo > r.start {
					x1 = s.carets[lo]
				}
			} else {
				x0, x1 = s.carets[lo], s.carets[hi]
			}
			if x1 < x0 {
				x0, x1 = x1, x0
			}
			if x1 > x0 {
				buf = append(buf, [2]float64{x0, x1})
			}
		}
		x += adv
	}
	return buf
}

// Text returns the string the run was shaped from.
func (s *ShapedText) Text() string { return s.text }

// Draw paints the line with its baseline at logical (x, baselineY),
// clipped to the canvas like every other primitive. Each run draws
// with its own face; every run was shaped at the logical pixel size
// and rasterizes at the canvas's device scale, so text stays crisp at
// any factor no matter which face supplied the glyph.
func (s *ShapedText) Draw(cv *Canvas, x, baselineY int, col Color) {
	clip := cv.clip
	if clip.Empty() {
		return
	}
	dev := cv.scale.float64()
	dotX, base := float64(float64(x)*dev), cv.deviceBaseline(baselineY)
	s.planMu.Lock()
	defer s.planMu.Unlock()
	plan := s.planAt(cv.scale)
	for k, p := range s.pens(dotX, base, dev) {
		fx, fy := penBucket(p.X), penBucket(p.Y)
		rg := &plan[k]
		if !rg.at(fx, fy) {
			*rg = resolveGlyph(p, fx, fy)
		}
		rg.draw(cv, clip, p, col)
	}
}

func (c *Canvas) deviceBaseline(baselineY int) float64 {
	return float64(divFloor(2*baselineY*c.scale.Num+c.scale.Denom, 2*c.scale.Denom))
}

// GlyphPen is one glyph of a face placed for drawing: its scale in device
// pixels per font unit and its baseline pen at the device point (X, Y).
type GlyphPen struct {
	Face        *Typeface
	GID         font.GID
	Scale, X, Y float64
}

func (s *ShapedText) pens(dotX, base, dev float64) iter.Seq2[int, GlyphPen] {
	return func(yield func(int, GlyphPen) bool) {
		k := 0
		for i := range s.runs {
			r := &s.runs[i]
			scale := s.px * dev / r.face.upem
			penX := dotX
			for j := range r.out.Glyphs {
				g := &r.out.Glyphs[j]
				if !yield(k, GlyphPen{Face: r.face, GID: g.GlyphID, Scale: scale, X: penX + float64(f64(g.XOffset)*dev), Y: base - float64(f64(g.YOffset)*dev)}) {
					return
				}
				k++
				penX += float64(f64(g.Advance) * dev)
			}
			dotX += float64(f64(r.out.Advance) * dev)
		}
	}
}

func (s *ShapedText) glyphCount() int {
	n := 0
	for i := range s.runs {
		n += len(s.runs[i].out.Glyphs)
	}
	return n
}

type glyphPlan struct {
	scale  DeviceScale
	glyphs []resolvedGlyph
}

func (s *ShapedText) planAt(scale DeviceScale) []resolvedGlyph {
	gp := &s.plan
	switch {
	case gp.glyphs == nil:
		gp.glyphs = make([]resolvedGlyph, s.glyphCount())
	case gp.scale != scale:
		clear(gp.glyphs)
	}
	gp.scale = scale
	return gp.glyphs
}

type glyphSource uint8

const (
	glyphUnresolved glyphSource = iota
	glyphBlank
	glyphOutline
	glyphOther
)

type resolvedGlyph struct {
	mask   *GlyphMask
	source glyphSource
	fx, fy uint8
}

func (rg resolvedGlyph) at(fx, fy uint8) bool {
	return rg.source != glyphUnresolved && rg.fx == fx && rg.fy == fy
}

func resolveGlyph(p GlyphPen, fx, fy uint8) resolvedGlyph {
	rg := resolvedGlyph{source: glyphOther, fx: fx, fy: fy}
	if p.Face.colorOf(p.GID).kind != colorNone {
		return rg
	}
	if g, ok := cachedOutlineRaster(p); ok {
		rg.source, rg.mask = glyphOutline, g
		return rg
	}
	if _, _, ok := bitmapPlacement(p); !ok {
		rg.source = glyphBlank
	}
	return rg
}

func (rg resolvedGlyph) draw(cv *Canvas, clip Rect, p GlyphPen, col Color) {
	switch rg.source {
	case glyphOutline:
		if cv.rec != nil {
			cv.recordGlyph(newGlyphOp(p, col, outlineGlyphRaster(rg.mask, p.X, p.Y)))
			return
		}
		at := rg.mask.bounds(p.X, p.Y)
		blitMask(cv, clip, rg.mask, at.X, at.Y, col)
	case glyphOther:
		drawGlyph(cv, clip, p, col)
	case glyphUnresolved, glyphBlank:
	}
}

// Draw paints a shaped line; see ShapedText.Draw.
func (t *Typeface) Draw(cv *Canvas, s *ShapedText, x, baselineY int, col Color) {
	s.Draw(cv, x, baselineY, col)
}

// drawGlyph paints one glyph at its pen into the clip: its COLR or OT-SVG color rendering when it has one,
// else the cached 8bpp coverage raster when the face has an outline,
// else the cached scaled bitmap strike (CBDT/sbix emoji).
func drawGlyph(cv *Canvas, clip Rect, p GlyphPen, col Color) {
	g := newGlyphOp(p, col, GlyphRasterOf(p, col))
	if cv.rec != nil {
		cv.recordGlyph(g)
		return
	}
	g.draw(cv, clip)
}

// draw paints g from its raster into the clip.
func (g *glyphOp) draw(cv *Canvas, clip Rect) {
	if cv.round.Active() {
		cv.rounded(func() { g.draw(cv, clip.Intersect(cv.clip)) })
		return
	}
	if m, at, ok := g.raster.Mask(); ok {
		blitMask(cv, clip, m, at.X, at.Y, g.col)
		return
	}
	if img, at, ok := g.raster.Color(); ok {
		if r := at.Intersect(clip); !r.Empty() {
			cv.drawRGBADevice(img.RGBA, at.X, at.Y, image.Rect(r.X, r.Y, r.X+r.W, r.Y+r.H), opaqueShaded)
		}
	}
}

// DrawGlyph paints the glyph p in col, as shaped text paints each: a
// Player's Glyph.
func (c *Canvas) DrawGlyph(p GlyphPen, col Color) {
	drawGlyph(c, c.clip, p, col)
}

// bounds is the device rect g covers.
func (g *glyphOp) bounds() Rect {
	at, _ := g.raster.bounds()
	return at
}

// blitMask tints one 8bpp coverage raster with col and blends it at
// device (ox, oy), the atlas's blit half. Coverage ramps the
// premultiplied channels exactly as the per-draw rasterizer always
// did, and every write goes through cv.blend, so the PushAlpha stack
// and source-over discipline hold by construction.
func blitMask(cv *Canvas, clip Rect, g *GlyphMask, ox, oy int, col Color) {
	if cv.round.Active() {
		cv.rounded(func() { blitMask(cv, clip.Intersect(cv.clip), g, ox, oy, col) })
		return
	}
	x0, y0 := max(ox, clip.X), max(oy, clip.Y)
	x1, y1 := min(ox+g.w, clip.X+clip.W), min(oy+g.h, clip.Y+clip.H)
	if x1 <= x0 {
		return
	}
	for y := y0; y < y1; y++ {
		row := (y - oy) * g.w
		cv.blendMask(x0, y, g.mask[row+x0-ox:row+x1-ox], col)
	}
}

// bitmapGlyph is what a face knows of a glyph's embedded bitmap
// without holding its pixels: its size in strike pixels, zero for a
// glyph with none in a supported format. mono marks a black-and-white
// strike: a mask that tints with the text color. Color bitmaps (emoji)
// paint their own pixels.
type bitmapGlyph struct {
	w, h      int
	mono      bool
	left, top float64
}

// bitmapPlacement is the device rect p's embedded bitmap covers,
// scaled to the device em and set off the pen by the strike's bearings;
// false when the glyph has no bitmap the face can draw. It needs the
// glyph's size and bearings alone, never its pixels.
func bitmapPlacement(p GlyphPen) (bitmapGlyph, Rect, bool) {
	t, scale := p.Face, p.Scale
	bg, ok := t.bitmap(p.GID)
	if !ok {
		return bitmapGlyph{}, Rect{}, false
	}
	ppem := t.bitmapPpem()
	if ppem <= 0 {
		return bitmapGlyph{}, Rect{}, false
	}
	// Device pixels per bitmap pixel: the strike renders one em at
	// ppem, the glyph's device em is scale*upem.
	f := scale * t.upem / ppem
	w := int(math.Ceil(float64(bg.w) * f))
	h := int(math.Ceil(float64(bg.h) * f))
	if w <= 0 || h <= 0 {
		return bitmapGlyph{}, Rect{}, false
	}
	return bg, Rect{X: int(math.Floor(p.X + float64(bg.left*scale))), Y: int(math.Round(p.Y - float64(bg.top*scale))), W: w, H: h}, true
}

// bitmapStrikeRaster is p's embedded bitmap scaled to the device em
// at its bitmapPlacement, from the strike cache (see
// cachedBitmapStrike); PNG and black-and-white formats decode, others
// report false.
func bitmapStrikeRaster(p GlyphPen) (GlyphRaster, bool) {
	bg, at, ok := bitmapPlacement(p)
	if !ok {
		return GlyphRaster{}, false
	}
	r, ok := cachedBitmapStrike(p.Face, p.GID, at.W, at.H, bg.mono)
	return r.placed(at), ok
}

// bitmap returns what gid's embedded bitmap is; ok is false when the
// face has none in a supported format. The answer caches per glyph: a
// PNG's header is read, never its pixels.
func (t *Typeface) bitmap(gid font.GID) (bitmapGlyph, bool) {
	if t.bitmaps == nil {
		t.bitmaps = make(map[font.GID]bitmapGlyph)
	}
	bg, ok := t.bitmaps[gid]
	if !ok {
		bg = bitmapInfo(t.face, gid)
		t.bitmaps[gid] = bg
	}
	return bg, bg.w > 0 && bg.h > 0
}

// bitmapInfo reads gid's embedded bitmap's size, kind and bearings.
func bitmapInfo(f *font.Face, gid font.GID) bitmapGlyph {
	bm, ok := f.GlyphDataBitmap(gid)
	if !ok {
		return bitmapGlyph{}
	}
	ext, ok := f.GlyphExtents(gid)
	if !ok {
		return bitmapGlyph{}
	}
	left, top := float64(ext.XBearing), float64(ext.YBearing)
	switch bm.Format {
	case font.PNG:
		cfg, err := png.DecodeConfig(bytes.NewReader(bm.Data))
		if err != nil {
			return bitmapGlyph{}
		}
		return bitmapGlyph{w: cfg.Width, h: cfg.Height, left: left, top: top}
	case font.BlackAndWhite, font.BlackAndWhiteByteAligned:
		return bitmapGlyph{w: bm.Width, h: bm.Height, mono: true, left: left, top: top}
	}
	return bitmapGlyph{}
}

// bitmapPixels decodes gid's embedded bitmap, nil when it has none in a
// supported format or its data is corrupt.
func bitmapPixels(f *font.Face, gid font.GID) image.Image {
	bm, ok := f.GlyphDataBitmap(gid)
	if !ok {
		return nil
	}
	switch bm.Format {
	case font.PNG:
		img, err := png.Decode(bytes.NewReader(bm.Data))
		if err != nil {
			return nil
		}
		return img
	case font.BlackAndWhite, font.BlackAndWhiteByteAligned:
		img := image.NewAlpha(image.Rect(0, 0, bm.Width, bm.Height))
		stride := 8 // bits per byte; byte-aligned rows pad per row
		if bm.Format == font.BlackAndWhite {
			stride = ((bm.Width + 7) / 8) * 8
		}
		for y := range bm.Height {
			for x := range bm.Width {
				bit := y*stride + x
				if bm.Data[bit/8]&(1<<(7-uint(bit%8))) != 0 {
					img.SetAlpha(x, y, color.Alpha{A: 255})
				}
			}
		}
		return img
	}
	return nil
}

// bitmapPpem returns the pixels-per-em of the largest embedded bitmap
// strike - the one the glyph loader selects when no resolution is
// requested - or 0 when the face has no strikes.
func (t *Typeface) bitmapPpem() float64 {
	if !t.strikeRead {
		t.strikeRead = true
		for _, s := range t.face.BitmapSizes() {
			t.strikePpem = math.Max(t.strikePpem, float64(s.XPpem))
		}
	}
	return t.strikePpem
}

// Wrap breaks text into lines of at most maxWidth pixels, filling
// greedily along Unicode UAX #14 break opportunities: each line takes
// as much as fits before the first opportunity that overflows. Breaks
// land where real typesetting puts them - at spaces, after hyphens,
// inside CJK runs - not only at ASCII spaces. A run with no break
// opportunity before the width, an unbreakable token, stays whole on
// its own line and overflows. Hard newlines split unconditionally;
// trailing spaces at a break and leading spaces of a continuation are
// dropped.
func (t *Typeface) Wrap(text string, maxWidth, px float64) []string {
	return WrapText(t, text, maxWidth, px)
}

// EllipsizeMode selects which end of an overflowing line the ellipsis
// replaces.
type EllipsizeMode uint8

const (
	// EllipsizeNone never truncates: long text overflows and clips.
	EllipsizeNone EllipsizeMode = iota
	// EllipsizeStart cuts from the front: "…cated text".
	EllipsizeStart
	// EllipsizeMiddle keeps the head and the tail: "trunc…text" - the
	// mode for paths and filenames, whose both halves identify them.
	EllipsizeMiddle
	// EllipsizeEnd cuts from the back: "truncated te…".
	EllipsizeEnd
)

// Ellipsis is the mark a truncated text carries where it was cut.
const Ellipsis = "…"

// ellipsizeText is the shaper-agnostic body of Ellipsize and
// EllipsizeText. Fitting text is returned unchanged; otherwise the text
// is shaped once and a binary search over the kept-rune count finds the
// longest truncation whose kept runes' advances plus the ellipsis' fit
// maxWidth - the kept prefix and suffix only ever grow with the count,
// so the search is monotone. The one candidate built is shaped to
// confirm it fits, since a cut can change kerning or a ligature at the
// seam, and gives up a rune while it does not. EllipsizeNone cuts from
// the end, the common default, so a stray None never silently
// overflows.
func ellipsizeText(s textShaper, text string, mode EllipsizeMode, maxWidth, px float64) string {
	full := s.Shape(text, px)
	if full.Advance() <= maxWidth {
		return text
	}
	n := len(full.carets) - 1
	room := maxWidth - s.Shape(Ellipsis, px).Advance()
	lo, hi := 0, n
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if keptAdvance(full, mode, mid, n) <= room {
			lo = mid
			continue
		}
		hi = mid - 1
	}
	for keep := lo; ; keep-- {
		cand := ellipsized(text, mode, keep, n)
		if keep == 0 || s.Shape(cand, px).Advance() <= maxWidth {
			return cand
		}
	}
}

// keptSplit is how many of the keep runes an ellipsis at mode keeps at
// the head; the rest come from the tail.
func keptSplit(mode EllipsizeMode, keep int) (head, tail int) {
	switch mode {
	case EllipsizeStart:
		return 0, keep
	case EllipsizeMiddle:
		head = keep - keep/2 // the head keeps the odd rune
		return head, keep - head
	}
	return keep, 0 // EllipsizeEnd, and EllipsizeNone as the safe reading
}

// keptAdvance is the advance the runes an ellipsis at mode keeps of
// full's n runes take in full.
func keptAdvance(full *ShapedText, mode EllipsizeMode, keep, n int) float64 {
	head, tail := keptSplit(mode, keep)
	return full.runeSpanAdvance(0, head) + full.runeSpanAdvance(n-tail, n)
}

// ellipsized builds text with keep of its n runes kept around the
// ellipsis at mode.
func ellipsized(text string, mode EllipsizeMode, keep, n int) string {
	head, tail := keptSplit(mode, keep)
	return text[:runeOffset(text, head)] + Ellipsis + text[runeOffset(text, n-tail):]
}

// runeOffset is the byte offset of rune index i in s.
func runeOffset(s string, i int) int {
	off := 0
	for ; i > 0 && off < len(s); i-- {
		_, size := utf8.DecodeRuneInString(s[off:])
		off += size
	}
	return off
}

// Advances are, for each i in 0..n, the advance of the glyphs whose
// clusters start at a rune before i, in the line's logical order.
type Advances []fixed.Int26_6

// Between is the width of the runes [a, b), whatever the direction of
// their runs.
func (e Advances) Between(a, b int) float64 { return f64(e[b] - e[a]) }

// AppendAdvances appends to before, the advances of what comes before the
// line or none, those of its first n runes.
func (s *ShapedText) AppendAdvances(before Advances, n int) Advances {
	if len(before) == 0 {
		before = make(Advances, 1, n+1)
	}
	from := len(before)
	ends := append(before, make(Advances, n)...)
	for i := range s.runs {
		r := &s.runs[i]
		for j := range r.out.Glyphs {
			g := &r.out.Glyphs[j]
			if ti := r.start + g.TextIndex(); ti < n {
				ends[from+ti] += g.Advance
			}
		}
	}
	for i := from; i < len(ends); i++ {
		ends[i] += ends[i-1]
	}
	return ends
}

// runeSpanAdvance sums the advances of the glyphs whose clusters start
// at a rune in [lo, hi), in either direction.
func (s *ShapedText) runeSpanAdvance(lo, hi int) float64 {
	if lo >= hi {
		return 0
	}
	adv := 0.0
	for i := range s.runs {
		r := &s.runs[i]
		if r.end <= lo || r.start >= hi {
			continue
		}
		for j := range r.out.Glyphs {
			g := &r.out.Glyphs[j]
			if ti := r.start + g.TextIndex(); ti >= lo && ti < hi {
				adv += f64(g.Advance)
			}
		}
	}
	return adv
}

// EllipsizeText shortens text so its advance fits maxWidth, cutting at
// mode and inserting an ellipsis; see Typeface.Ellipsize. Package-level
// so any Font - a lone typeface or a fallback chain - truncates through
// the same code path the methods use.
func EllipsizeText(f Font, text string, mode EllipsizeMode, maxWidth, px float64) string {
	return ellipsizeText(f, text, mode, maxWidth, px)
}

// WrapText breaks text into lines of at most maxWidth pixels; see Wrap.
// Package-level so any Font wraps through the same code path.
func WrapText(f Font, text string, maxWidth, px float64) []string {
	return wrapLines(f, text, maxWidth, px, wrapOptions)
}

// Ellipsize shortens text to fit maxWidth, replacing the cut remainder
// with an ellipsis. Text that already fits is returned unchanged. For
// the other cut points use EllipsizeText.
func (t *Typeface) Ellipsize(text string, maxWidth, px float64) string {
	return EllipsizeText(t, text, EllipsizeEnd, maxWidth, px)
}

// Alignment selects how a drawn run is positioned inside its box.
type Alignment uint8

// Text alignments: start (left for LTR lines), center, end.
const (
	AlignStart Alignment = iota
	AlignCenter
	AlignEnd
)

// textShaper is the shaping half of Font; the shared DrawAligned and
// line-breaking helpers work for any shaper, single face or chain.
type textShaper interface {
	Shape(s string, px float64) *ShapedText
	ShapeDir(s string, px float64, d text.Direction) *ShapedText
}

// drawAligned is the shared body of Typeface.DrawAligned and
// Chain.DrawAligned: skip when the box cannot hold one line of the
// font, position by the alignment mirrored for the paragraph's
// resolved base direction (start hugs the right edge when it resolves
// right to left), draw on the rounded line box.
func drawAligned(cv *Canvas, sh textShaper, s string, box Rect, px float64, col Color, h Alignment, d text.Direction) *ShapedText {
	st := sh.ShapeDir(s, px, d)
	if float64(box.H) < float64(st.LineHeight()) {
		return nil
	}
	x, baseline := AlignedPen(st, box, h, d)
	st.Draw(cv, x, baseline, col)
	return st
}

// AlignedPen is where an aligned draw puts sh's pen inside box: the
// alignment mirrored for a right-to-left line, the line centered
// vertically on its baseline. Decorations and carets drawn after a
// DrawAligned use it to land on the painted text.
func AlignedPen(sh *ShapedText, box Rect, h Alignment, d text.Direction) (x, baseline int) {
	if text.RTL(sh.Text(), d) {
		switch h {
		case AlignStart:
			h = AlignEnd
		case AlignEnd:
			h = AlignStart
		}
	}
	var fx float64
	switch h {
	case AlignCenter:
		fx = float64(box.X) + float64((float64(box.W)-sh.Advance())/2)
	case AlignEnd:
		fx = float64(box.X) + float64(box.W) - sh.Advance()
	default:
		fx = float64(box.X)
	}
	baseline = box.Y + int(math.Round(float64((float64(box.H)-float64(sh.LineHeight()))/2)+sh.Ascent()))
	return int(math.Round(fx)), baseline
}

// DrawAligned draws text inside box with the given alignment, skipping it
// entirely when the box cannot hold one line of the font. The guard uses
// the same rounded LineHeight the measurement reports.
func (t *Typeface) DrawAligned(cv *Canvas, s string, box Rect, px float64, col Color, h Alignment) *ShapedText {
	return drawAligned(cv, t, s, box, px, col, h, text.DirectionAuto)
}

// DrawAlignedDir draws text inside box under base direction d; start
// and end mirror for a right-to-left base. See text.Direction.
func (t *Typeface) DrawAlignedDir(cv *Canvas, s string, box Rect, px float64, col Color, h Alignment, d text.Direction) *ShapedText {
	return drawAligned(cv, t, s, box, px, col, h, d)
}

// Chain shapes mixed-script text across faces: every grapheme cluster goes
// to the face that draws it best (see FaceFor), so a line mixing latin,
// CJK, and emoji renders instead of drawing .notdef boxes, and no letter
// parts from its marks nor emoji from its selector. The picks cache per
// cluster, so repeated shapes pay one lookup per distinct one. Like
// Typeface, a chain is not safe for concurrent use.
type Chain struct {
	faces chainFaces
	// resolve, when set, is consulted for clusters none of faces draws
	// whole; returning nil keeps the cluster on the best of them, or on
	// the primary, rendering .notdef.
	resolve  func(cluster string, weight int) *Typeface
	listener FallbackListener
	fallback *fallbackFaces
	picks    map[string]*Typeface
	// tabular shapes every run through its face's tnum twin.
	tabular bool
	// features is the canonical OpenType feature list every run
	// shapes under.
	features string
	// variants memoizes the derived chains (Tabular, WithVariations)
	// by kind, so a style pass asking again gets the same chain - the
	// identity the shaping cache and restyle comparisons key on.
	variants map[string]*Chain

	cache *fontCaches
}

// chainFaces is a chain's own faces, its primary first: the face asked for,
// where the others are to fall back on.
type chainFaces []*Typeface

func (f chainFaces) Len() int { return len(f) }

func (f chainFaces) Covers(i int, r rune) bool { return f[i].Covers(r) }

func (f chainFaces) Color(i int) bool { return f[i].face.HasColorGlyphs() }

func (f chainFaces) Named(i int) bool { return i == 0 }

// Metrics reports the primary face's metrics; the CSS font-relative
// units all resolve against the primary face.
func (c *Chain) Metrics() FaceMetrics { return c.Primary().Metrics() }

// Primary is the chain's first face: the one variants resolve from.
func (c *Chain) Primary() *Typeface { return c.faces[0] }

// NewChain returns a chain shaping with primary and, for clusters it does
// not draw whole, the first face of fallback that draws them best. A nil
// primary panics here, naming the argument — the same nil-face contract the
// widget constructors enforce — instead of failing on the first Shape.
func NewChain(primary *Typeface, fallback ...*Typeface) *Chain {
	if primary == nil {
		panic("render.NewChain: nil primary")
	}
	c := &Chain{faces: slices.Insert(chainFaces(fallback), 0, primary), picks: map[string]*Typeface{}}
	c.cache = newFontCaches()
	return c
}

func (c *Chain) caches() *fontCaches { return c.cache }

// WithResolver installs a store-backed face picker for grapheme clusters
// neither the primary nor the fallback list draws whole, and returns the
// chain. It is asked at the CSS weight of the chain's primary, which text
// beside the cluster is set in, and answers with the face that draws the
// cluster best, or nil. It runs on a goroutine of its own, as it may read and
// parse font files: until it answers, such a cluster shapes with the chain's
// own faces and listener, nil for none, hears the miss. When answers change
// the shaping, lines shape anew under them and the listener hears it on that
// goroutine: the owner lays out and paints again what missed.
// internal/sysfont.Fallback wires one to the system font store.
func (c *Chain) WithResolver(resolve func(cluster string, weight int) *Typeface, listener FallbackListener) *Chain {
	c.resolve, c.listener = resolve, listener
	c.fallback = newFallbackFaces(c)
	return c
}

// PrewarmText implements Font: it resolves the clusters of s now, on the
// calling goroutine, so the first frame has their faces.
func (c *Chain) PrewarmText(s string) {
	if c.fallback == nil {
		return
	}
	changed := false
	rs := []rune(s)
	for start := 0; start < len(rs); {
		end := text.NextCluster(rs, start)
		changed = c.settle(rs[start:end]) || changed
		start = end
	}
	if changed {
		c.fallback.resolved()
	}
}

// settle resolves the fallback face for cluster unless the chain's own
// faces draw it whole, reporting whether the resolution changed.
func (c *Chain) settle(cluster []rune) bool {
	if _, fit := FaceFor(c.faces, cluster); fit == FitWhole {
		return false
	}
	return c.fallback.settle(string(cluster))
}

// Face returns the face cluster, one grapheme cluster, shapes with: the
// diagnostic view of the fallback decision, and a way for tests to pin which
// family a cluster lands on.
func (c *Chain) Face(cluster string) *Typeface {
	c.PrewarmText(cluster)
	f, _ := c.faceFor([]rune(cluster))
	return f
}

// Tabular returns the chain shaping with each face's tnum twin: digits
// on a uniform advance grid, what a clock or a numeric column wants.
// The variant keeps its own picks, so it never rewrites the base
// chain's.
func (c *Chain) Tabular() *Chain {
	return c.variant("tnum", func(n *Chain) { n.tabular = true })
}

// variant returns the memoized chain derived from c by derive under
// key, building it on first use with its own picks and variants.
func (c *Chain) variant(key string, derive func(n *Chain)) *Chain {
	if v, ok := c.variants[key]; ok {
		return v
	}
	n := *c
	n.picks = map[string]*Typeface{}
	n.variants = nil
	n.cache = newFontCaches()
	derive(&n)
	if c.fallback != nil {
		n.fallback = newFallbackFaces(&n)
	}
	if c.variants == nil {
		c.variants = map[string]*Chain{}
	}
	c.variants[key] = &n
	return &n
}

// faceFor returns the face cluster shapes with; pending while a face that
// may draw it better is on its way, the best of the chain's own standing in.
func (c *Chain) faceFor(cluster []rune) (f *Typeface, pending bool) {
	if f, ok := c.picks[string(cluster)]; ok {
		return f, false
	}
	best, fit := FaceFor(c.faces, cluster)
	f = c.faces[best]
	if fit != FitWhole && c.fallback != nil {
		answer, resolved := c.fallback.lookup(string(cluster))
		if !resolved {
			return c.styled(f), true
		}
		if answer != nil && (fit == FitNone || c.faces.worseThan(answer, cluster)) {
			f = answer
		}
	}
	f = c.styled(f)
	c.picks[string(cluster)] = f
	return f, false
}

// worseThan reports whether answer draws cluster better than any of f.
func (f chainFaces) worseThan(answer *Typeface, cluster []rune) bool {
	best, _ := FaceFor(append(slices.Clip(f), answer), cluster)
	return best == len(f)
}

func (c *Chain) styled(f *Typeface) *Typeface {
	if c.tabular {
		f = f.Tabular()
	}
	if c.features != "" {
		f = f.WithFeatureSpec(c.features)
	}
	return f
}

// Shape splits text into runs of consecutive clusters sharing a face and
// shapes each with it, on one shared baseline, serving repeats from the
// process-wide shaping cache like Typeface.Shape. Within that, the
// line resolves into directional runs (internal/text.BidiRuns) laid
// out in visual order, so mixed Hebrew/Arabic + Latin lines render
// reading-correct. The chain is the key:
// a chain held by the app reuses its entries across frames, and two
// chains over the same faces never collide. Empty text still shapes one
// primary run, so its metrics reserve the font's line height.
func (c *Chain) Shape(s string, px float64) *ShapedText {
	return c.ShapeDir(s, px, text.DirectionAuto)
}

// ShapeDir shapes under base direction d; see Chain.Shape and
// text.Direction.
func (c *Chain) ShapeDir(s string, px float64, d text.Direction) *ShapedText {
	return shapeDir(spaced{font: c}, s, px, d)
}

// ShapeRune shapes one rune; see Font.ShapeRune and Chain.Shape.
func (c *Chain) ShapeRune(r rune, px float64) *ShapedText {
	return shapeRune(spaced{font: c}, r, px)
}

// ShapeRunes shapes a rune slice; see Font.ShapeRunes.
func (c *Chain) ShapeRunes(rs []rune, px float64) *ShapedText {
	return c.ShapeDirRunes(rs, px, text.DirectionAuto)
}

// ShapeDirRunes shapes a rune slice under d; see Font.ShapeDirRunes.
func (c *Chain) ShapeDirRunes(rs []rune, px float64, d text.Direction) *ShapedText {
	return shapeDirRunes(spaced{font: c}, rs, px, d)
}

// heard passes s on, telling the listener when it shaped with a rune
// whose face is on its way.
func (c *Chain) heard(s *ShapedText) *ShapedText {
	if c.fallback != nil {
		c.fallback.missed(s)
	}
	return s
}

// shapeUncached does the run-splitting and shaping work, bypassing the
// cache: each directional run splits per covering face, shaped with its
// own embedding direction, and those of a right-to-left one laid out from
// its end (UAX #9 rule L2).
func (c *Chain) shapeUncached(s string, px float64, d text.Direction, sp Spacing) *ShapedText {
	if s == "" {
		return newShapedText(s, px, text.RTL(s, d), []shapedRun{c.Primary().shapeRun(nil, px, 0, false, sp)})
	}
	runs := make([]shapedRun, 0, 1)
	pending := false
	bidiPieces(s, d, func(piece []rune, start int, rtl bool) {
		var few [4]facedRunes
		faced, missed := c.faceRuns(few[:0], piece)
		pending = pending || missed
		if rtl {
			slices.Reverse(faced)
		}
		for _, f := range faced {
			runs = append(runs, f.face.shapeRun(piece[f.start:f.end], px, start+f.start, rtl, sp))
		}
	})
	sh := newShapedText(s, px, text.RTL(s, d), runs)
	sh.pending = pending
	return sh
}

// facedRunes is the runes [start, end) of a directional run that shape with
// face. A joining one is spaces and punctuation alone.
type facedRunes struct {
	face       *Typeface
	start, end int
	joining    bool
}

// faceRuns appends to dst the runs of piece that share a face, in logical
// order; pending while a face of theirs is on its way. Spaces and punctuation
// between two words of one face are drawn with it where it has them, so a
// sentence in a fallback's script stays in one font.
func (c *Chain) faceRuns(dst []facedRunes, piece []rune) (out []facedRunes, pending bool) {
	for at := 0; at < len(piece); {
		end := text.NextCluster(piece, at)
		cluster := piece[at:end]
		face, missed := c.faceFor(cluster)
		pending = pending || missed
		joining := !slices.ContainsFunc(cluster, func(r rune) bool { return !unicode.IsSpace(r) && !unicode.IsPunct(r) })
		last := len(dst) - 1
		switch {
		case last >= 0 && dst[last].face == face:
			dst[last].end = end
			dst[last].joining = dst[last].joining && joining
		case last >= 1 && dst[last].joining && dst[last-1].face == face && inWord(piece[dst[last].start-1]) && inWord(cluster[0]) && face.coversAll(piece[dst[last].start:dst[last].end]):
			dst = dst[:last]
			dst[last-1].end = end
			dst[last-1].joining = dst[last-1].joining && joining
		default:
			dst = append(dst, facedRunes{face: face, start: at, end: end, joining: joining})
		}
		at = end
	}
	return dst, pending
}

func inWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsMark(r) }

func (t *Typeface) coversAll(rs []rune) bool {
	return !slices.ContainsFunc(rs, func(r rune) bool { return !t.Covers(r) })
}

// Draw paints a shaped line; see ShapedText.Draw.
func (c *Chain) Draw(cv *Canvas, s *ShapedText, x, baselineY int, col Color) {
	s.Draw(cv, x, baselineY, col)
}

// DrawAligned draws text inside box with the given alignment; see
// Typeface.DrawAligned.
func (c *Chain) DrawAligned(cv *Canvas, s string, box Rect, px float64, col Color, h Alignment) *ShapedText {
	return drawAligned(cv, c, s, box, px, col, h, text.DirectionAuto)
}

// DrawAlignedDir draws text inside box under base direction d; start
// and end mirror for a right-to-left base. See text.Direction.
func (c *Chain) DrawAlignedDir(cv *Canvas, s string, box Rect, px float64, col Color, h Alignment, d text.Direction) *ShapedText {
	return drawAligned(cv, c, s, box, px, col, h, d)
}

// Wrap breaks text into lines of at most maxWidth pixels; see
// Typeface.Wrap.
func (c *Chain) Wrap(text string, maxWidth, px float64) []string {
	return wrapLines(c, text, maxWidth, px, wrapOptions)
}

// Ellipsize shortens text to fit maxWidth; see Typeface.Ellipsize.
func (c *Chain) Ellipsize(text string, maxWidth, px float64) string {
	return EllipsizeText(c, text, EllipsizeEnd, maxWidth, px)
}

// wrapLines is the shaper-agnostic body of Wrap: hard newlines split
// unconditionally, and each hard line fills greedily along its break
// opportunities (see wrapSoft) under the wrap options.
func wrapLines(s textShaper, txt string, maxWidth, px float64, o WrapOptions) []string {
	if txt == "" {
		return []string{""}
	}
	txt = hyphenPrep(txt, o.Hyphens)
	var lines []string
	first := maxWidth - o.Indent
	for hard := range strings.SplitSeq(txt, "\n") {
		for _, ln := range wrapSoft(s, strings.TrimSuffix(hard, "\r"), first, maxWidth, px, o) {
			lines = append(lines, hyphenRow(ln, o.Hyphens))
		}
		first = maxWidth
	}
	return lines
}

// wrapSoft greedily fills one hard line - no newlines - along its
// break opportunities, its first row first px wide and the rest
// width. The default computes the UAX #14 opportunities the
// typesetting segmenter yields; the options trade them: break-all
// and anywhere break at every grapheme cluster, keep-all keeps only
// the space and hyphen opportunities (CJK runs stay whole),
// break-spaces adds one after every preserved space, and preserved
// spaces ride the rows instead of being collapsed. Each opportunity
// ends a candidate line; the first one that overflows closes the line
// before its segment, so a run with no opportunity before the width -
// an unbreakable token - is accepted whole and overflows rather than
// disappearing, unless BreakWords splits it between clusters. At an
// unlimited width every candidate fits, so the line is one row,
// neither segmented nor shaped (see unwrapped). A candidate row's
// width is its runes' advances in the line shaped whole, so the line
// shapes once however many candidates it has, and a line that fits
// its first row whole is that row, never segmented.
func wrapSoft(s textShaper, line string, first, width, px float64, o WrapOptions) []string {
	if math.IsInf(first, 1) && math.IsInf(width, 1) {
		return []string{unwrapped(line, o)}
	}
	runes := []rune(line)
	if len(runes) == 0 {
		return []string{""}
	}
	lead := skipSpaces(runes, o)
	f := &rowRoom{runes: runes, ends: s.Shape(line, px).AppendAdvances(nil, len(runes)), spaces: o.Spaces, lead: lead, first: first, width: width}
	if f.fits(lead, len(runes)) {
		return []string{unwrapped(line, o)}
	}
	if o.graphemes() {
		fill := text.RowFill{}
		for end := 0; end < len(runes); {
			end = text.NextCluster(runes, end)
			if o.Spaces == SpacesBreak || end == len(runes) || runes[end] != ' ' {
				fill.Step(runes, end, f.fits)
			}
		}
		return rowTexts(runes, 0, fill.Breaks, o)
	}
	var seg segmenter.Segmenter
	if err := seg.InitWithString(line); err != nil {
		return []string{line} // invalid UTF-8: one overflowing line, never a failure
	}
	fill := text.RowFill{Start: lead, SplitWords: o.BreakWords}
	for it := seg.LineIterator(); it.Next(); {
		l := it.Line()
		end := l.Offset + len(l.Text)
		if o.Break == WrapWordKeepAll && end < len(runes) && !keepAllOK(runes, end) {
			continue
		}
		if o.Spaces == SpacesBreak {
			word := end
			for word > l.Offset && runes[word-1] == ' ' {
				word--
			}
			for sp := word + 1; sp < end; sp++ {
				fill.Step(runes, sp, f.fits)
			}
		}
		fill.Step(runes, end, f.fits)
	}
	return rowTexts(runes, lead, fill.Breaks, o)
}

// unwrapped is the one row wrapSoft fills from line when nothing
// overflows: the grapheme fill keeps the leading spaces and reads
// invalid UTF-8 as U+FFFD, the opportunity fill skips them and keeps
// invalid UTF-8 as it is, and both drop the trailing spaces unless
// spaces are preserved.
func unwrapped(line string, o WrapOptions) string {
	graphemes, valid := o.graphemes(), utf8.ValidString(line)
	switch {
	case !valid && graphemes:
		runes := []rune(line)
		return rowText(runes, 0, len(runes), o)
	case !valid, o.Spaces.preserved():
		return line
	case graphemes:
		return strings.TrimRight(line, " ")
	default:
		return strings.Trim(line, " ")
	}
}

func f266(px float64) fixed.Int26_6 {
	return fixed.Int26_6(int32(math.Round(px * 64)))
}

func f64(v fixed.Int26_6) float64 {
	return float64(float64(int32(v)) / 64)
}
