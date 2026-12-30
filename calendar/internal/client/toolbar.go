package client

import (
	"slices"

	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// toolbar names the days on show and has the buttons to other days and views.
type toolbar struct {
	c     *Client
	root  *widget.Adaptive
	side  *widget.Button
	text  *widget.Label
	week  *widget.Label
	title *widget.Button
	// longest is never on show: it is as wide as the longest title of a month,
	// so that what gives way stays the same from month to month.
	longest *widget.Label
	// kinds are the views to choose from, and kind the same in little room.
	kinds *widget.ToggleGroup
	kind  *widget.Dropdown
	// layouts are the ways to lay out the todos, on show with them.
	layouts *widget.ToggleGroup
	// pages are the buttons that go through the days, which the todos have none
	// of.
	pages *widget.Box
	// turns are the buttons that turn the page.
	turns  []turn
	search *widget.Button
	add    *widget.Button
	more   *widget.Button
	// away are the actions of what there is no room for, which the menu has.
	away [][]action
	// picking is set while the view is told to the choices rather than by.
	picking bool
}

func (c *Client) iconButton(a action) *widget.Button {
	return keymap.Button(c.cfg.Metrics, locale.T(), c, a)
}

// turn is a button that turns the page.
type turn struct {
	button *widget.Button
	action action
}

// say names the button by what it does as things are.
func (t turn) say(c *Client) {
	title := t.action.TitleNow(locale.T(), c)
	t.button.SetAccessibleName(title)
	t.button.SetTooltip(keymap.Tip(title, t.action.Keys))
}

func newToolbar(c *Client) *toolbar {
	cfg, t := c.cfg, locale.T()
	b := &toolbar{c: c}
	b.side = c.iconButton(sidebarAction)
	b.text = widget.NewLabel(cfg.Face(styling.Title), "", 0)
	b.text.AddClass("calendar-title")
	b.text.SetEllipsize(widget.EllipsizeEnd)
	b.title = widget.NewButton(b.text, 0, 0)
	b.title.AddClass(css.Ghost, css.Small, "calendar-title-button")
	b.title.SetTooltip(dateAction.Tooltip(t))
	b.title.OnClick = func() { dateAction.Run(c, b.title) }
	b.longest = widget.NewLabel(cfg.Face(styling.Title), "", 0)
	b.longest.AddClass("calendar-title")
	b.longest.SetReservedTexts(c.names.months(c.today().Year)...)
	b.longest.SetVisible(false)
	b.week = widget.NewLabel(cfg.Face(styling.Caption), "", 0)
	b.week.AddClass(css.Caption, css.DimLabel, css.Numeric)

	today := widget.NewButton(widget.NewLabel(cfg.Face(styling.Body), todayAction.Title(t), 0), 0, 0)
	today.AddClass(css.Outline, css.Small)
	today.SetTooltip(todayAction.Tooltip(t))
	today.OnClick = func() { todayAction.Run(c, today) }

	b.kinds = widget.NewToggleGroup()
	labels := make([]string, 0, len(viewOrder))
	for _, v := range viewOrder {
		label := t.Get(v.kind.message())
		labels = append(labels, label)
		b.kinds.Append(widget.NewLabel(cfg.Face(styling.Body), label, 0))
	}
	b.kinds.SetAccessibleName(t.Get("calendar-view-choose"))
	b.kinds.OnChanged = b.picked
	b.kind = widget.NewDropdown(cfg.Face(styling.Body), labels, 0)
	b.kind.SetAccessibleName(t.Get("calendar-view-choose"))
	b.kind.OnSelect = b.picked
	b.kind.SetVisible(false)

	b.layouts = widget.NewToggleGroup()
	for _, look := range layoutLooks {
		icon := cfg.Icon(look.icon)
		icon.SetAccessibleName(t.Get(look.message))
		b.layouts.Append(icon)
	}
	b.layouts.SetAccessibleName(layoutAction.Title(t))
	b.layouts.SetTooltip(layoutAction.Tooltip(t))
	b.layouts.OnChanged = func(i int) {
		if !b.picking {
			c.views.todos.layOut(layouts[i])
		}
	}

	bar := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), cfg.Space(tokens.SpaceSM))
	bar.AddClass("calendar-toolbar", css.Toolbar)
	center := func(w widget.Widget) { bar.AppendAligned(w, false, widget.AlignCenter) }
	center(b.side)
	center(b.title)
	center(b.longest)
	center(b.layouts)
	center(b.week)
	bar.Append(widget.NewSpacer(0, 0), true)
	center(b.kinds)
	center(b.kind)
	b.pages = widget.NewBox(widget.Row, cfg.Space(tokens.Space2XS), 0)
	b.turns = []turn{{c.iconButton(previousAction), previousAction}, {c.iconButton(nextAction), nextAction}}
	b.pages.AppendAligned(b.turns[0].button, false, widget.AlignCenter)
	b.pages.AppendAligned(today, false, widget.AlignCenter)
	b.pages.AppendAligned(b.turns[1].button, false, widget.AlignCenter)
	center(b.pages)
	b.search = c.iconButton(findAction)
	center(b.search)
	b.add = c.iconButton(newAction)
	center(b.add)
	b.more = keymap.MenuButton(cfg.Metrics, symbolic.Ellipsis, t.Get("calendar-more-actions"), b.menu)
	center(b.more)

	b.root = widget.NewAdaptive(func(_, width int) int {
		b.fit(width)
		return 0
	}, []widget.Widget{bar})
	b.root.SetMinimumWidth(cfg.Px(leastViewW))
	return b
}

