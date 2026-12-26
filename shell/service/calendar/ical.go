// Package calendar reads vdir calendars (one iCalendar file per event,
// as vdirsyncer and khal keep them), expands their events for a month,
// and fires their reminders. It never touches the network: syncing is
// left to the tool that fills the directories.
package calendar

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
	"github.com/stubbedev/lys/lib/urischeme"
)

// Event is one VEVENT: a single event, or the series an RRULE expands.
type Event struct {
	UID         string
	Summary     string
	Location    string
	Description string
	// URL is the event's URL property, "" without one.
	URL       string
	Attendees []Attendee
	Start     time.Time
	End       time.Time
	AllDay    bool
	Alarms    []Alarm

	rule         *rule
	except       []time.Time
	recurrenceID time.Time
}

// Attendee is one ATTENDEE: the address its mailto: URI names and its
// common name, "" without one.
type Attendee struct {
	Name, Addr string
}

// Alarm is one VALARM: a trigger relative to the event's start (or its
// end), or at a fixed time.
type Alarm struct {
	Offset   time.Duration
	FromEnd  bool
	At       time.Time
	Absolute bool
}

func (a Alarm) trigger(start, end time.Time) time.Time {
	switch {
	case a.Absolute:
		return a.At
	case a.FromEnd:
		return end.Add(a.Offset)
	}
	return start.Add(a.Offset)
}

var errMalformed = errors.New("malformed iCalendar")

// Skip is an event Parse left out, and why.
type Skip struct {
	UID    string
	Reason string
}

// Parse reads an iCalendar document's events, interpreting dates and
// floating times in local. A document that is not well-formed is an
// error; an event using something unsupported is left out and listed
// in the skips.
func Parse(data string, local *time.Location) ([]Event, []Skip, error) {
	var (
		events []Event
		skips  []Skip
		stack  []string
		props  []contentline.Line
		alarm  []contentline.Line
		alarms [][]contentline.Line
	)
	for _, line := range contentline.Unfold(data) {
		p, err := contentline.ParseLine(line)
		if err != nil {
			return nil, nil, err
		}
		switch p.Name {
		case "BEGIN":
			stack = append(stack, strings.ToUpper(p.Value))
			switch stack[len(stack)-1] {
			case "VEVENT":
				props, alarms = nil, nil
			case "VALARM":
				alarm = nil
			}
			continue
		case "END":
			if len(stack) == 0 || stack[len(stack)-1] != strings.ToUpper(p.Value) {
				return nil, nil, fmt.Errorf("%w: END:%s does not close %v", errMalformed, p.Value, stack)
			}
			closed := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			switch {
			case closed == "VALARM" && len(stack) > 0 && stack[len(stack)-1] == "VEVENT":
				alarms = append(alarms, alarm)
			case closed == "VEVENT":
				ev, err := buildEvent(props, alarms, local)
				if err != nil {
					skips = append(skips, Skip{UID: propValue(props, "UID"), Reason: err.Error()})
					continue
				}
				events = append(events, ev)
			}
			continue
		}
		if len(stack) == 0 {
			return nil, nil, fmt.Errorf("%w: %s outside any component", errMalformed, p.Name)
		}
		switch stack[len(stack)-1] {
		case "VEVENT":
			props = append(props, p)
		case "VALARM":
			alarm = append(alarm, p)
		}
	}
	if len(stack) != 0 {
		return nil, nil, fmt.Errorf("%w: %v never ends", errMalformed, stack)
	}
	if len(events) == 0 && len(skips) == 0 && !strings.Contains(strings.ToUpper(data), "BEGIN:VCALENDAR") {
		return nil, nil, fmt.Errorf("%w: no VCALENDAR", errMalformed)
	}
	return applyOverrides(events), skips, nil
}

func applyOverrides(events []Event) []Event {
	series := map[string][]int{}
	for i := range events {
		if events[i].recurrenceID.IsZero() {
			series[events[i].UID] = append(series[events[i].UID], i)
		}
	}
	for i := range events {
		if events[i].recurrenceID.IsZero() {
			continue
		}
		events[i].rule = nil
		for _, j := range series[events[i].UID] {
			events[j].except = append(events[j].except, events[i].recurrenceID)
		}
	}
	return events
}

func propValue(props []contentline.Line, name string) string {
	for _, p := range props {
		if p.Name == name {
			return p.Value
		}
	}
	return ""
}

