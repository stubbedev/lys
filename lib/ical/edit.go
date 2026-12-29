package ical

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
)

// Scope is which times of a series an edit is of.
type Scope int

// The scopes.
const (
	This Scope = iota
	ThisAndLater
	All
)

// Edit is which times of a series to change or delete: those of Scope, from
// the time that is its ID, an Occurrence's, on. Now is when, and NewUID the UID
// of the series that begins where a change of this and later ones parts it.
type Edit struct {
	UID    string
	ID     Moment
	Scope  Scope
	Now    time.Time
	NewUID string
}

// Edited is what an edit makes of a calendar: the calendar, nil for one with
// nothing left in it, and, of a series it parted, the one that begins there.
type Edited struct{ Calendar, Later *Calendar }

var (
	// ErrNoOccurrence is an edit of a time that a calendar does not have.
	ErrNoOccurrence = errors.New("no such time in the calendar")
	// ErrScope is an edit that its scope does not allow.
	ErrScope = errors.New("one time of a series does not repeat by itself")
)

// Shown is the occurrence as an entry: its series', at the occurrence's own
// time. An edit of it is what Change takes.
func (o Occurrence) Shown() Entry {
	e := *o.Entry
	switch {
	case e.Start.IsZero():
		e.End = o.Start
	case e.End.IsZero():
		e.Start = o.Start
	default:
		e.Start, e.End = o.Start, o.End
	}
	return e
}

// target is what an edit is of: a series, the one of its times, and where the
// series has that, by its clock.
type target struct {
	*Series
	Edit
	occurrence Occurrence
	wall       int64
}

func (c *Calendar) target(at Edit) (target, error) {
	for _, s := range c.Series() {
		if s.UID != at.UID {
			continue
		}
		t := target{Series: s, Edit: at}
		var ok bool
		if t.occurrence, t.wall, ok = s.at(at.ID); ok {
			return t, nil
		}
		break
	}
	return target{}, fmt.Errorf("%w: %q at %s", ErrNoOccurrence, at.UID, at.ID.text())
}

// at is the series' time id, and where its rule has it.
func (s *Series) at(id Moment) (Occurrence, int64, bool) {
	for _, e := range s.single {
		if e.RecurrenceID.Equal(id) || s.base != nil && s.wallOf(e.RecurrenceID) == s.wallOf(id) {
			at := e.anchor()
			wall := int64(0)
			if s.base != nil {
				wall = s.wallOf(id)
			}
			return Occurrence{Entry: e, ID: e.RecurrenceID, Start: at, End: e.over(at)}, wall, true
		}
	}
	if s.base == nil {
		return Occurrence{}, 0, false
	}
	if s.base.anchor().IsZero() {
		return Occurrence{Entry: s.base}, 0, id.IsZero()
	}
	wall := s.wallOf(id)
	if s.excepted(wall) || !s.tells(wall) {
		return Occurrence{}, 0, false
	}
	at, dated := slices.BinarySearchFunc(s.dates, wall, func(d Period, wall int64) int { return compareInt(s.wallOf(d.Start), wall) })
	if dated {
		return s.place(wall, s.endOf(s.dates[at])), wall, true
	}
	return s.place(wall, Moment{}), wall, true
}

// wallOf is what the series' clock shows at m.
func (s *Series) wallOf(m Moment) int64 {
	at := s.base.anchor()
	return at.wallIn(m)
}

// tells reports a time of the rule or the dates, excepted or not.
func (s *Series) tells(wall int64) bool {
	if s.dated(wall) {
		return true
	}
	if s.plan == nil {
		return false
	}
	w := newWalk(s.plan, wall+1)
	w.seek(wall)
	for at, ok := w.next(); ok; at, ok = w.next() {
		if at == wall {
			return true
		}
	}
	return false
}

// toldBefore is how many times the rule has before wall.
func (s *Series) toldBefore(wall int64) int {
	if s.plan == nil {
		return 0
	}
	w := newWalk(s.plan, wall)
	w.seek(wall)
	told := w.told
	for _, ok := w.next(); ok; _, ok = w.next() {
		told++
	}
	return told
}

func (s *Series) repeats() bool { return s.base != nil && s.base.Repeats() }

