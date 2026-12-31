// Package calendar is the operations on the calendars and their events.
package calendar

import (
	"context"
	"iter"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/calendars"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/ctl/ops/internal/undoing"
	"github.com/stubbedev/lys/lib/ical"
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
			return []op.Operation{
				list(on), add(on), remove(on), sync(on),
				events(on), search(on), show(on), next(on), join(on), watch(on),
				create(on), edit(on), answer(on), deleteEvent(on),
				problems(on), settle(on), undoing.Operation(on, calendarapi.Program, agenda.Undo, calendars.TakenBack),
			}
		},
	}
}

// Calendar is a calendar and how it stands with where it is kept.
type Calendar struct {
	ID      calendarapi.CalendarID `json:"id"`
	Name    string                 `json:"name"`
	Color   string                 `json:"color"`
	Kind    calendarapi.Kind       `json:"kind"`
	Account string                 `json:"account,omitempty"`
	Folder  string                 `json:"folder,omitempty"`
	URL     string                 `json:"url,omitempty"`
	Events  bool                   `json:"events"`
	Todos   bool                   `json:"todos"`
	// ReadOnly is one that only shows what another has.
	ReadOnly bool              `json:"read_only"`
	State    calendarapi.State `json:"state"`
	Error    string            `json:"error,omitempty"`
	// Waiting is how many changes were not sent yet.
	Waiting int32 `json:"waiting"`

	where string
}

func describe(c calendarapi.Calendar) Calendar {
	out := Calendar{
		ID: c.ID, Name: c.Look.Name, Color: c.Look.Color, Kind: c.Kind, Account: c.Account, Events: c.Holds.Events, Todos: c.Holds.Todos,
		ReadOnly: c.ReadOnly, State: c.State, Error: c.Error, Waiting: c.Waiting, where: calendars.Where(c),
	}
	switch c.Kind {
	case calendarapi.Folder:
		out.Folder = c.Place
	case calendarapi.Subscription:
		out.URL = c.Place
	case calendarapi.Local, calendarapi.Online, calendarapi.Contacts:
	}
	return out
}

func (c Calendar) tone() op.Tone {
	switch c.State {
	case calendarapi.Offline:
		return op.Bad
	case calendarapi.SignIn:
		return op.Warn
	default:
		return op.Good
	}
}

var calendarFields = op.Fields[Calendar]{
	{Label: "calendar-label-calendar", Value: func(c Calendar) op.Value { return op.Text(c.Name) }},
	{Label: "ctl-label-kind", Value: func(c Calendar) op.Value { return op.Text(c.Kind) }},
	{Label: "calendar-label-from", Value: func(c Calendar) op.Value { return op.If(c.where != "", op.Text(c.where).In(op.Muted)) }},
	{Label: "ctl-label-state", Value: func(c Calendar) op.Value { return op.Text(c.State).In(c.tone()) }},
	{Label: "ctl-label-error", Value: func(c Calendar) op.Value { return op.If(c.Error != "", op.Text(c.Error).In(op.Bad)) }},
}

func completing(on op.Service[agenda], p op.Param) op.Param {
	return p.Completing(named.Completing(on, func(ctx context.Context, a agenda) ([]calendarapi.Calendar, error) { return a.Calendars(ctx) }, calendars.Candidate))
}

func calendarParam(on op.Service[agenda], into *string, help locale.Key) op.Param {
	return completing(on, op.Flag("calendar", into, help))
}

