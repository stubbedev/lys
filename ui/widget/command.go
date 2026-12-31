package widget

import (
	"slices"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/text"
)

// CommandItem is one entry of a Command.
type CommandItem struct {
	// Label is the text shown and matched.
	Label string
	// Detail is a quiet line under the label, "" for none.
	Detail string
	// Keywords are extra terms the search matches the item by.
	Keywords []string
	// Shortcut is the keys shown at the row's end, display only.
	Shortcut string
	// Icon leads the row; nil shows none.
	Icon Widget
	// Trailing ends the row, after the shortcut; nil shows none.
	Trailing Widget
	// Check is whether the item shows as chosen, at the row's very end.
	Check CommandCheck
	// OnSelect runs when the item is picked.
	OnSelect func()
	// Disabled shows the item without letting it be picked.
	Disabled bool
}

// CommandCheck is whether an item is one of the chosen ones of its list:
// CommandNoCheck for an item of a list that chooses none.
type CommandCheck uint8

// The checks. An unchecked item keeps the room of the check.
const (
	CommandNoCheck CommandCheck = iota
	CommandUnchecked
	CommandChecked
)

// CommandCheckOf is the check of an item of a pick list, chosen or not.
func CommandCheckOf(chosen bool) CommandCheck {
	if chosen {
		return CommandChecked
	}
	return CommandUnchecked
}

// CommandGroup is a headed run of items; an empty heading shows none.
type CommandGroup struct {
	Heading string
	Items   []CommandItem
}

// commandRow is an item's row: a box that hovers, highlights and
// picks as a whole and leaves the focus in the search entry.
type commandRow struct {
	*Box
	c     *Command
	item  CommandItem
	group int
	score int
	// check is the slot of item.Check, nil without one.
	check *Box
}

// setCheck shows check, which an item that has one can change to the
// other.
func (r *commandRow) setCheck(check CommandCheck) {
	if r.item.Check == check {
		return
	}
	r.item.Check = check
	r.syncCheck()
}

func (r *commandRow) syncCheck() {
	r.check.Clear()
	if r.item.Check == CommandChecked {
		r.check.Append(NewSymbol(SymbolCheck, atScale(commandCheckSize)), true)
	}
}

// HitTest takes every press inside the row.
func (r *commandRow) HitTest(p Point) Widget { return r.HitLeaf(r, p) }

// SetHovered implements HoverSetter: a hovered row takes the highlight.
func (r *commandRow) SetHovered(on bool) {
	if on && !r.item.Disabled {
		r.c.moveHighlight(slices.Index(r.c.shown, r))
	}
}

// ClickAt implements Clicker: a click picks the row.
func (r *commandRow) ClickAt(Point) {
	if !r.item.Disabled {
		r.c.moveHighlight(slices.Index(r.c.shown, r))
		r.c.pick()
	}
}

// Role implements Roleer.
func (r *commandRow) Role() Role { return RoleOption }

// AccessibleItem implements AccessibleItem.
func (r *commandRow) AccessibleItem() (position, of int) {
	return slices.Index(r.c.shown, r) + 1, len(r.c.shown)
}

func (r *commandRow) a11yName() string { return r.item.Label }

func (r *commandRow) a11yDescription() string { return r.item.Detail }

func (r *commandRow) a11yContent(st A11yState) A11yState {
	st.Selectable = true
	st.Checked = r.item.Check == CommandChecked
	return st
}

// commandListHeight caps the list, cmdk's max-h-[300px];
// commandSmallPx is a group heading's and a shortcut's text size;
// commandCheckSize is a check's side; all at scale 1.
const (
	commandListHeight = 300
	commandSmallPx    = 12
	commandCheckSize  = 16
)

