package document

import (
	"math"
	"slices"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// Actions is a quiet line under sections with what can be done about them and
// what else there is to tell. It shows while the pointer is over one of them,
// from the one named From on, or the keyboard is in it; its room it always
// takes.
type Actions struct {
	From    string
	Text    string
	Buttons []Action
}

// Action is a button with an icon that goes by Name, and ID what the function
// of View.OnAction knows it by.
type Action struct{ ID, Icon, Name string }

func (Actions) block() {}

// actionsRow is an Actions.
type actionsRow struct{ of Actions }

func (c actionsRow) estimate(m metrics, _ int, _ float64) int { return m.lineH }

func (c actionsRow) paint(*render.Canvas, render.Rect, *widget.Theme, *layout) {}

func (c actionsRow) selectionText() string { return "" }

func (c actionsRow) parts() []Part { return nil }

func (c actionsRow) same(o rowContent) bool {
	t, ok := o.(actionsRow)
	return ok && c.of.From == t.of.From && c.of.Text == t.of.Text && slices.Equal(c.of.Buttons, t.of.Buttons)
}

// actionsShown is the class of a line of actions while what it is about has the
// pointer.
const actionsShown = "shown"

func (p *page) actionsOf(a Actions, s *Section) *widget.Box {
	line := widget.NewBox(widget.Row, int(math.Round(p.px/4)), 0)
	line.AddClass(p.class + "-actions")
	for _, one := range a.Buttons {
		b := p.iconButton(one.Icon, one.Name, func() {
			if p.onAction != nil {
				p.onAction(s.name, one.ID)
			}
		})
		b.AddClass(p.class + "-action")
		line.AppendAligned(b, false, widget.AlignCenter)
	}
	if a.Text != "" {
		text := widget.NewLabel(widget.TextFace{Font: p.font, Px: math.Round(p.px * barScale)}, a.Text, 0)
		text.AddClass(p.class+"-actions-text", css.Numeric)
		line.AppendAligned(text, false, widget.AlignCenter)
	}
	widget.SetParents(p, line)
	return line
}

func (c actionsRow) layout(p *page, l *layout, r row, x0, cw int) {
	line := p.actionsOf(c.of, r.section)
	l.actions, l.height = line, line.Measure(widget.Column, cw).Nat
	l.parts = append(l.parts, part{w: line, at: render.Rect{X: x0, W: cw, H: l.height}})
	l.a11y = append(l.a11y, line)
}

// hears has the page know which row the pointer is over, whose widgets l has.
func (p *page) hears(i int, l *layout) {
	s := p.doc.rows[i].section
	if p.onAction == nil || s == nil {
		return
	}
	for _, one := range l.parts {
		if w, ok := one.w.(interface{ SetOnHoverWithin(fn func(on bool)) }); ok {
			w.SetOnHoverWithin(func(on bool) {
				if on {
					p.pointAt(s.name)
				}
			})
		}
	}
}

// HoverMove implements widget.HoverMover: the pointer is between the widgets of
// the rows.
func (p *page) HoverMove(pt widget.Point) {
	if p.onAction == nil || len(p.rows()) == 0 {
		return
	}
	if s := p.rows()[min(p.rowAt(pt.Y-p.origin), len(p.rows())-1)].section; s != nil {
		p.pointAt(s.name)
	}
}

// pointAt has the pointer over the section named, "" for none.
func (p *page) pointAt(section string) {
	if p.pointed != section {
		p.pointed = section
		p.showActions()
	}
}

// showActions shows the actions about the section the pointer is over.
func (p *page) showActions() {
	rows := p.rows()
	over := slices.IndexFunc(rows[min(p.shownFrom, len(rows)):min(p.shownTo, len(rows))], func(r row) bool { return r.section != nil && r.section.name == p.pointed })
	for i := p.shownFrom; i < min(p.shownTo, len(rows)); i = p.next(i) {
		l := p.layouts[i]
		if l == nil || l.actions == nil {
			continue
		}
		l.actions.SetClass(actionsShown, over >= 0 && p.isAbout(i, p.shownFrom+over))
	}
}

// isAbout reports whether the actions in row i are about what row over shows.
func (p *page) isAbout(i, over int) bool {
	rows := p.rows()
	of, ok := rows[i].content.(actionsRow)
	if !ok || over > i {
		return false
	}
	for ; over >= 0; over-- {
		if s := rows[over].section; s == nil {
			return false
		} else if s.name == of.of.From {
			return true
		}
		if _, others := rows[over].content.(actionsRow); others && over != i {
			return false
		}
	}
	return false
}
