package widget

import (
	"slices"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/ui/widget/css"
)

// ItemVariant picks an Item's look.
type ItemVariant uint8

// The item variants.
const (
	// ItemDefault is a plain row.
	ItemDefault ItemVariant = iota
	// ItemOutline draws a border around it.
	ItemOutline
	// ItemMuted gives it the muted fill.
	ItemMuted
)

// itemClasses are the variants' classes on the item element.
var itemClasses = [...]string{ItemDefault: "", ItemOutline: css.Outline, ItemMuted: css.Muted}

// Item is a content row: media - an icon on a muted
// tile, an avatar - then a title over a description (wrapped pretty, no
// lone word ending either), then actions and
// the row's control, for lists and cards. Its text and media update in
// place, so a live list reconciles rows instead of rebuilding them, and
// SetOnActivate makes the whole row a control (click, Enter, Space).
// The controls of the items in one ItemGroup share a column
// (ItemControlColumn), so a card's fields start and end at one x, and
// their readings (ItemValue) share a width, so the tracks before them
// end at one x. Trailing actions sit outside the column: every column
// of a group leaves room for the widest of them, so a column control
// lines up whether or not its item has one. It
// styles as the `item` element with the variant's class (.outline,
// .muted), .small for the small size, .activatable while it activates,
// its .media tile, .title and .description.
type Item struct {
	composite
	stack   *Box
	line    *itemLine
	details *Box
	media   *Box
	// led is what media frames, as frame says.
	led     Widget
	frame   MediaFrame
	title   *Label
	desc    *Label
	actions *Box
	// titleLine holds the title with its suffixes, once one is added.
	titleLine *Box
	// leading counts the actions ahead of the control; the trailing
	// ones follow it.
	leading int
	// control is the placed control as the tree holds it: the control
	// itself, or the column slot holding it.
	control Widget
	// given is the control as SetControl took it.
	given  Widget
	fit    ItemControlFit
	column *itemSlot
	// trailing hold the actions after the control.
	trailing []*itemSlot
	// values are the readings inside the control.
	values []*ItemValue
	// titleLines and descLines cap the labels' rows, 0 for no cap.
	titleLines, descLines int
	group                 *ItemGroup
	variant               ItemVariant
	activate              func()
}

// ItemControlFit is how an Item's control takes its place in the row.
type ItemControlFit uint8

// The control fits.
const (
	// ItemControlNatural keeps the control its natural width at the
	// row's end: a switch, a button.
	ItemControlNatural ItemControlFit = iota
	// ItemControlColumn stretches the control over the column every
	// item of its ItemGroup shares, at least ItemColumnWidth wide: the
	// group's dropdowns, spins and entries start and end at one x
	// whatever they hold.
	ItemControlColumn
	// ItemControlWide gives the control a line of its own under the
	// text, the row's full width: a list, a picker too wide for the
	// column.
	ItemControlWide
)

// ItemColumnWidth is the narrowest control column at the theme's
// interface scale, an entry's text width: a lone or empty dropdown
// keeps it.
func ItemColumnWidth() int { return GTKTextWidth() }

// itemGap is the gap between an item's line and its wide control at
// scale 1.
const itemGap = 8

// itemLineGap is the gap between an item's media, text and actions,
// itemTextGap the one between its title, description and details,
// itemActionGap the one between its actions, itemTextPx its text size
// and itemMediaTile a tile-framed media's side, at scale 1.
const (
	itemLineGap   = 16
	itemTextGap   = 4
	itemActionGap = 8
	itemTextPx    = 14
	itemMediaTile = 32
)

// buttonGroupNestGap is the gap that sets nested button groups apart at
// scale 1.
const buttonGroupNestGap = 8

// itemLine lays out an item's line: the media, the title over the
// description and the details, then the actions. The media and the
// actions stand centred on the head, the title and the description as
// they wrap beside the actions, and the text centres on them when they
// are the taller. The description runs around the actions: its rows
// beside them break short of them, and the rows below them, and the
// details once they start below them, take the line's width from the
// text's start, under the actions column. Actions that do not fit
// beside the text's minimum, even at their own, wrap under the text,
// from its start, so the title is never cut beside them; actions that
// would cost the description more than a row beside them stand under
// it at the line's end, so it is never squeezed into a narrow column.
type itemLine struct {
	node
	last arrangement
	it   *Item
	// laid is the last layout and laidW the width it was laid out for
	// (laidOK once there is one), so a measure and the arrange after
	// it, or a move, lay the parts out once: laying them out sets the
	// description's flow both ways.
	laid   itemLineBoxes
	laidW  int
	laidOK bool
}

// layout is lay at width w, reused while neither w nor a part's layout
// changed since: a restyle that moves a part's layout drops it through
// relayout, so one that moves only colours keeps it, and the
// description's measures with it.
func (l *itemLine) layout(w int) itemLineBoxes {
	if !l.relayout && l.laidOK && l.laidW == w {
		return l.laid
	}
	l.laid, l.laidW, l.laidOK, l.relayout = l.lay(w), w, true, false
	return l.laid
}

// itemLineBoxes are the parts' rects in an itemLine of some width, from
// its top left, the description's flow, and the line's height.
type itemLineBoxes struct {
	media, title, desc, details, actions render.Rect
	flow                                 labelFlow
	h                                    int
}