// Change makes to of a time of a series, and of those its scope adds: what to
// has other than the occurrence's Shown, it changes. A time that is an entry of
// its own keeps what that one has other than its series.
func (c *Calendar) Change(at Edit, to Entry) (Edited, error) {
	t, err := c.target(at)
	if err != nil {
		return Edited{}, fmt.Errorf("ical: change: %w", err)
	}
	shown := t.occurrence.Shown()
	if to.from.comp == nil {
		to.from = shown.from
	}
	to.UID, to.RecurrenceID, to.ThisAndFuture = shown.UID, shown.RecurrenceID, shown.ThisAndFuture
	if err := to.check(); err != nil {
		return Edited{}, fmt.Errorf("ical: change: %w", err)
	}
	starts := to
	if t.base != nil && !t.base.anchor().IsZero() && t.base.anchor().Time.Before(to.anchor().Time) {
		starts.Start = to.anchor().withWall(t.base.anchor().wall())
	}
	c = c.defining(undefined(c.zones.defined, []Entry{starts}))
	ch := change{target: t, shown: shown, to: to, was: shown.written(), now: to.written()}
	edited := Edited{}
	switch {
	case t.base == nil, t.repeats() && at.Scope == This:
		if !sameRule(shown.Rule, to.Rule) {
			return Edited{}, fmt.Errorf("ical: change: %w", ErrScope)
		}
		edited.Calendar = c.replaced(at.UID, ch.this())
	case t.repeats() && at.Scope == ThisAndLater && t.wall > t.wallOf(t.base.anchor()):
		if at.NewUID == "" {
			return Edited{}, fmt.Errorf("ical: change: %w: no UID for the later times", ErrEntry)
		}
		edited.Calendar = c.until(t)
		edited.Later = c.withEntries("", ch.from(t.wall, at.NewUID))
	default:
		edited.Calendar = c.replaced(at.UID, ch.from(allTimes, at.UID))
	}
	return edited, nil
}

// Delete takes away a time of a series, and those its scope adds.
func (c *Calendar) Delete(at Edit) (Edited, error) {
	t, err := c.target(at)
	switch {
	case err != nil:
		return Edited{}, fmt.Errorf("ical: delete: %w", err)
	case t.base == nil && at.Scope == This:
		return Edited{Calendar: c.replaced(at.UID, t.others())}, nil
	case t.repeats() && at.Scope == This:
		return Edited{Calendar: c.replaced(at.UID, t.without())}, nil
	case t.repeats() && at.Scope == ThisAndLater:
		return Edited{Calendar: c.until(t)}, nil
	}
	return Edited{Calendar: c.replaced(at.UID, nil)}, nil
}

// replaced is the calendar with comps in place of the entries of uid, nil for
// one left with none.
func (c *Calendar) replaced(uid string, comps []*contentline.Component) *Calendar {
	var out []*contentline.Component
	placed := false
	for _, e := range c.entries {
		if e.UID != uid {
			out = append(out, e.from.comp)
			continue
		}
		if !placed {
			out, placed = append(out, comps...), true
		}
	}
	if !placed {
		out = append(out, comps...)
	}
	if len(out) == 0 {
		return nil
	}
	return c.withEntries(c.Method(), out)
}

// others are the entries of the series but for the one the edit is of.
func (t target) others() []*contentline.Component {
	var out []*contentline.Component
	if t.base != nil {
		out = append(out, t.base.from.comp)
	}
	for _, e := range t.instances() {
		if e != t.occurrence.Entry || e.ThisAndFuture {
			out = append(out, e.from.comp)
		}
	}
	return out
}

// changed are the entries that tell of the series' times from one on, but for
// its base.
func (s *Series) changed() []part { return s.parts[min(1, len(s.parts)):] }

// without is the series without the time the edit is of.
func (t target) without() []*contentline.Component {
	base := *t.base
	isIt := func(m Moment) bool { return t.wallOf(m) == t.wall }
	base.Dates = slices.DeleteFunc(slices.Clone(base.Dates), func(p Period) bool { return isIt(p.Start) })
	base.Except = append(slices.Clone(base.Except), base.anchor().withWall(t.wall))
	comps := t.others()
	comps[0] = t.revised(&base)
	return t.alive(comps)
}

