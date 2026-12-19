package onerender

import (
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
	"recursiveai.org/go/onefont"
)

// palRule is one @font-palette-values rule for one family (CSS Fonts 4
// section 9.3).
type palRule struct {
	base      string // "", "light", "dark" or a palette index in decimal
	overrides []palOverride
}

type palOverride struct {
	index int
	color Color
}

// palKey names a rule: the dashed name (case-sensitive) and the family
// (ASCII-folded).
func palKey(name, family string) string { return name + "\x00" + asciiLower(family) }

// parsePaletteRule reads the descriptors of an @font-palette-values rule
// and registers it for each family it names. A rule without a family
// registers nothing; a descriptor that does not parse is dropped, and the
// last rule of a name and family replaces earlier ones.
func parsePaletteRule(name string, r onehtml.Rule, into map[string]*palRule) {
	var fams []string
	var rule palRule
	for d := range r.Declarations() {
		v := trimSpace(d.Value)
		switch asciiLower(d.Name) {
		case "font-family":
			fams = fams[:0]
			ok := true
			for _, part := range splitTop(v) {
				fam, good := parseFaceFamily(trimSpace(part))
				if !good {
					ok = false
					break
				}
				fams = append(fams, fam)
			}
			if !ok {
				fams = nil
			}
		case "base-palette":
			switch lv := asciiLower(v); lv {
			case "light", "dark":
				rule.base = lv
			default:
				if n, ok := counterInt(v); ok && n >= 0 {
					rule.base = strconv.Itoa(n)
				}
			}
		case "override-colors":
			var ov []palOverride
			ok := true
			for _, part := range splitTop(v) {
				part = trimSpace(part)
				sp := strings.IndexByte(part, ' ')
				if sp < 0 {
					ok = false
					break
				}
				// The index may be a math function holding spaces; the colour
				// is the last token.
				idxS, colS := trimSpace(part[:sp]), trimSpace(part[sp:])
				if strings.Contains(part, "(") && !strings.HasPrefix(colS, "#") {
					idxS, colS = splitPaletteEntry(part)
				}
				n, good := counterInt(idxS)
				if !good || n < 0 {
					ok = false
					break
				}
				c, good := cssColor(colS, Color{})
				if !good || asciiLower(colS) == "currentcolor" {
					ok = false
					break
				}
				ov = append(ov, palOverride{n, c})
			}
			if ok {
				rule.overrides = ov
			}
		}
	}
	for _, f := range fams {
		cp := rule
		into[palKey(name, f)] = &cp
	}
}

// splitPaletteEntry splits "<integer> <color>" where the integer may be a
// math function: the integer ends at the space after its closing bracket.
func splitPaletteEntry(s string) (string, string) {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ' ':
			if depth == 0 {
				return trimSpace(s[:i]), trimSpace(s[i:])
			}
		}
	}
	return s, ""
}

// runFace returns the face a run of style st draws with: f itself, or a copy
// that carries what the outlines depend on beyond the font file: the
// variation instance the style selects (CSS Fonts 4 section 7) and the
// palette font-palette selects (section 9). Shaping already measures with
// the instance; this makes the pixels agree with the advances.
func (p *Page) runFace(f *FontFace, st *Style) *FontFace {
	if f == nil || f.Face == nil || p.fonts == nil {
		return f
	}
	var inst onefont.Font
	if len(f.varAxes) > 0 {
		if in, _ := f.instance(st); in != onefont.Font(f.Face) {
			inst = in
		}
	}
	hasPal := st.FontPalette != "" && f.Face.HasTable(onefont.MakeTag("CPAL"))
	if inst == nil && !hasPal {
		return f
	}
	fs := p.fonts
	k := faceVariantKey{f, st.FontPalette, inst}
	if !hasPal {
		k.pal = ""
	} else {
		k.pal += "\x00" + f.Family
	}
	if v, ok := fs.variants[k]; ok {
		return v
	}
	out := f
	var cols []Color
	if hasPal {
		cols = p.paletteColors(f, st)
	}
	if inst != nil || cols != nil {
		v := *f
		v.palette, v.inst, v.keySet, v.lys = cols, inst, false, f.lys.variant()
		out = &v
	}
	if fs.variants == nil {
		fs.variants = map[faceVariantKey]*FontFace{}
	}
	if len(fs.variants) < 2048 {
		fs.variants[k] = out
	}
	return out
}

type faceVariantKey struct {
	f    *FontFace
	pal  string
	inst onefont.Font
}

// paletteColors resolves font-palette for one face: the colours of the chosen
// palette with the rule's overrides applied, or nil for the font's first.
func (p *Page) paletteColors(f *FontFace, st *Style) []Color {
	fs := p.fonts
	t := f.color
	n := t.numPalettes()
	if n == 0 {
		return nil
	}
	base, over := 0, []palOverride(nil)
	choose := func(b string) int {
		switch b {
		case "light":
			if i := t.lightPalette(); i >= 0 {
				return i
			}
		case "dark":
			if i := t.darkPalette(); i >= 0 {
				return i
			}
		case "":
		default:
			if i, err := strconv.Atoi(b); err == nil && i < n {
				return i
			}
		}
		return 0
	}
	switch st.FontPalette {
	case "light", "dark":
		base = choose(st.FontPalette)
	default:
		if strings.HasPrefix(st.FontPalette, "--") {
			if r := fs.pals[palKey(st.FontPalette, f.Family)]; r != nil {
				base, over = choose(r.base), r.overrides
			}
		}
	}
	if base == 0 && len(over) == 0 {
		return nil
	}
	cols := append([]Color(nil), t.palette(base)...)
	for _, o := range over {
		if o.index < len(cols) {
			cols[o.index] = o.color
		}
	}
	return cols
}
