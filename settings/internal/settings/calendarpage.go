package settings

import (
	"context"
	"net/url"
	"slices"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	calendarPageID        = "calendar"
	calendarWeekStartPath = "modules.clock.calendar-weekday-start"
)

// calendarControl is what the page asks of lys-calendar, and of lys-accounts
// whose the calendars are.
type calendarControl interface {
	Calendars(ctx context.Context) ([]calendarapi.Calendar, error)
	Accounts(ctx context.Context) ([]accountsapi.Account, error)
	SetLook(ctx context.Context, id calendarapi.CalendarID, from, to calendarapi.Look) (calendarapi.Token, error)
	SetDefault(ctx context.Context, id calendarapi.CalendarID, of calendarapi.Holds) (calendarapi.Token, error)
	Changes(ctx context.Context) (ticks <-chan struct{}, stop func() error, err error)
	Close() error
}

type calendarConnection struct {
	calendarapi.Client
	accountsLink
}

func openCalendar() (calendarControl, error) {
	link, err := linkAccounts()
	if err != nil {
		return nil, err
	}
	return calendarConnection{calendarapi.NewClient(link.conn), link}, nil
}

func calendarPage(*config.Config) pageSpec {
	const (
		usual = "settings-section-calendar-new"
		all   = "settings-section-calendar-all"
	)
	return pageSpec{
		id: calendarPageID, navKey: "settings-nav-calendar", icon: symbolic.Calendar,
		header: "settings-page-calendar",
		lead:   func(k *kit) widget.Widget { return newCalendarPanel(k).widget() },
		panel: []panelSetting{
			{"calendar.new-events", "settings-calendar-new-events", usual},
			{"calendar.new-todos", "settings-calendar-new-todos", usual},
			{settingspage.CalendarsPath, all, all},
			{"calendar.shown", "settings-calendar-shown", all},
			{"calendar.colors", "settings-calendar-color", all},
		},
		sections: []sectionSpec{
			{title: "settings-section-calendar-week", rows: []rowSpec{
				field(calendarWeekStartPath, weekStartRow, weekFollowsRegion), field("calendar.week-numbers"),
			}},
			{title: "settings-section-calendar-day", rows: []rowSpec{
				field("calendar.work-hours", clockRangeRow), field("calendar.show-work-hours"), field("calendar.second-time-zone", anotherZoneRow),
			}},
			{title: "settings-section-calendar-reminders", rows: fields("calendar.event-reminder", "calendar.todo-reminder")},
			{
				title: "settings-section-calendar-sound", rows: []rowSpec{field("modules.notifications.sound-reminders", reminderSoundRow)},
				when: func(s store) bool {
					return !valueIs("modules.notifications.sounds", string(config.NotificationSoundsOff))(s)
				},
			},
		},
		related: linksTo(
			pageLink{onlineAccountsID, "settings-mail-link-accounts"},
			pageLink{dateTimeID, "settings-module-link-date-time-detail"},
		),
	}
}

// anotherZoneRow chooses a time zone besides the one the machine is in.
var anotherZoneRow = withEditor(func(k *kit, s valuePlace, _ config.FieldMeta) control {
	named := func() []choice {
		return slices.DeleteFunc(k.lists[listTimeZones](), func(c choice) bool { return c.value == barview.LocalZone })
	}
	return newChoiceEditor(k, slotOf[string](s), choiceSpec{list: named, unset: unsetNone})
})

// calendarPanel is where new events and todos go, and every calendar with its
// color and whether it shows.
type calendarPanel struct {
	onBox
	k       *kit
	live    followed[calendarControl]
	usual   *widget.Box
	events  *usualRow
	todos   *usualRow
	rows    *widget.ItemGroup
	state   *cardState
	outcome *inlineState
	listed  []*calendarRow
}

