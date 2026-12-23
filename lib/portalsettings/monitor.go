// Package portalsettings follows the desktop settings xdg-desktop-portal
// publishes (color scheme, accent color, contrast, icon theme, the
// interface font and its text scaling, and how the session sleeps) over
// the session bus. Listeners run on the monitor's own goroutine; the
// application bridges them onto its loop.
package portalsettings

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/appearance"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/logutil"
	"github.com/stubbedev/lys/lib/portalrequest"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// The portal: a well-known name, one object, one method, one signal
// (https://flatpak.github.io/xdg-desktop-portal/). The color-scheme
// value is a variant around uint32: 0 no preference, 1 prefer-dark,
// 2 prefer-light.
const (
	// Interface is the portal's interface of settings, of which only the
	// frontend's name and object are portalrequest's.
	Interface = "org.freedesktop.portal.Settings"

	readAll = Interface + ".ReadAll"

	// StandardNamespace is the namespace every toolkit reads.
	StandardNamespace = "org.freedesktop.appearance"
	ColorSchemeKey    = "color-scheme"
	AccentColorKey    = "accent-color"
	ContrastKey       = "contrast"
	ReducedMotionKey  = "reduced-motion"

	// GNOMEInterfaceNamespace is the namespace GTK reads its toolkit
	// settings from.
	GNOMEInterfaceNamespace = "org.gnome.desktop.interface"
	IconThemeKey            = "icon-theme"
	FontNameKey             = "font-name"
	TextScaleKey            = "text-scaling-factor"

	schemeDark  uint32 = 1
	schemeLight uint32 = 2

	// probeTimeout bounds the is-the-portal-here check against the bus
	// daemon (which answers fast or is broken); readTimeout bounds the
	// portal's ReadAll. godbus's default call timeout is 25s — far too
	// long for a startup probe against a missing portal. Both apply to
	// the startup read and to each reconnect refresh, so New and the
	// reconnect loop never hang on a stalled peer.
	probeTimeout = 3 * time.Second
	readTimeout  = 5 * time.Second

	defaultRetry = 250 * time.Millisecond
	maxRetry     = 8 * time.Second
)

// IdleNamespace and SuspendActionKey name the setting lys-shell
// publishes its idle.suspend-action as: a string, the logind name of the
// sleep (logind.PowerAction's String) the session sleeps through.
const (
	IdleNamespace    = "dev.stubbe.lys.idle"
	SuspendActionKey = "suspend-action"
)

// AppearanceNamespace and IconWeightKey name the setting lys-shell
// publishes its styling.icon-weight as: a string, the name of the
// render.StrokeWeight lys apps draw symbolic icons at.
const (
	AppearanceNamespace = "dev.stubbe.lys.appearance"
	IconWeightKey       = "icon-weight"
)

// dialSession is New's connection source: a private (non-shared) session
// bus connection from DBUS_SESSION_BUS_ADDRESS, authed and helloed. The
// monitor owns it and closes it, so Close really does drain godbus's
// reader/writer goroutines — the shared dbus.SessionBus singleton would
// keep them for the process lifetime.
func dialSession() (*dbus.Conn, error) {
	return dbus.ConnectSessionBus()
}

// Monitor tracks the desktop's appearance preferences: the
// dark/light color scheme, the icon-theme name (#64), the accent
// color (#88), and the high-contrast preference (#88) - all portal
// settings, all with the same contract. Create one with New (session
// bus) or NewOn (an existing connection), call OnChange, and Close it
// when the application exits. All methods are safe from any
// goroutine; see the package comment for the threading and failure
// contracts.
type Monitor struct {
	// dial produces the (owned) connections for the initial read and
	// every reconnect. nil means the monitor is inert: no bus was
	// reachable at startup, so there is nothing to follow and nothing
	// to retry — Unknown, no events, no goroutines.
	dial func() (*dbus.Conn, error)
	// retry is the first reconnect backoff; it doubles up to maxRetry.
	retry time.Duration

	done chan struct{}

	mu       sync.Mutex
	closed   bool
	scheme   setting[appearance.ColorScheme]
	icons    setting[string]
	accent   setting[appearance.Accent]
	contrast setting[appearance.Contrast]
	motion   setting[appearance.Motion]
	font     setting[string]
	scale    setting[float64]
	sleep    setting[logind.PowerAction]
	weight   setting[render.StrokeWeight]
}

