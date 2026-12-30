package shelllocale

import (
	"sync/atomic"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/strftime"
)

var (
	dayIDs   = [7]string{"cal-day-sunday", "cal-day-monday", "cal-day-tuesday", "cal-day-wednesday", "cal-day-thursday", "cal-day-friday", "cal-day-saturday"}
	monthIDs = [12]string{
		"cal-month-january", "cal-month-february", "cal-month-march", "cal-month-april", "cal-month-may", "cal-month-june",
		"cal-month-july", "cal-month-august", "cal-month-september", "cal-month-october", "cal-month-november", "cal-month-december",
	}
	shortDayIDs = [7]string{
		"cal-day-short-sunday", "cal-day-short-monday", "cal-day-short-tuesday", "cal-day-short-wednesday", "cal-day-short-thursday", "cal-day-short-friday", "cal-day-short-saturday",
	}
	shortMonthIDs = [12]string{
		"cal-month-short-january", "cal-month-short-february", "cal-month-short-march", "cal-month-short-april", "cal-month-short-may", "cal-month-short-june",
		"cal-month-short-july", "cal-month-short-august", "cal-month-short-september", "cal-month-short-october", "cal-month-short-november", "cal-month-short-december",
	}
)

// clockNames are the names of the language they were last asked in.
var clockNames atomic.Pointer[languageNames]

type languageNames struct {
	of    *i18n.Loader
	names strftime.Names
}

// ClockNames is the weekday, month and period names that every clock of lys
// writes a strftime format with, in the desktop's language.
func ClockNames() strftime.Names {
	l := Desktop()
	if kept := clockNames.Load(); kept != nil && kept.of == l {
		return kept.names
	}
	n := strftime.Names{AM: l.Get("cal-period-am"), PM: l.Get("cal-period-pm")}
	for d := range n.Weekdays {
		n.Weekdays[d], n.ShortWeekdays[d] = l.Get(dayIDs[d]), l.Get(shortDayIDs[d])
	}
	for m := range n.Months {
		n.Months[m], n.ShortMonths[m] = l.Get(monthIDs[m]), l.Get(shortMonthIDs[m])
	}
	clockNames.Store(&languageNames{of: l, names: n})
	return n
}
