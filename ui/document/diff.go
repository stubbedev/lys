package document

import (
	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// diffRow is one hunk of a Diff.
type diffRow struct {
	text  *widget.DiffText
	path  string
	piece diff.Piece
}

func (c diffRow) estimate(m metrics, _ int, _ float64) int {
	d := c.text.Diff()
	lines := len(d.Old)
	for _, change := range d.Changes {
		lines += change.New.Len()
	}
	return m.lineH + lines*m.codeLine
}

func (c diffRow) layout(p *page, l *layout, _ row, x0, cw int) {
	d := c.text.Diff()
	v := widget.NewDiffView(widget.TextFace{Font: p.font, Px: p.px}, c.text, widget.DiffConfig{Context: len(d.Old) + len(d.New), Words: p.diffWords})
	v.AddClass(p.class + "-diff")
	if p.codeClass != "" {
		v.AddClass(p.codeClass)
	}
	v.SetScheme(p.scheme)
	p.leaveFocus(v)
	widget.SetParents(p, v)
	l.diff, l.height = v, v.Measure(widget.Column, cw).Nat
	l.parts = append(l.parts, part{w: v, at: render.Rect{X: x0, W: cw, H: l.height}})
	l.a11y = append(l.a11y, v)
}

func (diffRow) paint(*render.Canvas, render.Rect, *widget.Theme, *layout) {}

// selectionText is nothing: the lines select by themselves.
func (diffRow) selectionText() string { return "" }

func (diffRow) parts() []Part { return nil }

func (c diffRow) same(o rowContent) bool {
	t, ok := o.(diffRow)
	return ok && c.path == t.path && c.piece == t.piece
}
