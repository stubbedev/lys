package ical

import (
	"iter"
	"math"
	"slices"
	"time"
)

// Series is the entries of one UID: one entry, the times it repeats at, and
// what some of those are instead; or, of an invitation to some of the times
// alone, those.
type Series struct {
	UID string

	reader *time.Location
	// base is the entry the others change, nil for none, and plan its rule.
	base *Entry
	plan *plan
	// parts are the entries that tell of the series' times, from base's on.
	parts []part
	// single are the entries that tell of one time each.
	single []*Entry
	// dates are the times besides the rule's, in order; except, those that are
	// none, or are a single entry's; and exceptDays the days that have none.
	dates              []Period
	except, exceptDays []int64
	// lead is how much sooner or later than its place in the rule an entry may
	// be, or how long it may last, in seconds.
	lead int64
}

// part is an entry that tells of the times of a series from one on, moved by so
// many seconds of the clock.
type part struct {
	entry *Entry
	from  int64
	moved int64
}

// Occurrence is one time of an entry: which, by when its series has it (its
// RECURRENCE-ID), and when it is.
type Occurrence struct {
	Entry          *Entry
	ID, Start, End Moment
}

// Series are the calendar's events and todos, together by their UID, in the
// order it has them.
func (c *Calendar) Series() []*Series {
	var out []*Series
	of := map[string]*Series{}
	add := func(e *Entry) *Series {
		s := &Series{UID: e.UID, reader: c.zones.reader}
		out = append(out, s)
		if _, ok := of[e.UID]; !ok && e.UID != "" {
			of[e.UID] = s
		}
		return s
	}
	for i := range c.entries {
		if e := &c.entries[i]; e.RecurrenceID.IsZero() {
			add(e).base = e
		}
	}
	for i := range c.entries {
		e := &c.entries[i]
		if e.RecurrenceID.IsZero() {
			continue
		}
		s, ok := of[e.UID]
		if !ok {
			s = add(e)
		}
		s.instead(e)
	}
	for _, s := range out {
		first := of[s.UID]
		if first != nil && first != s {
			for _, e := range first.single {
				if !e.ThisAndFuture {
					s.leaveOut(e.RecurrenceID)
				}
			}
		}
	}
	for _, s := range out {
		s.settle()
	}
	return out
}

// instead takes in an entry that tells of a time of the series, the newest of
// two that tell of the same.
func (s *Series) instead(e *Entry) {
	at := slices.IndexFunc(s.single, func(o *Entry) bool {
		return o.RecurrenceID.Equal(e.RecurrenceID) && o.ThisAndFuture == e.ThisAndFuture
	})
	switch {
	case at < 0:
		s.single = append(s.single, e)
	case e.Sequence >= s.single[at].Sequence:
		s.single[at] = e
	}
}

func (s *Series) leaveOut(m Moment) {
	if s.base == nil {
		return
	}
	at := s.base.anchor()
	if m.Kind == Day && at.Kind != Day {
		s.exceptDays = append(s.exceptDays, floorDiv(m.wall(), daySeconds))
		return
	}
	s.except = append(s.except, at.wallIn(m))
}

// settle makes the series ready to tell of its times.
func (s *Series) settle() {
	if s.base == nil || s.base.anchor().IsZero() {
		return
	}
	at := s.base.anchor()
	s.parts = []part{{entry: s.base, from: math.MinInt64}}
	s.single = slices.DeleteFunc(slices.Clone(s.single), func(e *Entry) bool {
		if !e.ThisAndFuture {
			s.leaveOut(e.RecurrenceID)
			return false
		}
		id := e.anchor().wallIn(e.RecurrenceID)
		s.parts = append(s.parts, part{e, at.wallIn(e.RecurrenceID), e.anchor().wall() - id})
		return true
	})
	slices.SortStableFunc(s.parts, func(a, b part) int { return compareInt(a.from, b.from) })
	for _, m := range s.base.Except {
		s.leaveOut(m)
	}
	slices.Sort(s.except)
	if r := s.base.Rule; r != nil && r.Every != Unread {
		s.plan = newPlan(*r, at)
	} else {
		s.dates = append(s.dates, Period{Start: at})
	}
	s.dates = append(s.dates, s.base.Dates...)
	slices.SortStableFunc(s.dates, func(a, b Period) int { return compareInt(at.wallIn(a.Start), at.wallIn(b.Start)) })
	s.dates = slices.CompactFunc(s.dates, func(a, b Period) bool { return at.wallIn(a.Start) == at.wallIn(b.Start) })
	s.lead = daySeconds
	for _, p := range s.parts {
		moved := max(p.moved, -p.moved)
		if p.entry != s.base {
			moved += daySeconds
		}
		length := int64(p.entry.over(p.entry.anchor()).Time.Sub(p.entry.anchor().Time) / time.Second)
		s.lead = max(s.lead, moved+length+daySeconds)
	}
}

