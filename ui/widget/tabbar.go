package widget

import (
	"image"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget/css"
)

// TabMime is the drag payload of a dragged tab: its page id, which
// any TabBar in the process resolves to move the page.
const TabMime = "application/x-lys-ui-tab"

// TabBar is libadwaita's AdwTabBar: the tabs of a TabView in a row.
// Clicking a tab selects it, its close button or a middle click closes
// it (pinned tabs have none and keep it), and dragging a tab drops it
// at a position in this bar or in another window's, which moves the
// page there. Tabs show an icon (or a spinner while loading), the
// title, an attention mark, and the page's indicator. The unpinned tabs
// share one width, at most tabMaxEm of the text size, packed from the
// start. It styles as `tabbar` with `tab` children.
type TabBar struct {
	composite
	view   *TabView
	face   render.Font
	sizePx float64
	row    *Box
	// strip holds the unpinned tabs after the pinned ones in row.
	strip  *Box
	tabs   []*tabWidget
	cancel func()
}

// tabMaxEm is the widest an unpinned tab gets, in text sizes.
const tabMaxEm = 16

// The tab bar's metrics at scale 1: tabBarGap spaces the tabs and
// tabGap a tab's parts, inside tabPad padding rounded by tabRadius; a
// tab's controls have tabControlPad padding, tabControlRadius rounding,
// and its close cross sits tabCloseStep under the text size. An
// overview spaces its thumbnails thumbGap apart, each snapshotted at
// least thumbSnapW by thumbSnapH and shown at most thumbW wide with
// thumbCardGap between its parts, thumbCardPad around them and
// thumbPad and thumbRadius on its button.
const (
	tabBarGap        = 2
	tabGap           = 6
	tabPad           = 6
	tabRadius        = 6
	tabControlPad    = 2
	tabControlRadius = 4
	tabCloseStep     = 2
	thumbGap         = 12
	thumbSnapW       = 320
	thumbSnapH       = 200
	thumbW           = 200
	thumbCardGap     = 4
	thumbCardPad     = 4
	thumbPad         = 4
	thumbRadius      = 8
)

type tabWidget struct {
	Button
	bar  *TabBar
	page *TabPage
	look tabLook
	// controls are the buttons inside the tab, its indicator and close
	// button, which take their own clicks.
	controls []*Button
}

// Measure asks an unpinned tab's widest width as its natural one, so
// the tabs share the bar up to it whatever their titles.
func (t *tabWidget) Measure(axis Axis, forSize int) Sizes {
	s := t.Button.Measure(axis, forSize)
	if axis == Row && !t.page.pinned {
		s.Nat = max(s.Min, int(t.bar.sizePx*tabMaxEm))
	}
	return s
}

// HitTest resolves to the control under p, else the tab.
func (t *tabWidget) HitTest(p Point) Widget {
	for _, c := range t.controls {
		if hit := c.HitTest(p); hit != nil {
			return hit
		}
	}
	return t.HitLeaf(t, p)
}

type tabLook struct {
	title, tooltip, icon, indicator string
	loading, attention, pinned      bool
}

func lookOf(p *TabPage) tabLook {
	return tabLook{p.title, p.tooltip, p.icon, p.indicator, p.loading, p.attention, p.pinned}
}

// OpenContextMenu implements ContextMenuOpener: the view's TabMenu for
// the tab's page.
func (t *tabWidget) OpenContextMenu(at Point) {
	if menu := t.bar.view.TabMenu; menu != nil {
		OpenContextMenuAt(t, t.bar.face, at, menu(t.page))
	}
}

// DragContent implements DragSource: the page id, offered to move.
func (t *tabWidget) DragContent() *DragContent {
	return &DragContent{
		Content: transfer.Bytes(TabMime, []byte(strconv.FormatUint(t.page.id, 10))),
		Actions: transfer.ActionMove,
	}
}

// NewTabBar returns a bar presenting view's tabs.
func NewTabBar(tf TextFace, view *TabView) *TabBar {
	face, sizePx := tf.Font, tf.Px
	gap := atScale(tabBarGap)
	b := &TabBar{view: view, face: requireFace("widget.NewTabBar", face), sizePx: sizePx, row: NewBox(Row, gap, 0), strip: NewBox(Row, gap, 0)}
	b.strip.SetHomogeneous(true)
	b.initComposite(b, b.row)
	b.SetHExpand(true)
	b.boxed = true
	b.cancel = view.Subscribe(b.rebuild)
	b.rebuild()
	return b
}

