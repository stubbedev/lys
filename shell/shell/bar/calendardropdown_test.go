package bar

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/strftime"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// The calendar speaks the shell's catalog and week start: month and
// weekday names come from the cal-* messages, the first column from
// calendar-weekday-start.
func TestCalendarNamesAreTheShells(t *testing.T) {
	cfg := config.Defaults()
	cfg.Clock.CalendarWeekdayStart = config.WeekStartMonday
	v := openView(t, newTestContext(t, cfg), calendarDropdown).(*calendarView)
	names := v.names
	if got := names.MonthName(time.October); got != shelllocale.T("cal-month-october") {
		t.Errorf("October = %q, want the catalog's", got)
	}
	if got := names.WeekdayName(time.Saturday); got != shelllocale.T("cal-weekday-sat") {
		t.Errorf("Saturday = %q, want the catalog's", got)
	}
	if names.FirstWeekday() != time.Monday {
		t.Errorf("first weekday = %v, want the configured Monday", names.FirstWeekday())
	}
	saturday := newTestContext(t, config.Defaults())
	saturday.Region.WeekStart = time.Saturday
	def := openView(t, saturday, calendarDropdown).(*calendarView)
	if n := def.names; n.FirstWeekday() != time.Saturday {
		t.Errorf("the default week starts %v, want the locale's Saturday", n.FirstWeekday())
	}
	cfg.Clock.CalendarWeekdayStart = config.WeekStartSunday
	sunday := newTestContext(t, cfg)
	sunday.Region.WeekStart = time.Saturday
	if n := openView(t, sunday, calendarDropdown).(*calendarView).names; n.FirstWeekday() != time.Sunday {
		t.Errorf("a week set to start on Sunday starts %v under a Saturday locale", n.FirstWeekday())
	}
}

// The calendar opens on today's month with today picked; Today brings
// both back after a month step and another pick.
func TestCalendarViewNavigatesAndSelects(t *testing.T) {
	cfg := config.Defaults()
	cfg.Clock.Format = mustStrftimeFormat(t, "%I:%M %p")
	cfg.Clock.DropdownShowSeconds = false
	ctx := newTestContext(t, cfg)
	v := openView(t, ctx, calendarDropdown).(*calendarView)
	today := widget.DateOf(time.Now())
	if v.cal.Selection() != today || v.cal.Shown() != today.FirstOfMonth() {
		t.Errorf("opens on %v picking %v, want today %v", v.cal.Shown(), v.cal.Selection(), today)
	}
	if !v.ampm.Visible() || v.seconds.Visible() {
		t.Error("12h without seconds: the AM/PM shows and the seconds hide")
	}
	doOnLoopOf(ctx, func() {
		if v.toToday.Visible() {
			t.Error("Today is offered on today")
		}
		v.cal.ShowMonth(today.AddMonths(2))
		if !v.toToday.Visible() {
			t.Error("Today is not offered on another month")
		}
		v.cal.Select(today.AddMonths(2))
		v.toToday.OnClick()
		if v.toToday.Visible() {
			t.Error("Today is still offered on today")
		}
	})
	if v.cal.Shown() != today.FirstOfMonth() || v.cal.Selection() != today {
		t.Errorf("Today left %v picking %v, want today's month and today", v.cal.Shown(), v.cal.Selection())
	}
	if got := v.dayName.Text(); got != shelllocale.ClockNames().Weekdays[time.Now().Weekday()] {
		t.Errorf("day name = %q", got)
	}
}

// Across midnight the tick moves today; within a day it leaves it.
func TestCalendarTodayFollowsTheClock(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	v := openView(t, ctx, calendarDropdown).(*calendarView)
	start := v.today
	doOnLoopOf(ctx, v.tick)
	if v.today != start {
		t.Errorf("a same-day tick moved today to %v", v.today)
	}
	tomorrow := time.Now().AddDate(0, 0, 1)
	doOnLoopOf(ctx, func() {
		v.ctx.Clock = fakeWallAt(tomorrow)
		v.tick()
	})
	if v.today != widget.DateOf(tomorrow) {
		t.Errorf("after midnight today = %v, want %v", v.today, widget.DateOf(tomorrow))
	}
}

// The section is lys-ui's Calendar, which owns
// the month title, the navigation and the grid: no hand-built grid.
func TestCalendarSectionIsTheLysUICalendar(t *testing.T) {
	v := openView(t, newTestContext(t, config.Defaults()), calendarDropdown).(*calendarView)
	section := classedBox(t, v, "cal-section")
	var cals int
	walkTree(section, func(w widget.Widget) bool {
		if _, ok := w.(*widget.Calendar); ok {
			cals++
		}
		return true
	})
	if cals != 1 {
		t.Fatalf("cal-section holds %d calendars, want one", cals)
	}
	for _, gone := range []string{"cal-grid", "cal-grid-wrap", "cal-day", "cal-nav"} {
		if findByClass(v, gone) != nil {
			t.Errorf("the hand-built %s survived", gone)
		}
	}
	today := findButton(v, "cal-today-btn")
	if today == nil || !today.HasClass(css.Ghost) || !today.HasClass(css.Small) {
		t.Error("the Today button is not a small ghost button")
	}
}