// Command is a searchable list of actions: a search entry over grouped
// items that filters them fuzzily as the query is typed, ranking the
// best matches first within each group and the groups by their best,
// with an empty state when nothing matches. Up, Down, Home and End move
// the highlight while the entry keeps the focus; Enter or a click picks
// the highlighted item. A list built with NewCommandList has no search
// row: it takes the focus itself, moves the highlight on the same keys,
// picks on Enter or Space, and jumps by type-ahead on printable keys.
// It works inline or as a popover's or dialog's content. It styles as
// the `command` element: the .input row, .heading labels, .item rows
// (:selected while highlighted), .shortcut labels, .separator lines and
// the .empty label.
type Command struct {
	composite
	face render.Font
	// sizePx is the search's, the items' and the empty state's text size.
	sizePx float64
	// input is the search entry, nil for a list without a search row.
	input    *Entry
	column   *Box
	list     *Box
	scroll   *Scroll
	empty    *Label
	headings []*Label
	// separators are the lines between groups, as many as ever showed.
	separators []*Separator
	rows       []*commandRow
	shown      []*commandRow
	highlight  int
	// revealPending is a highlight set before the command first
	// painted, revealed by every Arrange until then: an opening popover
	// lays its list out at its natural height before the compositor
	// gives it the height it shows at.
	revealPending bool
	typeAhead     typeAhead
}

// NewCommand returns a command over groups whose search entry shows
// placeholder, its text painted with tf.
func NewCommand(tf TextFace, placeholder string, groups ...CommandGroup) *Command {
	face, sizePx := tf.Font, tf.Px
	c := &Command{face: requireFace("widget.NewCommand", face), sizePx: sizePx}
	c.input = NewEntry(TextFace{Font: c.face, Px: sizePx}, 0)
	c.input.SetPlaceholder(placeholder)
	c.input.OnChanged = func(string) { c.filter() }
	th := lengths()
	search := NewBox(Row, th.Px(8), 0)
	search.AddClass("input")
	search.SetPadding(render.Insets{Left: th.Px(12), Right: th.Px(12)})
	search.AppendAligned(NewSymbol(SymbolSearch, th.Px(16)), false, AlignCenter)
	search.Append(c.input, true)
	c.build(search, groups)
	return c
}

// NewCommandList returns a command over groups with no search row, its
// items painted with tf: a pick list, such as a dropdown's,
// that is its own focus target and reads in its trigger's size.
func NewCommandList(tf TextFace, groups ...CommandGroup) *Command {
	face, sizePx := tf.Font, tf.Px
	c := &Command{face: requireFace("widget.NewCommandList", face), sizePx: sizePx}
	c.build(nil, groups)
	return c
}

// build assembles the command under search, nil for none, over groups.
func (c *Command) build(search *Box, groups []CommandGroup) {
	c.typeAhead.bind(c)
	th := lengths()
	c.column, c.list = NewBox(Column, 0, 0), NewBox(Column, 0, th.Px(4))
	c.empty = NewLabel(TextFace{Font: c.face, Px: c.sizePx}, "No results found.", 0)
	c.empty.AddClass("empty")
	c.empty.SetAlignment(render.AlignCenter)
	c.scroll = NewScroll(c.list)
	c.scroll.VerticalOnly = true
	// A search palette holds cmdk's list height; a pick list is as tall
	// as its rows, scrolling only where its popover is held shorter.
	c.scroll.SetMaxContentHeight(0)
	if search != nil {
		c.scroll.SetMaxContentHeight(th.Px(commandListHeight))
		c.column.Append(search, false)
	}
	c.column.Append(c.scroll, true)
	c.initComposite(c, c.column)
	c.boxed = true
	c.highlight = -1
	c.SetGroups(groups...)
}

func (c *Command) elementName() (Widget, string) { return c, "command" }

// commandFace is what an item's row shows, but for whether its check is on.
type commandFace struct {
	label, detail, shortcut string
	icon, trailing          Widget
	checks, disabled        bool
}

func (it CommandItem) face() commandFace {
	return commandFace{it.Label, it.Detail, it.Shortcut, it.Icon, it.Trailing, it.Check != CommandNoCheck, it.Disabled}
}

