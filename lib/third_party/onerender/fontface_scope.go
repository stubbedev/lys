package onerender

import (
	"strconv"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// Tree-scoped @font-face (CSS Shadow 1 section 4.2): a rule in the style sheet
// of a shadow tree defines its family for that tree only, and a font-family
// reference finds it first in the tree its declaration came from, then in the
// trees of the hosts outwards. The faces of a shadow tree are registered under
// a family key that no author can write, and an element's family list names
// that key where the tree's rule is the one that applies.

// scopedFamilyPrefix starts the family key of a shadow tree's face; the
// number after it counts the shadow roots in document order.
const scopedFamilyPrefix = "\x00scope"

func scopedFamilyKey(k int) string { return scopedFamilyPrefix + strconv.Itoa(k) + "\x00" }

// scopeFontFamilies rewrites the family list of st, the style of element n,
// so that a family a shadow tree defines names that tree's faces.
func (p *Page) scopeFontFamilies(st *Style, n onehtml.Node) {
	if len(p.fontScopes) == 0 || len(st.FontFamily) == 0 {
		return
	}
	scopes := p.doc.TreeScopes(p.styles.ReferenceTree(n, "font-family"))
	var out []string
	for i, f := range st.FontFamily {
		name, q := f, ""
		if len(name) > 0 && name[0] == quotedGeneric {
			name, q = name[1:], string(rune(quotedGeneric))
		}
		key := asciiLower(name)
		for _, s := range scopes {
			k, ok := p.fontScopes[s]
			if !ok {
				continue
			}
			if len(p.fonts.docBy[scopedFamilyKey(k)+key]) > 0 {
				if out == nil {
					out = append([]string(nil), st.FontFamily...)
				}
				out[i] = q + scopedFamilyKey(k) + name
				break
			}
		}
	}
	if out != nil {
		st.FontFamily = out
	}
}
