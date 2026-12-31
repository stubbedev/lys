package widget

import (
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/logutil"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/internal/style"
)

// ItemKind distinguishes the menu row styles.
type ItemKind uint8

// Item kinds.
const (
	ItemAction ItemKind = iota
	ItemCheck
	ItemRadio
	ItemSeparator
	// ItemHeader is a group's caption: muted text, never hovered,
	// stepped onto, or activated.
	ItemHeader
)

// MenuItem is one row of a Menu.
//
// Kind selects the row style: a plain action, a checkbox row (Checked
// toggles on activate), a radio row (Checked is exclusive within
// items sharing the same Group), or a separator (a real rule; skipped
// by keyboard motion - use MenuSeparator). Accel paints a
// right-aligned accelerator label, and — while the menu is open — a
// matching application accelerator fires the row's action through the
// popup key path (see RawKeyHandler). Items nests a submenu;
// activating such a row fires OnSubmenu so the host opens a child
// popup beside it.
//
// Mnemonic is the row's Alt-letter shortcut while the menu is open:
// an explicit letter (case-insensitive), or zero to auto-resolve the
// first letter of the label no earlier row took. A letter claimed by
// an earlier row wins and the later one is dropped with a Debug log;
// the underline under the resolved letter is painted for free.
//
// Icon paints at the row's leading edge, after any check or radio
// indicator, at the icon's natural size; once one row carries an icon
// every label shifts by the same slot so the column stays aligned.
// Disabled greys a row out whatever its action: it takes no hover,
// no keyboard motion, no mnemonic, and a click on it neither fires
// nor dismisses - the state an application toggles on a live row
// (a check item that cannot change right now) without dropping its
// OnClick.
//
// Action binds the row to an action instead: activating the row
// activates it, a disabled action greys the row, and a Checkable
// action decides a check or radio row's state (ActionItem, CheckItem,
// RadioItem build such rows). OnClick, when also set, runs in its
// place.
type MenuItem struct {
	Label    string
	Action   Activatable
	OnClick  func()
	Kind     ItemKind
	Checked  bool
	Group    string
	Accel    string
	Mnemonic rune
	Items    []MenuItem
	// OnOpen runs as the row's submenu opens, before it shows: a
	// DBusMenu's AboutToShow.
	OnOpen   func()
	Icon     *Icon
	Disabled bool
}

// inert reports whether the row paints in the disabled ink: explicitly
// disabled, or with neither an action nor a submenu.
func (it MenuItem) inert() bool {
	return !it.Enabled() || (it.Run() == nil && len(it.Items) == 0)
}

// Enabled reports whether the row takes input: not Disabled, and its
// action, if any, enabled.
func (it MenuItem) Enabled() bool {
	return !it.Disabled && (it.Action == nil || it.Action.Enabled())
}

// IsChecked reports a check or radio row's state: its Checkable
// action's when bound to one, else Checked.
func (it MenuItem) IsChecked() bool {
	if c, ok := it.Action.(Checkable); ok {
		return c.Checked()
	}
	return it.Checked
}

// Run returns the row's activation: OnClick, else its action's
// Activate, nil for neither.
func (it MenuItem) Run() func() {
	if it.OnClick != nil {
		return it.OnClick
	}
	if it.Action != nil {
		return it.Action.Activate
	}
	return nil
}

// ActionItem is a menu row activating a.
func ActionItem(label string, a Activatable) MenuItem {
	return MenuItem{Label: label, Action: a}
}

// CheckItem is a check row showing and flipping c, such as
// Toggle(action).
func CheckItem(label string, c Checkable) MenuItem {
	return MenuItem{Label: label, Action: c, Kind: ItemCheck}
}

// RadioItem is a radio row selecting c, such as action.Target(value).
func RadioItem(label string, c Checkable) MenuItem {
	return MenuItem{Label: label, Action: c, Kind: ItemRadio}
}

// MenuSeparator returns a separator item.
func MenuSeparator() MenuItem { return MenuItem{Kind: ItemSeparator} }

