package calendar

import (
	"cmp"
	"context"
	"strings"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/calendars"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/lib/ical"
)

const searched = 50

func search(on op.Service[agenda]) op.Operation {
	return op.New(on, op.Spec[agenda, []string, []Event]{
		Verb: "search", Effect: op.Read,
		Summary: locale.Key("calendar-search"),
		Help:    locale.Key("calendar-search-help"),
		Params: func(words *[]string) []op.Param {
			return []op.Param{op.Arg("words", words, locale.Key("calendar-search-words"))}
		},
		Run: func(ctx context.Context, a agenda, words []string) ([]Event, error) {
			found, err := a.Search(ctx, strings.Join(words, " "))
			if err != nil {
				return nil, err
			}
			return a.Full(ctx, found)
		},
		View: func(events []Event) op.Document {
			return eventFields().Table(locale.Key("calendar-search-empty"), nil)(events)
		},
	})
}

type addParams struct {
	Name    string
	Folder  op.File
	URL     string
	Account string
}

func (p addParams) calendar() (calendarapi.NewCalendar, error) {
	n := calendarapi.NewCalendar{Kind: calendarapi.Local, Name: p.Name, Holds: calendarapi.Holds{Events: true, Todos: true}}
	given := 0
	for _, from := range []struct {
		kind           calendarapi.Kind
		place, account string
	}{{calendarapi.Folder, string(p.Folder), ""}, {calendarapi.Subscription, p.URL, ""}, {calendarapi.Online, "", p.Account}} {
		if cmp.Or(from.place, from.account) != "" {
			given++
			n.Kind, n.Place, n.Account = from.kind, from.place, from.account
		}
	}
	if given > 1 {
		return n, op.Fail(op.Misused, "calendar-error-one-place")
	}
	return n, nil
}

// Added is a calendar that is new.
type Added struct {
	Calendar
	calendars.Change
}

func (a Added) view() op.Document {
	return append(calendarFields.Record(a.Calendar), calendars.TakenBack(a.Change))
}

func add(on op.Service[agenda]) op.Operation {
	return op.New(on, op.Spec[agenda, addParams, Added]{
		Verb: "add", Effect: op.Write,
		Summary: locale.Key("calendar-add"),
		Help:    locale.Key("calendar-add-help"),
		Examples: []op.Example{
			{Args: "Work --folder ~/calendars/work", Does: locale.Key("calendar-add-example-1")},
			{Args: "Holidays --url https://example.org/holidays.ics", Does: locale.Key("calendar-add-example-2")},
		},
		Params: func(p *addParams) []op.Param {
			return []op.Param{
				op.Arg("name", &p.Name, locale.Key("calendar-add-name")),
				op.Flag("folder", &p.Folder, locale.Key("calendar-add-folder")),
				op.Flag("url", &p.URL, locale.Key("calendar-add-url")),
				op.Flag("account", &p.Account, locale.Key("calendar-add-account")),
			}
		},
		Files: func(_ context.Context, _ agenda, p *addParams) (op.Files, error) {
			if p.Folder == "" {
				return op.Files{}, nil
			}
			folder := []string{string(p.Folder)}
			return op.Files{Reads: folder, Changes: folder}, nil
		},
		Run: func(ctx context.Context, a agenda, p addParams) (Added, error) {
			n, err := p.calendar()
			if err != nil {
				return Added{}, err
			}
			added, err := a.AddCalendar(ctx, n)
			if err != nil {
				return Added{}, err
			}
			c, err := calendarCalled(ctx, a, string(added.ID))
			return Added{describe(c), calendars.Change{Undo: added.Undo}}, err
		},
		View: Added.view,
	})
}

// Removed is what is not there any more.
type Removed struct {
	Name string `json:"name"`
	calendars.Change
}

func (r Removed) view() op.Document {
	return op.Answer(append(op.Line{op.Text(r.Name), op.Message(locale.Key("calendar-removed"))}, calendars.TakenBack(r.Change)...)...)
}

type removeParams struct {
	Calendar  string
	Originals bool
}

func remove(on op.Service[agenda]) op.Operation {
	return op.New(on, op.Spec[agenda, removeParams, Removed]{
		Verb: "remove", Effect: op.Destructive,
		Summary: locale.Key("calendar-remove"),
		Help:    locale.Key("calendar-remove-help"),
		Params: func(p *removeParams) []op.Param {
			return []op.Param{
				completing(on, op.Arg("calendar", &p.Calendar, locale.Key("calendar-param-calendar"))),
				op.Flag("originals", &p.Originals, locale.Key("calendar-remove-originals")),
			}
		},
		Confirm: func(p removeParams) locale.Text {
			if p.Originals {
				return locale.Say("calendar-remove-originals-confirm", named.Quoted(p.Calendar))
			}
			return locale.Say("calendar-remove-confirm", named.Quoted(p.Calendar))
		},
		Run: func(ctx context.Context, a agenda, p removeParams) (Removed, error) {
			c, err := calendarCalled(ctx, a, p.Calendar)
			if err != nil {
				return Removed{}, err
			}
			back, err := a.RemoveCalendar(ctx, c.ID, calendarapi.ReachOf(p.Originals))
			return Removed{Name: c.Look.Name, Undo: back}, err
		},
		View: Removed.view,
	})
}

