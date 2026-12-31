package widget

import (
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/ui/anim"
)

// SidebarCollapse is how a Sidebar collapses on a wide window.
type SidebarCollapse uint8

// The collapse modes.
const (
	// SidebarOffcanvas slides the sidebar away entirely.
	SidebarOffcanvas SidebarCollapse = iota
	// SidebarIcon narrows it to a rail of the items' icons.
	SidebarIcon
	// SidebarNone keeps it expanded.
	SidebarNone
)

// The sidebar's metrics at scale 1.
const (
	// sidebarWidth, sidebarRail and sidebarMobile are the docked,
	// the icon-rail and the off-canvas widths.
	sidebarWidth  = 256
	sidebarRail   = 48
	sidebarMobile = 288
	// sidebarNarrow is the width below which the sidebar is
	// off-canvas: a wider interface needs more room before it docks.
	sidebarNarrow = 768
	// sidebarGap spaces the panel's sections and an item's parts, and
	// sidebarRowGap the rows of a group.
	sidebarGap    = 8
	sidebarRowGap = 2
	// sidebarTextPx is an item's text size and sidebarSmallPx a group
	// label's and a badge's.
	sidebarTextPx  = 14
	sidebarSmallPx = 12
	// sidebarChevronPx is a collapsible group's chevron, and
	// sidebarTriggerPx and sidebarTriggerSide the toggle's icon and
	// side.
	sidebarChevronPx   = 12
	sidebarTriggerPx   = 16
	sidebarTriggerSide = 28
	// sidebarSlide is the expand and collapse.
	sidebarSlide = 200 * time.Millisecond
)

// SidebarItem is one entry of a Sidebar group.
type SidebarItem struct {
	Label string
	// ID names the item for SetActive; empty uses its Label.
	ID string
	// Icon leads the row and is what the icon rail shows; nil shows
	// none.
	Icon Widget
	// Badge is a count or a note at the row's end; "" shows none.
	Badge string
	// Active marks the item as the current page.
	Active bool
	// OnActivate runs when the item is picked.
	OnActivate func()
	// OnHighlight hears the item's row become the one a pick is likely
	// to come from: true once the pointer comes over it or the keyboard
	// focus lands on it, false once it has neither. An app readies what
	// the item opens before the pick.
	OnHighlight func(on bool)
	// Items are a submenu, shown under the item as it is toggled open.
	Items []SidebarItem
}

// sidebarRow is an item's row and the parts collapsing hides; parent
// is the submenu holding it, nil at a group's top level.
type sidebarRow struct {
	id     string
	button *Button
	label  *Label
	badge  *Label
	sub    *Box
	parent *Box
	// group is the collapsible group's items box holding the row, nil
	// in a plain group.
	group *Box
	// hovered and focused are what highlight the row.
	hovered, focused bool
}

// highlight follows the pointer (hover) or the keyboard focus (focus)
// onto or off the row, telling on of a change in whether either holds.
func (r *sidebarRow) highlight(hover, on bool, tell func(bool)) {
	was := r.hovered || r.focused
	if hover {
		r.hovered = on
	} else {
		r.focused = on
	}
	if now := r.hovered || r.focused; now != was {
		tell(now)
	}
}

// sidebarEdge is the divider's line over the docked panel's last columns, a
// widget of its own so that the sidebar around it paints nothing itself and
// a resize or a theme change leaves its pixels alone. The Sidebar takes the
// pointer for it.
type sidebarEdge struct {
	node
	held divider
}

// Measure implements Widget.
func (e *sidebarEdge) Measure(axis Axis, _ int) Sizes {
	if axis == Column {
		return FixedSizes(0)
	}
	return FixedSizes(atScale(panedHandleW))
}

// Paint implements Widget. At rest the line is the panel's own border, which
// lies under it.
func (e *sidebarEdge) Paint(cv *render.Canvas) {
	if on := IsEnabled(e); !on || e.held != (divider{}) {
		e.held.paint(cv, &unstyled, e.bounds, on)
	}
}

// HitTest implements Widget: what lies under the line has the rest.
func (e *sidebarEdge) HitTest(Point) Widget { return nil }

func (e *sidebarEdge) ownInk() (Widget, render.Insets, bool) { return e, render.Insets{}, true }