// Menu is a vertical action list for popups and context menus: hovered
// row highlight, pointer or keyboard activation (arrows move, Enter
// activates, Esc dismisses, Right opens a submenu), check and radio
// rows, accelerator labels, per-row Alt-letter mnemonics, and nested
// submenus through OnSubmenu.
//
// It styles as GTK's menu popup: the `popover.menu` card, a
// `contents` node padding the rows, and one `modelbutton` per row (a
// `separator` for ItemSeparator) — the hovered row :hover, inert rows
// :disabled, check and radio rows :checked while on.
type Menu struct {
	node
	face   render.Font
	sizePx float64
	dir    Direction
	// labelsDir is the direction the first strong character of the labels
	// asks for, resolved with the items.
	labelsDir Direction
	items     []MenuItem
	hovered   int
	// keyed marks a highlight the keyboard made: a pointer that is
	// over no row (the popup's shadow gutter, a separator, outside)
	// does not take it away - only pointing at a row does. A
	// compositor reports such pointer events on its own when a popup
	// maps under a resting cursor, which must not undo arrow-key
	// navigation.
	keyed     bool
	itemH     int
	OnDismiss func()
	// OnSubmenu fires when a row with nested Items is activated; the
	// host opens a child popup for it beside the parent row.
	OnSubmenu func(index int, items []MenuItem)
	// OnHover fires when the pointer moves onto another row, with its
	// index: a nested menu opens the row's submenu, or closes the one
	// a sibling had open, on hover as GTK's does.
	OnHover func(index int)

	// AccelLabel, when set, formats each row's Accel for display (a
	// symbol form, a localized one); the binding itself is untouched.
	AccelLabel func(accel string) string

	// contents pads the rows (`popover.menu > contents`); rows are the
	// per-item nodes under it.
	contents stylePart
	rows     []menuRow
	// openRow is the row whose submenu is open, -1 for none.
	openRow int
	// dispatch runs an activation that reaches a row directly as its
	// host runs one the menu takes itself; nil runs it as it is.
	dispatch func(activate func())

	// mnemonics maps each row's lowercased Alt-letter to its row index;
	// mnemRunes holds the letter's rune index in the row's label (-1
	// when the row has no mnemonic). Resolved once at construction.
	mnemonics map[rune]int
	mnemRunes []int
	// showMnemonics underlines the Alt-letters: in a menu the keyboard
	// opened, or once Alt is pressed in it (GTK's auto-mnemonics);
	// they work either way.
	showMnemonics bool
}

// menuDisabledAlpha fades a disabled row's text.
const menuDisabledAlpha = 0.5

// menuIndicatorPx is a check or radio row's indicator, at the start of
// the menuIndicatorColumn those rows keep; menuIndicatorRadius rounds a
// check's box and menuRadioInset insets a radio's dot, all at scale 1.
const (
	menuIndicatorPx     = 14
	menuIndicatorColumn = 18
	menuIndicatorRadius = 3
	menuRadioInset      = 2
)

// paintMenuIndicator draws a check or radio row's indicator in box: a
// ring of the muted ink around the surface while off, so an unchecked
// row still reads as a checkbox (the theme's Border, a translucent
// hairline, all but vanishes at this size), and accent-filled with its
// tick or dot while on; faded when the row is disabled.
func paintMenuIndicator(cv *render.Canvas, kind ItemKind, on, enabled bool, box render.Rect) {
	t := Current()
	radius := t.Px(menuIndicatorRadius)
	if kind == ItemRadio {
		radius = box.W / 2
	}
	fill, ring, mark := t.Bg, t.DisabledText(), t.OnAccent
	if on {
		fill, ring = t.Accent, t.Accent
	}
	if !enabled {
		fill, ring, mark = scaleAlpha(fill, menuDisabledAlpha), scaleAlpha(ring, menuDisabledAlpha), scaleAlpha(mark, menuDisabledAlpha)
	}
	cv.RoundedRect(box, radius, fill)
	cv.RoundedBorder(box, render.UniformCorners(radius), render.UniformInsets(t.Px(checkRing)), ring)
	if !on {
		return
	}
	if kind == ItemRadio {
		d := max(box.W/2-t.Px(menuRadioInset), t.Px(menuRadioInset))
		cv.RoundedRect(render.Rect{X: box.X + (box.W-d)/2, Y: box.Y + (box.H-d)/2, W: d, H: d}, d/2, mark)
		return
	}
	drawCheckMark(cv, box, false, mark)
}

// SetMnemonicsVisible underlines the rows' Alt-letters, as a menu the
// keyboard opened shows them; a menu the pointer opened hides them
// until Alt is pressed.
func (m *Menu) SetMnemonicsVisible(on bool) {
	if on == m.showMnemonics {
		return
	}
	m.showMnemonics = on
	m.Invalidate()
}

// menuRow is one row node of a menu: a `modelbutton` (or a
// `separator`), hovered by the menu's model, never laid out on its
// own. Assistive technology reads it as the menu's entry i.
type menuRow struct {
	stylePart
	menu    *Menu
	i       int
	kind    ItemKind
	hovered bool
	// shows is what the row was last told to show.
	shows menuFace
}

// menuFace is what a row shows of its item: of a submenu, that there is one.
type menuFace struct {
	label, accel     string
	kind             ItemKind
	mnemonic         rune
	icon             *Icon
	checked, submenu bool
	enabled, inert   bool
}

func (it MenuItem) face() menuFace {
	return menuFace{
		label: it.Label, accel: it.Accel, kind: it.Kind, mnemonic: it.Mnemonic, icon: it.Icon,
		checked: (it.Kind == ItemCheck || it.Kind == ItemRadio) && it.IsChecked(), submenu: len(it.Items) > 0,
		enabled: it.Enabled(), inert: it.inert(),
	}
}

// sameMenu reports whether two trees of items show alike at every level.
func sameMenu(a, b []MenuItem) bool {
	return slices.EqualFunc(a, b, func(a, b MenuItem) bool { return a.face() == b.face() && sameMenu(a.Items, b.Items) })
}

func (r *menuRow) item() *MenuItem { return &r.menu.items[r.i] }