// until is the calendar with the times of a series only before the one an edit
// is of.
func (c *Calendar) until(t target) *Calendar {
	base := *t.base
	own := base.anchor()
	earlier := func(m Moment) bool { return t.wallOf(m) < t.wall }
	if base.Rule != nil {
		r := *base.Rule
		r.Count, r.Until = 0, own.withWall(t.wall-1)
		if s := t.plan; s != nil && s.ended <= t.wall {
			r.Until = base.Rule.Until
		}
		base.Rule = &r
	}
	base.Dates = slices.DeleteFunc(slices.Clone(base.Dates), func(p Period) bool { return !earlier(p.Start) })
	base.Except = slices.DeleteFunc(slices.Clone(base.Except), func(m Moment) bool { return !earlier(m) })
	comps := []*contentline.Component{t.revised(&base)}
	for _, e := range t.instances() {
		if earlier(e.RecurrenceID) {
			comps = append(comps, e.from.comp)
		}
	}
	return c.replaced(t.Edit.UID, t.alive(comps))
}

// alive is comps, or nothing where they tell of no time.
func (t target) alive(comps []*contentline.Component) []*contentline.Component {
	tree := &contentline.Component{Name: compCalendar}
	for _, def := range t.base.from.zones.defined {
		tree.Kids = append(tree.Kids, def)
	}
	tree.Kids = append(tree.Kids, comps...)
	for _, s := range calendarOf(tree, t.reader).Series() {
		for range s.Occurrences(time.Time{}, time.Time{}) {
			return comps
		}
	}
	return nil
}

// revised is an entry of the calendar as it is after the edit.
func (t target) revised(e *Entry) *contentline.Component {
	return revise(e.from.comp, e.written(), t.Now)
}

// timing are the properties that say when an entry is.
var timing = [...]string{propStart, propEnd, propDue, propDuration, propRule, propDates, propExcept}

func sameLines(a, b *contentline.Component, name string) bool {
	return slices.EqualFunc(a.All(name), b.All(name), contentline.Line.Equal)
}

// revise stamps now, which was was: as it was if nothing of it changed, else
// changed at at, and its SEQUENCE one more if it is at another time or stands
// otherwise, which tells its attendees to answer again (RFC 5546 section 2.1.4).
func revise(was, now *contentline.Component, at time.Time) *contentline.Component {
	if string(was.Encode()) == string(now.Encode()) {
		return was
	}
	writeStamp(now, propStamp, at)
	writeStamp(now, propModified, at)
	if slices.ContainsFunc(append(timing[:], propStatus), func(name string) bool { return !sameLines(was, now, name) }) {
		sequence, err := strconv.Atoi(was.Text(propSequence))
		if err != nil {
			sequence = 0
		}
		writeNumber(now, propSequence, sequence+1)
	}
	return now
}

func sameRule(a, b *Rule) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

// change is a change of a time of a series: as it was shown and as it is to
// be, each as a component too.
type change struct {
	target
	shown, to Entry
	was, now  *contentline.Component
}

// placed are the properties that place an entry in its series and tell when it
// is, which a change works out for each entry by itself.
func placed(name string) bool {
	return slices.Contains(timing[:], name) || slices.Contains([]string{propUID, propRecurrenceID, propSequence, propStamp, propModified, propCreated}, name)
}

// apply makes the change to c, but for when it is: every property, and the
// alarms, that it has as unless has them, or all where that is nil.
func (ch *change) apply(c, unless *contentline.Component) {
	var done []string
	for _, l := range slices.Concat(ch.was.Lines, ch.now.Lines) {
		if l.Name == "" || placed(l.Name) || slices.Contains(done, l.Name) {
			continue
		}
		done = append(done, l.Name)
		if !sameLines(ch.was, ch.now, l.Name) && (unless == nil || sameLines(c, unless, l.Name)) {
			c.Set(l.Name, ch.now.All(l.Name)...)
		}
	}
	alarms := func(c *contentline.Component) string {
		return string((&contentline.Component{Kids: c.Named(compAlarm)}).Encode())
	}
	if alarms(ch.was) != alarms(ch.now) && (unless == nil || alarms(c) == alarms(unless)) {
		c.Kids = slices.DeleteFunc(slices.Clone(c.Kids), func(k *contentline.Component) bool { return k.Name == compAlarm })
		c.Kids = append(c.Kids, ch.now.Named(compAlarm)...)
	}
}

