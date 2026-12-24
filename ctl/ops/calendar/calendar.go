// Package calendar is the operations on the calendars that the desktop
// shows.
package calendar

import (
	"context"
	"iter"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/shell/service/calendaripc"
)

// Noun is `lysctl calendar`.
func Noun(c *dial.Connections) op.Noun { return noun(onCalendar1(c)) }

func noun(on op.Service[agenda]) op.Noun {
	on = op.Within(on, func(a agenda, limits op.Limits) agenda { return limited{agenda: a, limits: limits} })
	return op.Noun{
		Name:    "calendar",
		Area:    op.Apps,
		Summary: locale.Key("calendar-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{list(on), events(on), show(on), next(on), join(on), watch(on)}
		},
	}
}

// Calendar is a calendar the desktop shows.
type Calendar struct {
	Name   string `json:"name"`
	Color  string `json:"color,omitempty"`
	Folder string `json:"folder"`
}

func (c Calendar) called(name string) bool {
	return strings.EqualFold(c.Name, name) || c.Folder == name
}

func (c Calendar) candidate() op.Candidate {
	return op.Candidate{Value: c.Name, Help: locale.Verbatim(c.Folder)}
}

func (c Calendar) holds(e Event) bool { return filepath.Dir(e.Path) == c.Folder }

var calendarFields = op.Fields[Calendar]{
	{Label: "calendar-label-calendar", Value: func(c Calendar) op.Value { return op.Text(c.Name) }},
	{Label: "ctl-label-folder", Value: func(c Calendar) op.Value { return op.Text(c.Folder).In(op.Muted) }},
}

func list(on op.Service[agenda]) op.Operation {
	return op.New(on, op.Spec[agenda, op.None, []Calendar]{
		Verb: "list", Effect: op.Read, Public: true,
		Summary: locale.Key("calendar-list"),
		Help:    locale.Key("calendar-list-help"),
		Run:     func(ctx context.Context, a agenda, _ op.None) ([]Calendar, error) { return a.Calendars(ctx) },
		View:    calendarFields.Table(locale.Key("calendar-list-empty"), nil),
	})
}

// Person is somebody an event names.
type Person struct {
	Name    string `json:"name,omitempty"`
	Address string `json:"address"`
}

func (p Person) String() string {
	if p.Name == "" {
		return p.Address
	}
	return p.Name + " <" + p.Address + ">"
}

// Event is one occurrence of an event.
type Event struct {
	UID         string    `json:"uid"`
	Summary     string    `json:"summary"`
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"`
	AllDay      bool      `json:"all_day"`
	Location    string    `json:"location,omitempty"`
	Description string    `json:"description,omitempty"`
	URL         string    `json:"url,omitempty"`
	// Call is the link that joins the call of the event.
	Call      string   `json:"call,omitempty"`
	Attendees []Person `json:"attendees,omitempty"`
	Calendar  string   `json:"calendar"`
	Color     string   `json:"color,omitempty"`
	// Path is the file the event is in.
	Path string `json:"path"`
}

func (e Event) called(name string) bool { return strings.EqualFold(e.Summary, name) || e.UID == name }

func (e Event) hasCall() bool { return e.Call != "" }

func (e Event) when() string {
	const day, minute = "2006-01-02", "15:04"
	start, end := e.Start.Local(), e.End.Local()
	layout, last := day+" "+minute, end
	if e.AllDay {
		layout, last = day, end.Add(-time.Nanosecond)
	}
	sameDay := start.Format(day) == last.Format(day)
	switch {
	case !last.After(start), e.AllDay && sameDay:
		return start.Format(layout)
	case sameDay:
		return start.Format(layout) + " – " + last.Format(minute)
	default:
		return start.Format(layout) + " – " + last.Format(layout)
	}
}

func (e Event) answer() op.Document {
	return op.Answer(op.Text(e.when()), op.Text(e.Summary), op.Text(e.Location).In(op.Muted))
}

