package onehtml

import (
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/selector"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/style"
)

// indexPseudo files the complex selectors of the rule that end in a
// pseudo-element under the pseudo-element's name, for [Styles.PseudoStyle].
func (rs *ruleSet) indexPseudo(r *rule) {
	for i, c := range r.sel.items {
		if c.never || c.pkey == "" {
			// A selector of ::slotted() or ::part() alone selects the elements
			// themselves, across a shadow boundary; the cascade matches it with
			// the element rules. One that goes on to a pseudo-element
			// (::slotted(b)::before) styles that pseudo-element of those elements.
			continue
		}
		if c.slotted != nil || c.part != nil {
			rs.crossPseudo = true
		}
		if rs.pseudo == nil {
			rs.pseudo = map[string][]entry{}
		}
		name := c.pkey
		rs.pseudo[name] = append(rs.pseudo[name], entry{r, int32(i), c.spec})
	}
}

// pseudoNames lists the names a pseudo-element kind goes by in selectors:
// the standard name and the vendor names pages use.
func pseudoNames(kind string, one *[1]string) []string {
	if names, ok := sliderNames[kind]; ok {
		return names
	}
	one[0] = kind
	return one[:]
}

var sliderNames = map[string][]string{
	"slider-thumb": {"slider-thumb", "-webkit-slider-thumb", "-moz-range-thumb"},
	"slider-track": {"slider-track", "-webkit-slider-runnable-track", "-moz-range-track"},
	"slider-fill":  {"slider-fill", "-moz-range-progress"},
}

// pseudoExists says whether the element can have the pseudo-element at all,
// whatever the rules say: a placeholder needs a placeholder to show, the parts
// of a slider a range input.
func pseudoExists(n Node, kind string) bool {
	switch kind {
	case "placeholder":
		if !n.Is("input") && !n.Is("textarea") {
			return false
		}
		v, _ := n.Get("placeholder")
		return v != ""
	case "slider-thumb", "slider-track", "slider-fill":
		if !n.Is("input") {
			return false
		}
		t, _ := n.Get("type")
		return asciiLowerString(strings.TrimSpace(t)) == "range"
	}
	return true
}

// highlightProps are the properties a highlight pseudo-element such as
// ::selection accepts (CSS Pseudo-Elements 4, section 3.2, "Styling
// highlights"), and custom properties.
var highlightProps = map[string]bool{
	"color": true, "background-color": true, "text-decoration": true, "text-decoration-line": true,
	"text-decoration-style": true, "text-decoration-color": true, "text-decoration-thickness": true,
	"text-decoration-skip-ink": true, "text-underline-offset": true, "text-underline-position": true,
	"text-shadow": true, "text-emphasis-color": true, "-webkit-text-fill-color": true,
	"-webkit-text-stroke": true, "-webkit-text-stroke-color": true, "-webkit-text-stroke-width": true,
	"fill": true, "stroke": true, "stroke-width": true, "caret-color": true, "paint-order": true,
}

// columnProps are the properties ::column accepts (CSS Multi-column 2,
// section 4.8, "Styling Columns"), and custom properties; the column boxes
// are anonymous, so only what concerns scrolling to a column applies.
var columnProps = map[string]bool{
	"scroll-margin": true, "scroll-margin-top": true, "scroll-margin-right": true,
	"scroll-margin-bottom": true, "scroll-margin-left": true, "scroll-margin-block": true,
	"scroll-margin-block-start": true, "scroll-margin-block-end": true, "scroll-margin-inline": true,
	"scroll-margin-inline-start": true, "scroll-margin-inline-end": true,
	"scroll-snap-align": true, "scroll-snap-stop": true,
}

// pseudoAllowed is the set of properties a pseudo-element of the kind takes,
// or nil when it takes all of them.
func pseudoAllowed(kind string) map[string]bool {
	if kind == "column" {
		return columnProps
	}
	return nil
}

