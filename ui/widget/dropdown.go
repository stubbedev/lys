package widget

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sync/atomic"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/ui/internal/style"
)

// Dropdown is a combobox: a closed face showing the current selection
// that opens its items in a popover beneath it, through the surface
// host of its tree (OpenPopover), as a Command list with no search
// row: header rows head its groups, row icons lead their items, and a
// check trails the selected one. The popover closes on a pick, on Esc
// or a click away, or on a second click on the face.
//
// Keyboard: Enter, Space, or Down opens while focused; in the open list
// arrows move the highlight (Home/End jump), Enter or Space picks, and
// printable keys jump the highlight by type-ahead.
//
// Type-ahead on the closed face (GTK combobox parity): printable keys
// cycle the selection through the rows whose label starts with the
// typed prefix (case-insensitive). Space never joins a prefix: it
// opens. Repeated keys cycle among the equal-prefix rows; the chain
// resets after a short idle timeout. Keys that match nothing are
// ignored outright.
//
// The constructor takes the face like every other text widget: face,
// then sizePx, then the items. Face may be a render.Chain for
// mixed-script fallback; a nil face panics there (see requireFace)
// instead of failing later, in shaping.
type Dropdown struct {
	node
	face     render.Font
	sizePx   float64
	dir      Direction
	selected int
	entries  []DropdownRow
	// rowIcons are the rows' icons, by row, each built and linked under
	// the dropdown the first time it is needed (nil until then, and for
	// a row without one): the face shows the selected row's, and one
	// row of each icon shape stands for its shape's width. A factory's
	// widget is fresh, and styling one each measure restyled the app;
	// linking one first in a paint dropped the layout.
	rowIcons []Widget
	// shapeRows is, by icon shape, the row whose icon the dropdown
	// measures for every row of that shape, chosen once per row set.
	shapeRows map[string]int
	// labelSets counts how often SetRows replaced the rows, since the
	// dropdown was built: the gate reads it to prove a segmented choice
	// applies its labels once per build.
	labelSets int

	// popover is the item list while it shows.
	popover openList
	hovered bool

	// typeAhead is the closed face's type-ahead chain.
	typeAhead typeAhead
	// faceBtn and faceArrow are the closed face's style nodes
	// (`dropdown > button > arrow`): the button's box paints the face,
	// the arrow's color the chevron.
	faceBtn   stylePart
	faceArrow stylePart

	// hugs is that it is as wide as what is selected.
	hugs bool
	// faceless is that it shows the icon of that without its words.
	faceless bool

	// OnSelect fires exactly once per selection change, whatever
	// produced it: a pick in the list or SetSelected. Re-picking the
	// selected row is not a change and fires nothing.
	OnSelect func(i int)
}

// NewDropdown returns a dropdown showing items, painted with tf,
// with the selected index clamped into range (-1 when there
// are no items). tf.Font may be a render.Chain for mixed-script fallback.
func NewDropdown(tf TextFace, items []string, selected int) *Dropdown {
	entries := make([]DropdownRow, len(items))
	for i, label := range items {
		entries[i] = DropdownRow{Label: label}
	}
	return buildDropdown("widget.NewDropdown", tf, entries, selected)
}

// DropdownRow is one row of a dropdown built with NewDropdownRows,
// GTK's DropDown with a row factory. Leading, when set, is the row's
// leading widget, an icon or a ColorSwatch. Among rows with one, a row
// without keeps the list's leading column empty, so every label lines
// up, and its face shows its label with no empty slot before it. A
// Header row is a group caption: listed, never selected, stepped onto,
// or matched by type-ahead.
type DropdownRow struct {
	Label   string
	Leading DropdownIcon
	Header  bool
	// Detail is a quieter line below the label in the list.
	Detail string
	// Face is what the closed dropdown shows for the row, its Label for "".
	Face string
}

// face is what the closed dropdown shows for the row.
func (r DropdownRow) face() string { return cmp.Or(r.Face, r.Label) }

