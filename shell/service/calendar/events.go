// Package calendar reads vdir calendars (one iCalendar file per event,
// as vdirsyncer and khal keep them), expands their events for a month,
// and fires their reminders. It never touches the network: syncing is
// left to the tool that fills the directories.
package calendar

import (
	"iter"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/ical"
)

// Attendee is one attendee a message reaches: their address and their
// name, "" without one.
type Attendee struct {
	Name, Addr string
}

// attendeesOf are those of an event with an address of mail.
func attendeesOf(e *ical.Entry) []Attendee {
	var out []Attendee
	for _, a := range e.Attendees {
		if a.Address == "" {
			continue
		}
		name := a.Name
		if name == a.Address {
			name = ""
		}
		out = append(out, Attendee{Name: name, Addr: a.Address})
	}
	return out
}

// calFile is a file of a source: its events, each with the times it repeats
// at, and whether any has an alarm.
type calFile struct {
	source  int
	series  []*ical.Series
	alarmed bool
}

// readEvents reads an iCalendar file, its days and floating times in loc. A
// file that is not well-formed is an error; the events that are not read
// whole are left out, and returned.
func readEvents(data []byte, loc *time.Location) (calFile, []ical.Entry, error) {
	c, err := ical.Read(data, loc)
	if err != nil {
		return calFile{}, nil, err
	}
	if faults := c.Faults(); len(faults) > 0 {
		return calFile{}, nil, faults[0].Err
	}
	events := c.Events()
	skipped := slices.DeleteFunc(slices.Clone(events), func(e ical.Entry) bool { return e.Err == nil })
	return calFile{
		series:  c.Series(),
		alarmed: slices.ContainsFunc(events, func(e ical.Entry) bool { return len(e.Alarms) > 0 }),
	}, skipped, nil
}

// occurrences are the times of the file's events that overlap
// [from, until).
func (f calFile) occurrences(from, until time.Time) iter.Seq[ical.Occurrence] {
	return func(yield func(ical.Occurrence) bool) {
		for _, s := range f.series {
			for o := range s.Occurrences(from, until) {
				if o.Entry.Type == ical.Event && o.Entry.Err == nil && !yield(o) {
					return
				}
			}
		}
	}
}