// Role implements Roleer.
func (r *menuRow) Role() Role {
	switch r.kind {
	case ItemCheck:
		return RoleCheckMenuItem
	case ItemRadio:
		return RoleRadioMenuItem
	case ItemSeparator:
		return RoleSeparator
	case ItemHeader:
		return RoleLabel
	}
	return RoleMenuItem
}

func (r *menuRow) a11yName() string { return r.item().Label }

func (r *menuRow) a11yContent(st A11yState) A11yState {
	it := r.item()
	switch r.kind {
	case ItemSeparator, ItemHeader:
		st.Text, st.Enabled = it.Label, IsEnabled(r.menu)
		return st
	case ItemCheck, ItemRadio:
		st.Checked = it.IsChecked()
	}
	if len(it.Items) > 0 {
		st.Expansion = ExpansionOf(r.menu.openRow == r.i)
	}
	return st
}

// ClickAt implements Clicker for assistive technology: the router never
// hits a row, whose clicks are the menu's.
func (r *menuRow) ClickAt(Point) {
	click := func() {
		if IsEnabled(r.menu) && r.menu.selectable(r.i) {
			r.menu.clickRow(r.i)
		}
	}
	if r.menu.dispatch != nil {
		r.menu.dispatch(click)
		return
	}
	click()
}

// NewMenu returns a menu showing items, painted with tf.
// tf.Font may be a render.Chain for mixed-script fallback. A nil tf.Font
// panics here (see requireFace) instead of failing later, in shaping.
func NewMenu(tf TextFace, items ...MenuItem) *Menu {
	face, sizePx := tf.Font, tf.Px
	face = requireFace("widget.NewMenu", face)
	rows, runes := resolveMnemonics(items)
	m := &Menu{
		face:      face,
		sizePx:    sizePx,
		items:     items,
		labelsDir: labelsDirection(items),
		hovered:   -1,
		openRow:   -1,
		itemH:     face.Shape("lg", sizePx).LineHeight() + atScale(menuRowLead),
		mnemonics: rows,
		mnemRunes: runes,
	}
	m.SetElement("popover")
	m.AddClass("menu")
	m.contents.SetElement("contents")
	m.buildRows()
	return m
}

// SetItems replaces the rows in place - a live model update that
// keeps the menu (and its popover) open; the hovered row stays when it
// still exists. Items that show what the rows do already, with the same
// Icons, only replace what the rows run.
func (m *Menu) SetItems(items ...MenuItem) {
	if m.showsItems(items) {
		m.items = items
		return
	}
	m.items, m.labelsDir = items, labelsDirection(items)
	m.mnemonics, m.mnemRunes = resolveMnemonics(items)
	if m.hovered >= len(items) || m.hovered >= 0 && !m.selectable(m.hovered) {
		m.hovered = -1
	}
	m.buildRows()
	m.InvalidateLayout()
}

// showsItems reports whether the rows show items already.
func (m *Menu) showsItems(items []MenuItem) bool {
	if len(items) != len(m.items) {
		return false
	}
	for i := range items {
		if items[i].face() != m.rows[i].shows {
			return false
		}
	}
	return true
}

// accelText is a row's accelerator as displayed.
func (m *Menu) accelText(it MenuItem) string {
	if it.Accel == "" || m.AccelLabel == nil {
		return it.Accel
	}
	return m.AccelLabel(it.Accel)
}

// buildRows creates the row nodes over the current items and links
// them below the contents. A live update keeps the nodes that fit, so a
// row stays the same object to assistive technology.
func (m *Menu) buildRows() {
	if m.rowsFit() {
		m.rows = m.rows[:len(m.items)]
	} else {
		m.rows = make([]menuRow, len(m.items))
	}
	kids := make([]Widget, len(m.items))
	for i := range m.items {
		m.rows[i].menu, m.rows[i].i, m.rows[i].kind = m, i, m.items[i].Kind
		if m.items[i].Kind == ItemSeparator {
			m.rows[i].SetElement("separator")
		} else {
			m.rows[i].SetElement("modelbutton")
		}
		kids[i] = &m.rows[i]
	}
	setParents(m, &m.contents)
	setParents(&m.contents, kids...)
	m.syncRowStates()
	m.syncHovered()
}

// rowsFit reports whether the row nodes there are can stand for the
// items: one for each, of its kind, since an accessible object keeps its
// role and interfaces for life.
func (m *Menu) rowsFit() bool {
	if len(m.items) > len(m.rows) {
		return false
	}
	for i := range m.items {
		if m.items[i].Kind != m.rows[i].kind {
			return false
		}
	}
	return true
}

// syncRowStates mirrors the items into the row nodes: inert rows are
// :disabled, check and radio rows :checked while on.
func (m *Menu) syncRowStates() {
	for i := range m.items {
		face := m.items[i].face()
		m.rows[i].shows = face
		m.rows[i].SetEnabled(!face.inert)
		m.rows[i].SetState(StateChecked, face.checked)
	}
}