// Sidebar is an application sidebar beside
// content: a header, groups of items with icons, badges and submenus,
// and a footer. On a wide window it docks beside the content and
// Toggle collapses it - off canvas or to an icon rail - with a slide;
// below its narrow width it hides and Toggle opens it as a sheet
// over the content. Picking an item makes it the active one. Bind
// ToggleAction to Ctrl+B with an accelerator; the
// Trigger button toggles it too. It styles as the `sidebar` element:
// the .panel, .group-label labels, button.item rows (:checked while
// active), .badge labels and .sub submenus.
type Sidebar struct {
	composite
	face     render.Font
	collapse SidebarCollapse
	expanded bool
	narrow   bool
	width    float64
	slide    anim.Cancel

	sheet   *Sheet
	sheetIn *Box
	dock    *sizedCell
	panel   *Box
	header  *Box
	groups  *Box
	scroll  *Scroll
	footer  *Box
	rows    []*sidebarRow
	labels  []Widget
	trigger *Button
	bps     breakpoints

	// openWidth is the expanded width (SetWidth); minWidth and maxWidth
	// bound the drag that resizes it, zero when it does not resize.
	openWidth          int
	minWidth, maxWidth int
	resize             dragGesture
	resizeFrom         int
	// edge is the divider along the docked panel that the drag holds.
	edge *sidebarEdge

	// OnWidthChanged fires with the expanded width after a drag
	// resized it, for the app to keep.
	OnWidthChanged func(width int)
}

// NewSidebar returns an expanded sidebar beside content, collapsing off
// canvas.
func NewSidebar(face render.Font, content Widget) *Sidebar {
	th := lengths()
	s := &Sidebar{face: requireFace("widget.NewSidebar", face), expanded: true, width: float64(th.Px(sidebarWidth)), openWidth: th.Px(sidebarWidth)}
	s.header = NewBox(Column, th.Px(sidebarGap), 0)
	s.groups = NewBox(Column, th.Px(sidebarGap), 0)
	s.footer = NewBox(Column, th.Px(sidebarGap), 0)
	s.scroll = NewScroll(s.groups)
	s.scroll.VerticalOnly = true
	s.scroll.FillY = true
	s.panel = NewBox(Column, th.Px(sidebarGap), th.Px(sidebarGap))
	s.panel.AddClass("panel")
	s.panel.Append(s.header, false).Append(s.scroll, true).Append(s.footer, false)
	s.dock = newSizedCell(s.panel, th.Px(sidebarWidth))
	row := NewBox(Row, 0, 0)
	s.edge = &sidebarEdge{}
	row.Append(NewOverlay().Append(s.dock).AppendAligned(s.edge, AlignEnd, AlignFill), false).Append(content, true)
	s.sheetIn = NewBox(Column, 0, 0)
	s.sheet = NewSheet(row, s.sheetIn, SheetLeft)
	s.sheet.SetWidth(th.Px(sidebarMobile))
	s.bps.add(Breakpoint{Max: th.Px(sidebarNarrow) - 1, Apply: func() { s.setNarrow(true) }, Unapply: func() { s.setNarrow(false) }})
	s.initComposite(s, s.sheet)
	s.boxed = true
	s.showEdge()
	return s
}

func (s *Sidebar) elementName() (Widget, string) { return s, "sidebar" }

// SetHeader puts w at the panel's top.
func (s *Sidebar) SetHeader(w Widget) {
	s.header.SetChildren(w)
}

// SetFooter puts w at the panel's bottom.
func (s *Sidebar) SetFooter(w Widget) {
	s.footer.SetChildren(w)
}

// AddGroup appends a group of items under label ("" for none).
func (s *Sidebar) AddGroup(label string, items ...SidebarItem) {
	th := lengths()
	g := NewBox(Column, th.Px(sidebarRowGap), 0)
	if label != "" {
		l := NewLabel(TextFace{Font: s.face, Px: th.PxF(sidebarSmallPx)}, label, 0)
		l.AddClass("group-label")
		g.Append(l, false)
		s.labels = append(s.labels, l)
	}
	for _, it := range items {
		g.Append(s.item(it, nil), false)
	}
	s.groups.Append(g, false)
	s.applyCollapse()
}

