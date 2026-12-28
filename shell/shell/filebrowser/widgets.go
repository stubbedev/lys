package filebrowser

import (
	"slices"

	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// dropZone is a box that takes files dropped anywhere on it: onDrop
// receives the dropped local paths and how the drop finished; over,
// when set, hears where a file drag moves on the zone, and left that
// it left or dropped. Embedding the box keeps it the parent its
// children's drop walk reaches.
type dropZone struct {
	*widget.Box
	onDrop func(paths []string, how widget.Dropped)
	over   func(p widget.Point)
	left   func()
}

// DragEnter accepts a file drag.
func (z *dropZone) DragEnter(mimes []string, p widget.Point) string {
	if !slices.Contains(mimes, uriListMime) {
		return ""
	}
	z.DragHover(p)
	return uriListMime
}

// DragHover implements widget.DragHoverer.
func (z *dropZone) DragHover(p widget.Point) {
	if z.over != nil {
		z.over(p)
	}
}

// DragLeave implements widget.DragLeaver.
func (z *dropZone) DragLeave() {
	if z.left != nil {
		z.left()
	}
}

// DropAs implements widget.ActionDropper: it hands on the dropped
// paths; a drop naming no local file does nothing.
func (z *dropZone) DropAs(_ string, data []byte, _ widget.Point, how widget.Dropped) {
	if paths := droppedPaths(data); len(paths) > 0 {
		z.onDrop(paths, how)
	}
}

// columnGrip is the column header's resize handle, filling the gap
// before its column:
// onStart hears a press, onDrag the horizontal offset from it, onEnd
// the release.
type columnGrip struct {
	widget.Base
	anchor  widget.Point
	onStart func()
	onDrag  func(dx int)
	onEnd   func()
}

func newColumnGrip() *columnGrip {
	g := &columnGrip{}
	g.SetCursorName(xcursor.ShapeColResize)
	return g
}

func (g *columnGrip) Measure(widget.Axis, int) widget.Sizes { return widget.Sizes{} }

// Paint draws the line between the two headers the grip lies between, in
// its CSS color.
func (g *columnGrip) Paint(cv *render.Canvas) {
	b := g.Bounds()
	cv.FillRect(render.Rect{X: b.X + b.W/2, Y: b.Y + b.H/4, W: 1, H: b.H - b.H/2}, widget.CascadeColor(g))
}

func (g *columnGrip) HitTest(p widget.Point) widget.Widget { return g.HitLeaf(g, p) }

// PressAt anchors the drag where the press landed.
func (g *columnGrip) PressAt(p widget.Point) {
	g.anchor = p
	g.onStart()
}

// DragMove reports the offset from the press.
func (g *columnGrip) DragMove(p widget.Point) { g.onDrag(p.X - g.anchor.X) }

// PressEnd ends the drag.
func (g *columnGrip) PressEnd() { g.onEnd() }

// hideOrder is the order the size (0), modified (1) and kind (2)
// columns give way in when the name column would fall under nameMinW:
// the kind the icon already tells first, then the size, the
// modification time a picker sorts by last.
var hideOrder = [...]int{2, 0, 1}

// shownColumns is which of the fixed columns fit beside a name column
// of at least nameMinW in a row w wide, with spacing before each shown
// column.
func shownColumns(w, spacing int, widths [3]int) [3]bool {
	shown := [3]bool{true, true, true}
	used := 0
	for _, cw := range widths {
		used += spacing + cw
	}
	for _, i := range hideOrder {
		if w-used >= nameMinW {
			break
		}
		shown[i] = false
		used -= spacing + widths[i]
	}
	return shown
}

// columnRow is a row of the list view, or the column header over the
// rows, one widget painting its own CSS box: the lead (the name, after
// the row's icon) takes the width the fixed columns leave, each column
// sits spacing after the one before it, and when the lead would fall
// under nameMinW the columns give way in hideOrder. The header and the
// rows share it, so a header sits over its values by construction.
// gaps, the header's column grips, fill the spacing before their
// column; a row has none. icon, nil in the header, is an iconPx square
// before the lead, centred on the row's height and counted in the
// lead's width; pad insets the contents on both sides.
type columnRow struct {
	widget.Base
	rowCells
	widths [3]int
	shape  rowShape
	kids   []widget.Widget
}

// rowCells are a columnRow's cells: the icon (nil for none), the lead,
// the three columns and the gaps before them (nil for none).
type rowCells struct {
	icon widget.Widget
	lead widget.Widget
	cols [3]widget.Widget
	gaps [3]widget.Widget
}

// rowShape is a columnRow's fixed geometry: its inset on both sides,
// the gap between its columns, how far its lead and columns reach into the
// gaps around them, and its icon's size and the gap after it.
type rowShape struct {
	pad, spacing    int
	overhang        int
	iconPx, iconGap int
}

func newColumnRow(class string, shape rowShape, cells rowCells, widths [3]int) *columnRow {
	r := &columnRow{rowCells: cells, widths: widths, shape: shape, kids: make([]widget.Widget, 0, 2+2*len(cells.cols))}
	r.AddClass(class)
	r.relink()
	return r
}

// relink rebuilds the children from the cells, the gaps over the columns
// reaching into them.
func (r *columnRow) relink() {
	r.kids = r.kids[:0]
	if r.icon != nil {
		r.kids = append(r.kids, r.icon)
	}
	r.kids = append(append(r.kids, r.lead), r.cols[:]...)
	for _, gap := range r.gaps {
		if gap != nil {
			r.kids = append(r.kids, gap)
		}
	}
	widget.SetParents(r, r.kids...)
}

// setIcon shows icon in the icon's place.
func (r *columnRow) setIcon(icon widget.Widget) {
	r.icon = icon
	r.relink()
	r.InvalidateLayout()
}

// content is the box the cells lie in when the row lies in rect: inside
// its CSS border and its pad.
func (r *columnRow) content(rect render.Rect) render.Rect {
	b := widget.CascadeBorder(r)
	b.Left += r.shape.pad
	b.Right += r.shape.pad
	return b.Shrink(rect)
}

// leadX is how far the lead starts after the content's left edge.
func (r *columnRow) leadX() int {
	if r.icon == nil {
		return 0
	}
	return r.shape.iconPx + r.shape.iconGap
}

// room is the widest column i can grow to while the name keeps
// nameMinW beside the other columns shown.
func (r *columnRow) room(i int) int {
	w := r.content(r.Bounds()).W
	shown := shownColumns(w, r.shape.spacing, r.widths)
	w -= nameMinW + r.shape.spacing
	for j, cw := range r.widths {
		if j != i && shown[j] {
			w -= r.shape.spacing + cw
		}
	}
	return w
}

// setWidths re-lays the columns at new widths.
func (r *columnRow) setWidths(widths [3]int) {
	if widths != r.widths {
		r.widths = widths
		r.InvalidateLayout()
	}
}

// Measure asks for the name column's floor: the columns give way below
// their widths instead of widening the view. Its height is the tallest
// cell's at the width the cell gets.
func (r *columnRow) Measure(axis widget.Axis, forSize int) widget.Sizes {
	widget.SetParents(r, r.kids...)
	b := widget.CascadeBorder(r)
	if axis == widget.Row {
		return widget.FixedSizes(b.Left + b.Right + 2*r.shape.pad + nameMinW)
	}
	lead := forSize
	var shown [3]bool
	if forSize != widget.Unknown {
		lead = r.content(render.Rect{W: forSize}).W
		shown = shownColumns(lead, r.shape.spacing, r.widths)
		lead -= r.leadX()
	}
	h := 0
	if r.icon != nil {
		h = r.shape.iconPx
	}
	for i, col := range r.cols {
		if !shown[i] {
			continue
		}
		lead -= r.shape.spacing + r.widths[i]
		h = max(h, col.Measure(widget.Column, r.widths[i]).Nat)
		if r.gaps[i] != nil {
			h = max(h, r.gaps[i].Measure(widget.Column, r.shape.spacing).Nat)
		}
	}
	return widget.FixedSizes(b.Top + b.Bottom + max(h, r.lead.Measure(widget.Column, lead).Nat))
}

func (r *columnRow) Arrange(rect render.Rect) {
	r.ArrangeSelf(rect)
	widget.SetParents(r, r.kids...)
	in := r.content(rect)
	x := in.X
	if r.icon != nil {
		px := r.shape.iconPx
		widget.ArrangeOwn(r.icon, render.Rect{X: x, Y: in.Y + (in.H-px)/2, W: px, H: px})
		x += r.leadX()
	}
	shown := shownColumns(in.W, r.shape.spacing, r.widths)
	right := in.X + in.W
	for i := len(r.cols) - 1; i >= 0; i-- {
		setShown(r.cols[i], shown[i])
		setShown(r.gaps[i], shown[i])
		if !shown[i] {
			continue
		}
		right -= r.widths[i]
		widget.ArrangeOwn(r.cols[i], render.Rect{X: right - r.shape.overhang, Y: in.Y, W: r.widths[i] + 2*r.shape.overhang, H: in.H})
		right -= r.shape.spacing
		if r.gaps[i] != nil {
			widget.ArrangeOwn(r.gaps[i], render.Rect{X: right, Y: in.Y, W: r.shape.spacing, H: in.H})
		}
	}
	lead := render.Rect{X: x - r.shape.overhang, Y: in.Y, W: right - x + 2*r.shape.overhang, H: in.H}
	if a, ok := r.lead.(interface{ VAlign() widget.Align }); ok && a.VAlign() == widget.AlignCenter {
		h := min(r.lead.Measure(widget.Column, lead.W).Nat, in.H)
		lead.Y, lead.H = in.Y+(in.H-h)/2, h
	}
	widget.ArrangeOwn(r.lead, lead)
}

// setShown shows or hides a column's widget, nil for a missing gap.
func setShown(w widget.Widget, on bool) {
	if v, ok := w.(interface{ SetVisible(bool) }); ok {
		v.SetVisible(on)
	}
}

func (r *columnRow) Paint(cv *render.Canvas) {
	widget.PaintBoxLayers(cv, r)
	for _, k := range r.kids {
		widget.PaintChild(cv, k)
	}
}

func (r *columnRow) HitTest(p widget.Point) widget.Widget {
	for _, k := range slices.Backward(r.kids) {
		if hit := widget.HitChild(k, p); hit != nil {
			return hit
		}
	}
	return nil
}

// DragsAt implements widget.DragHandler: a row is dragged by its icon and
// its name, and swept over anywhere else.
func (r *columnRow) DragsAt(p widget.Point) bool {
	icon, ok := r.icon.(widget.Boundser)
	return ok && icon.Bounds().Contains(p.X, p.Y) || textAt(r.lead, render.AlignStart, p)
}

// textAt reports whether p is on the text of the label w, aligned as align.
func textAt(w widget.Widget, align render.Alignment, p widget.Point) bool {
	l, ok := w.(*widget.Label)
	if !ok {
		return false
	}
	return alignedIn(l.Bounds(), l.Measure(widget.Row, widget.Unknown).Nat, align).Contains(p.X, p.Y)
}

// alignedIn is the part w wide of b that what align puts in it takes.
func alignedIn(b render.Rect, w int, align render.Alignment) render.Rect {
	w = min(w, b.W)
	if align == render.AlignCenter {
		b.X += (b.W - w) / 2
	}
	b.W = w
	return b
}

// gridItem is a cell of the grid, dragged as a row is.
type gridItem struct {
	*widget.Box
	iconPx int
	// name is nil while the item is renamed.
	name *widget.Label
}

// DragsAt implements widget.DragHandler.
func (g *gridItem) DragsAt(p widget.Point) bool {
	icon, ok := g.Children()[0].(widget.Boundser)
	return ok && alignedIn(icon.Bounds(), g.iconPx, render.AlignCenter).Contains(p.X, p.Y) ||
		g.name != nil && textAt(g.name, render.AlignCenter, p)
}

// Children exposes the cells to the tree walks and the cascade.
func (r *columnRow) Children() []widget.Widget { return r.kids }

// AppendChildren appends Children onto buf, the buffered tree walks' form.
func (r *columnRow) AppendChildren(buf []widget.Widget) []widget.Widget {
	return append(buf, r.Children()...)
}

// crumbTrail lays the breadcrumbs out in a row, spacing apart, a
// separator before each but the first: the crumbs that do not fit give
// way from the start, so the folder shown stays in view; when it alone
// does not fit it takes what width there is, and below its least none
// shows.
type crumbTrail struct {
	widget.Base
	spacing int
	crumbs  []widget.Widget
	seps    []widget.Widget
	kids    []widget.Widget
}

func newCrumbTrail(spacing int) *crumbTrail { return &crumbTrail{spacing: spacing} }

// set replaces the trail: crumbs in order, and seps, one fewer, between
// them.
func (t *crumbTrail) set(crumbs, seps []widget.Widget) {
	if len(seps) != max(len(crumbs)-1, 0) {
		panic("filebrowser: a crumb trail needs one separator between each two crumbs")
	}
	t.crumbs, t.seps = crumbs, seps
	t.kids = t.kids[:0]
	for i, c := range crumbs {
		if i > 0 {
			t.kids = append(t.kids, seps[i-1])
		}
		t.kids = append(t.kids, c)
	}
	widget.SetParents(t, t.kids...)
	t.InvalidateLayout()
}

// nat is crumb i's natural width.
func (t *crumbTrail) nat(i int) int { return t.crumbs[i].Measure(widget.Row, widget.Unknown).Nat }

// gap is the width the separator before crumb i takes, spacing on
// either side.
func (t *crumbTrail) gap(i int) int {
	return 2*t.spacing + t.seps[i-1].Measure(widget.Row, widget.Unknown).Nat
}

// first is the first crumb shown in w: as many trailing ones as fit,
// the last always.
func (t *crumbTrail) first(w int) int {
	i := len(t.crumbs) - 1
	if i <= 0 {
		return 0
	}
	used := t.nat(i)
	for ; i > 0; i-- {
		next := used + t.gap(i) + t.nat(i-1)
		if next > w {
			break
		}
		used = next
	}
	return i
}

// Measure asks for no width of its own, the crumbs giving way, and
// for all of them at their natural widths; its height is the
// tallest's.
func (t *crumbTrail) Measure(axis widget.Axis, _ int) widget.Sizes {
	widget.SetParents(t, t.kids...)
	if axis == widget.Row {
		w := 0
		for i := range t.crumbs {
			w += t.nat(i)
			if i > 0 {
				w += t.gap(i)
			}
		}
		return widget.Sizes{Nat: w}
	}
	h := 0
	for _, k := range t.kids {
		h = max(h, k.Measure(axis, widget.Unknown).Nat)
	}
	return widget.FixedSizes(h)
}

func (t *crumbTrail) Arrange(rect render.Rect) {
	t.ArrangeSelf(rect)
	widget.SetParents(t, t.kids...)
	first := t.first(rect.W)
	if n := len(t.crumbs); n > 0 && t.crumbs[n-1].Measure(widget.Row, widget.Unknown).Min > rect.W {
		first = n
	}
	x, right := rect.X, rect.X+rect.W
	for i, c := range t.crumbs {
		shown := i >= first
		setShown(c, shown)
		if i > 0 {
			setShown(t.seps[i-1], shown && i > first)
		}
		if !shown {
			continue
		}
		if i > first {
			sep := t.seps[i-1]
			sw := t.gap(i) - 2*t.spacing
			t.center(sep, x+t.spacing, sw, rect)
			x += sw + 2*t.spacing
		}
		cw := max(min(t.nat(i), right-x), 0)
		t.center(c, x, cw, rect)
		x += cw
	}
}

// center lays k out w wide at x, at its height, centred in rect.
func (t *crumbTrail) center(k widget.Widget, x, w int, rect render.Rect) {
	h := min(k.Measure(widget.Column, w).Nat, rect.H)
	widget.ArrangeOwn(k, render.Rect{X: x, Y: rect.Y + (rect.H-h)/2, W: w, H: h})
}

func (t *crumbTrail) Paint(cv *render.Canvas) {
	for _, k := range t.kids {
		widget.PaintChild(cv, k)
	}
}

func (t *crumbTrail) HitTest(p widget.Point) widget.Widget {
	for _, k := range t.kids {
		if hit := widget.HitChild(k, p); hit != nil {
			return hit
		}
	}
	return nil
}

// Children exposes the crumbs and separators to the tree walks and the
// cascade.
func (t *crumbTrail) Children() []widget.Widget { return t.kids }

// AppendChildren appends Children onto buf, the buffered tree walks' form.
func (t *crumbTrail) AppendChildren(buf []widget.Widget) []widget.Widget {
	return append(buf, t.Children()...)
}

// emptyState is what the file views show over a listing with no rows:
// a large, dim icon over a line saying why, Nautilus's status page.
type emptyState struct {
	*widget.Box
	icon  *widget.Box
	label *widget.Label
}

// newEmptyState is the empty state, hidden.
func (c *Browser) newEmptyState() *emptyState {
	th := widget.Current()
	e := &emptyState{Box: widget.NewBox(widget.Column, th.Spacing, 0), icon: widget.NewBox(widget.Row, 0, 0)}
	e.AddClass("file-chooser-empty")
	e.icon.AddClass("file-chooser-empty-icon", css.DimLabel)
	e.label = c.Label("", "file-chooser-empty-label", css.DimLabel)
	e.label.SetAlignment(render.AlignCenter)
	e.Append(widgets.Center(e.icon), false)
	e.Append(e.label, false)
	e.SetVisible(false)
	return e
}

// show says text under icon, under no icon for "".
func (e *emptyState) show(icon, text string) {
	e.icon.Clear()
	if icon != "" {
		e.icon.Append(widget.NewThemeIcon(icon, emptyIconPx), false)
	}
	e.icon.SetVisible(icon != "")
	e.label.SetText(text)
}

// Text is the line the empty state shows.
func (e *emptyState) Text() string { return e.label.Text() }

// eachButton calls fn on every button at or under w.
func eachButton(w widget.Widget, fn func(*widget.Button)) {
	if b, ok := w.(*widget.Button); ok {
		fn(b)
		return
	}
	if c, ok := w.(interface{ Children() []widget.Widget }); ok {
		for _, k := range c.Children() {
			eachButton(k, fn)
		}
	}
}
