package onerender

import (
	"context"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
	"github.com/stubbedev/lys/lib/third_party/onehtml/css"
	"recursiveai.org/go/onefont"
)

// docFace is one @font-face rule of the document. Its font loads the first
// time a style needs the family, so rules a page never uses cost nothing.
type docFace struct {
	family   string
	srcs     []fontSrc
	wMin     float64
	wMax     float64
	wSet     bool // the rule has a font-weight descriptor other than auto
	sSet     bool // likewise font-stretch
	stSet    bool // likewise font-style
	sMin     float64
	sMax     float64
	style    FontStyle
	oMin     float64
	oMax     float64
	ranges   []uniRange
	over     metricOverrides
	features []FontFeature
	vars     []FontVariation
	display  string
	state    uint8 // 0 not tried, 1 loaded, 2 failed
	face     *FontFace
	order    int
}

// fontSrc is one entry of an @font-face src descriptor.
type fontSrc struct {
	url     string
	local   string
	isLocal bool
	formats []string
	techs   []string
}

// collectFontFaces reads the @font-face rules of the document's style
// sheets (top level and inside @media, @supports and @layer blocks that
// apply) into the page's font set.
func (p *Page) collectFontFaces() {
	fs := newFontSet(p.opts.Fonts)
	fs.res = func(u string) ([]byte, bool) {
		if p.opts.Pictures != nil {
			return nil, false
		}
		d, _, ok := p.resource(u)
		return d, ok
	}
	fs.diag = p.note
	fs.dpr = p.opts.DevicePixelRatio
	fs.lim = p.limits.Fonts
	old := p.fonts
	p.fonts = fs
	if p.doc == nil {
		return
	}
	env := css.Environment{Print: p.opts.Print, Width: p.opts.Width, Height: p.opts.Height, DevicePixelRatio: p.opts.DevicePixelRatio, ReducedMotion: p.opts.ReducedMotion}
	if p.opts.DarkScheme {
		env.ColorScheme = "dark"
	}
	var sig strings.Builder
	full := false
	// @counter-style rules ride along: a change to them changes the
	// signature, which lays the document out again like a change to a face.
	cstyles := &counterStyleSet{}
	p.cstyles = cstyles
	// addSheet takes the @font-face rules of one sheet; base is the address
	// the sheet's relative urls resolve against (empty for a style element,
	// whose urls follow the document).
	lo := layerOrder{}
	// famPrefix is the family key prefix of the shadow tree whose sheets are
	// being read (fontface_scope.go), empty for the document.
	famPrefix := ""
	addSheet := func(sh *onehtml.Stylesheet, base string) {
		for r := range sh.Rules() {
			if sel := r.Selector(); strings.HasPrefix(sel, "@counter-style ") && atRulesApply(r.AtRules(), env) {
				name := trimSpace(sel[len("@counter-style "):])
				if u, ok := parseCounterStyleRule(name, func(yield func(n, v string) bool) {
					for d := range r.Declarations() {
						if !yield(d.Name, d.Value) {
							return
						}
					}
				}); ok && len(cstyles.by) < maxCounterStyles {
					// The last rule of a name wins, as a whole (CSS Counter
					// Styles 3 section 3).
					if cstyles.by == nil {
						cstyles.by = map[string]*userCounterStyle{}
					}
					cstyles.by[canonicalCounterName(name)] = u
					sig.WriteString(base + sel)
					for d := range r.Declarations() {
						sig.WriteString(d.Name + ":" + d.Value + ";")
					}
					sig.WriteByte('\n')
				}
				continue
			}
			if sel := r.Selector(); strings.HasPrefix(sel, "@layer") {
				for _, n := range layerNames(sel) {
					lo.note(n)
				}
			}
			if fs.addFeatureValues(r, env, lo) {
				sig.WriteString(base + r.Selector() + strings.Join(r.AtRules(), "|"))
				for d := range r.Declarations() {
					sig.WriteString(d.Name + ":" + d.Value + ";")
				}
				sig.WriteByte('\n')
				continue
			}
			if sel := r.Selector(); strings.HasPrefix(sel, "@font-palette-values ") && atRulesApply(r.AtRules(), env) {
				if fs.pals == nil {
					fs.pals = map[string]*palRule{}
				}
				if len(fs.pals) < 1024 {
					parsePaletteRule(trimSpace(sel[len("@font-palette-values "):]), r, fs.pals)
				}
				sig.WriteString(base + sel)
				for d := range r.Declarations() {
					sig.WriteString(d.Name + ":" + d.Value + ";")
				}
				sig.WriteByte('\n')
				continue
			}
			if full || r.Selector() != "@font-face" || !atRulesApply(r.AtRules(), env) {
				continue
			}
			if len(fs.doc) >= MaxFontFaces {
				p.limitHit("font faces")
				full = true
				return
			}
			if d, ok := parseFontFaceRule(r); ok {
				d.family = famPrefix + d.family
				for i := range d.srcs {
					if base != "" && !d.srcs[i].isLocal {
						d.srcs[i].url = resolveRef(base, d.srcs[i].url)
					}
				}
				sig.WriteString(base + famPrefix + r.Selector())
				for decl := range r.Declarations() {
					sig.WriteString(decl.Name + ":" + decl.Value + ";")
				}
				sig.WriteByte('\n')
				d.order = len(fs.doc)
				fs.doc = append(fs.doc, d)
				if fs.docBy == nil {
					fs.docBy = map[string][]*docFace{}
				}
				fs.docBy[d.family] = append(fs.docBy[d.family], d)
			}
		}
	}
	for _, sh := range p.doc.Stylesheets() {
		addSheet(sh, "")
	}
	p.fontScopes = nil
	if p.doc.HasShadowRoots() {
		k := 0
		for root := range p.doc.ShadowRoots() {
			for _, sh := range p.doc.StylesheetsIn(root) {
				famPrefix = scopedFamilyKey(k)
				addSheet(sh, "")
				if p.fontScopes == nil {
					p.fontScopes = map[onehtml.Node]int{}
				}
				p.fontScopes[root] = k
			}
			k++
		}
		famPrefix = ""
	}
	// Linked and imported sheets come through the resolver; the cascade
	// reports each by address.
	for _, info := range p.styles.Sheets() {
		if info.URL == "" || info.Origin != onehtml.OriginAuthor {
			continue
		}
		b, _, ok := p.resource(info.URL)
		if !ok {
			continue
		}
		if sh, err := onehtml.ParseStylesheet(b); err == nil {
			addSheet(sh, info.URL)
		}
	}
	fs.sig = sig.String()
	if old != nil && old.host == fs.host && old.sig == fs.sig && old.sigEnv == env {
		p.fonts = old
	}
	fs.sigEnv = env
}