// alone is the time the edit is of as an entry of its own.
func (t target) alone() Entry {
	e := t.occurrence.Shown()
	if t.base != nil && e.RecurrenceID.IsZero() || e.ThisAndFuture {
		e.Rule, e.Dates, e.Except, e.ThisAndFuture = nil, nil, nil, false
		e.RecurrenceID = t.occurrence.ID
	}
	return e
}

// this is the series with the time changed alone, as an entry of its own.
func (ch *change) this() []*contentline.Component {
	e := ch.alone()
	was := e.written()
	e.Start, e.End = ch.to.Start, ch.to.End
	c := e.written()
	ch.apply(c, nil)
	c = revise(was, c, ch.Now)
	if c == was && ch.occurrence.Entry.RecurrenceID.IsZero() {
		return ch.others()
	}
	return append(ch.others(), c)
}

// allTimes is before every time a clock shows.
const allTimes = int64(math.MinInt64)

// shift is how a change moves the times of a series: from one, on the clock of
// own, to first.
type shift struct {
	own, first Moment
	from       int64
}

// none reports a shift that leaves every time where it is.
func (s shift) none() bool {
	return s.first.Kind == s.own.Kind && s.first.wall() == s.from && s.first.Time.Location().String() == s.own.Time.Location().String()
}

func (s shift) days() int64 {
	return floorDiv(s.first.wall(), daySeconds) - floorDiv(s.from, daySeconds)
}

// of is where m, a time of the series, is moved to; a day a series of times
// leaves out stays a day.
func (s shift) of(m Moment) Moment {
	if s.none() {
		return m
	}
	if m.Kind == Day && s.own.Kind != Day {
		return m.withWall(m.wall() + s.days()*daySeconds)
	}
	return s.first.withWall(s.own.wallIn(m) + s.first.wall() - s.from)
}

// from is the series, as uid, with its times from wall on changed, and without
// those before.
func (ch *change) from(wall int64, uid string) []*contentline.Component {
	governs, start, at := ch.base, ch.base.anchor(), ch.wallOf(ch.base.anchor())
	if wall != allTimes {
		o := ch.place(ch.wall, Moment{})
		governs, start, at = o.Entry, o.Start, ch.wall
	}
	moved := func(m Moment) Moment {
		shown, to := ch.shown.anchor(), ch.to.anchor()
		return to.withWall(shown.wallIn(m) + to.wall() - shown.wall())
	}
	by := shift{own: ch.base.anchor(), first: moved(start), from: at}
	timed := wall != allTimes || !ch.to.Start.same(ch.shown.Start) || !ch.to.End.same(ch.shown.End)
	stamped := func(was, now *contentline.Component) *contentline.Component {
		if uid == ch.Edit.UID {
			return revise(was, now, ch.Now)
		}
		for _, name := range [...]string{propStamp, propModified, propCreated} {
			writeStamp(now, name, ch.Now)
		}
		now.Set(propSequence)
		return now
	}

	base := *governs
	base.UID, base.RecurrenceID, base.ThisAndFuture = uid, Moment{}, false
	base.Rule, base.Dates, base.Except = ch.rule(wall, by), nil, nil
	for _, p := range ch.base.Dates {
		if ch.wallOf(p.Start) >= wall {
			length := p.End.Time.Sub(p.Start.Time)
			p.Start = by.of(p.Start)
			if !p.End.IsZero() {
				p.End = Moment{Time: p.Start.Time.Add(length), Kind: p.Start.Kind}
			}
			base.Dates = append(base.Dates, p)
		}
	}
	for _, m := range ch.base.Except {
		if ch.wallOf(m) >= wall {
			base.Except = append(base.Except, by.of(m))
		}
	}
	if timed {
		ch.retime(&base, by.first)
	}
	c := base.written()
	ch.apply(c, nil)
	out := []*contentline.Component{stamped(governs.from.comp, c)}
	series := calendarOf(&contentline.Component{Name: compCalendar, Kids: append(ch.definitions(), out...)}, ch.reader).Series()[0]
	for _, e := range ch.instances() {
		if ch.wallOf(e.RecurrenceID) < wall || e == governs {
			continue
		}
		own := *e
		own.UID, own.RecurrenceID = uid, by.of(e.RecurrenceID)
		if !series.tells(series.wallOf(own.RecurrenceID)) {
			continue
		}
		edited := e == ch.occurrence.Entry
		switch {
		case !timed:
		case edited && !e.ThisAndFuture:
			own.Start, own.End = ch.to.Start, ch.to.End
		case e.anchor().Equal(e.RecurrenceID) && e.over(e.anchor()).Equal(ch.base.over(e.RecurrenceID)):
			ch.retime(&own, own.RecurrenceID)
		case e.ThisAndFuture:
			ch.retime(&own, moved(e.anchor()))
		}
		c := own.written()
		if edited {
			ch.apply(c, nil)
		} else {
			ch.apply(c, ch.base.from.comp)
		}
		out = append(out, stamped(e.from.comp, c))
	}
	return out
}

