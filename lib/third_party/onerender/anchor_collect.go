package onerender

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// Anchor functions and @position-try rules come from the cascade: the
// declarations hold anchor() and anchor-size() as text and Styles.PositionTry
// returns the winning rule of a name.

// tryDecl is one declaration of a @position-try rule.
type tryDecl struct{ name, value string }

// anchorNames lists the properties whose presence makes a document use anchor
// positioning.
func anchorPropertyName(n string) bool {
	switch asciiLower(n) {
	case "anchor-name", "anchor-scope", "position-anchor", "position-area",
		"position-try", "position-try-fallbacks", "position-try-order", "position-visibility":
		return true
	}
	return false
}

// hasAnchorFn reports whether a value holds an anchor function.
func hasAnchorFn(v string) bool {
	for i := 0; i+7 <= len(v); i++ {
		if v[i] != 'a' && v[i] != 'A' {
			continue
		}
		if i > 0 {
			if c := v[i-1]; isAlpha(c) || c == '-' || c == '_' || c >= '0' && c <= '9' {
				continue
			}
		}
		rest := asciiLower(v[i:min(len(v), i+13)])
		if strings.HasPrefix(rest, "anchor(") || strings.HasPrefix(rest, "anchor-size(") {
			return true
		}
	}
	return false
}

// anchorDecl reports whether a declaration belongs to anchor positioning.
func anchorDecl(name, value string) bool {
	if anchorPropertyName(name) {
		return true
	}
	switch asciiLower(name) {
	case "align-self", "justify-self", "place-self":
		return strings.Contains(asciiLower(value), "anchor-center")
	}
	return hasAnchorFn(value)
}

func attrUsesAnchor(s string) bool {
	if !strings.Contains(s, "anchor") && !strings.Contains(s, "position-") {
		return false
	}
	for _, d := range splitDeclarations(s) {
		if anchorDecl(d.name, d.value) {
			return true
		}
	}
	return false
}

// docUsesAnchor reports whether the document uses anchor positioning.
func docUsesAnchor(doc *onehtml.Document) bool {
	sheets := doc.Stylesheets()
	if doc.HasShadowRoots() {
		// A shadow tree's sheets can hold anchor rules of their own.
		for root := range doc.ShadowRoots() {
			sheets = append(sheets, doc.StylesheetsIn(root)...)
		}
	}
	for _, sh := range sheets {
		for r := range sh.Rules() {
			if strings.HasPrefix(r.Selector(), "@position-try ") {
				return true
			}
			for d := range r.Declarations() {
				if anchorDecl(d.Name, d.Value) {
					return true
				}
			}
		}
	}
	root := doc.DocumentElement()
	if !root.Valid() {
		return false
	}
	check := func(n onehtml.Node) bool {
		if n.Kind() != onehtml.ElementNode {
			return false
		}
		a, ok := n.Attribute("style")
		return ok && attrUsesAnchor(a.Value())
	}
	if check(root) {
		return true
	}
	for n := range scanNodes(root) {
		if check(n) {
			return true
		}
	}
	return false
}

// fixAnchor fills in the anchor positioning part of the style of element n.
func (p *Page) fixAnchor(st *Style, cs *onehtml.ComputedStyle, n onehtml.Node) {
	u := unitCtx{fs: st.FontSize, rootFs: 16, vw: p.opts.Width, vh: p.opts.Height}
	if p.fonts != nil && p.fonts.root != nil {
		u.rootFs = p.fonts.root.FontSize / p.fonts.root.effZoom()
	}
	a := parseAnchorStyle(cs.Get, u)
	if a == nil && (st.Position == PositionAbsolute || st.Position == PositionFixed) {
		a = &anchorStyle{u: u, vis: pvAnchorVisible}
	}
	if a == nil {
		return
	}
	if st.Position == PositionAbsolute || st.Position == PositionFixed {
		readAnchorDecls(a, cs)
	}
	center := st.Grid.AlignSelf.Kind == AlignAnchorCenter || st.Grid.JustifySelf.Kind == AlignAnchorCenter
	if !center && a.decl.empty() && len(a.names) == 0 && !a.scopeAll && len(a.scope) == 0 && a.pos.kind == paNormal && !a.area.set && len(a.tries) == 0 && a.vis == pvAnchorVisible {
		return
	}
	st.anchor = a
}

// fixAnchorPseudo fills in the anchor positioning part of the style of a
// generated pseudo-element: the same as for an element, with the rules whose
// selector ends in that pseudo-element.
func (p *Page) fixAnchorPseudo(st *Style, cs *onehtml.ComputedStyle, n onehtml.Node, name string) {
	u := unitCtx{fs: st.FontSize, rootFs: 16, vw: p.opts.Width, vh: p.opts.Height}
	if p.fonts != nil && p.fonts.root != nil {
		u.rootFs = p.fonts.root.FontSize / p.fonts.root.effZoom()
	}
	a := parseAnchorStyle(cs.Get, u)
	if a == nil && (st.Position == PositionAbsolute || st.Position == PositionFixed) {
		a = &anchorStyle{u: u, vis: pvAnchorVisible}
	}
	if a == nil {
		return
	}
	if st.Position == PositionAbsolute || st.Position == PositionFixed {
		readAnchorDecls(a, cs)
	}
	st.anchor = a
}

// readAnchorDecls takes the anchor functions of the inset, margin and sizing
// properties, and the self-alignments naming anchor-center, from the computed
// values.
func readAnchorDecls(a *anchorStyle, cs *onehtml.ComputedStyle) {
	for i := anchorProp(0); i < apArea; i++ {
		v := trimSpace(cs.Get(anchorPropNames[i]))
		switch {
		case i >= apAlignSelf:
			if strings.Contains(asciiLower(v), "anchor-center") {
				a.decl[i] = v
			}
		case hasAnchorFn(v):
			// anchor() belongs to the insets only; anchor-size() to the rest.
			if i >= apWidth && hasAnchorCall(v) {
				continue
			}
			a.decl[i] = v
		}
	}
}

// hasAnchorCall reports whether a value holds anchor() (not anchor-size()).
func hasAnchorCall(v string) bool {
	for i := 0; i+7 <= len(v); i++ {
		if (v[i] == 'a' || v[i] == 'A') && asciiLower(v[i:i+7]) == "anchor(" {
			if i == 0 || !(isAlpha(v[i-1]) || v[i-1] == '-' || v[i-1] == '_' || v[i-1] >= '0' && v[i-1] <= '9') {
				return true
			}
		}
	}
	return false
}

// noteAnchorDep keeps anchorDep and the rules read from the sheets current
// across an edit.
func (p *Page) noteAnchorDep(cs *onehtml.ChangeSet) {
	if cs.Impact()&onehtml.ImpactStyleSheets != 0 {
		p.anchorDep = p.anchorDep || docUsesAnchor(p.doc)
		return
	}
	if p.anchorDep {
		return
	}
	for _, ch := range cs.Changes {
		if ch.Kind&onehtml.ChangeAttributes != 0 {
			for _, a := range ch.Attrs {
				if a.HasNew && a.Name == "style" && attrUsesAnchor(a.New) {
					p.anchorDep = true
				}
			}
		}
		if ch.Kind&onehtml.ChangeAdded != 0 && ch.Node.Kind() == onehtml.ElementNode {
			if a, ok := ch.Node.Attribute("style"); ok && attrUsesAnchor(a.Value()) {
				p.anchorDep = true
			}
		}
	}
}