// atRulesApply evaluates the conditional rules around an @font-face rule.
func atRulesApply(rules []string, env css.Environment) bool {
	for _, a := range rules {
		name, prelude := a, ""
		if i := strings.IndexByte(a, ' '); i >= 0 {
			name, prelude = a[:i], a[i+1:]
		}
		switch name {
		case "@media":
			ml, err := css.ParseMediaQueries(prelude)
			if err != nil || !ml.Matches(env) {
				return false
			}
		case "@supports":
			sc, err := css.ParseSupports(prelude)
			if err != nil || !sc.Evaluate() {
				return false
			}
		case "@layer":
		default:
			return false
		}
	}
	return true
}

// parseFontFaceRule reads the descriptors of one rule (CSS Fonts 4 section
// 4). A rule without a family or a usable src is dropped; a descriptor with
// an invalid value is ignored and takes its initial value.
func parseFontFaceRule(r onehtml.Rule) (*docFace, bool) {
	d := &docFace{wMin: 400, wMax: 400, sMin: 100, sMax: 100, style: FontStyleNormal, oMin: 14, oMax: 14, over: noOverrides}
	haveSrc, haveFam := false, false
	for decl := range r.Declarations() {
		name, v := asciiLower(decl.Name), trimSpace(decl.Value)
		switch name {
		case "font-family":
			if fam, ok := parseFaceFamily(v); ok {
				d.family, haveFam = asciiLower(fam), true
			}
		case "src":
			if s, ok := parseFaceSrc(v); ok {
				d.srcs, haveSrc = s, true
			}
		case "font-weight":
			if asciiLower(v) == "auto" {
				d.wMin, d.wMax, d.wSet = 400, 400, false
			} else if lo, hi, ok := parseWeightRange(v); ok {
				d.wMin, d.wMax, d.wSet = lo, hi, true
			}
		case "font-style":
			if asciiLower(v) == "auto" {
				d.style, d.stSet = FontStyleNormal, false
			} else if st, lo, hi, ok := parseFaceStyle(v); ok {
				d.style, d.oMin, d.oMax, d.stSet = st, lo, hi, true
			}
		case "font-stretch", "font-width":
			if asciiLower(v) == "auto" {
				d.sMin, d.sMax, d.sSet = 100, 100, false
			} else if lo, hi, ok := parseStretchRange(v); ok {
				d.sMin, d.sMax, d.sSet = lo, hi, true
			}
		case "unicode-range":
			if rs, ok := parseUnicodeRange(v); ok {
				d.ranges = rs
			}
		case "font-display":
			d.display = asciiLower(v)
		case "font-feature-settings":
			d.features = parseFeatureSettings(v)
		case "font-variation-settings":
			d.vars = parseVariationSettings(v)
		case "ascent-override":
			d.over.ascent = parseOverride(v, d.over.ascent)
		case "descent-override":
			d.over.descent = parseOverride(v, d.over.descent)
		case "line-gap-override":
			d.over.lineGap = parseOverride(v, d.over.lineGap)
		case "size-adjust":
			if f, ok := parsePercentValue(v); ok && f >= 0 {
				d.over.sizeAdjust = f
			}
		}
	}
	// An empty string is a family name like any other (CSS Fonts 4 section
	// 4.1.1).
	if !haveFam || !haveSrc {
		return nil, false
	}
	return d, true
}