// AddCollapsibleGroup appends a group whose label folds its items
// (a collapsible group): clicking the label, or its
// chevron, shows and hides them, open to start with when open. icon
// leads the label; nil shows none.
func (s *Sidebar) AddCollapsibleGroup(label string, icon Widget, open bool, items ...SidebarItem) {
	th := lengths()
	body := NewBox(Column, th.Px(sidebarRowGap), 0)
	first := len(s.rows)
	for _, it := range items {
		body.Append(s.item(it, nil), false)
	}
	for _, r := range s.rows[first:] {
		r.group = body
	}
	body.SetVisible(open)
	chevron := NewSymbol(SymbolChevronRight, th.Px(sidebarChevronPx))
	if open {
		chevron.SetKind(SymbolChevronDown)
	}
	line := NewBox(Row, th.Px(sidebarGap), 0)
	if icon != nil {
		line.AppendAligned(icon, false, AlignCenter)
	}
	line.AppendAligned(NewLabel(TextFace{Font: s.face, Px: th.PxF(sidebarSmallPx)}, label, 0), true, AlignCenter)
	line.AppendAligned(chevron, false, AlignCenter)
	head := NewButton(line, 0, 0)
	head.AddClass("group-label")
	head.SetAccessibleName(label)
	head.OnClick = func() {
		body.SetVisible(!body.Visible())
		if body.Visible() {
			chevron.SetKind(SymbolChevronDown)
		} else {
			chevron.SetKind(SymbolChevronRight)
		}
	}
	g := NewBox(Column, th.Px(sidebarRowGap), 0)
	g.Append(head, false).Append(body, false)
	s.groups.Append(g, false)
	s.labels = append(s.labels, head)
	s.applyCollapse()
}

// item builds an item's row under parent (a submenu, nil at a
// group's top level), its own submenu under it.
func (s *Sidebar) item(it SidebarItem, parent *Box) Widget {
	id := it.ID
	if id == "" {
		id = it.Label
	}
	th := lengths()
	r := &sidebarRow{id: id, label: NewLabel(TextFace{Font: s.face, Px: th.PxF(sidebarTextPx)}, it.Label, 0), parent: parent}
	line := NewBox(Row, th.Px(sidebarGap), 0)
	if it.Icon != nil {
		line.AppendAligned(it.Icon, false, AlignCenter)
	}
	line.AppendAligned(r.label, true, AlignCenter)
	if it.Badge != "" {
		r.badge = NewLabel(TextFace{Font: s.face, Px: th.PxF(sidebarSmallPx)}, it.Badge, 0)
		r.badge.AddClass("badge")
		line.AppendAligned(r.badge, false, AlignCenter)
	}
	r.button = NewButton(line, 0, 0)
	r.button.AddClass("item")
	r.button.SetAccessibleName(it.Label)
	r.button.SetTooltip(it.Label)
	r.button.SetState(StateChecked, it.Active)
	s.rows = append(s.rows, r)
	if len(it.Items) == 0 {
		r.button.OnClick = func() { s.activate(r, it.OnActivate) }
		if tell := it.OnHighlight; tell != nil {
			r.button.SetOnHoverWithin(func(on bool) { r.highlight(true, on, tell) })
			r.button.SetOnFocusChanged(func(on bool) { r.highlight(false, on, tell) })
		}
		return r.button
	}
	r.sub = NewBox(Column, th.Px(sidebarRowGap), 0)
	r.sub.AddClass("sub")
	for _, child := range it.Items {
		r.sub.Append(s.item(child, r.sub), false)
	}
	r.sub.SetVisible(it.Active)
	r.button.OnClick = func() { r.sub.SetVisible(!r.sub.Visible()) }
	col := NewBox(Column, th.Px(sidebarRowGap), 0)
	col.Append(r.button, false).Append(r.sub, false)
	return col
}

// activate makes r the active item and runs its action.
func (s *Sidebar) activate(r *sidebarRow, run func()) {
	for _, o := range s.rows {
		o.button.SetState(StateChecked, o == r)
	}
	if s.narrow {
		s.sheet.SetOpen(false)
	}
	if run != nil {
		run()
	}
}

