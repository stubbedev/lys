package render

import (
	"strconv"
	"strings"

	"golang.org/x/image/math/fixed"

	ot "github.com/stubbedev/lys/lib/third_party/typesetting/font/opentype"
	"github.com/stubbedev/lys/lib/third_party/typesetting/shaping"
)

// WordSep reports whether r is a CSS word separator: the characters
// word-spacing widens and justify distributes space across.
func WordSep(r rune) bool {
	return r == ' ' || r == '\u00a0' || r == '\u3000'
}

// WithFeatureSpec returns the face shaping with the OpenType features
// in spec on: the canonical `tag=value` list, semicolon separated, the
// form font-feature-settings and the font-variant properties compute
// to. Tags the face lacks are ignored by the shaper. Memoized, so the
// shaping cache keeps hitting; the empty spec returns the face itself.
func (t *Typeface) WithFeatureSpec(spec string) *Typeface {
	if spec == "" {
		return t
	}
	if v, ok := t.featured[spec]; ok {
		return v
	}
	feats, ok := parseFeatureSpec(spec)
	if !ok {
		return t
	}
	c := t.twin(func(c *Typeface) { c.features = feats })
	if t.featured == nil {
		t.featured = map[string]*Typeface{}
	}
	t.featured[spec] = c
	return c
}

// parseFeatureSpec reads the canonical feature list `tag=v;tag=v`:
// tags exactly four ASCII letters or digits, values non-negative
// integers or reals. It reports false on any malformed entry, so the
// caller keeps the base face.
func parseFeatureSpec(spec string) ([]shaping.FontFeature, bool) {
	var feats []shaping.FontFeature
	for kv := range strings.SplitSeq(spec, ";") {
		tag, val, ok := strings.Cut(kv, "=")
		if !ok || len(tag) != 4 {
			return nil, false
		}
		for i := range 4 {
			c := tag[i]
			if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
				return nil, false
			}
		}
		f, err := strconv.ParseFloat(val, 32)
		if err != nil || f < 0 {
			return nil, false
		}
		feats = append(feats, shaping.FontFeature{Tag: ot.MustNewTag(strings.ToLower(tag)), Value: uint32(f)})
	}
	return feats, true
}

// WithFeatureSpec returns the chain shaping with the OpenType features
// in spec on, whichever face a rune lands on (see
// Typeface.WithFeatureSpec).
func (c *Chain) WithFeatureSpec(spec string) *Chain {
	if spec == "" {
		return c
	}
	return c.variant("feat:"+spec, func(n *Chain) { n.features = spec })
}

// HyphensMode selects how WrapOptions treats soft hyphens.
type HyphensMode uint8

// Hyphen modes: none hides U+00AD entirely, manual breaks at it (the
// hyphen renders where a break lands), auto also needs a dictionary
// the engine does not ship and reads as manual.
const (
	HyphensOff HyphensMode = iota
	HyphensManual
	HyphensAuto
	// HyphensLegacy leaves soft hyphens untouched: the plain Wrap
	// path, which never read the CSS property and keeps shaping the
	// U+00AD glyph as before.
	HyphensLegacy
)

// WrapWordMode selects word-break.
type WrapWordMode uint8

// Word-break modes.
const (
	WrapWordNormal WrapWordMode = iota
	WrapWordBreakAll
	WrapWordKeepAll
)

// SpacesMode selects how a wrap treats spaces: white-space-collapse
// collapse, preserve and break-spaces.
type SpacesMode uint8

// Space modes: collapse drops the spaces a break rides on and those
// heading the continuation row; preserve keeps them on the rows,
// hanging past a row's end; break adds to preserve that spaces take
// their advance at a row's end and a row may break after any one of
// them (white-space: break-spaces is pre-wrap with those two changes).
const (
	SpacesCollapse SpacesMode = iota
	SpacesPreserve
	SpacesBreak
)

// preserved reports whether the spaces ride the rows.
func (m SpacesMode) preserved() bool { return m != SpacesCollapse }

