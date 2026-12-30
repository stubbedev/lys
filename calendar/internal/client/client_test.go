package client

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/i18ntest"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

var errDown = errors.New("the service is down")

func TestTheCataloguesAreComplete(t *testing.T) {
	i18ntest.CheckAssets(t, locale.Assets(), "calendar-all-day")
}

func TestTheWindowOpensOnTheWeekOfToday(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	hs.run(func() {
		first, days := hs.c.views.shown.(*hours).grid.Days()
		if first != october(19) || days != 7 {
			t.Errorf("shows %d days from %v", days, first)
		}
		if got := i18n.Unisolated(hs.c.bar.week.Text()); hs.title != "October 2026" || got != "Week 43" {
			t.Errorf("titled %q and %q", hs.title, got)
		}
	})
	got := hs.titles(october(21), october(21))
	for _, want := range []string{"Standup", "Lunch with Ana", "Demo", "Send the invoice", "Autumn holidays"} {
		if !slices.Contains(got, want) {
			t.Errorf("Wednesday has %q, not %q", got, want)
		}
	}
	if slices.Contains(got, "Conference") {
		t.Errorf("Wednesday has what starts on Thursday: %q", got)
	}
}

func TestAnEventOverTwoMonthsShowsOnceInAViewOfBoth(t *testing.T) {
	f := aWeek(t)
	f.event(homeCalendar, "Journey", onDay(29), onDay(36))
	hs := newHarness(t, f).start()
	hs.titles(october(1), october(31).AddDays(30))
	for _, days := range [][2]widget.Date{{october(1), october(31).AddDays(30)}, {october(31).AddDays(1), october(31).AddDays(30)}} {
		n := 0
		for _, title := range hs.titles(days[0], days[1]) {
			if title == "Journey" {
				n++
			}
		}
		if n != 1 {
			t.Errorf("from %v it shows %d times", days[0], n)
		}
	}
}

func TestDaysAreReadOnceUntilTheyChange(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	before := len(f.called("Occurrences"))
	hs.do(func() { hs.c.goTo(october(22)) })
	hs.do(func() { hs.c.views.refresh() })
	if got := len(f.called("Occurrences")); got != before {
		t.Errorf("read %d times for days it had", got-before)
	}
	hs.do(hs.c.Changed)
	if got := len(f.called("Occurrences")); got != before+1 {
		t.Errorf("read %d times after a change, want once", got-before)
	}
}

func TestTheKeysGoToDaysAndViews(t *testing.T) {
	for _, tc := range []struct {
		name string
		sym  xkb.Keysym
		mods app.Mods
		view viewKind
		day  widget.Date
	}{
		{"1", '1', 0, dayView, october(14)},
		{"2", '2', 0, workWeekView, october(14)},
		{"3", '3', 0, weekView, october(14)},
		{"4", '4', 0, monthView, october(14)},
		{"6", '6', 0, agendaView, october(14)},
		{"T", 't', 0, weekView, october(21)},
		{"T in capitals", 'T', app.ModShift, weekView, october(14)},
		{"Ctrl+Page Down", xkb.KeyPageDown, app.ModCtrl, weekView, october(21)},
		{"Ctrl+Page Up", xkb.KeyPageUp, app.ModCtrl, weekView, october(7)},
		{"an arrow outside of the view", xkb.KeyRight, 0, weekView, october(21)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hs := newHarness(t, aWeek(t)).start()
			hs.do(func() { hs.c.goTo(october(14)) })
			hs.key(nil, tc.sym, tc.mods)
			hs.run(func() {
				if hs.c.views.kind != tc.view || hs.c.day != tc.day {
					t.Errorf("shows %s at %v, want %s at %v", viewNames[hs.c.views.kind], hs.c.day, viewNames[tc.view], tc.day)
				}
				if hs.c.side.month.Selection() != hs.c.day {
					t.Errorf("the sidebar is at %v", hs.c.side.month.Selection())
				}
			})
		})
	}
}

func TestAWorkWeekIsFromMondayToFriday(t *testing.T) {
	hs := newHarnessWith(t, aWeek(t), setup{memory: remembering(t, Remembered{View: workWeekView})}).start()
	days := func() (widget.Date, int) { return hs.c.views.shown.(*hours).grid.Days() }
	hs.key(nil, xkb.KeyPageDown, app.ModCtrl)
	hs.run(func() {
		if first, n := days(); first != october(26) || n != 5 || hs.c.day != october(28) {
			t.Errorf("shows %d days from %v at %v", n, first, hs.c.day)
		}
	})
}