// New starts a monitor on the session bus. It performs the startup read
// synchronously (bounded by probeTimeout + readTimeout), so Appearance
// is valid as soon as New returns. Without a session bus the monitor is
// inert — Unknown, no events, no goroutines (see the package comment).
func New() *Monitor {
	return newMonitor(dialSession, defaultRetry)
}

// NewOn starts a monitor on a caller-provided connection — for apps
// that already hold one shared session bus connection. The monitor
// does NOT own conn: Close leaves it open, and when it dies the
// monitor fails silent (keeps the last known value; no re-dial, since
// only the owner knows how the connection was made). Otherwise the
// behavior matches New.
func NewOn(conn *dbus.Conn) *Monitor {
	return startOn(newState(nil, defaultRetry), conn)
}

// newState is a monitor that has read nothing yet, its settings named.
func newState(dial func() (*dbus.Conn, error), retry time.Duration) *Monitor {
	return &Monitor{
		dial:     dial,
		retry:    retry,
		done:     make(chan struct{}),
		scheme:   setting[appearance.ColorScheme]{namespace: StandardNamespace, key: ColorSchemeKey, decode: schemeValue, zero: appearance.Unknown},
		icons:    setting[string]{namespace: GNOMEInterfaceNamespace, key: IconThemeKey, decode: stringValue},
		accent:   setting[appearance.Accent]{namespace: StandardNamespace, key: AccentColorKey, decode: accentValue},
		contrast: setting[appearance.Contrast]{namespace: StandardNamespace, key: ContrastKey, decode: contrastValue, zero: appearance.ContrastUnknown},
		motion:   setting[appearance.Motion]{namespace: StandardNamespace, key: ReducedMotionKey, decode: motionValue, zero: appearance.MotionUnknown},
		font:     setting[string]{namespace: GNOMEInterfaceNamespace, key: FontNameKey, decode: stringValue},
		scale:    setting[float64]{namespace: GNOMEInterfaceNamespace, key: TextScaleKey, decode: scaleValue},
		sleep:    setting[logind.PowerAction]{namespace: IdleNamespace, key: SuspendActionKey, decode: sleepValue},
		weight:   setting[render.StrokeWeight]{namespace: AppearanceNamespace, key: IconWeightKey, decode: weightValue, zero: render.StrokeRegular},
	}
}

// settings is every setting the monitor tracks.
func (m *Monitor) settings() [9]tracked {
	return [...]tracked{&m.scheme, &m.icons, &m.accent, &m.contrast, &m.motion, &m.font, &m.scale, &m.sleep, &m.weight}
}

// ownsConn reports a monitor that dialed its connections, and so closes
// and redials them.
func (m *Monitor) ownsConn() bool { return m.dial != nil }

// newMonitor dials, performs the startup read, and starts the loop.
// The retry seam keeps the reconnect tests fast without reachable
// globals; New passes defaultRetry.
func newMonitor(dial func() (*dbus.Conn, error), retry time.Duration) *Monitor {
	m := newState(dial, retry)
	if dial == nil {
		return m
	}
	conn, err := dial()
	if err != nil {
		// No session bus: no portal desktop. Fail silent — Unknown
		// forever, no goroutines, nothing to leak (documented) — and
		// say so at Debug for programs that installed a logger with
		// logutil.Set.
		logutil.L().Debug("appearance: no session bus; preference monitoring disabled", slog.Any("err", err))
		return m
	}
	return startOn(m, conn)
}

// startOn subscribes first, then reads: the match rule must be live
// before New returns, so a change emitted right after construction is
// queued, not lost. The startup read is the baseline, never an event:
// listeners register after New and must not see history. The reconnect
// refresh passes true instead, so a preference flipped while
// disconnected is still delivered.
func startOn(m *Monitor, conn *dbus.Conn) *Monitor {
	sub := m.subscribe(conn)
	if sub == nil {
		// The connection was already dying: fail silent like no bus.
		if m.ownsConn() {
			_ = conn.Close()
		}
		return m
	}
	m.read(conn, (*Monitor).baseline)
	go m.run(conn, sub)
	return m
}