func eventFields() op.Fields[Event] {
	return op.Fields[Event]{
		{Label: "calendar-label-when", Value: func(e Event) op.Value { return op.Text(e.when()) }},
		{Label: "calendar-label-event", Value: func(e Event) op.Value { return op.Text(e.Summary) }},
		{Label: "calendar-label-location", Value: func(e Event) op.Value { return op.Text(e.Location) }},
		{Label: "calendar-label-calendar", Value: func(e Event) op.Value { return op.Text(e.Calendar).In(op.Muted) }},
	}
}

func (e Event) attendees() string {
	names := make([]string, len(e.Attendees))
	for i, person := range e.Attendees {
		names[i] = person.String()
	}
	return strings.Join(names, ", ")
}

func (e Event) details() op.Document {
	return append(eventFields(),
		op.Field[Event]{Label: "calendar-label-call", Value: func(e Event) op.Value { return op.Text(e.Call) }},
		op.Field[Event]{Label: "calendar-label-link", Value: func(e Event) op.Value { return op.Text(e.URL) }},
		op.Field[Event]{Label: "calendar-label-attendees", Value: func(e Event) op.Value { return op.Text(e.attendees()) }},
		op.Field[Event]{Label: "ctl-label-description", Value: func(e Event) op.Value { return op.Text(e.Description) }},
		op.Field[Event]{Label: "ctl-label-file", Value: func(e Event) op.Value { return op.Text(e.Path) }},
	).Record(e)
}

type eventsParams struct {
	From     *Moment
	Until    *Moment
	Calendar string
}

const week = 7

func events(on op.Service[agenda]) op.Operation {
	return op.New(on, op.Spec[agenda, eventsParams, []Event]{
		Verb: "events", Effect: op.Read,
		Summary: locale.Key("calendar-events"),
		Help:    locale.Key("calendar-events-help"),
		Examples: []op.Example{
			{Args: "--from today --until today", Does: locale.Key("calendar-events-example-1")},
			{Args: "--from 2026-03-01 --until 2026-03-31 --calendar work", Does: locale.Key("calendar-events-example-2")},
		},
		Params: func(p *eventsParams) []op.Param {
			return []op.Param{
				op.Flag("from", &p.From, locale.Key("calendar-events-from")),
				op.Flag("until", &p.Until, locale.Key("calendar-events-until")),
				op.Flag("calendar", &p.Calendar, locale.Key("calendar-events-calendar")).Completing(
					named.Completing(on, func(ctx context.Context, a agenda) ([]Calendar, error) { return a.Calendars(ctx) }, Calendar.candidate)),
			}
		},
		Run: listEvents,
		View: func(events []Event) op.Document {
			return eventFields().Table(locale.Key("calendar-events-empty"), nil)(events)
		},
	})
}

func listEvents(ctx context.Context, a agenda, p eventsParams) ([]Event, error) {
	now := a.Now()
	from := now
	if p.From != nil {
		from = p.From.start(now)
	}
	until := from.AddDate(0, 0, week)
	if p.Until != nil {
		until = p.Until.end(now)
	}
	if err := calendaripc.CheckRange(from, until); err != nil {
		return nil, op.Kinded(op.Misused, err)
	}
	all, err := a.Between(ctx, from, until)
	if err != nil || p.Calendar == "" {
		return all, err
	}
	calendars, err := a.Calendars(ctx)
	if err != nil {
		return nil, err
	}
	only, err := named.One(named.Kind{NoneCalled: "calendar-error-no-calendar", SeveralCalled: "calendar-error-several-calendars"}, calendars, p.Calendar, Calendar.called)
	return slices.DeleteFunc(all, func(e Event) bool { return !only.holds(e) }), err
}

// daysAhead is how far ahead an event is looked for by its name.
const daysAhead = 31

func upcoming(ctx context.Context, a agenda) ([]Event, error) {
	now := a.Now()
	return a.Between(ctx, now, now.AddDate(0, 0, daysAhead))
}

