package settings

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
)

type fakeCalendar struct {
	all       []calendarapi.Calendar
	accounts  []accountsapi.Account
	readErr   error
	changeErr error
	closed    int
}

func (c *fakeCalendar) Calendars(context.Context) ([]calendarapi.Calendar, error) {
	return slices.Clone(c.all), c.readErr
}

func (c *fakeCalendar) Accounts(context.Context) ([]accountsapi.Account, error) {
	return c.accounts, nil
}

func (c *fakeCalendar) SetLook(_ context.Context, id calendarapi.CalendarID, _, to calendarapi.Look) (calendarapi.Token, error) {
	if c.changeErr != nil {
		return "", c.changeErr
	}
	at := slices.IndexFunc(c.all, func(o calendarapi.Calendar) bool { return o.ID == id })
	c.all[at].Look = to
	return "", nil
}

func (c *fakeCalendar) SetDefault(_ context.Context, id calendarapi.CalendarID, of calendarapi.Holds) (calendarapi.Token, error) {
	if c.changeErr != nil {
		return "", c.changeErr
	}
	for i := range c.all {
		if of.Events {
			c.all[i].ForEvents = c.all[i].ID == id
		}
		if of.Todos {
			c.all[i].ForTodos = c.all[i].ID == id
		}
	}
	return "", nil
}

func (c *fakeCalendar) Changes(context.Context) (<-chan struct{}, func() error, error) {
	return make(chan struct{}), func() error { return nil }, nil
}

func (c *fakeCalendar) Close() error {
	c.closed++
	return nil
}

func someCalendars() *fakeCalendar {
	both, events, todos := calendarapi.Holds{Events: true, Todos: true}, calendarapi.Holds{Events: true}, calendarapi.Holds{Todos: true}
	return &fakeCalendar{
		accounts: []accountsapi.Account{googleAccount(), workAccount()},
		all: []calendarapi.Calendar{
			{ID: "mine", Kind: calendarapi.Local, Holds: both, ForTodos: true, Look: calendarapi.Look{Name: "Personal", Color: "#3584e4", Shown: true}},
			{ID: "team", Kind: calendarapi.Online, Account: "work", Holds: events, ForEvents: true, Look: calendarapi.Look{Name: "Team", Color: "#e66100", Shown: true}},
			{ID: "shopping", Kind: calendarapi.Online, Account: "home", Holds: todos, Look: calendarapi.Look{Name: "Shopping", Color: "#2ec27e", Shown: true}},
			{ID: "holidays", Kind: calendarapi.Subscription, Place: "https://holidays.example/dk.ics", Holds: events, ReadOnly: true, Look: calendarapi.Look{Name: "Holidays", Color: "#c061cb"}},
			{ID: "birthdays", Kind: calendarapi.Contacts, Holds: events, ReadOnly: true, Look: calendarapi.Look{Name: "Birthdays", Color: "#f5c211", Shown: true}},
		},
	}
}

func calendarPanelOf(t *testing.T, ctl *fakeCalendar) *calendarPanel {
	t.Helper()
	k := testKit(t, "")
	k.calendar = func() (calendarControl, error) { return ctl, nil }
	return newCalendarPanel(k)
}

func (p *calendarPanel) said() string {
	if !p.outcome.kind.shown() {
		return ""
	}
	return i18n.Unisolated(p.outcome.Text())
}

func TestEveryCalendarSaysWhereItIsFrom(t *testing.T) {
	p := calendarPanelOf(t, someCalendars())
	want := []string{
		"Personal: " + worded("settings-kept-here"),
		"Team: Work",
		"Shopping: " + worded("settings-calendar-list") + " · ada@gmail.com",
		"Holidays: holidays.example",
		"Birthdays: " + worded("settings-calendar-contacts"),
	}
	got := make([]string, len(p.listed))
	for i, r := range p.listed {
		got[i] = r.row.Title() + ": " + i18n.Unisolated(r.row.Description())
	}
	if !slices.Equal(got, want) {
		t.Errorf("the rows say %q, want %q", got, want)
	}
	if p.listed[3].shown.On() || !p.listed[0].shown.On() {
		t.Error("the switches do not say which calendars show")
	}
}

func TestNewEntriesGoOnlyToCalendarsThatTakeThem(t *testing.T) {
	ctl := someCalendars()
	p := calendarPanelOf(t, ctl)
	if got := p.events.pick.Items(); !slices.Equal(got, []string{"Personal", "Team"}) || p.events.pick.Selected() != 1 {
		t.Errorf("events go to %d of %q", p.events.pick.Selected(), got)
	}
	if got := p.todos.pick.Items(); !slices.Equal(got, []string{"Personal", "Shopping"}) || p.todos.pick.Selected() != 0 {
		t.Errorf("todos go to %d of %q", p.todos.pick.Selected(), got)
	}
	p.events.pick.drop.OnSelect(0)
	p.todos.pick.drop.OnSelect(1)
	if !ctl.all[0].ForEvents || ctl.all[1].ForEvents || ctl.all[0].ForTodos || !ctl.all[2].ForTodos {
		t.Errorf("the choices were not kept: %+v", ctl.all)
	}
	ctl.changeErr = errors.New("database is locked")
	p.events.pick.drop.OnSelect(1)
	if p.events.pick.Selected() != 0 || p.said() != worded("settings-calendar-not-changed") {
		t.Errorf("a refused choice stays chosen (%d) and says %q", p.events.pick.Selected(), p.said())
	}
}