// same reports whether the rows show alike, their icon the same one.
func (r DropdownRow) same(o DropdownRow) bool {
	return r.Label == o.Label && r.Leading.id == o.Leading.id && r.Header == o.Header && r.Detail == o.Detail && r.Face == o.Face
}

// DropdownIcon is a row's leading widget, the zero value none. Its
// build is called for the list row and for the face, so each owns its
// instance; its shape names the icons that size alike, so the closed
// dropdown builds and measures one icon of each shape for the width of
// every row, not every row's icon. It equals itself and no other icon: a
// caller that sets the same rows again keeps their icons to say so.
type DropdownIcon struct {
	shape string
	build func() Widget
	// id tells the icon from every other, as functions do not compare.
	id uint64
}

var dropdownIcons atomic.Uint64

// NewDropdownIcon is a leading widget build makes, as wide as every
// other icon of the dropdown's rows that names the same shape. An
// empty shape or a nil build panics: a row with an icon always says
// which icons size like it.
func NewDropdownIcon(shape string, build func() Widget) DropdownIcon {
	if shape == "" || build == nil {
		panic(fmt.Sprintf("widget.NewDropdownIcon: shape %q, build set %v: a row icon needs both", shape, build != nil))
	}
	return DropdownIcon{shape: shape, build: build, id: dropdownIcons.Add(1)}
}

// Set reports whether the row has a leading widget.
func (i DropdownIcon) Set() bool { return i.build != nil }

// NewDropdownRows is NewDropdown over rich rows. A selected index on
// a header moves to the nearest selectable row after it (before it at
// the end).
func NewDropdownRows(tf TextFace, items []DropdownRow, selected int) *Dropdown {
	return buildDropdown("widget.NewDropdownRows", tf, slices.Clone(items), selected)
}

// buildDropdown is a dropdown over entries, which are its own from here on.
func buildDropdown(ctor string, tf TextFace, entries []DropdownRow, selected int) *Dropdown {
	face, sizePx := tf.Font, tf.Px
	d := &Dropdown{face: requireFace(ctor, face), sizePx: sizePx, entries: entries, selected: -1}
	d.typeAhead.bind(d)
	d.popover.changed = d.listChanged
	d.faceBtn.SetElement("button")
	d.faceArrow.SetElement("arrow")
	setParents(d, &d.faceBtn)
	setParents(&d.faceBtn, &d.faceArrow)
	d.selected = d.selectableIn(selected)
	return d
}

// SetItems replaces the items (GTK's DropDown.set_model) and selects
// selected, clamped as the constructor clamps it. It fires no
// OnSelect: the caller is choosing what shows, not the user. An open
// list closes at once. Items the dropdown already holds only move the
// selection, and an open list stays open over them.
func (d *Dropdown) SetItems(items []string, selected int) {
	rows := make([]DropdownRow, len(items))
	for i, label := range items {
		rows[i] = DropdownRow{Label: label}
	}
	d.SetRows(rows, selected)
}

// SetRows is SetItems over rich rows.
func (d *Dropdown) SetRows(rows []DropdownRow, selected int) {
	if slices.EqualFunc(rows, d.entries, DropdownRow.same) {
		if i := d.selectableIn(selected); i != d.selected {
			d.showSelected(i)
		}
		return
	}
	d.Close()
	d.entries = slices.Clone(rows)
	clearParents(d.rowIcons...)
	d.rowIcons, d.shapeRows = nil, nil
	d.labelSets++
	d.selected = d.selectableIn(selected)
	d.InvalidateLayout()
}

// selectableIn is the row selecting i selects, clamped into the rows there
// are; -1 when none can be.
func (d *Dropdown) selectableIn(i int) int {
	return d.selectableFrom(min(max(i, 0), len(d.entries)-1))
}

// showSelected has row i be the one selected, on the face and in the list
// if that is open.
func (d *Dropdown) showSelected(i int) {
	d.selected = i
	d.arrangeFace()
	d.Invalidate()
	if d.hugs {
		d.InvalidateLayout()
	}
	if !d.Opened() {
		return
	}
	row := 0
	for j, e := range d.entries {
		if !e.Header {
			d.popover.list.rows[row].setCheck(CommandCheckOf(j == i))
			row++
		}
	}
}