// The clock row's show-seconds class follows the clock config and
// stops the separator blink; the ampm shows only in 12h.
func TestCalendarClockRowCarriesTheStateClasses(t *testing.T) {
	cfg := config.Defaults()
	cfg.Clock.Format = mustStrftimeFormat(t, "%I:%M %p")
	cfg.Clock.DropdownShowSeconds = true
	ctx := newTestContext(t, cfg)
	v := openView(t, ctx, calendarDropdown).(*calendarView)
	if !v.timeRow.HasClass("show-seconds") || !v.ampm.Visible() {
		t.Errorf("12h with seconds: classes = %v, ampm %v; want show-seconds and the ampm", v.timeRow.Classes(), v.ampm.Visible())
	}
	format := mustStrftimeFormat(t, "%H:%M")
	doOnLoopOf(ctx, func() {
		cfg.Clock.Format = format
		cfg.Clock.DropdownShowSeconds = false
		v.tick()
	})
	if v.timeRow.HasClass("show-seconds") || v.ampm.Visible() {
		t.Errorf("24h without seconds: classes = %v, ampm %v; want neither", v.timeRow.Classes(), v.ampm.Visible())
	}
}

// The month grid takes the whole width of its section, wider than the
// grid's natural size, and never more than the section has.
func TestCalendarFillsItsSection(t *testing.T) {
	ctx := styledContext(t, config.Defaults())
	v := openView(t, ctx, calendarDropdown).(*calendarView)
	w, _, _ := dropdownDims(config.DropdownCalendar, ctx.Config)
	var section, cal render.Rect
	var natural widget.Size
	doOnLoopOf(ctx, func() {
		card := dropdownTree(dropdownPanel(config.DropdownCalendar, ctx.Config, v).content, ctx.Config)
		ctx.Theme.Attach(card)
		sz := widget.SizeWithinAsChild(card, widget.Size{W: w, H: 4000})
		card.Arrange(render.Rect{W: sz.W, H: sz.H})
		section = treetest.WithClass(v, "cal-section")[0].(*widget.Box).Bounds()
		cal = v.cal.Bounds()
		natural = widget.SizeWithinAsChild(v.cal, widget.Size{W: 4000, H: 4000})
	})
	if natural.W >= section.W {
		t.Fatalf("the section (%dpx) leaves the grid (%dpx) no room to fill", section.W, natural.W)
	}
	if cal.X != section.X || cal.W != section.W {
		t.Errorf("the grid spans x %d..%d, want the section's %d..%d", cal.X, cal.X+cal.W, section.X, section.X+section.W)
	}
}

func mustStrftimeFormat(t *testing.T, s string) config.StrftimeFormat {
	t.Helper()
	f, err := config.ParseStrftimeFormat(s)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// The hero and the agenda show the hour the same way: unpadded on the
// 12-hour clock, two digits on the 24-hour one.
func TestCalendarHeroAndAgendaShowTheSameHour(t *testing.T) {
	at := time.Date(2026, time.March, 4, 3, 7, 9, 0, time.UTC)
	for _, c := range []struct {
		format, hero, agenda string
	}{
		{"%I:%M %p", "3", "3:07 AM"},
		{"%H:%M", "03", "03:07"},
	} {
		cfg := config.Defaults()
		cfg.Clock.Format = mustStrftimeFormat(t, c.format)
		ctx := newTestContext(t, cfg)
		ctx.Clock = fakeWallAt(at)
		v := openView(t, ctx, calendarDropdown).(*calendarView)
		doOnLoopOf(ctx, v.tick)
		if got := v.hours.Text(); got != c.hero {
			t.Errorf("%s: the hero shows the hour %q, want %q", c.format, got, c.hero)
		}
		if got := clockText(at, clockTimesOf(cfg.Clock.Format), strftime.English); got != c.agenda {
			t.Errorf("%s: the agenda shows %q, want %q", c.format, got, c.agenda)
		}
	}
}

// The hero ticks on the next second only while it shows seconds;
// without them it waits for the next minute.
func TestCalendarTicksOnlyWhenTheHeroChanges(t *testing.T) {
	at := time.Date(2026, time.March, 4, 3, 7, 9, 250*int(time.Millisecond), time.UTC)
	if got := calendarTickDelay(at, true); got != 750*time.Millisecond {
		t.Errorf("with seconds the next tick is in %v, want 750ms", got)
	}
	if got := calendarTickDelay(at, false); got != 50*time.Second+750*time.Millisecond {
		t.Errorf("without seconds the next tick is in %v, want the next minute", got)
	}
	onMinute := time.Date(2026, time.March, 4, 3, 8, 0, 0, time.UTC)
	if got := calendarTickDelay(onMinute, false); got != time.Minute {
		t.Errorf("on the minute the next tick is in %v, want a full minute", got)
	}
}

func TestAClockFormatWithAnHourOfTwelveOrAPeriodShowsTheTwelveHourClock(t *testing.T) {
	for format, want := range map[string]bool{"%-I:%M": true, "%H:%M": false} {
		if got := clockTimesOf(mustStrftimeFormat(t, format)).showsPeriod; got != want {
			t.Errorf("%q shows the 12-hour clock: %v, want %v", format, got, want)
		}
	}
	at := time.Date(2026, time.March, 4, 15, 0, 0, 0, time.UTC)
	if got := clockTimesFor(true).forecastHour.FormatIn(at, strftime.English); got != "3 PM" {
		t.Errorf("the 12-hour forecast hour is %q, want 3 PM", got)
	}
	if got := clockTimesFor(false).forecastHour.FormatIn(at, strftime.English); got != "15:00" {
		t.Errorf("the 24-hour forecast hour is %q, want 15:00", got)
	}
}