// titleWidget is the title, or the title's line once it has suffixes.
func (it *Item) titleWidget() Widget {
	if it.titleLine != nil {
		return it.titleLine
	}
	return it.title
}

// shownWidth is w's natural width when it is shown and takes any, else 0.
func (l *itemLine) shownWidth(w Widget) int {
	if w == nil || !ownVisible(w) {
		return 0
	}
	return measureChild(l, w, Row, Unknown).Nat
}

// lay computes the parts' boxes at width w.
func (l *itemLine) lay(w int) itemLineBoxes {
	it := l.it
	var b itemLineBoxes
	var media Widget
	if it.media != nil {
		media = it.media
	}
	x, end := 0, w
	mediaH := 0
	if mw := l.shownWidth(media); mw > 0 {
		mediaH = measureChild(l, media, Column, mw).Nat
		b.media = render.Rect{W: mw, H: mediaH}
		x = mw + atScale(itemLineGap)
	}
	aw, place := l.actionsWidth(w-x, mediaH)
	under := place != actionsBeside
	actH := 0
	if aw > 0 {
		actH = measureChild(l, it.actions, Column, aw).Nat
	}
	besideH := 0
	if aw > 0 && !under {
		b.actions = render.Rect{X: w - aw, W: aw, H: actH}
		end = w - aw - atScale(itemLineGap)
		besideH = actH
	}
	textW, fullW := max(0, end-x), max(0, w-x)
	h := l.headAt(textW, fullW, besideH, mediaH)
	descOn := ownVisible(it.desc)
	b.media.Y = (h.rowH - mediaH) / 2
	b.actions.Y = (h.rowH - besideH) / 2
	actBottom := b.actions.Y + besideH
	b.title = render.Rect{X: x, Y: h.headY - (h.lineH-h.titleH)/2, W: textW, H: h.lineH}
	y := h.headY + h.titleH
	if descOn {
		y += atScale(itemTextGap)
		b.flow = h.flow
		it.desc.setFlow(b.flow)
		dh := measureChild(l, it.desc, Column, fullW).Nat
		b.desc = render.Rect{X: x, Y: y, W: fullW, H: dh}
		y += dh
	}
	if l.shownWidth(it.details) > 0 {
		y += atScale(itemTextGap)
		dw := textW
		if y >= actBottom {
			dw = fullW
		}
		dh := measureChild(l, it.details, Column, dw).Nat
		b.details = render.Rect{X: x, Y: y, W: dw, H: dh}
		y += dh
	}
	if under {
		y += atScale(itemGap)
		b.actions = render.Rect{X: x, Y: y, W: aw, H: actH}
		if place == actionsUnderAtEnd {
			b.actions.X = w - aw
		}
		y += actH
	}
	b.h = max(y, actBottom, b.media.Y+mediaH)
	return b
}

// itemHead is the head of a line laid out with its text textW wide:
// the title's line and the height it takes, the head (the title over
// the description wrapped at textW), the line's height with the actions
// and the media centred on it, where the head starts, and how the
// description runs around the actions.
type itemHead struct {
	lineH, titleH, rowH, headY int
	flow                       labelFlow
}

// headAt is the head of the line with its text textW of fullW wide,
// actions besideH tall beside the text and media mediaH tall: the
// description's rows down to the actions' bottom, the actions centred on
// the head, break short of them; the rest take the line's width.
func (l *itemLine) headAt(textW, fullW, besideH, mediaH int) itemHead {
	it := l.it
	var h itemHead
	h.lineH = measureChild(l, it.titleWidget(), Column, textW).Nat
	h.titleH = l.titleHeight(textW, h.lineH)
	head := h.titleH
	descOn := ownVisible(it.desc)
	if descOn {
		it.desc.setFlow(labelFlow{})
		head += atScale(itemTextGap) + measureChild(l, it.desc, Column, textW).Nat
	}
	h.rowH = max(head, besideH, mediaH)
	h.headY = (h.rowH - head) / 2
	actBottom := (h.rowH-besideH)/2 + besideH
	if beside := actBottom - (h.headY + h.titleH + atScale(itemTextGap)); descOn && besideH > 0 && beside > 0 {
		lh := max(it.desc.lineBox(it.desc.style(it.desc)), 1)
		h.flow = labelFlow{cut: fullW - textW, rows: (beside + lh - 1) / lh}
	}
	return h
}

// titleHeight is the height the title's line takes in the line's
// layout at width w, lineH the line's own height: the title's rows,
// its suffixes (a badge a little taller than a row of text) standing
// over the gaps around it rather than growing the item when they
// appear.
func (l *itemLine) titleHeight(w, lineH int) int {
	line := l.it.titleLine
	if line == nil {
		return lineH
	}
	room := w
	gap := line.gap(line.style(line))
	for _, k := range line.Children() {
		if k != Widget(l.it.title) && ownVisible(k) {
			room -= measureChild(line, k, Row, Unknown).Nat + gap
		}
	}
	return min(lineH, measureChild(line, l.it.title, Column, max(room, 0)).Nat)
}

// actionsPlace is where an item's actions stand on its line.
type actionsPlace uint8

const (
	// actionsBeside sets them beside the text, at the line's end.
	actionsBeside actionsPlace = iota
	// actionsUnder wraps them under the text, from its start.
	actionsUnder
	// actionsUnderAtEnd sets them under the text, at the line's end.
	actionsUnderAtEnd
)