// selectableFrom is the first non-header row at or after i, else the
// last one before it; -1 when every row is a header.
func (d *Dropdown) selectableFrom(i int) int {
	for j := max(i, 0); j < len(d.entries); j++ {
		if !d.entries[j].Header {
			return j
		}
	}
	for j := min(i, len(d.entries)) - 1; j >= 0; j-- {
		if !d.entries[j].Header {
			return j
		}
	}
	return -1
}

// Selected returns the selected item index, -1 when empty.
func (d *Dropdown) Selected() int { return d.selected }

// Items returns the item labels, row order.
func (d *Dropdown) Items() []string {
	out := make([]string, len(d.entries))
	for i, e := range d.entries {
		out[i] = e.Label
	}
	return out
}

// SetDirection selects the base paragraph direction the selection
// label resolves and lays out with. DirectionAuto (the default) reads
// it off the label's first strong character. Changing the direction
// invalidates.
func (d *Dropdown) SetDirection(dir Direction) {
	if d.dir == dir {
		return
	}
	d.dir = dir
	d.Invalidate()
}

// Direction returns the base paragraph direction the labels resolve
// with.
func (d *Dropdown) Direction() Direction { return d.dir }

// Selection returns the selected item's label, empty when none.
func (d *Dropdown) Selection() string {
	if d.selected < 0 || d.selected >= len(d.entries) {
		return ""
	}
	return d.entries[d.selected].Label
}

// SetSelected moves the selection to i (clamped) and fires OnSelect
// when the index changed.
func (d *Dropdown) SetSelected(i int) { d.selectIndex(i) }

// selectIndex clamps i, repaints, and fires OnSelect once on change.
func (d *Dropdown) selectIndex(i int) {
	if len(d.entries) == 0 {
		return
	}
	i = min(max(i, 0), len(d.entries)-1)
	if d.entries[i].Header {
		return // a caption is not a choice
	}
	if i == d.selected {
		return
	}
	d.showSelected(i)
	if d.OnSelect != nil {
		d.OnSelect(i)
	}
}

// SetHugging has the dropdown ask for the width of what is selected rather than
// that of its widest item, for one that stands in a line of text.
func (d *Dropdown) SetHugging(on bool) {
	if d.hugs != on {
		d.hugs = on
		d.InvalidateLayout()
	}
}

// SetFaceless has the dropdown show the icon of what is selected without its
// words, for one with little room. Its rows need icons.
func (d *Dropdown) SetFaceless(on bool) {
	if d.faceless != on {
		d.faceless = on
		d.InvalidateLayout()
	}
}

// Opened reports whether the item list is showing.
func (d *Dropdown) Opened() bool { return d.popover.opened() }

// SetEnabled turns the dropdown on or off, following the toolkit-wide
// node.SetEnabled convention (the flag lives on the embedded node;
// Enabled reads it). Disabling closes the list; a disabled dropdown
// ignores clicks and keys and paints muted.
func (d *Dropdown) SetEnabled(enabled bool) {
	was := d.Enabled()
	d.node.SetEnabled(enabled)
	if was && !enabled {
		d.Close()
	}
}

// newList builds the item list: a Command without a search row whose
// groups the header rows head, its items in row order with their icons
// and the selected one's trailing check, highlighted on the selection.
func (d *Dropdown) newList() *Command {
	var groups []CommandGroup
	highlight, row := -1, 0
	column := d.leadingColumn()
	for i, e := range d.entries {
		if e.Header {
			groups = append(groups, CommandGroup{Heading: e.Label})
			continue
		}
		if len(groups) == 0 {
			groups = append(groups, CommandGroup{})
		}
		it := CommandItem{Label: e.Label, Detail: e.Detail, Check: CommandCheckOf(i == d.selected), OnSelect: func() { d.pick(i) }}
		switch {
		case e.Leading.Set():
			it.Icon = e.Leading.build()
		case column > 0:
			it.Icon = NewSpacer(column, 0)
		}
		g := &groups[len(groups)-1]
		g.Items = append(g.Items, it)
		if i == d.selected {
			highlight = row
		}
		row++
	}
	list := NewCommandList(TextFace{Font: d.face, Px: d.sizePx}, groups...)
	list.highlightRow(highlight)
	return list
}