// SetActive makes the item called id (its ID, else its Label) the
// active one, as a click would without running it, and shows it: its
// submenu and its collapsed group open, and the next layout scrolls it
// into view. The one that is active and shown already stays where it is
// scrolled. It reports whether an item has that id.
func (s *Sidebar) SetActive(id string) bool {
	var found *sidebarRow
	for _, r := range s.rows {
		if r.id == id && found == nil {
			found = r
		}
	}
	if found == nil {
		return false
	}
	folded := found.parent != nil && !ownVisible(found.parent) || found.group != nil && !ownVisible(found.group)
	if found.button.HasState(StateChecked) && !folded {
		return true
	}
	for _, r := range s.rows {
		r.button.SetState(StateChecked, r == found)
	}
	if found.parent != nil {
		found.parent.SetVisible(true)
	}
	if found.group != nil {
		found.group.SetVisible(true)
	}
	s.scroll.RevealLaidOut(found.button)
	return true
}

// SetWidth sets the expanded width, 256px at the theme's scale by
// default.
func (s *Sidebar) SetWidth(px int) {
	s.openWidth = max(atScale(sidebarRail), px)
	if s.expanded && s.slide == nil && s.dock.fixedWidth != s.openWidth {
		s.width = float64(s.openWidth)
		s.dock.fixedWidth = s.openWidth
		s.dock.InvalidateLayout()
	}
}

// Width returns the expanded width.
func (s *Sidebar) Width() int { return s.openWidth }

// SetResizable lets the user drag the docked panel's edge to resize it
// between min and max pixels (OnWidthChanged reports the result); a
// zero max turns it off.
func (s *Sidebar) SetResizable(min, max int) {
	s.minWidth, s.maxWidth = min, max
	s.showEdge()
}

func (s *Sidebar) showEdge() { s.edge.SetVisible(s.resizes()) }

// resizes reports whether the docked, expanded panel's edge is a
// divider the user drags.
func (s *Sidebar) resizes() bool {
	return s.maxWidth != 0 && !s.narrow && s.expanded && ownVisible(s.dock)
}

// edgeLine is the divider's line: the docked panel's last columns.
func (s *Sidebar) edgeLine() render.Rect {
	b, w := s.dock.Bounds(), atScale(panedHandleW)
	return render.Rect{X: b.X + b.W - w, Y: b.Y, W: w, H: b.H}
}

// onHandle reports whether p is in the hit zone of the divider.
func (s *Sidebar) onHandle(p Point) bool {
	return s.resizes() && dividerGrabs(s.edgeLine(), Row, p)
}

// HitTest takes the resize handle itself, and otherwise the panel and
// content as laid out.
func (s *Sidebar) HitTest(p Point) Widget {
	if s.onHandle(p) {
		return s
	}
	return s.composite.HitTest(p)
}

// SetHovered tracks the pointer on the divider: the handle is all of
// the sidebar a hit lands on, the panel and the content taking the
// rest.
func (s *Sidebar) SetHovered(on bool) {
	if s.edge.held.hover(on) {
		s.edge.Invalidate()
	}
}

// SetPressed tracks the press that drags the divider.
func (s *Sidebar) SetPressed(on bool) {
	if s.edge.held.press(on) {
		s.edge.Invalidate()
	}
}

// CursorName is the resize cursor over the handle.
func (s *Sidebar) CursorName() string { return xcursor.ShapeColResize }

// PressAt starts a resize on the handle.
func (s *Sidebar) PressAt(p Point) {
	if s.onHandle(p) {
		s.resize.begin(p)
		s.resizeFrom = s.openWidth
	}
}

// DragMove resizes the panel with the pointer, within the bounds.
func (s *Sidebar) DragMove(p Point) {
	dx, _, ok := s.resize.travel(p)
	if !ok {
		return
	}
	s.SetWidth(min(s.maxWidth, max(s.minWidth, s.resizeFrom+dx)))
}

// PressEnd ends a resize, reporting the new width.
func (s *Sidebar) PressEnd() {
	if s.resize.end() && s.OnWidthChanged != nil {
		s.OnWidthChanged(s.openWidth)
	}
}

// SetCollapse picks how a wide sidebar collapses.
func (s *Sidebar) SetCollapse(c SidebarCollapse) {
	s.collapse = c
	s.SetExpanded(s.expanded || c == SidebarNone)
}