// actionsWidth is the width the actions take out of avail, the room
// after the media, and where they stand: beside the text, their natural
// width, given up down to their minimum where the text's minimum, the
// whole title, and the gap would not fit beside it, as a box shrinks
// its children; under it from its start, where even their minimum
// would cut the text, their natural width up to avail, never below
// their minimum; under it at the line's end, their natural width, where
// beside it they would squeeze the description (squeezes), so they keep
// the control edge the actions of the items beside it end on; 0 without
// shown actions.
func (l *itemLine) actionsWidth(avail, mediaH int) (int, actionsPlace) {
	if !ownVisible(l.it.actions) {
		return 0, actionsBeside
	}
	s := measureChild(l, l.it.actions, Row, Unknown)
	if s.Nat <= 0 {
		return 0, actionsBeside
	}
	text := l.textSizes()
	beside := avail - atScale(itemLineGap) - max(text.Min, l.titleWhole())
	if s.Min > beside {
		return max(s.Min, min(s.Nat, avail)), actionsUnder
	}
	if l.squeezes(s.Nat, avail, mediaH, text) {
		return s.Nat, actionsUnderAtEnd
	}
	return min(s.Nat, beside), actionsBeside
}

// squeezes reports whether actions nat wide beside the text, in avail,
// would cost the description more than one row: whether, running
// around them as the layout runs it (headAt), centred on the head, it
// wraps into more than one row more than on the whole line.
func (l *itemLine) squeezes(nat, avail, mediaH int, text Sizes) bool {
	room := avail - atScale(itemLineGap) - nat
	desc := l.it.desc
	if !ownVisible(desc) || room >= text.Nat || room <= 0 {
		return false
	}
	actH := measureChild(l, l.it.actions, Column, nat).Nat
	around := l.headAt(room, avail, actH, mediaH).flow
	return desc.rowsAt(avail, around) > desc.rowsAt(avail, labelFlow{})+1
}

// titleWhole is the narrowest width the title's line keeps beside the
// actions: its minimum while the title wraps, or while it is one line
// that ends in an ellipsis (SetEllipsize), which gives the room up to
// the actions; its natural width while it is capped at rows, so its
// whole text shows.
func (l *itemLine) titleWhole() int {
	s := measureChild(l, l.it.titleWidget(), Row, Unknown)
	if !l.it.title.wrap || l.it.title.ellOf(l.it.title.style(l.it.title)) == EllipsizeNone {
		return s.Min
	}
	return s.Nat
}

// textSizes is the widest request across of the shown text parts.
func (l *itemLine) textSizes() Sizes {
	var text Sizes
	for _, w := range [...]Widget{l.it.titleWidget(), l.it.desc, l.it.details} {
		if ownVisible(w) {
			text = text.widest(measureChild(l, w, Row, Unknown))
		}
	}
	return text
}

// kids are the line's parts, in paint and walk order.
func (l *itemLine) kids() []Widget { return l.AppendChildren(make([]Widget, 0, 5)) }

// Children are the line's parts.
func (l *itemLine) Children() []Widget { return l.kids() }

// AppendChildren appends the line's parts, matching Children.
func (l *itemLine) AppendChildren(buf []Widget) []Widget {
	if l.it.media != nil {
		buf = append(buf, l.it.media)
	}
	return append(buf, l.it.titleWidget(), l.it.desc, l.it.details, l.it.actions)
}

// appendStyleKids is the line's parts (styleKids).
func (l *itemLine) appendStyleKids(buf []Widget) []Widget { return l.AppendChildren(buf) }

// Measure is the parts side by side across, the media, the widest of
// the text's parts and the actions with the gaps between, at the least
// the media beside the wider of the text's minimum and the actions',
// which then wrap under the text, and the laid out line's height down.
func (l *itemLine) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := l.measureHit(axis, forSize); ok {
		return sz
	}
	if axis == Column {
		w := forSize
		if w == Unknown {
			w = l.Measure(Row, Unknown).Nat
		}
		return l.measureStore(axis, forSize, FixedSizes(l.layout(w).h))
	}
	req := l.textSizes()
	if ownVisible(l.it.actions) {
		if s := measureChild(l, l.it.actions, Row, Unknown); s.Nat > 0 {
			req = Sizes{Min: max(req.Min, s.Min), Nat: req.Nat + s.Nat + atScale(itemLineGap)}
		}
	}
	if l.it.media != nil && ownVisible(l.it.media) {
		if s := measureChild(l, l.it.media, Row, Unknown); s.Nat > 0 {
			req = Sizes{Min: req.Min + s.Min + atScale(itemLineGap), Nat: req.Nat + s.Nat + atScale(itemLineGap)}
		}
	}
	return l.measureStore(axis, forSize, req)
}

// Arrange places the parts as lay computes them.
func (l *itemLine) Arrange(r render.Rect) {
	if l.last.holds(l, r) {
		return
	}
	defer l.last.begin(&l.node, r).end()
	l.node.Arrange(r)
	kids := l.kids()
	setParents(l, kids...)
	b := l.layout(r.W)
	at := func(w Widget, box render.Rect) {
		arrangeChild(w, render.Rect{X: r.X + box.X, Y: r.Y + box.Y, W: box.W, H: box.H})
	}
	if l.it.media != nil {
		at(l.it.media, b.media)
	}
	at(l.it.titleWidget(), b.title)
	at(l.it.desc, b.desc)
	at(l.it.details, b.details)
	at(l.it.actions, b.actions)
}

