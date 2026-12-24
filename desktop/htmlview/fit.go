package htmlview

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
	"github.com/stubbedev/lys/lib/third_party/onerender"
)

// ReadableZoom is the least zoom of a view that pans sideways: 14 px text,
// a message's usual size, is then 9.8 px, small print that still reads. A
// newsletter 640 px wide in its margins shows whole down to a view 450 px
// wide, narrower than a reading pane gets.
const ReadableZoom = 0.7

// overflowSlack is how far, in CSS px, content may reach past the
// viewport before the document is fitted to it: rounding, not content.
const overflowSlack = 0.5

// overflown reports whether content that reaches right overflows v.
func (v Viewport) overflown(right float64) bool { return right > v.Width+overflowSlack }

// zoomed is the viewport a document of content wider than v is laid out at:
// as wide as the content, or as v at its least zoom where that is narrower,
// its CSS px drawn smaller so it fills v's device width.
func (v Viewport) zoomed(content float64) Viewport {
	if v.LeastZoom > 0 {
		content = min(content, v.Width/v.LeastZoom)
	}
	v.Width, v.DPR = content, v.DPR*v.Width/content
	return v
}

// layout lays page, the document's at its viewport, out as written; where its content overflows the
// viewport, with its wide pictures fitted to that; and where that overflows
// still, zoomed out. It measures what it laid out.
func (d *Document) layout(ctx context.Context, page *onerender.Page) error {
	doc := d.source.doc
	if err := d.show(ctx, page, d.at); err != nil {
		return err
	}
	e := d.reach()
	if d.at.overflown(e.right) || e.left < -overflowSlack {
		if edits := d.fitted(); len(edits) > 0 {
			var err error
			if doc, _, err = doc.Apply(edits...); err != nil {
				return fmt.Errorf("htmlview: fitting the document's pictures: %w", err)
			}
			if err := d.layOut(ctx, doc, d.at); err != nil {
				return err
			}
			e = d.reach()
		}
	}
	if at := d.zoomedOut(e); at != d.at {
		if err := d.layOut(ctx, doc, at); err != nil {
			return err
		}
	}
	return d.restart()
}

// zoomedOut is the viewport content that reaches e at the document's own is
// laid out at. The content of a page written right to left overflows to the
// left, where no view reaches it: it is zoomed out whole.
func (d *Document) zoomedOut(e extent) Viewport {
	if m, ok := d.page.ScrollMetrics(d.page.Tree().Root()); ok && m.MinScrollLeft < -overflowSlack {
		at := d.at
		at.LeastZoom = 0
		return at.zoomed(e.right - e.left)
	}
	if d.at.overflown(e.right) {
		return d.at.zoomed(e.right)
	}
	return d.at
}

// fitted are the edits that fit each picture too wide for the viewport,
// alone on a line of what holds it, to that line, in its proportions as laid
// out. Every other picture keeps its size, and a table column the width it
// takes from one: a width that follows the column's leaves the column none
// of its own.
func (d *Document) fitted() []onehtml.Edit {
	var edits []onehtml.Edit
	tree := d.page.Tree()
	insets := map[onerender.NodeID]float64{onerender.NoNode: 0}
	for f, holds := range d.content() {
		if holds || f.Kind != onerender.FragBox || tree.Tag(f.Node) != "img" {
			continue
		}
		beside := d.margins(tree.Style(f.Node))
		if d.at.overflown(f.W + beside + d.inset(tree.Parent(f.Node), insets)) {
			edits = append(edits, d.at.fit(d.page.DOMNode(f.Node), f.W, f.H, beside)...)
		}
	}
	return edits
}

// inset is how much of the viewport's width the box of id and those around
// it take from what id holds, known the insets found so far.
func (d *Document) inset(id onerender.NodeID, known map[onerender.NodeID]float64) float64 {
	if in, ok := known[id]; ok {
		return in
	}
	st := d.page.Tree().Style(id)
	in := d.margins(st) + d.inset(d.page.Tree().Parent(id), known)
	for _, side := range sides {
		in += st.BorderWidth[side] + d.edge(st.Padding[side])
	}
	known[id] = in
	return in
}

// sides are the edges that take from a line's width.
var sides = [...]onerender.Edge{onerender.EdgeLeft, onerender.EdgeRight}

func (d *Document) margins(st *onerender.Style) float64 {
	return d.edge(st.Margin[onerender.EdgeLeft]) + d.edge(st.Margin[onerender.EdgeRight])
}

// edge is an edge's length, none for a margin that takes what is left over.
func (d *Document) edge(l onerender.Length) float64 {
	if l.IsAuto() {
		return 0
	}
	return l.Resolve(d.at.Width)
}

// fit are the edits that fit img, a box w by h with margins beside it, to
// the line it stands on. In a column beside others it asks for no more than
// the viewport and is never less than a quarter of it: its own width would
// crowd them out, and none would let them crowd it out.
func (v Viewport) fit(img onehtml.Node, w, h, beside float64) []onehtml.Edit {
	edits := []onehtml.Edit{
		style(img, "box-sizing", "border-box"),
		style(img, "width", fmt.Sprintf("min(100vw, %vpx)", w)),
		style(img, "min-width", fmt.Sprintf("%vpx", v.Width/4)),
		style(img, "max-width", fmt.Sprintf("calc(100%% - %vpx)", beside)),
	}
	if h > 0 {
		edits = append(edits, style(img, "height", "auto"), style(img, "aspect-ratio", fmt.Sprintf("%v / %v", w, h)))
	}
	return edits
}

func style(n onehtml.Node, property, value string) onehtml.Edit {
	return onehtml.SetStyle(n, property, value, true)
}