// usualRow chooses the calendar that new entries of one kind go to.
type usualRow struct {
	row  *settingRow
	pick *choicePick
	of   calendarapi.Holds
	is   func(calendarapi.Calendar) bool
	from []calendarapi.CalendarID
}

// calendarRow is a calendar with its color and whether it shows.
type calendarRow struct {
	calendar calendarapi.Calendar
	row      *settingRow
	color    *colorEditor
	shown    *widget.Switch
}

func newCalendarPanel(k *kit) *calendarPanel {
	p := &calendarPanel{k: k, rows: widget.NewItemGroup(), state: k.cardState(), outcome: k.inlineState()}
	p.root = rootBox{sectionStack(), owned{p}}
	p.root.AddClass("calendar-settings")
	p.events = p.usualRow("settings-calendar-new-events", calendarapi.Holds{Events: true}, func(c calendarapi.Calendar) bool { return c.ForEvents })
	p.todos = p.usualRow("settings-calendar-new-todos", calendarapi.Holds{Todos: true}, func(c calendarapi.Calendar) bool { return c.ForTodos })
	usual := widget.NewItemGroup()
	usual.Append(p.events.row)
	usual.Append(p.todos.row)
	p.usual = newSection(k, "settings-section-calendar-new", usual)
	p.root.Append(p.outcome.widget(), false)
	p.root.Append(p.usual, false)
	p.root.Append(newSection(k, "settings-section-calendar-all", p.rows), false)
	p.state.Loading(locale.T().Get("settings-calendar-reading"))
	p.show(nil, nil)
	p.open()
	return p
}

func (p *calendarPanel) usualRow(key string, of calendarapi.Holds, is func(calendarapi.Calendar) bool) *usualRow {
	u := &usualRow{of: of, is: is, pick: newDropdownPick(p.k, nil, 0)}
	u.pick.SetAccessibleName(locale.T().Get(key))
	u.pick.OnSelect = func(i int) {
		id := u.from[i]
		p.do(func(ctx context.Context, ctl calendarControl) (calendarapi.Token, error) {
			return ctl.SetDefault(ctx, id, of)
		})
	}
	u.row = p.k.keyRow(key).withControl(u.pick)
	return u
}

// show offers the calendars that can take new entries of the kind, the usual
// one chosen, or as lys-calendar does the first where there is none.
func (u *usualRow) show(all []calendarapi.Calendar) {
	var names []string
	u.from = nil
	chosen := 0
	for _, c := range all {
		if c.ReadOnly || u.of.Events && !c.Holds.Events || u.of.Todos && !c.Holds.Todos {
			continue
		}
		if u.is(c) {
			chosen = len(names)
		}
		names = append(names, c.Look.Name)
		u.from = append(u.from, c.ID)
	}
	u.pick.setLabels(names, chosen)
	u.row.SetVisible(len(names) > 0)
}

func (p *calendarPanel) open() {
	p.live.open(p.k, p.k.calendar, p.load, p.unread)
}

func (p *calendarPanel) close() { p.live.close() }

type calendarsRead struct {
	calendars []calendarapi.Calendar
	accounts  []accountsapi.Account
}

func (p *calendarPanel) load() {
	ask(p.k, &p.live, func(ctx context.Context, ctl calendarControl) (calendarsRead, error) {
		calendars, err := ctl.Calendars(ctx)
		if err != nil {
			return calendarsRead{}, err
		}
		accounts, err := ctl.Accounts(ctx)
		return calendarsRead{calendars, accounts}, err
	}, func(r calendarsRead, err error) {
		if err != nil {
			p.unread(err)
			return
		}
		if len(r.calendars) == 0 {
			p.state.Empty(symbolic.Calendar, locale.T().Get("settings-calendar-none"))
		} else {
			p.state.Clear()
		}
		p.show(r.calendars, r.accounts)
	})
}

