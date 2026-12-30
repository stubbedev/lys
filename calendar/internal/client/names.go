package client

import (
	"strconv"
	"time"

	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/strftime"
	"github.com/stubbedev/lys/ui/widget"
)

// Region is how the user's days are written and weeks begin.
type Region struct {
	WeekStart  time.Weekday
	TwelveHour bool
}

// names are the views' days, months and times in the desktop's language.
type names struct {
	widget.EventCatalog
	clock     strftime.Names
	weekStart time.Weekday
}

func newNames(clock strftime.Names, r Region) names {
	return names{TwelveHour: r.TwelveHour, clock: clock, weekStart: r.WeekStart}
}

func (n names) MonthName(m time.Month) string { return n.clock.Months[m-1] }

func (n names) ShortMonthName(m time.Month) string { return n.clock.ShortMonths[m-1] }

func (n names) WeekdayName(w time.Weekday) string { return n.clock.ShortWeekdays[w] }

func (n names) LongWeekdayName(w time.Weekday) string { return n.clock.Weekdays[w] }

func (n names) FirstWeekday() time.Weekday { return n.weekStart }

func (n names) FormatDate(d widget.Date) string { return n.date("calendar-date", d) }

func (n names) date(message string, d widget.Date) string {
	return i18n.Unisolated(locale.T().Get(message,
		i18n.Str("weekday", n.LongWeekdayName(d.Weekday())), i18n.Str("day", strconv.Itoa(d.Day)),
		i18n.Str("month", n.MonthName(d.Month)), i18n.Str("year", strconv.Itoa(d.Year))))
}

// longDate is a day with its weekday.
func (n names) longDate(d widget.Date) string { return n.date("calendar-long-date", d) }

func (n names) month(d widget.Date) string { return n.date("calendar-month", d) }

// months are the names of those of year.
func (n names) months(year int) []string {
	out := make([]string, yearLong)
	for i := range out {
		out[i] = n.month(widget.Date{Year: year, Month: time.January + time.Month(i), Day: 1})
	}
	return out
}

// span names the months of the days first to last.
func (n names) span(first, last widget.Date) string {
	if first.FirstOfMonth() == last.FirstOfMonth() {
		return n.month(first)
	}
	message := "calendar-months"
	if first.Year != last.Year {
		message = "calendar-months-years"
	}
	return i18n.Unisolated(locale.T().Get(message,
		i18n.Str("from", n.ShortMonthName(first.Month)), i18n.Str("from-year", strconv.Itoa(first.Year)),
		i18n.Str("to", n.ShortMonthName(last.Month)), i18n.Str("year", strconv.Itoa(last.Year))))
}

// longSpan is the days first to last, of one year, written out.
func (n names) longSpan(first, last widget.Date) string {
	if first == last {
		return n.longDate(first)
	}
	return i18n.Unisolated(locale.T().Get("calendar-days", i18n.Str("from", n.FormatDate(first)), i18n.Str("to", n.FormatDate(last))))
}

func (n names) clockTime(t time.Time) string { return n.FormatTime(t.Hour(), t.Minute()) }
