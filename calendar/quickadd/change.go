package quickadd

import (
	"errors"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
)

// ErrNoHours is an event of whole days that is to last hours, but was not said
// to begin at one.
var ErrNoHours = errors.New("an event of whole days lasts no hours: say when it begins")

// ChangeEvent is an event with what text, written at now, says of it, and what
// that was said by. What the text does not say stays: the hour of an event that
// goes to another day, the day of one that begins at another hour, and how long
// it is.
func (r Reader) ChangeEvent(text string, now time.Time, was calendarapi.Event) (calendarapi.Event, []Said, error) {
	zone := now.Location()
	p := r.parse(text, now, was.Start.In(zone))
	e := p.change(was.Start)
	to := was
	set(&to.Summary, e.Summary)
	set(&to.Location, e.Location)
	set(&to.Rule, e.Rule)
	if len(e.Categories) > 0 {
		to.Categories = e.Categories
	}
	if !p.says(OfWhen) && !p.says(OfRepeat) {
		return to, e.Said, nil
	}
	if e.Start.Kind == calendarapi.Day && e.End.IsZero() && p.duration.n > 0 {
		return was, nil, ErrNoHours
	}
	to.Start = moved(was.Start, e.Start, zone)
	switch {
	case !e.End.IsZero():
		to.End = moved(was.End, e.End, zone)
	case to.Start != was.Start:
		to.End = asLong(was, to.Start, zone)
	}
	return to, e.Said, nil
}

// ChangeTodo is a todo with what text, written at now, says of it, and what that
// was said by. What the text does not say stays: the hour of one that is due on
// another day, and the day of one that is due at another hour.
func (r Reader) ChangeTodo(text string, now time.Time, was calendarapi.Todo) (calendarapi.Todo, []Said, error) {
	zone := now.Location()
	begun := now
	if !was.Due.IsZero() {
		begun = was.Due.In(zone)
	}
	p := r.parse(text, now, begun)
	e := p.change(was.Due)
	to := was
	set(&to.Summary, e.Summary)
	set(&to.Location, e.Location)
	set(&to.Rule, e.Rule)
	set(&to.Priority, e.Priority)
	if len(e.Categories) > 0 {
		to.Categories = e.Categories
	}
	if p.says(OfWhen) || p.says(OfRepeat) {
		to.Due = moved(was.Due, e.Start, zone)
		if !to.Start.IsZero() && to.Start.In(zone).After(to.Due.In(zone)) {
			to.Start = to.Due
		}
	}
	return to, e.Said, nil
}

func set[T comparable](to *T, said T) {
	var nothing T
	if said != nothing {
		*to = said
	}
}

func (p *parser) says(m Meaning) bool {
	return slices.ContainsFunc(p.said, func(s Said) bool { return s.Meaning == m })
}

// change is the entry for something that begins at was, which has its day and
// its hour where the text says others of neither.
func (p *parser) change(was calendarapi.Moment) Entry {
	p.hasName = true
	if was.IsZero() || !p.moment.IsZero() {
		return p.entry()
	}
	if p.day.IsZero() {
		p.day = p.firstFrom(p.begun)
	}
	days := p.wholeDay || !p.lastDay.IsZero() || p.duration.n > 0 && p.duration.ofDay()
	if was.Kind != calendarapi.Day && !p.start.stated && p.part == 0 && !days {
		at := was.In(p.now.Location())
		p.start = hour{minutes: at.Hour()*60 + at.Minute(), sure: true, stated: true}
	}
	return p.entry()
}

// moved is a moment said in the place of was, kept in the zone that has, or was
// itself where they are the same minute.
func moved(was, said calendarapi.Moment, zone *time.Location) calendarapi.Moment {
	if was.IsZero() || was.Kind == calendarapi.Day || said.Kind == calendarapi.Day {
		return said
	}
	at := said.In(zone)
	if at.Equal(was.In(zone).Truncate(time.Minute)) {
		return was
	}
	return was.At(at)
}

// asLong is the end of an event that now starts at start and is as long as it
// was: so many days or so much time, and what is usual for one that was of
// whole days and has an hour now.
func asLong(was calendarapi.Event, start calendarapi.Moment, zone *time.Location) calendarapi.Moment {
	from, to, at := was.Start.In(zone), was.End.In(zone), start.In(zone)
	switch {
	case start.Kind == calendarapi.Day && was.Start.Kind == calendarapi.Day:
		return calendarapi.DayOf(at.AddDate(0, 0, max(1, daysBetween(from, to))))
	case start.Kind == calendarapi.Day:
		return calendarapi.DayOf(at.AddDate(0, 0, 1))
	case was.Start.Kind == calendarapi.Day:
		return start.At(at.Add(UsualLength))
	default:
		return was.End.At(at.Add(to.Sub(from)))
	}
}

func daysBetween(from, to time.Time) int {
	day := func(t time.Time) time.Time {
		y, m, d := t.Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	return int(day(to).Sub(day(from)) / (24 * time.Hour))
}
