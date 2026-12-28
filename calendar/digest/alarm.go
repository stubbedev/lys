package digest

import (
	"iter"
	"time"

	"github.com/stubbedev/lys/lib/ical"
)

// Alarm is a time of a series that is reminded of, and when.
type Alarm struct {
	Occurrence ical.Occurrence
	At         time.Time
}

// reach is how long before and after an occurrence the alarms of a series are.
type reach struct{ before, after time.Duration }

func (r *reach) take(e *ical.Entry) (relative bool) {
	for _, a := range e.Alarms {
		if !a.At.IsZero() {
			continue
		}
		relative = true
		first := time.Duration(a.Offset.Days)*24*time.Hour + a.Offset.Clock
		last := first + time.Duration(a.Repeat)*(time.Duration(a.Every.Days)*24*time.Hour+a.Every.Clock)
		r.before = max(r.before, -min(first, last)+e.Travel+margin)
		r.after = max(r.after, max(first, last)+margin)
	}
	return relative
}

// alarmsOf are when an occurrence reminds, a way to it taken off.
func alarmsOf(o ical.Occurrence, zone *time.Location) iter.Seq[time.Time] {
	return func(yield func(time.Time) bool) {
		for _, a := range o.Entry.Alarms {
			travel := o.Entry.Travel
			if !a.At.IsZero() {
				travel = 0
			}
			for at := range a.Times(o.Start.In(zone), o.End.In(zone)) {
				if !yield(at.Add(-travel)) {
					return
				}
			}
		}
	}
}

// reminding are the times of the series that may remind after a time, by when
// they start, and how long before one starts it reminds at the earliest.
func (s *Series) reminding(after time.Time, r Reader) (iter.Seq[ical.Occurrence], time.Duration) {
	var near reach
	var last time.Time
	goesOn := false
	for e := range s.times.Entries() {
		if len(e.Alarms) == 0 {
			continue
		}
		relative := near.take(e)
		goesOn = goesOn || relative && (e.RecurrenceID.IsZero() || e.ThisAndFuture)
		if start := e.Start.In(r.Zone).Add(margin); !e.Start.IsZero() && start.After(last) {
			last = start
		}
	}
	none := func(func(ical.Occurrence) bool) {}
	switch {
	case last.IsZero() && !s.Todo:
		return none, 0
	case s.Todo:
		o, open := s.Current()
		if !open || len(o.Entry.Alarms) == 0 {
			return none, 0
		}
		return func(yield func(ical.Occurrence) bool) { yield(o) }, near.before
	case goesOn:
		last = time.Time{}
	}
	return s.times.Occurrences(after.Add(-near.after), last), near.before
}

// barren is how many times in a row are gone through that do not remind, before
// no other is thought to.
const barren = 4000

// eachAlarm yields the alarms after a time until yield wants no more. The
// time it is given besides is one that no alarm still to come is before.
func (s *Series) eachAlarm(after time.Time, r Reader, yield func(a Alarm, settled time.Time) bool) {
	for e := range s.times.Entries() {
		for _, a := range e.Alarms {
			if s.Todo || r.off(e) || !a.At.After(after) {
				continue
			}
			o := ical.Occurrence{Entry: e, ID: e.RecurrenceID, Start: e.Start, End: e.End}
			if o.ID.IsZero() {
				o.ID = e.Start
			}
			if !yield(Alarm{o, a.At}, after) {
				return
			}
		}
	}
	occurrences, before := s.reminding(after, r)
	silent := 0
	for o := range occurrences {
		if silent++; silent > barren {
			return
		}
		if r.off(o.Entry) {
			continue
		}
		settled := o.Start.In(r.Zone).Add(-before)
		if !yield(Alarm{}, settled) {
			return
		}
		for at := range alarmsOf(o, r.Zone) {
			if !at.After(after) {
				continue
			}
			silent = 0
			if !yield(Alarm{o, at}, settled) {
				return
			}
		}
	}
}

// Next is when the series reminds first after a time, zero for never.
func (s *Series) Next(after time.Time, r Reader) time.Time {
	var next time.Time
	s.eachAlarm(after, r, func(a Alarm, settled time.Time) bool {
		if !next.IsZero() && !settled.Before(next) {
			return false
		}
		if !a.At.IsZero() && (next.IsZero() || a.At.Before(next)) {
			next = a.At
		}
		return true
	})
	return next
}

// Last is the alarm that is the last after a time and until another, false for
// none: what one that was not told of in time is told of.
func (s *Series) Last(after, until time.Time, r Reader) (Alarm, bool) {
	var last Alarm
	s.eachAlarm(after, r, func(a Alarm, settled time.Time) bool {
		if settled.After(until) {
			return false
		}
		if !a.At.IsZero() && !a.At.After(until) && !a.At.Before(last.At) {
			last = a
		}
		return true
	})
	return last, !last.At.IsZero()
}
