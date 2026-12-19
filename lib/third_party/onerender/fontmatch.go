package onerender

import (
	"encoding/binary"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/css"
	"recursiveai.org/go/onefont"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// uniRange is one unicode-range interval (CSS Fonts 4 section 4.5).
type uniRange struct{ lo, hi rune }

func rangesContain(rs []uniRange, r rune) bool {
	for _, x := range rs {
		if r >= x.lo && r <= x.hi {
			return true
		}
	}
	return false
}

// rangedFont limits a font to its face's unicode-range: a character outside
// the ranges has no glyph here, so fallback moves on to the next face.
type rangedFont struct {
	onefont.Font
	rs []uniRange
}

func (f rangedFont) GlyphIndex(r rune) onefont.GlyphID {
	if !rangesContain(f.rs, r) {
		return 0
	}
	return f.Font.GlyphIndex(r)
}

// fontSet is what a page resolves fonts against: the host's catalog plus the
// faces of the document's @font-face rules. Faces of a document stay with
// its page, so a catalog shared by several pages never sees them.
type fontSet struct {
	host   *Fonts
	doc    []*docFace
	docBy  map[string][]*docFace
	chains map[string]*fontChain
	sized  map[string]bool // chain keys whose faces have an opsz axis
	gen    int
	res    Resolver
	lim    FontLimits // what a web font may take
	diag   func(DiagnosticKind, string)
	// dpr is the device pixel ratio vertical metrics are rounded to (at least 1).
	dpr      float64
	sig      string          // the @font-face rules, to tell whether they changed
	sigEnv   css.Environment // the media environment they were chosen under
	memo     [8]chainMemo    // the chains asked for last, so a repeat lookup builds no key
	memoAt   int
	pals     map[string]*palRule          // @font-palette-values rules, see palKey
	variants map[faceVariantKey]*FontFace // faces made for a run, see runFace
	ffv      map[string]featureValue      // @font-feature-values names, see ffvKey
	ffvSeq   int
	posCover map[positionKey]bool // whether a font has sub/superscript forms, see positionCovered
	root     *Style               // the root element's style, for rex, rch, rcap, ric and rlh
}

// chainMemo remembers the chain resolved for one set of font properties.
type chainMemo struct {
	fam     []string
	weight  float64
	style   FontStyle
	stretch float64
	size    float64
	angle   float64
	adjust  FontSizeAdjust
	region  string // cjkRegion of the language
	vars    []FontVariation
	noOpsz  bool
	chain   *fontChain
}

func newFontSet(host *Fonts) *fontSet {
	if host == nil {
		host = &Fonts{}
	}
	return &fontSet{host: host, gen: -1}
}

// fontChain is the resolved font list of a style: the matched faces in
// order, then the default fallbacks.
type fontChain struct {
	faces []*FontFace
	chain *onefont.FallbackChain
	// primary is the first available face (CSS Fonts 4 section 5.1);
	// primaryIdx is its index in the chain and nlist the number of leading
	// entries that came from the author's list (or the language's standard font).
	primary    *FontFace
	primaryIdx int
	nlist      int
	// adj is the style's font-size-adjust, which sizeFor applies per face.
	adj FontSizeAdjust
	// set is the font set the chain belongs to; it knows the device pixel
	// ratio the metrics are rounded at.
	set *fontSet
}

// quotedGeneric marks a family name written in quotes that spells a generic
// keyword: it names a family, not the generic.
const quotedGeneric = '"'

// familyGroups returns the face groups a family name selects, in the order
// character matching tries them. A host family is one group; the faces of an
// @font-face family form one group per distinct unicode-range.
func (s *fontSet) familyGroups(name string) [][]*FontFace {
	quoted := false
	if len(name) > 0 && name[0] == quotedGeneric {
		name, quoted = name[1:], true
	}
	key := asciiLower(name)
	if ds := s.docBy[key]; len(ds) > 0 && (quoted || !genericKeywords[key]) {
		var groups [][]*FontFace
		var sigs []string
		for _, d := range ds {
			ff := d.load(s)
			if ff == nil {
				continue
			}
			sig := rangeSig(ff.ranges)
			gi := -1
			for i, x := range sigs {
				if x == sig {
					gi = i
				}
			}
			if gi < 0 {
				sigs = append(sigs, sig)
				groups = append(groups, nil)
				gi = len(groups) - 1
			}
			groups[gi] = append(groups[gi], ff)
		}
		// A later rule's range wins over an earlier one for the characters
		// both cover, so the groups are tried last rule first.
		for i, j := 0, len(groups)-1; i < j; i, j = i+1, j-1 {
			groups[i], groups[j] = groups[j], groups[i]
		}
		if len(groups) > 0 {
			return groups
		}
	}
	if s.host.sys != nil && !genericKeywords[key] && len(s.host.byName[key]) == 0 {
		if fs := s.host.systemFaces(key); len(fs) > 0 {
			return [][]*FontFace{fs}
		}
	}
	if fs := s.host.hostFaces(key); len(fs) > 0 {
		return [][]*FontFace{fs}
	}
	return nil
}

func rangeSig(rs []uniRange) string {
	var b strings.Builder
	for _, r := range rs {
		b.WriteString(strconv.Itoa(int(r.lo)))
		b.WriteByte('-')
		b.WriteString(strconv.Itoa(int(r.hi)))
		b.WriteByte(',')
	}
	return b.String()
}

// matchFace picks the face of a family for a style by CSS Fonts 4 section
// 5.2: width first, then style, then weight, each narrowing the set. Ties go
// to the face registered last, as a later @font-face rule overrides an
// earlier one.
func matchFace(faces []*FontFace, weight float64, style FontStyle, stretch float64) *FontFace {
	return matchFaceAngle(faces, weight, style, defaultOblique, stretch)
}

// defaultOblique is the angle of font-style: oblique written without one
// (CSS Fonts 4 section 2.3).
const defaultOblique = 14

// matchFaceAngle is matchFace for a style that may be an oblique of a given
// angle in degrees.
func matchFaceAngle(faces []*FontFace, weight float64, style FontStyle, angle, stretch float64) *FontFace {
	switch len(faces) {
	case 0:
		return nil
	case 1:
		return faces[0]
	}
	set := make([]*FontFace, len(faces))
	copy(set, faces)
	set = narrow(set, func(f *FontFace) [2]float64 { return stretchRank(f, stretch) })
	set = narrow(set, func(f *FontFace) [2]float64 { return styleRank(f, style, angle) })
	set = narrow(set, func(f *FontFace) [2]float64 { return weightRank(f, weight) })
	return set[len(set)-1]
}

// narrow keeps the candidates with the lowest rank, in their order.
func narrow(set []*FontFace, rank func(*FontFace) [2]float64) []*FontFace {
	best := [2]float64{math.Inf(1), math.Inf(1)}
	for _, f := range set {
		r := rank(f)
		if r[0] < best[0] || r[0] == best[0] && r[1] < best[1] {
			best = r
		}
	}
	out := set[:0]
	for _, f := range set {
		if rank(f) == best {
			out = append(out, f)
		}
	}
	return out
}

// stretchRank: a face whose width range holds the wanted width is exact; at
// 100% and below narrower faces come before wider ones, above 100% the other
// way round, each by distance.
func stretchRank(f *FontFace, s float64) [2]float64 {
	switch {
	case s >= f.sMin && s <= f.sMax:
		return [2]float64{0, 0}
	case s <= 100:
		if f.sMax < s {
			return [2]float64{1, s - f.sMax}
		}
		return [2]float64{2, f.sMin - s}
	default:
		if f.sMin > s {
			return [2]float64{1, f.sMin - s}
		}
		return [2]float64{2, s - f.sMax}
	}
}

func styleRank(f *FontFace, st FontStyle, angle float64) [2]float64 {
	switch st {
	case FontStyleItalic:
		switch f.style {
		case FontStyleItalic:
			return [2]float64{0, 0}
		case FontStyleOblique:
			return [2]float64{1, 0}
		}
		return [2]float64{2, 0}
	case FontStyleOblique:
		if f.webFont {
			// Web fonts are matched on one slope scale: normal at 0, italic at
			// 14 degrees, oblique at its angle range, against the wanted angle
			// (observed in browsers; CSS Fonts 4 section 5.2 gives the
			// direction of preference).
			switch f.style {
			case FontStyleOblique:
				return obliqueRank(f.oMin, f.oMax, angle)
			case FontStyleItalic:
				return obliqueRank(defaultOblique, defaultOblique, angle)
			}
			return obliqueRank(0, 0, angle)
		}
		// An installed font is asked for by slant only: an oblique request
		// takes an oblique face, then an italic one, then a normal one, with
		// no regard for the angle, except that a leaning-back (negative) angle
		// takes the upright face.
		if angle < 0 {
			switch f.style {
			case FontStyleNormal:
				return [2]float64{0, 0}
			case FontStyleOblique:
				return [2]float64{1, 0}
			}
			return [2]float64{2, 0}
		}
		switch f.style {
		case FontStyleOblique:
			return [2]float64{0, 0}
		case FontStyleItalic:
			return [2]float64{1, 0}
		}
		return [2]float64{2, 0}
	}
	switch f.style {
	case FontStyleNormal:
		return [2]float64{0, 0}
	case FontStyleOblique:
		return [2]float64{1, 0}
	}
	return [2]float64{2, 0}
}

// obliqueRank orders a face whose slope range is [lo, hi] for a wanted
// oblique angle a: exact when the range holds a; for a of 11 degrees or more
// the larger slopes come first, nearest first, then the smaller ones; below 11
// the smaller come first.
func obliqueRank(lo, hi, a float64) [2]float64 {
	switch {
	case a >= lo && a <= hi:
		return [2]float64{0, 0}
	case a >= 11:
		if lo > a {
			return [2]float64{1, lo - a}
		}
		return [2]float64{2, a - hi}
	default:
		if hi < a {
			return [2]float64{1, a - hi}
		}
		return [2]float64{2, lo - a}
	}
}

// weightRank follows the search order of CSS Fonts 4 section 5.2: for 400 the
// faces up to 500 come first (400 before 500), then lighter ones, then
// heavier; for 500, 500 then 400, then lighter, then heavier; below 400 the
// lighter come first, above 500 the heavier.
func weightRank(f *FontFace, w float64) [2]float64 {
	lo, hi := f.wMin, f.wMax
	if w >= lo && w <= hi {
		return [2]float64{0, 0}
	}
	below := hi < w
	switch {
	case w >= 400 && w <= 500:
		if !below { // heavier than wanted
			if lo <= 500 {
				return [2]float64{1, lo - w}
			}
			return [2]float64{3, lo - w}
		}
		return [2]float64{2, w - hi}
	case w < 400:
		if below {
			return [2]float64{1, w - hi}
		}
		return [2]float64{2, lo - w}
	}
	if !below {
		return [2]float64{1, lo - w}
	}
	return [2]float64{2, w - hi}
}

// resolve returns the font chain of a style.
func (s *fontSet) resolve(st *Style) *fontChain {
	if s.gen != s.host.gen {
		s.chains, s.sized, s.gen = nil, nil, s.host.gen
		s.memo = [8]chainMemo{}
	}
	region := cjkRegion(st.Lang)
	for i := range s.memo {
		m := &s.memo[(s.memoAt+len(s.memo)-i)%len(s.memo)]
		if m.chain != nil && m.weight == st.FontWeight && m.style == st.FontStyle && m.stretch == st.FontStretch && m.size == st.FontSize && m.angle == st.FontObliqueAngle && m.adjust == st.FontSizeAdjust && m.noOpsz == st.FontOpticalNone && m.region == region && slices.Equal(m.fam, st.FontFamily) && slices.Equal(m.vars, st.FontVariations) {
			return m.chain
		}
	}
	c := s.resolveSlow(st)
	s.memoAt = (s.memoAt + 1) % len(s.memo)
	s.memo[s.memoAt] = chainMemo{slices.Clone(st.FontFamily), st.FontWeight, st.FontStyle, st.FontStretch, st.FontSize, st.FontObliqueAngle, st.FontSizeAdjust, region, slices.Clone(st.FontVariations), st.FontOpticalNone, c}
	return c
}

func (s *fontSet) resolveSlow(st *Style) *fontChain {
	var kb strings.Builder
	for _, n := range st.FontFamily {
		kb.WriteString(n)
		kb.WriteByte(0)
	}
	kb.WriteString(strconv.FormatFloat(st.FontWeight, 'f', -1, 64))
	kb.WriteByte('|')
	kb.WriteString(strconv.Itoa(int(st.FontStyle)))
	if st.FontStyle == FontStyleOblique {
		kb.WriteString(strconv.FormatFloat(st.FontObliqueAngle, 'f', -1, 64))
	}
	kb.WriteByte('|')
	kb.WriteString(strconv.FormatFloat(st.FontStretch, 'f', -1, 64))
	kb.WriteString(st.FontSizeAdjust.key())
	kb.WriteString(cjkRegion(st.Lang)) // the regional face of an unlisted family
	for _, v := range st.FontVariations {
		kb.WriteString("|" + v.Tag + "=" + strconv.FormatFloat(v.Value, 'f', -1, 64))
	}
	if st.FontOpticalNone {
		kb.WriteString("|opsz-none")
	}
	base := kb.String()
	key := base
	if s.sized[base] {
		key += "|" + strconv.FormatFloat(st.FontSize, 'f', -1, 64)
	}
	if c, ok := s.chains[key]; ok {
		return c
	}
	c, sized := s.build(st)
	if sized {
		if s.sized == nil {
			s.sized = map[string]bool{}
		}
		s.sized[base] = true
		key = base + "|" + strconv.FormatFloat(st.FontSize, 'f', -1, 64)
	}
	if s.chains == nil || len(s.chains) > 4096 {
		s.chains = map[string]*fontChain{}
	}
	s.chains[key] = c
	return c
}

var scriptRanges = []uniRange{{0x0600, 0x10FFFF}}

type chainEntry struct {
	ff   *FontFace
	font onefont.Font
	list bool // came from the author's family list
	only bool // used only for the characters of a script block, never as the primary face
}

func (s *fontSet) build(st *Style) (*fontChain, bool) {
	var ents []chainEntry
	seen := map[*FontFace]bool{}
	sized := false
	add := func(ff *FontFace, list bool) {
		if ff == nil || seen[ff] {
			return
		}
		seen[ff] = true
		var font onefont.Font = ff.Face
		if len(ff.varAxes) > 0 {
			var sz bool
			font, sz = ff.instance(st)
			sized = sized || sz
		}
		if len(ff.ranges) > 0 {
			font = rangedFont{font, ff.ranges}
		}
		ents = append(ents, chainEntry{ff, font, list, false})
	}
	for _, n := range st.FontFamily {
		for _, g := range s.familyGroups(n) {
			add(matchFaceAngle(g, st.FontWeight, st.FontStyle, st.FontObliqueAngle, st.FontStretch), true)
		}
		// system-ui is the platform's interface font, which follows the
		// language: for Japanese, Korean and Chinese the regional CJK face
		// supplies the ideographs the Latin face lacks (CSS Fonts 4 section 2.1.1).
		if asciiLower(n) == "system-ui" {
			if reg := cjkRegion(st.Lang); reg != "" {
				add(matchFaceAngle(s.host.byName["noto sans cjk "+reg], st.FontWeight, st.FontStyle, st.FontObliqueAngle, st.FontStretch), true)
			}
		}
	}
	// Characters outside the Latin, Greek and Cyrillic blocks go to an
	// opt-in script font before the default fonts: browsers ask the system
	// for the font that fits the script best, and a script's own font beats
	// the Liberation fonts, which cover little of it (observed in browsers).
	// They come as regular faces, from which bold is synthesised.
	for _, fam := range s.host.registeredOrder() {
		fs := s.host.byName[fam]
		if len(fs) > 0 && fs[0].optional {
			if ff := matchFaceAngle(fs, 400, st.FontStyle, st.FontObliqueAngle, st.FontStretch); ff != nil && !seen[ff] {
				var font onefont.Font = ff.Face
				if len(ff.varAxes) > 0 {
					font, _ = ff.instance(st)
				}
				ents = append(ents, chainEntry{ff, rangedFont{font, scriptRanges}, false, true})
			}
		}
	}
	// Default faces after the author's list: serif (the standard font browsers use when no listed family exists), sans-serif, monospace,
	// then every other registered family in registration order.
	for _, g := range []string{"serif", "sans-serif", "monospace"} {
		if fs := s.host.hostFaces(g); len(fs) > 0 {
			add(matchFaceAngle(fs, st.FontWeight, st.FontStyle, st.FontObliqueAngle, st.FontStretch), false)
		}
	}
	// A symbol font meant as a fallback is asked before the remaining families:
	// the system matcher offers it ahead of the text faces that carry a few
	// symbols of their own (observed in browsers).
	for _, ff := range s.host.fallback {
		add(ff, false)
	}
	for _, ff := range s.host.sysFB {
		add(ff, false)
	}
	for _, fam := range s.host.registeredOrder() {
		add(matchFaceAngle(s.host.byName[fam], 400, st.FontStyle, st.FontObliqueAngle, st.FontStretch), false)
	}
	if reg := cjkRegion(st.Lang); reg != "" {
		listed := false
		for _, e := range ents {
			listed = listed || e.list && (len(e.ff.ranges) == 0 || rangesContain(e.ff.ranges, ' '))
		}
		if !listed {
			// With no family of the list installed, browsers set the
			// language's standard font, which for Japanese, Korean and
			// Chinese is the regional CJK face (observed in browsers).
			if ff := matchFaceAngle(s.host.byName["noto sans cjk "+reg], st.FontWeight, st.FontStyle, st.FontObliqueAngle, st.FontStretch); ff != nil {
				ents = append([]chainEntry{{ff: ff, font: ff.Face, list: true}}, ents...)
			}
		}
	}
	c := &fontChain{adj: st.FontSizeAdjust, set: s}
	fonts := make([]onefont.Font, len(ents))
	for i, e := range ents {
		c.faces = append(c.faces, e.ff)
		fonts[i] = e.font
	}
	// Emoji sequences take the first colour font that covers them, as in
	// browsers.
	c.chain = onefont.NewFallbackChain(fonts...).WithEmojiPresentation()
	// The first available font (CSS Fonts 4 section 5.1): the first listed
	// family whose face covers U+0020.
	for _, e := range ents {
		if e.list && (len(e.ff.ranges) == 0 || rangesContain(e.ff.ranges, ' ')) {
			c.primary = e.ff
			break
		}
	}
	if c.primary == nil && len(ents) > 0 {
		for _, e := range ents {
			if !e.only && (len(e.ff.ranges) == 0 || rangesContain(e.ff.ranges, ' ')) {
				c.primary = e.ff
				break
			}
		}
		if c.primary == nil {
			c.primary = ents[0].ff
		}
	}
	foundPrimary := false
	for i, e := range ents {
		if e.list {
			c.nlist = i + 1
		}
		if e.ff == c.primary && !foundPrimary {
			c.primaryIdx, foundPrimary = i, true
		}
	}
	return c, sized
}

// instance returns the face at the design the style asks for, and whether the
// design depends on the font size (an opsz axis).
func (ff *FontFace) instance(st *Style) (onefont.Font, bool) {
	vars := ff.instVars[:0]
	defer func() { ff.instVars = vars[:0] }()
	sized := false
	for _, ax := range ff.varAxes {
		switch ax.Tag.String() {
		case "wght":
			vars = append(vars, onefont.Variation{Tag: ax.Tag, Value: float32(clampF(st.FontWeight, ff.wMin, ff.wMax))})
		case "wdth":
			vars = append(vars, onefont.Variation{Tag: ax.Tag, Value: float32(clampF(st.FontStretch, ff.sMin, ff.sMax))})
		case "ital":
			// A face from an @font-face rule uses an axis only when its
			// font-style descriptor says so (CSS Fonts 4 section 4.4); a
			// registered font is judged by the request alone.
			if ff.webFont {
				if ff.style == FontStyleItalic && st.FontStyle == FontStyleItalic {
					vars = append(vars, onefont.Variation{Tag: ax.Tag, Value: 1})
				}
			} else if st.FontStyle == FontStyleItalic && ff.style == FontStyleNormal {
				vars = append(vars, onefont.Variation{Tag: ax.Tag, Value: 1})
			}
		case "slnt":
			if ff.webFont {
				if ff.style == FontStyleOblique {
					angle := 0.0
					switch st.FontStyle {
					case FontStyleItalic:
						angle = 14
					case FontStyleOblique:
						angle = st.FontObliqueAngle
					}
					vars = append(vars, onefont.Variation{Tag: ax.Tag, Value: float32(-clampF(angle, ff.oMin, ff.oMax))})
				}
			} else if st.FontStyle != FontStyleNormal && ff.style == FontStyleNormal && !hasAxis(ff.varAxes, "ital") {
				vars = append(vars, onefont.Variation{Tag: ax.Tag, Value: -14})
			}
		case "opsz":
			if !st.FontOpticalNone {
				sized = true
				vars = append(vars, onefont.Variation{Tag: ax.Tag, Value: float32(st.FontSize)})
			}
		}
	}
	for _, list := range [2][]FontVariation{ff.vars, st.FontVariations} {
		for _, v := range list {
			vars = append(vars, onefont.Variation{Tag: onefont.MakeTag(v.Tag), Value: float32(v.Value)})
			if v.Tag == "opsz" {
				sized = false
			}
		}
	}
	if len(vars) == 0 {
		return ff.Face, false
	}
	k := ff.instKey[:0]
	for _, v := range vars {
		k = binary.BigEndian.AppendUint32(k, uint32(v.Tag))
		k = strconv.AppendFloat(k, float64(v.Value), 'f', -1, 32)
		k = append(k, ';')
	}
	ff.instKey = k
	if f, ok := ff.insts[string(k)]; ok {
		return f, sized
	}
	in, err := ff.Face.Instance(slices.Clone(vars)...)
	var f onefont.Font = ff.Face
	if err == nil {
		f = in
	}
	if ff.insts == nil || len(ff.insts) > 256 {
		ff.insts = map[string]onefont.Font{}
	}
	ff.insts[string(k)] = f
	return f, sized
}

func hasAxis(axes []onefont.Axis, tag string) bool {
	for _, a := range axes {
		if a.Tag.String() == tag {
			return true
		}
	}
	return false
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// scale returns the factor from font units to px at a font size, with the
// face's size-adjust applied.
func (ff *FontFace) scale(size float64) float64 {
	return float64(size*ff.over.sizeAdjust) / ff.upem
}

// fontMetrics are the vertical metrics of the primary face at a size, in px.
type fontMetrics struct {
	ascent, descent, lineGap     float64
	xHeight, capHeight           float64
	underlinePos, underlineThick float64
	zeroAdvance                  float64
	// zeroMissing says the face has no glyph for "0", so zeroAdvance is the
	// fallback of half an em.
	zeroMissing  bool
	spaceAdvance float64
	// under says ascent and descent were swapped for a frame that puts the
	// font's under side first (see layoutCtx.metricsFor).
	under bool
	// q is the device pixels per px the vertical metrics were rounded to;
	// zero means whole px.
	q float64
}

// metrics returns the metrics of the chain's primary face at size px. As
// observed in browsers, ascent and descent are rounded to whole px
// individually and the line gap is rounded too, so "normal" line heights are
// whole numbers.
func (c *fontChain) metrics(size float64) fontMetrics {
	if c.primary == nil {
		return fontMetrics{ascent: size * 0.8, descent: size * 0.2}
	}
	q := 1.0
	if c.set != nil && c.set.dpr > 1 {
		q = c.set.dpr
	}
	return c.primary.metricsQ(c.sizeFor(c.primary, size), q)
}

// metricsAt returns the face's vertical metrics at size px, rounded as
// fontChain.metrics describes.
func (ff *FontFace) metricsAt(size float64) fontMetrics { return ff.metricsQ(size, 1) }

// metricsQ is metricsAt rounding ascent, descent and line gap to whole
// device pixels, 1/q px: browsers lay out in device pixels, so at a device
// scale factor of 2 a 21.72px ascent is 43 device pixels, 21.5px.
func (ff *FontFace) metricsQ(size, q float64) fontMetrics {
	m := ff.m
	asc, desc, gap := float64(m.Ascender), float64(-m.Descender), float64(m.LineGap)
	if m.UseTypoMetrics || (m.Ascender == 0 && m.Descender == 0) {
		if m.TypoAscent != 0 || m.TypoDescent != 0 {
			asc, desc, gap = float64(m.TypoAscent), float64(-m.TypoDescent), float64(m.TypoLineGap)
		} else {
			asc, desc = float64(m.WinAscent), float64(m.WinDescent)
		}
	}
	k := ff.scale(size)
	r := fontMetrics{
		q:              q,
		ascent:         math.Round(float64(asc*k)*q) / q,
		descent:        math.Round(float64(desc*k)*q) / q,
		lineGap:        math.Round(float64(gap*k)*q) / q,
		xHeight:        float64(m.XHeight) * k,
		capHeight:      float64(m.CapHeight) * k,
		underlinePos:   float64(m.UnderlinePosition) * k,
		underlineThick: float64(m.UnderlineThickness) * k,
	}
	// A font whose ascent and descent fill the em exactly, with no line gap
	// (a test font such as Ahem), is not rounded: its glyph boxes then tile
	// the line box exactly, as they do in browsers that grid-fit it, so a
	// square glyph covers whole pixels from the top of its line.
	if q == 1 && gap == 0 && ff.over.ascent < 0 && ff.over.descent < 0 && math.Abs(float64((asc+desc)*k)-size) < 1e-6 {
		// Rounded to a millionth of a pixel so arithmetic noise (0.8 * 35)
		// does not make equal baselines differ.
		r.ascent, r.descent = math.Round(float64(asc*k)*1e6)/1e6, math.Round(float64(desc*k)*1e6)/1e6
	}
	// Observed in browsers at a device scale factor above one, where glyphs
	// are positioned at sub-pixel offsets: a descent that rounded down gives
	// one device pixel back from the ascent, so the descent of the glyphs is
	// not cut off.
	if q > 1 && r.ascent >= 1/q && r.descent*q < float64(desc*k)*q {
		r.descent += 1 / q
		r.ascent -= 1 / q
	}
	// The @font-face metric descriptors are fractions of the used size, which
	// size-adjust has already scaled (CSS Fonts 4 section 4.6).
	used := float64(size * ff.over.sizeAdjust)
	if ff.over.ascent >= 0 {
		r.ascent = math.Round(float64(ff.over.ascent * used))
	}
	if ff.over.descent >= 0 {
		r.descent = math.Round(float64(ff.over.descent * used))
	}
	if ff.over.lineGap >= 0 {
		r.lineGap = math.Round(float64(ff.over.lineGap * used))
	}
	if r.xHeight == 0 {
		r.xHeight = size * 0.5
	}
	// CSS Values 4 section 6.1.1: when the width of "0" cannot be found the
	// ch unit is taken as half an em.
	if g := ff.Face.GlyphIndex('0'); g != 0 {
		r.zeroAdvance = float64(ff.Face.Advance(g)) * k
	} else {
		r.zeroAdvance, r.zeroMissing = size*0.5, true
	}
	r.spaceAdvance = float64(ff.Face.Advance(ff.Face.GlyphIndex(' '))) * k
	return r
}

// cjkRegion maps a language tag to the suffix of the Noto Sans CJK family for
// it: "jp", "kr", "sc", "tc" or "hk", or "" for any other language.
func cjkRegion(lang string) string {
	if len(lang) < 2 {
		return ""
	}
	l := asciiLower(lang)
	switch {
	case hasLangPrefix(l, "ja"):
		return "jp"
	case hasLangPrefix(l, "ko"):
		return "kr"
	case hasLangPrefix(l, "zh"):
		switch {
		case hasLangPrefix(l[2:], "-hk"), hasLangPrefix(l[2:], "-mo"):
			return "hk"
		case hasLangPrefix(l[2:], "-hant"), hasLangPrefix(l[2:], "-tw"):
			return "tc"
		}
		return "sc"
	}
	return ""
}

// hasLangPrefix reports whether tag is p or starts with p followed by "-".
func hasLangPrefix(tag, p string) bool {
	return len(tag) >= len(p) && tag[:len(p)] == p && (len(tag) == len(p) || tag[len(p)] == '-' || p[0] == '-')
}

// anyCovers reports whether some face in the chain has a glyph for r.
func (c *fontChain) anyCovers(r rune) bool {
	for i := 0; i < c.chain.Len(); i++ {
		if c.chain.Font(i).GlyphIndex(r) != 0 {
			return true
		}
	}
	return false
}

// spaceAdvanceOf returns the advance of U+0020 in the first face of the chain
// that has the character, at size px: a number given as tab-size counts that
// space, and a primary face without one does not make it zero or a missing
// glyph's width (CSS Text 3 section 4.2).
func (c *fontChain) spaceAdvanceOf(size float64) (float64, bool) {
	for i := 0; i < c.chain.Len() && i < len(c.faces); i++ {
		if g := c.chain.Font(i).GlyphIndex(' '); g != 0 {
			f := c.faces[i]
			return float64(c.chain.Font(i).Advance(g)) * f.scale(c.sizeFor(f, size)), true
		}
	}
	return 0, false
}

// synthesis reports whether a run set in face for style st stands in for a
// bold or an italic the face lacks, and the slant to give it (the tangent of
// the angle; zero for none). CSS Fonts 4 section 5.1: bold is synthesised for
// a requested weight of 600 or more from a face lighter than that, and an
// oblique for an italic or oblique request from an upright face, unless
// font-synthesis-weight or font-synthesis-style turns it off. A variable face
// whose weight range reaches the request realises it without help.
func (ff *FontFace) synthesis(st *Style) (bold bool, slant float64) {
	if ff == nil {
		return false, 0
	}
	if !st.FontNoSynthWeight && st.FontWeight >= 600 && ff.wMax < 600 && !ff.fileBold && !ff.autoWeight {
		bold = true
	}
	if !st.FontNoSynthStyle && ff.style == FontStyleNormal {
		switch st.FontStyle {
		case FontStyleItalic:
			// An italic request stands for the default oblique angle, 14 degrees
			// (CSS Fonts 4 section 2.4, font-style: oblique).
			slant = render.SyntheticSlant
		case FontStyleOblique:
			slant = gomath.Tan(st.FontObliqueAngle * math.Pi / 180)
		}
	}
	return bold, slant
}