// read reads every tracked setting from conn in one ReadAll and hands
// the values to store: baseline for the startup read, which never fires,
// refresh for a later one, an event. With no portal on the bus there is
// nothing to read and nothing is known to have changed: the values stay,
// and the portal's arrival refreshes them.
func (m *Monitor) read(conn *dbus.Conn, store func(*Monitor, portalValues)) {
	if !portalOwned(conn) {
		return
	}
	values, ok := readAllSettings(conn)
	if !ok {
		return
	}
	store(m, values)
}

// baseline stores every setting's value among values without an event.
func (m *Monitor) baseline(values portalValues) {
	for _, s := range m.settings() {
		s.baseline(m, values)
	}
}

// refresh moves every setting to its value among values, an event for
// each that moved.
func (m *Monitor) refresh(values portalValues) {
	for _, s := range m.settings() {
		s.refresh(m, values)
	}
}

// ColorScheme returns the current color-scheme preference, Unknown when
// the monitor never connected. Safe from any goroutine.
func (m *Monitor) ColorScheme() appearance.ColorScheme {
	return m.scheme.get(m)
}

// OnColorSchemeChange registers fn for every color-scheme change, on
// the monitor's goroutine; the returned function unregisters it. The
// startup read is the baseline and never fires.
func (m *Monitor) OnColorSchemeChange(fn func(appearance.ColorScheme)) (off func()) {
	return m.scheme.on(m, fn)
}

// Close stops the monitor: the loop goroutine exits, the subscription
// and its match rules are removed, and a monitor-owned connection is
// closed (NewOn callers keep theirs, as it was). Idempotent, safe from
// any goroutine. A callback already
// running finishes first; Close does not wait for it. Appearance stays
// readable with the last known value.
func (m *Monitor) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	m.closed = true
	close(m.done)
}

// run is the monitor goroutine: listen on one connection until it or
// the monitor dies, then — only for connections this monitor dialed —
// reconnect, resubscribe, and refresh.
func (m *Monitor) run(conn *dbus.Conn, sub *subscription) {
	for {
		if m.listen(conn, sub) {
			return
		}
		// The connection died under us (bus or portal restart). An
		// injected connection cannot be replaced: fail silent, keep the
		// last known value (documented in NewOn).
		if !m.ownsConn() {
			logutil.L().Debug("appearance: session bus connection lost; monitoring stops, keeping last known preference")
			return
		}
		logutil.L().Debug("appearance: session bus connection lost; reconnecting")
		conn = m.redial()
		if conn == nil {
			return
		}
		sub = m.subscribe(conn)
		if sub == nil {
			_ = conn.Close()
			return
		}
		// A reconnect is a fresh read of a possibly-changed world: the
		// refresh is an event (unlike the startup read), but only when
		// a value actually moved (update dedups). The subscription above
		// is live first, so a portal arriving after this read is heard.
		m.read(conn, (*Monitor).refresh)
	}
}

// subscription is the monitor's watch on one connection, and what the
// watch has the monitor's goroutine do, in the order the signals came.
type subscription struct {
	watch  *dbusx.Watch
	events chan func()
	cancel context.CancelFunc
}

// end stops the watch, which removes its match rules from a connection
// that is still open, leaving one shared with others as it was.
func (s *subscription) end() {
	s.cancel()
	if err := s.watch.Stop(); err != nil && !errors.Is(err, dbusx.ErrDisconnected) {
		logutil.L().Debug("appearance: stop watching the portal", slog.Any("err", err))
	}
}

// routes are the signals a monitor follows on conn: the portal's
// SettingChanged and the bus's word that the portal's name has an
// owner. Each hands post what the monitor's goroutine then does.
func (m *Monitor) routes(conn *dbus.Conn, post func(func()) error) []dbusx.Route {
	return []dbusx.Route{
		dbusx.On(settingChanged, portalrequest.Path, func(c settingChange, _ dbus.Sequence) error {
			return post(func() { m.changed(c) })
		}),
		dbusx.OnOwnerChange(portalrequest.Name, func(_, owner string, _ dbus.Sequence) error {
			if owner == "" {
				return nil
			}
			return post(func() { m.read(conn, (*Monitor).refresh) })
		}),
	}
}

