package launcher

import (
	"math"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/launchermatch"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/shell/launcherview"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/shell/quicklook"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// panelViews is the panel's widget tree, built once per config and
// handed from one panel to the next.
type panelViews struct {
	*panelFrame
	*launcherview.Chrome
	// p is the panel showing them, nil while none does.
	p   *panel
	cfg *config.Config
	// hl is the query's copy for highlighting, on the UI loop.
	hl      launchermatch.FuzzyQuery
	body    *widget.Box
	list    *searchList
	pane    *previewPane
	chat    *chatDialog
	ql      *quickLook
	people  *people
	font    render.Font
	types   *mime.Database
	scale   float64
	lines   int
	hintBuf []launcherview.FooterHint
	// baseW is the width without the preview pane.
	baseW       int
	withPreview bool
}

func newPanelViews(d Deps, windows *quicklook.Windows, cfg *config.Config, spawn func(func())) *panelViews {
	scale := float64(cfg.Styling.Scale)
	px := launcherview.ScaledPx(cfg)
	v := &panelViews{
		cfg: cfg, font: d.Font, types: d.MIME, scale: scale, lines: max(int(cfg.Launcher.Lines), 1),
		baseW: launcherview.WidthPx(cfg),
	}
	typed := func(text string) {
		if p := v.p; p != nil && p.eng != nil && !p.closing {
			p.querySeq++
			p.eng.SetQuery(text, p.querySeq)
		}
	}
	v.Chrome = launcherview.NewChrome(d.Font, d.Variants, cfg, typed)

	v.list = newSearchList(v, d.Variants)
	v.list.bindAsync(v.SearchIcon, launcherview.SearchIconName)
	v.pane = newPreviewPane(d, px, spawn)
	v.chat = newChatDialog(d, px, spawn, func() *panel { return v.p }, typed)
	v.body = widget.NewBox(widget.Row, 0, 0)
	v.body.Append(v.list, true)
	v.body.Append(v.pane.box, false)

	content := widget.NewBox(widget.Column, 0, 0)
	content.Append(v.Input, false)
	content.Append(v.Buffer, false)
	content.Append(v.Message, false)
	content.Append(v.Sep, false)
	content.Append(v.body, true)
	content.Append(v.chat.box, true)
	content.Append(v.Footer, false)

	v.panelFrame = newPanelFrame(d.Sheet, content, widget.Size{W: v.baseW, H: v.fieldH()}, func() Window {
		if v.p == nil {
			return nil
		}
		return v.p.win
	})
	v.ql = newQuickLook(quicklook.Deps{
		Windows: windows, Invoke: d.Invoke, Spawn: spawn, Font: d.Font, MIME: d.MIME, Fonts: d.Fonts, Scale: func() float64 { return scale },
		ReadText: d.ReadText,
		OpenFile: lookOpener(d.OpenFile, func() {
			if p := v.p; p != nil {
				p.dismiss()
			}
		}),
	})
	v.people = newPeople(d, spawn, scale, v)
	v.large = newLargeType(d.Font)
	v.target = func(render.Rect) (int, int) { return v.targetW(), v.targetH() }
	v.place = func(out render.Rect, w, h int) render.Rect {
		return launcherview.Place(out, w, h, launcherview.Placement{Location: config.LauncherCenter})
	}
	return v
}

// bind hands the views to p, showing nothing yet: what the last panel
// left is cleared, and the size lands on an empty field.
func (v *panelViews) bind(p *panel, spawn, invoke func(func())) {
	v.p = p
	v.chat.close()
	v.showChat(search.Frame{})
	v.list.loader = newIconLoader(p.ctx, spawn, invoke, v.list.iconReady)
	v.list.waiting = v.list.waiting[:0]
	v.list.setRows(nil, -1)
	v.hl.Set("")
	v.setField("")
	v.SetChip("")
	v.SetBuffer(nil)
	v.SetMessage("")
	v.Sep.SetVisible(false)
	v.Notice.SetText("")
	v.Footer.SetVisible(false)
	v.withPreview = false
	v.large.show("")
	v.ql.close()
	v.people.close()
	v.pane.box.SetVisible(false)
	v.pane.show(engine.Preview{}, engine.PreviewContent{}, nil)
	v.motion.reset(v.baseW, v.fieldH())
}

// release ends p's hold on the views once its surface has gone.
func (v *panelViews) release(p *panel) {
	if v.p == p {
		v.p = nil
	}
}

// fieldH is the fixed height above the list.
func (v *panelViews) fieldH() int { return int(math.Round(launcherview.InputRowHeight * v.scale)) }

func (v *panelViews) footerH() int { return int(math.Round(launcherview.FooterHeight * v.scale)) }

// bufferH is the buffer strip's height at the panel's width.
func (v *panelViews) bufferH() int {
	if !v.Buffer.Visible() {
		return 0
	}
	return v.Buffer.Measure(widget.Column, v.baseW).Nat
}

// messageH is the message's height at the panel's width.
func (v *panelViews) messageH() int {
	if !v.Message.Visible() {
		return 0
	}
	return v.Message.Measure(widget.Column, v.baseW).Nat
}

// targetH is the height the panel springs to for what it now shows.
func (v *panelViews) targetH() int {
	if v.chat.box.Visible() {
		h := int(math.Round(chatHeight * v.scale))
		if out := v.root.bounds(); out.H > 0 {
			h = min(h, launcherview.RoomBelow(out))
		}
		return h
	}
	h := v.fieldH() + v.bufferH() + v.messageH()
	listH := v.list.contentH()
	if listH == 0 {
		if v.Notice.Text() != "" {
			return h + v.footerH()
		}
		return h
	}
	if v.withPreview {
		listH = max(listH, v.list.linesH(previewMinRows))
	}
	limit := v.list.linesH(v.lines)
	if v.withPreview {
		limit = max(limit, v.list.linesH(previewMinRows))
	}
	if v.root.bounds().H > 0 {
		limit = min(limit, launcherview.RoomBelow(v.root.bounds())-h-v.footerH())
	}
	return h + 1 + min(listH, max(limit, v.list.linesH(1))) + v.footerH()
}

// targetW is the width it springs to.
func (v *panelViews) targetW() int {
	w := v.baseW
	if v.withPreview || v.chat.box.Visible() {
		w += v.pane.width
	}
	return launcherview.WidthIn(v.root.bounds(), w)
}

// pageRows is how many rows PageUp and PageDown move.
func (v *panelViews) pageRows() int { return max(v.lines-1, 1) }

// retarget sends the panel toward its size for the current content.
func (v *panelViews) retarget(*panel) {
	v.panelFrame.retarget()
}

// typedIn is the field that is typed in: the chat's own, or the search's.
func (v *panelViews) typedIn() widget.Widget {
	if v.chat.box.Visible() {
		return v.chat.field
	}
	return v.Entry
}

func (v *panelViews) fieldText() string {
	if v.chat.box.Visible() {
		return v.chat.field.Text()
	}
	return v.Entry.Text()
}

// showChat shows the chat of f's level in place of the field and the
// list, or them again for a level of rows. The chat under an actions
// panel goes on; one whose level was left is let go of.
func (v *panelViews) showChat(f search.Frame) {
	on := f.Chat != nil
	if on {
		v.chat.open(f.Chat, f.Depth)
		v.chat.field.SetPlaceholder(f.Placeholder)
	} else if v.chat.chat != nil && f.Depth <= v.chat.depth {
		v.chat.close()
	}
	v.chat.box.SetVisible(on)
	v.Input.SetVisible(!on)
	v.body.SetVisible(!on)
}

func (v *panelViews) setField(text string) {
	if v.chat.box.Visible() {
		v.chat.setText(text)
		return
	}
	stop := v.Entry.OnChanged
	v.Entry.OnChanged = nil
	v.Entry.SetText(text)
	v.Entry.OnChanged = stop
}

// setLevel shows what the level says about itself.
func (v *panelViews) setLevel(f search.Frame) {
	v.showChat(f)
	chip := f.Title
	if f.Scope != "" {
		chip = f.Scope
	}
	v.SetChip(chip)
	v.Entry.SetPlaceholder(f.Placeholder)
	v.SetMasked(f.Mask)
	v.SetMessage(f.Message)
	v.Sep.SetVisible(len(f.Rows) > 0)
}

func (v *panelViews) setHasPreview(on bool, p *panel) {
	on = on && p.s.d.Config().Launcher.Search.Previews
	if on == v.withPreview {
		return
	}
	v.withPreview = on
	v.pane.box.SetVisible(on)
}

// setBuffer lists the buffered rows under the field.
func (v *panelViews) setBuffer(p *panel) {
	items := make([]string, len(p.marks))
	for i, m := range p.marks {
		items[i] = m.Title()
	}
	v.SetBuffer(items)
}

// setFooter shows the hints, or a failure said out loud.
func (v *panelViews) setFooter(p *panel) {
	said := p.notice
	if said == "" {
		said = p.confirmed
	}
	v.Notice.SetText(said)
	v.Notice.SetClass("confirmed", p.notice == "")
	shown := len(p.frame.Rows) > 0 || said != "" || p.depth > 0
	v.Footer.SetVisible(shown)
	if !shown {
		return
	}
	v.hintBuf = hintFor(p, v.hintBuf[:0])
	v.ShowHints(v.hintBuf...)
}

// showPreview shows the entry's facts and loaded content; with nothing
// to show it shows what the row says of itself, so the pane is never
// blank while a row is selected.
func (v *panelViews) showPreview(c engine.PreviewContent, err error, entry *search.Entry) {
	var says engine.Preview
	if entry != nil {
		says = entry.Preview
	}
	shown := v.pane.show(says, c, err)
	if v.pane.showLevel(says.Level) || shown || entry == nil {
		return
	}
	v.pane.showSummary(v.list.bindAsync, rowSays{icon: iconSource(entry.Icon, v.types), tint: entry.Tint, glyph: entry.Glyph, title: entry.Title, subtitle: i18n.Detail(entry.Alert, entry.Subtitle)})
}

// searchList is the virtualized result list: a fixed height per row kind,
// so nothing shifts as rows change text, and a pool of row widgets
// rebound in place, so typing costs a few labels' worth of work.
type searchList struct {
	widget.Base
	v        *panelViews
	font     render.Font
	types    *mime.Database
	variants widget.VariantFunc
	rowH     int
	headerH  int
	margin   render.Insets
	iconSize int
	icons    bool
	rows     []search.Row
	selected int
	// offset is the scroll position in pixels; scroll its spring.
	offset float64
	scroll *anim.Spring
	// pool is every row made; bound holds those showing, by row index,
	// so a row keeps its content while it scrolls.
	pool  []*searchRow
	bound map[int]*searchRow
	shown []widget.Widget
	// laid is the rect and the offset, on the device grid, the rows were
	// last laid out at; laidRows whether rows have not changed since.
	laid     render.Rect
	laidOff  int
	laidRows bool
	// shifting is that a scroll carries the pixels of the rows on show.
	shifting bool
	loader   *iconLoader
	// scale is the device scale icons are decoded for, its window's;
	// its Num is 0 until the window exists.
	scale render.DeviceScale
	// waiting are the icons shown once decoded.
	waiting []*launcherview.AsyncIcon
	// mark is the highlight's markup, for the theme's accent.
	mark accentMark
}

// newSearchList is v's list, its rows sized at v's scale.
func newSearchList(v *panelViews, variants widget.VariantFunc) *searchList {
	px := launcherview.ScaledPx(v.cfg)
	rowH := px(launcherview.SearchRowHeight)
	l := &searchList{
		v: v, font: v.font, types: v.types, variants: variants, rowH: rowH, headerH: px(launcherview.HeaderRowHeight), margin: launcherview.RowMargin(px),
		iconSize: px(launcherview.SearchIconSize), icons: v.cfg.Launcher.ShowIcons, selected: -1, bound: map[int]*searchRow{},
	}
	l.SetElement("listview")
	l.AddClass("launcher-search-list")
	l.scroll = anim.NewSpring(l, anim.SpringParams{Response: 160 * time.Millisecond, Damping: 1}, []float64{0}, func(pos []float64) {
		l.offset = pos[0]
		l.follow()
	})
	l.scroll.SetPrecision(0.5)
	l.SetOnScroll(func(e widget.ScrollEvent) bool {
		l.scrollTo(l.scrollTarget() + float64(e.DY*rowH))
		return true
	})
	return l
}

// contentH is every row's height together.
func (l *searchList) contentH() int {
	if len(l.rows) == 0 {
		return 0
	}
	h := 2 * l.edge()
	for i := range l.rows {
		h += l.heightOf(i)
	}
	return h
}

func (l *searchList) edge() int { return l.margin.Left - l.margin.Top }

func (l *searchList) linesH(n int) int { return n*l.rowH + 2*l.edge() }

func (l *searchList) heightOf(i int) int {
	if l.rows[i].Header != "" {
		return l.headerH
	}
	return l.rowH
}

func (l *searchList) topOf(i int) int {
	y := l.edge()
	for k := range i {
		y += l.heightOf(k)
	}
	return y
}

func (l *searchList) scrollTarget() float64 { return l.offset }

func (l *searchList) scrollTo(y float64) {
	limit := float64(max(l.contentH()-l.Bounds().H, 0))
	y = min(max(y, 0), limit)
	if l.v.motion.instant {
		l.scroll.Snap(y)
		return
	}
	l.scroll.SetTarget(y)
}

// setRows swaps the list. The scroll goes back to the top for a new
// list, except when the selected row stays in view; one that reads as the
// last stays where it is.
func (l *searchList) setRows(rows []search.Row, selected int) {
	same := search.SameRows(l.rows, rows)
	l.rows, l.selected = rows, selected
	l.laidRows = false
	if !same {
		l.scroll.Snap(0)
	}
	l.reveal(selected)
	l.rebind()
}

// setSelected flips the two rows the selection left and reached.
func (l *searchList) setSelected(i int) {
	l.selected = i
	for at, row := range l.bound {
		row.SetState(widget.StateSelected, at == i)
	}
	l.reveal(i)
}

// rebind has the rows in view show what they are now: only what differs
// repaints.
func (l *searchList) rebind() { widget.Rearrange(l) }

// reveal scrolls row i into view, a heading above it too.
func (l *searchList) reveal(i int) {
	if i < 0 || i >= len(l.rows) || l.Bounds().H == 0 {
		return
	}
	top := l.topOf(i) - l.edge()
	if i > 0 && l.rows[i-1].Header != "" {
		top -= l.headerH
	}
	bottom := l.topOf(i) + l.rowH + l.edge()
	switch {
	case float64(top) < l.offset:
		l.scrollTo(float64(top))
	case float64(bottom) > l.offset+float64(l.Bounds().H):
		l.scrollTo(float64(bottom - l.Bounds().H))
	}
}

// firstShown is the first row index in view.
func (l *searchList) firstShown() int {
	y := l.edge()
	for i := range l.rows {
		y += l.heightOf(i)
		if float64(y) > l.offset {
			return i
		}
	}
	return 0
}

// Measure is flexible: the body gives it its room.
func (l *searchList) Measure(axis widget.Axis, _ int) widget.Sizes {
	if axis == widget.Column {
		return widget.Sizes{}
	}
	return widget.Sizes{}
}

// Arrange binds and lays the rows in view; the rest cost nothing. A
// scroll over the same rows moves the rows on show with their pixels,
// at an offset on the device grid, and lays out only those coming in.
// The view the pixels move in is the column the rows fill, inside their
// side margins, clear of the panel's border and corners.
func (l *searchList) Arrange(r render.Rect) {
	l.ArrangeSelf(r)
	l.SetScrollView(render.Rect{X: r.X + l.margin.Left, Y: r.Y, W: r.W - l.margin.Left - l.margin.Right, H: r.H})
	if l.laidRows && r == l.laid {
		l.follow()
		l.layoutRows()
		return
	}
	l.laid, l.laidOff, l.laidRows = r, l.gridOffset(), true
	l.layoutRows()
}

// follow moves the rows laid out to the scroll offset: the rows on show
// move with their pixels, and only those coming in are laid out. Rows
// not yet laid out wait for the next layout.
func (l *searchList) follow() {
	if !l.laidRows {
		l.rebind()
		return
	}
	off := l.gridOffset()
	if off == l.laidOff {
		return
	}
	dy := l.laidOff - off
	l.laidOff = off
	l.shifting = true
	l.ScrollShift(0, dy, l.layoutRows)
	l.shifting = false
}

// gridOffset is the scroll offset in whole logical pixels on the device
// grid, the least step that is whole in device pixels too, so a scroll
// can move the pixels on show; the end stays reachable.
func (l *searchList) gridOffset() int {
	off := int(math.Round(l.offset))
	g := widget.DeviceGrid(l)
	end := max(l.contentH()-l.Bounds().H, 0)
	if g == 1 || off >= end {
		return min(off, end)
	}
	return (off + g/2) / g * g
}

// layoutRows binds the rows in view at laidOff, each to the pool row it
// had while it stays in view, and lays them out. A row that comes or goes
// other than by a scroll repaints where it lies.
func (l *searchList) layoutRows() {
	r, off := l.laid, l.laidOff
	first, last := -1, -1
	y := l.edge()
	for i := range l.rows {
		h := l.heightOf(i)
		if y+h > off && y < off+r.H {
			if first < 0 {
				first = i
			}
			last = i + 1
		}
		y += h
	}
	for i, row := range l.bound {
		if i < first || i >= last {
			delete(l.bound, i)
			row.index = -1
			if !l.shifting {
				l.InvalidateRect(row.Bounds())
			}
		}
	}
	l.shown = l.shown[:0]
	y = l.edge()
	number := 0
	for i := range l.rows {
		h := l.heightOf(i)
		if i >= first && i < last {
			if l.rows[i].Header == "" {
				number++
			}
			row := l.rowFor(i)
			comes := row.index != i
			st := rowState{selected: i == l.selected, number: number}
			if p := l.v.p; p != nil {
				st.ballot = p.ballotOf(l.rows[i])
			}
			row.bind(i, l.rows[i], st)
			widget.SetParents(l, row)
			widget.ArrangeOwn(row, l.margin.Shrink(render.Rect{X: r.X, Y: r.Y + y - off, W: r.W, H: h}))
			if comes && !l.shifting {
				row.Invalidate()
			}
			l.shown = append(l.shown, row)
		}
		y += h
	}
}

// rowFor is the pool row bound to row index i, a free one bound now
// when none is.
func (l *searchList) rowFor(i int) *searchRow {
	if row, ok := l.bound[i]; ok {
		return row
	}
	for _, row := range l.pool {
		if row.index < 0 {
			l.bound[i] = row
			return row
		}
	}
	row := newSearchRow(l)
	l.pool = append(l.pool, row)
	l.bound[i] = row
	return row
}

// ArrangeRoot mirrors Arrange for the root path.
func (l *searchList) ArrangeRoot(r render.Rect) { l.Arrange(r) }

// Paint paints the rows in view.
func (l *searchList) Paint(cv *render.Canvas) {
	l.PaintView(cv, func(cv *render.Canvas) {
		for _, w := range l.shown {
			widget.PaintChild(cv, w)
		}
	})
}

// Children are the rows in view.
func (l *searchList) Children() []widget.Widget { return l.shown }

// AppendChildren appends Children onto buf, the buffered tree walks' form.
func (l *searchList) AppendChildren(buf []widget.Widget) []widget.Widget {
	return append(buf, l.Children()...)
}

// HitTest descends into the row under p.
func (l *searchList) HitTest(p widget.Point) widget.Widget {
	b := l.Bounds()
	if p.X < b.X || p.Y < b.Y || p.X >= b.X+b.W || p.Y >= b.Y+b.H {
		return nil
	}
	for _, w := range l.shown {
		if hit := w.HitTest(p); hit != nil {
			return hit
		}
	}
	return l.HitLeaf(l, p)
}

// ScrollBy scrolls by whole rows.
func (l *searchList) ScrollBy(_, dy int) { l.scrollTo(l.offset + float64(dy*l.rowH)) }

// searchRow is one row of the pool, rebound as the list changes.
type searchRow struct {
	*widget.Box
	l      *searchList
	index  int
	ballot *widget.Label
	icon   *launcherview.AsyncIcon
	glyph  *widget.Label
	title  *widget.RichLabel
	// positions and markup are the highlight's memory.
	positions []int
	markup    []byte
	unseen    []string
	alert     *widget.Label
	subtitle  *widget.RichLabel
	hint      *widget.Label
	header    *widget.Label
}

func newSearchRow(l *searchList) *searchRow {
	px := launcherview.FontPx()
	r := &searchRow{Box: launcherview.NewRowBox(), l: l}
	r.ballot = launcherview.NewBallot(l.font, launcherview.BallotMarked)
	r.ballot.SetVisible(false)
	r.AppendAligned(r.ballot, false, widget.AlignCenter)
	r.icon = launcherview.NewAsyncIcon(l.iconSize, "launcher-search-row-icon")
	r.AppendAligned(r.icon.Slot, false, widget.AlignCenter)
	r.glyph = widget.NewLabel(widget.TextFace{Font: l.font, Px: float64(l.iconSize) * launcherview.GlyphFontFactor}, "", 0)
	r.glyph.SetVisible(false)
	r.glyph.SetSizeRequest(l.iconSize, 0)
	r.glyph.SetAlignment(render.AlignCenter)
	r.AppendAligned(r.glyph, false, widget.AlignCenter)
	r.title = widget.NewRichLabel(widget.TextFace{Font: l.font, Px: px}, "", 0)
	r.title.AddClass("launcher-search-row-title")
	r.title.SetVariants(l.variants)
	r.title.SetEllipsize(widget.EllipsizeEnd)
	r.AppendAligned(r.title, false, widget.AlignCenter)
	r.alert = widget.NewLabel(widget.TextFace{Font: l.font, Px: launcherview.SmallPx()}, "", 0)
	r.alert.AddClass(css.Error)
	r.AppendAligned(r.alert, false, widget.AlignCenter)
	r.subtitle = widget.NewRichLabel(widget.TextFace{Font: l.font, Px: launcherview.SmallPx()}, "", 0)
	r.subtitle.SetVariants(l.variants)
	r.subtitle.AddClass("launcher-search-row-subtitle", css.DimLabel)
	r.subtitle.SetEllipsize(widget.EllipsizeEnd)
	r.AppendAligned(r.subtitle, true, widget.AlignCenter)
	r.hint = widget.NewLabel(widget.TextFace{Font: l.font, Px: launcherview.SmallPx()}, "", 0)
	r.hint.AddClass("launcher-search-row-hint", css.DimLabel)
	r.AppendAligned(r.hint, false, widget.AlignCenter)
	r.header = widget.NewLabel(widget.TextFace{Font: l.font, Px: launcherview.SmallPx()}, "", 0)
	r.header.AddClass("launcher-search-header")
	r.AppendAligned(r.header, true, widget.AlignCenter)
	r.SetOnPointer(func(e widget.PointerEvent) bool {
		if p := l.v.p; p != nil && (e.Button == evdev.BTNLeft || e.Button == evdev.BTNRight) {
			p.rowPressed(r.index, e.Button)
		}
		return true
	})
	r.SetOnHoverWithin(func(on bool) {
		if p := l.v.p; p != nil {
			p.rowRested(r, on)
		}
	})
	return r
}

// HitTest makes the row the leaf the pointer lands on.
func (r *searchRow) HitTest(p widget.Point) widget.Widget { return r.HitLeaf(r, p) }

// rowState is how a row shows besides its entry: selected, the ballot
// marking it ("" while it is not marked), and its number from the top
// of the view, for its Ctrl shortcut.
type rowState struct {
	selected bool
	ballot   string
	number   int
}

// bind shows row i. Text that did not change costs a comparison.
func (r *searchRow) bind(i int, row search.Row, st rowState) {
	r.index = i
	r.SetState(widget.StateSelected, st.selected)
	isHeader := row.Header != ""
	r.ballot.SetVisible(st.ballot != "" && !isHeader)
	if st.ballot != "" && st.ballot != r.ballot.Text() {
		r.ballot.SetText(st.ballot)
	}
	r.header.SetVisible(isHeader)
	r.icon.Slot.SetVisible(!isHeader && r.l.icons && row.Entry != nil && row.Entry.Glyph == "")
	r.glyph.SetVisible(!isHeader && r.l.icons && row.Entry != nil && row.Entry.Glyph != "")
	r.title.SetVisible(!isHeader)
	r.alert.SetVisible(!isHeader && row.Entry.Alert != "")
	r.subtitle.SetVisible(!isHeader)
	r.hint.SetVisible(!isHeader)
	if isHeader {
		r.header.SetText(row.Header)
		return
	}
	e := row.Entry
	r.positions = row.AppendHighlights(r.positions[:0], &r.l.v.hl)
	r.mark(r.title, e.Title)
	r.alert.SetText(e.Alert)
	var beside string
	beside, r.unseen = row.Beside(r.unseen[:0], &r.l.v.hl)
	r.positions = row.AppendBeside(r.positions[:0], beside, &r.l.v.hl)
	r.mark(r.subtitle, beside)
	hint := e.Hint
	if hint == "" {
		hint = row.QuickHint()
	}
	if hint == "" && st.number >= 1 && st.number <= 9 {
		hint = numberHints[st.number-1]
	}
	r.hint.SetText(hint)
	if !r.l.icons {
		return
	}
	if e.Glyph != "" {
		r.glyph.SetText(e.Glyph)
		return
	}
	r.icon.SetTint(e.Tint)
	r.l.bindAsync(r.icon, iconSource(e.Icon, r.l.types))
}

// mark has l say text, marked at the row's positions.
func (r *searchRow) mark(l *widget.RichLabel, text string) {
	r.markup = appendHighlightMarkup(r.markup[:0], text, r.positions, r.l.highlightTag())
	if string(r.markup) != l.Markup() {
		l.SetMarkup(string(r.markup))
	}
}

// numberHints are the rows' shortcut labels.
var numberHints = [...]string{"Alt+1", "Alt+2", "Alt+3", "Alt+4", "Alt+5", "Alt+6", "Alt+7", "Alt+8", "Alt+9"}

// iconSource is what names an entry's icon: a theme name or a file, a
// file's type found in types.
func iconSource(icon engine.Icon, types *mime.Database) string {
	if icon == nil {
		return ""
	}
	return icon.Source(types)
}

// highlightTag is the highlight's markup for the theme's accent.
func (l *searchList) highlightTag() string { return l.mark.open() }

// accentMark is the markup a highlight opens with, in the theme's
// accent, built when the accent changes rather than per row.
type accentMark struct {
	tag   string
	color render.Color
}

func (m *accentMark) open() string {
	accent := widget.Current().Accent
	if m.tag == "" || accent != m.color {
		m.color = accent
		m.tag = "<span weight=\"700\" foreground=\"" + widgets.HexColor(accent) + "\">"
	}
	return m.tag
}

// bindAsync makes a show name: at once when its raster is decoded (the
// cache answers without waiting), else blank until the loader has it.
func (l *searchList) bindAsync(a *launcherview.AsyncIcon, name string) {
	if a.Name() == name && (a.Shown() == name || name == "") {
		return
	}
	a.Want(name)
	if name == "" {
		a.Blank()
		return
	}
	if l.scale.Num != 0 && widget.ThemeIconPreloaded(name, a.Size(), l.scale) {
		a.Show(name)
		return
	}
	a.Blank()
	if !slices.Contains(l.waiting, a) {
		l.waiting = append(l.waiting, a)
	}
	if l.scale.Num == 0 {
		return
	}
	l.loader.request(iconRequest{name: name, size: a.Size(), scale: l.scale})
}

// iconReady runs on the UI loop when a decode finished.
func (l *searchList) iconReady(req iconRequest) {
	kept := l.waiting[:0]
	for _, a := range l.waiting {
		switch {
		case a.Name() == req.name && a.Size() == req.size:
			a.Show(req.name)
		case a.Name() != "" && a.Shown() != a.Name():
			kept = append(kept, a)
		}
	}
	l.waiting = kept
}

// setScale follows the window: another device scale is another raster.
func (l *searchList) setScale(scale render.DeviceScale) {
	if scale == l.scale {
		return
	}
	l.scale = scale
	l.waiting = l.waiting[:0]
	for _, row := range l.pool {
		row.icon.Want("")
	}
	l.v.SearchIcon.Want("")
	l.bindAsync(l.v.SearchIcon, launcherview.SearchIconName)
	hero := l.v.pane.summary.icon
	name := hero.Name()
	hero.Want("")
	l.bindAsync(hero, name)
	l.InvalidateLayout()
}
