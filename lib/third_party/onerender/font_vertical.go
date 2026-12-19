package onerender

import (
	"encoding/binary"
	"unicode/utf8"

	"recursiveai.org/go/onefont"
)

// vertMetrics are the vertical advances of a face (the vhea and vmtx tables),
// which set the room an upright glyph takes along a vertical line (CSS
// Writing Modes 4 section 5.1; OpenType vmtx).
type vertMetrics struct {
	advance []byte // the vmtx long metrics, four bytes each
	long    int    // how many glyphs have a metric of their own
}

// newVertMetrics reads the vertical metrics of a face; a face without them
// has none (long is 0).
func newVertMetrics(f *onefont.Face) *vertMetrics {
	v := &vertMetrics{}
	if f != nil {
		v.advance, v.long = parseVMTX(f.Table(onefont.MakeTag("vhea")), f.Table(onefont.MakeTag("vmtx")))
	}
	return v
}

// vertical returns the vertical metrics of the face, read when the face was
// made (a face built by hand reads them on each call).
func (ff *FontFace) vertical() *vertMetrics {
	if ff.vm != nil {
		return ff.vm
	}
	return newVertMetrics(ff.Face)
}

// parseVMTX returns the long vertical metrics and their count from the vhea
// and vmtx tables, or none when either is missing or too short.
func parseVMTX(vhea, vmtx []byte) ([]byte, int) {
	if len(vhea) < 36 {
		return nil, 0
	}
	n := int(binary.BigEndian.Uint16(vhea[34:]))
	if n == 0 || len(vmtx) < n*4 {
		return nil, 0
	}
	return vmtx[:n*4], n
}

// verticalAdvance returns the advance height of a glyph in font units; ok is
// false when the face has no vertical metrics. Glyphs past the long metrics
// share the last one's advance.
func (v *vertMetrics) verticalAdvance(gid uint16) (units float64, ok bool) {
	if v.long == 0 {
		return 0, false
	}
	i := int(gid)
	if i >= v.long {
		i = v.long - 1
	}
	return float64(binary.BigEndian.Uint16(v.advance[i*4:])), true
}

// verticalFeatures reports whether the OpenType features that choose the
// glyphs of upright text in a vertical line apply: vert and vrt2 substitute
// vertical forms (CSS Writing Modes 4 section 5.1). Sideways text has none.
// The style's own feature settings still win.
func verticalFeatures(st *Style) bool {
	return st.WritingMode.flow() != flowSLR && st.WritingMode.Vertical() && st.TextOrientation != TextOrientationSideways
}

// uprightAdvances replaces the advances of the upright glyphs of a vertical
// line by their vertical advances: the face's own (vmtx) where it has them,
// otherwise the height of the font, its ascent plus descent (CSS Writing
// Modes 4 section 5.1 asks for the em box; browsers use the font height of
// a face with no vertical metrics, observed in browsers).
func uprightAdvances(p *piece, ps []byte, st *Style, k float64) {
	if !verticalFeatures(st) {
		return
	}
	vm := p.face.vertical()
	height := -1.0 // the font height, worked out when a glyph needs it
	for i, g := range p.glyphs {
		cl := int(p.cl[i])
		if cl < 0 || cl >= len(ps) {
			continue
		}
		r, _ := utf8.DecodeRune(ps[cl:])
		if !uprightRune(r, st.TextOrientation) {
			continue
		}
		if u, ok := vm.verticalAdvance(g); ok {
			p.adv[i] = u * k
		} else if p.adv[i] > 0 && p.face.Face != nil {
			if height < 0 {
				fm := p.face.metricsAt(p.size)
				height = fm.ascent + fm.descent
			}
			if height > 0 {
				p.adv[i] = height
			}
		}
	}
}

// uprightAdvance is the advance of glyph g along a vertical line at size: the
// face's own vertical advance where it has one, else the height of the font
// when the glyph has an advance (cur) at all.
func (ff *FontFace) uprightAdvance(g uint16, size, cur float64) float64 {
	if u, ok := ff.vertical().verticalAdvance(g); ok {
		return u * ff.scale(size)
	}
	if cur > 0 && ff.Face != nil {
		fm := ff.metricsAt(size)
		if h := fm.ascent + fm.descent; h > 0 {
			return h
		}
	}
	return cur
}