// Paint draws the shown parts.
func (l *itemLine) Paint(cv *render.Canvas) {
	for _, w := range l.kids() {
		if ownVisible(w) {
			PaintChild(cv, w)
		}
	}
}

// HitTest returns the topmost part under p, or the line inside its
// bounds.
func (l *itemLine) HitTest(p Point) Widget {
	kids := l.kids()
	for i := range slices.Backward(kids) {
		if ownVisible(kids[i]) {
			if hit := HitChild(kids[i], p); hit != nil {
				return hit
			}
		}
	}
	return l.HitLeaf(l, p)
}

// NewItem returns a default item; an empty description shows the
// title alone.
func NewItem(face render.Font, title, description string) *Item {
	face = requireFace("widget.NewItem", face)
	th := lengths()
	text := TextFace{Font: face, Px: th.PxF(itemTextPx)}
	it := &Item{stack: NewBox(Column, th.Px(itemGap), 0), details: NewBox(Column, th.Px(itemTextGap), 0), actions: NewBox(Row, th.Px(itemActionGap), 0)}
	it.SetElement("item")
	it.title = NewLabel(text, title, 0)
	it.title.AddClass("title")
	it.title.SetWrap(true)
	it.title.SetPrettyWrap(true)
	it.desc = NewLabel(text, description, 0)
	it.desc.AddClass("description")
	it.desc.SetWrap(true)
	it.desc.SetPrettyWrap(true)
	it.desc.SetVisible(description != "")
	it.line = &itemLine{it: it}
	it.stack.Append(it.line, false)
	it.initComposite(it, it.stack)
	it.SetHExpand(true)
	it.boxed = true
	return it
}

// MediaFrame is how an Item frames its leading media.
type MediaFrame uint8

const (
	// MediaTile sets the media on a muted 32px tile: an icon.
	MediaTile MediaFrame = iota
	// MediaBare shows the media as it is: an avatar, an image.
	MediaBare
)

// SetMedia leads the row with w, framed as frame says; nil removes it.
func (it *Item) SetMedia(w Widget, frame MediaFrame) {
	if w == it.led && (w == nil || frame == it.frame) {
		return
	}
	it.led, it.frame = w, frame
	if it.media != nil {
		clearParents(it.media)
		it.media = nil
		it.line.InvalidateLayout()
	}
	if w == nil {
		return
	}
	it.media = NewBox(Column, 0, 0)
	if frame == MediaTile {
		it.media.AddClass("media")
		tile := atScale(itemMediaTile)
		it.media.SetSizeRequest(tile, tile)
	}
	it.media.Append(NewSpacer(0, 0), true).AppendAligned(w, false, AlignCenter).Append(NewSpacer(0, 0), true)
	it.line.InvalidateLayout()
}

// SetTitle replaces the title.
func (it *Item) SetTitle(title string) {
	it.title.SetText(title)
	tipCapped(it.title, it.titleLines)
}

// Title returns the title's text.
func (it *Item) Title() string { return it.title.Text() }

// Description returns the description's text.
func (it *Item) Description() string { return it.desc.Text() }

// SetDescription replaces the description; empty hides its line.
func (it *Item) SetDescription(description string) {
	it.desc.SetText(description)
	it.desc.SetVisible(description != "")
	tipCapped(it.desc, it.descLines)
}

// SetLines caps the title at title rows and the description at
// description rows: a capped label wraps up to its cap, ends its last
// row in an ellipsis and carries its whole text as its tooltip. 0
// lets the label wrap freely again.
func (it *Item) SetLines(title, description int) {
	title, description = max(title, 0), max(description, 0)
	if title == it.titleLines && description == it.descLines {
		return
	}
	it.titleLines, it.descLines = title, description
	capLines(it.title, it.titleLines)
	capLines(it.desc, it.descLines)
}

func capLines(l *Label, n int) {
	l.SetWrap(true)
	l.SetMaxLines(n)
	l.SetEllipsize(EllipsizeNone)
	if n > 0 {
		l.SetEllipsize(EllipsizeEnd)
	}
	tipCapped(l, n)
}

// tipCapped sets a label's tooltip to its text while it is capped at n
// rows, and clears it otherwise.
func tipCapped(l *Label, n int) {
	if n == 0 {
		l.SetTooltip("")
		return
	}
	l.SetTooltip(l.Text())
}

// SetTitleClass adds or drops a class on the title alone (a highlight).
func (it *Item) SetTitleClass(name string, on bool) { it.title.SetClass(name, on) }

// AddTitleSuffix sets w (a badge, a unit) on the title's line, after
// the title and what was added before it.
func (it *Item) AddTitleSuffix(w Widget) {
	if it.titleLine == nil {
		it.titleLine = NewBox(Row, atScale(itemActionGap), 0)
		it.titleLine.AppendAligned(it.title, false, AlignCenter)
		it.line.InvalidateLayout()
	}
	it.titleLine.AppendAligned(w, false, AlignCenter)
}

// AddDetail adds w (a problem line, a note) under the description,
// outside the head the media and the actions centre on.
func (it *Item) AddDetail(w Widget) { it.details.Append(w, false) }