// syncHovered mirrors the hovered row index into the row nodes'
// :hover.
func (m *Menu) syncHovered() {
	for i := range m.rows {
		on := i == m.hovered && m.selectable(i)
		if m.rows[i].hovered != on {
			m.rows[i].hovered = on
			m.rows[i].invalidateState(style.Hover)
		}
	}
}

// SetDirection selects the base paragraph direction the row labels
// resolve and lay out with, and the menu's reading direction
// (ReadingDirection): DirectionAuto (the default) reads it off each
// label's first strong character, and a right-to-left label hugs the
// row's right edge. Changing the direction invalidates.
func (m *Menu) SetDirection(d Direction) {
	if m.dir == d {
		return
	}
	m.dir = d
	m.Invalidate()
}

// Direction returns the base paragraph direction the labels resolve
// with.
func (m *Menu) Direction() Direction { return m.dir }

// ReadingDirection is the way the menu's rows read, never DirectionAuto:
// the CSS direction where one is declared, else the one set, else the one
// the first strong character among the labels asks for. A right-to-left
// menu mirrors its rows, and its submenus lie to the left.
func (m *Menu) ReadingDirection() Direction {
	if d, ok := cssDirection(m.style(m)); ok {
		return d
	}
	if m.dir != DirectionAuto {
		return m.dir
	}
	return m.labelsDir
}

func labelsDirection(items []MenuItem) Direction {
	labels := make([]string, len(items))
	for i := range items {
		labels[i] = items[i].Label
	}
	if text.RTL(strings.Join(labels, " "), DirectionAuto) {
		return DirectionRTL
	}
	return DirectionLTR
}

// into and back are the keys that open the hovered row's submenu and
// return from one: along the reading direction and against it.
func (m *Menu) into() KeyAction {
	if m.ReadingDirection() == DirectionRTL {
		return KeyLeft
	}
	return KeyRight
}

func (m *Menu) back() KeyAction {
	if m.ReadingDirection() == DirectionRTL {
		return KeyRight
	}
	return KeyLeft
}

// resolveMnemonics assigns each row its Alt-letter: explicit Mnemonic
// letters first (first declaration wins; duplicates drop with a Debug
// log and the losing row keeps no mnemonic at all), then the first
// label letter no earlier row claimed. Separators never take one.
func resolveMnemonics(items []MenuItem) (rows map[rune]int, runes []int) {
	rows = make(map[rune]int)
	runes = make([]int, len(items))
	explicit := make([]bool, len(items))
	for i := range items {
		runes[i] = -1
	}
	claim := func(letter rune, i int) {
		rows[letter] = i
		runes[i] = strings.IndexRune(strings.ToLower(items[i].Label), letter)
	}
	for i, it := range items {
		if it.Mnemonic == 0 || it.Kind == ItemSeparator || it.Kind == ItemHeader || !it.Enabled() {
			continue
		}
		explicit[i] = true
		letter := unicode.ToLower(it.Mnemonic)
		if _, taken := rows[letter]; taken {
			logutil.L().Debug("menu mnemonic drop: '" + string(letter) + "' on \"" + it.Label + "\" duplicates an earlier row")
			continue
		}
		claim(letter, i)
	}
	for i, it := range items {
		if runes[i] >= 0 || explicit[i] || it.Kind == ItemSeparator || it.Kind == ItemHeader || !it.Enabled() || it.Label == "" {
			continue
		}
		for _, r := range strings.ToLower(it.Label) {
			if _, taken := rows[r]; taken || !unicode.IsLetter(r) {
				continue
			}
			claim(r, i)
			break
		}
	}
	return rows, runes
}

// Measure wants the widest row (label plus indicator, accelerator,
// and submenu arrow) plus the row and contents padding, and one band
// per item — the bands sized by the styled modelbuttons, as the list
// sizes rows.
func (m *Menu) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := m.measureHit(axis, forSize); ok {
		return sz
	}
	th := lengths()
	w := 0
	slot := m.iconSlot()
	for i, it := range m.items {
		rv := m.rows[i].style(&m.rows[i])
		pad := boxOf(rv, menuRowPad(th)).outer()
		row := m.face.Shape(it.Label, m.sizePx).Advance() + float64(slot)
		if it.Kind == ItemCheck || it.Kind == ItemRadio {
			row += float64(th.Px(menuIndicatorColumn))
		}
		if acc := m.accelText(it); acc != "" {
			row += m.accelShape(acc).Advance() + float64(th.Px(menuAccelGap))
		}
		if len(it.Items) > 0 {
			row += float64(th.Px(menuArrowW))
		}
		if adv := int(row+0.5) + pad.Left + pad.Right; adv > w {
			w = adv
		}
	}
	cv := m.contents.style(&m.contents)
	co := boxOf(cv, menuContentsPad(th)).outer()
	v := m.style(m)
	rows := m.rowTop(len(m.items), m.bandH())
	return m.measureStore(axis, forSize, measureBox(v, boxOf(v, render.Insets{}), axis, forSize, func(axis Axis, forSize int) Sizes {
		h := rows + co.Top + co.Bottom
		return FixedSizes(Size{W: w + co.Left + co.Right, H: h}.Along(axis))
	}))
}

