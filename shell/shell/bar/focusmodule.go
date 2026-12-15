package bar

import (
	"errors"
	"time"

	"github.com/stubbedev/lys/desktop/jinja"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/shell/service/focus"
)

// focusSessions are the Focus sessions as the focus module follows them
// (*focus.Service).
type focusSessions interface {
	Current() (focus.Session, bool)
	Changes() (ticks <-chan struct{}, stop func())
}

var errFocusNoService = errors.New("focus: requires the notification service")

// focusLabel renders format over sess at now: its profile, as it is
// titled, and the minutes it has left.
func focusLabel(format string, sess focus.Session, now time.Time) string {
	return jinja.RenderOr(format, barview.FocusVars(sess.Profile.Title(), sess.MinutesLeft(now)))
}

// focusModule is the Focus session running: the minutes it has left,
// hidden while none runs. It renders as a session starts or ends, as
// the clock jumps, and once the minute it shows runs out.
type focusModule struct {
	ctx      ModuleContext
	sessions focusSessions
	btn      *barButton
	chrome   moduleChrome
	// disarm stops the timer of the next minute; nil while none is armed.
	disarm func() bool
}

func newFocusModule(ctx ModuleContext) (Module, error) {
	if ctx.Focus == nil {
		return nil, errFocusNoService
	}
	return followFocus(ctx, ctx.Focus), nil
}

// followFocus is the module over sessions, following them until its
// generation retires.
func followFocus(ctx ModuleContext, sessions focusSessions) *focusModule {
	m := &focusModule{ctx: ctx, sessions: sessions}
	m.btn = newBarButton(ctx, barview.Icon(ctx.Config.Focus.Icon()), "")
	ctx.OnRetire(m.stopTick)
	m.render()
	changes, stop := sessions.Changes()
	follow(ctx, changes, stop, func(struct{}) { m.render() })
	jumps, stopJumps := ctx.Clock.Changes()
	follow(ctx, jumps, stopJumps, func(struct{}) { m.render() })
	return m
}

// render shows the session running and arms the next minute, or hides
// the module while none runs.
func (m *focusModule) render() {
	m.stopTick()
	sess, running := m.sessions.Current()
	if m.chrome != nil {
		m.chrome.SetVisible(running)
	}
	if !running {
		return
	}
	now := m.ctx.Clock.Now()
	m.btn.SetLabel(focusLabel(m.ctx.Config.Focus.Format, sess, now))
	m.btn.SetDescription(sess.Summary(now))
	m.disarm = m.ctx.Clock.At(sess.LeftChanges(now), func() { m.ctx.Invoke(m.render) })
}

func (m *focusModule) stopTick() {
	if m.disarm == nil {
		return
	}
	m.disarm()
	m.disarm = nil
}

func (m *focusModule) setChrome(c moduleChrome) {
	m.chrome = c
	m.render()
}

func (m *focusModule) Root() widget.Widget { return m.btn }

func (m *focusModule) button() *barButton { return m.btn }