// AddBelow adds w (a picker that goes with a column control, a grid)
// under the item's line and its wide control, the row's full width,
// set off from the text as a wide control is.
func (it *Item) AddBelow(w Widget) { it.stack.Append(w, false) }

// SetControl places the row's control by fit, after the actions and
// before the trailing actions; nil removes it. A column control joins
// the column of the ItemGroup the item is in, and the readings inside
// any control join the group's reading width.
func (it *Item) SetControl(w Widget, fit ItemControlFit) {
	if w == it.given && (w == nil || fit == it.fit) {
		return
	}
	it.given = w
	if it.control != nil {
		if !it.actions.Remove(it.control) {
			it.stack.Remove(it.control)
		}
		for _, v := range it.values {
			v.item = nil
		}
		it.control, it.column, it.values = nil, nil, nil
		it.relaySlots()
	}
	if w == nil {
		return
	}
	it.fit = fit
	it.values = valuesIn(w)
	for _, v := range it.values {
		v.item = it
	}
	defer it.relaySlots()
	switch fit {
	case ItemControlWide:
		it.control = w
		it.stack.InsertAt(1, w, false)
		return
	case ItemControlColumn:
		it.column = &itemSlot{item: it, kind: slotColumn}
		it.column.initComposite(it.column, w)
		it.control = it.column
	default:
		it.control = w
	}
	it.actions.InsertAligned(it.leading, it.control, false, AlignCenter)
}

// valuesIn are the readings under w, not looking inside one.
func valuesIn(w Widget) []*ItemValue {
	var out []*ItemValue
	walkWidgets(w, func(x Widget) bool {
		if v, ok := x.(*ItemValue); ok {
			out = append(out, v)
			return false
		}
		return true
	})
	return out
}

// ControlFit is how the control was placed.
func (it *Item) ControlFit() ItemControlFit { return it.fit }

// AddTrailing appends w (a reveal, an overflow button) after the
// control, at the row's end, outside the control column.
func (it *Item) AddTrailing(w Widget) {
	s := &itemSlot{item: it, kind: slotTrailing}
	s.initComposite(s, w)
	it.trailing = append(it.trailing, s)
	it.actions.AppendAligned(s, false, AlignCenter)
	it.eachPeer(slotColumn, func(c *itemSlot) { c.InvalidateLayout() })
}

// gutter is what the item's shown trailing actions take after its
// control, each with the gap before it.
func (it *Item) gutter() int {
	gap := it.actions.gap(it.actions.style(it.actions))
	g := 0
	for _, s := range it.trailing {
		if ownVisible(s) {
			g += gap + s.natural().Nat
		}
	}
	return g
}

// item is the Item an embedding row is built on, so an ItemGroup finds
// the column its controls share.
func (it *Item) item() *Item { return it }

// itemOf is the Item w is or is built on, nil for another widget: the
// item a deferred place holds, once a layout built it, or an embedding
// row's own.
func itemOf(w Widget) *Item {
	if d, ok := w.(*Deferred); ok {
		for _, kid := range d.Children() {
			if it := itemOf(kid); it != nil {
				return it
			}
		}
		return nil
	}
	if r, ok := w.(interface{ item() *Item }); ok {
		return r.item()
	}
	return nil
}

// slotKind is what an item's slots size alike across its ItemGroup.
type slotKind uint8

const (
	// slotColumn is the control column.
	slotColumn slotKind = iota
	// slotValue is a control's reading.
	slotValue
	// slotTrailing is a trailing action, its own width; the columns of
	// its item's group make room for the widest.
	slotTrailing
)

// sharedSlots are the kinds as wide as the widest of their group.
var sharedSlots = [...]slotKind{slotColumn, slotValue}

// slotWidth is a width slots share. It is marked while each of them owes
// the measure it was last marked for, so that a run of changes between two
// layouts marks each slot once.
type slotWidth struct{ marked bool }

// itemSlot holds a widget as wide as the widest slot of its kind in its
// item's group, or in its item outside one: the control column (at
// least ItemColumnWidth), a reading.
type itemSlot struct {
	composite
	item *Item
	kind slotKind
}

// ItemValue is a control's reading - a slider's value, the field
// typing it - that the controls of one ItemGroup show in one width: as
// wide as the widest reading of the group, so the tracks before them
// end at one x whatever each reads. Outside a group it is as wide as
// the widest reading of its item, and outside an item its own width.
type ItemValue struct{ itemSlot }

// NewItemValue holds w, a reading, in the width its item's group
// shares.
func NewItemValue(w Widget) *ItemValue {
	v := &ItemValue{itemSlot{kind: slotValue}}
	v.initComposite(v, w)
	return v
}

// width is the slot's width across: the widest slot of its kind in its
// group, or its item's outside one, a column at least ItemColumnWidth.
func (s *itemSlot) width() Sizes {
	var req Sizes
	if s.kind == slotColumn {
		req.Nat = ItemColumnWidth()
	}
	s.item.eachPeer(s.kind, func(o *itemSlot) { req = req.widest(o.natural()) })
	return req.grow(s.pad())
}

// pad is the room a column slot leaves after its control for the
// trailing actions of the widest gutter among its peers, less its own
// item's, which follow it: 0 for another slot.
func (s *itemSlot) pad() int {
	if s.kind != slotColumn || s.item == nil {
		return 0
	}
	widest := 0
	s.item.eachPeer(slotColumn, func(o *itemSlot) { widest = max(widest, o.item.gutter()) })
	return widest - s.item.gutter()
}