// Arrange takes the menu's margin off r: its bounds are its card.
func (m *Menu) Arrange(r render.Rect) {
	m.node.Arrange(boxOf(m.style(m), render.Insets{}).margin.Shrink(r))
}

// menuContentsPad is the unstyled row inset each side at t's scale.
func menuContentsPad(t *Theme) render.Insets { return render.UniformInsets(t.Px(4)) }

// menuRowPad is the unstyled label inset inside a row at t's scale.
func menuRowPad(t *Theme) render.Insets {
	return t.InsetsPx(render.Insets{Top: 6, Right: 8, Bottom: 6, Left: 8})
}

// menuRowText is a row's least text height, the 20px line box rows
// lay out at, and menuRowLead what a row's line band adds to its text's
// line height, at scale 1.
const (
	menuRowText = 20
	menuRowLead = 12
)

// menuRowGap is the gap below every row, none: the rows stack, each
// hover filling its own band; menuSeparatorBand is a separator row's
// band, its 1px rule centered 4px from the rows either side, at scale
// 1.
const (
	menuRowGap        = 0
	menuSeparatorBand = 9
)

// menuAccelGap is the gap before a row's shortcut, menuArrowW the room
// a submenu's arrow takes, menuEndPad the inset of a row's shortcut
// from its end, menuArrowInset of the arrow's centre, menuArrowHalf the
// arrow's half size and menuIconGap the gap after the icon slot, at
// scale 1.
const (
	menuAccelGap   = 16
	menuArrowW     = 16
	menuEndPad     = 4
	menuArrowInset = 8
	menuArrowHalf  = 4
	menuIconGap    = 8
	menuUnderline  = 2
)

// bandH is the laid-out band of an item row: the styled modelbuttons'
// floor (min-height plus vertical padding) over the theme's line band.
func (m *Menu) bandH() int {
	th := lengths()
	h := m.itemH - th.Px(2)
	for i := range m.rows {
		if m.items[i].Kind == ItemSeparator {
			continue
		}
		rv := m.rows[i].style(&m.rows[i])
		pad := boxOf(rv, menuRowPad(th)).outer()
		h = max(h, picki(rv, style.PropMinHeight, th.Px(menuRowText))+pad.Top+pad.Bottom)
	}
	return h
}

// iconSlot is the width every row reserves for icons: the widest
// row icon's natural width plus a gap, or zero when no row has one.
func (m *Menu) iconSlot() int {
	w := 0
	for _, it := range m.items {
		if it.Icon != nil {
			w = max(w, SizeWithin(it.Icon, Size{W: m.itemH * 4, H: m.itemH}).W)
		}
	}
	if w == 0 {
		return 0
	}
	return w + atScale(menuIconGap)
}

// selectable reports whether keyboard motion may land on row i.
func (m *Menu) selectable(i int) bool {
	return i >= 0 && i < len(m.items) && m.items[i].Kind != ItemSeparator && m.items[i].Kind != ItemHeader && m.items[i].Enabled()
}

// nextSelectable returns the nearest selectable row at or after i in
// the given direction, wrapping once.
func (m *Menu) nextSelectable(i, dir int) int {
	n := len(m.items)
	for range n {
		i = (i + dir + n) % n
		if m.selectable(i) {
			return i
		}
	}
	return -1
}