// SetGroups replaces the groups and clears the query. An item that looks as
// one there was does, with the same Icon and Trailing widgets, keeps its row,
// and where the same rows show the highlight stays.
func (c *Command) SetGroups(groups ...CommandGroup) {
	kept := make(map[commandFace][]*commandRow, len(c.rows))
	for _, r := range c.rows {
		kept[r.item.face()] = append(kept[r.item.face()], r)
	}
	c.rows = nil
	for g, grp := range groups {
		if g == len(c.headings) {
			h := NewLabel(TextFace{Font: c.face, Px: lengths().PxF(commandSmallPx)}, "", 0)
			h.AddClass("heading")
			c.headings = append(c.headings, h)
		}
		c.headings[g].SetText(grp.Heading)
		for _, it := range grp.Items {
			face := it.face()
			if same := kept[face]; len(same) > 0 {
				kept[face] = same[1:]
				c.rows = append(c.rows, same[0].become(g, it))
			} else {
				c.rows = append(c.rows, c.newRow(g, it))
			}
		}
	}
	if c.input != nil {
		c.input.SetText("")
	}
	if c.show() {
		c.moveHighlight(c.firstEnabled(0, 1))
	}
}

// become has the row be of item it of group g, which looks as its own does.
func (r *commandRow) become(g int, it CommandItem) *commandRow {
	r.setCheck(it.Check)
	r.item, r.group = it, g
	return r
}

// newRow builds the row for item it of group g.
func (c *Command) newRow(g int, it CommandItem) *commandRow {
	th := lengths()
	r := &commandRow{Box: NewBox(Row, th.Px(8), 0), c: c, item: it, group: g}
	r.AddClass("item")
	r.SetPadding(render.Insets{Left: th.Px(8), Right: th.Px(8), Top: th.Px(6), Bottom: th.Px(6)})
	r.SetFocusOnClick(false)
	if it.Icon != nil {
		r.AppendAligned(it.Icon, false, AlignCenter)
	}
	said := NewLabel(TextFace{Font: c.face, Px: c.sizePx}, it.Label, 0)
	if it.Detail == "" {
		r.AppendAligned(said, true, AlignCenter)
	} else {
		detail := NewLabel(TextFace{Font: c.face, Px: th.PxF(commandSmallPx)}, it.Detail, 0)
		detail.AddClass("detail")
		r.AppendAligned(NewBox(Column, 0, 0).Append(said, false).Append(detail, false), true, AlignCenter)
	}
	if it.Shortcut != "" {
		sc := NewLabel(TextFace{Font: c.face, Px: th.PxF(commandSmallPx)}, it.Shortcut, 0)
		sc.AddClass("shortcut")
		r.AppendAligned(sc, false, AlignCenter)
	}
	if it.Trailing != nil {
		r.AppendAligned(it.Trailing, false, AlignCenter)
	}
	if it.Check != CommandNoCheck {
		r.check = NewBox(Column, 0, 0)
		r.check.SetSizeRequest(th.Px(commandCheckSize), th.Px(commandCheckSize))
		r.syncCheck()
		r.AppendAligned(r.check, false, AlignCenter)
	}
	r.SetEnabled(!it.Disabled)
	return r
}

// SetMaxListHeight has the list scroll where its rows are taller than h, 0 for
// never on its own.
func (c *Command) SetMaxListHeight(h int) { c.scroll.SetMaxContentHeight(h) }

// SetEmptyText replaces the text shown when nothing matches.
func (c *Command) SetEmptyText(s string) { c.empty.SetText(s) }

// FocusTarget returns the widget the keyboard focus belongs on: the
// search entry, or the command itself when it has no search row.
func (c *Command) FocusTarget() Widget {
	if c.input == nil {
		return c
	}
	return c.input
}

// Query returns the search text, empty without a search row.
func (c *Command) Query() string {
	if c.input == nil {
		return ""
	}
	return c.input.Text()
}

// SetQuery replaces the search text and filters by it. A command
// without a search row has no query to set, and panics.
func (c *Command) SetQuery(q string) {
	if c.input == nil {
		panic("widget: Command.SetQuery on a NewCommandList, which has no search row")
	}
	c.input.SetText(q)
}

// score is how well the query matches it: its label's or best
// keyword's fuzzy score.
func score(query string, it CommandItem) (int, bool) {
	best, ok := text.FuzzyScore(query, it.Label)
	for _, k := range it.Keywords {
		if s, kok := text.FuzzyScore(query, k); kok && (!ok || s > best) {
			best, ok = s, true
		}
	}
	return best, ok
}

// filter shows the rows matching the query, best first within each
// group and the groups by their best match, and highlights the first.
func (c *Command) filter() {
	c.show()
	c.moveHighlight(c.firstEnabled(0, 1))
}

