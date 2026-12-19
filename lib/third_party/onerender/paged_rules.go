package onerender

import (
	"sort"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
	"github.com/stubbedev/lys/lib/third_party/onehtml/css"
)

// @page rules (CSS Paged Media 3 section 4 and 7): selectors, the cascade
// between matching rules, and the page size and margin properties.

// pageSelector is one selector of an @page rule: an optional page name and
// pseudo-classes.
type pageSelector struct {
	name                      string
	first, blank              bool
	left, right, recto, verso bool
}

// specificity orders selectors (CSS Paged Media 3 section 4.1): names beat
// :first and :blank, which beat the side classes.
func (s pageSelector) specificity() [3]int {
	var v [3]int
	if s.name != "" {
		v[0] = 1
	}
	if s.first {
		v[1]++
	}
	if s.blank {
		v[1]++
	}
	if s.left || s.right || s.recto || s.verso {
		v[2]++
	}
	return v
}

// pageDecl is one declaration of a page rule or margin box.
type pageDecl struct{ name, value string }

// pageRule is an @page rule with one selector (a selector list makes one
// rule per selector, sharing declarations).
type pageRule struct {
	sel   pageSelector
	layer []int // cascade layer path, nil when unlayered
	order int
	decls *[]pageDecl
	boxes map[string]*[]pageDecl
}

// pageRules holds the author's @page rules.
type pageRules struct {
	rules []*pageRule
}

// layerNode is one cascade layer; layers order by first appearance among
// their siblings (CSS Cascade 5 section 6.4.1).
type layerNode struct {
	name string
	kids []*layerNode
}

// child returns the named child, adding it at the end on first use. The
// anonymous layer is conflated into one child per parent.
func (n *layerNode) child(name string) (*layerNode, int) {
	for i, k := range n.kids {
		if k.name == name {
			return k, i
		}
	}
	n.kids = append(n.kids, &layerNode{name: name})
	return n.kids[len(n.kids)-1], len(n.kids) - 1
}

// layerOfChain finds the cascade layer a rule sits in from the at-rules
// that enclose it. Statements ("@layer a, b;") declare layers in order.
func layerOfChain(root *layerNode, at []string) []int {
	var path []int
	n := root
	for _, a := range at {
		if len(a) < 6 || asciiLower(a[:6]) != "@layer" || len(a) > 6 && !isCSSSpace(a[6]) {
			continue
		}
		name := trimSpace(a[6:])
		var i int
		if name == "" {
			n, i = n.child("")
			path = append(path, i)
			continue
		}
		for _, part := range strings.Split(name, ".") {
			n, i = n.child(trimSpace(part))
			path = append(path, i)
		}
	}
	return path
}

// layerBefore reports whether a loses to b in the cascade: an unlayered
// rule beats every layered one, a later layer beats an earlier one, and a
// layer's own rules beat its sub-layers' (CSS Cascade 5 section 6.4).
func layerBefore(a, b []int) bool {
	if a == nil || b == nil {
		return a != nil && b == nil
	}
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return len(a) > len(b)
}

// parsePageSelectors reads the prelude after @page: a comma list of
// [name] [:pseudo]* selectors. Unknown pseudo-classes drop the selector.
func parsePageSelectors(prelude string) []pageSelector {
	var out []pageSelector
	for _, part := range strings.Split(prelude, ",") {
		part = trimSpace(part)
		var sel pageSelector
		ok := true
		i := 0
		for i < len(part) && part[i] != ':' && !isCSSSpace(part[i]) {
			i++
		}
		sel.name = part[:i]
		if sel.name != "" && !validPageName(sel.name) {
			continue
		}
		rest := part[i:]
		for len(rest) > 0 {
			rest = trimSpace(rest)
			if rest == "" {
				break
			}
			if rest[0] != ':' {
				ok = false
				break
			}
			j := 1
			for j < len(rest) && rest[j] != ':' && !isCSSSpace(rest[j]) {
				j++
			}
			switch asciiLower(rest[1:j]) {
			case "first":
				sel.first = true
			case "blank":
				sel.blank = true
			case "left":
				sel.left = true
			case "right":
				sel.right = true
			case "recto":
				sel.recto = true
			case "verso":
				sel.verso = true
			default:
				ok = false
			}
			rest = rest[j:]
		}
		if ok {
			out = append(out, sel)
		}
	}
	return out
}