// pseudoDecls collects the declarations of the rules whose selector ends in
// one of the pseudo-element names and matches n, in ascending precedence.
func (s *Styles) pseudoDecls(n Node, names []string, allow map[string]bool) []*style.Declaration {
	var es []sentry
	nr, host := s.shadowPlace(n.id)
	for _, rs := range s.eng.sets {
		applies := s.setApplies(rs, nr, host)
		if !applies && !rs.crossPseudo {
			continue
		}
		for _, name := range names {
			list := rs.pseudo[name]
			if len(list) == 0 {
				continue
			}
			base := len(es)
			for _, e := range list {
				var ok bool
				prox := int32(noScope)
				if c := e.r.sel.items[e.item]; c.slotted != nil {
					ok = s.slottedMatch(rs, &e, c, n, nr)
				} else if c.part != nil {
					ok = nr >= 0 && s.partMatch(rs, &e, c, n, nr)
				} else if applies {
					ok, prox = s.itemMatches(&e, n)
				}
				if !ok {
					continue
				}
				// A rule whose selector list matches through several items counts once,
				// with the strongest specificity.
				dup := false
				for j := base; j < len(es); j++ {
					if es[j].k.order == e.r.order && es[j].k.group == groupOf(rs.origin, false) {
						dup = true
						break
					}
				}
				if dup {
					continue
				}
				for _, d := range e.r.decls {
					if allow != nil && d.Custom == "" && !allow[d.Prop.Name()] {
						continue
					}
					es = append(es, sentry{d, skey{d.Group, d.Layer, false, e.spec, prox, e.r.order, s.eng.ctxRank(rs.tree, d.Important)}})
				}
			}
		}
	}
	if len(es) == 0 {
		return nil
	}
	slices.SortStableFunc(es, func(a, b sentry) int { return cmpKey(&a.k, &b.k) })
	decls := make([]*style.Declaration, len(es))
	for i := range es {
		decls[i] = es[i].d
	}
	return decls
}