// Open shows the item list in a popover beneath the face, its card
// starting at the face's left edge and as wide as the face unless an
// item needs more, highlighted on the selection, with the keyboard
// focus in the list. A disabled dropdown and one with nothing to
// select stay closed.
func (d *Dropdown) Open() {
	if d.Opened() || !IsEnabled(d) || d.selected < 0 {
		return
	}
	list := d.newList()
	d.popover.open(d, d, list, PopoverOptions{Focus: list, Gap: PopoverGap(), Align: PopoverHang, MinWidth: d.bounds.W})
}

// Close closes the item list's popover; a closed dropdown ignores it.
func (d *Dropdown) Close() { d.popover.dismiss() }

// listChanged shows the face with its list open, or closed.
func (d *Dropdown) listChanged() {
	d.resettleInk()
	d.Invalidate()
}

// pick is the user's choice of row i in the list: the list closes,
// then the selection moves, so OnSelect runs with the list gone.
func (d *Dropdown) pick(i int) {
	d.Close()
	d.selectIndex(i)
}

// Dropdown face geometry, an entry's: the label starts where an
// entry's text does, and the chevron, dropdownArrowSize across, ends
// where an entry's trailing icon does, keeping dropdownChevronW clear
// at the right edge; dropdownFacePadY is the room above and below the
// face's line. All at scale 1. A combobox's chevron is the same symbol.
const (
	dropdownArrowSize = 12
	dropdownChevronW  = entryTrailingGap + dropdownArrowSize + 12
	dropdownMinW      = 80
	dropdownFacePadY  = 12
)

// dropdownLabelX is where the face's label starts at scale 1, an
// entry's text inset.
var dropdownLabelX = entryPad.Left

// newDropdownArrow is the chevron a combobox's field ends in, the one a
// dropdown's face paints.
func newDropdownArrow() *Symbol { return NewSymbol(SymbolChevronDown, atScale(dropdownArrowSize)) }

// Measure wants the widest item, or the one selected where it hugs that, its own icon before it if it has one,
// plus arrow and padding, and one row height; the closed face keeps its width whatever the selection, so a
// change never relayouts the surrounding tree. dropdownMinW is the
// width floor. It needs the label start, the icon slot, an ellipsis and the
// chevron, the selection ellipsizing into what is left.
func (d *Dropdown) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := d.measureHit(axis, forSize); ok {
		return sz
	}
	if axis == Column {
		// The face button's min-height floors the height, as it does a
		// button's: 36px unstyled, an entry's height.
		h := max(d.face.Shape("lg", d.sizePx).LineHeight()+atScale(dropdownFacePadY), picki(d.faceBtn.style(&d.faceBtn), style.PropMinHeight, atScale(entryMinHeight)))
		return d.measureStore(axis, forSize, FixedSizes(h))
	}
	if d.hugs && d.selected >= 0 {
		w := d.itemWidth(d.selected)
		return d.measureStore(axis, forSize, Sizes{Min: min(d.leastWidth(), w), Nat: w})
	}
	w := atScale(dropdownMinW)
	for i := range d.entries {
		w = max(w, d.itemWidth(i))
	}
	least := d.leastWidth()
	return d.measureStore(axis, forSize, Sizes{Min: min(least, w), Nat: w})
}

// faceOf is what the face says for item i.
func (d *Dropdown) faceOf(i int) string {
	if d.faceless {
		return ""
	}
	return d.entries[i].face()
}

// itemWidth is the face's width showing item i whole: the label start,
// its icon, its label's advance rounded up, so the face's label span
// holds it unellipsized, and the chevron.
func (d *Dropdown) itemWidth(i int) int {
	th := lengths()
	return th.Px(dropdownLabelX) + d.iconWidth(i) + int(math.Ceil(d.face.Shape(d.faceOf(i), d.sizePx).Advance())) + th.Px(dropdownChevronW)
}

