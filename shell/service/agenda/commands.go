package agenda

import (
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
)

// The icons an event and its call show as.
const (
	EventIcon = symbolic.Calendar
	CallIcon  = symbolic.Video
)

// Effect is what running a Command does with its target.
type Effect int

const (
	// OpenTarget opens the target with its default app.
	OpenTarget Effect = iota
	// CopyTarget copies the target.
	CopyTarget
)

// Command is one thing an event offers, in the launcher and the calendar
// dropdown alike.
type Command struct {
	Label, Icon string
	Effect      Effect
	Target      string
}

// Commands are what an event with a call offers: to join it and to copy its
// link. One without offers nothing.
func Commands(call calendarapi.Call) []Command {
	if call.URL == "" {
		return nil
	}
	return []Command{
		{Label: shelllocale.T("calendar-event-join", i18n.Str("service", call.Service)), Icon: CallIcon, Effect: OpenTarget, Target: call.URL},
		{Label: shelllocale.T("calendar-event-copy-link"), Icon: symbolic.Copy, Effect: CopyTarget, Target: call.URL},
	}
}