// marginBoxNames lists the sixteen margin boxes in the order the page
// context paints them (CSS Paged Media 3 section 5).
var marginBoxNames = [...]string{
	"top-left-corner", "top-left", "top-center", "top-right", "top-right-corner",
	"right-top", "right-middle", "right-bottom",
	"bottom-right-corner", "bottom-right", "bottom-center", "bottom-left", "bottom-left-corner",
	"left-bottom", "left-middle", "left-top",
}

func isMarginBoxName(s string) bool {
	for _, n := range marginBoxNames {
		if n == s {
			return true
		}
	}
	return false
}

// collectPageRules reads the @page rules of a document's style sheets that
// apply under env.
func collectPageRules(doc *onehtml.Document, env css.Environment) *pageRules {
	pr := &pageRules{}
	if doc == nil {
		return pr
	}
	last := map[string][]*pageRule{}
	layers := &layerNode{}
	order := 0
	for _, sh := range doc.Stylesheets() {
		for r := range sh.Rules() {
			sel := r.Selector()
			at := r.AtRules()
			switch {
			case len(sel) >= 6 && asciiLower(sel[:6]) == "@layer" && (len(sel) == 6 || isCSSSpace(sel[6])):
				// A layer statement or block fixes the layer order.
				for _, names := range strings.Split(sel[6:], ",") {
					layerOfChain(layers, append(append([]string{}, at...), "@layer "+trimSpace(names)))
				}
			case len(sel) >= 5 && asciiLower(sel[:5]) == "@page" && (len(sel) == 5 || isCSSSpace(sel[5]) || sel[5] == ':'):
				if !atRulesApply(at, env) {
					continue
				}
				decls := &[]pageDecl{}
				for d := range r.Declarations() {
					*decls = append(*decls, pageDecl{asciiLower(d.Name), d.Value})
				}
				var made []*pageRule
				for _, s := range parsePageSelectors(sel[5:]) {
					order++
					made = append(made, &pageRule{sel: s, layer: layerOfChain(layers, at), order: order, decls: decls, boxes: map[string]*[]pageDecl{}})
				}
				last[sel] = made
				pr.rules = append(pr.rules, made...)
			case len(sel) > 1 && sel[0] == '@' && isMarginBoxName(asciiLower(sel[1:])) && len(at) > 0:
				// A margin box at-rule nested in an @page rule; the page
				// rule is the innermost at-rule, the rest are conditions.
				page := at[len(at)-1]
				if len(page) < 5 || asciiLower(page[:5]) != "@page" || !atRulesApply(at[:len(at)-1], env) {
					continue
				}
				name := asciiLower(sel[1:])
				for _, owner := range last[page] {
					list := owner.boxes[name]
					if list == nil {
						list = &[]pageDecl{}
						owner.boxes[name] = list
					}
					for d := range r.Declarations() {
						*list = append(*list, pageDecl{asciiLower(d.Name), d.Value})
					}
				}
			}
		}
	}
	return pr
}

// pageFacts says which page is being matched.
type pageFacts struct {
	name         string
	index        int // 0-based position in the document, blank pages included
	first, blank bool
	right        bool // the page is a right page
	recto        bool
	rtl          bool
}

func (s pageSelector) matches(f pageFacts) bool {
	if s.name != "" && s.name != f.name {
		return false
	}
	if s.first && !f.first {
		return false
	}
	if s.blank && !f.blank {
		return false
	}
	if s.left && f.right || s.right && !f.right {
		return false
	}
	if s.recto && !f.recto || s.verso && f.recto {
		return false
	}
	return true
}

// pageStyleSet is what the matching rules say about one page: merged page
// declarations and merged margin box declarations.
type pageStyleSet struct {
	decls []pageDecl
	boxes map[string][]pageDecl
}

