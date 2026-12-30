package config

import (
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/stubbedev/lys/desktop/daytime"
	"github.com/stubbedev/lys/lib/jsontype"
)

// CalendarConfig is the calendar section: how the window of lys-calendar
// shows time, and when new entries remind.
//
// The Calendar application.
type CalendarConfig struct {
	// Shade the hours outside `work-hours` in the day and week views, as
	// weekends are.
	ShowWorkHours bool `cfg:"show-work-hours"`
	// When a working day begins (`from`) and ends (`to`), as HH:MM. Times to
	// meet are only proposed within them.
	WorkHours WorkHours `cfg:"work-hours"`
	// A second time zone, such as `America/New_York`, whose hours stand beside
	// your own in the day and week views. Empty for none.
	SecondTimeZone TimeZone `cfg:"second-time-zone"`
	// Number the weeks in the month view and in the small months.
	WeekNumbers bool `cfg:"week-numbers"`
	// When new events remind you, unless you choose otherwise for one. Those of
	// whole days do at 9 in the morning, of the day itself or of the day so
	// many days before.
	EventReminder CalendarReminder `cfg:"event-reminder"`
	// When new todos with a day remind you, unless you choose otherwise for
	// one. Those without a time do at 9 in the morning, of the day itself or of
	// the day so many days before.
	TodoReminder CalendarReminder `cfg:"todo-reminder"`
}

// DefaultsCalendar returns the schema defaults.
func DefaultsCalendar() CalendarConfig {
	return CalendarConfig{
		WorkHours:     mustWorkHours("09:00", "17:00"),
		EventReminder: CalendarReminderNone,
		TodoReminder:  CalendarReminderNone,
	}
}

// CalendarReminder is part of the calendar section's configuration.
//
// How long before something is due its reminder comes.
type CalendarReminder string

// CalendarReminder values.
const (
	// No reminder (default).
	CalendarReminderNone CalendarReminder = "none"
	// When it starts.
	CalendarReminderAtStart CalendarReminder = "at-start"
	// 5 minutes before.
	CalendarReminder5Minutes CalendarReminder = "5-minutes"
	// 10 minutes before.
	CalendarReminder10Minutes CalendarReminder = "10-minutes"
	// 15 minutes before.
	CalendarReminder15Minutes CalendarReminder = "15-minutes"
	// 30 minutes before.
	CalendarReminder30Minutes CalendarReminder = "30-minutes"
	// An hour before.
	CalendarReminder1Hour CalendarReminder = "1-hour"
	// 2 hours before.
	CalendarReminder2Hours CalendarReminder = "2-hours"
	// A day before.
	CalendarReminder1Day CalendarReminder = "1-day"
	// A week before.
	CalendarReminder1Week CalendarReminder = "1-week"
)

// CalendarReminders are those that remind, the latest first.
func CalendarReminders() []CalendarReminder {
	return []CalendarReminder{
		CalendarReminderAtStart, CalendarReminder5Minutes, CalendarReminder10Minutes, CalendarReminder15Minutes, CalendarReminder30Minutes,
		CalendarReminder1Hour, CalendarReminder2Hours, CalendarReminder1Day, CalendarReminder1Week,
	}
}

func (CalendarReminder) variants() []string {
	return names(append([]CalendarReminder{CalendarReminderNone}, CalendarReminders()...)...)
}

const calendarDay = 24 * time.Hour

var calendarLeads = map[CalendarReminder]time.Duration{
	CalendarReminderAtStart: 0, CalendarReminder5Minutes: 5 * time.Minute, CalendarReminder10Minutes: 10 * time.Minute,
	CalendarReminder15Minutes: 15 * time.Minute, CalendarReminder30Minutes: 30 * time.Minute, CalendarReminder1Hour: time.Hour,
	CalendarReminder2Hours: 2 * time.Hour, CalendarReminder1Day: calendarDay, CalendarReminder1Week: 7 * calendarDay,
}

