package search

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/mail"
)

// CalendarEvents is lys-calendar's events (calendarapi.Client).
type CalendarEvents interface {
	Occurrences(ctx context.Context, from, to time.Time) ([]calendarapi.Occurrence, error)
	Details(ctx context.Context, keys []calendarapi.Key) ([]calendarapi.Details, error)
	Calendars(ctx context.Context) ([]calendarapi.Calendar, error)
}

// EventWindows shows an event in Calendar, and begins one that words say.
type EventWindows interface {
	ShowEvent(ctx context.Context, k calendarapi.Key) error
	BeginEvent(ctx context.Context, words string) error
}

// CalendarDeps is the events that are found, the window they are shown in, and
// how new ones are written.
type CalendarDeps struct {
	Events  CalendarEvents
	Windows EventWindows
	Writing EventWriting
}

const (
	// agendaDays is how many days the agenda lists, today the first.
	agendaDays = 7
	// meetingLead is how long before a call starts it is suggested.
	meetingLead = 15 * time.Minute
)

var (
	iconCalendar launcher.Icon = launcher.IconName(agenda.EventIcon)
	iconCall     launcher.Icon = launcher.IconName(agenda.CallIcon)
)

// CalendarSource offers the calendars' events from two typed letters,
// searched by title, location, calendar and attendees, and an Agenda row
// listing the coming days'. A call about to start is suggested on an
// empty query. It asks for the events once as the panel opens.
type CalendarSource struct {
	calendar CalendarDeps
	env      Env
	// mail writes to an event's attendees; nil offers no Email
	// Attendees.
	mail   *Mail
	now    func() time.Time
	failed func(error)
}

// NewCalendar offers the events of calendar, as of now, their calls opened through env and
// their attendees written to through mail (nil: no mail); what cannot be
// listed goes to failed.
func NewCalendar(calendar CalendarDeps, env Env, mail *Mail, now func() time.Time, failed func(error)) *CalendarSource {
	return &CalendarSource{calendar: calendar, env: env, mail: mail, now: now, failed: failed}
}

// Spec implements Provider.
func (*CalendarSource) Spec() Spec { return Spec{Section: SectionCalendar, MinQuery: 2} }

// calendarEvent is an event row's data: the event, its calendar's name, what
// else it says, and whether it is a call about to start.
type calendarEvent struct {
	agenda.Event
	calendar    string
	description string
	guests      []calendarapi.Guest
	suggested   bool
}

func (ev calendarEvent) hasCall() bool { return ev.Call.URL != "" }

// comingEvents is the Agenda row's data: the events it lists.
type comingEvents struct{ events []Entry }

// Load implements Loader: the Agenda and New Event rows, then each event of the coming
// days that has not ended, shown in the zone now is in.
func (c *CalendarSource) Load(ctx context.Context, publish func([]Entry)) {
	now := c.now()
	coming, err := c.coming(ctx, now)
	if err != nil {
		if ctx.Err() == nil {
			c.failed(err)
		}
		return
	}
	events := make([]Entry, len(coming))
	for i, ev := range coming {
		events[i] = eventEntry(ev, now)
	}
	publish(append([]Entry{agendaEntry(events), newEventEntry()}, events...))
}

// coming is the events of the coming days that have not ended, by day.
func (c *CalendarSource) coming(ctx context.Context, now time.Time) ([]calendarEvent, error) {
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	listed, err := c.calendar.Events.Occurrences(ctx, today, today.AddDate(0, 0, agendaDays))
	if err != nil {
		return nil, err
	}
	calendars, err := c.calendar.Events.Calendars(ctx)
	if err != nil {
		return nil, err
	}
	names := make(map[calendarapi.CalendarID]string, len(calendars))
	for _, cal := range calendars {
		names[cal.ID] = cal.Look.Name
	}
	events := make([]calendarEvent, 0, len(listed))
	keys := make([]calendarapi.Key, 0, len(listed))
	for _, o := range listed[:min(len(listed), calendarapi.MaxKeys)] {
		e := agenda.EventOf(o, now.Location())
		if !e.AllDay && !e.End.After(now) {
			continue
		}
		ev := calendarEvent{Event: e, calendar: names[o.Calendar]}
		ev.suggested = ev.hasCall() && e.Near(now, meetingLead)
		events, keys = append(events, ev), append(keys, o.Key)
	}
	details, err := c.calendar.Events.Details(ctx, keys)
	if err != nil {
		return nil, err
	}
	said := make(map[calendarapi.Key]calendarapi.Event, len(details))
	for _, d := range details {
		said[d.Key] = d.Event
	}
	for i := range events {
		event := said[events[i].Key]
		events[i].description, events[i].guests = event.Description, event.Guests
	}
	slices.SortStableFunc(events, func(a, b calendarEvent) int {
		return cmp.Or(cmp.Compare(civilDays(now, a.Start), civilDays(now, b.Start)), agenda.Compare(a.Event, b.Event))
	})
	return events, nil
}