// load returns the rule's face, reading its font on first use.
func (d *docFace) load(s *fontSet) *FontFace {
	if d.state != 0 {
		return d.face
	}
	d.state = 2
	for _, src := range d.srcs {
		var face *FontFace
		if src.isLocal {
			face = s.host.localFace(src.local)
		} else {
			if !formatSupported(src.formats) || !techSupported(src.techs) {
				continue
			}
			if s.res == nil {
				continue
			}
			data, ok := s.res(src.url)
			if !ok {
				if s.diag != nil {
					s.diag(DiagMissingResource, "font "+strconv.Quote(shortURL(src.url))+" not supplied")
				}
				continue
			}
			file, err := loadSfnt(context.Background(), data, s.lim)
			var f *onefont.Face
			if err == nil {
				f, err = parseSfntFace(file.data, file.index)
			}
			if err != nil {
				if s.diag != nil {
					s.diag(DiagUnsupported, "font "+strconv.Quote(shortURL(src.url))+" not loaded: "+err.Error())
				}
				continue
			}
			face = newFontFace(f, file, FaceOptions{})
		}
		if face == nil {
			continue
		}
		ff := *face
		ff.Family = d.family
		ff.wMin, ff.wMax, ff.sMin, ff.sMax = d.wMin, d.wMax, d.sMin, d.sMax
		ff.style, ff.oMin, ff.oMax = d.style, d.oMin, d.oMax
		ff.ranges, ff.over, ff.order = d.ranges, d.over, d.order
		ff.features = d.features
		ff.vars = d.vars
		ff.insts = nil
		ff.fallback, ff.webFont = false, true
		// A descriptor that is missing or auto takes its range from the
		// font's own axes (CSS Fonts 4 section 4.4): a bold request sets the
		// wght axis instead of being clamped to normal, a stretch request
		// the wdth axis, and a slnt axis makes the face oblique over its
		// angles (the axis runs opposite to the CSS angle) or an ital axis
		// makes it italic.
		for _, ax := range ff.varAxes {
			switch ax.Tag.String() {
			case "wght":
				if !d.wSet {
					ff.wMin, ff.wMax, ff.autoWeight = float64(ax.Min), float64(ax.Max), true
				}
			case "wdth":
				if !d.sSet {
					ff.sMin, ff.sMax = float64(ax.Min), float64(ax.Max)
				}
			case "slnt":
				if !d.stSet {
					ff.style, ff.oMin, ff.oMax = FontStyleOblique, float64(-ax.Max), float64(-ax.Min)
				}
			}
		}
		if !d.stSet && ff.style == FontStyleNormal && hasAxis(ff.varAxes, "ital") {
			ff.style = FontStyleItalic
		}
		ff.sync()
		d.face, d.state = &ff, 1
		return d.face
	}
	return nil
}

func shortURL(u string) string {
	if len(u) > 60 {
		return u[:57] + "..."
	}
	return u
}