// leastWidth is the face's least width: the label start, the icon slot,
// an ellipsis and the chevron, never under the dropdownMinW floor.
func (d *Dropdown) leastWidth() int {
	th := lengths()
	ell := int(math.Ceil(d.face.Shape(render.Ellipsis, d.sizePx).Advance()))
	return max(th.Px(dropdownMinW), th.Px(dropdownLabelX)+d.iconSlot()+ell+th.Px(dropdownChevronW))
}

// SelectionWidth is the width the face needs to show its selection
// whole, the least width with nothing selected: what a dropdown sized to
// its value asks for, where Measure asks for its widest item.
func (d *Dropdown) SelectionWidth() int {
	if d.selected < 0 || d.selected >= len(d.entries) {
		return d.leastWidth()
	}
	return max(d.leastWidth(), d.itemWidth(d.selected))
}

// Paint draws the face — surface, selection, chevron — in its pressed
// shade while the list is open. A disabled dropdown fills with the
// derived disabled surface and paints muted.
func (d *Dropdown) Paint(cv *render.Canvas) {
	t := Current()
	bg := t.Surface
	switch {
	case d.Opened():
		bg = t.SurfacePressed
	case d.hovered && IsEnabled(d):
		bg = t.SurfaceHover
	case !IsEnabled(d):
		bg = t.DisabledSurface()
	}
	bv := d.faceBtn.style(&d.faceBtn)
	radii := radiusOr(bv, t.Radius)
	fx := pushEffects(cv, bv, d.bounds, radii)
	cv = fx.cv
	paintBoxBehind(cv, bv, d.bounds, radii, borderOf(bv), pickc(0, bv, style.PropBackgroundColor, bg))
	paintOutline(cv, bv, d.bounds, radii)
	fx.pop()

	col := t.Text
	if bv.Declares(style.PropColor) {
		col = bv.Color
	}
	if !IsEnabled(d) {
		col = t.DisabledText()
	}
	lineH := d.face.Shape("lg", d.sizePx).LineHeight()
	baseline := d.bounds.Y + (d.bounds.H-lineH)/2 + int(d.face.Shape("lg", d.sizePx).Ascent()+0.5)
	ic, lx, end, label := d.faceLayout()
	if ic != nil {
		PaintChild(cv, ic)
	}
	sh := d.face.ShapeDir(label, d.sizePx, d.dir)
	if text.RTL(label, d.dir) {
		// A right-to-left selection reads from the right edge; keep
		// clear of the chevron.
		lx = end - int(sh.Advance()+0.5)
	}
	d.face.Draw(cv, sh, lx, baseline, col)
	// The chevron: a combobox's symbol at the face's right edge, in the
	// arrow node's color over a symbol's muted one.
	chev := t.TextMuted
	if !IsEnabled(d) {
		chev = col
	}
	chev = pickc(0, d.faceArrow.style(&d.faceArrow), style.PropColor, chev)
	slot := d.bounds.X + d.bounds.W - t.Px(dropdownChevronW-entryTrailingGap)
	arrow := t.Px(dropdownArrowSize)
	paintSymbol(cv, SymbolChevronDown, render.Rect{X: slot, Y: d.bounds.Y, W: arrow, H: d.bounds.H}, arrow, chev)
}

// Arrange places the face and its parts: the button node over it and
// the selected row's icon at the label's start.
func (d *Dropdown) Arrange(r render.Rect) {
	d.node.Arrange(r)
	ArrangeOwn(&d.faceBtn, r)
	d.arrangeFace()
}

// arrangeFace places the selected row's icon, linked and measured when
// its row set was, at the label's start, centred across the face.
func (d *Dropdown) arrangeFace() {
	ic := d.selectedIcon()
	if ic == nil {
		return
	}
	sz := SizeWithin(ic, Size{W: d.bounds.W, H: d.bounds.H})
	ArrangeOwn(ic, render.Rect{X: d.bounds.X + atScale(dropdownLabelX), Y: d.bounds.Y + (d.bounds.H-sz.H)/2, W: sz.W, H: sz.H})
}

