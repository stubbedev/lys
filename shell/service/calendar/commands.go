package calendar

import (
	"github.com/stubbedev/lys/calendar/meeting"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
)

// The icons an event, its call and its copied link show as.
const (
	EventIcon   = symbolic.Calendar
	MeetingIcon = symbolic.Video
)

// Effect is what running a Command does with its target.
type Effect int

// The effects: OpenTarget hands the target, a link or the event's file,
// to its default app; CopyTarget copies it.
const (
	OpenTarget Effect = iota
	CopyTarget
)

// Command is one thing an event offers, in the launcher and the
// calendar dropdown alike.
type Command struct {
	Label, Icon string
	Effect      Effect
	Target      string
}

// Commands are what o offers: Join and Copy Link when it has a call,
// then Open in Calendar App.
func Commands(o Occurrence) []Command {
	open := OpenInApp(o)
	link := meeting.Of(o.Location, o.URL, o.Description)
	if link.URL == "" {
		return []Command{open}
	}
	return []Command{
		{Label: shelllocale.T("calendar-event-join", i18n.Str("service", link.Service)), Icon: MeetingIcon, Effect: OpenTarget, Target: link.URL},
		{Label: shelllocale.T("calendar-event-copy-link"), Icon: symbolic.Copy, Effect: CopyTarget, Target: link.URL},
		open,
	}
}

// OpenInApp opens o's file in the calendar app.
func OpenInApp(o Occurrence) Command {
	return Command{Label: shelllocale.T("calendar-event-open-in-app"), Icon: EventIcon, Effect: OpenTarget, Target: o.Path}
}