func (b *TabBar) elementName() (Widget, string) { return b, "tabbar" }

// View returns the presented TabView.
func (b *TabBar) View() *TabView { return b.view }

// Tabs returns the tab widgets in order (tests, styling).
func (b *TabBar) Tabs() []Widget {
	out := make([]Widget, len(b.tabs))
	for i, t := range b.tabs {
		out[i] = t
	}
	return out
}

func (b *TabBar) rebuild() {
	cached := make(map[*TabPage]*tabWidget, len(b.tabs))
	for _, t := range b.tabs {
		cached[t.page] = t
	}
	next := make([]*tabWidget, 0, len(b.view.pages))
	same := len(b.tabs) == len(b.view.pages)
	for i, p := range b.view.pages {
		t, ok := cached[p]
		if !ok || t.look != lookOf(p) {
			t = b.newTab(p)
			same = false
		} else if same && b.tabs[i] != t {
			same = false
		}
		t.SetState(StateSelected, b.view.selected == p)
		next = append(next, t)
	}
	b.tabs = next
	if same {
		return
	}
	b.row.Clear()
	b.strip.Clear()
	for _, t := range b.tabs {
		if t.page.pinned {
			b.row.Append(t, false)
		} else {
			b.strip.Append(t, false)
		}
	}
	b.row.Append(b.strip, false)
	b.InvalidateLayout()
}

func (b *TabBar) newTab(p *TabPage) *tabWidget {
	var controls []*Button
	th := lengths()
	content := NewBox(Row, th.Px(tabGap), 0)
	switch {
	case p.loading:
		s := NewSpinner(int(b.sizePx))
		s.SetSpinning(true)
		content.AppendAligned(s, false, AlignCenter)
	case p.icon != "":
		content.AppendAligned(NewThemeIcon(p.icon, int(b.sizePx)), false, AlignCenter)
	}
	if !p.pinned {
		title := NewLabel(TextFace{Font: b.face, Px: b.sizePx}, p.title, 0)
		title.SetEllipsize(EllipsizeEnd)
		content.AppendAligned(title, true, AlignCenter)
	}
	if p.attention {
		dot := NewLabel(TextFace{Font: b.face, Px: b.sizePx}, "•", 0)
		dot.AddClass(css.Accent)
		dot.AddClass("needs-attention")
		content.AppendAligned(dot, false, AlignCenter)
	}
	if p.indicator != "" {
		ind := NewButton(NewThemeIcon(p.indicator, int(b.sizePx)), th.Px(tabControlPad), th.Px(tabControlRadius))
		ind.AddClass("tab-indicator")
		ind.OnClick = func() {
			if p.OnIndicator != nil {
				p.OnIndicator()
			}
		}
		content.AppendAligned(ind, false, AlignCenter)
		controls = append(controls, ind)
	}
	if !p.pinned {
		closeBtn := NewButton(NewSymbol(SymbolClose, int(b.sizePx)-th.Px(tabCloseStep)), th.Px(tabControlPad), th.Px(tabControlRadius))
		closeBtn.AddClass("tab-close-button")
		closeBtn.SetTooltip(Tr("Close Tab"))
		closeBtn.OnClick = func() { b.view.ClosePage(p) }
		content.AppendAligned(closeBtn, false, AlignCenter)
		controls = append(controls, closeBtn)
	}
	t := &tabWidget{Button: *NewButton(content, th.Px(tabPad), th.Px(tabRadius)), bar: b, page: p, look: lookOf(p), controls: controls}
	t.SetElement("tab")
	t.OnClick = func() { b.view.Select(p) }
	if !p.pinned {
		t.SetOnPointer(func(e PointerEvent) bool {
			if e.Button != evdev.BTNMiddle {
				return false
			}
			b.view.ClosePage(p)
			return true
		})
	}
	if p.tooltip != "" {
		t.SetTooltip(p.tooltip)
	}
	if p.pinned {
		t.AddClass("pinned")
	}
	return t
}

// DragEnter accepts dragged tabs.
func (b *TabBar) DragEnter(mimes []string, _ Point) string {
	if slices.Contains(mimes, TabMime) {
		return TabMime
	}
	return ""
}