// Expanded reports whether the docked sidebar is expanded.
func (s *Sidebar) Expanded() bool { return s.expanded }

// SetExpanded expands or collapses the docked sidebar with a slide; a
// SidebarNone sidebar stays expanded.
func (s *Sidebar) SetExpanded(on bool) {
	if s.collapse == SidebarNone {
		on = true
	}
	s.expanded = on
	target := float64(s.openWidth)
	switch {
	case on:
	case s.collapse == SidebarIcon:
		target = float64(atScale(sidebarRail))
	default:
		target = 0
	}
	if !on {
		s.applyCollapse()
	}
	if s.slide != nil {
		s.slide()
	}
	from := s.width
	s.slide = anim.Start(s, sidebarSlide, func(t float64) {
		s.width = from + float64((target-from)*easeOut(t))
		s.dock.fixedWidth = int(s.width + 0.5)
		s.dock.SetVisible(s.width > 0 && !s.narrow)
		s.showEdge()
		s.dock.InvalidateLayout()
		if t >= 1 {
			s.slide = nil
			s.applyCollapse()
		}
	})
}

// railed reports the docked sidebar showing only its icons.
func (s *Sidebar) railed() bool { return !s.expanded && s.collapse == SidebarIcon && !s.narrow }

// applyCollapse shows the labels, badges and submenus unless the rail
// shows only icons.
func (s *Sidebar) applyCollapse() {
	full := !s.railed()
	for _, r := range s.rows {
		r.label.SetVisible(full)
		if r.badge != nil {
			r.badge.SetVisible(full)
		}
	}
	for _, l := range s.labels {
		if v, ok := l.(interface{ SetVisible(bool) }); ok {
			v.SetVisible(full)
		}
	}
	s.InvalidateLayout()
}

// Toggle collapses or expands the docked sidebar, or below the narrow
// width opens or closes it over the content.
func (s *Sidebar) Toggle() {
	if s.narrow {
		s.sheet.SetOpen(!s.sheet.Open())
		return
	}
	s.SetExpanded(!s.expanded)
}

// ToggleAction is Toggle as an action, for an accelerator (Ctrl+B,
// say).
func (s *Sidebar) ToggleAction() Activatable { return NewAction("sidebar.toggle", s.Toggle) }

// Trigger returns the button that toggles the sidebar, for the
// content's header.
func (s *Sidebar) Trigger() *Button {
	if s.trigger == nil {
		th := Current()
		s.trigger = NewButton(NewSymbol(SymbolPanelLeft, th.Px(sidebarTriggerPx)), 0, 0)
		s.trigger.AddClass("trigger")
		s.trigger.SetAccessibleName(Tr("Toggle sidebar"))
		s.trigger.SetSizeRequest(th.Px(sidebarTriggerSide), th.Px(sidebarTriggerSide))
		s.trigger.OnClick = s.Toggle
	}
	return s.trigger
}

// setNarrow moves the panel between the dock and the sheet as the
// width crosses the narrow breakpoint.
func (s *Sidebar) setNarrow(narrow bool) {
	s.narrow = narrow
	s.sheetIn.Clear()
	if narrow {
		s.dock.setRoot(NewBox(Column, 0, 0))
		s.sheetIn.Append(s.panel, true)
	} else {
		s.sheet.SetOpen(false)
		s.dock.setRoot(s.panel)
	}
	s.dock.SetVisible(!narrow && s.width > 0)
	s.showEdge()
	s.applyCollapse()
}

// SetNarrowWidth moves the breakpoint below which the sidebar is off
// canvas (768px by default): the sidebar measures its
// own width, so one inside a narrower region of a wide window wants a
// lower one.
func (s *Sidebar) SetNarrowWidth(w int) {
	if s.bps.points[0].Max == w-1 {
		return
	}
	s.bps.points[0].Max = w - 1
	s.bps.seen = false
	s.InvalidateLayout()
}

// Narrow reports the sidebar off canvas below the narrow width.
func (s *Sidebar) Narrow() bool { return s.narrow }

// Arrange evaluates the narrow breakpoint against the width, then lays
// the sidebar out.
func (s *Sidebar) Arrange(r render.Rect) {
	s.bps.evaluate(r.W)
	s.composite.Arrange(r)
}
