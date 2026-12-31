package widget

import (
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/style"
)

// SheetSide is the edge a Sheet slides in from.
type SheetSide uint8

// The sheet sides.
const (
	// SheetRight slides in from the right edge.
	SheetRight SheetSide = iota
	// SheetLeft slides in from the left edge.
	SheetLeft
	// SheetTop slides down from the top edge.
	SheetTop
	// SheetBottom slides up from the bottom edge.
	SheetBottom
)

// The sheet's metrics at scale 1.
const (
	// sheetHandle is a bottom sheet's drag strip at its top edge.
	sheetHandle = 24
	// sheetWidth caps a side sheet's width; it takes at most three
	// quarters of the widget below that.
	sheetWidth = 384
	// sheetPad is the panel's padding, and sheetGap the gap between
	// the panel's parts and between the header and its close button.
	sheetPad = 16
	sheetGap = 16
	// sheetRadius rounds the panel's corners facing the content.
	sheetRadius = 12
	// sheetHeadGap is the gap between the header's title and its
	// description, and sheetTitlePx and sheetTextPx their sizes.
	sheetHeadGap = 6
	sheetTitlePx = 18
	sheetTextPx  = 14
	// sheetGripW, sheetGripH and sheetGripTop are a bottom sheet's
	// grip, and sheetGripRadius its rounding.
	sheetGripW      = 100
	sheetGripH      = 6
	sheetGripTop    = 10
	sheetGripRadius = 3
	// sheetDuration is the slide.
	sheetDuration = 300 * time.Millisecond
)

// Sheet is a panel over content (and adw's BottomSheet as
// NewBottomSheet): SetOpen slides the panel in from its side over a
// dimmed backdrop. A click on the backdrop and Escape close it, and
// while it is open Tab stays inside the panel. A bottom sheet carries a
// grab handle: dragging it down past a third of the sheet dismisses it,
// a shorter drag springs back. Side and top sheets take an optional
// header (SetHeader), footer (SetFooter) and a close button. It styles
// as the `sheet` element; the panel as `.sheet-panel`, its header's
// .title and .description.
type Sheet struct {
	composite
	side  SheetSide
	panel *Box
	body  Widget
	close *Button
	head  *Box
	// headed is what head was made from.
	headed sheetHead
	foot   Widget

	// width is a side sheet's widest; sheetWidth until SetWidth.
	width int

	open     bool
	progress float64
	cancel   anim.Cancel
	drag     dragGesture
	dragDY   int

	// OnClosed fires when a close finished sliding out, whatever
	// caused it.
	OnClosed func()
}

// sheetHead is what a sheet's header says.
type sheetHead struct {
	face               render.Font
	title, description string
}

// NewSheet returns a closed sheet sliding body in from side over
// content.
func NewSheet(content, body Widget, side SheetSide) *Sheet {
	th := lengths()
	s := &Sheet{side: side, body: body, panel: NewBox(Column, th.Px(sheetGap), 0), width: th.Px(sheetWidth)}
	s.panel.AddClass("sheet-panel")
	s.panel.SetPadding(render.UniformInsets(th.Px(sheetPad)))
	s.panel.Append(body, true)
	s.initComposite(s, content)
	s.surfaceRadius = th.Px(sheetRadius)
	return s
}

func (s *Sheet) elementName() (Widget, string) { return s, "sheet" }

// NewBottomSheet returns a closed sheet sliding sheet up from the
// bottom over content, with the grab handle (adw BottomSheet).
func NewBottomSheet(content, sheet Widget) *Sheet { return NewSheet(content, sheet, SheetBottom) }

// SetHeader puts a title and a description above the body, with a
// close button at the panel's corner.
func (s *Sheet) SetHeader(face render.Font, title, description string) {
	face = requireFace("widget.Sheet.SetHeader", face)
	headed := sheetHead{face, title, description}
	if s.head != nil {
		if headed == s.headed {
			return
		}
		s.panel.Remove(s.head)
	}
	s.headed = headed
	th := lengths()
	s.head = NewBox(Column, th.Px(sheetHeadGap), 0)
	align := render.AlignStart
	if s.side == SheetBottom {
		align = render.AlignCenter
	}
	t := NewLabel(TextFace{Font: face, Px: th.PxF(sheetTitlePx)}, title, 0)
	t.AddClass("title")
	t.SetAlignment(align)
	s.head.Append(t, false)
	if description != "" {
		d := NewLabel(TextFace{Font: face, Px: th.PxF(sheetTextPx)}, description, 0)
		d.AddClass("description")
		d.SetWrap(true)
		d.SetAlignment(align)
		s.head.Append(d, false)
	}
	row := NewBox(Row, th.Px(sheetGap), 0)
	row.Append(s.head, true)
	if s.close == nil {
		s.close = NewButton(NewSymbol(SymbolClose, th.Px(16)), 0, 0)
		s.close.AddClass("close")
		s.close.SetAccessibleName(Tr("Close"))
		s.close.OnClick = func() { s.SetOpen(false) }
	}
	row.AppendAligned(s.close, false, AlignStart)
	s.head = row
	s.panel.InsertAt(0, row, false)
	s.InvalidateLayout()
}