// A week shows three of its days where all of them have no room, and pages by
// what it shows. The other views and the paper have every day at any width.
func TestAWeekShowsTheDaysThereIsRoomFor(t *testing.T) {
	tokyo, err := config.ParseTimeZone("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	second := func(o *config.CalendarConfig) { o.SecondTimeZone = tokyo }
	for name, tc := range map[string]struct {
		view        viewKind
		width       int
		options     func(*config.CalendarConfig)
		first, next widget.Date
		days        int
		// printed is the first day on paper, and turns what paging is called.
		printed widget.Date
		turns   string
	}{
		"room for all":             {view: weekView, width: 560, first: october(19), next: october(26), days: 7, turns: "Forward", printed: october(19)},
		"no room":                  {view: weekView, width: 559, first: october(21), next: october(24), days: 3, turns: "Next 3 Days", printed: october(19)},
		"no room beside two zones": {view: weekView, width: 560, options: second, first: october(21), next: october(24), days: 3, turns: "Next 3 Days", printed: october(19)},
		"a work week":              {view: workWeekView, width: leastViewW, first: october(19), next: october(26), days: 5, turns: "Forward", printed: october(19)},
		"a day":                    {view: dayView, width: leastViewW, first: october(21), next: october(22), days: 1, turns: "Forward", printed: october(21)},
	} {
		t.Run(name, func(t *testing.T) {
			hs := newHarnessWith(t, aWeek(t), setup{memory: remembering(t, Remembered{View: tc.view}), options: tc.options}).start()
			lay := func(width int) {
				hs.run(func() {
					for range 2 {
						widget.ArrangeOwn(hs.c.Root(), render.Rect{W: width, H: windowHeight})
					}
				})
			}
			shows := func(when string, first widget.Date, days int) {
				t.Helper()
				hs.run(func() {
					if got, n := hs.c.views.shown.(*hours).grid.Days(); got != first || n != days {
						t.Errorf("%s it shows %d days from %v, want %d from %v", when, n, got, days, first)
					}
				})
			}
			lay(tc.width)
			shows("at first", tc.first, tc.days)
			hs.run(func() {
				if got, first := hs.c.views.shown.(*hours).page().title, hs.c.names.FormatDate(tc.printed); !strings.Contains(got, first) {
					t.Errorf("it prints %q, want it from %s", got, first)
				}
				if got := nextAction.TitleNow(locale.T(), hs.c); got != tc.turns {
					t.Errorf("the menu calls the next page %q, want %q", got, tc.turns)
				}
				if got := widget.Describe(hs.c.bar.turns[1].button).Name; got != tc.turns {
					t.Errorf("the button of the next page is %q, want %q", got, tc.turns)
				}
			})
			hs.key(nil, xkb.KeyPageDown, app.ModCtrl)
			shows("a page on", tc.next, tc.days)
			hs.key(nil, xkb.KeyPageUp, app.ModCtrl)
			shows("back again", tc.first, tc.days)
			if tc.view == weekView {
				lay(windowWidth)
				shows("with room again", october(19), 7)
				lay(tc.width)
				shows("without it once more", tc.first, tc.days)
			}
			if hs.c.day != october(21) {
				t.Errorf("it is at %v", hs.c.day)
			}
			hs.do(func() { hs.c.goTo(october(5)) })
			hs.key(nil, 't', 0)
			shows("today", tc.first, tc.days)
		})
	}
}

func TestTheTitleOpensAMonthToGoToADayOf(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	hs.key(nil, 'g', 0)
	hs.run(func() {
		if len(hs.popovers) != 1 {
			t.Fatalf("%d popovers", len(hs.popovers))
		}
	})
	cal := treetest.First[*widget.Calendar](t, hs.popovers[0].Content)
	hs.do(func() { cal.Select(october(5)) })
	hs.run(func() {
		if hs.c.day != october(5) {
			t.Errorf("went to %v", hs.c.day)
		}
	})
}

func (hs *harness) check(t *testing.T, name string) *widget.CheckButton {
	t.Helper()
	var found *widget.CheckButton
	hs.run(func() {
		for _, c := range treetest.All[*widget.CheckButton](hs.c.side.root) {
			if strings.HasPrefix(widget.Describe(c).Name, name) {
				found = c
			}
		}
	})
	if found == nil {
		t.Fatalf("no calendar %q in the sidebar", name)
	}
	return found
}

func TestTheSidebarHasTheCalendarsByAccount(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	var got []string
	items := 0
	hs.run(func() {
		for _, row := range hs.c.side.rows.Children() {
			said := widget.Describe(row)
			if said.Role == widget.RoleListItem {
				items++
				if said.Name != "" || said.Position != items || said.SetSize != 12 {
					t.Errorf("item %d reads %+v, want its place among 12 and its name left to its control", items, said)
				}
				said = widget.Describe(widget.AppendAccessibleChildren(row, nil)[0])
			}
			got = append(got, said.Name)
		}
	})
	want := []string{
		"Acme", "Work", "Team", "ada@example.org", "Personal", "Family", "On This Computer", "Private", "Subscriptions", "Holidays",
		"Todos", "Today", "Upcoming", "All", "Work", "Groceries", "Private",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the sidebar has %q, want %q", got, want)
	}
}

func TestUncheckingACalendarHidesItsEvents(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	hs.do(hs.check(t, "Team").Toggle)
	if got := hs.titles(october(19), october(25)); slices.Contains(got, "Demo") || !slices.Contains(got, "Standup") {
		t.Errorf("without Team there is %q", got)
	}
	if slices.Contains(f.shown(), "Team") {
		t.Error("the service still shows it")
	}
	hs.do(hs.check(t, "Team").Toggle)
	if got := hs.titles(october(19), october(25)); !slices.Contains(got, "Demo") {
		t.Errorf("with Team again there is %q", got)
	}
}

func TestACalendarThatCannotBeHiddenComesBackAndOffersToTryAgain(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	f.refuse("SetLook", errDown)
	hs.do(hs.check(t, "Team").Toggle)
	if !hs.check(t, "Team").Checked() {
		t.Error("the check stays off though nothing was hidden")
	}
	o := hs.said()
	if o.text != "Could not save the change" || o.label != "Try Again" {
		t.Fatalf("says %+v", o)
	}
	f.refuse("SetLook", nil)
	hs.do(o.do)
	if slices.Contains(f.shown(), "Team") {
		t.Error("trying again hides nothing")
	}
}

func TestATodoIsCheckedOffAndBackAndOffAgain(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	state := func() (out widget.EventTodo) {
		hs.run(func() {
			for _, e := range hs.c.book.Events(october(21), october(21)) {
				if e.Title == "Send the invoice" {
					out = e.Todo
				}
			}
		})
		return out
	}
	var id widget.EventID
	hs.run(func() {
		for _, e := range hs.c.book.Events(october(21), october(21)) {
			if e.Title == "Send the invoice" {
				id = e.ID
			}
		}
	})
	hs.do(func() { hs.c.toggle(id) })
	if state() != widget.TodoDone || hs.said().text != "Todo checked off" {
		t.Fatalf("it is %v and says %q", state(), hs.said().text)
	}
	hs.key(nil, 'z', app.ModCtrl)
	if state() != widget.TodoOpen {
		t.Error("Ctrl+Z leaves it checked off")
	}
	hs.key(nil, 'z', app.ModCtrl)
	if got := len(f.called("Undo")); got != 1 {
		t.Errorf("undid %d times with nothing left to undo", got)
	}
	hs.key(nil, 'z', app.ModCtrl|app.ModShift)
	if state() != widget.TodoDone {
		t.Error("Ctrl+Shift+Z does not check it off again")
	}
	hs.do(hs.said().do)
	if state() != widget.TodoOpen {
		t.Error("the toast does not undo it")
	}
}

func TestWhatChangedSinceIsNotUndone(t *testing.T) {
	for _, tc := range []struct {
		err  error
		says string
		undo bool
	}{
		{calendarapi.ErrChanged, "It has been changed since and cannot be undone", false},
		{errDown, "Could not undo the change", true},
	} {
		f := aWeek(t)
		hs := newHarness(t, f).start()
		hs.do(func() { hs.c.setDone(f.todos[0], true) })
		f.refuse("Undo", tc.err)
		hs.key(nil, 'z', app.ModCtrl)
		if o := hs.said(); o.text != tc.says || (o.do != nil) != tc.undo {
			t.Errorf("%v: says %+v", tc.err, o)
		}
	}
}

func TestACalendarThatDoesNotAnswerSaysSoAndIsAskedAgain(t *testing.T) {
	f := aWeek(t)
	f.refuse("Calendars", errDown)
	hs := newHarness(t, f).start()
	hs.run(func() {
		if !hs.c.views.nothing.Visible() || hs.c.views.stack.Visible() != "" && hs.c.views.stack.Bounds().W > 0 {
			t.Error("nothing says that the calendars cannot be read")
		}
	})
	f.refuse("Calendars", nil)
	hs.do(func() { treetest.First[*widget.Button](t, hs.c.views.nothing).OnClick() })
	hs.run(func() {
		if hs.c.views.nothing.Visible() {
			t.Error("the calendars are read and it still says they cannot be")
		}
	})
	if got := hs.titles(october(21), october(21)); !slices.Contains(got, "Standup") {
		t.Errorf("shows %q", got)
	}
}

func TestTheStatusLineSaysOnlyWhatIsWrong(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	says := func() (text string) {
		hs.run(func() {
			if hs.c.status.root.Visible() {
				text = i18n.Unisolated(hs.c.status.text.Text())
			}
		})
		return text
	}
	if says() != "" {
		t.Fatalf("with all well it says %q", says())
	}
	f.mu.Lock()
	f.calendars[0].State, f.calendars[0].Waiting = calendarapi.Offline, 2
	f.mu.Unlock()
	hs.do(hs.c.Changed)
	if want := "Offline. 2 changes are sent once you are connected."; says() != want {
		t.Errorf("says %q, want %q", says(), want)
	}
	f.refuse("Occurrences", errDown)
	hs.do(hs.c.Changed)
	if want := "Some days could not be read."; says() != want {
		t.Errorf("says %q, want %q", says(), want)
	}
	f.refuse("Occurrences", nil)
	hs.do(func() { hs.c.status.button.OnClick() })
	if !strings.HasPrefix(says(), "Offline") {
		t.Errorf("once it was read it says %q", says())
	}
}

func TestDeclinedEventsAreHiddenOnlyWhereTheUserWantsThat(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	if got := hs.titles(october(22), october(22)); !slices.Contains(got, "Company all hands") {
		t.Fatalf("a declined event is missing from %q", got)
	}
	hs.do(hs.c.toggleDeclined)
	if got := hs.titles(october(22), october(22)); slices.Contains(got, "Company all hands") {
		t.Errorf("a declined event is among %q", got)
	}
}

func TestTheWindowRemembersItsViewAndSidebar(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	hs.key(nil, '4', 0)
	hs.key(nil, xkb.KeyF9, 0)
	r, err := hs.memory.Recall()
	if err != nil || r.View != monthView || r.Sidebar != SidebarHidden {
		t.Fatalf("remembers %+v, %v", r, err)
	}
	again := newHarnessWith(t, aWeek(t), setup{memory: hs.memory}).start()
	again.run(func() {
		if again.c.views.kind != monthView || again.c.panes.sidebarShows() {
			t.Errorf("opens on %s, the sidebar shows: %v", viewNames[again.c.views.kind], again.c.panes.sidebarShows())
		}
	})
}

func TestTheSidebarIsOverTheViewsWhereThereIsLittleRoom(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	newFrames(t, hs, 620, 700)
	shows := func() (on bool) {
		hs.run(func() { on = hs.c.panes.sidebarShows() })
		return on
	}
	if shows() {
		t.Fatal("the sidebar covers a narrow window")
	}
	hs.key(nil, xkb.KeyF9, 0)
	if !shows() {
		t.Fatal("F9 does not open it")
	}
	hs.key(nil, xkb.KeyEscape, 0)
	if shows() {
		t.Error("Escape does not close it")
	}
	if r := hs.c.remembered.Value(); r.Sidebar != SidebarShown {
		t.Error("a sidebar closed over the views is remembered as hidden")
	}
}

func TestEveryKeyIsOnTheSheet(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	hs.key(nil, '?', 0)
	if len(hs.sheets) != 1 {
		t.Fatalf("%d sheets", len(hs.sheets))
	}
	listed, bound := 0, 0
	for _, s := range hs.sheets[0] {
		listed += len(s.Items)
	}
	for _, s := range keySections {
		for _, a := range s.Actions {
			bound += len(a.Keys)
		}
	}
	if listed != bound {
		t.Errorf("%d keys listed of %d", listed, bound)
	}
}

func TestWeeksBeginWhereTheRegionHasThem(t *testing.T) {
	hs := newHarnessWith(t, aWeek(t), setup{region: Region{TwelveHour: true}}).start()
	hs.run(func() {
		if first, _ := hs.c.views.shown.(*hours).grid.Days(); first != october(18) {
			t.Errorf("the week begins on %v, want Sunday the 18th", first)
		}
	})
}
