package service

import (
	"math"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/hexcolor"
	"github.com/stubbedev/lys/lib/ical"
)

func personOf(p *ical.Person) calendarapi.Person {
	if p == nil {
		return calendarapi.Person{}
	}
	return calendarapi.Person{Name: p.Name, Address: p.Address}
}

func alarmsOf(e ical.Entry) []calendarapi.Alarm {
	out := make([]calendarapi.Alarm, len(e.Alarms))
	for i, a := range e.Alarms {
		out[i] = alarmOf(a)
	}
	return out
}

func alarmOf(a ical.Alarm) calendarapi.Alarm {
	if !a.At.IsZero() {
		return calendarapi.Alarm{At: calendarapi.At(a.At.UTC())}
	}
	return calendarapi.Alarm{Days: int64(a.Offset.Days), Seconds: int64(a.Offset.Clock / time.Second), FromEnd: a.FromEnd}
}

func ruleOf(r *ical.Rule) string {
	if r == nil {
		return ""
	}
	return r.String()
}

// eventOf is an event as its user says it.
func eventOf(e ical.Entry) calendarapi.Event {
	out := calendarapi.Event{
		Summary: e.Summary, Location: e.Location, Description: e.Description, URL: e.URL, Color: e.Color,
		Start: calendarapi.MomentOf(e.Start), End: calendarapi.MomentOf(e.End), Rule: ruleOf(e.Rule),
		Guests: make([]calendarapi.Guest, len(e.Attendees)), Alarms: alarmsOf(e), Categories: slices.Concat([]string{}, e.Categories),
		Status: e.Status, Privacy: e.Privacy, Free: e.Free, Travel: int64(e.Travel / time.Second),
	}
	for i, a := range e.Attendees {
		out.Guests[i] = calendarapi.Guest{Person: personOf(&a.Person), Answer: a.Answer, Role: a.Role, Type: a.Type}
	}
	return out
}

// todoOf is a todo as its user says it.
func todoOf(e ical.Entry) calendarapi.Todo {
	return calendarapi.Todo{
		Summary: e.Summary, Description: e.Description, Location: e.Location, URL: e.URL,
		Start: calendarapi.MomentOf(e.Start), Due: calendarapi.MomentOf(e.End), Rule: ruleOf(e.Rule),
		Alarms: alarmsOf(e), Categories: slices.Concat([]string{}, e.Categories), Priority: int64(e.Priority), Percent: int64(e.Percent),
	}
}

// writer makes the changes a user made of what they saw to an entry.
type writer struct {
	e    *ical.Entry
	zone *time.Location
	err  error
}

func (w *writer) fail(err error) {
	if w.err == nil {
		w.err = err
	}
}

func (w *writer) moment(field *ical.Moment, from, to calendarapi.Moment) {
	if from == to {
		return
	}
	m, err := to.Parse(w.zone)
	if err != nil {
		w.fail(dbusx.ErrInvalidArgs.Errorf("%v", err))
		return
	}
	*field = m
}

func (w *writer) rule(from, to string) {
	switch {
	case from == to:
	case to == "":
		w.e.Rule = nil
	default:
		r, err := ical.ParseRule(to, w.zone)
		if err != nil {
			w.fail(err)
			return
		}
		w.e.Rule = &r
	}
}

// alarms has the entry remind as to, each alarm it has already as it was.
func (w *writer) alarms(from, to []calendarapi.Alarm) {
	if slices.Equal(from, to) {
		return
	}
	left := slices.Clone(w.e.Alarms)
	var out []ical.Alarm
	for _, a := range to {
		if at := slices.IndexFunc(left, func(l ical.Alarm) bool { return alarmOf(l) == a }); at >= 0 {
			out = append(out, left[at])
			left = slices.Delete(left, at, at+1)
			continue
		}
		made := ical.Alarm{Action: ical.Display, FromEnd: a.FromEnd, Offset: ical.Span{Days: int(a.Days), Clock: time.Duration(a.Seconds) * time.Second}}
		if !a.At.IsZero() {
			made = ical.Alarm{Action: ical.Display, At: a.At.In(w.zone)}
		}
		if a.Seconds > math.MaxInt64/int64(time.Second) || a.Seconds < math.MinInt64/int64(time.Second) {
			w.fail(dbusx.ErrInvalidArgs.Errorf("a reminder %d seconds from its event", a.Seconds))
			return
		}
		out = append(out, made)
	}
	w.e.Alarms = out
}