// SetFooter puts w (the actions, typically) under the body; nil removes it.
func (s *Sheet) SetFooter(w Widget) {
	if w == s.foot {
		return
	}
	if s.foot != nil {
		s.panel.Remove(s.foot)
	}
	s.foot = w
	if w != nil {
		s.panel.Append(w, false)
	}
	s.InvalidateLayout()
}

// SetWidth sets a side sheet's widest, still at most three quarters of
// the widget.
func (s *Sheet) SetWidth(w int) {
	if w == s.width {
		return
	}
	s.width = w
	s.InvalidateLayout()
}

// Side returns the edge the sheet slides in from.
func (s *Sheet) Side() SheetSide { return s.side }

// Open reports whether the sheet is open (or opening).
func (s *Sheet) Open() bool { return s.open }

// SetOpen slides the sheet in or out.
func (s *Sheet) SetOpen(on bool) {
	if s.open == on {
		return
	}
	s.open = on
	s.dragDY = 0
	if s.cancel != nil {
		s.cancel()
	}
	from, to := s.progress, 0.0
	if on {
		to = 1
	}
	s.InvalidateLayout()
	s.cancel = anim.Start(s, sheetDuration, func(t float64) {
		s.progress = from + float64((to-from)*easeOut(t))
		s.InvalidateLayout()
		if t >= 1 && !on && s.OnClosed != nil {
			s.OnClosed()
		}
	})
}

// showing reports whether the panel is part of the tree: open, or on
// screen still as it slides out.
func (s *Sheet) showing() bool { return s.open || s.progress > 0 }

// sheetRect places the panel for the current progress and drag: a
// side sheet at most its width (three quarters of the widget) wide
// and full height, a top or bottom one its natural height capped at
// nine tenths of the widget (a bottom one's handle included).
func (s *Sheet) sheetRect() render.Rect {
	r := s.bounds
	switch s.side {
	case SheetLeft, SheetRight:
		w := min(s.width, r.W*3/4)
		shown := int(float64(w) * s.progress)
		if s.side == SheetLeft {
			return render.Rect{X: r.X - w + shown, Y: r.Y, W: w, H: r.H}
		}
		return render.Rect{X: r.X + r.W - shown, Y: r.Y, W: w, H: r.H}
	}
	nat := s.panel.Measure(Column, s.panelRect(r).W).Nat
	if s.side == SheetTop {
		h := min(nat, r.H*9/10)
		return render.Rect{X: r.X, Y: r.Y - h + int(float64(h)*s.progress), W: r.W, H: h}
	}
	h := min(nat+atScale(sheetHandle), r.H*9/10)
	y := r.Y + r.H - int(float64(h)*s.progress) + s.dragDY
	return render.Rect{X: r.X, Y: y, W: r.W, H: h}
}

// panelRect is where the panel's content lies in the sheet rect: below
// a bottom sheet's handle, the whole rect otherwise.
func (s *Sheet) panelRect(rect render.Rect) render.Rect {
	if s.side == SheetBottom {
		th := Current()
		rect.Y += th.Px(sheetHandle)
		rect.H -= th.Px(sheetHandle)
		// The content column is a side sheet's width at most,
		// centered across the bottom edge.
		if w := th.Px(sheetWidth) + 2*th.Px(sheetPad); rect.W > w {
			rect.X += (rect.W - w) / 2
			rect.W = w
		}
	}
	return rect
}

// Arrange lays the content over the whole rect and the panel where the
// slide and the drag put it: each animation frame relayouts the sheet.
func (s *Sheet) Arrange(r render.Rect) {
	s.composite.Arrange(r)
	if !s.showing() {
		return
	}
	ArrangeOwn(s.panel, s.panelRect(s.sheetRect()))
	setParents(s, s.panel)
}

// Paint draws the content, then - while showing - the dimmed backdrop,
// the panel's surface (a bottom sheet's with its handle) and the panel.
func (s *Sheet) Paint(cv *render.Canvas) {
	PaintChild(cv, s.root)
	if !s.showing() {
		return
	}
	th := Current()
	cv.FillRect(s.bounds, render.RGBA(0, 0, 0, uint8(128*s.progress)))
	rect := s.sheetRect()
	v := s.style(s)
	paintBoxBehind(cv, v, rect, s.corners(), borderOf(v), pickc(0, v, style.PropBackgroundColor, th.Bg))
	if edge, ok := s.innerEdge(rect); ok {
		cv.FillRect(edge, th.Border)
	}
	if s.side == SheetBottom {
		gw := th.Px(sheetGripW)
		grip := render.Rect{X: rect.X + rect.W/2 - gw/2, Y: rect.Y + th.Px(sheetGripTop), W: gw, H: th.Px(sheetGripH)}
		cv.RoundedRect(grip, th.Px(sheetGripRadius), th.MutedColor())
	}
	PaintChild(cv, s.panel)
}