// menu is what the more button opens: what the toolbar has no room for, and
// what it never has.
func (b *toolbar) menu(at *widget.Button) []widget.MenuItem {
	return keymap.Items(locale.T(), b.c, at, slices.Concat(b.away, moreGroups)...)
}

// toolbarPart is what the toolbar has beside its title, and the actions that the menu
// has in its place.
type toolbarPart struct {
	of interface {
		widget.Widget
		SetVisible(visible bool)
	}
	actions []action
}

// parts are what gives way to the title, the last first.
func (b *toolbar) parts() []toolbarPart {
	turning := toolbarPart{b.pages, []action{todayAction, previousAction, nextAction}}
	if b.c.views.kind == todosView {
		turning = toolbarPart{b.layouts, []action{layoutAction}}
	}
	return []toolbarPart{
		{b.add, []action{newAction}},
		turning,
		{b.kind, viewActions()},
		{b.search, []action{findAction}},
	}
}

func natural(w widget.Widget) int { return w.Measure(widget.Row, widget.Unknown).Nat }

// titled is the width of the title with what never gives way. The longest month
// counts for any.
func (b *toolbar) titled() int {
	space := b.c.cfg.Space(tokens.SpaceSM)
	title := natural(b.title) + max(0, natural(b.longest)-natural(b.text))
	return natural(b.side) + title + natural(b.more) + 5*space
}

// room is the width of w and the space before it.
func (b *toolbar) room(w widget.Widget) int { return natural(w) + b.c.cfg.Space(tokens.SpaceSM) }

// whole is the width at which only the number of the week and the names of the
// views have given way.
func (b *toolbar) whole() int {
	need := b.titled()
	for _, p := range b.parts() {
		need += b.room(p.of)
	}
	return need
}

// fit has what there is no room for in width give way: the number of the week,
// then the names of the views to the list of them, then the search, that
// list and the other buttons to the menu. The title is always whole.
func (b *toolbar) fit(width int) {
	spare := width - b.whole()
	names := b.room(b.kinds) - b.room(b.kind)
	named := names <= spare
	if named {
		spare -= names
	}
	b.kinds.SetVisible(named)
	b.week.SetVisible(b.room(b.week) <= spare)
	left, fits := width-b.titled(), true
	b.away = nil
	for _, p := range b.parts() {
		left -= b.room(p.of)
		fits = fits && left >= 0
		if !fits {
			b.away = append(b.away, p.actions)
		}
		p.of.SetVisible(fits && (!named || p.of != b.kind))
	}
}

func (b *toolbar) picked(i int) {
	if !b.picking {
		b.c.views.open(viewOrder[i].kind)
	}
}

// pick marks the view shown.
func (b *toolbar) pick(kind viewKind) {
	b.picking = true
	defer func() { b.picking = false }()
	at := slices.IndexFunc(viewOrder[:], func(v viewChoice) bool { return v.kind == kind })
	b.pages.SetVisible(kind != todosView)
	b.layouts.SetVisible(kind == todosView)
	b.kinds.SetActive(at)
	b.kind.SetSelected(at)
}

// retitle names what the view shows.
func (b *toolbar) retitle() {
	v := b.c.views
	if v == nil || v.shown == nil {
		return
	}
	text := v.shown.title()
	b.text.SetText(text)
	b.title.SetAccessibleName(text)
	if t, ok := v.shown.(*todos); ok {
		b.picking = true
		b.layouts.SetActive(int(t.layout()))
		b.picking = false
	}
	for _, turn := range b.turns {
		turn.say(b.c)
	}
	number := ""
	if h, ok := v.shown.(*hours); ok {
		number = locale.T().Get("calendar-week-number", i18n.Int("number", int64(h.week())))
	}
	b.week.SetText(number)
	if b.c.started {
		b.c.cfg.Host.SetTitle(text)
	}
}

// chooseDate opens a month below the title to go to a day of.
func (c *Client) chooseDate() {
	c.chooseDay(c.bar.title, c.day, func(day widget.Date) {
		c.goTo(day)
		c.focus(c.views.shown.focus())
	})
}

// chooseDay opens the month of day at a place, for one of its days to be
// picked.
func (c *Client) chooseDay(at widget.Boundser, day widget.Date, pick func(widget.Date)) {
	var dismiss func()
	cal := c.newCalendar(day, func(day widget.Date) {
		if dismiss != nil {
			dismiss()
			pick(day)
		}
	})
	dismiss = c.popover(app.PopoverConfig{Anchor: at, Content: c.card("calendar-date-popover", cal), Focus: cal, Align: app.PopoverStart})
}

// newCalendar is a month to pick a day of.
func (c *Client) newCalendar(day widget.Date, picked func(widget.Date)) *widget.Calendar {
	cal := widget.NewCalendar(c.cfg.Face(styling.Caption), c.today(), day)
	cal.SetNames(c.names)
	cal.SetWeekNumbers(c.cfg.Options.WeekNumbers)
	cal.SetAccessibleName(locale.T().Get("calendar-pick-day"))
	cal.OnSelect = picked
	return cal
}