// show lists the rows matching the query, and reports whether they are
// others than it listed, or in another order.
func (c *Command) show() (changed bool) {
	q, was := c.Query(), c.shown
	c.shown = make([]*commandRow, 0, len(c.rows))
	for _, r := range c.rows {
		if s, ok := score(q, r.item); ok {
			r.score = s
			c.shown = append(c.shown, r)
		}
	}
	best := make(map[int]int)
	for _, r := range c.shown {
		if b, ok := best[r.group]; !ok || r.score > b {
			best[r.group] = r.score
		}
	}
	slices.SortStableFunc(c.shown, func(a, b *commandRow) int {
		if a.group != b.group {
			if best[a.group] != best[b.group] {
				return best[b.group] - best[a.group]
			}
			return a.group - b.group
		}
		return b.score - a.score
	})
	list, separators := make([]Widget, 0, len(c.shown)), 0
	for i, r := range c.shown {
		if i == 0 || r.group != c.shown[i-1].group {
			if i > 0 {
				list = append(list, c.separator(separators))
				separators++
			}
			if h := c.headings[r.group]; h.Text() != "" {
				list = append(list, h)
			}
		}
		list = append(list, r)
	}
	if len(c.shown) == 0 {
		list = append(list, c.empty)
	}
	c.list.SetChildren(list...)
	return !slices.Equal(was, c.shown)
}

// separator is the nth line between groups.
func (c *Command) separator(n int) *Separator {
	if n == len(c.separators) {
		sep := NewSeparator(Horizontal)
		sep.AddClass("separator")
		c.separators = append(c.separators, sep)
	}
	return c.separators[n]
}

// firstEnabled is the first shown row from i on in step's direction
// that can be picked, or -1.
func (c *Command) firstEnabled(i, step int) int {
	for ; i >= 0 && i < len(c.shown); i += step {
		if !c.shown[i].item.Disabled {
			return i
		}
	}
	return -1
}

// moveHighlight highlights shown row i (-1 for none) and scrolls it
// into view, now or, before the rows are laid out, at the next
// Arrange.
func (c *Command) moveHighlight(i int) {
	for j, r := range c.shown {
		r.SetState(StateSelected, j == i)
	}
	c.highlight = i
	c.revealPending = i >= 0 && c.shown[i].Bounds().Empty()
	if i >= 0 && !c.revealPending {
		row, start := c.highlightSpan()
		if start.Y+c.scroll.viewH >= row.Y+row.H {
			row = row.Union(start)
		}
		RevealRect(c.shown[i], row)
	}
}

// Arrange lays the command out and reveals a highlight set before it
// first painted, in the viewport it is arranged with.
func (c *Command) Arrange(r render.Rect) {
	c.composite.Arrange(r)
	if c.revealPending && c.highlight >= 0 && !c.shown[c.highlight].Bounds().Empty() {
		// Opening, the viewport starts at the highlight's group (its
		// separator and heading) when the row shows below it, else at
		// the row: no heading opens cut at the top.
		row, start := c.highlightSpan()
		top := row.Y
		if start.Y+c.scroll.viewH >= row.Y+row.H {
			top = start.Y
		}
		RevealRect(c.shown[c.highlight], render.Rect{X: row.X, Y: top, W: row.W, H: c.scroll.viewH})
	}
}

// Paint paints the command; from its first paint on, a resize keeps
// the scroll where it is.
func (c *Command) Paint(cv *render.Canvas) {
	c.revealPending = false
	c.composite.Paint(cv)
}

// highlightSpan is the highlighted row's bounds and those of its
// group's start: the separator and heading above the group's first
// row, or that row, from the list's top for the list's first group, so
// its first row keeps the padding above it.
func (c *Command) highlightSpan() (row, start render.Rect) {
	r := c.shown[c.highlight]
	kids := c.list.Children()
	at := slices.Index(kids, Widget(r))
	for at > 0 {
		if prev, ok := kids[at-1].(*commandRow); ok && prev.group != r.group {
			break
		}
		at--
	}
	start = boundsOf(kids[at])
	if at == 0 {
		top := boundsOf(c.list).Y
		start.H += start.Y - top
		start.Y = top
	}
	return r.Bounds(), start
}

