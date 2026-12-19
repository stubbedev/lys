package onerender

import (
	"reflect"
	"sort"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// inheritedAnimProps are the animatable properties whose animated value
// reaches descendants that inherit them (CSS Animations 1 section 3: the
// animated value is the element's computed value for inheritance). The typed
// field each one fills belongs to the element alone, so a descendant's style
// can be re-read with the value substituted.
var inheritedAnimProps = map[string]bool{
	"color": true, "visibility": true, "list-style-type": true, "list-style-position": true,
	"list-style-image": true, "text-align": true, "text-transform": true, "letter-spacing": true,
	"word-spacing": true, "cursor": true, "pointer-events": true, "caret-color": true,
}

// inhState is what an animated ancestor pushed into one descendant: the
// descendant's own style, the style installed in its place and the values
// that style came from.
type inhState struct {
	base, pushed *Style
	sig          string
}

// inheritInto gives the descendants of an animated element the animated
// values of its inherited properties. A descendant takes a value only while
// its own computed value is the inherited one, and the walk stops below a
// descendant that sets the property itself or is animated on its own.
func (e *animEngine) inheritInto(an *animNode, vals map[string]string) {
	var names []string
	for k := range vals {
		if inheritedAnimProps[k] {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	if len(names) == 0 && len(an.inhKids) == 0 {
		an.inhVals = nil
		return
	}
	p := e.p
	t := p.tree
	if len(names) == 0 {
		an.inhVals = nil
	} else {
		an.inhVals = map[string]string{}
		for _, k := range names {
			an.inhVals[k] = vals[k]
		}
	}
	// Names that were pushed before still need a look, so that a value that
	// stopped being animated is put back.
	all := names
	for _, k := range an.inhNames {
		if an.inhVals[k] == "" {
			all = append(all, k)
		}
	}
	an.inhNames = names
	touched := map[NodeID]bool{}
	type frame struct {
		id    NodeID
		names []string
	}
	stack := []frame{{an.id, all}}
	budget := 1 << 16
	for len(stack) > 0 && budget > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for c := t.nodes[f.id].first; c != NoNode && budget > 0; c = t.nodes[c].next {
			budget--
			cn := &t.nodes[c]
			if cn.kind != NodeElement || cn.pseudo != PseudoNone || e.nodes[c] != nil {
				continue
			}
			dn := p.DOMNode(c)
			if !dn.Valid() {
				continue
			}
			cs := p.styles.ComputedStyle(dn)
			if cs == nil {
				continue
			}
			var keep []string
			for _, k := range f.names {
				if src, ok := cs.Source(k); ok && src.Inherited {
					keep = append(keep, k)
				}
			}
			if len(keep) == 0 {
				continue
			}
			touched[c] = true
			e.pushInherited(an, c, cs, keep)
			stack = append(stack, frame{c, keep})
		}
	}
	for c, st := range an.inhKids {
		if touched[c] {
			continue
		}
		if t.valid(c) && t.nodes[c].style == st.pushed {
			t.SetStyle(c, st.base)
		}
		delete(an.inhKids, c)
	}
}

// pushInherited installs on descendant c its style with the animated values
// of names (those the ancestor animates now) substituted, or its own style
// back when none is animated any longer.
func (e *animEngine) pushInherited(an *animNode, c NodeID, cs *onehtml.ComputedStyle, names []string) {
	p := e.p
	t := p.tree
	var sb strings.Builder
	cur := map[string]string{}
	for _, k := range names {
		if v, ok := an.inhVals[k]; ok {
			cur[k] = v
			sb.WriteString(k + ":" + v + ";")
		}
	}
	sig := sb.String()
	if an.inhKids == nil {
		an.inhKids = map[NodeID]*inhState{}
	}
	st := an.inhKids[c]
	have := t.Style(c)
	if st != nil && have != st.pushed {
		st = nil // the page styled the node again since
	}
	if st != nil && st.sig == sig {
		return
	}
	var base *Style
	if st != nil {
		base = st.base
	} else {
		base = have
	}
	if base == nil {
		return
	}
	if len(cur) == 0 {
		if st != nil {
			t.SetStyle(c, base)
			delete(an.inhKids, c)
		}
		return
	}
	dpr := p.opts.DevicePixelRatio
	rel := sheetRelative(cs)
	b0, over := NewStyle(), NewStyle()
	parseComputedWith(b0, cs, rel, dpr)
	parseComputedWith(over, cs, func(name string) string {
		if v, ok := cur[name]; ok {
			return v
		}
		return rel(name)
	}, dpr)
	z := base.effZoom()
	applyZoom(b0, z, dpr)
	applyZoom(over, z, dpr)
	d := new(Style)
	*d = *base
	dv, ov, bv := reflect.ValueOf(d).Elem(), reflect.ValueOf(over).Elem(), reflect.ValueOf(b0).Elem()
	for i := 0; i < dv.NumField(); i++ {
		if !dv.Field(i).CanSet() {
			continue
		}
		if !reflect.DeepEqual(ov.Field(i).Interface(), bv.Field(i).Interface()) {
			dv.Field(i).Set(ov.Field(i))
		}
	}
	t.SetStyle(c, d)
	an.inhKids[c] = &inhState{base: base, pushed: d, sig: sig}
}
