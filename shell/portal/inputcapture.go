package portal

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/eis"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/portalrequest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/ui/app"
)

// InputCaptureIface hands an app the local keyboard and pointer once
// the pointer pushes through one of its barriers on a screen edge, for
// software KVMs; lys-wm's capture IPC does the capturing.
const InputCaptureIface = "org.freedesktop.impl.portal.InputCapture"

const (
	captureKeyboard     = deviceKeyboard
	capturePointer      = devicePointer
	captureCapabilities = captureKeyboard | capturePointer
	captureKeymapBound  = 5 * time.Second
)

type zoneSet struct {
	id    uint32
	zones []outputGeometry
}

type captureSession struct {
	s           *session
	caps        uint32
	link        *wmclient.Capture
	keymap      string
	keymapReady chan struct{}
	recv        *eis.Receiver
	active      bool
	activation  uint32
}

type inputCapture struct {
	sessionRequests
	dial         func() (*wmclient.Capture, error)
	outputs      func() ([]outputGeometry, error)
	watchOutputs func() (ticks <-chan struct{}, stop func(), err error)

	mu        sync.Mutex
	set       zoneSet
	live      map[dbus.ObjectPath]*captureSession
	stopWatch func()
}

func newInputCapture(sr sessionRequests, dial func() (*wmclient.Capture, error), outputs func() ([]outputGeometry, error), watchOutputs func() (<-chan struct{}, func(), error)) *inputCapture {
	return &inputCapture{sessionRequests: sr, dial: dial, outputs: outputs, watchOutputs: watchOutputs, live: map[dbus.ObjectPath]*captureSession{}}
}

func (w *waylandLoop) syncedOutputs() ([]outputGeometry, error) {
	err := w.do(func(*app.Application) error {
		w.mu.Lock()
		sess := w.sess
		w.mu.Unlock()
		rt, ok := sess.(interface{ Roundtrip() error })
		if !ok {
			return fmt.Errorf("inputcapture: the wayland session %T cannot roundtrip", sess)
		}
		return rt.Roundtrip()
	})
	if err != nil {
		return nil, fmt.Errorf("inputcapture: sync with the compositor: %w", err)
	}
	return w.outputs()
}

func (ic *inputCapture) iface() dbusx.Interface {
	return dbusx.Interface{
		Name:    InputCaptureIface,
		Methods: inputCaptureObject{ic},
		Properties: dbusx.Getters{
			"SupportedCapabilities": func() any { return captureCapabilities },
			"version":               func() any { return uint32(2) },
		},
		Signals: []dbusx.SignalDecl{captureActivated, captureDeactivated, captureDisabled, captureZonesChanged},
	}
}

func (ic *inputCapture) refreshZones() (zoneSet, error) {
	outs, err := ic.outputs()
	if err != nil {
		return zoneSet{}, err
	}
	slices.SortFunc(outs, func(a, b outputGeometry) int {
		return cmp.Or(cmp.Compare(a.x, b.x), cmp.Compare(a.y, b.y), cmp.Compare(a.name, b.name))
	})
	ic.mu.Lock()
	old := ic.set
	if old.id != 0 && slices.Equal(outs, old.zones) {
		ic.mu.Unlock()
		return old, nil
	}
	ic.set = zoneSet{id: old.id + 1, zones: outs}
	set := ic.set
	var started []*session
	for _, cs := range ic.live {
		if cs.link != nil {
			started = append(started, cs.s)
		}
	}
	ic.mu.Unlock()
	if old.id == 0 {
		return set, nil
	}
	for _, s := range started {
		ic.emit(s, captureZonesChanged, Vardict{"zone_set": dbus.MakeVariant(old.id)})
	}
	return set, nil
}

func (ic *inputCapture) emit(s *session, signal dbusx.Signal[sessionOptions], options Vardict) {
	announce(ic.conn, ObjectPath, signal, sessionOptions{Session: s.path, Options: options})
}

func (ic *inputCapture) add(s *session) error {
	ic.mu.Lock()
	defer ic.mu.Unlock()
	if len(ic.live) == 0 {
		ticks, stop, err := ic.watchOutputs()
		if err != nil {
			return fmt.Errorf("follow lys-wm's outputs: %w", err)
		}
		ic.stopWatch = stop
		go func() {
			for range ticks {
				if _, err := ic.refreshZones(); err != nil {
					warnf("inputcapture: read the zones after an output change: %v", err)
				}
			}
		}()
	}
	ic.live[s.path] = &captureSession{s: s, keymapReady: make(chan struct{})}
	return nil
}