func list(on op.Service[agenda]) op.Operation {
	return op.New(on, op.Spec[agenda, op.None, []Calendar]{
		Verb: "list", Effect: op.Read,
		Summary: locale.Key("calendar-list"),
		Help:    locale.Key("calendar-list-help"),
		Run: func(ctx context.Context, a agenda, _ op.None) ([]Calendar, error) {
			all, err := a.Calendars(ctx)
			out := make([]Calendar, len(all))
			for i, c := range all {
				out[i] = describe(c)
			}
			return out, err
		},
		View: calendarFields.Table(locale.Key("calendar-list-empty"), nil),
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
	// Answer is what the user said to the invitation, empty for none.
	Answer ical.Answer `json:"answer,omitempty"`

	key  calendarapi.Key
	in   calendarapi.CalendarID
	goes bool
}

func (e Event) called(name string) bool { return strings.EqualFold(e.Summary, name) || e.UID == name }

func (e Event) hasCall() bool { return e.Call != "" }

func (e Event) when() string {
	start, last := e.Start.Local(), e.End.Local()
	if e.AllDay {
		last = last.Add(-time.Nanosecond)
	}
	sameDay := start.Format(time.DateOnly) == last.Format(time.DateOnly)
	from := calendars.When(start, e.AllDay)
	switch {
	case !last.After(start), e.AllDay && sameDay:
		return from
	case sameDay:
		return from + " – " + last.Format("15:04")
	default:
		return from + " – " + calendars.When(last, e.AllDay)
	}
}

func (e Event) answer() op.Document { return op.Document{e.line()} }

func (e Event) line() op.Line {
	return op.Line{op.Text(e.when()), op.Text(e.Summary), op.Text(e.Location).In(op.Muted)}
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
				calendarParam(on, &p.Calendar, "calendar-events-calendar"),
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
	if err := calendarapi.CheckRange(from, until); err != nil {
		return nil, op.Kinded(op.Misused, err)
	}
	all, err := a.Between(ctx, from, until)
	if err != nil {
		return nil, err
	}
	if p.Calendar != "" {
		only, err := calendarCalled(ctx, a, p.Calendar)
		if err != nil {
			return nil, err
		}
		all = slices.DeleteFunc(all, func(e Event) bool { return e.in != only.ID })
	}
	return a.Full(ctx, all)
}

func calendarCalled(ctx context.Context, a agenda, name string) (calendarapi.Calendar, error) {
	all, err := a.Calendars(ctx)
	if err != nil {
		return calendarapi.Calendar{}, err
	}
	return calendars.Called(all, name)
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

func noneCalled(name string) error {
	return op.Fail(op.Failed, "calendar-error-no-event", locale.Int("days", daysAhead), named.Quoted(name))
}

func show(on op.Service[agenda]) op.Operation {
	return op.New(on, op.Spec[agenda, string, Event]{
		Verb: "show", Effect: op.Read,
		Summary: locale.Say("calendar-show", locale.Int("days", daysAhead)),
		Help:    locale.Key("calendar-show-help"),
		Params: func(name *string) []op.Param {
			return []op.Param{eventParam(on, op.Arg("event", name, eventHelp), func(Event) bool { return true })}
		},
		Run:  eventCalled,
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
	full, err := a.Full(ctx, all[i:i+1])
	if err != nil {
		return Event{}, err
	}
	if len(full) == 0 {
		return Event{}, none
	}
	return full[0], nil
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
// that last whole days, are called off or that the user declined.
func nextOf(events []Event, now time.Time) Next {
	i := slices.IndexFunc(events, func(e Event) bool { return !e.AllDay && e.goes && e.Start.After(now) })
	if i < 0 {
		return Next{}
	}
	return Next{Event: &events[i]}
}

func nextFull(ctx context.Context, a agenda, n Next) (Next, error) {
	if n.Event == nil {
		return n, nil
	}
	full, err := a.Full(ctx, []Event{*n.Event})
	if err != nil || len(full) == 0 {
		return Next{}, err
	}
	return Next{Event: &full[0]}, nil
}

func next(on op.Service[agenda]) op.Operation {
	return op.New(on, op.Spec[agenda, op.None, Next]{
		Verb: "next", Effect: op.Read,
		Summary: locale.Key("calendar-next"),
		Help:    locale.Key("calendar-next-help"),
		Run: func(ctx context.Context, a agenda, _ op.None) (Next, error) {
			all, err := upcoming(ctx, a)
			if err != nil {
				return Next{}, err
			}
			return nextFull(ctx, a, nextOf(all, a.Now()))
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
