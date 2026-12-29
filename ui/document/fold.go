package document

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// foldDuration is how long a section takes to fold or unfold.
const foldDuration = 180 * time.Millisecond

// Line is a line that stands for a section: the theme icon Icon, "" for
// none, and its parts.
type Line struct {
	Icon  string
	Parts []LinePart
	// Name is what it is called when that is not its text.
	Name string
}

// LinePart is a piece of a Line. Its text takes the view's class with -fold-
// and Look, and -fold-text for no Look.
type LinePart struct {
	Text, Look string
	// Gives has the part be cut short first where the line has no room for
	// all of it.
	Gives bool
}

// Text is what the line says, its parts a space apart.
func (l Line) Text() string {
	parts := make([]string, len(l.Parts))
	for i, p := range l.Parts {
		parts[i] = p.Text
	}
	return strings.Join(parts, " ")
}

// foldRow is the line that stands for a section and folds and unfolds
// it.
type foldRow struct{ line Line }

func (c foldRow) estimate(m metrics, _ int, _ float64) int { return m.lineH }

func (c foldRow) paint(*render.Canvas, render.Rect, *widget.Theme, *layout) {}

func (c foldRow) selectionText() string { return c.line.Text() }

func (c foldRow) parts() []Part { return nil }

func (c foldRow) same(o rowContent) bool {
	t, ok := o.(foldRow)
	return ok && c.line.Icon == t.line.Icon && c.line.Name == t.line.Name && slices.Equal(c.line.Parts, t.line.Parts)
}

// foldLine is a section's line as it shows: a button with its icon, its parts
// and a chevron after them, which points down while the section is unfolded.
type foldLine struct {
	*widget.Button
	chevron *widget.Symbol
}

func (l *foldLine) setFolded(folded bool) {
	kind, x := widget.SymbolChevronDown, widget.ExpansionExpanded
	if folded {
		kind, x = widget.SymbolChevronRight, widget.ExpansionCollapsed
	}
	l.chevron.SetKind(kind)
	l.SetAccessibleExpansion(x)
}

// foldLineOf is the line of section s.
func (p *page) foldLineOf(line Line, s *Section) *foldLine {
	class := p.class + "-fold"
	inner := widget.NewBox(widget.Row, p.m.markerGap, 0)
	if line.Icon != "" {
		icon := widget.NewThemeIcon(line.Icon, int(math.Round(p.px)))
		icon.AddClass(class + "-icon")
		inner.AppendAligned(icon, false, widget.AlignCenter)
	}
	for _, part := range line.Parts {
		text := widget.NewLabel(widget.TextFace{Font: p.font, Px: p.px}, part.Text, 0)
		text.AddClass(class+"-"+cmp.Or(part.Look, "text"), p.class+"-"+s.kind+"-text")
		if part.Gives {
			text.SetEllipsize(widget.EllipsizeEnd)
		}
		inner.AppendAligned(text, false, widget.AlignCenter)
	}
	l := &foldLine{chevron: widget.NewSymbol(widget.SymbolChevronRight, int(math.Round(p.px*0.85)))}
	l.chevron.AddClass(class + "-chevron")
	inner.AppendAligned(l.chevron, false, widget.AlignCenter)
	l.Button = widget.NewButton(inner, 0, 0)
	l.AddClass(css.Flat, class)
	l.SetAccessibleName(cmp.Or(line.Name, line.Text()))
	l.setFolded(p.folded(s))
	l.OnClick = func() { p.fold(s.name, !p.folded(s)) }
	return l
}

func (c foldRow) layout(p *page, l *layout, r row, x0, cw int) {
	l.fold = p.foldLineOf(c.line, r.section)
	b := l.fold.Button
	p.leaveFocus(b)
	widget.SetParents(p, b)
	l.height = b.Measure(widget.Column, cw).Nat
	w := min(cw, b.Measure(widget.Row, widget.Unknown).Nat)
	l.parts = append(l.parts, part{w: b, at: render.Rect{X: x0, W: w, H: l.height}})
	l.a11y = append(l.a11y, b)
}

// folding is a section on its way to folded or unfolded: of the rows
// under its line, rows show whole and the next one last pixels tall.
type folding struct {
	section    string
	rows, last int
	cancel     anim.Cancel
}

// folds reports whether the section folds.
func (s *Section) folds() bool {
	if len(s.rows) == 0 {
		return false
	}
	_, ok := s.rows[0].content.(foldRow)
	return ok
}

// folded reports whether section s is folded: as the user left it, else as
// it was made.
func (p *page) folded(s *Section) bool {
	if on, ok := p.folds[s.name]; ok {
		return on
	}
	return s.folded
}

// showing is how many of the rows under the line of row r's section show,
// and whether the one after them shows in part.
func (p *page) showing(r row) (rows int, part bool) {
	switch s := r.section; {
	case s == nil || !s.folds():
		return math.MaxInt, false
	case p.folding.cancel != nil && p.folding.section == s.name:
		return p.folding.rows, p.folding.last > 0
	case p.folded(s):
		return 0, false
	}
	return math.MaxInt, false
}

