// Package wording says when things of a calendar are and how they repeat, in the
// desktop's language.
package wording

import (
	"strconv"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/strftime"
	"github.com/stubbedev/lys/ui/widget"
)

// Words says it for a reader in Zone, who writes days as Names has them.
type Words struct {
	Names      strftime.Names
	WeekStart  time.Weekday
	TwelveHour bool
	Zone       *time.Location
	Now        func() time.Time
}

// Today is the day it is.
func (w Words) Today() widget.Date { return widget.DateOf(w.Now().In(w.Zone)) }

// WeekEnd is the last day of the week it is.
func (w Words) WeekEnd() widget.Date { return w.Today().WeekStart(w.WeekStart).AddDays(6) }

// Date is d in short, with its year where that is another.
func (w Words) Date(d widget.Date) string {
	message := "calendar-short-date"
	if d.Year != w.Today().Year {
		message = "calendar-short-date-year"
	}
	return i18n.Unisolated(locale.T().Get(message,
		i18n.Str("weekday", w.Names.ShortWeekdays[d.Weekday()]), i18n.Str("day", strconv.Itoa(d.Day)),
		i18n.Str("month", w.Names.ShortMonths[d.Month-1]), i18n.Str("year", strconv.Itoa(d.Year))))
}

// Moment is the day of at, as today or tomorrow where it is, and its time where
// it has one.
func (w Words) Moment(at calendarapi.Moment) string {
	t := at.In(w.Zone)
	day, today := widget.DateOf(t), w.Today()
	text := w.Date(day)
	for off, message := range map[int]string{-1: "calendar-yesterday", 0: "calendar-today", 1: "calendar-tomorrow"} {
		if day == today.AddDays(off) {
			text = locale.T().Get(message)
		}
	}
	if at.Kind != calendarapi.Day {
		text += ", " + widget.EventCatalog{TwelveHour: w.TwelveHour}.FormatTime(t.Hour(), t.Minute())
	}
	return text
}