// localFace finds a registered face by full name or PostScript name (CSS
// Fonts 4 section 4.3.2); the match ignores ASCII case.
func (f *Fonts) localFace(name string) *FontFace {
	k := asciiLower(name)
	for _, ff := range f.faces {
		if ff.full == k || ff.ps == k {
			return ff
		}
	}
	for _, ff := range f.fallback {
		if ff.full == k || ff.ps == k {
			return ff
		}
	}
	return nil
}

func formatSupported(fs []string) bool {
	if len(fs) == 0 {
		return true
	}
	for _, f := range fs {
		switch asciiLower(f) {
		case "woff", "woff2", "truetype", "opentype", "collection", "truetype-variations", "opentype-variations", "woff-variations", "woff2-variations":
			return true
		}
	}
	return false
}

func techSupported(ts []string) bool {
	for _, t := range ts {
		switch asciiLower(t) {
		case "variations", "features-opentype", "palettes", "color-colrv0", "color-colrv1", "color-svg", "color-sbix", "color-cbdt", "incremental":
		default:
			return false
		}
	}
	return true
}

// splitTop splits s at top-level commas (outside parentheses and strings).
func splitTop(s string) []string {
	var out []string
	depth, start := 0, 0
	var q byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case q != 0:
			if c == '\\' {
				i++
			} else if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			q = c
		case c == '(':
			depth++
		case c == ')':
			if depth > 0 {
				depth--
			}
		case c == ',' && depth == 0:
			out = append(out, trimSpace(s[start:i]))
			start = i + 1
		}
	}
	return append(out, trimSpace(s[start:]))
}

// cssString reads an optionally quoted string or bare word.
func cssString(s string) (string, bool) {
	s = trimSpace(s)
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') {
		if s[len(s)-1] != s[0] {
			return "", false
		}
		var b []byte
		for i := 1; i < len(s)-1; i++ {
			if s[i] == '\\' && i+1 < len(s)-1 {
				i++
			}
			b = append(b, s[i])
		}
		return string(b), true
	}
	return s, s != ""
}

// parseFaceFamily reads the family name of an @font-face rule: a string or
// a run of identifiers. Generic keywords are not allowed.
func parseFaceFamily(v string) (string, bool) {
	if v == "" {
		return "", false
	}
	if v[0] == '"' || v[0] == '\'' {
		return cssString(v)
	}
	words := splitTokens(v)
	if len(words) == 0 {
		return "", false
	}
	name := strings.Join(words, " ")
	if len(words) == 1 && genericKeywords[asciiLower(name)] {
		return "", false
	}
	return name, true
}

func funcArg(s, name string) (string, bool) {
	if len(s) > len(name)+1 && asciiLower(s[:len(name)]) == name && s[len(name)] == '(' && s[len(s)-1] == ')' {
		return s[len(name)+1 : len(s)-1], true
	}
	return "", false
}

// parseFaceSrc reads a src descriptor: url() and local() entries, each url
// optionally followed by format() and tech().
func parseFaceSrc(v string) ([]fontSrc, bool) {
	var out []fontSrc
	for _, ent := range splitTop(v) {
		if ent == "" {
			return nil, false
		}
		if arg, ok := funcArg(ent, "local"); ok {
			name, ok := cssString(arg)
			if !ok {
				return nil, false
			}
			out = append(out, fontSrc{local: name, isLocal: true})
			continue
		}
		rest := ent
		var src fontSrc
		if len(rest) < 5 || asciiLower(rest[:4]) != "url(" {
			return nil, false
		}
		end := closingParen(rest, 3)
		if end < 0 {
			return nil, false
		}
		u, ok := cssString(rest[4:end])
		if !ok {
			return nil, false
		}
		src.url = u
		rest = trimSpace(rest[end+1:])
		for rest != "" {
			i := strings.IndexByte(rest, '(')
			if i < 0 {
				return nil, false
			}
			e := closingParen(rest, i)
			if e < 0 {
				return nil, false
			}
			switch asciiLower(trimSpace(rest[:i])) {
			case "format":
				f, _ := cssString(rest[i+1 : e])
				src.formats = append(src.formats, f)
			case "tech":
				for _, t := range strings.Split(rest[i+1:e], ",") {
					src.techs = append(src.techs, trimSpace(t))
				}
			default:
				return nil, false
			}
			rest = trimSpace(rest[e+1:])
		}
		out = append(out, src)
	}
	return out, len(out) > 0
}