// subscribe watches the portal's signals on conn — before any read, so
// nothing between construction and the loop start can be missed. Only
// the owner of the portal's name is heard, across its restarts, and
// the descriptors of every signal the connection is sent are closed.
// nil means the connection refused the watch (already dying); the
// caller treats it as a dead connection.
func (m *Monitor) subscribe(conn *dbus.Conn) *subscription {
	ctx, cancel := context.WithCancel(context.Background())
	// Unbuffered: a signal waits in the watch until the monitor's
	// goroutine is done with the one before, so listeners run in the
	// order the portal signalled, and never two at once.
	events := make(chan func())
	post := func(run func()) error {
		select {
		case events <- run:
		case <-ctx.Done():
		}
		return nil
	}
	undecoded := func(err error) {
		logutil.L().Debug("appearance: a portal signal was not read", slog.Any("err", err))
	}
	watch, err := dbusx.WatchSignals(ctx, conn, dbusx.FromOwner(portalrequest.Name), undecoded, m.routes(conn, post)...)
	if err != nil {
		cancel()
		return nil
	}
	return &subscription{watch: watch, events: events, cancel: cancel}
}

// listen runs what the watch hands over until the connection dies
// (returns false) or Close fires (returns true). The deferred cleanup
// runs whichever way it ends: the connection is closed if this monitor
// owns it, and the watch ended.
func (m *Monitor) listen(conn *dbus.Conn, sub *subscription) (stopped bool) {
	defer func() {
		if m.ownsConn() {
			_ = conn.Close()
		}
		sub.end()
	}()
	for {
		select {
		case run := <-sub.events:
			run()
		case <-sub.watch.Done():
			return false
		case <-m.done:
			return true
		}
	}
}

// changed moves whichever tracked setting a SettingChanged names;
// every other setting is not ours.
func (m *Monitor) changed(c settingChange) {
	for _, s := range m.settings() {
		s.apply(m, c)
	}
}

// redial reconnects with exponential backoff (retry doubling to
// maxRetry) until a dial succeeds or the monitor closes.
func (m *Monitor) redial() *dbus.Conn {
	delay := m.retry
	for {
		if m.isClosed() {
			return nil
		}
		if conn, err := m.dial(); err == nil {
			return conn
		}
		select {
		case <-m.done:
			return nil
		case <-time.After(delay):
		}
		if delay < maxRetry {
			delay *= 2
		}
	}
}

// IconTheme returns the current icon-theme name (the portal's
// org.gnome.desktop.interface icon-theme setting): empty means no
// portal, no setting, or a value that is not a string. Safe from any
// goroutine.
func (m *Monitor) IconTheme() string {
	return m.icons.get(m)
}

// OnIconThemeChange registers fn to run with the new icon-theme name
// whenever the desktop setting changes (#64); the returned function
// unregisters it. The same threading contract as OnChange: callbacks
// run serialized on the monitor's goroutine, never on a Wayland loop
// goroutine — bridge with Application.Invoke. The startup read is a
// baseline and never fires; an explicitly emptied setting is reported
// as "" (the consumer owns the fallback policy).
func (m *Monitor) OnIconThemeChange(fn func(string)) (off func()) {
	return m.icons.on(m, fn)
}

// Accent returns the desktop's accent-color preference: RGB in [0,1]
// with Known set, or the zero Accent when the desktop published none
// (no portal, no key, unreadable value). Safe from any goroutine.
func (m *Monitor) Accent() appearance.Accent {
	return m.accent.get(m)
}

// OnAccentChange registers fn for every accent-color change; the
// returned function unregisters it. The same threading contract as
// OnChange: callbacks run serialized on the monitor's goroutine -
// bridge with Application.Invoke.
func (m *Monitor) OnAccentChange(fn func(appearance.Accent)) (off func()) {
	return m.accent.on(m, fn)
}

// Contrast returns the desktop's contrast preference: ContrastHigh or
// ContrastUnknown (no portal, no preference, unreadable value). Safe
// from any goroutine.
func (m *Monitor) Contrast() appearance.Contrast {
	return m.contrast.get(m)
}

