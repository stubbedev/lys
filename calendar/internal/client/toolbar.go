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
	root  *widget.BreakpointBin
	side  *widget.Button
	text  *widget.Label
	week  *widget.Label
	title *widget.Button
	// kinds are the views to choose from, and kind the same in little room.
	kinds *widget.ToggleGroup
	kind  *widget.Dropdown
	// layouts are the ways to lay out the todos, on show with them.
	layouts *widget.ToggleGroup
	// pages are the buttons that go through the days, which the todos have none
	// of.
	pages  *widget.Box
	search *widget.Button
	add    *widget.Button
	// below has the widths of those the toolbar is narrower than.
	below map[int]bool
	// picking is set while the view is told to the choices rather than by.
	picking bool
}

// The widths, at scale 1, that the toolbar has room for more from: for the
// views in a row, for the number of the week beside them, and for it beside
// the list the views are chosen from in less.
const (
	roomForViews        = 940
	roomForViewsAndWeek = 1070
	roomForListAndWeek  = 680
)

func (c *Client) iconButton(a action) *widget.Button {
	return keymap.Button(c.cfg.Metrics, locale.T(), c, a)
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
	center(b.layouts)
	center(b.week)
	bar.Append(widget.NewSpacer(0, 0), true)
	center(b.kinds)
	center(b.kind)
	b.pages = widget.NewBox(widget.Row, cfg.Space(tokens.Space2XS), 0)
	b.pages.AppendAligned(c.iconButton(previousAction), false, widget.AlignCenter)
	b.pages.AppendAligned(today, false, widget.AlignCenter)
	b.pages.AppendAligned(c.iconButton(nextAction), false, widget.AlignCenter)
	center(b.pages)
	b.search = c.iconButton(findAction)
	center(b.search)
	b.add = c.iconButton(newAction)
	center(b.add)
	center(keymap.MenuButton(cfg.Metrics, symbolic.Ellipsis, t.Get("calendar-more-actions"), keymap.ItemsAt(t, c, moreGroups...)))

	b.root = widget.NewBreakpointBin(bar)
	b.below = map[int]bool{}
	for _, room := range []int{roomForViews, roomForViewsAndWeek, roomForListAndWeek} {
		b.root.Add(widget.Breakpoint{Max: cfg.Px(room), Apply: func() { b.fit(room, true) }, Unapply: func() { b.fit(room, false) }})
	}
	return b
}

func (b *toolbar) fit(room int, below bool) {
	b.below[room] = below
	listed := b.below[roomForViews]
	b.kinds.SetVisible(!listed)
	b.kind.SetVisible(listed)
	b.week.SetVisible(!b.below[roomForListAndWeek] && (listed || !b.below[roomForViewsAndWeek]))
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
