package ical

import (
	"errors"
	"fmt"
	"iter"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
)

// Action is what an alarm does.
type Action string

// The actions.
const (
	Display Action = "DISPLAY"
	Audio   Action = "AUDIO"
	Email   Action = "EMAIL"
)

// Alarm is a reminder of an entry (VALARM): at a time, or, where At is zero, an
// offset from when the entry starts or, FromEnd, ends; then Repeat times more,
// Every so long. An email has a subject, Summary, and goes to its attendees.
type Alarm struct {
	Action               Action
	At                   time.Time
	Offset               Span
	FromEnd              bool
	Repeat               int
	Every                Span
	Summary, Description string
	Attendees            []Attendee
}

func (a Alarm) equal(b Alarm) bool {
	return a.Action == b.Action && a.At.Equal(b.At) && a.Offset == b.Offset && a.FromEnd == b.FromEnd && a.Repeat == b.Repeat &&
		a.Every == b.Every && a.Summary == b.Summary && a.Description == b.Description && slices.EqualFunc(a.Attendees, b.Attendees, Attendee.equal)
}

// Times are when the alarm goes off for an entry from start to end.
func (a Alarm) Times(start, end time.Time) iter.Seq[time.Time] {
	return func(yield func(time.Time) bool) {
		at := a.At
		switch {
		case !at.IsZero():
		case a.FromEnd:
			at = a.Offset.After(end)
		default:
			at = a.Offset.After(start)
		}
		for i := 0; i <= a.Repeat && yield(at); i++ {
			at = a.Every.After(at)
		}
	}
}

// maxRepeat bounds how many times an alarm goes off again.
const maxRepeat = 1000

var errAlarm = errors.New("unreadable alarm")

func readAlarm(c *contentline.Component) (Alarm, error) {
	a := Alarm{
		Action: Action(strings.ToUpper(c.Text(propAction))), Summary: c.Text(propSummary), Description: c.Text(propDescription),
	}
	for _, l := range c.All(propAttendee) {
		a.Attendees = append(a.Attendees, attendeeOf(l))
	}
	trigger, ok := c.Prop(propTrigger)
	if !ok {
		return Alarm{}, fmt.Errorf("%w: no %s", errAlarm, propTrigger)
	}
	if strings.EqualFold(trigger.Param(contentline.ParamValue), valueDateTime) {
		m, err := (&zones{reader: time.UTC}).moment(contentline.Line{Name: propTrigger, Value: trigger.Value})
		if err != nil {
			return Alarm{}, fmt.Errorf("%w: %w", errAlarm, err)
		}
		a.At = m.Time
	} else {
		var err error
		if a.Offset, err = parseSpan(trigger.Value); err != nil {
			return Alarm{}, fmt.Errorf("%w: %w", errAlarm, err)
		}
		a.FromEnd = strings.EqualFold(trigger.Param(paramRelated), valueRelatedEnd)
	}
	repeat, ok := c.Prop(propRepeat)
	if !ok {
		return a, nil
	}
	n, err := strconv.Atoi(repeat.Value)
	if err != nil || n < 0 || n > maxRepeat {
		return Alarm{}, fmt.Errorf("%w: %s %q", errAlarm, propRepeat, repeat.Value)
	}
	every, err := parseSpan(c.Text(propDuration))
	if n > 0 && err != nil {
		return Alarm{}, fmt.Errorf("%w: %w", errAlarm, err)
	}
	a.Repeat, a.Every = n, every
	return a, nil
}

// check refuses an alarm that says when in two ways, or repeats without end.
func (a Alarm) check() error {
	switch {
	case a.Action == "":
		return fmt.Errorf("%w: no action", errAlarm)
	case !a.At.IsZero() && (a.Offset != Span{} || a.FromEnd):
		return fmt.Errorf("%w: at a time and an offset", errAlarm)
	case a.Repeat < 0 || a.Repeat > maxRepeat || a.Repeat > 0 && a.Every == Span{}:
		return fmt.Errorf("%w: repeated %d times", errAlarm, a.Repeat)
	case a.Action == Email && len(a.Attendees) == 0:
		return fmt.Errorf("%w: an email to nobody", errAlarm)
	}
	return nil
}

// writeTo makes c the alarm's component; summary stands in for what an alarm
// has to say and does not.
func (a Alarm) writeTo(c *contentline.Component, summary string) {
	c.Set(propAction, contentline.Line{Name: propAction, Value: string(a.Action)})
	trigger := contentline.Line{Name: propTrigger, Value: a.Offset.text()}
	switch {
	case !a.At.IsZero():
		trigger = contentline.Line{Name: propTrigger, Value: stamp(a.At)}.WithParam(contentline.ParamValue, valueDateTime)
	case a.FromEnd:
		trigger = trigger.WithParam(paramRelated, valueRelatedEnd)
	}
	c.Set(propTrigger, trigger)
	c.Set(propRepeat)
	c.Set(propDuration)
	if a.Repeat > 0 {
		c.Set(propRepeat, contentline.Line{Name: propRepeat, Value: strconv.Itoa(a.Repeat)})
		c.Set(propDuration, contentline.Line{Name: propDuration, Value: a.Every.text()})
	}
	if a.Action == Email && a.Summary == "" {
		a.Summary = summary
	}
	if a.Action != Audio && a.Description == "" {
		a.Description = summary
	}
	c.SetText(propSummary, a.Summary)
	c.SetText(propDescription, a.Description)
	writeAttendees(c, a.Attendees)
}

// writeAlarms makes c's alarms alarms: one that c has as it is, others in the
// place of those it has no more, what those have besides kept.
func writeAlarms(c *contentline.Component, alarms []Alarm, summary string) {
	type kept struct {
		comp  *contentline.Component
		alarm Alarm
	}
	var had []kept
	c.Kids = slices.DeleteFunc(slices.Clone(c.Kids), func(k *contentline.Component) bool {
		if k.Name != compAlarm {
			return false
		}
		a, err := readAlarm(k)
		if err == nil {
			had = append(had, kept{k, a})
		}
		return err == nil
	})
	comps := make([]*contentline.Component, len(alarms))
	for i, a := range alarms {
		if at := slices.IndexFunc(had, func(k kept) bool { return k.alarm.equal(a) }); at >= 0 {
			comps[i], had = had[at].comp, slices.Delete(had, at, at+1)
		}
	}
	for i, a := range alarms {
		if comps[i] != nil {
			continue
		}
		comps[i] = &contentline.Component{Name: compAlarm}
		if len(had) > 0 {
			comps[i], had = had[0].comp.Clone(), had[1:]
		}
		a.writeTo(comps[i], summary)
	}
	c.Kids = append(c.Kids, comps...)
}
