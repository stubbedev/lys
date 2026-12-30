package lockview

import (
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/strftime"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const eventIconPx = 16

// longEventTitle is how many characters of a title the line has room for.
const longEventTitle = 40

// Event is the next event as the lock screen knows it: Title is "" for one that
// says nothing of itself.
type Event struct {
	Start time.Time
	Title string
}

// Text is what the lock screen says of e at now: nothing of one that has begun or
// is on another day, and its title only where shown has it.
func (e Event) Text(shown config.LockEvent, clock config.StrftimeFormat, now time.Time) string {
	y, m, d := now.Date()
	midnight := time.Date(y, m, d+1, 0, 0, 0, 0, now.Location())
	if shown == config.LockEventNothing || !e.Start.After(now) || !e.Start.Before(midnight) {
		return ""
	}
	at := strftime.HourAndMinute(clock.Layout().TwelveHour()).FormatIn(e.Start, shelllocale.ClockNames())
	if shown == config.LockEventTime || e.Title == "" {
		return shelllocale.T("lock-next-event", i18n.Str("time", at))
	}
	return i18n.Detail(at, e.Title)
}

// EventLine is the lock screen's line under the clock with the next event.
type EventLine struct {
	Root  *widget.Box
	Label *widget.Label
}

// NewEventLine is a hidden line.
func NewEventLine(font render.Font) *EventLine {
	l := &EventLine{
		Root:  widget.NewBox(widget.Row, widget.Current().Spacing, 0),
		Label: widget.NewLabel(widget.TextFace{Font: font, Px: widgets.TextPx(styling.Body, 1)}, "", 0),
	}
	l.Label.AddClass(css.Numeric)
	l.Label.SetEllipsize(widget.EllipsizeEnd)
	l.Label.SetMaxWidthChars(longEventTitle)
	l.Root.AddClass("lock-event")
	l.Root.AppendAligned(widget.NewThemeIcon(symbolic.Calendar, eventIconPx), false, widget.AlignCenter)
	l.Root.AppendAligned(l.Label, false, widget.AlignCenter)
	l.Root.SetVisible(false)
	return l
}

// Set shows text, or hides the line for "".
func (l *EventLine) Set(text string) {
	l.Label.SetText(text)
	l.Root.SetVisible(text != "")
}
