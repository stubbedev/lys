package client

import (
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/calendar/internal/reminding"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	secondsOfMinute = int64(time.Minute / time.Second)
	secondsOfHour   = int64(time.Hour / time.Second)
	secondsOfDay    = dayHours * secondsOfHour
)

// The reminders that are offered for something at a time, and for whole days.
var (
	usualAlarms = mapped(config.CalendarReminders(), func(r config.CalendarReminder) calendarapi.Alarm {
		lead, _ := r.Lead()
		return reminding.Before(lead)
	})
	usualDayAlarms = []calendarapi.Alarm{reminding.Morning(0), reminding.Morning(1), reminding.Morning(2), reminding.Morning(weekLong)}
)

// lead is how many seconds before the start a comes, and false for one that
// does not follow it.
func lead(a calendarapi.Alarm) (int64, bool) {
	return -(a.Days*secondsOfDay + a.Seconds), a.At.IsZero() && !a.FromEnd
}

// alarms are the reminders to choose from after none at all, a among them.
func alarms(wholeDays bool, a *calendarapi.Alarm) (choices []calendarapi.Alarm, chosen int) {
	choices = usualAlarms
	if wholeDays {
		choices = usualDayAlarms
	}
	if a == nil {
		return choices, -1
	}
	want, follows := lead(*a)
	at := slices.IndexFunc(choices, func(o calendarapi.Alarm) bool {
		has, _ := lead(o)
		return follows && has == want
	})
	if at >= 0 {
		return choices, at
	}
	return append(slices.Clone(choices), *a), len(choices)
}

// sayAlarm is when a reminds.
func (c *Client) sayAlarm(a calendarapi.Alarm, wholeDays bool) string {
	t := locale.T()
	ahead, follows := lead(a)
	if !follows || ahead < 0 && !wholeDays {
		return t.Get("calendar-remind-custom")
	}
	count := func(message string, n int64) string { return t.Get(message, i18n.Int("count", n)) }
	if wholeDays {
		days := (ahead + secondsOfDay - 1) / secondsOfDay
		if ahead <= 0 {
			days = 0
		}
		at := days*secondsOfDay - ahead
		if at >= secondsOfDay {
			return t.Get("calendar-remind-custom")
		}
		return i18n.Unisolated(t.Get("calendar-remind-day", i18n.Int("count", days),
			i18n.Str("time", c.names.FormatTime(int(at/secondsOfHour), int(at%secondsOfHour/secondsOfMinute)))))
	}
	switch {
	case ahead == 0:
		return t.Get("calendar-remind-start")
	case ahead%secondsOfDay == 0:
		return count("calendar-remind-days", ahead/secondsOfDay)
	case ahead%secondsOfHour == 0:
		return count("calendar-remind-hours", ahead/secondsOfHour)
	default:
		return count("calendar-remind-minutes", ahead/secondsOfMinute)
	}
}

// offerAlarms has d offer the reminders for something at a time, or of whole
// days, the first of those it has chosen.
func (c *Client) offerAlarms(d *widget.Dropdown, has []calendarapi.Alarm, wholeDays bool) []calendarapi.Alarm {
	var first *calendarapi.Alarm
	if len(has) > 0 {
		first = &has[0]
	}
	choices, chosen := alarms(wholeDays, first)
	names := append([]string{locale.T().Get("calendar-remind-none")},
		mapped(choices, func(a calendarapi.Alarm) string { return c.sayAlarm(a, wholeDays) })...)
	d.SetItems(names, chosen+1)
	return choices
}

// newEventAlarms are the reminders of an event that starts at start until the
// user chooses others.
func (c *Client) newEventAlarms(start calendarapi.Moment) []calendarapi.Alarm {
	return reminding.For(c.cfg.Options.EventReminder, start)
}

// newTodoAlarms are the reminders of a todo planned for at until the user
// chooses others.
func (c *Client) newTodoAlarms(at calendarapi.Moment) []calendarapi.Alarm {
	return reminding.For(c.cfg.Options.TodoReminder, at)
}

// reminded is has with the first of its reminders the chosen one of choices,
// after none at all.
func reminded(has, choices []calendarapi.Alarm, chosen int) []calendarapi.Alarm {
	if len(has) > 0 {
		has = has[1:]
	}
	if chosen == 0 {
		return slices.Clone(has)
	}
	return append([]calendarapi.Alarm{choices[chosen-1]}, has...)
}