func sync(on op.Service[agenda]) op.Operation {
	return op.New(on, op.Spec[agenda, op.None, op.None]{
		Verb: "sync", Effect: op.Write, Public: true,
		Summary: locale.Key("calendar-sync"),
		Run:     func(ctx context.Context, a agenda, _ op.None) (op.None, error) { return op.None{}, a.Sync(ctx) },
		View:    op.Done,
	})
}

type createParams struct {
	Words    []string
	Calendar string
}

// Changed is an event that is new or another than before.
type Changed struct {
	Event
	calendars.Change
}

func create(on op.Service[agenda]) op.Operation {
	return op.New(on, op.Spec[agenda, createParams, Changed]{
		Verb: "create", Effect: op.Write,
		Summary:  locale.Key("calendar-create"),
		Help:     locale.Key("calendar-create-help"),
		Examples: []op.Example{{Args: "lunch with Ana friday 12:30 at Noma", Does: locale.Key("calendar-create-example")}},
		Params: func(p *createParams) []op.Param {
			return []op.Param{
				op.Arg("words", &p.Words, locale.Key("calendar-create-words")),
				calendarParam(on, &p.Calendar, "calendar-create-calendar"),
			}
		},
		Run: func(ctx context.Context, a agenda, p createParams) (Changed, error) {
			all, err := a.Calendars(ctx)
			if err != nil {
				return Changed{}, err
			}
			to, err := calendars.Target(all, p.Calendar, func(c calendarapi.Calendar) bool { return c.ForEvents })
			if err != nil {
				return Changed{}, err
			}
			return a.New(ctx, to, strings.Join(p.Words, " "))
		},
		View: func(c Changed) op.Document { return append(c.details(), calendars.TakenBack(c.Change)) },
	})
}

// Reply is what the user says to an invitation.
type Reply string

const (
	accept  Reply = "accept"
	maybe   Reply = "maybe"
	decline Reply = "decline"
)

func (Reply) Values() []string { return op.Strings([]Reply{accept, maybe, decline}) }

func (r Reply) answer() ical.Answer {
	switch r {
	case accept:
		return ical.Accepted
	case maybe:
		return ical.Tentative
	default:
		return ical.Declined
	}
}

type answerParams struct {
	Event   string
	Reply   Reply
	Comment string
	Times   calendarapi.Scope
}

func timesParam(times *calendarapi.Scope) op.Param {
	return calendars.Times(times, "calendar-param-times")
}

func tellParam(guests *calendarapi.Tell, help locale.Key) op.Param {
	return op.Flag("tell", guests, help)
}

func eventCalled(ctx context.Context, a agenda, name string) (Event, error) {
	return firstEvent(ctx, a, noneCalled(name), func(e Event) bool { return e.called(name) })
}

func answer(on op.Service[agenda]) op.Operation {
	return op.New(on, op.Spec[agenda, answerParams, Changed]{
		Verb: "answer", Effect: op.Destructive,
		Summary: locale.Key("calendar-answer"),
		Help:    locale.Key("calendar-answer-help"),
		Params: func(p *answerParams) []op.Param {
			p.Times = calendarapi.All
			return []op.Param{
				eventParam(on, op.Arg("event", &p.Event, eventHelp), func(e Event) bool { return e.Answer != "" }),
				op.Arg("reply", &p.Reply, locale.Key("calendar-answer-reply")),
				op.Flag("comment", &p.Comment, locale.Key("calendar-answer-comment")),
				timesParam(&p.Times),
			}
		},
		Run: func(ctx context.Context, a agenda, p answerParams) (Changed, error) {
			e, err := eventCalled(ctx, a, p.Event)
			if err != nil {
				return Changed{}, err
			}
			return a.Answer(ctx, e, p.Times, p.Reply.answer(), p.Comment)
		},
		View: func(c Changed) op.Document { return op.Document{append(c.line(), calendars.TakenBack(c.Change)...)} },
	})
}

type deleteParams struct {
	Event  string
	Times  calendarapi.Scope
	Guests calendarapi.Tell
}

func deleteEvent(on op.Service[agenda]) op.Operation {
	return op.New(on, op.Spec[agenda, deleteParams, Removed]{
		Verb: "delete", Effect: op.Destructive,
		Summary: locale.Say("calendar-delete", locale.Int("days", daysAhead)),
		Help:    locale.Key("calendar-delete-help"),
		Params: func(p *deleteParams) []op.Param {
			p.Times, p.Guests = calendarapi.This, calendarapi.TellGuests
			return []op.Param{
				eventParam(on, op.Arg("event", &p.Event, eventHelp), func(Event) bool { return true }),
				timesParam(&p.Times),
				tellParam(&p.Guests, "calendar-delete-tell"),
			}
		},
		Confirm: func(p deleteParams) locale.Text { return locale.Say("calendar-delete-confirm", named.Quoted(p.Event)) },
		Run: func(ctx context.Context, a agenda, p deleteParams) (Removed, error) {
			e, err := eventCalled(ctx, a, p.Event)
			if err != nil {
				return Removed{}, err
			}
			back, err := a.Delete(ctx, e, p.Times, p.Guests)
			return Removed{Name: e.Summary, Undo: back}, err
		},
		View: Removed.view,
	})
}