// natural is the held widget's own request across.
func (s *itemSlot) natural() Sizes { return measureChild(s, s.root, Row, Unknown) }

// Measure is the slot's shared width across, and the held widget's
// height for the width it gets; outside an item, the widget's own
// request.
func (s *itemSlot) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := s.measureHit(axis, forSize); ok {
		return sz
	}
	if s.item != nil && s.item.group != nil && s.kind != slotTrailing {
		s.item.group.width(s.kind).marked = false
	}
	if axis == Column && forSize != Unknown {
		return s.measureStore(axis, forSize, measureChild(s, s.root, axis, max(0, forSize-s.pad())))
	}
	if axis == Column || s.item == nil || s.kind == slotTrailing {
		return s.measureStore(axis, forSize, measureChild(s, s.root, axis, forSize))
	}
	return s.measureStore(axis, forSize, s.width())
}

// Arrange lays the held widget over the slot but its pad, at its start.
func (s *itemSlot) Arrange(r render.Rect) {
	if s.last.holds(s, r) {
		return
	}
	defer s.last.begin(&s.node, r).end()
	s.node.Arrange(r)
	setParents(s.self, s.root)
	inner := s.insets().outer().Shrink(r)
	inner.W = max(0, inner.W-s.pad())
	arrangeChild(s.root, inner)
}

// Visible is the slot's own flag, and for a trailing action its
// widget's too: a hidden action takes no room and no gap.
func (s *itemSlot) Visible() bool {
	if s.kind == slotTrailing && !ownVisible(s.root) {
		return false
	}
	return s.node.Visible()
}

// markMeasureDirty relayouts the other slots of its kind with this one,
// and the columns with a trailing action: their width depends on its
// widget's. A trailing action shows as its widget does, which its
// measures do not tell the container.
func (s *itemSlot) markMeasureDirty() bool {
	vouched := s.node.markMeasureDirty()
	if s.item == nil {
		return vouched
	}
	kind := s.kind
	if kind == slotTrailing {
		kind, vouched = slotColumn, false
		s.forgetMeasures()
	}
	s.item.eachPeer(kind, func(o *itemSlot) {
		if o != s && !o.measureDirty {
			o.InvalidateLayout()
		}
	})
	return vouched
}

// eachPeer visits the slots of kind sharing a width with the item's:
// its group's, with those of the groups sharing its widths for the
// control column, or its own outside one.
func (it *Item) eachPeer(kind slotKind, visit func(*itemSlot)) {
	if it.group != nil {
		it.group.eachPeer(kind, visit)
		return
	}
	it.eachSlot(kind, visit)
}

// eachSlot visits the item's slots of kind.
func (it *Item) eachSlot(kind slotKind, visit func(*itemSlot)) {
	switch kind {
	case slotColumn:
		if it.column != nil {
			visit(it.column)
		}
	case slotValue:
		for _, v := range it.values {
			visit(&v.itemSlot)
		}
	}
}

// relaySlots remeasures the item's slots after they changed, and those
// sharing a width with them in its group.
func (it *Item) relaySlots() {
	if it.group == nil {
		return
	}
	for _, kind := range sharedSlots {
		it.eachSlot(kind, relaySlot)
	}
	it.group.relaySlots()
}

func relaySlot(s *itemSlot) { s.InvalidateLayout() }

// SetEllipsize keeps the title and the description on one line each,
// ending in an ellipsis when the row is too narrow, instead of
// wrapping: a one-token name (a device's address) then no longer sets
// the row's minimum width and pushes its actions out.
func (it *Item) SetEllipsize(on bool) {
	mode := EllipsizeNone
	if on {
		mode = EllipsizeEnd
	}
	for _, l := range [...]*Label{it.title, it.desc} {
		l.SetWrap(!on)
		l.SetEllipsize(mode)
	}
}

// SetOnActivate makes the whole row a control running fn on a click
// outside its actions, Enter or Space, with the hover fill and the
// focus ring; nil makes it a plain row again.
func (it *Item) SetOnActivate(fn func()) {
	it.activate = fn
	if fn == nil {
		it.RemoveClass(css.Activatable)
		it.SetCursorName("")
		return
	}
	it.AddClass(css.Activatable)
	it.SetCursorName(xcursor.ShapePointer)
}

// focusable implements focusOptOut: only an activatable item takes the
// focus.
func (it *Item) focusable() bool { return it.activate != nil }

// Role is a button's for an activatable item, as GTK gives an
// activatable AdwActionRow one, and none for a plain row, whose parts
// speak for themselves.
func (it *Item) Role() Role {
	if it.activate == nil {
		return RoleNone
	}
	return RoleButton
}

// An item is named by its title.
func (it *Item) a11yName() string { return it.Title() }

// An item is described by its description, the subtitle under the
// title.
func (it *Item) a11yDescription() string { return it.Description() }