// agendaEntry is the Agenda row over events.
func agendaEntry(events []Entry) Entry {
	subtitle := shelllocale.T("launcher-calendar-agenda-count", i18n.Int("count", int64(len(events))))
	lines := make([]string, len(events))
	for i, e := range events {
		lines[i] = e.Title + "\n" + e.Subtitle
	}
	e := Entry{
		ID: "calendar:agenda", Learn: "calendar:agenda", Title: shelllocale.T("launcher-calendar-agenda"), Subtitle: subtitle,
		Keywords: "agenda calendar events today schedule meetings upcoming", Icon: iconCalendar, Data: comingEvents{events: events},
	}
	if len(lines) > 0 {
		e.Preview = launcher.Preview{Text: strings.Join(lines, "\n\n")}
	}
	return e
}

// guestName is what a guest is called.
func guestName(g calendarapi.Guest) string { return cmp.Or(g.Person.Name, g.Person.Address) }

// eventEntry is ev's row as of now.
func eventEntry(ev calendarEvent, now time.Time) Entry {
	when := eventWhen(ev.Event, now)
	var keywords strings.Builder
	keywords.WriteString(ev.Location)
	keywords.WriteString(" ")
	keywords.WriteString(ev.calendar)
	for _, g := range ev.guests {
		keywords.WriteString(" ")
		keywords.WriteString(g.Person.Name)
		keywords.WriteString(" ")
		keywords.WriteString(g.Person.Address)
	}
	icon := iconCalendar
	if ev.hasCall() {
		icon = iconCall
	}
	title := ev.Summary
	if title == "" {
		title = shelllocale.T("launcher-calendar-untitled")
	}
	return Entry{
		ID: "calendar:" + ev.UID + "@" + strconv.FormatInt(ev.Start.Unix(), 10), Title: title, Subtitle: i18n.Detail(when, ev.calendar, ev.Location),
		Keywords: keywords.String(), Icon: icon, Preview: eventPreview(ev, title, when), Data: ev,
	}
}

// eventWhen is when e is: its day, as today or tomorrow where it is, and
// its times or all day.
func eventWhen(e agenda.Event, now time.Time) string {
	loader := shelllocale.Desktop()
	start, end := e.Start, e.End
	day := loader.Weekday(start)
	switch days := civilDays(now, start); days {
	case 0:
		day = shelllocale.T("launcher-calendar-today")
	case 1:
		day = shelllocale.T("launcher-calendar-tomorrow")
	}
	if e.AllDay {
		return shelllocale.T("launcher-calendar-when-all-day", i18n.Str("day", day))
	}
	if !end.After(start) {
		return shelllocale.T("launcher-calendar-when-at", i18n.Str("day", day), i18n.Str("start", loader.Time(start)))
	}
	return shelllocale.T("launcher-calendar-when", i18n.Str("day", day), i18n.Str("start", loader.Time(start)), i18n.Str("end", loader.Time(end)))
}

// civilDays is how many calendar days t's date is after from's, each
// read in its own zone.
func civilDays(from, t time.Time) int {
	fy, fm, fd := from.Date()
	ty, tm, td := t.Date()
	return int(time.Date(ty, tm, td, 0, 0, 0, 0, time.UTC).Sub(time.Date(fy, fm, fd, 0, 0, 0, 0, time.UTC)).Hours() / 24)
}

// previewFacts are the facts of a preview that there is something to say of.
type previewFacts []launcher.PreviewFact

// add adds value under the message label, nothing for "".
func (f *previewFacts) add(label, value string) {
	if value != "" {
		*f = append(*f, launcher.PreviewFact{Label: shelllocale.T(label), Value: value})
	}
}

// eventPreview describes ev in the side pane: its title, when, its calendar, where,
// its call, who comes, and its description.
func eventPreview(ev calendarEvent, title, when string) launcher.Preview {
	var facts previewFacts
	facts.add("launcher-calendar-fact-when", when)
	facts.add("launcher-calendar-fact-calendar", ev.calendar)
	facts.add("launcher-calendar-fact-location", ev.Location)
	facts.add("launcher-calendar-fact-call", ev.Call.Service)
	names := make([]string, len(ev.guests))
	for i, g := range ev.guests {
		names[i] = guestName(g)
	}
	facts.add("launcher-calendar-fact-attendees", strings.Join(names, ", "))
	return launcher.Preview{Title: title, Note: ev.description, Facts: facts}
}

