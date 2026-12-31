package widgets

import (
	"github.com/stubbedev/lys/ui/widget"
)

// EmptyState is the empty-state template, its text in face, on lys-ui's StatusPage: the
// icon on its muted tile over the title and the wrapped description,
// centered in whatever page holds it.
func EmptyState(face widget.TextFace, icon, title, description string) *widget.StatusPage {
	page, _ := EmptyStateIcon(face, icon, title, description)
	return page
}

// EmptyStateIcon is EmptyState that also hands back its icon, for
// pages whose glyph follows state.
func EmptyStateIcon(face widget.TextFace, icon, title, description string) (*widget.StatusPage, *widget.Icon) {
	page := widget.NewStatusPage(face.Font, "", title, description)
	page.AddClass("empty-state")
	glyph := widget.NewThemeIcon(icon, int(face.Px*1.7))
	page.SetIcon(glyph)
	return page, glyph
}

// Emptiness is what an EmptyPage says, the zero one nothing, and in Next the step
// to take about it, the zero one none.
type Emptiness[S comparable] struct {
	Icon, Title, Detail string
	Next                S
}

// EmptyPage stands where a list has nothing to show, and says why.
type EmptyPage[S comparable] struct {
	*widget.Box
	face widget.TextFace
	step func(next S) widget.Widget
	says Emptiness[S]
}

// NewEmptyPage is a page that says nothing yet, its text in face: step is what a
// step is taken with.
func NewEmptyPage[S comparable](face widget.TextFace, step func(next S) widget.Widget) *EmptyPage[S] {
	return &EmptyPage[S]{Box: widget.NewBox(widget.Column, 0, 0), face: face, step: step}
}

// Say has the page say what it is told, which costs nothing where it does.
func (p *EmptyPage[S]) Say(says Emptiness[S]) {
	if says == p.says {
		return
	}
	p.says = says
	p.Clear()
	if says == (Emptiness[S]{}) {
		return
	}
	state := EmptyState(p.face, says.Icon, says.Title, says.Detail)
	var none S
	if says.Next != none {
		state.SetChild(p.step(says.Next))
	}
	p.Append(state, true)
}