func (ic *inputCapture) drop(s *session) {
	ic.mu.Lock()
	cs := ic.live[s.path]
	delete(ic.live, s.path)
	var stop func()
	if len(ic.live) == 0 {
		stop, ic.stopWatch = ic.stopWatch, nil
	}
	ic.mu.Unlock()
	if stop != nil {
		stop()
	}
	if cs == nil {
		return
	}
	if cs.link != nil {
		closeCapture(cs.link)
	}
	if cs.recv != nil {
		if err := cs.recv.Close(); err != nil {
			warnf("inputcapture: close the EIS receiver of %s: %v", s.path, err)
		}
	}
}

func (ic *inputCapture) lookup(path dbus.ObjectPath, appID string) (*captureSession, error) {
	if _, err := ic.sessions.lookup(path, appID, kindInputCapture); err != nil {
		return nil, err
	}
	ic.mu.Lock()
	defer ic.mu.Unlock()
	cs, ok := ic.live[path]
	if !ok {
		return nil, fmt.Errorf("input-capture session %s has ended", path)
	}
	return cs, nil
}

func (ic *inputCapture) started(path dbus.ObjectPath, appID string) (*captureSession, *wmclient.Capture, error) {
	cs, err := ic.lookup(path, appID)
	if err != nil {
		return nil, nil, err
	}
	ic.mu.Lock()
	defer ic.mu.Unlock()
	if cs.link == nil {
		return nil, nil, fmt.Errorf("input-capture session %s is not started", path)
	}
	return cs, cs.link, nil
}

func closeCapture(link *wmclient.Capture) {
	if err := link.Close(); err != nil {
		warnf("inputcapture: end the capture on lys-wm: %v", err)
	}
}

func (ic *inputCapture) pump(cs *captureSession, link *wmclient.Capture) {
	for e := range link.Events() {
		ic.handle(cs, e)
	}
	if !cs.s.closed() {
		warnf("inputcapture: session %s ends with its capture: %v", cs.s.path, link.Err())
		ic.sessions.close(cs.s)
	}
}

func capturePosition(p wmipc.CapturePoint) dbus.Variant {
	return dbus.MakeVariant(struct{ X, Y float64 }{p.X, p.Y})
}

func (ic *inputCapture) handle(cs *captureSession, e wmipc.CaptureEvent) {
	ic.mu.Lock()
	recv, caps := cs.recv, cs.caps
	ic.mu.Unlock()
	var err error
	switch e := e.(type) {
	case wmipc.CaptureKeymapEvent:
		ic.mu.Lock()
		first := cs.keymap == ""
		cs.keymap, recv = e.Keymap, cs.recv
		ic.mu.Unlock()
		if first {
			close(cs.keymapReady)
		}
		if recv != nil {
			err = recv.SetKeymap(e.Keymap)
		}
	case wmipc.CaptureActivatedEvent:
		ic.mu.Lock()
		cs.active, cs.activation = true, e.Activation
		ic.mu.Unlock()
		if recv != nil {
			err = recv.Start(e.Activation)
		}
		ic.emit(cs.s, captureActivated, Vardict{
			"activation_id": dbus.MakeVariant(e.Activation), "cursor_position": capturePosition(e.At), "barrier_id": dbus.MakeVariant(uint32(e.Barrier)),
		})
	case wmipc.CaptureDeactivatedEvent:
		err = ic.stopEmulating(cs)
		ic.emit(cs.s, captureDeactivated, Vardict{"activation_id": dbus.MakeVariant(e.Activation), "cursor_position": capturePosition(e.At)})
	case wmipc.CaptureDisabledEvent:
		ic.emit(cs.s, captureDisabled, Vardict{})
	default:
		err = forwardCaptured(recv, caps, e)
	}
	if err != nil {
		warnf("inputcapture: %s on %s: %v", wmipc.KindOf(e), cs.s.path, err)
	}
}

func (ic *inputCapture) stopEmulating(cs *captureSession) error {
	ic.mu.Lock()
	active, recv := cs.active, cs.recv
	cs.active = false
	ic.mu.Unlock()
	if !active || recv == nil {
		return nil
	}
	return recv.Stop()
}

