package search

import (
	"context"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/quickadd"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/undoing"
)

// EventStore adds events (calendarapi.Client).
type EventStore interface {
	QuickEvent(ctx context.Context, to calendarapi.CalendarID, words, locale string) (calendarapi.Changed, error)
	Undo(ctx context.Context, t calendarapi.Token) (calendarapi.Token, error)
}

// EventWords say what an event has besides its name, as Calendar does.
type EventWords interface {
	Span(start, end calendarapi.Moment) string
	Rule(rule string) string
}

// EventWriting is how the words of a new event are read, and where it goes.
type EventWriting struct {
	Store EventStore
	Words EventWords
	// To is the calendar that new events go to (agenda.Agenda), nil for none.
	To func() *calendarapi.Calendar
	// Locale is the language that the words are in.
	Locale string
}

// eventWord starts an event: `event lunch with Ana friday 12:30`.
const eventWord = "event "

var iconNewEvent launcher.Icon = launcher.IconName(symbolic.Plus)

// EventAnswer answers `event lunch with Ana friday 12:30` with what the words
// say: Enter begins the event in Calendar, and a second action adds it at once.
type EventAnswer struct {
	calendar CalendarDeps
	undo     undoing.Offer
	now      func() time.Time
	reader   quickadd.Reader
	// word is what starts an event, "" where every text is one.
	word string
}

// NewEventAnswer answers `event …`, reading days by now.
func NewEventAnswer(calendar CalendarDeps, undo undoing.Offer, now func() time.Time) *EventAnswer {
	return &EventAnswer{calendar: calendar, undo: undo, now: now, reader: quickadd.For(calendar.Writing.Locale), word: eventWord}
}

// Spec implements Provider.
func (*EventAnswer) Spec() Spec { return Spec{Section: SectionAnswer} }

func (*EventAnswer) prefixes() []string { return []string{"event"} }

// newEvent is the answer's data: what was typed, what it is called, and where it
// goes.
type newEvent struct {
	words, summary string
	to             calendarapi.CalendarID
}

// Answer implements Answerer.
func (a *EventAnswer) Answer(query string) []Entry {
	words, ok := typedArg(query, a.word)
	if !ok || words == "" {
		return nil
	}
	to := a.calendar.Writing.To()
	if to == nil {
		return nil
	}
	now := a.now()
	event := a.reader.Read(words, now).Event(now)
	if event.Summary == "" {
		return nil
	}
	say := a.calendar.Writing.Words
	parts := []string{event.Summary, say.Span(event.Start, event.End)}
	if event.Rule != "" {
		parts = append(parts, say.Rule(event.Rule))
	}
	return []Entry{{
		ID: "event-new", Title: shelllocale.T("launcher-event-new"), Subtitle: i18n.Detail(append(parts, event.Location, to.Look.Name)...),
		Icon: iconNewEvent, Data: newEvent{words: words, summary: event.Summary, to: to.ID},
	}}
}

// Actions implements Provider: New Event begins it in Calendar, and Add to
// Calendar adds it as it is.
func (a *EventAnswer) Actions(e Entry) []Action {
	n, ok := e.Data.(newEvent)
	if !ok {
		return nil
	}
	return []Action{
		{Title: e.Title, Icon: symbolic.Plus, Run: func(ctx context.Context) Outcome {
			if err := a.calendar.Windows.BeginEvent(ctx, n.words); err != nil {
				return failed(e.Title, err)
			}
			return Close{}
		}},
		{Title: shelllocale.T("launcher-action-add-event"), Icon: symbolic.Check, Run: func(ctx context.Context) Outcome {
			writing := a.calendar.Writing
			added, err := writing.Store.QuickEvent(ctx, n.to, n.words, writing.Locale)
			if err != nil {
				return Failed{Summary: shelllocale.T("launcher-event-not-added"), Err: err}
			}
			a.undo(shelllocale.T("undo-added", i18n.Str("what", n.summary)), undoing.By(added.Undo, writing.Store.Undo))
			return Close{}
		}},
	}
}

// eventCommand is the New Event row's data.
type eventCommand struct{}

func newEventEntry() Entry {
	return Entry{
		ID: "calendar:new", Learn: "calendar:new", Title: shelllocale.T("launcher-event-new"), Keywords: shelllocale.T("launcher-event-keywords"),
		Icon: iconNewEvent, Data: eventCommand{},
	}
}

// writing takes an event's words, answered with what they say.
func (c *CalendarSource) writing() *Level {
	answer := NewEventAnswer(c.calendar, c.env.Undo, c.now)
	answer.word = ""
	return &Level{
		Title: shelllocale.T("launcher-event-new"), Placeholder: shelllocale.T("launcher-event-placeholder"),
		Providers: []Provider{answer},
	}
}
