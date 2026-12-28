package search

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/meeting"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/shell/service/calendar"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/mail"
)

// CalendarEvents is the configured calendars' events, recurrences and
// zones expanded as the bar's calendar dropdown reads them
// (*calendar.Store).
type CalendarEvents interface {
	Between(from, until time.Time) []calendar.Occurrence
}

const (
	// agendaDays is how many days the agenda lists, today the first.
	agendaDays = 7
	// meetingLead is how long before a call starts it is suggested.
	meetingLead = 15 * time.Minute
	// meetingGrace is how long after a call started it is still
	// suggested, for joining late.
	meetingGrace = 5 * time.Minute
)

var (
	iconCalendar launcher.Icon = launcher.IconName(calendar.EventIcon)
	iconMeeting  launcher.Icon = launcher.IconName(calendar.MeetingIcon)
)

// CalendarSource offers the calendars' events from two typed letters,
// searched by title, location, calendar and attendees, and an Agenda row
// listing the coming days'. A call about to start is suggested on an
// empty query. It reads the events once as the panel opens.
type CalendarSource struct {
	events CalendarEvents
	env    Env
	// mail writes to an event's attendees; nil offers no Email
	// Attendees.
	mail *Mail
	now  func() time.Time
}

// NewCalendar offers events, as of now, opened through env and written
// to through mail (nil: no mail).
func NewCalendar(events CalendarEvents, env Env, mail *Mail, now func() time.Time) *CalendarSource {
	return &CalendarSource{events: events, env: env, mail: mail, now: now}
}

// Spec implements Provider.
func (*CalendarSource) Spec() Spec { return Spec{Section: SectionCalendar, MinQuery: 2} }

// Immediate implements Immediate: the store holds the events in memory.
func (*CalendarSource) Immediate() {}

// calendarEvent is an event row's data: the occurrence, its join link
// when it has one, and whether it is a call about to start.
type calendarEvent struct {
	calendar.Occurrence
	link      calendarapi.Call
	hasLink   bool
	suggested bool
}

// agenda is the Agenda row's data: the events it lists.
type agenda struct{ events []Entry }

// Load implements Loader: the Agenda row, then each event of the coming
// days that has not ended, compared as instants and shown in the zone
// now is in.
func (c *CalendarSource) Load(_ context.Context, publish func([]Entry)) {
	now := c.now()
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	listed := c.events.Between(today.UTC(), today.AddDate(0, 0, agendaDays).UTC())
	events := make([]Entry, 0, len(listed))
	for _, o := range listed {
		if !o.AllDay && !o.End.After(now) {
			continue
		}
		events = append(events, c.eventEntry(o, now))
	}
	publish(append([]Entry{agendaEntry(events)}, events...))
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
		Keywords: "agenda calendar events today schedule meetings upcoming", Icon: iconCalendar, Data: agenda{events: events},
	}
	if len(lines) > 0 {
		e.Preview = launcher.Preview{Text: strings.Join(lines, "\n\n")}
	}
	return e
}

// eventEntry is o's row as of now.
func (c *CalendarSource) eventEntry(o calendar.Occurrence, now time.Time) Entry {
	ev := calendarEvent{Occurrence: o}
	ev.link = meeting.Of(o.Location, o.URL, o.Description)
	ev.hasLink = ev.link.URL != ""
	ev.suggested = ev.hasLink && !o.AllDay && !now.Before(o.Start.Add(-meetingLead)) && now.Before(o.Start.Add(meetingGrace))
	when := eventWhen(o, now)
	var keywords strings.Builder
	keywords.WriteString(o.Location)
	keywords.WriteString(" ")
	keywords.WriteString(o.Calendar)
	for _, a := range o.Attendees {
		keywords.WriteString(" ")
		keywords.WriteString(a.Name)
		keywords.WriteString(" ")
		keywords.WriteString(a.Addr)
	}
	icon := iconCalendar
	if ev.hasLink {
		icon = iconMeeting
	}
	title := o.Summary
	if title == "" {
		title = shelllocale.T("launcher-calendar-untitled")
	}
	return Entry{
		ID: "calendar:" + o.UID + "@" + strconv.FormatInt(o.Start.Unix(), 10), Title: title, Subtitle: i18n.Detail(when, o.Calendar, o.Location),
		Keywords: keywords.String(), Icon: icon, Preview: eventPreview(ev, when), Data: ev,
	}
}

