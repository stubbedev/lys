package bar

import (
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/ui/widget"
)

// longEvent is how many characters of an event the bar has room for.
const longEvent = 28

// nextEvent is the event that is near, beside the clock: a click joins its
// call, or shows one without a call in Calendar.
type nextEvent struct {
	*widget.Box
	ctx    ModuleContext
	opener eventOpener
	shown  agenda.Event
}

func newNextEvent(ctx ModuleContext) *nextEvent {
	n := &nextEvent{Box: widget.NewBox(widget.Row, 0, 0), ctx: ctx, opener: eventOpener{ctx: ctx}}
	n.AddClass("next-event")
	n.SetPadding(render.Insets{Left: barview.ModuleSpacing(ctx.Config)})
	n.SetVisible(false)
	return n
}

// show shows e, nothing for the zero event. A vertical bar has no room for one.
func (n *nextEvent) show(e agenda.Event) {
	if e == n.shown {
		return
	}
	n.shown = e
	n.Clear()
	there := e != (agenda.Event{}) && !n.ctx.Config.Bar.Location.IsVertical()
	n.SetVisible(there)
	if !there {
		return
	}
	icon, does := agenda.EventIcon, shelllocale.T("calendar-event-open")
	do := func() { n.opener.show(e) }
	if commands := agenda.Commands(e.Call); len(commands) > 0 {
		icon, does = commands[0].Icon, commands[0].Label
		do = func() { n.opener.run(commands[0]) }
	}
	clock, names := shellClock(n.ctx.Config), shelllocale.ClockNames()
	b := barview.NewButton(n.ctx.Config, n.ctx.Font, barview.Icon(config.IconConfig{Show: true, Name: icon}), clockText(e.Start, clock, names)+" "+e.Summary)
	look := barview.ModuleButton(config.ModuleClock, n.ctx.Config)
	look.IconShow, look.Label, look.LabelMaxLength = true, config.LabelAlways, longEvent
	b.Configure(does, look)
	b.SetDescription(e.Summary + ", " + eventTimeText(e, clock, names))
	b.OnClick = do
	n.Append(b, false)
}
