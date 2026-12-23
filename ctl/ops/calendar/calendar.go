// Package calendar is the operations on the calendars that the desktop
// shows.
package calendar

import (
	"context"
	"fmt"
	"iter"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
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
		Summary: "The events of the calendars, and their calls",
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

func (c Calendar) candidate() op.Candidate { return op.Candidate{Value: c.Name, Help: c.Folder} }

func (c Calendar) holds(e Event) bool { return filepath.Dir(e.Path) == c.Folder }

var calendarFields = op.Fields[Calendar]{
	{Label: "Calendar", Value: func(c Calendar) op.Value { return op.Text(c.Name) }},
	{Label: "Folder", Value: func(c Calendar) op.Value { return op.Text(c.Folder).In(op.Muted) }},
}

func list(on op.Service[agenda]) op.Operation {
	return op.New(on, op.Spec[agenda, op.None, []Calendar]{
		Verb: "list", Effect: op.Read, Public: true,
		Summary: "List the calendars",
		Help:    "Calendars are folders of .ics files, which vdirsyncer and others fill. The clock's settings say which the desktop shows.",
		Run:     func(ctx context.Context, a agenda, _ op.None) ([]Calendar, error) { return a.Calendars(ctx) },
		View:    calendarFields.Table("No calendar is set up.", nil),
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
		{Label: "When", Value: func(e Event) op.Value { return op.Text(e.when()) }},
		{Label: "Event", Value: func(e Event) op.Value { return op.Text(e.Summary) }},
		{Label: "Location", Value: func(e Event) op.Value { return op.Text(e.Location) }},
		{Label: "Calendar", Value: func(e Event) op.Value { return op.Text(e.Calendar).In(op.Muted) }},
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
		op.Field[Event]{Label: "Call", Value: func(e Event) op.Value { return op.Text(e.Call) }},
		op.Field[Event]{Label: "Link", Value: func(e Event) op.Value { return op.Text(e.URL) }},
		op.Field[Event]{Label: "Attendees", Value: func(e Event) op.Value { return op.Text(e.attendees()) }},
		op.Field[Event]{Label: "Description", Value: func(e Event) op.Value { return op.Text(e.Description) }},
		op.Field[Event]{Label: "File", Value: func(e Event) op.Value { return op.Text(e.Path) }},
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
		Summary: "List the events of the next week, or of other days",
		Help:    "A time is a day such as 2026-03-04, today, tomorrow or yesterday, or a minute such as 2026-03-04T15:30. Each occurrence of an event that repeats is listed.",
		Examples: []op.Example{
			{Args: "--from today --until today", Does: "list the events of today"},
			{Args: "--from 2026-03-01 --until 2026-03-31 --calendar work", Does: "list a month of one calendar"},
		},
		Params: func(p *eventsParams) []op.Param {
			return []op.Param{
				op.Flag("from", &p.From, "When to start, now unless given"),
				op.Flag("until", &p.Until, "When to stop, after the whole day if it is one; a week from the start unless given"),
				op.Flag("calendar", &p.Calendar, "The name of the only calendar to list").Completing(
					named.Completing(on, func(ctx context.Context, a agenda) ([]Calendar, error) { return a.Calendars(ctx) }, Calendar.candidate)),
			}
		},
		Run:  listEvents,
		View: func(events []Event) op.Document { return eventFields().Table("There are no events.", nil)(events) },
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
		return nil, op.Errorf(op.Misused, "%w", err)
	}
	all, err := a.Between(ctx, from, until)
	if err != nil || p.Calendar == "" {
		return all, err
	}
	calendars, err := a.Calendars(ctx)
	if err != nil {
		return nil, err
	}
	only, err := named.One(named.Kind{Word: "calendar", Key: "folder"}, calendars, p.Calendar, Calendar.called)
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
	}, func(e Event) op.Candidate { return op.Candidate{Value: e.Summary, Help: e.when()} }))
}

const eventHelp = "The name or the uid of an event"

func show(on op.Service[agenda]) op.Operation {
	return op.New(on, op.Spec[agenda, string, Event]{
		Verb: "show", Effect: op.Read,
		Summary: "Show an event of the next 31 days in full",
		Help:    "Of an event that repeats it shows the first that is not over.",
		Params: func(name *string) []op.Param {
			return []op.Param{eventParam(on, op.Arg("event", name, eventHelp), func(Event) bool { return true })}
		},
		Run: func(ctx context.Context, a agenda, name string) (Event, error) {
			return firstEvent(ctx, a, fmt.Sprintf("no event of the next %d days is called %q", daysAhead, name), func(e Event) bool { return e.called(name) })
		},
		View: Event.details,
	})
}

func firstEvent(ctx context.Context, a agenda, none string, fits func(Event) bool) (Event, error) {
	all, err := upcoming(ctx, a)
	if err != nil {
		return Event{}, err
	}
	i := slices.IndexFunc(all, fits)
	if i < 0 {
		return Event{}, op.Errorf(op.Failed, "%s", none)
	}
	return all[i], nil
}

// Next is the event to come, nil when there is none.
type Next struct {
	Event *Event `json:"event"`
}

func (n Next) answer() op.Document {
	if n.Event == nil {
		return op.Answer(op.Text(fmt.Sprintf("nothing in the next %d days", daysAhead)).In(op.Muted))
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
		Summary: "Print the event that starts next",
		Help:    "Events that last whole days are left out.",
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
		Summary: "Open the call of the event that is on or comes next",
		Help:    "It finds the links of Google Meet, Microsoft Teams, Zoom and Jitsi Meet in an event.",
		Params: func(name *string) []op.Param {
			return []op.Param{eventParam(on, op.OptionalArg("event", name, eventHelp+" with a call"), Event.hasCall)}
		},
		Run: func(ctx context.Context, a agenda, name string) (Event, error) {
			none := fmt.Sprintf("no event of the next %d days has a call", daysAhead)
			if name != "" {
				none = fmt.Sprintf("no event of the next %d days that has a call is called %q", daysAhead, name)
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
		Summary: "Print the event that starts next, now and when it is another",
		Run:     func(ctx context.Context, a agenda, _ op.None) iter.Seq2[Next, error] { return a.Follow(ctx) },
		View:    Next.answer,
	})
}