// closingParen returns the index of the parenthesis closing the one at open.
func closingParen(s string, open int) int {
	depth := 0
	var q byte
	for i := open; i < len(s); i++ {
		c := s[i]
		switch {
		case q != 0:
			if c == '\\' {
				i++
			} else if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			q = c
		case c == '(':
			depth++
		case c == ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func parseWeightValue(w string) (float64, bool) {
	switch asciiLower(w) {
	case "normal":
		return 400, true
	case "bold":
		return 700, true
	}
	f, err := strconv.ParseFloat(w, 64)
	if err != nil || f < 1 || f > 1000 {
		return 0, false
	}
	return f, true
}

// parseWeightRange reads a font-weight descriptor: auto, or one or two
// values. A reversed pair is swapped.
func parseWeightRange(v string) (lo, hi float64, ok bool) {
	ws := splitTokens(v)
	switch {
	case len(ws) == 1 && asciiLower(ws[0]) == "auto":
		return 400, 400, true
	case len(ws) == 1:
		lo, ok = parseWeightValue(ws[0])
		return lo, lo, ok
	case len(ws) == 2:
		a, ok1 := parseWeightValue(ws[0])
		b, ok2 := parseWeightValue(ws[1])
		if !ok1 || !ok2 {
			return 0, 0, false
		}
		if a > b {
			a, b = b, a
		}
		return a, b, true
	}
	return 0, 0, false
}

var stretchKeywords = map[string]float64{
	"ultra-condensed": 50, "extra-condensed": 62.5, "condensed": 75, "semi-condensed": 87.5, "normal": 100,
	"semi-expanded": 112.5, "expanded": 125, "extra-expanded": 150, "ultra-expanded": 200,
}

func parseStretchValue(w string) (float64, bool) {
	if f, ok := stretchKeywords[asciiLower(w)]; ok {
		return f, true
	}
	if len(w) > 1 && w[len(w)-1] == '%' {
		f, err := strconv.ParseFloat(w[:len(w)-1], 64)
		if err == nil && f >= 0 {
			return f, true
		}
	}
	return 0, false
}

func parseStretchRange(v string) (lo, hi float64, ok bool) {
	ws := splitTokens(v)
	switch {
	case len(ws) == 1 && asciiLower(ws[0]) == "auto":
		return 100, 100, true
	case len(ws) == 1:
		lo, ok = parseStretchValue(ws[0])
		return lo, lo, ok
	case len(ws) == 2:
		a, ok1 := parseStretchValue(ws[0])
		b, ok2 := parseStretchValue(ws[1])
		if !ok1 || !ok2 {
			return 0, 0, false
		}
		if a > b {
			a, b = b, a
		}
		return a, b, true
	}
	return 0, 0, false
}

func parseAngleDeg(w string) (float64, bool) {
	for _, u := range []struct {
		suf string
		k   float64
	}{{"deg", 1}, {"grad", 0.9}, {"turn", 360}, {"rad", 57.29577951308232}} {
		if len(w) > len(u.suf) && asciiLower(w[len(w)-len(u.suf):]) == u.suf {
			f, err := strconv.ParseFloat(w[:len(w)-len(u.suf)], 64)
			if err != nil {
				return 0, false
			}
			return float64(f * u.k), true
		}
	}
	return 0, false
}

// parseFaceStyle reads font-style: normal, italic or oblique with an
// optional angle range (default 14 degrees).
func parseFaceStyle(v string) (st FontStyle, lo, hi float64, ok bool) {
	ws := splitTokens(v)
	if len(ws) == 0 {
		return 0, 0, 0, false
	}
	switch asciiLower(ws[0]) {
	case "normal":
		return FontStyleNormal, 14, 14, len(ws) == 1
	case "italic":
		return FontStyleItalic, 14, 14, len(ws) == 1
	case "oblique":
		lo, hi = 14, 14
		if len(ws) >= 2 {
			a, ok1 := parseAngleDeg(ws[1])
			if !ok1 || a < -90 || a > 90 {
				return 0, 0, 0, false
			}
			lo, hi = a, a
			if len(ws) == 3 {
				b, ok2 := parseAngleDeg(ws[2])
				if !ok2 || b < -90 || b > 90 {
					return 0, 0, 0, false
				}
				hi = b
				if lo > hi {
					lo, hi = hi, lo
				}
			} else if len(ws) > 3 {
				return 0, 0, 0, false
			}
		}
		return FontStyleOblique, lo, hi, true
	}
	return 0, 0, 0, false
}

// parseUnicodeRange reads a unicode-range descriptor (CSS Fonts 4 section
// 4.5): U+26, U+0-7F, U+4?? and comma-separated lists of them.
func parseUnicodeRange(v string) ([]uniRange, bool) {
	var out []uniRange
	for _, ent := range splitTop(v) {
		if len(ent) < 3 || (ent[0] != 'U' && ent[0] != 'u') || ent[1] != '+' {
			return nil, false
		}
		body := ent[2:]
		if i := strings.IndexByte(body, '-'); i >= 0 {
			lo, ok1 := parseHexRune(body[:i])
			hi, ok2 := parseHexRune(body[i+1:])
			if !ok1 || !ok2 || lo > hi || hi > 0x10FFFF {
				return nil, false
			}
			out = append(out, uniRange{lo, hi})
			continue
		}
		if strings.IndexByte(body, '?') >= 0 {
			if len(body) > 6 {
				return nil, false
			}
			lo, ok1 := parseHexRune(strings.ReplaceAll(body, "?", "0"))
			hi, ok2 := parseHexRune(strings.ReplaceAll(body, "?", "F"))
			if !ok1 || !ok2 || hi > 0x10FFFF {
				return nil, false
			}
			out = append(out, uniRange{lo, hi})
			continue
		}
		r, ok := parseHexRune(body)
		if !ok || r > 0x10FFFF {
			return nil, false
		}
		out = append(out, uniRange{r, r})
	}
	return out, len(out) > 0
}

func parseHexRune(s string) (rune, bool) {
	if s == "" || len(s) > 6 {
		return 0, false
	}
	n, err := strconv.ParseUint(s, 16, 24)
	return rune(n), err == nil
}

// parsePercentValue reads "150%" as 1.5.
func parsePercentValue(v string) (float64, bool) {
	if len(v) < 2 || v[len(v)-1] != '%' {
		return 0, false
	}
	f, err := strconv.ParseFloat(v[:len(v)-1], 64)
	if err != nil {
		return 0, false
	}
	return f / 100, true
}

// parseOverride reads a metric override: normal (unset) or a non-negative
// percentage. An invalid value keeps the previous one.
func parseOverride(v string, prev float64) float64 {
	if asciiLower(v) == "normal" {
		return -1
	}
	if f, ok := parsePercentValue(v); ok && f >= 0 {
		return f
	}
	return prev
}

// parseVariationSettings reads font-variation-settings: normal, or
// comma-separated "tag" value pairs. A bad pair drops the declaration.
func parseVariationSettings(v string) []FontVariation {
	v = trimSpace(v)
	if v == "" || asciiLower(v) == "normal" {
		return nil
	}
	var out []FontVariation
	for _, ent := range splitTop(v) {
		if len(out) >= 64 || len(ent) < 6 || (ent[0] != '"' && ent[0] != '\'') {
			return nil
		}
		q := strings.IndexByte(ent[1:], ent[0])
		if q != 4 {
			return nil
		}
		tag := ent[1:5]
		for i := 0; i < 4; i++ {
			if tag[i] < 0x20 || tag[i] > 0x7E {
				return nil
			}
		}
		f, err := strconv.ParseFloat(trimSpace(ent[6:]), 64)
		if err != nil {
			return nil
		}
		out = append(out, FontVariation{Tag: tag, Value: f})
	}
	return out
}

// FontFeature is one OpenType feature setting: a four-letter tag and its
// value (0 off, 1 on, more for alternates).
type FontFeature struct {
	Tag   string
	Value uint32
}

// parseFeatureSettings reads font-feature-settings: normal, or
// comma-separated "tag" [value|on|off] pairs. A bad pair drops the property.
func parseFeatureSettings(v string) []FontFeature {
	v = trimSpace(v)
	if v == "" || asciiLower(v) == "normal" {
		return nil
	}
	var out []FontFeature
	for _, ent := range splitTop(v) {
		if len(out) >= 64 || len(ent) < 6 || (ent[0] != '"' && ent[0] != '\'') || strings.IndexByte(ent[1:], ent[0]) != 4 {
			return nil
		}
		tag := ent[1:5]
		for i := 0; i < 4; i++ {
			if tag[i] < 0x20 || tag[i] > 0x7E {
				return nil
			}
		}
		val := uint32(1)
		switch rest := asciiLower(trimSpace(ent[6:])); rest {
		case "", "on":
		case "off":
			val = 0
		default:
			n, err := strconv.ParseUint(rest, 10, 32)
			if err != nil {
				return nil
			}
			val = uint32(n)
		}
		out = append(out, FontFeature{tag, val})
	}
	return out
}

// fontFeatureList turns the font-kerning, font-variant-* and
// font-feature-settings properties into one ordered feature list (CSS Fonts 4
// sections 6 and 7): the variant properties first, then the explicit
// settings, which win. text-rendering: optimizeSpeed turns kerning and
// ligatures off, as browsers do.
func fontFeatureList(get func(string) string) []FontFeature {
	var out []FontFeature
	add := func(tag string, v uint32) { out = append(out, FontFeature{tag, v}) }
	if get("font-kerning") == "none" {
		add("kern", 0)
	}
	// Observed in browsers: optimizeSpeed switches ligatures off but leaves
	// pair kerning on.
	if asciiLower(get("text-rendering")) == "optimizespeed" {
		add("liga", 0)
		add("clig", 0)
	}
	for _, w := range splitTokens(get("font-variant-ligatures")) {
		switch asciiLower(w) {
		case "none":
			for _, t := range []string{"liga", "clig", "dlig", "hlig", "calt"} {
				add(t, 0)
			}
		case "common-ligatures":
			add("liga", 1)
			add("clig", 1)
		case "no-common-ligatures":
			add("liga", 0)
			add("clig", 0)
		case "discretionary-ligatures":
			add("dlig", 1)
		case "no-discretionary-ligatures":
			add("dlig", 0)
		case "historical-ligatures":
			add("hlig", 1)
		case "no-historical-ligatures":
			add("hlig", 0)
		case "contextual":
			add("calt", 1)
		case "no-contextual":
			add("calt", 0)
		}
	}
	switch asciiLower(trimSpace(get("font-variant-caps"))) {
	case "small-caps":
		add("smcp", 1)
	case "all-small-caps":
		add("smcp", 1)
		add("c2sc", 1)
	case "petite-caps":
		add("pcap", 1)
	case "all-petite-caps":
		add("pcap", 1)
		add("c2pc", 1)
	case "unicase":
		add("unic", 1)
	case "titling-caps":
		add("titl", 1)
	}
	for _, w := range splitTokens(get("font-variant-numeric")) {
		switch asciiLower(w) {
		case "lining-nums":
			add("lnum", 1)
		case "oldstyle-nums":
			add("onum", 1)
		case "proportional-nums":
			add("pnum", 1)
		case "tabular-nums":
			add("tnum", 1)
		case "diagonal-fractions":
			add("frac", 1)
		case "stacked-fractions":
			add("afrc", 1)
		case "ordinal":
			add("ordn", 1)
		case "slashed-zero":
			add("zero", 1)
		}
	}
	switch asciiLower(trimSpace(get("font-variant-position"))) {
	case "sub":
		add("subs", 1)
	case "super":
		add("sups", 1)
	}
	for _, w := range splitTokens(get("font-variant-east-asian")) {
		switch asciiLower(w) {
		case "jis78":
			add("jp78", 1)
		case "jis83":
			add("jp83", 1)
		case "jis90":
			add("jp90", 1)
		case "jis04":
			add("jp04", 1)
		case "simplified":
			add("smpl", 1)
		case "traditional":
			add("trad", 1)
		case "full-width":
			add("fwid", 1)
		case "proportional-width":
			add("pwid", 1)
		case "ruby":
			add("ruby", 1)
		}
	}
	// Letter-spacing turns the optional ligatures off, over font-variant and
	// the @font-face descriptor but under font-feature-settings (CSS Text 3
	// section 8.2; CSS Fonts 4 section 6.12 gives the order).
	if nonZeroSpacing(get("letter-spacing")) {
		add("liga", 0)
		add("clig", 0)
		add("dlig", 0)
		add("hlig", 0)
	}
	return append(out, parseFeatureSettings(get("font-feature-settings"))...)
}

// nonZeroSpacing reports whether a letter-spacing value is anything but
// normal or a zero length.
func nonZeroSpacing(v string) bool {
	for i := 0; i < len(v); i++ {
		if v[i] >= '1' && v[i] <= '9' {
			return true
		}
	}
	return false
}
