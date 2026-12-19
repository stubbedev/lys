package bar

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/i18n"
	shelllocales "github.com/stubbedev/lys/desktop/i18n/locales/shell"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/strftime"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/calendar"
	"github.com/stubbedev/lys/ui/widget"
)

func icsEvent(uid, summary, start, end string) string {
	return icsEventAt(uid, summary, "Room 2", start, end)
}

func icsEventAt(uid, summary, location, start, end string) string {
	return "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:" + uid + "\r\nSUMMARY:" + summary + "\r\nLOCATION:" + location + "\r\nDTSTART:" + start + "\r\nDTEND:" + end + "\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
}

func calendarFixture(t *testing.T) (string, *calendar.Store) {
	t.Helper()
	return calendarOf(t, map[string]string{
		"standup.ics": icsEvent("standup", "Standup", "20270310T090000", "20270310T091500"),
		"review.ics":  icsEvent("review", "Review", "20270310T140000", "20270310T150000"),
		"offsite.ics": icsEvent("offsite", "Offsite", "20270322", "20270324"),
	})
}

func calendarOf(t *testing.T, files map[string]string) (string, *calendar.Store) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	store := calendar.NewStore(fakeclock.New(), time.Local)
	t.Cleanup(store.Close)
	if err := store.Configure([]calendar.Source{{Dir: dir, Color: "var(--accent)"}}); err != nil {
		t.Fatal(err)
	}
	return dir, store
}

func calendarViewWith(t *testing.T, store *calendar.Store) *calendarView {
	t.Helper()
	return openView(t, calendarContext(t, store), calendarDropdown).(*calendarView)
}

func calendarContext(t *testing.T, store *calendar.Store) ModuleContext {
	t.Helper()
	cfg := config.Defaults()
	cfg.Clock.Format = mustStrftimeFormat(t, "%H:%M")
	ctx := newTestContext(t, cfg)
	ctx.Calendar = store
	return ctx
}

func TestCalendarDropdownMarksDaysAndListsTheAgenda(t *testing.T) {
	_, store := calendarFixture(t)
	v := calendarViewWith(t, store)
	if !widget.IsVisible(v.agenda) {
		t.Fatal("the agenda is hidden with a calendar configured")
	}
	doOnLoopOf(v.ctx, func() { v.cal.ShowMonth(widget.Date{Year: 2027, Month: time.March, Day: 1}) })
	var marked []int
	for d := 1; d <= 31; d++ {
		if v.cal.DayMarked(widget.Date{Year: 2027, Month: time.March, Day: d}) {
			marked = append(marked, d)
		}
	}
	if !slices.Equal(marked, []int{10, 22, 23}) {
		t.Errorf("marked days %v, want 10, 22 and 23", marked)
	}

	doOnLoopOf(v.ctx, func() { v.cal.Select(widget.Date{Year: 2027, Month: time.March, Day: 10}) })
	labels := treetest.Labels(v.agenda)
	want := []string{"09:00 – 09:15", "Standup", "Room 2", "14:00 – 15:00", "Review", "Room 2"}
	if !slices.Equal(labels, want) {
		t.Errorf("agenda for March 10 = %q, want %q", labels, want)
	}
	if got := v.cal.Detail(widget.Date{Year: 2027, Month: time.March, Day: 10}); got != "Standup\nReview" {
		t.Errorf("the day's tooltip = %q", got)
	}

	doOnLoopOf(v.ctx, func() { v.cal.Select(widget.Date{Year: 2027, Month: time.March, Day: 23}) })
	if labels := treetest.Labels(v.agenda); len(labels) != 3 || labels[0] != i18n.T("dropdown-calendar-all-day") || labels[1] != "Offsite" {
		t.Errorf("agenda for March 23 = %q, want the all-day offsite", labels)
	}
	doOnLoopOf(v.ctx, func() { v.cal.Select(widget.Date{Year: 2027, Month: time.March, Day: 11}) })
	if labels := treetest.Labels(v.agenda); !slices.Equal(labels, []string{i18n.T("dropdown-calendar-no-events")}) {
		t.Errorf("agenda for an empty day = %q", labels)
	}

	doOnLoopOf(v.ctx, func() { v.cal.ShowMonth(widget.Date{Year: 2027, Month: time.April, Day: 1}) })
	if v.cal.DayMarked(widget.Date{Year: 2027, Month: time.March, Day: 10}) {
		t.Error("a month change kept the previous month's marks")
	}
}

