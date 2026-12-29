package document

import (
	"path/filepath"
	"slices"

	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// diffRow is a Diff, and source its Patch.
type diffRow struct {
	text   *widget.PatchText
	path   string
	pieces []diff.Piece
	source string
}

func (c diffRow) estimate(m metrics, _ int, _ float64) int {
	return m.codeBar + (1+c.text.Lines())*m.codeLine
}

func (c diffRow) layout(p *page, l *layout, _ row, x0, cw int) {
	config := widget.PatchConfig{Name: filepath.Base(c.path), Path: c.path, Words: p.diffWords}
	if p.codeBar.Run != nil && c.source != "" {
		config.End = []widget.Widget{p.copyButton(c.source)}
	}
	v := widget.NewPatch(widget.TextFace{Font: p.font, Px: p.px}, c.text, config)
	v.AddClass(p.class + "-diff")
	if p.codeClass != "" {
		v.AddClass(p.codeClass)
	}
	v.SetScheme(p.scheme)
	p.leaveFocus(v)
	widget.SetParents(p, v)
	l.patch, l.height = v, v.Measure(widget.Column, cw).Nat
	l.parts = append(l.parts, part{w: v, at: render.Rect{X: x0, W: cw, H: l.height}})
	l.a11y = append(l.a11y, v)
}

func (diffRow) paint(*render.Canvas, render.Rect, *widget.Theme, *layout) {}

// selectionText is nothing: the lines select by themselves.
func (diffRow) selectionText() string { return "" }

func (diffRow) parts() []Part { return nil }

func (c diffRow) same(o rowContent) bool {
	t, ok := o.(diffRow)
	return ok && c.path == t.path && c.source == t.source && slices.Equal(c.pieces, t.pieces)
}