// eventWhen is when o is, in now's zone: its day, as today or tomorrow
// where it is, and its times or all day.
func eventWhen(o calendar.Occurrence, now time.Time) string {
	loader := shelllocale.Desktop()
	start, end := o.Start.In(now.Location()), o.End.In(now.Location())
	day := loader.Weekday(start)
	switch days := civilDays(now, start); days {
	case 0:
		day = shelllocale.T("launcher-calendar-today")
	case 1:
		day = shelllocale.T("launcher-calendar-tomorrow")
	}
	if o.AllDay {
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

// eventPreview describes ev in the side pane: when, its calendar, where,
// its call, who comes, and its description.
func eventPreview(ev calendarEvent, when string) launcher.Preview {
	facts := []launcher.PreviewFact{{Label: shelllocale.T("launcher-calendar-fact-when"), Value: when}}
	add := func(key, value string) {
		if value != "" {
			facts = append(facts, launcher.PreviewFact{Label: shelllocale.T(key), Value: value})
		}
	}
	add("launcher-calendar-fact-calendar", ev.Calendar)
	add("launcher-calendar-fact-location", ev.Location)
	if ev.hasLink {
		add("launcher-calendar-fact-call", ev.link.Service)
	}
	if len(ev.Attendees) > 0 {
		names := make([]string, len(ev.Attendees))
		for i, a := range ev.Attendees {
			names[i] = a.Addr
			if a.Name != "" {
				names[i] = a.Name
			}
		}
		add("launcher-calendar-fact-attendees", strings.Join(names, ", "))
	}
	return launcher.Preview{Facts: facts, Text: ev.Description}
}

// Suggests implements Suggester: a call about to start, or just started.
func (*CalendarSource) Suggests(e *Entry) bool {
	ev, ok := e.Data.(calendarEvent)
	return ok && ev.suggested
}

// Actions implements Provider: Show Agenda on the Agenda row; on an
// event Join and Copy Link when it has a call, Open in Calendar App, and
// Email Attendees.
func (c *CalendarSource) Actions(e Entry) []Action {
	switch d := e.Data.(type) {
	case agenda:
		return []Action{c.showAgenda(d)}
	case calendarEvent:
		return c.eventActions(d)
	}
	return nil
}

// showAgenda lists the agenda's events in a level of their own.
func (c *CalendarSource) showAgenda(a agenda) Action {
	title := shelllocale.T("launcher-calendar-agenda")
	return Action{Title: shelllocale.T("launcher-action-show-agenda"), Icon: calendar.EventIcon, Run: func(context.Context) Outcome {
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

// eventActions are ev's calendar.Commands, then Email Attendees.
func (c *CalendarSource) eventActions(ev calendarEvent) []Action {
	commands := calendar.Commands(ev.Occurrence)
	out := make([]Action, 0, len(commands)+1)
	for _, cmd := range commands {
		out = append(out, held(ev, c.commandAction(cmd)))
	}
	if c.mail != nil && len(ev.Attendees) > 0 {
		to := make([]string, len(ev.Attendees))
		for i, a := range ev.Attendees {
			to[i] = mailto.Format([]mailapi.Address{{Name: a.Name, Addr: a.Addr}})
		}
		out = append(out, held(ev, composeAction(*c.mail, shelllocale.T("launcher-action-email-attendees"), mail.NewMessage{To: to})))
	}
	return out
}

// commandAction runs cmd: an open through the environment, a copy as
// the session's outcome.
func (c *CalendarSource) commandAction(cmd calendar.Command) Action {
	a := Action{Title: cmd.Label, Icon: cmd.Icon}
	switch cmd.Effect {
	case calendar.OpenTarget:
		a.Run = func(context.Context) Outcome { return c.env.open(cmd.Label, cmd.Target) }
	case calendar.CopyTarget:
		a.Run = func(context.Context) Outcome { return Copy{Text: cmd.Target} }
	}
	return a
}

// held is a, run only while ev's file is still in its calendar: an event
// deleted since it was listed says so and leaves the panel open.
func held(ev calendarEvent, a Action) Action {
	run := a.Run
	a.Run = func(ctx context.Context) Outcome {
		if _, err := os.Stat(ev.Path); err != nil {
			return Failed{Summary: shelllocale.T("launcher-calendar-event-gone", i18n.Str("event", ev.Summary)), Err: err}
		}
		return run(ctx)
	}
	return a
}