func compareInt(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// over is when the entry is over if it is from start: as long as the entry is,
// a day for one of a day that does not say, or no time.
func (e *Entry) over(start Moment) Moment {
	from := e.anchor()
	switch {
	case e.Start.IsZero() || e.End.IsZero():
		if start.Kind == Day {
			return start.withWall(start.wall() + daySeconds)
		}
		return start
	case start.Kind == Day:
		return start.withWall(start.wall() + e.End.wall() - from.wall())
	}
	return Moment{Time: start.Time.Add(e.End.Time.Sub(from.Time)), Kind: start.Kind}
}

// Entries are what the series is made of: its entry, where it has one, and
// those of the times that are otherwise.
func (s *Series) Entries() iter.Seq[*Entry] {
	return func(yield func(*Entry) bool) {
		if s.base != nil && !yield(s.base) {
			return
		}
		for _, e := range s.instances() {
			if !yield(e) {
				return
			}
		}
	}
}

// Current is the first time of a todo that is not done, or, false, its last.
func (s *Series) Current() (Occurrence, bool) {
	var main Occurrence
	for e := range s.Entries() {
		main.Entry = e
		break
	}
	if main.Entry == nil || main.Entry.Untimed() {
		return main, main.Entry != nil && main.Entry.DoneAt().IsZero()
	}
	last := main
	for o := range s.Occurrences(time.Time{}, time.Time{}) {
		if o.Entry.DoneAt().IsZero() {
			return o, true
		}
		last = o
	}
	return last, false
}

// At is the time that id, an Occurrence's ID, names, false for none.
func (s *Series) At(id Moment) (Occurrence, bool) {
	o, _, ok := s.at(id)
	return o, ok
}

func holds(sorted []int64, v int64) bool {
	_, ok := slices.BinarySearch(sorted, v)
	return ok
}

// excepted reports a time of the rule or the dates that is none.
func (s *Series) excepted(wall int64) bool {
	return holds(s.except, wall) || slices.Contains(s.exceptDays, floorDiv(wall, daySeconds))
}

// place is the time wall as the entry that tells of it has it, until end, or as
// long as the entry is where that is zero.
func (s *Series) place(wall int64, end Moment) Occurrence {
	at := len(s.parts) - 1
	for s.parts[at].from > wall {
		at--
	}
	p := s.parts[at]
	id := s.base.anchor().withWall(wall)
	o := Occurrence{Entry: p.entry, ID: id, Start: id, End: end}
	if p.entry != s.base {
		own := p.entry.anchor()
		o.Start = own.withWall(own.wallIn(id) + p.moved)
	}
	if end.IsZero() {
		o.End = p.entry.over(o.Start)
	}
	return o
}

// Overlaps reports whether what is from start to end is for some of the time
// from from until to, or for ever where to is zero; of no length, whether it
// begins in it.
func Overlaps(start, end, from, to time.Time) bool {
	if !to.IsZero() && !start.Before(to) {
		return false
	}
	return end.After(from) || end.Equal(start) && !start.Before(from)
}

// within reports an occurrence that overlaps the time from from to to.
func (s *Series) within(o Occurrence, from, to time.Time) bool {
	return Overlaps(o.Start.In(s.reader), o.End.In(s.reader), from, to)
}

// lastWall is the end of time: the first second past the year 9999, the last a
// calendar can write.
const lastWall = 253402300800

// Occurrences are the series' times that are, for some of their length, from
// from until to, or for ever where to is zero, by when they start. What came
// before from is not gone through, however long ago the series began.
func (s *Series) Occurrences(from, to time.Time) iter.Seq[Occurrence] {
	return func(yield func(Occurrence) bool) { s.each(from, to, yield) }
}

func (s *Series) each(from, to time.Time, yield func(Occurrence) bool) {
	waiting := queue{reader: s.reader}
	for _, e := range s.single {
		at := e.anchor()
		if o := (Occurrence{Entry: e, ID: e.RecurrenceID, Start: at, End: e.over(at)}); !at.IsZero() && s.within(o, from, to) {
			waiting.add(o)
		}
	}
	if s.base == nil || s.base.anchor().IsZero() {
		waiting.flush(yield)
		return
	}
	own := s.base.anchor()
	for _, d := range s.dates {
		if wall := own.wallIn(d.Start); !s.excepted(wall) {
			if o := s.place(wall, s.endOf(d)); s.within(o, from, to) {
				waiting.add(o)
			}
		}
	}
	if s.plan == nil {
		waiting.flush(yield)
		return
	}
	w := s.walk(from, to)
	s.eachRuled(&w, &waiting, from, to, yield)
}

// endOf is when a time of the series' dates is over, zero where it does not
// say.
func (s *Series) endOf(d Period) Moment {
	if d.End.IsZero() {
		return Moment{}
	}
	own := s.base.anchor()
	return own.withWall(own.wallIn(d.End))
}

// walk goes through the rule's times that may be in the time from from to to.
func (s *Series) walk(from, to time.Time) walk {
	own := s.base.anchor()
	clock := func(t time.Time) int64 { return own.wallIn(At(t.In(s.reader))) }
	limit := int64(lastWall)
	if !to.IsZero() {
		limit = min(limit, clock(to)+s.lead+daySeconds)
	}
	w := newWalk(s.plan, limit)
	if !from.IsZero() {
		w.seek(clock(from) - s.lead)
	}
	return w
}

// eachRuled yields the times of the rule between those waiting.
func (s *Series) eachRuled(w *walk, waiting *queue, from, to time.Time, yield func(Occurrence) bool) {
	var last time.Time
	moves := len(s.parts) > 1
	for wall, ok := w.next(); ok; wall, ok = w.next() {
		if s.excepted(wall) || s.dated(wall) {
			continue
		}
		o := s.place(wall, Moment{})
		if !last.IsZero() && !o.ID.Time.After(last) {
			continue
		}
		last = o.ID.Time
		if !moves && !to.IsZero() && !o.Start.In(s.reader).Before(to) {
			break
		}
		if !s.within(o, from, to) {
			continue
		}
		if !moves && waiting.empty() {
			if !yield(o) {
				return
			}
			continue
		}
		waiting.add(o)
		settled := o.Start.In(s.reader)
		if moves {
			settled = o.ID.In(s.reader).Add(-time.Duration(s.lead) * time.Second)
		}
		if !waiting.until(settled, yield) {
			return
		}
	}
	waiting.flush(yield)
}

// dated reports a time that is one of the series' dates too.
func (s *Series) dated(wall int64) bool {
	own := s.base.anchor()
	_, ok := slices.BinarySearchFunc(s.dates, wall, func(d Period, wall int64) int { return compareInt(own.wallIn(d.Start), wall) })
	return ok
}

// queue is occurrences waiting for those before them, by when they start.
type queue struct {
	reader *time.Location
	list   []Occurrence
}

func (q *queue) empty() bool { return len(q.list) == 0 }

func (q *queue) add(o Occurrence) {
	start := o.Start.In(q.reader)
	at, _ := slices.BinarySearchFunc(q.list, start, func(a Occurrence, start time.Time) int {
		if a.Start.In(q.reader).After(start) {
			return 1
		}
		return -1
	})
	q.list = slices.Insert(q.list, at, o)
}

// until yields those that start until settled, false once yield wants no more.
func (q *queue) until(settled time.Time, yield func(Occurrence) bool) bool {
	for len(q.list) > 0 && !q.list[0].Start.In(q.reader).After(settled) {
		o := q.list[0]
		q.list = q.list[1:]
		if !yield(o) {
			return false
		}
	}
	return true
}

func (q *queue) flush(yield func(Occurrence) bool) {
	for _, o := range q.list {
		if !yield(o) {
			return
		}
	}
}