func buildEvent(props []contentline.Line, alarms [][]contentline.Line, local *time.Location) (Event, error) {
	var (
		ev       Event
		hasStart bool
		hasEnd   bool
		duration span
		hasDur   bool
	)
	for _, p := range props {
		switch p.Name {
		case "UID":
			ev.UID = p.Value
		case "SUMMARY":
			ev.Summary = contentline.Text(p.Value)
		case "LOCATION":
			ev.Location = contentline.Text(p.Value)
		case "DESCRIPTION":
			ev.Description = contentline.Text(p.Value)
		case "URL":
			ev.URL = p.Value
		case "ATTENDEE":
			if a, ok := attendeeOf(p); ok {
				ev.Attendees = append(ev.Attendees, a)
			}
		case "DTSTART":
			t, allDay, err := parseTime(p, local)
			if err != nil {
				return Event{}, fmt.Errorf("DTSTART: %w", err)
			}
			ev.Start, ev.AllDay, hasStart = t, allDay, true
		case "DTEND":
			t, _, err := parseTime(p, local)
			if err != nil {
				return Event{}, fmt.Errorf("DTEND: %w", err)
			}
			ev.End, hasEnd = t, true
		case "DURATION":
			d, err := parseDuration(p.Value)
			if err != nil {
				return Event{}, fmt.Errorf("DURATION: %w", err)
			}
			duration, hasDur = d, true
		case "RRULE":
			r, err := parseRule(p.Value, local)
			if err != nil {
				return Event{}, fmt.Errorf("RRULE: %w", err)
			}
			ev.rule = &r
		case "EXDATE":
			for value := range strings.SplitSeq(p.Value, ",") {
				p.Value = value
				t, _, err := parseTime(p, local)
				if err != nil {
					return Event{}, fmt.Errorf("EXDATE: %w", err)
				}
				ev.except = append(ev.except, t)
			}
		case "RECURRENCE-ID":
			t, _, err := parseTime(p, local)
			if err != nil {
				return Event{}, fmt.Errorf("RECURRENCE-ID: %w", err)
			}
			ev.recurrenceID = t
		case "RDATE":
			return Event{}, errors.New("RDATE is not supported")
		}
	}
	if !hasStart {
		return Event{}, errors.New("no DTSTART")
	}
	switch {
	case hasEnd:
	case hasDur:
		ev.End = duration.after(ev.Start)
	case ev.AllDay:
		ev.End = ev.Start.AddDate(0, 0, 1)
	default:
		ev.End = ev.Start
	}
	if ev.End.Before(ev.Start) {
		return Event{}, errors.New("DTEND before DTSTART")
	}
	for _, a := range alarms {
		alarm, err := parseAlarm(a, local)
		if err != nil {
			return Event{}, fmt.Errorf("VALARM: %w", err)
		}
		ev.Alarms = append(ev.Alarms, alarm)
	}
	return ev, nil
}

// attendeeOf reads an ATTENDEE whose address is a mailto: URI; any
// other is no attendee a message reaches.
func attendeeOf(p contentline.Line) (Attendee, bool) {
	if len(p.Value) <= len(urischeme.Mailto) || !strings.EqualFold(p.Value[:len(urischeme.Mailto)], urischeme.Mailto) {
		return Attendee{}, false
	}
	return Attendee{Name: p.Params["CN"], Addr: p.Value[len(urischeme.Mailto):]}, true
}

func parseAlarm(props []contentline.Line, local *time.Location) (Alarm, error) {
	for _, p := range props {
		if p.Name != "TRIGGER" {
			continue
		}
		if strings.EqualFold(p.Params["VALUE"], "DATE-TIME") {
			t, _, err := parseTime(p, local)
			if err != nil {
				return Alarm{}, err
			}
			return Alarm{At: t, Absolute: true}, nil
		}
		d, err := parseDuration(p.Value)
		if err != nil {
			return Alarm{}, err
		}
		return Alarm{Offset: d.approx(), FromEnd: strings.EqualFold(p.Params["RELATED"], "END")}, nil
	}
	return Alarm{}, errors.New("no TRIGGER")
}

func parseTime(p contentline.Line, local *time.Location) (time.Time, bool, error) {
	value := p.Value
	if strings.EqualFold(p.Params["VALUE"], "DATE") || len(value) == 8 {
		t, err := time.ParseInLocation("20060102", value, local)
		if err != nil {
			return time.Time{}, false, fmt.Errorf("date %q: %w", value, err)
		}
		return t, true, nil
	}
	loc := local
	if utc, ok := strings.CutSuffix(value, "Z"); ok {
		value, loc = utc, time.UTC
	} else if tzid := p.Params["TZID"]; tzid != "" {
		l, err := time.LoadLocation(strings.TrimPrefix(tzid, "/"))
		if err != nil {
			return time.Time{}, false, fmt.Errorf("unknown TZID %q", tzid)
		}
		loc = l
	}
	t, err := time.ParseInLocation("20060102T150405", value, loc)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("date-time %q: %w", p.Value, err)
	}
	return t, false, nil
}

type span struct {
	days  int
	clock time.Duration
}

func (s span) after(t time.Time) time.Time { return t.AddDate(0, 0, s.days).Add(s.clock) }

func (s span) approx() time.Duration { return time.Duration(s.days)*24*time.Hour + s.clock }

func parseDuration(value string) (span, error) {
	rest := value
	sign := 1
	switch {
	case strings.HasPrefix(rest, "-"):
		sign, rest = -1, rest[1:]
	case strings.HasPrefix(rest, "+"):
		rest = rest[1:]
	}
	rest, ok := strings.CutPrefix(rest, "P")
	if !ok || rest == "" {
		return span{}, fmt.Errorf("duration %q", value)
	}
	var s span
	inTime := false
	for rest != "" {
		if rest[0] == 'T' {
			inTime, rest = true, rest[1:]
			continue
		}
		i := 0
		for i < len(rest) && rest[i] >= '0' && rest[i] <= '9' {
			i++
		}
		if i == 0 || i == len(rest) {
			return span{}, fmt.Errorf("duration %q", value)
		}
		n, err := strconv.Atoi(rest[:i])
		if err != nil || n > 1<<20 {
			return span{}, fmt.Errorf("duration %q", value)
		}
		switch unit := rest[i]; {
		case !inTime && unit == 'W':
			s.days += 7 * n
		case !inTime && unit == 'D':
			s.days += n
		case inTime && unit == 'H':
			s.clock += time.Duration(n) * time.Hour
		case inTime && unit == 'M':
			s.clock += time.Duration(n) * time.Minute
		case inTime && unit == 'S':
			s.clock += time.Duration(n) * time.Second
		default:
			return span{}, fmt.Errorf("duration %q", value)
		}
		rest = rest[i+1:]
	}
	s.days *= sign
	s.clock *= time.Duration(sign)
	return s, nil
}