// match merges the declarations of every rule that matches, least specific
// first so later ones win (CSS Paged Media 3 section 4.1).
func (pr *pageRules) match(f pageFacts) pageStyleSet {
	var hit []*pageRule
	for _, r := range pr.rules {
		if r.sel.matches(f) {
			hit = append(hit, r)
		}
	}
	sort.SliceStable(hit, func(i, j int) bool {
		if layerBefore(hit[i].layer, hit[j].layer) != layerBefore(hit[j].layer, hit[i].layer) {
			return layerBefore(hit[i].layer, hit[j].layer)
		}
		a, b := hit[i].sel.specificity(), hit[j].sel.specificity()
		for k := 0; k < 3; k++ {
			if a[k] != b[k] {
				return a[k] < b[k]
			}
		}
		return hit[i].order < hit[j].order
	})
	out := pageStyleSet{boxes: map[string][]pageDecl{}}
	for _, r := range hit {
		out.decls = append(out.decls, *r.decls...)
		for name, list := range r.boxes {
			out.boxes[name] = append(out.boxes[name], *list...)
		}
	}
	return out
}

// pageSizes are the named paper sizes of the size property (CSS Paged Media
// 3 section 7.1) in CSS px at 96 per inch, portrait.
var pageSizes = map[string][2]float64{
	"a5":     {148 * mmPx, 210 * mmPx},
	"a4":     {210 * mmPx, 297 * mmPx},
	"a3":     {297 * mmPx, 420 * mmPx},
	"b5":     {176 * mmPx, 250 * mmPx},
	"b4":     {250 * mmPx, 353 * mmPx},
	"jis-b5": {182 * mmPx, 257 * mmPx},
	"jis-b4": {257 * mmPx, 364 * mmPx},
	"letter": {8.5 * 96, 11 * 96},
	"legal":  {8.5 * 96, 14 * 96},
	"ledger": {11 * 96, 17 * 96},
}

const mmPx = 96.0 / 25.4

// zeroAsAuto gives the default page size for a size with a zero side. A page
// box with no area cannot hold or paint anything, so the used size is the
// initial value, as for auto (CSS Paged Media 3 section 7.1, with the
// resolution of csswg-drafts issue 8335).
func zeroAsAuto(size, def [2]float64) [2]float64 {
	if size[0] <= 0 || size[1] <= 0 {
		return def
	}
	return size
}

// parsePageSize reads a size value against the default page size. It
// reports false for an invalid value, which the cascade then ignores.
func parsePageSize(v string, def [2]float64) ([2]float64, bool) {
	fields := strings.Fields(asciiLower(v))
	if len(fields) == 0 || len(fields) > 2 {
		return def, false
	}
	var lens []float64
	var named string
	orient := ""
	for _, f := range fields {
		switch f {
		case "auto":
			if len(fields) != 1 {
				return def, false
			}
			return def, true
		case "portrait", "landscape":
			if orient != "" {
				return def, false
			}
			orient = f
		default:
			if _, ok := pageSizes[f]; ok {
				if named != "" || len(lens) > 0 {
					return def, false
				}
				named = f
				continue
			}
			l, ok := boxLength(f, 16)
			if !ok || l.Kind != LengthPx || l.Px < 0 || named != "" {
				return def, false
			}
			lens = append(lens, l.Px)
		}
	}
	var size [2]float64
	switch {
	case named != "":
		size = pageSizes[named]
		if len(lens) > 0 {
			return def, false
		}
	case len(lens) == 2:
		if orient != "" {
			return def, false
		}
		return zeroAsAuto([2]float64{lens[0], lens[1]}, def), true
	case len(lens) == 1:
		if orient != "" {
			return def, false
		}
		return zeroAsAuto([2]float64{lens[0], lens[0]}, def), true
	default:
		size = def
	}
	if orient == "landscape" && size[0] < size[1] || orient == "portrait" && size[0] > size[1] {
		size[0], size[1] = size[1], size[0]
	}
	return size, true
}