func forwardCaptured(recv *eis.Receiver, caps uint32, e wmipc.CaptureEvent) error {
	if recv == nil {
		return nil
	}
	pointer, keyboard := caps&capturePointer != 0, caps&captureKeyboard != 0
	switch e := e.(type) {
	case wmipc.CaptureKeyEvent:
		if keyboard {
			return recv.Key(e.Key, e.Pressed)
		}
		return nil
	case wmipc.CaptureModifiersEvent:
		if keyboard {
			return recv.Modifiers(e.Depressed, e.Latched, e.Locked, e.Group)
		}
		return nil
	}
	if !pointer {
		return nil
	}
	switch e := e.(type) {
	case wmipc.CaptureMotionEvent:
		return recv.Motion(e.DX, e.DY)
	case wmipc.CaptureButtonEvent:
		return recv.Button(e.Button, e.Pressed)
	case wmipc.CaptureScrollEvent:
		return recv.Scroll(e.DX, e.DY)
	case wmipc.CaptureScrollDiscreteEvent:
		return recv.ScrollDiscrete(e.DX, e.DY)
	case wmipc.CaptureScrollStopEvent:
		return recv.ScrollStop(e.X, e.Y)
	case wmipc.CaptureFrameEvent:
		return recv.PointerFrame()
	}
	return nil
}

type inputCaptureObject struct{ ic *inputCapture }

// CreateSession2 opens a session, not yet started.
func (o inputCaptureObject) CreateSession2(session dbus.ObjectPath, appID string, _ Vardict) (Vardict, *dbus.Error) {
	s, err := o.ic.sessions.create(session, kindInputCapture, appID)
	if err != nil {
		return nil, dbusx.Failed(fmt.Sprintf("inputcapture: %v", err))
	}
	if err := o.ic.add(s); err != nil {
		o.ic.sessions.close(s)
		return nil, dbusx.Failed(fmt.Sprintf("inputcapture: %v", err))
	}
	s.onClose(func() { o.ic.drop(s) })
	return Vardict{}, nil
}