// WrapOptions selects how WrapTextOpts breaks lines beyond the default
// UAX #14 fill: word-break, hyphens, line-break anywhere, and the
// white-space family's space preservation. The zero value is the plain
// WrapText behavior.
type WrapOptions struct {
	Break    WrapWordMode
	Hyphens  HyphensMode
	Anywhere bool
	Spaces   SpacesMode
	// BreakWords is overflow-wrap break-word and anywhere: a word that
	// overflows a row on its own breaks between grapheme clusters.
	BreakWords bool
	// Indent narrows the text's first row by that many pixels
	// (text-indent).
	Indent float64
}

// CollapseWhiteSpace applies CSS white-space collapsing (CSS Text 3
// §4.1.1) to a paragraph as normal and nowrap do: tabs read as spaces,
// each newline becomes a space, each run of spaces collapses to one,
// and the paragraph loses its leading and trailing spaces.
func CollapseWhiteSpace(s string) string { return collapseWhiteSpace(s, collapseNewlines) }

// CollapseSpaces is CollapseWhiteSpace as pre-line does it: the
// newlines stay, the spaces around them go, and every line loses its
// leading and trailing spaces.
func CollapseSpaces(s string) string { return collapseWhiteSpace(s, keepNewlines) }

// newlineRule is what white-space collapsing does with a newline.
type newlineRule uint8

const (
	collapseNewlines newlineRule = iota
	keepNewlines
)

func collapseWhiteSpace(s string, newlines newlineRule) string {
	var b strings.Builder
	b.Grow(len(s))
	space, lineStart := false, true
	for _, r := range strings.ReplaceAll(s, "\r\n", "\n") {
		switch {
		case r == '\n' && newlines == keepNewlines:
			b.WriteByte('\n')
			space, lineStart = false, true
		case r == ' ' || r == '\t' || r == '\n':
			space = !lineStart
		default:
			if space {
				b.WriteByte(' ')
			}
			b.WriteRune(r)
			space, lineStart = false, false
		}
	}
	return b.String()
}

// WrapTextOpts breaks text into lines of at most maxWidth pixels under
// the wrap options; see WrapText for the default behavior.
func WrapTextOpts(f Font, s string, maxWidth, px float64, o WrapOptions) []string {
	return wrapLines(f, s, maxWidth, px, o)
}

// wrapOptions is WrapText's default: the pre-CSS wrap behavior, with
// soft hyphens passed through untouched.
var wrapOptions = WrapOptions{Hyphens: HyphensLegacy}

// hyphenPrep strips or keeps the text's soft hyphens before wrapping:
// none hides them, manual and auto break at them, legacy passes them
// through for the plain wrap path.
func hyphenPrep(s string, m HyphensMode) string {
	if m == HyphensOff {
		return strings.ReplaceAll(s, "\u00ad", "")
	}
	return s
}

// hyphenRow cleans one wrapped row's soft hyphens: a row whose break
// landed on the soft hyphen ends with a real hyphen, and the row's
// other soft hyphens stay hidden (CSS: the hyphenation point renders
// only where the break happened).
func hyphenRow(row string, m HyphensMode) string {
	if m != HyphensManual && m != HyphensAuto || !strings.Contains(row, "\u00ad") {
		return row
	}
	if rest, ok := strings.CutSuffix(row, "\u00ad"); ok {
		return rest + "-"
	}
	return strings.ReplaceAll(row, "\u00ad", "")
}

// rowText closes one row from runes[a:b]: collapsed modes trim the
// trailing spaces the break rode on, preserved modes keep them.
func rowText(runes []rune, a, b int, o WrapOptions) string {
	row := string(runes[a:b])
	if !o.Spaces.preserved() {
		row = strings.TrimRight(row, " ")
	}
	return row
}

// rowTexts closes the rows of runes: the first begins at lead, and each
// of the others at a break.
func rowTexts(runes []rune, lead int, breaks []int, o WrapOptions) []string {
	rows := make([]string, 0, len(breaks)+1)
	for _, at := range breaks {
		rows = append(rows, rowText(runes, lead, at, o))
		lead = at
	}
	return append(rows, rowText(runes, lead, len(runes), o))
}

// skipSpaces is where a line's text begins past the spaces that collapse
// away at its head.
func skipSpaces(runes []rune, o WrapOptions) int {
	at := 0
	for !o.Spaces.preserved() && at < len(runes) && runes[at] == ' ' {
		at++
	}
	return at
}