func (ch *change) definitions() []*contentline.Component {
	var out []*contentline.Component
	for _, def := range ch.base.from.zones.defined {
		out = append(out, def)
	}
	return out
}

// instances are the entries of the series but its base.
func (s *Series) instances() []*Entry {
	var out []*Entry
	for _, p := range s.changed() {
		out = append(out, p.entry)
	}
	return append(out, s.single...)
}

// retime makes e be from start, as long as the entry is to be.
func (ch *change) retime(e *Entry, start Moment) {
	switch {
	case ch.to.Untimed():
		e.Start, e.End = Moment{}, Moment{}
	case ch.to.Start.IsZero():
		e.Start, e.End = Moment{}, start
	case ch.to.End.IsZero():
		e.Start, e.End = start, Moment{}
	default:
		e.Start, e.End = start, ch.to.over(start)
	}
}

// rule is how the series repeats from wall on, its times shifted by by.
func (ch *change) rule(wall int64, by shift) *Rule {
	if !sameRule(ch.shown.Rule, ch.to.Rule) {
		return ch.to.Rule
	}
	if ch.base.Rule == nil {
		return nil
	}
	r := *ch.base.Rule
	if r.Count > 0 && wall != allTimes {
		r.Count -= ch.toldBefore(wall)
	}
	if !r.Until.IsZero() {
		r.Until = by.of(r.Until)
	}
	r = r.moved(time.Unix(by.from, 0).UTC(), time.Unix(by.first.wall(), 0).UTC())
	return &r
}

// moved is the rule with the days it had from a start at from, for a start at
// to.
func (r Rule) moved(from, to time.Time) Rule {
	days := floorDiv(to.Unix(), daySeconds) - floorDiv(from.Unix(), daySeconds)
	if days == 0 {
		return r
	}
	if len(r.ByMonthDay) == 1 && r.ByMonthDay[0] == from.Day() {
		r.ByMonthDay = []int{to.Day()}
	}
	if len(r.ByMonth) == 1 && r.ByMonth[0] == from.Month() {
		r.ByMonth = []time.Month{to.Month()}
	}
	numbered := len(r.ByDay) == 1 && r.ByDay[0].Nth != 0 && r.ByDay[0].Day == from.Weekday()
	switch {
	case numbered && r.Every == Yearly && len(r.ByMonth) == 0:
		nth, length := yearOf(to)
		r.ByDay = []WeekdayNum{{Nth: nthOf(r.ByDay[0].Nth, nth, length), Day: to.Weekday()}}
	case numbered:
		r.ByDay = []WeekdayNum{{Nth: nthOf(r.ByDay[0].Nth, to.Day(), daysIn(to.Year(), to.Month())), Day: to.Weekday()}}
	case r.Every == Weekly:
		r.ByDay = slices.Clone(r.ByDay)
		for i, d := range r.ByDay {
			r.ByDay[i].Day = time.Weekday((int64(d.Day)%7 + days%7 + 7) % 7)
		}
	}
	return r
}

// nthOf is which of its weekday day is of so many, counted from the end where
// was is.
func nthOf(was, day, length int) int {
	if was < 0 {
		return -((length-day)/7 + 1)
	}
	return (day-1)/7 + 1
}