// Start asks the user to let the app capture the capabilities it names,
// then opens the capture on lys-wm and replies the capabilities granted.
func (o inputCaptureObject) Start(handle, session dbus.ObjectPath, appID, parent string, options Vardict) (uint32, Vardict, *dbus.Error) {
	ic := o.ic
	cs, err := ic.lookup(session, appID)
	if err != nil {
		warnf("inputcapture: Start: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	requested, ok := optU32(options, "capabilities")
	granted := requested & captureCapabilities
	if !ok || granted == 0 {
		warnf("inputcapture: Start: capabilities %#x, of %#x offered", requested, captureCapabilities)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	ic.mu.Lock()
	already := cs.link != nil
	ic.mu.Unlock()
	if already {
		warnf("inputcapture: Start: session %s is started already", session)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	dialogs := portaldialogs.NewClient(ic.conn)
	c, ok := ic.beginOnSession(handle, cs.s, parent, dialogs.Dismiss)
	if !ok {
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	defer c.end()
	allowed, _, err := dialogs.Access(c.onShell(), c.caller, portaldialogs.AccessRequest{
		Title:      shelllocale.T("portal-capture-title"),
		Body:       shelllocale.T("portal-capture-body", i18n.Str("devices", phraseList(devicesNames(granted)))),
		GrantLabel: shelllocale.T("portal-allow"), DenyLabel: shelllocale.T("portal-deny"), Icon: remoteDesktopIcon,
	})
	if code := c.response("inputcapture", allowed, err); code != portalrequest.ResponseSuccess {
		return portalrequest.ResponseCancelled, Vardict{}, nil
	}
	link, err := ic.dial()
	if err != nil {
		warnf("inputcapture: open the capture on lys-wm: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	ic.mu.Lock()
	if cs.s.closed() || cs.link != nil {
		ic.mu.Unlock()
		closeCapture(link)
		return portalrequest.ResponseCancelled, Vardict{}, nil
	}
	cs.link, cs.caps = link, granted
	ic.mu.Unlock()
	go ic.pump(cs, link)
	return portalrequest.ResponseSuccess, Vardict{"capabilities": dbus.MakeVariant(granted)}, nil
}

type zoneWire struct {
	Width, Height uint32
	X, Y          int32
}

// GetZones replies the outputs' logical rectangles and the zone set
// they form.
func (o inputCaptureObject) GetZones(_, session dbus.ObjectPath, appID string, _ Vardict) (uint32, Vardict, *dbus.Error) {
	if _, err := o.ic.lookup(session, appID); err != nil {
		warnf("inputcapture: GetZones: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	set, err := o.ic.refreshZones()
	if err != nil {
		warnf("inputcapture: GetZones: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	zones := make([]zoneWire, 0, len(set.zones))
	for _, z := range set.zones {
		zones = append(zones, zoneWire{Width: uint32(max(z.width, 0)), Height: uint32(max(z.height, 0)), X: z.x, Y: z.y})
	}
	return portalrequest.ResponseSuccess, Vardict{"zones": dbus.MakeVariant(zones), "zone_set": dbus.MakeVariant(set.id)}, nil
}

func zoneRect(z outputGeometry) image.Rectangle {
	return image.Rect(int(z.x), int(z.y), int(z.x)+int(z.width), int(z.y)+int(z.height))
}

func onZoneEdge(b wmipc.Barrier, zones []outputGeometry) bool {
	x1, x2 := min(b.X1, b.X2), max(b.X1, b.X2)
	y1, y2 := min(b.Y1, b.Y2), max(b.Y1, b.Y2)
	outside := func(strip image.Rectangle) bool {
		return !slices.ContainsFunc(zones, func(z outputGeometry) bool { return strip.Overlaps(zoneRect(z)) })
	}
	for _, z := range zones {
		r := zoneRect(z)
		vertical := x1 == x2 && y1 >= r.Min.Y && y2 < r.Max.Y
		horizontal := y1 == y2 && x1 >= r.Min.X && x2 < r.Max.X
		switch {
		case vertical && x1 == r.Min.X && outside(image.Rect(x1-1, y1, x1, y2+1)),
			vertical && x1 == r.Max.X && outside(image.Rect(x1, y1, x1+1, y2+1)),
			horizontal && y1 == r.Min.Y && outside(image.Rect(x1, y1-1, x2+1, y1)),
			horizontal && y1 == r.Max.Y && outside(image.Rect(x1, y1, x2+1, y1+1)):
			return true
		}
	}
	return false
}

func parseBarrier(d Vardict) (wmipc.Barrier, uint32, bool) {
	id, ok := optU32(d, "barrier_id")
	if !ok || id == 0 {
		return wmipc.Barrier{}, id, false
	}
	pos, ok := d["position"].Value().([]any)
	if !ok || len(pos) != 4 {
		return wmipc.Barrier{}, id, false
	}
	var c [4]int
	for i, v := range pos {
		n, ok := v.(int32)
		if !ok {
			return wmipc.Barrier{}, id, false
		}
		c[i] = int(n)
	}
	return wmipc.Barrier{ID: wmipc.BarrierID(id), X1: c[0], Y1: c[1], X2: c[2], Y2: c[3]}, id, true
}

// SetPointerBarriers replaces the session's barriers with those of
// barriers on an outside edge of the current zone set, and replies the
// others as failed; a stale zone set is refused.
func (o inputCaptureObject) SetPointerBarriers(_, session dbus.ObjectPath, appID string, _ Vardict, barriers []Vardict, zoneSetID uint32) (uint32, Vardict, *dbus.Error) {
	_, link, err := o.ic.started(session, appID)
	if err != nil {
		warnf("inputcapture: SetPointerBarriers: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	set, err := o.ic.refreshZones()
	if err != nil {
		warnf("inputcapture: SetPointerBarriers: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	if zoneSetID != set.id {
		warnf("inputcapture: SetPointerBarriers: zone set %d is stale, the zones are set %d", zoneSetID, set.id)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	failed := []uint32{}
	var valid []wmipc.Barrier
	for _, d := range barriers {
		b, id, ok := parseBarrier(d)
		if !ok || !onZoneEdge(b, set.zones) || slices.ContainsFunc(valid, func(v wmipc.Barrier) bool { return v.ID == wmipc.BarrierID(id) }) {
			failed = append(failed, id)
			continue
		}
		valid = append(valid, b)
	}
	if err := link.SetBarriers(context.Background(), valid); err != nil {
		warnf("inputcapture: SetPointerBarriers: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	return portalrequest.ResponseSuccess, Vardict{"failed_barriers": dbus.MakeVariant(failed)}, nil
}

// Enable arms the session's barriers; the app connects to EIS first.
func (o inputCaptureObject) Enable(session dbus.ObjectPath, appID string, _ Vardict) (uint32, Vardict, *dbus.Error) {
	cs, link, err := o.ic.started(session, appID)
	if err == nil {
		o.ic.mu.Lock()
		if cs.recv == nil {
			err = fmt.Errorf("input-capture session %s enabled before ConnectToEIS", session)
		}
		o.ic.mu.Unlock()
	}
	if err == nil {
		err = link.Enable(context.Background())
	}
	if err != nil {
		warnf("inputcapture: Enable: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	return portalrequest.ResponseSuccess, Vardict{}, nil
}

// Disable disarms the session's barriers and ends its capture without
// a signal.
func (o inputCaptureObject) Disable(session dbus.ObjectPath, appID string, _ Vardict) (uint32, Vardict, *dbus.Error) {
	cs, link, err := o.ic.started(session, appID)
	if err == nil {
		err = errors.Join(link.Disable(context.Background()), o.ic.stopEmulating(cs))
	}
	if err != nil {
		warnf("inputcapture: Disable: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	return portalrequest.ResponseSuccess, Vardict{}, nil
}

func cursorPosition(options Vardict) (*wmipc.CapturePoint, bool) {
	v, ok := options["cursor_position"]
	if !ok {
		return nil, true
	}
	pos, ok := v.Value().([]any)
	if !ok || len(pos) != 2 {
		return nil, false
	}
	x, okX := pos[0].(float64)
	y, okY := pos[1].(float64)
	return &wmipc.CapturePoint{X: x, Y: y}, okX && okY
}

// Release ends the session's capture, warping the pointer to
// cursor_position; a release of an activation that already ended does
// nothing.
func (o inputCaptureObject) Release(session dbus.ObjectPath, appID string, options Vardict) (uint32, Vardict, *dbus.Error) {
	cs, link, err := o.ic.started(session, appID)
	if err != nil {
		warnf("inputcapture: Release: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	at, ok := cursorPosition(options)
	if !ok {
		warnf("inputcapture: Release: cursor_position %v is not (dd)", options["cursor_position"])
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	id, named := optU32(options, "activation_id")
	o.ic.mu.Lock()
	current := cs.active && (!named || id == cs.activation)
	o.ic.mu.Unlock()
	if !current {
		return portalrequest.ResponseSuccess, Vardict{}, nil
	}
	if err := link.Release(context.Background(), at); err != nil {
		warnf("inputcapture: Release: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	return portalrequest.ResponseSuccess, Vardict{}, nil
}

// ConnectToEIS hands the app the receiving end of the session's EIS
// connection, which carries the captured input; once per session.
func (o inputCaptureObject) ConnectToEIS(session dbus.ObjectPath, appID string, _ Vardict) (*os.File, *dbus.Error) {
	ic := o.ic
	cs, _, err := ic.started(session, appID)
	if err != nil {
		return nil, dbusx.Failed(err.Error())
	}
	select {
	case <-cs.keymapReady:
	case <-time.After(captureKeymapBound):
		return nil, dbusx.Failed(fmt.Sprintf("lys-wm sent no keymap within %v", captureKeymapBound))
	}
	ic.mu.Lock()
	defer ic.mu.Unlock()
	if cs.recv != nil {
		return nil, dbusx.Failed(fmt.Sprintf("input-capture session %s is connected to EIS already", session))
	}
	recv, client, err := eis.NewReceiver(shellName, cs.keymap)
	if err != nil {
		return nil, dbusx.Failed(err.Error())
	}
	cs.recv = recv
	return client, nil
}

func offeredInputCapture(sr sessionRequests, loop *waylandLoop, wm lysWM) *inputCapture {
	offered, err := wm.offersCapture()
	if err != nil {
		warnf("inputcapture: ask lys-wm whether it captures input: %v", err)
	}
	if !offered {
		return nil
	}
	return newInputCapture(sr, wm.capture, loop.syncedOutputs, wm.watchOutputs)
}