// Paint draws the menu through its nodes — the `popover.menu` card,
// the `contents` inset, and each row (the hovered one :hover, its
// background and label color from the cascade), with item indicators,
// accelerator labels, and submenu arrows. A right-to-left menu mirrors
// its rows whole. In a left-to-right one a right-to-left label shapes
// reordered and hugs the row's right edge, and the check/radio
// indicators, accelerators, and submenu arrows keep their positions.
func (m *Menu) Paint(cv *render.Canvas) {
	t := Current()
	v := m.style(m)
	radii := radiusOr(v, t.Radius)
	fx := pushEffects(cv, v, m.bounds, radii)
	cv = fx.cv
	paintBoxBehind(cv, v, m.bounds, radii, borderOf(v), pickc(0, v, style.PropBackgroundColor, t.Surface))
	paintOutline(cv, v, m.bounds, radii)
	fx.pop()

	cw := m.contents.style(&m.contents)
	_, inside := boxRects(m.cardBox(), m.bounds)
	_, rowsRect := boxRects(boxOf(cw, menuContentsPad(t)), inside)
	ArrangeOwn(&m.contents, rowsRect)
	cradii := radiusOr(cw, 0)
	cfx := pushEffects(cv, cw, rowsRect, cradii)
	paintBoxBehind(cfx.cv, cw, rowsRect, cradii, borderOf(cw), pickc(0, cw, style.PropBackgroundColor, 0))
	cfx.pop()

	lineH := m.face.Shape("lg", m.sizePx).LineHeight()
	slot := m.iconSlot()
	itemBand := m.bandH()
	rtl, labelDir, arrow := m.ReadingDirection() == DirectionRTL, m.dir, 0.0
	if rtl {
		labelDir, arrow = DirectionRTL, math.Pi
	}
	y := rowsRect.Y
	for i, it := range m.items {
		band := m.band(i, itemBand)
		slotRect := render.Rect{X: rowsRect.X, Y: y, W: rowsRect.W, H: band}
		y += band + menuRowGap
		rp := &m.rows[i]
		rv := rp.style(rp)
		pad := boxOf(rv, menuRowPad(t))
		_, rowContent := boxRects(pad, slotRect)
		row := pad.margin.Shrink(slotRect)
		ArrangeOwn(rp, row)
		rradii := radiusOr(rv, t.Radius)
		rfx := pushEffects(cv, rv, row, rradii)
		var hoverBg render.Color
		if i == m.hovered && m.selectable(i) {
			hoverBg = t.MutedColor()
		}
		paintBoxBehind(rfx.cv, rv, row, rradii, borderOf(rv), pickc(0, rv, style.PropBackgroundColor, hoverBg))
		rfx.pop()
		if it.Kind == ItemSeparator {
			y := row.Y + row.H/2
			cv.Line(inside.X, y, inside.X+inside.W, y, t.Px(sepThickness), t.Border)
			continue
		}
		place := func(x, w int) int {
			if rtl {
				return 2*rowContent.X + rowContent.W - x - w
			}
			return x
		}
		x := rowContent.X
		if it.Kind == ItemCheck || it.Kind == ItemRadio {
			ind := t.Px(menuIndicatorPx)
			paintMenuIndicator(cv, it.Kind, it.IsChecked(), !it.inert() && IsEnabled(m), render.Rect{X: place(x, ind), Y: row.Y + (row.H-ind)/2, W: ind, H: ind})
			x += t.Px(menuIndicatorColumn)
		}
		if it.Icon != nil {
			// The icon hangs off the menu for invalidation (a theme
			// switch re-resolves it) and paints centered in its slot.
			setParents(m, it.Icon)
			sz := SizeWithin(it.Icon, Size{W: slot, H: row.H})
			ArrangeOwn(it.Icon, render.Rect{X: place(x, sz.W), Y: row.Y + (row.H-sz.H)/2, W: sz.W, H: sz.H})
			PaintChild(cv, it.Icon)
		}
		x += slot
		col := pickc(0, rv, style.PropColor, t.Text)
		switch {
		case it.Kind == ItemHeader:
			col = t.DisabledText() // the muted ink (TextMuted when set)
		case it.inert() || !IsEnabled(m):
			col = scaleAlpha(col, menuDisabledAlpha)
		}
		baseline := row.Y + (row.H-lineH)/2 + int(m.face.Shape("lg", m.sizePx).Ascent()+0.5)
		sh := m.face.ShapeDir(it.Label, m.sizePx, labelDir)
		if rtl {
			x = place(x, int(sh.Advance()+0.5))
		} else if text.RTL(it.Label, labelDir) {
			// A right-to-left label reads from the row's right edge;
			// keep clear of the accelerator and submenu arrow.
			x = rowContent.X + rowContent.W - t.Px(menuEndPad) - int(sh.Advance()+0.5)
			if acc := m.accelText(it); acc != "" {
				x -= int(m.accelShape(acc).Advance()+0.5) + t.Px(menuAccelGap)
			}
			if len(it.Items) > 0 {
				x -= t.Px(menuArrowW)
			}
		}
		m.face.Draw(cv, sh, x, baseline, col)
		if ri := m.mnemRunes[i]; ri >= 0 && m.showMnemonics {
			// The mnemonic underline: a strip under the claimed letter,
			// the same 2px underline idiom the composing and link ranges
			// use.
			x0 := x + int(sh.CaretX(ri)+0.5)
			x1 := x + int(sh.CaretX(ri+1)+0.5)
			cv.FillRect(render.Rect{X: x0, Y: baseline + t.Px(menuUnderline), W: max(x1-x0, 1), H: t.Px(menuUnderline)}, col)
		}
		if acc := m.accelText(it); acc != "" {
			sh := m.accelShape(acc)
			aw := int(sh.Advance() + 0.5)
			m.face.Draw(cv, sh, place(rowContent.X+rowContent.W-t.Px(menuEndPad)-aw, aw), baseline, t.TextMuted)
		}
		if len(it.Items) > 0 {
			strokeChevron(cv, place(rowContent.X+rowContent.W-t.Px(menuArrowInset), 0), row.Y+row.H/2, t.Px(menuArrowHalf), arrow, t.TextMuted)
		}
	}
}

// menuAccelPx is a shortcut's text size, a step under the label's, at
// scale 1.
const menuAccelPx = 12

// accelShape is a row's shortcut, shaped at its smaller size.
func (m *Menu) accelShape(acc string) *render.ShapedText {
	return m.face.Shape(acc, lengths().PxF(menuAccelPx))
}

// Role implements Roleer.
func (m *Menu) Role() Role { return RoleMenu }

// AppendAccessibleChildren implements AccessibleParent: the rows, which
// the menu paints itself.
func (m *Menu) AppendAccessibleChildren(buf []Widget) []Widget {
	for i := range m.rows {
		buf = append(buf, &m.rows[i])
	}
	return buf
}