// faceLayout returns the face's icon, nil without one, with the
// label's start and end and the selection ellipsized into the span
// between them, before the chevron, which always shows whole.
func (d *Dropdown) faceLayout() (ic Widget, lx, end int, label string) {
	th := lengths()
	lx = d.bounds.X + th.Px(dropdownLabelX)
	if ic = d.selectedIcon(); ic != nil {
		lx += boundsOf(ic).W + th.Px(dropdownIconGap)
	}
	end = d.bounds.X + d.bounds.W - th.Px(dropdownChevronW)
	if d.selected >= 0 {
		label = d.faceOf(d.selected)
	}
	label = render.EllipsizeText(d.face, label, render.EllipsizeEnd, float64(end-lx), d.sizePx)
	return ic, lx, end, label
}

// Role implements Roleer.
func (d *Dropdown) Role() Role { return RoleComboBox }

func (d *Dropdown) a11yContent(st A11yState) A11yState {
	st.Expansion = ExpansionOf(d.Opened())
	return st
}

// HitTest returns the dropdown inside its face.
func (d *Dropdown) HitTest(p Point) Widget { return d.HitLeaf(d, p) }

// ClickAt toggles the list; the Router invokes it when a press and
// release land on the face.
func (d *Dropdown) ClickAt(Point) {
	if !IsEnabled(d) {
		return
	}
	if d.Opened() {
		d.Close()
		return
	}
	d.Open()
}

// SetHovered implements HoverSetter; the face's hover shade repaints.
func (d *Dropdown) SetHovered(on bool) {
	if d.hovered == on {
		return
	}
	d.hovered = on
	d.invalidateState(style.Hover)
}

// KeyAction implements KeyActionHandler: Enter or Down opens. The open
// list holds the focus, so its keys reach it, not the face.
func (d *Dropdown) KeyAction(a KeyAction, _ Mods) {
	if !IsEnabled(d) {
		return
	}
	switch a {
	case KeyEnter, KeyDown:
		d.Open()
	}
}

// InsertRune implements RuneHandler: Space opens, the other half of
// the activation pair (Enter is the first). Every other printable rune
// feeds the type-ahead chain, which moves the selection.
func (d *Dropdown) InsertRune(r rune) {
	if !IsEnabled(d) {
		return
	}
	if r == ' ' {
		d.Open()
		return
	}
	next, ok := d.typeAhead.next(r, d.selected, len(d.entries), func(i int) (string, bool) {
		return d.entries[i].Label, !d.entries[i].Header
	})
	if ok {
		d.selectIndex(next)
	}
}

// DropdownItem pairs a display label with the typed value picking it
// reports.
type DropdownItem[T any] struct {
	Label string
	Value T
}

// DropdownOf is a Dropdown whose rows carry typed values: the labels
// feed the visible list, and a change comes back with the value behind
// the picked row. It is a Dropdown in every other respect — embed it in
// a tree as-is.
type DropdownOf[T any] struct {
	*Dropdown
	values []T

	// OnSelect fires exactly once per selection change with the new
	// row's index and value. It shadows the wrapped Dropdown's OnSelect
	// (a func(int)); set this one.
	OnSelect func(i int, value T)
}

// NewDropdownOf builds a typed dropdown from labeled values, painted
// with tf, showing the selected index clamped into range.
// tf.Font may be a render.Chain for mixed-script fallback; a nil tf.Font
// panics here, naming the argument (see requireFace).
func NewDropdownOf[T any](tf TextFace, items []DropdownItem[T], selected int) *DropdownOf[T] {
	face, sizePx := tf.Font, tf.Px
	face = requireFace("widget.NewDropdownOf", face)
	labels := make([]string, len(items))
	values := make([]T, len(items))
	for i, it := range items {
		labels[i], values[i] = it.Label, it.Value
	}
	d := &DropdownOf[T]{Dropdown: NewDropdown(TextFace{Font: face, Px: sizePx}, labels, selected), values: values}
	d.Dropdown.OnSelect = func(i int) {
		if d.OnSelect != nil && i >= 0 && i < len(d.values) {
			d.OnSelect(i, d.values[i])
		}
	}
	return d
}