// OnContrastChange registers fn for every contrast change; the
// returned function unregisters it. Same threading contract as
// OnChange.
func (m *Monitor) OnContrastChange(fn func(appearance.Contrast)) (off func()) {
	return m.contrast.on(m, fn)
}

// Motion returns the desktop's reduced-motion preference: MotionReduced
// or MotionUnknown (no portal, no preference, unreadable value). Safe
// from any goroutine.
func (m *Monitor) Motion() appearance.Motion {
	return m.motion.get(m)
}

// OnMotionChange registers fn for every reduced-motion change; the
// returned function unregisters it. Same threading contract as
// OnChange.
func (m *Monitor) OnMotionChange(fn func(appearance.Motion)) (off func()) {
	return m.motion.on(m, fn)
}

// FontName returns the desktop's interface font description (the
// portal's org.gnome.desktop.interface font-name, "Adwaita Sans 11"):
// empty means no portal, no setting, or a value that is not a string.
// Safe from any goroutine.
func (m *Monitor) FontName() string {
	return m.font.get(m)
}

// OnFontNameChange registers fn for every font-name change; the
// returned function unregisters it. Same threading contract as
// OnChange.
func (m *Monitor) OnFontNameChange(fn func(string)) (off func()) {
	return m.font.on(m, fn)
}

// TextScale returns the desktop's text-scaling-factor (1 is
// unscaled), 0 when it published none or an unusable value. Safe from
// any goroutine.
func (m *Monitor) TextScale() float64 {
	return m.scale.get(m)
}

// OnTextScaleChange registers fn for every text-scaling-factor change;
// the returned function unregisters it. Same threading contract as
// OnChange.
func (m *Monitor) OnTextScaleChange(fn func(float64)) (off func()) {
	return m.scale.on(m, fn)
}

// SuspendAction returns the sleep the desktop published for the
// session, one of logind.SleepActions, or 0 when it published none (no
// portal, no key, a name that is no sleep). Safe from any goroutine.
func (m *Monitor) SuspendAction() logind.PowerAction {
	return m.sleep.get(m)
}

// OnSuspendActionChange registers fn for every change of the published
// sleep, 0 when it is withdrawn or unreadable; the returned function
// unregisters it. Same threading contract as OnChange.
func (m *Monitor) OnSuspendActionChange(fn func(logind.PowerAction)) (off func()) {
	return m.sleep.on(m, fn)
}

// IconWeight returns the stroke weight the desktop published for
// symbolic icons, regular when it published none (no portal, no key, a
// name that is no weight). Safe from any goroutine.
func (m *Monitor) IconWeight() render.StrokeWeight {
	return m.weight.get(m)
}

// OnIconWeightChange registers fn for every change of the published
// icon weight, regular when it is withdrawn or unreadable; the
// returned function unregisters it. Same threading contract as
// OnChange.
func (m *Monitor) OnIconWeightChange(fn func(render.StrokeWeight)) (off func()) {
	return m.weight.on(m, fn)
}

// isClosed reports whether Close has fired.
func (m *Monitor) isClosed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.closed
}

// schemeValue maps a portal value — a variant around uint32 — to an
// Appearance. Anything the spec does not define — 0 "no preference",
// out-of-range numbers, wrong types — maps to Unknown rather than
// guessing a polarity.
func schemeValue(v any) appearance.ColorScheme {
	if variant, ok := v.(dbus.Variant); ok {
		v = variant.Value()
	}
	switch u := v.(type) {
	case uint32:
		switch u {
		case schemeDark:
			return appearance.Dark
		case schemeLight:
			return appearance.Light
		}
	}
	return appearance.Unknown
}

// stringValue maps a portal value to its string — a variant around
// string, or anything else mapped to empty rather than guessing.
func stringValue(v any) string {
	if variant, ok := v.(dbus.Variant); ok {
		v = variant.Value()
	}
	s, _ := v.(string)
	return s
}

// call issues one method call with a client-side deadline: godbus's
// default reply timeout is 25s, and neither a startup read nor a
// reconnect refresh may hang that long on a stalled peer.
func call(obj dbus.BusObject, timeout time.Duration, method string, args ...any) ([]any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := obj.CallWithContext(ctx, method, 0, args...)
	return c.Body, c.Err
}