// AccessibleFocus implements AccessibleFocuser: the highlighted row.
func (m *Menu) AccessibleFocus() Widget {
	if m.selectable(m.hovered) {
		return &m.rows[m.hovered]
	}
	return m
}

// OpenRow is the row whose submenu is open, -1 for none.
func (m *Menu) OpenRow() int { return m.openRow }

// SubmenuOpened records that the host opened row's submenu, which the
// row reads as until SubmenuClosed.
func (m *Menu) SubmenuOpened(row int) { m.markOpenRow(row) }

// SubmenuClosed records that no submenu is open any more.
func (m *Menu) SubmenuClosed() { m.markOpenRow(-1) }

func (m *Menu) markOpenRow(row int) {
	if m.openRow != row {
		m.openRow = row
		MarkA11yChanged()
	}
}

// HitTest returns the menu when p is inside its bounds.
func (m *Menu) HitTest(p Point) Widget { return m.HitLeaf(m, p) }

// SetHovered clears row hover when the pointer leaves the menu.
func (m *Menu) SetHovered(on bool) {
	if !on && m.hovered != -1 && !m.keyed {
		m.hovered = -1
		m.invalidateState(style.Hover)
		m.syncHovered()
	}
}

// HoverMove tracks the hovered row as the pointer moves inside.
// Disabled menus highlight nothing.
func (m *Menu) HoverMove(p Point) {
	if !IsEnabled(m) {
		return
	}
	i := m.itemAt(p)
	if i < 0 && m.keyed {
		return
	}
	if i >= 0 {
		m.keyed = false
	}
	if i != m.hovered {
		m.moveHover(i)
		if i >= 0 && m.OnHover != nil {
			m.OnHover(i)
		}
	}
}

// RowBounds is row i's rect in the menu's coordinates: where a
// submenu anchors beside it. Empty for an index out of range.
func (m *Menu) RowBounds(i int) render.Rect {
	if i < 0 || i >= len(m.items) {
		return render.Rect{}
	}
	in, itemBand := m.contentsInset(), m.bandH()
	return render.Rect{X: m.bounds.X, Y: m.bounds.Y + in.Top + m.rowTop(i, itemBand), W: m.bounds.W, H: m.band(i, itemBand)}
}

// Items returns the menu's rows.
func (m *Menu) Items() []MenuItem { return m.items }

// cardBox is the menu's own box around its contents, the margin left
// out, which Arrange took off its bounds.
func (m *Menu) cardBox() cssInsets {
	box := boxOf(m.style(m), render.Insets{})
	box.margin = render.Insets{}
	return box
}

// contentsInset is the row area's inset inside the menu's bounds: the
// menu's own box (its border, say), then the contents node's (the 4px
// pad unstyled) - where Paint places the rows.
func (m *Menu) contentsInset() render.Insets {
	own := m.cardBox().outer()
	in := boxOf(m.contents.style(&m.contents), menuContentsPad(lengths())).outer()
	return render.Insets{Top: own.Top + in.Top, Right: own.Right + in.Right, Bottom: own.Bottom + in.Bottom, Left: own.Left + in.Left}
}

// band is row i's band: itemBand for an item, menuSeparatorBand for
// a separator.
func (m *Menu) band(i, itemBand int) int {
	if m.items[i].Kind == ItemSeparator {
		return atScale(menuSeparatorBand)
	}
	return itemBand
}

// rowTop is row i's offset below the row area's top: the bands and
// gaps of the rows above it. Row len(items) is the area's height.
func (m *Menu) rowTop(i, itemBand int) int {
	y := 0
	for j := range i {
		y += m.band(j, itemBand) + menuRowGap
	}
	return y
}

// itemAt maps a root-space point to an item index, -1 outside.
func (m *Menu) itemAt(p Point) int {
	if p.X < m.bounds.X || p.X >= m.bounds.X+m.bounds.W {
		return -1
	}
	dy, itemBand := p.Y-m.bounds.Y-m.contentsInset().Top, m.bandH()
	if dy < 0 {
		return -1
	}
	top := 0
	for i := range m.items {
		top += m.band(i, itemBand) + menuRowGap
		if dy < top {
			return i
		}
	}
	return -1
}

// ClickAt activates the clicked row (or opens its submenu) and
// dismisses the menu. A disabled menu neither fires nor dismisses.
func (m *Menu) ClickAt(p Point) {
	if !IsEnabled(m) {
		return
	}
	i := m.itemAt(p)
	if i < 0 {
		m.dismiss()
		return
	}
	m.clickRow(i)
}

func (m *Menu) clickRow(i int) {
	m.moveHover(i)
	m.activate(i)
}

// moveHover moves the highlight to row i and mirrors it into the row
// nodes' :hover.
func (m *Menu) moveHover(i int) {
	if i == m.hovered {
		return
	}
	m.hovered = i
	m.syncHovered()
	m.Invalidate()
}