// corners rounds the edge facing the content of a top or bottom
// sheet; a side sheet is square.
func (s *Sheet) corners() render.Corners {
	switch s.side {
	case SheetBottom:
		return render.Corners{TopLeft: s.surfaceRadius, TopRight: s.surfaceRadius}
	case SheetTop:
		return render.Corners{BottomLeft: s.surfaceRadius, BottomRight: s.surfaceRadius}
	}
	return render.Corners{}
}

// innerEdge is the hairline along a side sheet's edge facing the
// content.
func (s *Sheet) innerEdge(rect render.Rect) (render.Rect, bool) {
	w := atScale(sepThickness)
	switch s.side {
	case SheetRight:
		return render.Rect{X: rect.X, Y: rect.Y, W: w, H: rect.H}, true
	case SheetLeft:
		return render.Rect{X: rect.X + rect.W - w, Y: rect.Y, W: w, H: rect.H}, true
	}
	return render.Rect{}, false
}

// HitTest resolves into the panel while the sheet shows (the backdrop
// and a bottom sheet's handle are the sheet itself), else into the
// content.
func (s *Sheet) HitTest(p Point) Widget {
	if !s.showing() {
		return s.composite.HitTest(p)
	}
	if !s.bounds.Contains(p.X, p.Y) {
		return nil
	}
	if rect := s.panelRect(s.sheetRect()); rect.Contains(p.X, p.Y) {
		if hit := HitChild(s.panel, p); hit != nil {
			return hit
		}
	}
	return s
}

// onHandle reports p on a bottom sheet's handle strip.
func (s *Sheet) onHandle(p Point) bool {
	rect := s.sheetRect()
	return s.side == SheetBottom && rect.Contains(p.X, p.Y) && p.Y < rect.Y+atScale(sheetHandle)
}

// PressAt begins a drag on a bottom sheet's handle strip.
func (s *Sheet) PressAt(p Point) {
	if s.open && s.onHandle(p) {
		s.drag.begin(p)
	}
}

// DragMove follows a downward drag.
func (s *Sheet) DragMove(p Point) {
	if _, dy, ok := s.drag.travel(p); ok {
		s.dragDY = max(dy, 0)
		s.InvalidateLayout()
	}
}

// PressEnd dismisses past a third of the sheet's height, else springs
// back.
func (s *Sheet) PressEnd() {
	if !s.drag.end() {
		return
	}
	if s.dragDY > s.sheetRect().H/3 {
		s.SetOpen(false)
		return
	}
	s.dragDY = 0
	s.InvalidateLayout()
}

// ClickAt closes on a click on the backdrop.
func (s *Sheet) ClickAt(p Point) {
	if s.open && !s.sheetRect().Contains(p.X, p.Y) {
		s.SetOpen(false)
	}
}

// InterceptKey implements KeyInterceptor: Escape anywhere in the open
// sheet closes it.
func (s *Sheet) InterceptKey(_ Widget, a KeyAction, _ Mods) bool {
	if a != KeyDismiss || !s.open {
		return false
	}
	s.SetOpen(false)
	return true
}

// FocusTrap implements FocusTrapper: while open, Tab stays in the
// panel.
func (s *Sheet) FocusTrap() Widget {
	if s.open {
		return s.panel
	}
	return nil
}

// Children is the content and, while showing, the panel: focus
// traversal, damage and the accessibility tree reach the panel's
// widgets.
func (s *Sheet) Children() []Widget {
	if s.showing() {
		return []Widget{s.root, s.panel}
	}
	return []Widget{s.root}
}

// AppendChildren appends what Children holds.
func (s *Sheet) AppendChildren(buf []Widget) []Widget {
	if s.showing() {
		return append(buf, s.root, s.panel)
	}
	return append(buf, s.root)
}

// appendStyleKids is the content and the panel, shown or not
// (styleKids): a hidden panel keeps its cascade, so a restyle reaches
// it before it slides in.
func (s *Sheet) appendStyleKids(buf []Widget) []Widget { return append(buf, s.root, s.panel) }

func (s *Sheet) showsChild(kid Widget) bool { return s.showing() || !sameWidget(s.panel, kid) }

// Content returns the widget the sheet slides over.
func (s *Sheet) Content() Widget { return s.root }

// SetContent changes the widget the sheet slides over.
func (s *Sheet) SetContent(w Widget) {
	if w != s.root {
		s.setRoot(w)
	}
}

// CursorName asks for no shape of its own: only part of it is clickable.
func (*Sheet) CursorName() string { return "" }