func (p *calendarPanel) unread(err error) {
	retry := p.load
	if p.live.at == nil {
		retry = p.open
	}
	p.state.Error(locale.T().Get("settings-calendar-unread"), err, retry)
	p.show(nil, nil)
}

func (p *calendarPanel) show(calendars []calendarapi.Calendar, accounts []accountsapi.Account) {
	p.events.show(calendars)
	p.todos.show(calendars)
	p.usual.SetVisible(len(p.events.from)+len(p.todos.from) > 0)
	former := p.listed
	p.listed = make([]*calendarRow, len(calendars))
	for i, c := range calendars {
		at := slices.IndexFunc(former, func(r *calendarRow) bool { return r.calendar.ID == c.ID })
		if at >= 0 {
			p.listed[i] = former[at]
		} else {
			p.listed[i] = p.newRow()
		}
		p.listed[i].show(c, p.k.calendarPlace(c, accounts))
	}
	if len(former) > 0 && slices.Equal(former, p.listed) {
		return
	}
	p.rows.Clear()
	p.rows.Append(p.state.widget())
	for _, r := range p.listed {
		p.rows.Append(r.row)
	}
}

func (p *calendarPanel) newRow() *calendarRow {
	r := &calendarRow{row: p.k.row("", ""), shown: widget.NewSwitch(false)}
	r.color = colorButton(p.k, slot[string]{
		read: func() (string, bool, error) { return r.calendar.Look.Color, true, nil },
		write: func(color string) error {
			p.look(r, func(l *calendarapi.Look) { l.Color = color })
			return nil
		},
		say: func(err error) { logUnread("a calendar's color", err) },
	})
	r.shown.OnChanged = func(on bool) {
		if on != r.calendar.Look.Shown {
			p.look(r, func(l *calendarapi.Look) { l.Shown = on })
		}
	}
	r.row.withActions(r.color.widget()).withControl(r.shown)
	return r
}

func (r *calendarRow) show(c calendarapi.Calendar, place string) {
	t := locale.T()
	r.calendar = c
	r.row.SetTitle(c.Look.Name)
	r.row.SetDescription(place)
	r.color.refresh()
	r.color.root.SetAccessibleName(i18n.Detail(c.Look.Name, t.Get("settings-calendar-color")))
	r.shown.SetOn(c.Look.Shown)
	r.shown.SetAccessibleName(i18n.Detail(c.Look.Name, t.Get("settings-calendar-shown")))
}

// calendarPlace is where a calendar is from.
func (k *kit) calendarPlace(c calendarapi.Calendar, accounts []accountsapi.Account) string {
	t := locale.T()
	var place string
	switch c.Kind {
	case calendarapi.Local:
		place = t.Get("settings-kept-here")
	case calendarapi.Contacts:
		place = t.Get("settings-calendar-contacts")
	case calendarapi.Subscription:
		place = c.Place
		if at, err := url.Parse(c.Place); err == nil && at.Host != "" {
			place = at.Host
		}
	case calendarapi.Folder:
		place = k.homePath(c.Place)
	case calendarapi.Online:
		place = accountCalled(accounts, c.Account)
	}
	if !c.Holds.Events {
		return i18n.Detail(t.Get("settings-calendar-list"), place)
	}
	return place
}

// look has the calendar of r look otherwise.
func (p *calendarPanel) look(r *calendarRow, change func(*calendarapi.Look)) {
	id, from := r.calendar.ID, r.calendar.Look
	to := from
	change(&to)
	p.do(func(ctx context.Context, ctl calendarControl) (calendarapi.Token, error) {
		return ctl.SetLook(ctx, id, from, to)
	})
}

// do changes a calendar, and shows what came of it.
func (p *calendarPanel) do(work func(context.Context, calendarControl) (calendarapi.Token, error)) {
	ask(p.k, &p.live, work, func(_ calendarapi.Token, err error) {
		p.outcome.Result(locale.T().Get("settings-calendar-not-changed"), err)
		p.load()
	})
}