// Value returns the picked row's value, the zero T when nothing is
// selected.
func (d *DropdownOf[T]) Value() T {
	var zero T
	i := d.Selected()
	if i < 0 || i >= len(d.values) {
		return zero
	}
	return d.values[i]
}

// dropdownIconGap separates a row's icon from its label on the face at
// scale 1.
const dropdownIconGap = 6

// selectedIcon is the face's icon, the selected row's; nil for a row
// without one.
func (d *Dropdown) selectedIcon() Widget {
	if d.selected < 0 || d.selected >= len(d.entries) {
		return nil
	}
	return d.rowIcon(d.selected)
}

// rowIcon is row i's icon, built and linked under the dropdown on first
// use, a measure or a selection: linked before the dropdown lays it
// out, it owes the tree no layout; nil for a row without one.
func (d *Dropdown) rowIcon(i int) Widget {
	lead := d.entries[i].Leading
	if !lead.Set() {
		return nil
	}
	if d.rowIcons == nil {
		d.rowIcons = make([]Widget, len(d.entries))
	}
	if d.rowIcons[i] == nil {
		d.rowIcons[i] = lead.build()
		setParents(d, d.rowIcons[i])
	}
	return d.rowIcons[i]
}

// shapeRow is the row whose icon stands for shape's width: the
// selected row when it has that shape, whose icon the face builds
// anyway, else the first row that has it.
func (d *Dropdown) shapeRow(shape string) int {
	if i, ok := d.shapeRows[shape]; ok {
		return i
	}
	i := -1
	if d.selected >= 0 && d.selected < len(d.entries) && d.entries[d.selected].Leading.shape == shape {
		i = d.selected
	}
	for j := 0; i < 0 && j < len(d.entries); j++ {
		if d.entries[j].Leading.shape == shape {
			i = j
		}
	}
	if d.shapeRows == nil {
		d.shapeRows = map[string]int{}
	}
	d.shapeRows[shape] = i
	return i
}

// laysOutAlone reports whether kid is a row icon no measure reads: its
// shape's width comes from another row's icon, so the face only places
// it when it arranges.
func (d *Dropdown) laysOutAlone(kid Widget) bool {
	for i, ic := range d.rowIcons {
		if ic == kid {
			rep, ok := d.shapeRows[d.entries[i].Leading.shape]
			return ok && rep != i
		}
	}
	return false
}

// iconWidth is what row i's icon takes on the face before its label:
// its shape's icon and the gap, 0 for a row without one, whose label
// starts where an icon would.
func (d *Dropdown) iconWidth(i int) int {
	lead := d.entries[i].Leading
	if !lead.Set() {
		return 0
	}
	return d.rowIcon(d.shapeRow(lead.shape)).Measure(Row, Unknown).Nat + atScale(dropdownIconGap)
}

// iconSlot is the widest row icon plus the gap, 0 without icons: the
// face's least width keeps room for it.
func (d *Dropdown) iconSlot() int {
	w := 0
	for i := range d.entries {
		w = max(w, d.iconWidth(i))
	}
	return w
}

// leadingColumn is the widest row icon, 0 without icons: the list
// reserves it on every row, so the labels of rows with and without an
// icon line up.
func (d *Dropdown) leadingColumn() int {
	return max(d.iconSlot()-atScale(dropdownIconGap), 0)
}

// appendStyleKids is the button (its arrow below) and the rows' icons
// (styleKids), the face's among them.
func (d *Dropdown) appendStyleKids(buf []Widget) []Widget {
	buf = append(buf, &d.faceBtn)
	for _, ic := range d.rowIcons {
		if ic != nil {
			buf = append(buf, ic)
		}
	}
	return buf
}

func (d *Dropdown) hoverState() style.State { return stateIf(d.hovered, style.Hover) }

func (d *Dropdown) elementName() (Widget, string) { return d, "dropdown" }

func (d *DropdownOf[T]) elementName() (Widget, string) {
	if self, ok := any(d).(*DropdownOf[any]); ok {
		return self, "dropdown"
	}
	return nil, ""
}