func TestCalendarDropdownFollowsAnEditedFile(t *testing.T) {
	dir, store := calendarFixture(t)
	changes, stop := store.Changes()
	defer stop()
	v := calendarViewWith(t, store)
	doOnLoopOf(v.ctx, func() { v.cal.Select(widget.Date{Year: 2027, Month: time.March, Day: 10}) })
	if err := os.WriteFile(filepath.Join(dir, "review.ics"), []byte(icsEvent("review", "Retro", "20270310T140000", "20270310T150000")), 0o600); err != nil {
		t.Fatal(err)
	}
	for !slices.Contains(treetest.Labels(v.agenda), "Retro") {
		waittest.For(t, changes, "a change to the edited calendar")
		doOnLoopOf(v.ctx, v.refreshEvents)
	}
}

func TestCalendarDropdownWithoutCalendarsShowsNoAgenda(t *testing.T) {
	store := calendar.NewStore(fakeclock.New(), time.Local)
	t.Cleanup(store.Close)
	v := calendarViewWith(t, store)
	if widget.IsVisible(v.agenda) || widget.IsVisible(v.agendaRule) {
		t.Error("an agenda shows without any calendar configured")
	}
	doOnLoopOf(v.ctx, func() { v.cal.Select(widget.Date{Year: 2027, Month: time.March, Day: 10}) })
	if v.cal.Detail(widget.Date{Year: 2027, Month: time.March, Day: 10}) != "" {
		t.Error("a day has a detail without calendars")
	}
}

func TestClockLabelShowsTheNextEvent(t *testing.T) {
	_, store := calendarFixture(t)
	cfg := config.DefaultsClock()
	cfg.Format = mustStrftimeFormat(t, "%H:%M {{ next_event }}")
	at := func(day, hour, minute int) time.Time {
		return time.Date(2027, time.March, day, hour, minute, 0, 0, time.Local)
	}
	for _, tc := range []struct {
		now  time.Time
		want string
	}{
		{at(10, 8, 0), "08:00 09:00 Standup"},
		{at(10, 9, 1), "09:01 14:00 Review"},
		{at(9, 20, 0), "20:00 Wed 09:00 Standup"},
		{at(10, 15, 0), "15:00 "},
	} {
		if got := clockLabel(cfg, store, tc.now, strftime.English); got != tc.want {
			t.Errorf("label at %v = %q, want %q", tc.now, got, tc.want)
		}
	}
	twelve := cfg
	twelve.Format = mustStrftimeFormat(t, "%I:%M %p {{ next_event }}")
	if got := clockLabel(twelve, store, at(10, 13, 0), strftime.English); got != "01:00 PM 2:00 PM Review" {
		t.Errorf("12-hour label = %q", got)
	}
	plain := cfg
	plain.Format = mustStrftimeFormat(t, "%H:%M")
	if got := clockLabel(plain, store, at(10, 8, 0), strftime.English); got != "08:00" {
		t.Errorf("a format without the placeholder = %q", got)
	}
	if got := clockLabel(cfg, nil, at(10, 8, 0), strftime.English); got != "08:00 " {
		t.Errorf("no calendar store = %q", got)
	}
}

// clockNamesIn is barview.ClockNames in one of the shell's languages.
func clockNamesIn(t *testing.T, lang string) strftime.Names {
	t.Helper()
	l, err := i18n.Select(i18n.NewAssets(shelllocales.FS), []i18n.LangID{i18n.MustLangID(lang)})
	if err != nil {
		t.Fatal(err)
	}
	return barview.ClockNames(l)
}