// PseudoStyle returns the computed style of a pseudo-element of an element,
// or nil when the element has none. kind is the pseudo-element's name without
// colons: "before", "after", "marker", "selection", "placeholder",
// "slider-thumb", "slider-track" or "slider-fill" (the vendor names of the
// slider parts in selectors, such as ::-webkit-slider-thumb, count too), or
// "before::marker" or "after::marker" for the marker of a ::before or ::after
// (CSS Pseudo-Elements 4, section 4.1; it inherits from that pseudo-element),
// or "scroll-button(direction)" for one of the ::scroll-button() pseudo-elements
// (up, down, left, right, block-start, block-end, inline-start, inline-end,
// prev or next; see the rules below). Only
// rules whose selector ends in exactly that pseudo-element apply, and the
// pseudo-element inherits from its element. A pseudo-element that generates
// no box (its content is none or normal) still has a style here; the caller
// reads the content property.
//
// ::slotted(compound)::before and ::part(name)::after rules style the
// pseudo-element of the slotted or exported element they select, in the
// stylesheet of the tree they are written in.
//
// A ::before or ::after has a style only when a rule styles it. A ::marker
// also has one on a list item (an li element or display: list-item) that no rule styles, and
// a ::placeholder only on an input or textarea with a non-empty placeholder
// attribute, the slider parts only on an input of type range. A ::selection
// takes only the properties highlights accept, and inherits from the
// ::selection of its parent element, so it has a style when any ancestor
// does.
//
// ::column (Multi-column 2, section 4.8) has a style on a multi-column
// container: all of its column boxes share it, and only scroll-margin,
// scroll-snap-align, scroll-snap-stop and custom properties apply; other
// declarations are ignored. It is nil on an element that is not a multicol
// container.
//
// ::scroll-button(dir) takes the rules written for dir, for '*', and for the
// same direction in the other vocabulary (physical or flow-relative, by the
// element's writing mode and direction); prev and next match only rules
// written with that keyword, since which axis they mean depends on layout.
func (s *Styles) PseudoStyle(n Node, kind string) *ComputedStyle {
	if !s.ok() || n.doc != s.doc || n.Kind() != ElementNode {
		return nil
	}
	kind = asciiLowerString(strings.TrimLeft(kind, ":"))
	if strings.HasPrefix(kind, "scroll-button(") && strings.HasSuffix(kind, ")") {
		return s.scrollButtonStyle(n, strings.TrimSpace(kind[len("scroll-button("):len(kind)-1]))
	}
	if !pseudoExists(n, kind) {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if kind == "selection" {
		if st := s.highlight(n.id, names1(kind)); st != nil {
			return &ComputedStyle{st}
		}
		return nil
	}
	if kind == "column" && !s.isMulticol(n.id) {
		return nil
	}
	if i := strings.LastIndex(kind, "::"); i > 0 {
		// A chained pseudo-element (::before::marker) inherits from the
		// pseudo-element it hangs on, or from the element when no rule styles
		// that one (Pseudo-Elements 4, section 4.1).
		decls := s.pseudoDecls(n, []string{kind}, nil)
		if len(decls) == 0 {
			return nil
		}
		parent := s.get(n.id)
		var on [1]string
		if pd := s.pseudoDecls(n, pseudoNames(kind[:i], &on), nil); len(pd) > 0 {
			parent = s.computeFor(n.id, parent, pd, true)
		}
		return &ComputedStyle{s.computeFor(n.id, parent, decls, true)}
	}
	var one [1]string
	decls := s.pseudoDecls(n, pseudoNames(kind, &one), pseudoAllowed(kind))
	if len(decls) == 0 {
		if kind != "marker" || !n.Is("li") && s.get(n.id).Get("display") != "list-item" {
			return nil
		}
	}
	return &ComputedStyle{s.computeFor(n.id, s.get(n.id), decls, true)}
}

// isMulticol reports whether the element is a multi-column container: any of
// column-width, column-count and column-height is not auto (Multicol 2,
// section 3). The caller holds s.mu.
func (s *Styles) isMulticol(id int32) bool {
	cs := s.get(id)
	for _, p := range []string{"column-width", "column-count", "column-height"} {
		if v := cs.Get(p); v != "auto" && v != "" {
			return true
		}
	}
	return false
}

func names1(k string) []string { return []string{k} }

// highlight computes the style of a highlight pseudo-element: it inherits from
// the same pseudo-element of the parent element, or from the parent element
// when none has one. It is nil when neither the element nor any ancestor has a
// rule for it. The caller holds s.mu.
func (s *Styles) highlight(id int32, names []string) *style.Style {
	d := s.doc
	if s.hl == nil {
		s.hl = map[int32]*style.Style{}
	}
	var chain []int32
	for x := id; x >= 0 && d.nodes[x].kind == ElementNode; x = s.flatParent(x) {
		if _, ok := s.hl[x]; ok {
			break
		}
		chain = append(chain, x)
	}
	for i := len(chain) - 1; i >= 0; i-- {
		x := chain[i]
		var parentHL *style.Style
		var parent *style.Style
		if p := s.flatParent(x); p >= 0 && d.nodes[p].kind == ElementNode {
			parentHL = s.hl[p]
			parent = s.get(p)
		}
		decls := s.pseudoDecls(d.h(x), names, highlightProps)
		switch {
		case len(decls) == 0 && parentHL == nil:
			s.hl[x] = nil
		default:
			if parentHL != nil {
				parent = parentHL
			}
			s.hl[x] = s.computeFor(x, parent, decls, true)
		}
	}
	return s.hl[id]
}

// scrollButtonStyle computes ::scroll-button(dir) of n (CSS Overflow 5,
// "Scroll Buttons"). The rules that apply are those written for the
// direction itself, for the same direction in the other vocabulary (a
// physical one for a flow-relative one under n's writing mode and direction,
// and the reverse), and for '*'. prev and next depend on how far each axis
// scrolls, which only layout knows; they match only rules written with that
// very keyword, so a renderer that has resolved them asks for the direction
// they chose and for prev or next separately. Like ::before, it has a style
// only when a rule styles it.
func (s *Styles) scrollButtonStyle(n Node, dir string) *ComputedStyle {
	if !selector.IsScrollButtonDirection(dir) || !s.eng.stylesScrollButtons() {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	names := []string{"scroll-button(*)", "scroll-button(" + dir + ")"}
	if alt := s.scrollButtonAlias(n.id, dir); alt != "" {
		names = append(names, "scroll-button("+alt+")")
	}
	decls := s.pseudoDecls(n, names, nil)
	if len(decls) == 0 {
		return nil
	}
	return &ComputedStyle{s.computeFor(n.id, s.get(n.id), decls, true)}
}

func (e *engine) stylesScrollButtons() bool {
	e.buttons.Do(func() {
		for _, rs := range e.sets {
			for name := range rs.pseudo {
				if strings.HasPrefix(name, "scroll-button(") {
					e.buttoned = true
					return
				}
			}
		}
	})
	return e.buttoned
}

// scrollButtonAlias names direction dir in the other vocabulary for element
// id: the physical direction of a flow-relative one and the other way round.
// It is empty for prev and next, and for a direction that no flow-relative
// one maps to.
func (s *Styles) scrollButtonAlias(id int32, dir string) string {
	st := s.get(id)
	wm, rtl := st.Get("writing-mode"), st.Get("direction") == "rtl"
	// Physical sides in order block-start, block-end, inline-start, inline-end.
	var phys [4]string
	switch {
	case strings.HasPrefix(wm, "vertical-rl") || wm == "sideways-rl":
		phys = [4]string{"right", "left", "up", "down"}
		if rtl {
			phys[2], phys[3] = "down", "up"
		}
	case strings.HasPrefix(wm, "vertical-lr") || wm == "sideways-lr":
		phys = [4]string{"left", "right", "up", "down"}
		if wm == "sideways-lr" {
			phys[2], phys[3] = "down", "up"
		}
		if rtl {
			phys[2], phys[3] = phys[3], phys[2]
		}
	default:
		phys = [4]string{"up", "down", "left", "right"}
		if rtl {
			phys[2], phys[3] = "right", "left"
		}
	}
	logical := [4]string{"block-start", "block-end", "inline-start", "inline-end"}
	for i := range logical {
		switch dir {
		case logical[i]:
			return phys[i]
		case phys[i]:
			return logical[i]
		}
	}
	return ""
}