func TestWithoutACalendarToWriteToNoneIsOffered(t *testing.T) {
	ctl := someCalendars()
	ctl.all = ctl.all[3:]
	p := calendarPanelOf(t, ctl)
	if p.usual.Visible() {
		t.Error("read-only calendars are offered for new events")
	}
	ctl.all = nil
	p.load()
	if p.state.root.Title() != worded("settings-calendar-none") || len(p.listed) != 0 {
		t.Errorf("without a calendar the page says %q", p.state.root.Title())
	}
}

func TestACalendarIsHiddenAndColored(t *testing.T) {
	ctl := someCalendars()
	p := calendarPanelOf(t, ctl)
	team := p.listed[1]
	team.shown.Toggle()
	if ctl.all[1].Look.Shown {
		t.Error("the switch left the calendar on show")
	}
	team.color.root.OnColorSet(render.RGB(0x11, 0x22, 0x33))
	if got := ctl.all[1].Look; got.Color != "#112233" || got.Shown || got.Name != "Team" {
		t.Errorf("the calendar looks %+v", got)
	}
	if p.listed[1] != team {
		t.Error("a change built the row anew, under the pointer")
	}
	ctl.changeErr = errors.New("HTTP 403")
	team.shown.Toggle()
	if team.shown.On() || p.said() != worded("settings-calendar-not-changed") {
		t.Errorf("a refused change is on (%v) and says %q", team.shown.On(), p.said())
	}
}

func TestCalendarsThatCannotBeReadAreTriedAgain(t *testing.T) {
	ctl := someCalendars()
	ctl.readErr = errors.New("no such table")
	p := calendarPanelOf(t, ctl)
	if !p.state.kind.failed() || p.usual.Visible() {
		t.Error("calendars that were not read are offered")
	}
	ctl.readErr = nil
	p.state.runAction()
	if p.state.kind.shown() || len(p.listed) != len(ctl.all) {
		t.Errorf("tried again, %d calendars are listed", len(p.listed))
	}
	p.close()
	if ctl.closed != 1 {
		t.Errorf("closed the connection %d times", ctl.closed)
	}
}

func TestEverythingAboutCalendarsIsFoundOnTheirPage(t *testing.T) {
	k := testKit(t, "")
	k.calendar = func() (calendarControl, error) { return someCalendars(), nil }
	win := laidOutPageOf(k, "overview", windowWidth)
	for _, s := range append(calendarPage(nil).panel, panelSetting{path: calendarWeekStartPath}) {
		win.show("overview")
		win.request(launch{setting: s.path})
		if win.pageID != calendarPageID {
			t.Errorf("%s opens on %q", s.path, win.pageID)
		}
	}
}

func TestRemindersSoundLikeOthersOrAsChosen(t *testing.T) {
	const path = "modules.notifications.sound-reminders"
	k := testKit(t, "")
	k.lists[listSoundNames] = fixed("bell", "alarm-clock-elapsed")
	e := mustPartAt[*alertSoundList](fieldControl(k, k.store, pageRow(t, calendarPageID, path)).widget())
	if len(e.sounds) != 3 || !e.sounds[0].radio.Checked() || e.sounds[0].play != nil || e.sounds[1].play == nil {
		t.Fatalf("offers %d sounds, the first chosen (%v)", len(e.sounds), e.sounds[0].radio.Checked())
	}
	e.sounds[2].radio.SetChecked(true)
	if v := k.store.value(path); v != "alarm-clock-elapsed" {
		t.Errorf("chose %v", v)
	}
	e.sounds[0].radio.SetChecked(true)
	if v := k.store.value(path); v != "" {
		t.Errorf("chose %v, want no sound of their own", v)
	}
}

func TestWithSoundsOffRemindersHaveNoneToChoose(t *testing.T) {
	for yaml, want := range map[string]bool{"": true, "modules:\n  notifications:\n    sounds: 'off'\n": false} {
		k := testKit(t, yaml)
		k.calendar = func() (calendarControl, error) { return someCalendars(), nil }
		win := laidOutPageOf(k, calendarPageID, windowWidth)
		lists := partsIn[*alertSoundList](win.page)
		if got := len(lists) == 1 && shown(lists[0].widget()); got != want {
			t.Errorf("with %q the sound of reminders shows (%v), want %v", yaml, got, want)
		}
	}
}

func TestTheCalendarPageMatchesItsGolden(t *testing.T) {
	checkPageGolden(t, calendarPageID, func(k *kit) {
		k.calendar = func() (calendarControl, error) { return someCalendars(), nil }
	})
}

// checkPageGolden holds a page, down to its last link, to its picture dark and
// light, at the window's width and the narrow one.
func checkPageGolden(t *testing.T, page string, set func(*kit)) {
	t.Helper()
	treetest.BundledIcons(t)
	for _, look := range appearances {
		for _, width := range []int{windowWidth, narrowWindowWidth} {
			k := testKit(t, "styling:\n  appearance: "+string(look)+"\n  palette_base_theme: gruvbox-dark\n")
			set(k)
			win := laidOutPageOf(k, page, width)
			win.root.Arrange(render.Rect{W: width, H: cardShotH})
			win.root.Arrange(render.Rect{W: width, H: cardShotH})
			area := win.page.Bounds()
			links := partsIn[*pageLinkRow](win.page)
			foot := links[len(links)-1].root.Bounds()
			area.H = foot.Y + 2*foot.H - area.Y
			checkAreaGolden(t, win, area, width, fmt.Sprintf("%s-%s-%d", page, look, width))
		}
	}
}