// graphemes reports whether a row may end at every grapheme cluster:
// word-break break-all and line-break anywhere.
func (o WrapOptions) graphemes() bool { return o.Break == WrapWordBreakAll || o.Anywhere }

// rowRoom tells what fits the rows of one hard line, the first, which
// begins at lead, narrower by the text indent.
type rowRoom struct {
	runes        []rune
	ends         Advances
	spaces       SpacesMode
	lead         int
	first, width float64
}

// fits reports whether runes[a:b] fit the row that begins at a. Trailing
// spaces hang (or collapse away) and never push a row over, except
// under break-spaces, where they take their advance.
func (f *rowRoom) fits(a, b int) bool {
	if f.spaces != SpacesBreak {
		for b > a && f.runes[b-1] == ' ' {
			b--
		}
	}
	width := f.width
	if a <= f.lead {
		width = f.first
	}
	return f.ends.Between(a, b) <= width
}

// keepAllOK reports whether the UAX #14 opportunity at rune index end
// (a candidate row end) survives word-break keep-all: only spaces and
// hyphens may close a row; the CJK opportunities inside ideographic
// runs must not.
func keepAllOK(runes []rune, end int) bool {
	if end == 0 {
		return false
	}
	r := runes[end-1]
	return r == ' ' || r == '-'
}

// addWordSpacing widens the last glyph of every word-separator cluster
// by sp, and the run's advance with it (CSS word-spacing).
func addWordSpacing(run *shaping.Output, runes []rune, sp fixed.Int26_6) {
	gs := run.Glyphs
	for i := range gs {
		ti := gs[i].TextIndex()
		if ti < len(runes) && WordSep(runes[ti]) && (i == len(gs)-1 || gs[i+1].TextIndex() != ti) {
			gs[i].Advance += sp
			run.Advance += sp
		}
	}
}

// SeparatorCount reports how many word separators the line holds: the
// justify distribution divides the leftover width across them.
func (s *ShapedText) SeparatorCount() int {
	n := 0
	for _, r := range s.text {
		if WordSep(r) {
			n++
		}
	}
	return n
}

// DrawJustified paints the line like Draw with gap pixels added after
// every word separator: the justify distribution's per-space share,
// which the caller computed from the row's leftover width. Rows
// without separators draw exactly like Draw.
func (s *ShapedText) DrawJustified(cv *Canvas, x, baselineY int, col Color, gap float64) {
	clip := cv.clip
	if clip.Empty() {
		return
	}
	dev := cv.scale.float64()
	dotX := float64(float64(x) * dev)
	base := cv.deviceBaseline(baselineY)
	gap = float64(gap * dev)
	rs := []rune(s.text)
	for i := range s.runs {
		r := &s.runs[i]
		scale := s.px * dev / r.face.upem
		penX := dotX
		for j := range r.out.Glyphs {
			g := &r.out.Glyphs[j]
			drawGlyph(cv, clip, GlyphPen{Face: r.face, GID: g.GlyphID, Scale: scale, X: penX + float64(f64(g.XOffset)*dev), Y: base - float64(f64(g.YOffset)*dev)}, col)
			penX += float64(f64(g.Advance) * dev)
			ti := r.start + g.TextIndex()
			if ti < len(rs) && WordSep(rs[ti]) && (j == len(r.out.Glyphs)-1 || r.out.Glyphs[j+1].TextIndex() != g.TextIndex()) {
				penX += gap
			}
		}
		dotX += float64(f64(r.out.Advance)*dev) + float64(gap*float64(sepClusters(r, rs)))
	}
}

// sepClusters counts the run's separator clusters, the gaps
// DrawJustified adds inside the run once its own glyphs are spent.
func sepClusters(r *shapedRun, rs []rune) int {
	n := 0
	for j := range r.out.Glyphs {
		g := &r.out.Glyphs[j]
		ti := r.start + g.TextIndex()
		if ti < len(rs) && WordSep(rs[ti]) && (j == len(r.out.Glyphs)-1 || r.out.Glyphs[j+1].TextIndex() != g.TextIndex()) {
			n++
		}
	}
	return n
}