// activate runs row i's action: submenus open through OnSubmenu,
// checkboxes and radios flip with radio-group exclusivity, plain
// actions fire and dismiss, and rows with no action do nothing.
func (m *Menu) activate(i int) {
	item := m.items[i]
	run := item.Run()
	switch {
	case item.Kind == ItemSeparator, !item.Enabled():
		return
	case len(item.Items) > 0:
		if m.OnSubmenu != nil {
			m.OnSubmenu(i, item.Items)
		}
		return
	case run == nil:
		return
	case item.Action != nil:
	case item.Kind == ItemCheck:
		m.items[i].Checked = !m.items[i].Checked
		m.syncRowStates()
		m.Invalidate()
	case item.Kind == ItemRadio:
		for j := range m.items {
			if m.items[j].Kind == ItemRadio && m.items[j].Group == item.Group {
				m.items[j].Checked = false
			}
		}
		m.items[i].Checked = true
		m.syncRowStates()
		m.Invalidate()
	}
	m.dismiss()
	run()
	if item.Action != nil {
		m.syncRowStates()
		m.Invalidate()
	}
}

// step moves the hover to the next selectable row in dir without
// wrapping, stopping at the ends (pinned clamping).
func (m *Menu) step(dir int) {
	i := m.hovered
	for {
		i += dir
		if i < 0 || i >= len(m.items) {
			return
		}
		if m.selectable(i) {
			m.moveHover(i)
			return
		}
	}
}

// KeyAction implements KeyActionHandler: arrows move the hovered row
// (clamped at the ends - pinned), Home/End jump, Enter activates, Esc
// and Left dismiss, Right opens a submenu, Left and Right changing
// places in a right-to-left menu. A disabled menu ignores keys outright.
func (m *Menu) KeyAction(a KeyAction, mods Mods) {
	if !IsEnabled(m) {
		return
	}
	switch a {
	case KeyDown, KeyUp, KeyHome, KeyEnd:
		m.keyed = true
	}
	switch a {
	case KeyDown:
		if m.hovered < 0 {
			m.moveHover(m.nextSelectable(-1, 1))
			return
		}
		m.step(1)
	case KeyUp:
		if m.hovered < 0 {
			m.moveHover(m.nextSelectable(len(m.items), -1))
			return
		}
		m.step(-1)
	case KeyHome:
		m.moveHover(m.nextSelectable(-1, 1))
	case KeyEnd:
		m.moveHover(m.nextSelectable(len(m.items), -1))
	case KeyEnter:
		if m.hovered >= 0 {
			m.activate(m.hovered)
		}
	case KeyDismiss, m.back():
		m.dismiss()
	case m.into():
		if m.selectable(m.hovered) && len(m.items[m.hovered].Items) > 0 && m.OnSubmenu != nil {
			m.OnSubmenu(m.hovered, m.items[m.hovered].Items)
		}
	}
}

// dismiss tears the menu down; the host closes its popup.
func (m *Menu) dismiss() {
	if m.OnDismiss != nil {
		m.OnDismiss()
	}
}

// ActivateMnemonic activates the row whose mnemonic letter matches sym
// (case-insensitive) — the Alt+letter route while the menu is open —
// and reports whether one fired. A submenu row opens its submenu;
// arrow navigation and Esc are untouched (they arrive as KeyActions,
// never through here).
func (m *Menu) ActivateMnemonic(sym xkb.Keysym) bool {
	if !IsEnabled(m) {
		return false
	}
	i, ok := m.mnemonics[unicode.ToLower(intconv.Clamp[int32](sym))]
	if !ok {
		return false
	}
	m.moveHover(i)
	m.activate(i)
	return true
}

// RawKey implements RawKeyHandler: Alt+letter (no ctrl) activates the
// matching row mnemonic; every other raw key is not the menu's.
func (m *Menu) RawKey(code uint32, mods Mods, sym xkb.Keysym) bool {
	if sym == xkb.KeyAltL || sym == xkb.KeyAltR {
		m.SetMnemonicsVisible(true)
		return true
	}
	if mods&ModAlt != 0 && mods&ModCtrl == 0 {
		return m.ActivateMnemonic(sym)
	}
	return false
}

// DragMove keeps hover tracking during presses. Disabled menus
// highlight nothing.
func (m *Menu) DragMove(p Point) {
	if !IsEnabled(m) {
		return
	}
	m.moveHover(m.itemAt(p))
}

// appendStyleKids is the contents, its row nodes, and the rows' icons
// (styleKids); the icons hang off the menu for theme-swap
// invalidation.
func (m *Menu) appendStyleKids(buf []Widget) []Widget {
	buf = append(buf, &m.contents)
	for i := range m.rows {
		buf = append(buf, &m.rows[i])
	}
	for _, it := range m.items {
		if it.Icon != nil {
			buf = append(buf, it.Icon)
		}
	}
	return buf
}

// CursorName is the hand over an activatable row.
func (m *Menu) CursorName() string {
	if m.hovered >= 0 {
		return xcursor.ShapePointer
	}
	return ""
}

func (m *Menu) hoverState() style.State { return stateIf(m.hovered >= 0, style.Hover) }

func (r *menuRow) hoverState() style.State { return stateIf(r.hovered, style.Hover) }

func (m *Menu) elementName() (Widget, string) { return m, "menu" }