// HitTest resolves an activatable item to itself, but for the parts of
// its actions that take the pointer themselves, such as a button or a
// slider; a decorative action, such as an icon, activates the item. A plain item
// hits its parts.
func (it *Item) HitTest(p Point) Widget {
	if it.activate == nil {
		return it.composite.HitTest(p)
	}
	if hit := HitChild(it.actions, p); hit != nil && interactiveWithin(hit, it, p) {
		return hit
	}
	if it.control != nil && it.column == nil {
		if hit := HitChild(it.control, p); hit != nil {
			return hit
		}
	}
	for _, below := range it.stack.Children() {
		if below == Widget(it.line) || below == it.control {
			continue
		}
		if hit := HitChild(below, p); hit != nil && interactiveWithin(hit, it, p) {
			return hit
		}
	}
	return it.HitLeaf(outerOf(it), p)
}

// ClickAt runs the activation.
func (it *Item) ClickAt(Point) {
	if it.activate != nil {
		it.activate()
	}
}

// KeyAction runs the activation on Enter or Space.
func (it *Item) KeyAction(a KeyAction, _ Mods) {
	if it.activate != nil && (a == KeyEnter || a == KeySpace) {
		it.activate()
	}
}

// AddAction appends w, a button or a decorative part such as an icon,
// to the actions, which sit after the text and before the control.
func (it *Item) AddAction(w Widget) {
	it.actions.InsertAligned(it.leading, w, false, AlignCenter)
	it.leading++
}

// SetVariant switches the item's look.
func (it *Item) SetVariant(v ItemVariant) {
	it.SetOneClass(itemClasses[:], itemClasses[v])
	it.variant = v
}

// SetSmall switches to the small size.
func (it *Item) SetSmall(on bool) {
	it.SetClass(css.Small, on)
}

// ButtonGroup joins buttons into one control: side by side or stacked,
// only the outer corners rounded and the inner borders shared, with
// SetSeparator lines between and groups nesting in groups. It styles as
// the `buttongroup` element, .vertical when stacked.
type ButtonGroup struct {
	composite
	box *Box
}

// NewButtonGroup joins buttons side by side.
func NewButtonGroup(buttons ...Widget) *ButtonGroup {
	g := &ButtonGroup{box: NewBox(Row, 0, 0)}
	g.initComposite(g, g.box)
	for _, b := range buttons {
		g.Append(b)
	}
	g.boxed = true
	return g
}

func (g *ButtonGroup) elementName() (Widget, string) { return g, "buttongroup" }

// SetVertical stacks the buttons.
func (g *ButtonGroup) SetVertical(on bool) {
	if on {
		g.box.SetAxis(Column)
		g.AddClass("vertical")
		return
	}
	g.box.SetAxis(Row)
	g.RemoveClass("vertical")
}

// Append adds w (a button, a separator, a nested group) at the end.
// Nested groups sit apart.
func (g *ButtonGroup) Append(w Widget) {
	if _, ok := w.(*ButtonGroup); ok {
		g.box.SetSpacing(atScale(buttonGroupNestGap))
	}
	g.box.Append(w, false)
}

// ItemGroup stacks Items into one list, a
// separator between each item and the next. It styles as the
// `itemgroup` element.
type ItemGroup struct {
	composite
	box    *Box
	items  int
	widths *ItemWidths
	// column is the control column's width while the group shares it with
	// no other, and value its readings'.
	column, value slotWidth
}

// ItemWidths joins ItemGroups, the cards of one page, so their items
// share one control column: the fields and the slider tracks of every
// joined group start at one x. Readings keep the width their own group
// shares, so a reading stays beside its track instead of standing as
// far off as the page's widest reading.
type ItemWidths struct {
	groups []*ItemGroup
	column slotWidth
}

// NewItemWidths returns widths no group shares yet.
func NewItemWidths() *ItemWidths { return &ItemWidths{} }

// SetWidths makes the group share w's widths with the other groups
// sharing them; nil gives it widths of its own again. A group leaving a
// page leaves its widths too, or it keeps holding them.
func (g *ItemGroup) SetWidths(w *ItemWidths) {
	if g.widths == w {
		return
	}
	if old := g.widths; old != nil {
		old.groups = slices.DeleteFunc(old.groups, func(o *ItemGroup) bool { return o == g })
		if len(old.groups) > 0 {
			old.groups[0].relaySlots()
		}
	}
	g.widths = w
	if w != nil {
		w.groups = append(w.groups, g)
	}
	g.column.marked = false
	g.eachSlot(slotColumn, relaySlot)
	g.relaySlots()
}

// NewItemGroup returns a group of items, in order.
func NewItemGroup(items ...Widget) *ItemGroup {
	g := &ItemGroup{box: NewBox(Column, 0, 0)}
	g.SetElement("itemgroup")
	g.initComposite(g, g.box)
	for _, it := range items {
		g.Append(it)
	}
	g.boxed = true
	return g
}

// SetLazy lays out only the items through its scroll's view at first,
// the rest over the frames that follow (Box.SetLazy).
func (g *ItemGroup) SetLazy(on bool) { g.box.SetLazy(on) }

// Append adds w at the end, after a separator when the group already
// holds an item.
func (g *ItemGroup) Append(w Widget) {
	g.separate()
	g.box.Append(w, false)
	g.items++
	g.join(w)
}

// AppendDeferred adds build's widget at the end the first time a layout
// lays it out, after a separator when the group already holds an item,
// as Append does. The widget joins the group, and the widths it shares
// with the other groups, once it is built.
func (g *ItemGroup) AppendDeferred(build func() Widget) *Deferred {
	g.separate()
	d := g.box.AppendDeferred(func() Widget {
		w := build()
		g.join(w)
		return w
	})
	g.items++
	return d
}

