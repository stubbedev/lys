package onerender

import (
	"math"
	"slices"
	"sort"
)

// pressDocument is the default action of a primary press that landed on page
// text rather than on a form control: it places the caret, selects a word or
// a paragraph on a double or triple click, extends with Shift, and begins a
// drag (UI Events section 3.6 mousedown; selectstart per HTML Standard
// section 6.7). A press on user-select: none text leaves the selection alone.
func (p *Page) pressDocument(t NodeID, in PointerInput, count int) {
	if p.userSelectOf(t) == UserSelectNone {
		return
	}
	pos, ok := p.nearestTextPosition(in.X, in.Y)
	if !ok {
		p.ClearSelection()
		return
	}
	shift := in.Modifiers&ModShift != 0 && count == 1 && p.sel != nil
	if !shift {
		parent := p.tree.Parent(pos.Node)
		if parent == NoNode || !p.dispatchTrusted(parent, "selectstart", true, true, nil) {
			return
		}
	}
	// user-select: all makes the nearest element that asks for it select as
	// one piece (CSS UI 4 section 6.2).
	for n, d := t, 0; n != NoNode && p.tree.valid(n) && d < 1<<16; n, d = p.tree.nodes[n].parent, d+1 {
		if st := p.tree.nodes[n].style; st != nil && st.UserSelect == UserSelectAll {
			if p.SelectNodeContents(n) {
				return
			}
			break
		}
	}
	switch {
	case shift:
		p.setDocSelection(p.sel.anchor, pos, true)
	case count == 2:
		a, b := wordAt(p.tree.Text(pos.Node), pos.Offset)
		p.setDocSelection(TextPosition{pos.Node, a}, TextPosition{pos.Node, b}, false)
	case count >= 3:
		p.selectParagraph(pos.Node)
	default:
		p.setDocSelection(pos, pos, true)
	}
}

// selectParagraph selects the text of the block that holds a text node.
func (p *Page) selectParagraph(node NodeID) {
	block := p.blockOf(node)
	items, _ := p.selectableItems()
	first, last := NoNode, NoNode
	for _, it := range items {
		if it.br || block != NoNode && !p.within(it.id, block) {
			continue
		}
		if first == NoNode {
			first = it.id
		}
		last = it.id
	}
	if first == NoNode {
		return
	}
	p.setDocSelection(TextPosition{first, 0}, TextPosition{last, utf16Len(p.tree.Text(last))}, false)
}

// dragDocSelection moves the focus of the selection being dragged to the text
// nearest the pointer.
func (p *Page) dragDocSelection(in PointerInput) {
	if pos, ok := p.nearestTextPosition(in.X, in.Y); ok {
		p.setDocSelection(p.sel.anchor, pos, true)
	}
}

// nearestTextPosition returns the caret position in selectable text nearest
// to a point in viewport px: the text under it, else the closest line, as a
// browser places a caret for a press beside or between lines.
func (p *Page) nearestTextPosition(x, y float64) (TextPosition, bool) {
	var best *Fragment
	var bestLeft, bestTop float64
	bdy, bdx := math.Inf(1), math.Inf(1)
	for _, l := range p.linesNear(y) {
		p.selected++
		r := l.r
		dy, dx := 0.0, 0.0
		if y < r.Y {
			dy = r.Y - y
		} else if y >= r.Y+r.H {
			dy = y - (r.Y + r.H)
		}
		if x < r.X {
			dx = r.X - x
		} else if x > r.X+r.W {
			dx = x - (r.X + r.W)
		}
		if l.f.vertical() {
			dx, dy = dy, dx
		}
		if dy < bdy || dy == bdy && dx < bdx {
			best, bestLeft, bestTop, bdy, bdx = l.f, r.X, r.Y, dy, dx
		}
	}
	if best == nil {
		return TextPosition{}, false
	}
	c := p.caretInText(best, textAlong(best, x-bestLeft, y-bestTop))
	if !c.InText {
		return TextPosition{}, false
	}
	return TextPosition{c.Text, c.Offset}, true
}

// selectableLines are the fragments of the text that may be selected, in
// document order, where they lie at the scroll offsets of scrollGen.
type selectableLines struct {
	scrollGen uint64
	all       []selectableLine
	// across says that some run down the page, beside each other.
	across bool
}

// selectableLine is a fragment of text: lowest is the lowest bottom edge of
// those before it and its own, and highest the highest top edge of its own and
// those after.
type selectableLine struct {
	f               *Fragment
	r               Rect
	lowest, highest float64
}

func (f *Fragment) vertical() bool { return f.Box != nil && f.Box.Style.WritingMode.Vertical() }

// lines are the fragments of the text that may be selected, found once for a
// layout and a scroll.
func (p *Page) lines() *selectableLines {
	items, _ := p.selectableItems()
	if ls := p.selectable.lines; ls != nil && ls.scrollGen == p.scrollGen {
		return ls
	}
	ls := &selectableLines{scrollGen: p.scrollGen}
	lowest := math.Inf(-1)
	for _, it := range items {
		if it.br {
			continue
		}
		for _, fr := range p.fragIndex()[it.id] {
			r := p.shifted(fr)
			lowest = max(lowest, r.Y+r.H)
			ls.all = append(ls.all, selectableLine{f: fr.f, r: r, lowest: lowest})
			ls.across = ls.across || fr.f.vertical()
		}
	}
	highest := math.Inf(1)
	for i := range slices.Backward(ls.all) {
		highest = min(highest, ls.all[i].r.Y)
		ls.all[i].highest = highest
	}
	p.selectable.lines = ls
	return ls
}

// linesNear are the lines among which the one nearest to y is: the lowest of
// those that end above it, those that may reach it and the highest of those that
// begin below.
func (p *Page) linesNear(y float64) []selectableLine {
	ls := p.lines()
	if ls.across {
		return ls.all
	}
	all := ls.all
	from := sort.Search(len(all), func(i int) bool { return all[i].lowest >= y })
	if from > 0 {
		above := all[from-1].lowest
		from = sort.Search(from, func(i int) bool { return all[i].lowest >= above })
	}
	to := sort.Search(len(all), func(i int) bool { return all[i].highest > y })
	if to < len(all) {
		below := all[to].highest
		to = sort.Search(len(all), func(i int) bool { return all[i].highest > below })
	}
	return all[from:to]
}