// guests has the entry invite those of to besides those that came to it
// meanwhile, and not those of from that to does not have. An answer stays with
// who gave it.
func (w *writer) guests(from, to []calendarapi.Guest, me func() (ical.Person, error)) {
	if slices.Equal(from, to) {
		return
	}
	in := func(guests []calendarapi.Guest, p ical.Person) int {
		return slices.IndexFunc(guests, func(g calendarapi.Guest) bool { return personIs(g.Person, p) })
	}
	var out []ical.Attendee
	for _, a := range w.e.Attendees {
		at := in(to, a.Person)
		switch {
		case at >= 0:
			set(&a.Role, a.Role, to[at].Role)
			set(&a.Type, a.Type, to[at].Type)
			out = append(out, a)
		case in(from, a.Person) < 0:
			out = append(out, a)
		}
	}
	for _, g := range to {
		if g.Person.Address == "" {
			if !slices.Contains(from, g) {
				w.fail(dbusx.ErrInvalidArgs.Errorf("the guest %q has no address", g.Person.Name))
				return
			}
			continue
		}
		p := ical.Person{Name: g.Person.Name, Address: g.Person.Address}
		if !slices.ContainsFunc(out, func(a ical.Attendee) bool { return a.Is(p) }) {
			out = append(out, ical.Attendee{Person: p, Answer: ical.AnswerNeeded, Role: g.Role, Type: g.Type, Asked: true})
		}
	}
	w.e.Attendees = out
	if len(out) > 0 && w.e.Organizer == nil {
		p, err := me()
		if err != nil {
			w.fail(err)
			return
		}
		w.e.Organizer = &p
	}
}

func personIs(p calendarapi.Person, q ical.Person) bool {
	if p.Address == "" && q.Address == "" {
		return p.Name == q.Name
	}
	return q.Is(ical.Person{Address: p.Address})
}

func (w *writer) categories(from, to []string) {
	if !slices.Equal(from, to) {
		w.e.Categories = to
	}
}

// event changes what to has other than from.
func (w *writer) event(from, to calendarapi.Event, me func() (ical.Person, error)) error {
	e := w.e
	set(&e.Summary, from.Summary, to.Summary)
	set(&e.Location, from.Location, to.Location)
	set(&e.Description, from.Description, to.Description)
	set(&e.URL, from.URL, to.URL)
	if _, ok := hexcolor.Parse(to.Color); !ok && to.Color != "" && to.Color != from.Color {
		w.fail(dbusx.ErrInvalidArgs.Errorf("the colour %q: want one such as #3584e4", to.Color))
	}
	set(&e.Color, from.Color, to.Color)
	w.moment(&e.Start, from.Start, to.Start)
	w.moment(&e.End, from.End, to.End)
	w.rule(from.Rule, to.Rule)
	w.guests(from.Guests, to.Guests, me)
	w.alarms(from.Alarms, to.Alarms)
	w.categories(from.Categories, to.Categories)
	set(&e.Status, from.Status, to.Status)
	set(&e.Privacy, from.Privacy, to.Privacy)
	set(&e.Free, from.Free, to.Free)
	if to.Travel < 0 || to.Travel > int64(calendarapi.MaxRange/time.Second) {
		w.fail(dbusx.ErrInvalidArgs.Errorf("%d seconds to get there", to.Travel))
	}
	if from.Travel != to.Travel {
		e.Travel = time.Duration(to.Travel) * time.Second
	}
	return w.err
}

// todo changes what to has other than from.
func (w *writer) todo(from, to calendarapi.Todo) error {
	e := w.e
	set(&e.Summary, from.Summary, to.Summary)
	set(&e.Location, from.Location, to.Location)
	set(&e.Description, from.Description, to.Description)
	set(&e.URL, from.URL, to.URL)
	w.moment(&e.Start, from.Start, to.Start)
	w.moment(&e.End, from.Due, to.Due)
	w.rule(from.Rule, to.Rule)
	w.alarms(from.Alarms, to.Alarms)
	w.categories(from.Categories, to.Categories)
	if to.Priority < 0 || to.Priority > 9 || to.Percent < 0 || to.Percent > 100 {
		w.fail(dbusx.ErrInvalidArgs.Errorf("a priority of %d and %d%% done: want 0 to 9 and 0 to 100", to.Priority, to.Percent))
	}
	if from.Priority != to.Priority {
		e.Priority = int(to.Priority)
	}
	if from.Percent != to.Percent {
		e.Percent = int(to.Percent)
	}
	return w.err
}