// separate puts the separator before a new item when the group already
// holds one.
func (g *ItemGroup) separate() {
	if g.items > 0 {
		g.box.Append(NewSeparator(Horizontal), false)
	}
}

// join makes w, an item the group holds, share the group's widths.
func (g *ItemGroup) join(w Widget) {
	if it := itemOf(w); it != nil {
		it.group = g
		it.relaySlots()
	}
}

// Remove drops item w with the separator that set it apart (the one
// before it, or after it for the first), reporting whether w was in
// the group.
func (g *ItemGroup) Remove(w Widget) bool {
	kids := g.box.Children()
	i := slices.Index(kids, w)
	if i < 0 {
		return false
	}
	g.box.Remove(w)
	switch {
	case i > 0:
		g.box.Remove(kids[i-1])
	case len(kids) > 1:
		g.box.Remove(kids[1])
	}
	g.items--
	if it := itemOf(w); it != nil {
		it.group = nil
		g.relaySlots()
	}
	return true
}

// Measure shows a separator only between two shown items, as a GTK
// boxed list does, then measures the stack: a hidden item takes the
// separators beside it with it.
func (g *ItemGroup) Measure(axis Axis, forSize int) Sizes {
	g.syncSeparators()
	return g.composite.Measure(axis, forSize)
}

// Arrange settles the separators for an item hidden or shown since,
// which left what the group measures as it was, then lays the stack out.
func (g *ItemGroup) Arrange(r render.Rect) {
	g.syncSeparators()
	g.composite.Arrange(r)
}

// syncSeparators shows the separator before an item when the item and
// an item above it are shown. The stack alternates item, separator,
// item: the separator before item k sits just before it.
func (g *ItemGroup) syncSeparators() {
	kids := g.box.child
	above := false
	for i := 0; i < len(kids); i += 2 {
		shown := ownVisible(kids[i].w)
		if i > 0 {
			if sep, ok := kids[i-1].w.(*Separator); ok {
				sep.SetVisible(shown && above)
			}
		}
		above = above || shown
	}
}

// SetItems makes ws the group's items, in order, moving the ones it
// holds into place rather than detaching them and reusing its
// separators: a filtered or reordered list keeps its rows, their state
// and their styles, and the siblings a structural selector reads restyle
// once for the whole change.
func (g *ItemGroup) SetItems(ws ...Widget) {
	if slices.Equal(ws, g.held()) {
		return
	}
	kept := make(map[Widget]bool, len(ws))
	for _, w := range ws {
		kept[w] = true
	}
	var seps []Widget
	for _, w := range g.box.Children() {
		if isSeparator(w) {
			seps = append(seps, w)
		} else if it := itemOf(w); it != nil && !kept[w] {
			it.group = nil
		}
	}
	want := make([]Widget, 0, max(0, 2*len(ws)-1))
	for i, w := range ws {
		if i > 0 {
			if len(seps) == 0 {
				seps = append(seps, NewSeparator(Horizontal))
			}
			want = append(want, seps[0])
			seps = seps[1:]
		}
		want = append(want, w)
	}
	g.box.SetChildren(want...)
	g.items = len(ws)
	for _, w := range ws {
		if it := itemOf(w); it != nil && it.group != g {
			g.join(w)
		}
	}
	g.relaySlots()
}

// held are the group's items, in order.
func (g *ItemGroup) held() []Widget {
	return slices.DeleteFunc(slices.Clone(g.box.Children()), isSeparator)
}

// isSeparator reports a separator the group set between its items.
func isSeparator(w Widget) bool {
	_, ok := w.(*Separator)
	return ok
}

// Clear drops every item.
func (g *ItemGroup) Clear() {
	for _, w := range g.box.Children() {
		if it := itemOf(w); it != nil {
			it.group = nil
		}
	}
	g.box.Clear()
	g.items = 0
}

// eachSlot visits the slots of kind of every item in the group.
func (g *ItemGroup) eachSlot(kind slotKind, visit func(*itemSlot)) {
	for _, w := range g.box.Children() {
		if it := itemOf(w); it != nil {
			it.eachSlot(kind, visit)
		}
	}
}

// eachPeer visits the slots of kind sharing a width in the group: its own,
// and for the control column those of every group sharing its ItemWidths.
func (g *ItemGroup) eachPeer(kind slotKind, visit func(*itemSlot)) {
	if g.widths == nil || kind != slotColumn {
		g.eachSlot(kind, visit)
		return
	}
	for _, o := range g.widths.groups {
		o.eachSlot(kind, visit)
	}
}

// width is the width the group's slots of a shared kind take.
func (g *ItemGroup) width(kind slotKind) *slotWidth {
	switch {
	case kind != slotColumn:
		return &g.value
	case g.widths != nil:
		return &g.widths.column
	}
	return &g.column
}

// relaySlots remeasures every slot sharing a width with the group's
// slots after they changed: the joined groups' columns, its own
// readings.
func (g *ItemGroup) relaySlots() {
	for _, kind := range sharedSlots {
		if w := g.width(kind); !w.marked {
			w.marked = true
			g.eachPeer(kind, relaySlot)
		}
	}
}

// CursorName asks for no shape of its own: only part of it is clickable.
func (*Item) CursorName() string { return "" }
