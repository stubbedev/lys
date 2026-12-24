package bar

import (
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/jinja"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/lib/wallclock"
	timeclock "github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/service/idle"
	"github.com/stubbedev/lys/shell/service/idleinhibit"
	"github.com/stubbedev/lys/shell/service/idleinhibitipc"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	idleRemaining = "remaining"
	noEnd         = "∞"
)

// idleInhibitLabel renders format over the On/Off state, the time status
// has left at now (H:MM:SS or M:SS, "∞" without an end, "-" when off), and
// the minutes of its duration ("∞" without an end).
func idleInhibitLabel(format string, status idleinhibitipc.Status, now time.Time) string {
	return jinja.RenderOr(format, idleInhibitVars(status, now))
}

func idleInhibitVars(status idleinhibitipc.Status, now time.Time) map[string]any {
	state, remaining := shelllocale.T("bar-idle-inhibit-off"), "-"
	if status.Active {
		state, remaining = shelllocale.T("bar-idle-inhibit-on"), noEnd
		if !status.Indefinite() {
			remaining = timeclock.FormatDuration(status.Remaining(now))
		}
	}
	total := noEnd
	if !status.Duration.Indefinite() {
		total = strconv.FormatUint(uint64(status.Duration.Minutes()), 10)
	}
	return map[string]any{"state": state, idleRemaining: remaining, "duration": total}
}

// idleInhibitModule is the module: the shared inhibit state rendered
// into the bar. The Wayland inhibitor itself is the bar's idleHolder,
// so idle is held with or without this module in the layout.
type idleInhibitModule struct {
	ctx   ModuleContext
	state *idleinhibit.State
	btn   *barButton
	icon  *widget.Icon
	// disarm stops the timer of the next second; nil while none is armed.
	disarm func() bool
}

func newIdleInhibit(ctx ModuleContext) (Module, error) {
	state := ctx.IdleInhibit
	if state == nil {
		state = idleinhibit.NewState(ctx.Clock, ctx.Config.IdleInhibit.StartupDuration.Duration())
	}
	m := &idleInhibitModule{ctx: ctx, state: state}
	m.icon = barview.Icon(ctx.Config.IdleInhibit.Icon())
	m.btn = newBarButton(ctx, m.icon, "")
	ctx.OnRetire(m.stopTick)
	m.render()
	changes, stop := state.Changes()
	follow(m.ctx, changes, stop, func(struct{}) { m.render() })
	if m.countsDown() {
		jumps, stopJumps := ctx.Clock.Changes()
		follow(m.ctx, jumps, stopJumps, func(struct{}) { m.render() })
	}
	if policy := ctx.Idle; policy != nil {
		changes, stop := policy.Changes()
		follow(m.ctx, changes, stop, func(struct{}) { m.render() })
	}
	return m, nil
}

// countsDown reports whether the label shows the time left, which is all
// that changes from second to second.
func (m *idleInhibitModule) countsDown() bool {
	return strings.Contains(m.ctx.Config.IdleInhibit.Format, idleRemaining)
}

// render applies the state to label and icon, and arms the next second of
// a label that counts down.
func (m *idleInhibitModule) render() {
	m.stopTick()
	cfg := m.ctx.Config.IdleInhibit
	status, now := m.state.Status(), m.ctx.Clock.Now()
	m.btn.SetLabel(idleInhibitLabel(cfg.Format, status, now))
	m.btn.SetDescription(idleTooltip(m.ctx.Idle, status))
	if m.icon != nil {
		barview.ShowIcon(m.icon, idleInhibitIcon(cfg, status.Active))
	}
	if left := status.Remaining(now); left > 0 && m.countsDown() {
		m.disarm = m.ctx.Clock.At(status.Ends.Add(time.Second-left), func() { m.ctx.Invoke(m.render) })
	}
}

func (m *idleInhibitModule) stopTick() {
	if m.disarm != nil {
		m.disarm()
		m.disarm = nil
	}
}

func (m *idleInhibitModule) Root() widget.Widget { return m.btn }

func (m *idleInhibitModule) button() *barButton { return m.btn }

// idleInhibitIcon is the icon of the inhibitor's state, put in it.
func idleInhibitIcon(cfg config.IdleInhibitConfig, active bool) config.IconChoice {
	if active {
		return cfg.Icons()[config.IdleInhibitActive].IconChoice
	}
	return cfg.Icons()[config.IdleInhibitInactive].IconChoice
}

// idleHolder keeps one Wayland idle inhibitor alive while the shared
// state inhibits (the user's toggle or an app's hold), bound to an open
// bar surface and moved to another when that bar closes. Loop goroutine
// only.
type idleHolder struct {
	state *idleinhibit.State
	// inhibit binds an inhibitor to a host (Application.InhibitIdle).
	inhibit func(app.Host) (func(), error)
	hosts   []app.Host
	host    app.Host
	release func()
}

// add offers an open bar surface.
func (h *idleHolder) add(host app.Host) {
	h.hosts = append(h.hosts, host)
	h.sync()
}

// remove withdraws a bar surface before it closes.
func (h *idleHolder) remove(host app.Host) {
	h.hosts = slices.DeleteFunc(h.hosts, func(o app.Host) bool { return o == host })
	if h.host == host {
		h.drop()
	}
	h.sync()
}

// sync matches the inhibitor to the state.
func (h *idleHolder) sync() {
	if !h.state.Inhibiting() {
		h.drop()
		return
	}
	if h.release != nil || len(h.hosts) == 0 {
		return
	}
	release, err := h.inhibit(h.hosts[0])
	if err != nil {
		log.Printf("idle-inhibit: cannot inhibit idle: %v", err)
		return
	}
	h.host, h.release = h.hosts[0], release
}

func (h *idleHolder) drop() {
	if h.release != nil {
		h.release()
	}
	h.host, h.release = nil, nil
}

func idleTooltip(policy *idle.Service, inhibited idleinhibitipc.Status) string {
	if policy == nil {
		return shelllocale.T("bar-idle-policy-off")
	}
	status := policy.Status()
	if !status.Enabled {
		return shelllocale.T("bar-idle-policy-off")
	}
	if holders := idleHolders(inhibited); len(holders) > 0 {
		return shelllocale.T("bar-idle-held-by", i18n.Str("holders", strings.Join(holders, ", ")))
	}
	next, ok := status.Next()
	if !ok {
		return shelllocale.T("bar-idle-all-reached")
	}
	return shelllocale.T("bar-idle-next", i18n.Str("stage", shelllocale.T("bar-idle-stage-"+next.Stage.String())), i18n.Str("after", wallclock.FormatDuration(next.After)))
}

func idleHolders(status idleinhibitipc.Status) []string {
	names := make([]string, 0, len(status.Holds)+1)
	if status.Active {
		names = append(names, shelllocale.T("bar-idle-held-by-you"))
	}
	for _, hold := range status.Holds {
		names = append(names, hold.App)
	}
	return names
}