// eventParam completes the coming events that fits takes, each name once.
func eventParam(on op.Service[agenda], param op.Param, fits func(Event) bool) op.Param {
	return param.Completing(named.Completing(on, func(ctx context.Context, a agenda) ([]Event, error) {
		all, err := upcoming(ctx, a)
		seen := map[string]bool{}
		return slices.DeleteFunc(all, func(e Event) bool {
			again := seen[e.Summary]
			seen[e.Summary] = again || fits(e)
			return again || !fits(e)
		}), err
	}, func(e Event) op.Candidate { return op.Candidate{Value: e.Summary, Help: locale.Verbatim(e.when())} }))
}

const eventHelp locale.Key = "calendar-param-event"

func show(on op.Service[agenda]) op.Operation {
	return op.New(on, op.Spec[agenda, string, Event]{
		Verb: "show", Effect: op.Read,
		Summary: locale.Say("calendar-show", locale.Int("days", daysAhead)),
		Help:    locale.Key("calendar-show-help"),
		Params: func(name *string) []op.Param {
			return []op.Param{eventParam(on, op.Arg("event", name, eventHelp), func(Event) bool { return true })}
		},
		Run: func(ctx context.Context, a agenda, name string) (Event, error) {
			none := op.Fail(op.Failed, "calendar-error-no-event", locale.Int("days", daysAhead), named.Quoted(name))
			return firstEvent(ctx, a, none, func(e Event) bool { return e.called(name) })
		},
		View: Event.details,
	})
}

func firstEvent(ctx context.Context, a agenda, none error, fits func(Event) bool) (Event, error) {
	all, err := upcoming(ctx, a)
	if err != nil {
		return Event{}, err
	}
	i := slices.IndexFunc(all, fits)
	if i < 0 {
		return Event{}, none
	}
	return all[i], nil
}

// Next is the event to come, nil when there is none.
type Next struct {
	Event *Event `json:"event"`
}

func (n Next) answer() op.Document {
	if n.Event == nil {
		return op.Answer(op.Message(locale.Say("calendar-nothing", locale.Int("days", daysAhead))).In(op.Muted))
	}
	return n.Event.answer()
}

// nextOf is the first of events that starts after now, leaving out those
// that last whole days.
func nextOf(events []Event, now time.Time) Next {
	i := slices.IndexFunc(events, func(e Event) bool { return !e.AllDay && e.Start.After(now) })
	if i < 0 {
		return Next{}
	}
	return Next{Event: &events[i]}
}

func next(on op.Service[agenda]) op.Operation {
	return op.New(on, op.Spec[agenda, op.None, Next]{
		Verb: "next", Effect: op.Read,
		Summary: locale.Key("calendar-next"),
		Help:    locale.Key("calendar-next-help"),
		Run: func(ctx context.Context, a agenda, _ op.None) (Next, error) {
			all, err := upcoming(ctx, a)
			return nextOf(all, a.Now()), err
		},
		View: Next.answer,
	})
}

func join(on op.Service[agenda]) op.Operation {
	return op.New(on, op.Spec[agenda, string, Event]{
		Verb: "join", Effect: op.Write,
		Summary: locale.Key("calendar-join"),
		Help:    locale.Key("calendar-join-help"),
		Params: func(name *string) []op.Param {
			return []op.Param{eventParam(on, op.OptionalArg("event", name, locale.Key("calendar-join-event")), Event.hasCall)}
		},
		Run: func(ctx context.Context, a agenda, name string) (Event, error) {
			none := op.Fail(op.Failed, "calendar-error-no-call", locale.Int("days", daysAhead))
			if name != "" {
				none = op.Fail(op.Failed, "calendar-error-no-call-called", locale.Int("days", daysAhead), named.Quoted(name))
			}
			event, err := firstEvent(ctx, a, none, func(e Event) bool { return e.hasCall() && (name == "" || e.called(name)) })
			if err != nil {
				return Event{}, err
			}
			return event, a.Open(event.Call)
		},
		View: Event.answer,
	})
}

func watch(on op.Service[agenda]) op.Operation {
	return op.Watch(on, op.WatchSpec[agenda, op.None, Next]{
		Verb:    "watch",
		Summary: locale.Key("calendar-watch"),
		Run:     func(ctx context.Context, a agenda, _ op.None) iter.Seq2[Next, error] { return a.Follow(ctx) },
		View:    Next.answer,
	})
}