// Lead is how long before the start r comes, false for none.
func (r CalendarReminder) Lead() (time.Duration, bool) {
	lead, ok := calendarLeads[r]
	if !ok && r != CalendarReminderNone {
		panic(fmt.Sprintf("config: %q is no reminder", string(r)))
	}
	return lead, ok
}

// WorkHours is a working day, refused at load when it does not end after it
// begins or a time is not HH:MM.
//
// The working day: `from` and `to` as `HH:MM`.
type WorkHours struct{ from, to daytime.Time }

type workHoursFields struct {
	// When work begins, as HH:MM.
	From string `cfg:"from,required"`
	// When work ends, as HH:MM: later than `from`.
	To string `cfg:"to,required"`
}

var errNoWorkHours = errors.New("work must end later in the day than it begins")

func parseWorkHours(f workHoursFields) (WorkHours, error) {
	from, to, err := parseTimeRange(f.From, f.To)
	if err != nil {
		return WorkHours{}, err
	}
	if !to.After(from) {
		return WorkHours{}, fmt.Errorf("%s-%s: %w", from, to, errNoWorkHours)
	}
	return WorkHours{from, to}, nil
}

func mustWorkHours(from, to string) WorkHours {
	h, err := parseWorkHours(workHoursFields{from, to})
	if err != nil {
		panic(err)
	}
	return h
}

// From is when work begins.
func (h WorkHours) From() daytime.Time { return h.from }

// To is when work ends.
func (h WorkHours) To() daytime.Time { return h.to }

// UnmarshalConfig implements Unmarshaler.
func (h *WorkHours) UnmarshalConfig(v any) error {
	var f workHoursFields
	if err := decodeValueStruct(reflect.ValueOf(&f).Elem(), v); err != nil {
		return err
	}
	parsed, err := parseWorkHours(f)
	if err != nil {
		return err
	}
	*h = parsed
	return nil
}

// MarshalConfig implements Marshaler.
func (h WorkHours) MarshalConfig() any { return timeRangeValue(h.from, h.to) }

func (WorkHours) configSchema(g *schemaGen) Schema {
	return g.structSchema(typeOf[workHoursFields]()).described(typeDoc(typeOf[WorkHours]()))
}

// parseTimeRange reads the two ends of a range of times of day.
func parseTimeRange(from, to string) (begins, ends daytime.Time, err error) {
	if begins, err = daytime.Parse(from); err != nil {
		return begins, ends, fmt.Errorf("from: %w", err)
	}
	if ends, err = daytime.Parse(to); err != nil {
		return begins, ends, fmt.Errorf("to: %w", err)
	}
	return begins, ends, nil
}

func timeRangeValue(from, to daytime.Time) map[string]any {
	return map[string]any{"from": from.String(), "to": to.String()}
}

// TimeZone is a zone of the tz database, or none, refused at load when the
// database has none of that name.
//
// A time zone by its name in the tz database, such as `Europe/London`, or
// empty for none.
type TimeZone struct {
	name string
	zone *time.Location
}

// ParseTimeZone finds the zone called name, none for "".
func ParseTimeZone(name string) (TimeZone, error) {
	if name == "" {
		return TimeZone{}, nil
	}
	zone, err := time.LoadLocation(name)
	if err != nil {
		return TimeZone{}, fmt.Errorf("the time zone %q: %w", name, err)
	}
	return TimeZone{name, zone}, nil
}

// Location is the zone, nil for none.
func (z TimeZone) Location() *time.Location { return z.zone }

// UnmarshalConfig implements Unmarshaler.
func (z *TimeZone) UnmarshalConfig(v any) error {
	name, ok := v.(string)
	if !ok {
		return invalidType(v, "a string")
	}
	parsed, err := ParseTimeZone(name)
	if err != nil {
		return err
	}
	*z = parsed
	return nil
}

// MarshalConfig implements Marshaler.
func (z TimeZone) MarshalConfig() any { return z.name }

func (TimeZone) configSchema(*schemaGen) Schema {
	return Schema{Type: jsontype.String, Description: typeDoc(typeOf[TimeZone]())}
}