// closed reports whether nothing shows under row r, the line of its
// section.
func (p *page) closed(r row) bool {
	rows, part := p.showing(r)
	return r.section.folds() && rows == 0 && !part
}

// sliding reports whether row r shows in part, on its way in or out.
func (p *page) sliding(r row) bool {
	rows, part := p.showing(r)
	return part && r.nth == rows+1
}

// hidden reports whether row r is folded away.
func (p *page) hidden(r row) bool {
	if r.nth == 0 {
		return false
	}
	rows, _ := p.showing(r)
	return r.nth > rows && !p.sliding(r)
}

// extent is how much of row r shows, which stands natural tall.
func (p *page) extent(r row, natural int) int {
	switch {
	case p.sliding(r):
		return min(natural, p.folding.last)
	case p.hidden(r):
		return 0
	}
	return natural
}

// shownRow is row i, or the line of its section where it is folded away.
func (p *page) shownRow(i int) int {
	if i < len(p.rows()) && p.hidden(p.doc.rows[i]) {
		return i - p.doc.rows[i].nth
	}
	return i
}

// rowAt is the row that stands at y.
func (p *page) rowAt(y int) int { return p.shownRow(p.heights.at(y)) }

// next is the row after row i that shows.
func (p *page) next(i int) int {
	i++
	if rows := p.rows(); i < len(rows) && p.hidden(rows[i]) {
		return i - rows[i].nth + len(rows[i].section.rows)
	}
	return i
}

// fold folds the section named, or unfolds it, and reports whether it
// changed.
func (p *page) fold(name string, on bool) bool {
	from, to := p.doc.sectionRows(name)
	if from == to || !p.doc.rows[from].section.folds() || p.folded(p.doc.rows[from].section) == on {
		return false
	}
	p.finishFold()
	if p.folds == nil {
		p.folds = map[string]bool{}
	}
	if start, end := p.sel.ordered(); on && p.sel.on && end.row > from && start.row < to {
		p.sel = selection{}
		p.selectionChanged()
	}
	if p.width < 0 || !anim.MotionOf(p).Travels() {
		p.folds[name] = on
		p.refold(from, to)
	} else {
		p.slide(name, from, to, on)
	}
	if l := p.layouts[from]; l != nil {
		l.fold.setFolded(on)
	}
	if p.onFold != nil {
		p.onFold(name, on)
	}
	return true
}

// slide moves the rows under a section's line in or out from under it, as
// far as they reach in the view; what lies past it comes and goes at once.
func (p *page) slide(name string, from, to int, on bool) {
	least, view := p.insets[p.doc.rows[from].section.kind].Bottom, p.host.AxisRange(widget.Column).Page
	near, reach := from+1, 0
	for ; near < to && reach < view; near++ {
		if p.layouts[near] == nil {
			p.layoutRow(near)
		}
		reach += p.natural(near)
	}
	p.folds[name] = on
	step := func(shown float64, to int) {
		left := least + int(math.Round(shown*float64(max(reach-least, 0))))
		p.folding.rows = 0
		for i := from + 1; i < near && left >= p.natural(i); i++ {
			left -= p.natural(i)
			p.folding.rows++
		}
		p.folding.last = left
		p.refold(from, to)
	}
	p.folding = folding{section: name, cancel: func() {}}
	shown := 0.0
	if on {
		shown = 1
	}
	step(shown, to)
	p.folding.cancel = anim.Play(p, anim.Animate(foldDuration, func(t float64) {
		if t >= 1 {
			p.finishFold()
			return
		}
		if on {
			t = 1 - t
		}
		step(t, near)
	}))
}

// finishFold lands the section on its way to folded or unfolded.
func (p *page) finishFold() {
	f := p.folding
	if f.cancel == nil {
		return
	}
	p.stopFold()
	if from, to := p.doc.sectionRows(f.section); from < to {
		p.refold(from, to)
	}
}

// stopFold leaves the section moving where it is.
func (p *page) stopFold() {
	if p.folding.cancel != nil {
		p.folding.cancel()
	}
	p.folding = folding{}
}

// natural is how tall row i stands when it shows whole.
func (p *page) natural(i int) int {
	r := p.doc.rows[i]
	if l := p.layouts[i]; l != nil {
		return p.before(r) + l.height + p.after(r)
	}
	return p.estimate(r, p.width)
}

// refold sets the heights of a section's rows from what shows of them,
// what is read staying where it is.
func (p *page) refold(from, to int) {
	if p.width < 0 {
		p.InvalidateLayout()
		return
	}
	for i := from; i < to; i++ {
		p.heights.set(i, p.extent(p.doc.rows[i], p.natural(i)))
	}
	if at := p.shownRow(p.anchor); at != p.anchor {
		p.anchor, p.within = at, 0
	}
	p.hold, p.stoodAtEnd = p.anchored, false
	p.laidTo, p.estW = min(p.laidTo, p.heights.top(from)), -1
	p.measured = p.heights.total()
	b, top := p.Bounds(), p.origin+p.heights.top(from)
	p.InvalidateRect(render.Rect{X: b.X, Y: top, W: b.W, H: max(0, b.Y+max(b.H, p.measured)-top)})
	p.InvalidateLayout()
}
