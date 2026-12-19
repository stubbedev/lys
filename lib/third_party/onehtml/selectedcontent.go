package onehtml

import "github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"

// Customizable select: a selectedcontent element mirrors the contents of the
// select's selected option (HTML, "The selectedcontent element"). Browsers
// keep the mirror up to date as the DOM changes; a parser run to completion
// has the same end state as one update after the tree is built, so the
// parser applies it once, to every select in the document.

func (d *Document) attrNamed(n int32, name atom.Atom) (int32, bool) {
	r := &d.nodes[n]
	for i := int32(0); i < int32(r.nattr); i++ {
		a := &d.attrs[r.attr+i]
		if a.ns == NoNamespace && a.name == name {
			return r.attr + i, true
		}
	}
	return -1, false
}

func (d *Document) isHTMLEl(n int32, a atom.Atom) bool {
	r := &d.nodes[n]
	return r.kind == ElementNode && r.ns == HTML && r.name == a
}

// updateSelectedContent applies the update to every select in the document.
func (d *Document) updateSelectedContent() {
	// The first pass only looks for the rare case, so documents without a
	// selectedcontent element pay one scan.
	var contents []int32
	for n := d.nodes[0].first; n >= 0; {
		if d.isHTMLEl(n, atom.Selectedcontent) {
			contents = append(contents, n)
		}
		n = d.nextInTree(n, 0)
	}
	if len(contents) == 0 {
		return
	}
	done := map[int32]bool{}
	for _, sc := range contents {
		sel, ok := d.selectFor(sc)
		if !ok || done[sel] {
			continue
		}
		done[sel] = true
		d.updateSelect(sel)
	}
}

// nextInTree returns the node after n in pre-order within root's subtree, or
// -1.
func (d *Document) nextInTree(n, root int32) int32 {
	if f := d.nodes[n].first; f >= 0 {
		return f
	}
	for n >= 0 && n != root {
		if nx := d.nodes[n].next; nx >= 0 {
			return nx
		}
		n = d.nodes[n].parent
	}
	return -1
}

// selectFor finds the select a selectedcontent reflects: its nearest select
// ancestor, provided no other select, option or selectedcontent lies between
// (recalculate a selectedcontent element's disabledness).
func (d *Document) selectFor(sc int32) (int32, bool) {
	sel := int32(-1)
	for a := d.nodes[sc].parent; a >= 0; a = d.nodes[a].parent {
		switch {
		case d.isHTMLEl(a, atom.Select):
			if sel >= 0 {
				return -1, false
			}
			sel = a
		case d.isHTMLEl(a, atom.Option), d.isHTMLEl(a, atom.Selectedcontent):
			return -1, false
		}
	}
	return sel, sel >= 0
}

func (d *Document) optionsOf(sel int32) []int32 {
	var out []int32
	n := d.nodes[sel].first
	for n >= 0 {
		skip := false
		switch {
		case d.isHTMLEl(n, atom.Option):
			out = append(out, n)
			skip = true
		case d.isHTMLEl(n, atom.Select), d.isHTMLEl(n, atom.Hr), d.isHTMLEl(n, atom.Datalist):
			skip = true
		case d.isHTMLEl(n, atom.Optgroup):
			for a := d.nodes[n].parent; a >= 0 && a != sel; a = d.nodes[a].parent {
				if d.isHTMLEl(a, atom.Optgroup) {
					skip = true
				}
			}
		}
		if !skip && d.nodes[n].first >= 0 {
			n = d.nodes[n].first
			continue
		}
		for n >= 0 && n != sel && d.nodes[n].next < 0 {
			n = d.nodes[n].parent
		}
		if n < 0 || n == sel {
			break
		}
		n = d.nodes[n].next
	}
	return out
}

func (d *Document) optionDisabled(o int32) bool {
	if _, ok := d.attrNamed(o, atom.Disabled); ok {
		return true
	}
	if p := d.nodes[o].parent; p >= 0 && d.isHTMLEl(p, atom.Optgroup) {
		_, ok := d.attrNamed(p, atom.Disabled)
		return ok
	}
	return false
}