// Highlighted returns the highlighted item and whether there is one.
func (c *Command) Highlighted() (CommandItem, bool) {
	if c.highlight < 0 {
		return CommandItem{}, false
	}
	return c.shown[c.highlight].item, true
}

// pick runs the highlighted item.
func (c *Command) pick() {
	if it, ok := c.Highlighted(); ok && it.OnSelect != nil {
		it.OnSelect()
	}
}

// highlightRow highlights row n in the order the groups listed it,
// -1 for none.
func (c *Command) highlightRow(n int) {
	if n < 0 {
		c.moveHighlight(-1)
		return
	}
	c.moveHighlight(slices.Index(c.shown, c.rows[n]))
}

// navigate moves the highlight on Up, Down, Home and End and picks on
// Enter, reporting whether a was one of them.
func (c *Command) navigate(a KeyAction) bool {
	var next int
	switch a {
	case KeyDown:
		next = c.firstEnabled(c.highlight+1, 1)
	case KeyUp:
		next = c.firstEnabled(c.highlight-1, -1)
	case KeyHome:
		next = c.firstEnabled(0, 1)
	case KeyEnd:
		next = c.firstEnabled(len(c.shown)-1, -1)
	case KeyEnter:
		c.pick()
		return true
	default:
		return false
	}
	if next >= 0 {
		c.moveHighlight(next)
	}
	return true
}

// InterceptKey implements KeyInterceptor: while the search entry has
// the focus, the navigation keys move the highlight and Enter picks.
func (c *Command) InterceptKey(target Widget, a KeyAction, _ Mods) bool {
	return c.input != nil && target == Widget(c.input) && c.navigate(a)
}

// KeyAction implements KeyActionHandler: a command without a search
// row holds the focus itself and navigates on its own keys.
func (c *Command) KeyAction(a KeyAction, _ Mods) { c.navigate(a) }

// InsertRune implements RuneHandler for a command without a search
// row: Space picks the highlighted item, the other half of the
// activation pair, and every other printable rune jumps the highlight
// by type-ahead over the pickable items.
func (c *Command) InsertRune(r rune) {
	if r == ' ' {
		c.pick()
		return
	}
	next, ok := c.typeAhead.next(r, c.highlight, len(c.shown), func(i int) (string, bool) {
		return c.shown[i].item.Label, !c.shown[i].item.Disabled
	})
	if ok {
		c.moveHighlight(next)
	}
}

// Role implements Roleer: a list, unless a search row makes the command
// the frame of an entry and its matches.
func (c *Command) Role() Role {
	if c.input == nil {
		return RoleList
	}
	return RoleNone
}

// AppendAccessibleChildren implements AccessibleParent: the search
// entry and what the list shows, without the boxes that lay them out.
func (c *Command) AppendAccessibleChildren(buf []Widget) []Widget {
	if c.input != nil {
		buf = append(buf, c.input)
	}
	return c.list.AppendChildren(buf)
}

// AccessibleFocus implements AccessibleFocuser: the highlighted item of
// a command without a search row, which holds the focus itself.
func (c *Command) AccessibleFocus() Widget {
	if c.input == nil && c.highlight >= 0 {
		return c.shown[c.highlight]
	}
	return c
}

// focusable implements focusOptOut: only a command without a search
// row takes the focus; with one, the entry holds it.
func (c *Command) focusable() bool { return c.input == nil }

// openList is the pick list a dropdown or a combobox shows in a popover,
// from its opening until it closed, however it did.
type openList struct {
	// changed runs as the list shows and as it goes.
	changed func()
	list    *Command
	close   func()
}

func (o *openList) opened() bool { return o.list != nil }

// open shows list beside anchor, in place of the one that shows.
func (o *openList) open(from Widget, anchor Boundser, list *Command, opts PopoverOptions) {
	o.set(list)
	opts.OnClosed = func() {
		if o.list == list {
			o.set(nil)
		}
	}
	if done := OpenPopover(from, anchor, list, opts); o.list == list {
		o.close = done
	}
}

// dismiss closes the list if one shows.
func (o *openList) dismiss() {
	done := o.close
	if done == nil {
		return
	}
	o.set(nil)
	done()
}

func (o *openList) set(list *Command) {
	o.list, o.close = list, nil
	o.changed()
}
