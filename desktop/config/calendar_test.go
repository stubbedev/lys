package config

import (
	"testing"
	"time"
)

func TestTheCalendarSectionReads(t *testing.T) {
	cfg, err := LoadFile(writeFile(t, t.TempDir(), "config.yaml", `calendar:
  show-work-hours: true
  work-hours: {from: "07:30", to: "15:00"}
  second-time-zone: Asia/Tokyo
  week-numbers: true
  event-reminder: 10-minutes
  todo-reminder: 1-day
`))
	if err != nil {
		t.Fatal(err)
	}
	c := cfg.Calendar
	if !c.ShowWorkHours || c.WorkHours != mustWorkHours("07:30", "15:00") || !c.WeekNumbers {
		t.Errorf("calendar = %+v", c)
	}
	if zone := c.SecondTimeZone.Location(); zone == nil || zone.String() != "Asia/Tokyo" {
		t.Errorf("second time zone = %v, want Asia/Tokyo", zone)
	}
	if lead, ok := c.EventReminder.Lead(); !ok || lead != 10*time.Minute {
		t.Errorf("events remind %v before (%v), want 10m", lead, ok)
	}
	if lead, ok := c.TodoReminder.Lead(); !ok || lead != calendarDay {
		t.Errorf("todos remind %v before (%v), want a day", lead, ok)
	}
}

func TestTheCalendarSectionIsOffByDefault(t *testing.T) {
	c := DefaultsCalendar()
	if c.ShowWorkHours || c.WeekNumbers || c.SecondTimeZone.Location() != nil {
		t.Errorf("calendar = %+v, want nothing on", c)
	}
	for _, r := range []CalendarReminder{c.EventReminder, c.TodoReminder} {
		if _, ok := r.Lead(); ok {
			t.Errorf("%q reminds by default", r)
		}
	}
}

func TestBadCalendarValuesKeepTheDefault(t *testing.T) {
	for _, value := range []string{
		`work-hours: {from: "17:00", to: "09:00"}`, `work-hours: {from: "09:00", to: "09:00"}`, `work-hours: {from: "9", to: "17:00"}`,
		`work-hours: {from: "09:00", to: "24:00"}`, `second-time-zone: Mars/Olympus`, `second-time-zone: 3`, `event-reminder: sometimes`, `todo-reminder: 3-days`,
	} {
		t.Run(value, func(t *testing.T) {
			cfg, err := LoadFile(writeFile(t, t.TempDir(), "config.yaml", "calendar:\n  "+value+"\n"))
			if err == nil {
				t.Error("loaded without a diagnostic")
			}
			if cfg.Calendar != DefaultsCalendar() {
				t.Errorf("calendar = %+v, want the defaults", cfg.Calendar)
			}
		})
	}
}

func TestEveryCalendarReminderHasALead(t *testing.T) {
	for _, v := range CalendarReminderNone.variants() {
		if _, ok := CalendarReminder(v).Lead(); ok == (CalendarReminder(v) == CalendarReminderNone) {
			t.Errorf("%q reminds: %v", v, ok)
		}
	}
}
