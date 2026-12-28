// Package digest is what a calendar is found by: for each of its series the
// months it is in, whether it goes on for ever, and when it reminds next.
package digest

import (
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/ical"
)

// Reader is who reads a calendar: the zone they are in, and whether a person
// is they.
type Reader struct {
	Zone *time.Location
	Me   func(ical.Person) bool
}

// Answer is what the reader said to the invitation of e, "" where they are not
// invited.
func (r Reader) Answer(e *ical.Entry) ical.Answer {
	at := slices.IndexFunc(e.Attendees, func(a ical.Attendee) bool { return r.Me(a.Person) })
	if at < 0 || e.Organizer != nil && r.Me(*e.Organizer) {
		return ""
	}
	return e.Attendees[at].Answer
}

// off reports an entry that does not take place, for the reader.
func (r Reader) off(e *ical.Entry) bool {
	return e.Err != nil || e.Cancelled() || r.Answer(e) == ical.Declined
}

// Series is a series of a calendar: the entries of a UID.
type Series struct {
	UID  string
	Todo bool
	// Entry is what the series is but for the times that are otherwise.
	Entry *ical.Entry
	times *ical.Series
}

// Extent is when a series is, as it is found by.
type Extent struct {
	// Open is a series that goes on for ever, or for so long that its months
	// are not told, from First on; Months are those of any other, in order.
	Open   bool
	First  time.Time
	Months []int
}

// Month is the month t is in, counted in UTC.
func Month(t time.Time) int {
	t = t.UTC()
	return t.Year()*12 + int(t.Month()) - 1
}

// maxMonths and maxTimes are how many months a series is told by, and how many
// times are gone through for it, before it counts as Open.
const (
	maxMonths = 120
	maxTimes  = 4000
)

// margin is how much earlier or later than read a time may be for a reader in
// another zone.
const margin = 26 * time.Hour

// Of are the series of c, one for each UID.
func Of(c *ical.Calendar) []Series {
	var out []Series
	seen := map[string]bool{}
	for _, times := range c.Series() {
		if seen[times.UID] {
			continue
		}
		seen[times.UID] = true
		for main := range times.Entries() {
			out = append(out, Series{UID: times.UID, Todo: main.Type == ical.Todo, Entry: main, times: times})
			break
		}
	}
	return out
}

// Personal reports a series that is another for another reader: its times come
// at another moment in another zone, or somebody is invited to it.
func (s *Series) Personal() bool {
	for e := range s.times.Entries() {
		if e.Start.Kind != ical.Instant || e.End.Kind != ical.Instant || len(e.Attendees) > 0 {
			return true
		}
	}
	return false
}

// Asked reports an invitation that r did not answer.
func (s *Series) Asked(r Reader) bool {
	for e := range s.times.Entries() {
		if !s.Todo && !e.Cancelled() && r.Answer(e) == ical.AnswerNeeded {
			return true
		}
	}
	return false
}

// endless reports a rule that names no end.
func endless(r *ical.Rule) bool {
	return r != nil && r.Every != ical.Unread && r.Count == 0 && r.Until.IsZero()
}

// Extent finds when the series is.
func (s *Series) Extent(r Reader) Extent {
	x := Extent{Open: endless(s.Entry.Rule)}
	told := 0
	for o := range s.times.Occurrences(time.Time{}, time.Time{}) {
		start, end := o.Start.In(r.Zone).Add(-margin), o.End.In(r.Zone).Add(margin)
		if x.First.IsZero() || start.Before(x.First) {
			x.First = start
		}
		if x.Open {
			break
		}
		first, last := Month(start), Month(end)
		if len(x.Months) > 0 {
			first = max(first, x.Months[len(x.Months)-1]+1)
		}
		if told++; told > maxTimes || len(x.Months)+last-first >= maxMonths {
			x.Open, x.Months = true, nil
			break
		}
		for m := first; m <= last; m++ {
			x.Months = append(x.Months, m)
		}
	}
	return x
}

// Done is when a todo was done, every time of it, zero for not.
func (s *Series) Done() time.Time {
	if s.untimed() {
		return doneAt(s.Entry)
	}
	if _, open := s.Current(); open {
		return time.Time{}
	}
	var done time.Time
	for o := range s.times.Occurrences(time.Time{}, time.Time{}) {
		if at := doneAt(o.Entry); at.After(done) {
			done = at
		}
	}
	return done
}

// untimed reports a todo that is neither planned nor due.
func (s *Series) untimed() bool { return s.Entry.Start.IsZero() && s.Entry.End.IsZero() }

// doneAt is when a todo was done, or called off, zero for neither. One that
// does not say when was done as long ago as can be.
func doneAt(e *ical.Entry) time.Time {
	switch {
	case !e.Completed.IsZero():
		return e.Completed
	case e.Status == ical.StatusCompleted || e.Cancelled():
		if e.Modified.IsZero() {
			return time.Unix(1, 0).UTC()
		}
		return e.Modified
	}
	return time.Time{}
}

// DoneAt is when the todo of a time was done, zero for not yet.
func DoneAt(o ical.Occurrence) time.Time { return doneAt(o.Entry) }

// Current is the first time of a todo that is not done, or, false, its last.
func (s *Series) Current() (ical.Occurrence, bool) {
	if s.untimed() {
		return ical.Occurrence{Entry: s.Entry}, doneAt(s.Entry).IsZero()
	}
	var last ical.Occurrence
	for o := range s.times.Occurrences(time.Time{}, time.Time{}) {
		if doneAt(o.Entry).IsZero() {
			return o, true
		}
		last = o
	}
	if last.Entry == nil {
		return ical.Occurrence{Entry: s.Entry}, false
	}
	return last, false
}

// At is the time of the series that id names, a todo's of none for the zero
// Moment.
func (s *Series) At(id ical.Moment) (ical.Occurrence, bool) {
	if id.IsZero() {
		return ical.Occurrence{Entry: s.Entry}, s.untimed()
	}
	return s.times.At(id)
}

// Within are the times of the series in the range, max of them at most.
func (s *Series) Within(from, to time.Time, limit int) []ical.Occurrence {
	var out []ical.Occurrence
	for o := range s.times.Occurrences(from, to) {
		if o.Entry.Err != nil {
			continue
		}
		if len(out) == limit {
			break
		}
		out = append(out, o)
	}
	return out
}

// Words are what a series is searched by: what it is called, where it is, and
// what else it says, with who comes to it.
func (s *Series) Words() (summary, location, rest string) {
	parts := []string{s.Entry.Description}
	parts = append(parts, s.Entry.Categories...)
	if s.Entry.Organizer != nil {
		parts = append(parts, s.Entry.Organizer.Name, s.Entry.Organizer.Address)
	}
	for _, a := range s.Entry.Attendees {
		parts = append(parts, a.Name, a.Address)
	}
	return s.Entry.Summary, s.Entry.Location, strings.Join(parts, "\n")
}
