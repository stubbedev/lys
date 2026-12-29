package announce

import (
	"context"
	"strings"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/source"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/desktopnotify"
)

// Teller tells the user something that asks for no answer.
type Teller interface {
	Send(ctx context.Context, n desktopnotify.Notice) error
}

// Lacks tells the user which details of todos the server of a calendar has no
// place for, off the caller's goroutine.
func (a *Announcer) Lacks(calendar string, details []source.Detail) {
	t := a.T()
	names := make([]string, len(details))
	for i, d := range details {
		names[i] = t.Get("calendar-" + string(d))
	}
	n := desktopnotify.Notice{
		AppName: calendarapi.Program, Icon: icon, Summary: t.Get("calendar-lacks-title", i18n.Str("calendar", calendar)),
		Body: t.Get("calendar-lacks", i18n.Str("details", strings.Join(names, ", "))),
	}
	go func() {
		if err := a.Tell.Send(a.Life, n); err != nil && a.Life.Err() == nil {
			a.Failed(err)
		}
	}()
}