func (d *Document) updateSelect(sel int32) {
	if _, multiple := d.attrNamed(sel, atom.Multiple); multiple {
		return
	}
	opts := d.optionsOf(sel)
	// Selectedness: the selected attribute, then the selectedness setting
	// algorithm for a display size of one.
	displaySize1 := true
	if i, ok := d.attrNamed(sel, atom.Size); ok {
		if n, ok := parseNonNegInt(d.str(d.attrs[i].value)); ok && n > 1 {
			displaySize1 = false
		}
	}
	selected := int32(-1)
	firstEnabled := int32(-1)
	for _, o := range opts {
		if _, ok := d.attrNamed(o, atom.Selected); ok {
			selected = o
		}
		if firstEnabled < 0 && !d.optionDisabled(o) {
			firstEnabled = o
		}
	}
	if selected < 0 && displaySize1 {
		selected = firstEnabled
	}
	for sc := d.nodes[sel].first; sc >= 0; sc = d.nextInTree(sc, sel) {
		if !d.isHTMLEl(sc, atom.Selectedcontent) {
			continue
		}
		if s, ok := d.selectFor(sc); !ok || s != sel {
			continue
		}
		// Replace the contents of the selectedcontent element.
		for c := d.nodes[sc].first; c >= 0; {
			nx := d.nodes[c].next
			d.detach(c)
			c = nx
		}
		if selected < 0 {
			continue
		}
		for c := d.nodes[selected].first; c >= 0; c = d.nodes[c].next {
			if cl := d.cloneTree(c); cl >= 0 {
				d.appendChild(sc, cl)
			}
		}
	}
}

// parseNonNegInt implements the rules for parsing non-negative integers.
func parseNonNegInt(s string) (int, bool) {
	i := 0
	for i < len(s) && isWS(s[i]) {
		i++
	}
	if i < len(s) && s[i] == '+' {
		i++
	}
	st := i
	n := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		if n < 1<<24 {
			n = n*10 + int(s[i]-'0')
		}
		i++
	}
	return n, i > st
}

// cloneTree deep-copies the subtree at n, leaving out the elements the
// standard removes from a cloned option's contents. It returns the copy's
// root, or -1 when n itself is one of them.
func (d *Document) cloneTree(n int32) int32 {
	if d.removedInClone(n) {
		return -1
	}
	root := d.cloneOne(n)
	type pair struct{ src, dst int32 }
	stack := []pair{{n, root}}
	for len(stack) > 0 {
		pr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		srcKids := d.nodes[pr.src].first
		if d.nodes[pr.src].kind == ElementNode && d.nodes[pr.src].aux > 0 && d.nodes[pr.src].ns == HTML && d.nodes[pr.src].name == atom.Template {
			// A template's children live in its contents fragment.
			srcKids = d.nodes[d.nodes[pr.src].aux].first
			pr.dst = d.nodes[pr.dst].aux
		}
		for c := srcKids; c >= 0; c = d.nodes[c].next {
			if d.removedInClone(c) {
				continue
			}
			cc := d.cloneOne(c)
			d.appendChild(pr.dst, cc)
			stack = append(stack, pair{c, cc})
		}
	}
	return root
}

func (d *Document) removedInClone(n int32) bool {
	r := &d.nodes[n]
	if r.kind != ElementNode {
		return false
	}
	switch r.ns {
	case HTML:
		switch r.name {
		case atom.Script, atom.Frame, atom.Iframe, atom.Embed, atom.Object:
			return true
		}
	case SVG:
		return r.name == atom.Script
	}
	return false
}

// cloneOne copies one node without its children. The copy has no source.
func (d *Document) cloneOne(n int32) int32 {
	c := d.newNode(d.nodes[n].kind)
	o := d.nodes[n]
	r := &d.nodes[c]
	r.ns, r.name, r.data = o.ns, o.name, o.data
	r.flags = flagSynthetic
	if o.kind == DoctypeNode {
		r.aux = o.aux
	}
	if o.nattr > 0 {
		first := int32(len(d.attrs))
		for i := int32(0); i < int32(o.nattr); i++ {
			a := d.attrs[o.attr+i]
			a.start, a.end, a.vstart, a.vend = -1, -1, -1, -1
			d.attrs = append(d.attrs, a)
		}
		r.attr, r.nattr = first, o.nattr
	}
	if o.kind == ElementNode && o.ns == HTML && o.name == atom.Template && o.aux > 0 {
		f := d.newNode(FragmentNode)
		d.nodes[c].aux = f
	}
	return c
}