// Drop moves the dropped tab's page to the position under p: a reorder
// within this bar's view, a transfer from another.
func (b *TabBar) Drop(mime string, data []byte, p Point) {
	if mime != TabMime {
		return
	}
	id, err := strconv.ParseUint(string(data), 10, 64)
	if err != nil {
		return
	}
	page := pageDroppedOn(b.view, id)
	if page == nil {
		return
	}
	b.view.TransferPage(page, b.indexAt(p))
}

// DropAction moves.
func (b *TabBar) DropAction(transfer.Action) transfer.Action { return transfer.ActionMove }

func (b *TabBar) indexAt(p Point) int {
	for i, t := range b.tabs {
		r := t.Bounds()
		if p.X < r.X+r.W/2 {
			return i
		}
	}
	return len(b.tabs)
}

// Detach stops following the view; the bar keeps its last tabs.
func (b *TabBar) Detach() { b.cancel() }

// TabOverview is libadwaita's AdwTabOverview: while open it replaces
// its child with a grid of the view's pages as thumbnails; clicking
// one selects it and closes the overview.
type TabOverview struct {
	composite
	view   *TabView
	face   render.Font
	sizePx float64
	child  Widget
	stack  *Stack
	grid   *FlowBox
	open   bool

	// OnOpenChanged runs when the overview opens or closes.
	OnOpenChanged func(open bool)
}

// NewTabOverview returns an overview of view around child (usually the
// window content holding the TabView).
func NewTabOverview(tf TextFace, view *TabView, child Widget) *TabOverview {
	face, sizePx := tf.Font, tf.Px
	o := &TabOverview{view: view, face: requireFace("widget.NewTabOverview", face), sizePx: sizePx, child: child, stack: NewStack(), grid: NewFlowBox(atScale(thumbGap), atScale(thumbGap))}
	o.grid.SetMaxChildrenPerLine(4)
	o.stack.Add("content", child).Add("overview", NewScroll(o.grid))
	o.initComposite(o, o.stack)
	return o
}

func (o *TabOverview) elementName() (Widget, string) { return o, "taboverview" }

// Open reports whether the overview shows.
func (o *TabOverview) Open() bool { return o.open }

// SetOpen opens or closes the overview. Opening snapshots every page
// at the view's current size.
func (o *TabOverview) SetOpen(on bool) {
	if o.open == on {
		return
	}
	o.open = on
	if on {
		o.fillGrid()
		o.stack.Show("overview")
	} else {
		o.stack.Show("content")
	}
	if o.OnOpenChanged != nil {
		o.OnOpenChanged(on)
	}
}

func (o *TabOverview) fillGrid() {
	o.grid.Clear()
	th := lengths()
	size := o.view.Bounds()
	w, h := max(size.W, th.Px(thumbSnapW)), max(size.H, th.Px(thumbSnapH))
	for _, p := range o.view.pages {
		thumb := NewImage(snapshot(p.child, w, h))
		thumb.SetScale(ImageFit)
		card := NewBox(Column, th.Px(thumbCardGap), th.Px(thumbCardPad))
		card.Append(NewClamp(th.Px(thumbW), NewAspectFrame(thumb, float64(w)/float64(h))), false)
		card.Append(NewLabel(TextFace{Font: o.face, Px: o.sizePx}, p.title, 0), false)
		btn := NewButton(card, th.Px(thumbPad), th.Px(thumbRadius))
		btn.SetElement("tabthumbnail")
		btn.SetState(StateSelected, p == o.view.selected)
		btn.OnClick = func() {
			o.view.Select(p)
			o.SetOpen(false)
		}
		o.grid.Append(btn)
	}
}

// snapshot is w painted at width by height, a page laid out in its view
// standing there again after.
func snapshot(w Widget, width, height int) *image.NRGBA {
	stride := render.Stride(width)
	data := make([]byte, stride*height)
	cv := render.New(data, stride, width, height)
	cv.Clear(cv.Rect(), Current().Bg)
	n := nodeOf(w)
	laid, slot := n != nil && n.slotSet, render.Rect{}
	if laid {
		slot = n.slot
	}
	ArrangeOwn(w, render.Rect{W: width, H: height})
	PaintRoot(cv, w)
	if laid {
		ArrangeOwn(w, slot)
	}
	return render.NRGBA(data, stride, width, height)
}
