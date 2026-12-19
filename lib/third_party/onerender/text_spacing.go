package onerender

import (
	"unicode"
	"unicode/utf8"
)

// letterSpaced reports whether the cluster at paragraph offset cl takes
// letter-spacing after it. Cursive letters keep their connections, and a
// preserved line break or a bidi control ends a line or has no width.
func letterSpaced(ps []byte, cl int) bool {
	if cl < 0 || cl >= len(ps) {
		return false
	}
	r, _ := utf8.DecodeRune(ps[cl:])
	return !isCursive(r) && r != '\n' && !isBidiControlRune(r)
}

// spacingAtEdges makes letter-spacing apply only between characters that are
// both inside the element that specifies it (CSS Text 4 section 8.2): the
// space after the last character of a text run belongs to the nearest
// element holding that character and the next one, so a character that ends
// an element takes the spacing of the common ancestor instead of its own.
func (c *layoutCtx) spacingAtEdges(pa *para) {
	for i := range pa.items {
		it := &pa.items[i]
		if it.kind != itText || len(it.pieces) == 0 {
			continue
		}
		if combineActive(it.st) && it.st.TextCombine == TextCombineUprightAll {
			// Combined text is one cell and takes no letter-spacing.
			continue
		}
		j := i + 1
		for j < len(pa.items) && (pa.items[j].kind == itOpen || pa.items[j].kind == itClose) {
			j++
		}
		if j >= len(pa.items) || pa.items[j].kind != itText && pa.items[j].kind != itBreak {
			continue
		}
		own, want := it.st.LetterSpacing, 0.0
		if nx := pa.items[j].s; pa.items[j].kind == itBreak || nx < len(pa.ps) && pa.ps[nx] == '\n' {
			// Spacing stays before a line break: the character still takes its
			// spacing, as in a browser's line box.
			continue
		} else if c.inMarker(it.box, nil) {
			// A marker keeps the spacing after its last character, whether it
			// sets the spacing itself or inherits it from the list item.
			continue
		} else if pa.items[j].parent == it.parent {
			continue
		} else {
			x, y := it.parent, pa.items[j].parent
			for x != y {
				if x > y {
					x = pa.items[x].parent
				} else {
					y = pa.items[y].parent
				}
			}
			want = pa.rootLS
			if x >= 0 {
				want = pa.items[x].st.LetterSpacing
			}
		}
		if own == want {
			continue
		}
		// The last piece in logical order carries the last cluster.
		p := it.pieces[0]
		for _, q := range it.pieces {
			if q.e > p.e {
				p = q
			}
		}
		last, at := int32(-1), -1
		for g, cl := range p.cl {
			if cl > last {
				last, at = cl, g
			}
		}
		if at < 0 {
			continue
		}
		// Spacing sits on the first glyph of the cluster in visual order.
		for g, cl := range p.cl {
			if cl == last {
				at = g
				break
			}
		}
		if !letterSpaced(pa.ps, int(last)) {
			continue
		}
		p.adv[at] += want - own
		buildCuts(p)
	}
}

// extendsCluster reports whether the text starts with a combining mark or a
// joiner or variation selector, which belong to the character before them.
func extendsCluster(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	r, _ := utf8.DecodeRune(b)
	return r >= 0x300 && (unicode.Is(unicode.M, r) || r == 0x200C || r == 0x200D || r >= 0xFE00 && r <= 0xFE0F)
}
