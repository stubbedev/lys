package ical

import (
	"cmp"
	"fmt"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
)

// Busyness is how a time is taken.
type Busyness string

// The ways a time is taken.
const (
	Busy            Busyness = "BUSY"
	BusyTentative   Busyness = "BUSY-TENTATIVE"
	BusyUnavailable Busyness = "BUSY-UNAVAILABLE"
	NotBusy         Busyness = "FREE"
)

// Taken is a time that is taken, and how.
type Taken struct {
	Start, End time.Time
	How        Busyness
}

// FreeBusy is when somebody is busy between two times, or, with nothing taken,
// a question for it: who asks, and who it is about.
type FreeBusy struct {
	UID        string
	Organizer  *Person
	Attendees  []Attendee
	Start, End time.Time
	Stamp      time.Time
	Taken      []Taken
}

// FreeBusy are when the calendar says people are busy (VFREEBUSY).
func (c *Calendar) FreeBusy() ([]FreeBusy, error) {
	var out []FreeBusy
	for _, k := range c.tree.Named(compFreeBusy) {
		f := FreeBusy{UID: k.Text(propUID)}
		for name, at := range map[string]*time.Time{propStart: &f.Start, propEnd: &f.End, propStamp: &f.Stamp} {
			l, ok := k.Prop(name)
			if !ok {
				continue
			}
			m, err := c.zones.moment(l)
			if err != nil {
				return nil, fmt.Errorf("ical: %s: %w", compFreeBusy, err)
			}
			*at = m.Time
		}
		if l, ok := k.Prop(propOrganizer); ok {
			p := personOf(l)
			f.Organizer = &p
		}
		for _, l := range k.All(propAttendee) {
			f.Attendees = append(f.Attendees, attendeeOf(l))
		}
		for _, l := range k.All(propFreeBusy) {
			how := Busyness(cmp.Or(strings.ToUpper(l.Param(paramBusy)), string(Busy)))
			for value := range strings.SplitSeq(l.Value, ",") {
				p, err := c.zones.period(contentline.Line{Name: propFreeBusy, Value: value})
				if err != nil {
					return nil, fmt.Errorf("ical: %w", err)
				}
				f.Taken = append(f.Taken, Taken{Start: p.Start.Time, End: p.End.Time, How: how})
			}
		}
		out = append(out, f)
	}
	return out, nil
}

// NewFreeBusy is f as a message of product: a Request that asks, or a Reply
// that answers.
func NewFreeBusy(product string, method Method, f FreeBusy) *Calendar {
	k := &contentline.Component{Name: compFreeBusy}
	writeText(k, propUID, f.UID)
	writeStamp(k, propStamp, f.Stamp)
	writeStamp(k, propStart, f.Start)
	writeStamp(k, propEnd, f.End)
	if f.Organizer != nil {
		k.Set(propOrganizer, f.Organizer.line(propOrganizer, contentline.Line{}))
	}
	writeAttendees(k, f.Attendees)
	for _, t := range f.Taken {
		k.Lines = append(k.Lines, contentline.Line{Name: propFreeBusy, Value: stamp(t.Start) + "/" + stamp(t.End)}.WithParam(paramBusy, string(t.How)))
	}
	tree := blank(product)
	tree.Set(propMethod, contentline.Line{Name: propMethod, Value: string(method)})
	tree.Kids = []*contentline.Component{k}
	return calendarOf(tree, time.UTC)
}