// Suggests implements Suggester: a call about to start, or just started.
func (*CalendarSource) Suggests(e *Entry) bool {
	ev, ok := e.Data.(calendarEvent)
	return ok && ev.suggested
}

// Actions implements Provider: Show Agenda on the Agenda row; New Event asks for
// its words; on an
// event Show in Calendar, Join and Copy Call Link when it has a call, Copy Link, and
// Email Attendees.
func (c *CalendarSource) Actions(e Entry) []Action {
	switch d := e.Data.(type) {
	case comingEvents:
		return []Action{c.showAgenda(d)}
	case eventCommand:
		return []Action{{Title: e.Title, Icon: symbolic.Plus, Run: func(context.Context) Outcome { return Push{Level: c.writing()} }}}
	case calendarEvent:
		return c.eventActions(d)
	}
	return nil
}

// showAgenda lists the agenda's events in a level of their own.
func (c *CalendarSource) showAgenda(a comingEvents) Action {
	title := shelllocale.T("launcher-calendar-agenda")
	return Action{Title: shelllocale.T("launcher-action-show-agenda"), Icon: agenda.EventIcon, Run: func(context.Context) Outcome {
		if len(a.events) == 0 {
			return Stay{Message: shelllocale.T("launcher-calendar-agenda-empty")}
		}
		return Push{Level: &Level{Title: title, Placeholder: shelllocale.T("launcher-placeholder-filter"), Providers: []Provider{&agendaLevel{c: c, events: a.events}}}}
	}}
}

// agendaLevel is the Agenda's level: its events, in the order listed,
// each with its actions.
type agendaLevel struct {
	c      *CalendarSource
	events []Entry
}

func (*agendaLevel) Spec() Spec { return Spec{Section: SectionNone} }

func (*agendaLevel) Immediate() {}

func (l *agendaLevel) Load(_ context.Context, publish func([]Entry)) { publish(l.events) }

func (l *agendaLevel) Actions(e Entry) []Action { return l.c.Actions(e) }

// eventActions are ev's agenda.Commands, Show in Calendar after the first of
// them, then Copy Link and Email Attendees.
func (c *CalendarSource) eventActions(ev calendarEvent) []Action {
	commands := agenda.Commands(ev.Call)
	out := make([]Action, 0, len(commands)+3)
	for _, cmd := range commands {
		out = append(out, c.held(ev, c.commandAction(cmd)))
	}
	out = slices.Insert(out, min(1, len(out)), c.held(ev, showInCalendar(ev.Summary, func(ctx context.Context) error {
		return c.calendar.Windows.ShowEvent(ctx, ev.Key)
	})))
	out = append(out, c.held(ev, linkAction(link.Address{Kind: link.Event, ID: ev.UID})))
	if c.mail != nil && len(ev.guests) > 0 {
		to := make([]string, len(ev.guests))
		for i, g := range ev.guests {
			to[i] = mailto.Format([]mailapi.Address{{Name: g.Person.Name, Addr: g.Person.Address}})
		}
		out = append(out, c.held(ev, composeAction(*c.mail, shelllocale.T("launcher-action-email-attendees"), mail.NewMessage{To: to})))
	}
	return out
}

// showInCalendar has show bring the entry called name to the front in Calendar.
func showInCalendar(name string, show func(ctx context.Context) error) Action {
	return Action{Title: shelllocale.T("launcher-action-show-in-calendar"), Icon: symbolic.Calendar, Run: func(ctx context.Context) Outcome {
		if err := show(ctx); err != nil {
			return failed(name, err)
		}
		return Close{}
	}}
}

// commandAction runs cmd: an open through the environment, a copy as
// the session's outcome.
func (c *CalendarSource) commandAction(cmd agenda.Command) Action {
	a := Action{Title: cmd.Label, Icon: cmd.Icon}
	switch cmd.Effect {
	case agenda.OpenTarget:
		a.Run = func(context.Context) Outcome { return c.env.open(cmd.Label, cmd.Target) }
	case agenda.CopyTarget:
		a.Run = func(context.Context) Outcome { return Copy{Text: cmd.Target} }
	}
	return a
}

// held is a, run only while ev is still in its calendar: one deleted since
// it was listed says so and leaves the panel open.
func (c *CalendarSource) held(ev calendarEvent, a Action) Action {
	run := a.Run
	a.Run = func(ctx context.Context) Outcome {
		there, err := c.calendar.Events.Details(ctx, []calendarapi.Key{ev.Key})
		if err == nil && len(there) == 0 {
			err = calendarapi.ErrNoSuchEntry
		}
		if err != nil {
			return Failed{Summary: shelllocale.T("launcher-calendar-event-gone", i18n.Str("event", ev.Summary)), Err: err}
		}
		return run(ctx)
	}
	return a
}
