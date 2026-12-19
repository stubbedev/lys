package onerender

import "math"

type paintProperty struct {
	take   func(dst, src *Style)
	layout func(st *Style) bool
}

var paintOnly = [...]paintProperty{
	{take: func(d, s *Style) { d.Color = s.Color }},
	{take: func(d, s *Style) { d.TextFill, d.HasTextFill = s.TextFill, s.HasTextFill }},
	{take: func(d, s *Style) { d.BackgroundColor = s.BackgroundColor }},
	{take: func(d, s *Style) { d.BorderColor = s.BorderColor }, layout: isTablePart},
	{take: func(d, s *Style) { d.ColumnRuleColor = s.ColumnRuleColor }},
	{take: func(d, s *Style) { d.Paint.Deco = s.Paint.Deco }},
	{take: func(d, s *Style) { d.Paint.Outline = s.Paint.Outline }},
	{take: func(d, s *Style) { d.Paint.BoxShadow = s.Paint.BoxShadow }},
	{take: func(d, s *Style) { d.Paint.TextShadow = s.Paint.TextShadow }},
}

func eqDecoration(a, b DecorationSpec) bool {
	if math.IsNaN(a.Offset) && math.IsNaN(b.Offset) {
		a.Offset, b.Offset = 0, 0
	}
	return a == b
}

func isTablePart(st *Style) bool { return tableClass(st.Display) != DisplayBlock }

func paintsOnly(old, st *Style) bool {
	probe := *old
	for _, pp := range paintOnly {
		if pp.layout == nil || !pp.layout(old) {
			pp.take(&probe, st)
		}
	}
	return styleEq(&probe, st)
}

func (p *Page) restyleInPaint(id NodeID, st *Style) bool {
	t := p.tree
	old := t.nodes[id].style
	if old == nil || old == st || t.nodes[id].flags != 0 || t.nodes[id].tag == "wbr" || int(id) >= len(p.boxOf) || styleEq(old, st) || !paintsOnly(old, st) {
		return false
	}
	if _, ok := p.runInHostOf[id]; ok {
		return false
	}
	owner := p.boxOf[id]
	if owner == nil {
		for a := t.nodes[id].parent; a != NoNode && owner == nil; a = t.nodes[a].parent {
			if b := p.boxOf[a]; b != nil && b.Kind == BoxBlock {
				owner = b
			}
		}
	}
	if owner == nil {
		return false
	}
	for b := owner; b != nil; b = b.Parent {
		if b.Style != nil && (b.Style.firstLine != nil || b.Style.firstLetter != nil) {
			return false
		}
	}
	if found, ok := boxesOf(owner, id, old); !ok || found == 0 {
		return false
	}
	t.nodes[id].style = st
	swapStyle(owner, id, old, st)
	p.repaints++
	return true
}

func boxesOf(b *Box, id NodeID, old *Style) (int, bool) {
	n := 0
	if b.Node == id {
		if b.Style != old || b.phys != nil || b.splitAfter || b.Continuation {
			return 0, false
		}
		for _, c := range b.Children {
			if c.Anonymous && c.Style != old {
				return 0, false
			}
		}
		n++
	}
	for _, c := range b.Children {
		if !reaches(c, id) {
			continue
		}
		k, ok := boxesOf(c, id, old)
		if !ok {
			return 0, false
		}
		n += k
	}
	return n, true
}

func swapStyle(b *Box, id NodeID, old, st *Style) {
	if b.Node == id || b.Style == old && b.Parent != nil && b.Parent.Node == id {
		b.Style = st
	}
	for _, c := range b.Children {
		if reaches(c, id) {
			swapStyle(c, id, old, st)
		}
	}
}

func reaches(b *Box, id NodeID) bool {
	return b.Node == id || b.Anonymous || b.Kind != BoxBlock
}