func TestTheClockLabelNamesDaysAndMonthsInTheShellLanguage(t *testing.T) {
	_, store := calendarFixture(t)
	french, english := clockNamesIn(t, "fr"), clockNamesIn(t, "en-US")
	if english != strftime.English {
		t.Errorf("the en-US names %+v are not strftime's English %+v", english, strftime.English)
	}
	cfg := config.DefaultsClock()
	cfg.Format = mustStrftimeFormat(t, "%a %b %d %I:%M %p")
	now := time.Date(2026, time.November, 7, 19, 55, 0, 0, time.Local)
	if got, want := clockLabel(cfg, nil, now, french), "sam. nov. 07 07:55 PM"; got != want {
		t.Errorf("fr label = %q, want %q", got, want)
	}
	if got, want := clockLabel(cfg, nil, now, english), "Sat Nov 07 07:55 PM"; got != want {
		t.Errorf("en-US label = %q, want %q", got, want)
	}
	cfg.Format = mustStrftimeFormat(t, "%A %-d %B {{ next_event }}")
	if got, want := clockLabel(cfg, store, time.Date(2027, time.March, 9, 20, 0, 0, 0, time.Local), french), "mardi 9 mars mer. 09:00 Standup"; got != want {
		t.Errorf("fr label with the next event = %q, want %q", got, want)
	}
}

func TestTheClockPeriodIsInTheShellLanguage(t *testing.T) {
	cfg := config.DefaultsClock()
	cfg.Format = mustStrftimeFormat(t, "%I:%M %p")
	morning := time.Date(2026, time.November, 7, 7, 55, 0, 0, time.Local)
	evening := time.Date(2026, time.November, 7, 19, 55, 0, 0, time.Local)
	for _, tc := range []struct {
		lang, morning, evening string
	}{
		{"en-US", "07:55 AM", "07:55 PM"},
		{"fr", "07:55 AM", "07:55 PM"},
		{"es", "07:55 a. m.", "07:55 p. m."},
		{"pt", "07:55 a.m.", "07:55 p.m."},
		{"nl", "07:55 a.m.", "07:55 p.m."},
	} {
		names := clockNamesIn(t, tc.lang)
		if got := clockLabel(cfg, nil, morning, names); got != tc.morning {
			t.Errorf("%s morning label = %q, want %q", tc.lang, got, tc.morning)
		}
		if got := clockLabel(cfg, nil, evening, names); got != tc.evening {
			t.Errorf("%s evening label = %q, want %q", tc.lang, got, tc.evening)
		}
	}
}

func TestTheAgendaTimeCarriesTheShellLanguagesPeriod(t *testing.T) {
	at := time.Date(2026, time.March, 4, 15, 7, 0, 0, time.UTC)
	spanish := clockNamesIn(t, "es")
	if got, want := clockText(at, clock12h, spanish), "3:07 p. m."; got != want {
		t.Errorf("Spanish 12-hour agenda time = %q, want %q", got, want)
	}
	if got, want := clockText(at, clock24h, spanish), "15:07"; got != want {
		t.Errorf("Spanish 24-hour agenda time = %q, want %q, without a period", got, want)
	}
	if got, want := clockText(at, clock12h, clockNamesIn(t, "en-US")), "3:07 PM"; got != want {
		t.Errorf("English 12-hour agenda time = %q, want %q", got, want)
	}
}

func TestACalendarUnderTildeIsReadUnderTheHomeItIsGiven(t *testing.T) {
	cfg := config.DefaultsClock()
	cfg.Calendars = []config.CalendarSource{{Path: "~/cal"}, {Path: "/srv/cal"}, {Path: "~other/cal"}}
	got := calendarSources(cfg, "/home/u")
	if got[0].Dir != "/home/u/cal" || got[1].Dir != "/srv/cal" || got[2].Dir != "~other/cal" {
		t.Errorf("sources %+v, want ~ as /home/u and the rest as written", got)
	}
}
