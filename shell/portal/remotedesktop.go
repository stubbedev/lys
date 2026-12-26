package portal

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	"math/bits"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/eis"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/portalrequest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/vardict"
	"github.com/stubbedev/lys/lib/vinput"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
)

// RemoteDesktopIface lets a session drive the pointer, the keyboard and,
// where the compositor serves a virtual touchscreen, touch: after the
// user consents, the Notify* methods and an EIS connection are replayed
// onto virtual devices.
const RemoteDesktopIface = "org.freedesktop.impl.portal.RemoteDesktop"

// Device types. Touchscreen is offered only where the compositor
// serves lys_virtual_touch_v1; allDevices is every type a restore token
// may name.
const (
	deviceKeyboard    uint32 = 1
	devicePointer     uint32 = 2
	deviceTouchscreen uint32 = 4

	allDevices = deviceKeyboard | devicePointer | deviceTouchscreen
)

// inputSink is where a session's input goes (a vinput.Device; a fake
// in tests).
type inputSink interface {
	Motion(dx, dy float64) error
	MotionAbsolute(x, y, width, height uint32) error
	Button(code uint32, pressed bool) error
	Axis(src vinput.AxisSource, axis vinput.ScrollAxis, value float64) error
	AxisDiscrete(src vinput.AxisSource, axis vinput.ScrollAxis, value float64, steps int32) error
	AxisStop(src vinput.AxisSource, axis vinput.ScrollAxis) error
	Key(code uint32, pressed bool) error
	TouchDown(id, x, y, width, height uint32) error
	TouchMotion(id, x, y, width, height uint32) error
	TouchUp(id uint32) error
	TouchCancel() error
	Keymap() []byte
	Close()
}

// virtualSeat is where a session's input devices come from: dial
// creates them, the touchscreen when asked; touch is whether the
// compositor takes touch; getenv is the environment the seat's keymap
// resolves its includes in.
type virtualSeat struct {
	dial   func(touch bool) (inputSink, error)
	touch  func() bool
	getenv func(string) string
}

// compositorSeat is the compositor's virtual input, probed for touch
// once, on first ask.
func compositorSeat(getenv func(string) string) virtualSeat {
	return virtualSeat{dial: dialInput, touch: sync.OnceValue(touchOffered), getenv: getenv}
}

func dialInput(touch bool) (inputSink, error) {
	return vinput.Dial("", vinput.Options{Keyboard: true, Touch: touch})
}

// touchOffered probes the compositor for a virtual touchscreen; a failed
// probe offers none, with a warning naming why.
func touchOffered() bool {
	ok, err := vinput.TouchAvailable("")
	if err != nil {
		warnf("remotedesktop: cannot tell whether the compositor takes touch, so touch is not offered: %v", err)
	}
	return ok
}

// remoteInput is a started session's devices, the device types the
// user granted, its keysym table, read from the seat's keymap in getenv's
// environment, and the scroll left over from hi-res wheel steps.
type remoteInput struct {
	sink    inputSink
	granted uint32
	getenv  func(string) string
	once    sync.Once
	keysyms map[uint32]keysymKey

	scrollMu sync.Mutex
	// scrollRest is each axis' 120ths of a detent not yet a whole step.
	scrollRest [2]int32

	touchMu sync.Mutex
	// touches maps each touch point down, by where it came from, to
	// the virtual touchscreen's id for it, and touchIDs has the bit of
	// each id taken.
	touches  map[touchKey]uint32
	touchIDs uint64

	heldMu sync.Mutex
	// keys and buttons are the evdev codes down, by who pressed them.
	keys, buttons evdev.Holders[inputSource]

	eisMu sync.Mutex
	// senders are the app's EIS connections, which end with the devices.
	senders []*eis.Sender
	// connected counts the connections ever made, which numbers them.
	connected inputSource
	closed    bool
}

// inputSource is who sent a session's input: notifyCalls, or the number of
// an EIS connection.
type inputSource uint64

// notifyCalls is the source of the Notify* methods' input.
const notifyCalls inputSource = 0

// connect hands out an EIS connection that drives e's devices until they
// close, and releases what it holds when the client leaves before that;
// closed devices are an error.
func (e eisInput) connect(regions []eis.Region) (*os.File, error) {
	in := e.in
	in.eisMu.Lock()
	defer in.eisMu.Unlock()
	if in.closed {
		return nil, errors.New("connect to EIS: the session's devices are closed")
	}
	in.connected++
	e.from = in.connected
	sender, client, err := eis.Pair(e, shellName, regions)
	if err != nil {
		return nil, err
	}
	in.senders = append(slices.DeleteFunc(in.senders, disconnected), sender)
	go func() {
		<-sender.Done()
		if err := in.release(e.from); err != nil {
			e.lost(err)
		}
	}()
	return client, nil
}

func disconnected(s *eis.Sender) bool {
	select {
	case <-s.Done():
		return true
	default:
		return false
	}
}

// disconnect ends the EIS connections and refuses new ones.
func (in *remoteInput) disconnect() error {
	in.eisMu.Lock()
	defer in.eisMu.Unlock()
	in.closed = true
	var errs []error
	for _, s := range in.senders {
		errs = append(errs, s.Close())
	}
	in.senders = nil
	return errors.Join(errs...)
}

// key presses or releases an evdev key.
func (in *remoteInput) key(from inputSource, code uint32, pressed bool) error {
	in.heldMu.Lock()
	defer in.heldMu.Unlock()
	return press(&in.keys, in.sink.Key, from, code, pressed)
}

// button presses or releases an evdev button.
func (in *remoteInput) button(from inputSource, code uint32, pressed bool) error {
	in.heldMu.Lock()
	defer in.heldMu.Unlock()
	return press(&in.buttons, in.sink.Button, from, code, pressed)
}

// press sends code and keeps it in held for as long as it may be down: a
// press that failed may have arrived, and a release that failed may not.
func press(held *evdev.Holders[inputSource], send func(code uint32, pressed bool) error, from inputSource, code uint32, pressed bool) error {
	if pressed {
		held.Press(from, code)
	}
	if err := send(code, pressed); err != nil {
		return err
	}
	if !pressed {
		held.Release(code)
	}
	return nil
}

// release lets go of the keys, buttons and touch points that from alone
// holds down, the last one pressed first.
func (in *remoteInput) release(from inputSource) error {
	in.heldMu.Lock()
	defer in.heldMu.Unlock()
	return errors.Join(releaseHeld(&in.keys, in.sink.Key, from), releaseHeld(&in.buttons, in.sink.Button, from), in.touchRelease(from))
}

func releaseHeld(held *evdev.Holders[inputSource], send func(code uint32, pressed bool) error, from inputSource) error {
	for _, code := range held.HeldAlone(from) {
		if err := press(held, send, from, code, false); err != nil {
			return err
		}
	}
	held.Drop(from)
	return nil
}

// close ends the EIS connections, releases the keys, buttons and touch
// points down, the last one pressed first, and closes the devices: a
// compositor need not release what a virtual device held when it went away.
func (in *remoteInput) close() error {
	errs := []error{in.disconnect()}
	in.heldMu.Lock()
	defer in.heldMu.Unlock()
	for _, code := range in.keys.Codes() {
		errs = append(errs, in.sink.Key(code, false))
	}
	for _, code := range in.buttons.Codes() {
		errs = append(errs, in.sink.Button(code, false))
	}
	in.keys.Clear()
	in.buttons.Clear()
	errs = append(errs, in.touchCancel())
	in.sink.Close()
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("close the session's devices: %w", err)
	}
	return nil
}

// touchKey is a touch point as its source numbers it: a D-Bus slot or an
// EIS touch id, which may coincide.
type touchKey struct {
	from inputSource
	id   uint32
}

// maxTouches bounds the points down at once, below the virtual
// touchscreen's id range.
const maxTouches = 64

// touchDown puts a new point down at p; a point already down, or one
// past maxTouches, is dropped.
func (in *remoteInput) touchDown(k touchKey, p absolutePoint) error {
	in.touchMu.Lock()
	defer in.touchMu.Unlock()
	if _, down := in.touches[k]; down || len(in.touches) >= maxTouches {
		return nil
	}
	if in.touches == nil {
		in.touches = map[touchKey]uint32{}
	}
	id := intconv.Must[uint32](bits.TrailingZeros64(^in.touchIDs))
	in.touches[k] = id
	in.touchIDs |= 1 << id
	return in.sink.TouchDown(id, p.x, p.y, p.width, p.height)
}

func (in *remoteInput) touchMotion(k touchKey, p absolutePoint) error {
	in.touchMu.Lock()
	defer in.touchMu.Unlock()
	id, down := in.touches[k]
	if !down {
		return nil
	}
	return in.sink.TouchMotion(id, p.x, p.y, p.width, p.height)
}

func (in *remoteInput) touchUp(k touchKey) error {
	in.touchMu.Lock()
	defer in.touchMu.Unlock()
	return in.liftTouch(k)
}

// touchRelease lifts the points from put down, or cancels them when no
// other source has one down: a cancel takes every point with it.
func (in *remoteInput) touchRelease(from inputSource) error {
	in.touchMu.Lock()
	defer in.touchMu.Unlock()
	var own []touchKey
	for k := range in.touches {
		if k.from == from {
			own = append(own, k)
		}
	}
	if len(own) == len(in.touches) {
		return in.cancelTouches()
	}
	slices.SortFunc(own, func(a, b touchKey) int { return cmp.Compare(a.id, b.id) })
	for _, k := range own {
		if err := in.liftTouch(k); err != nil {
			return err
		}
	}
	return nil
}

func (in *remoteInput) liftTouch(k touchKey) error {
	id, down := in.touches[k]
	if !down {
		return nil
	}
	if err := in.sink.TouchUp(id); err != nil {
		return err
	}
	delete(in.touches, k)
	in.touchIDs &^= 1 << id
	return nil
}

// touchCancel cancels every point down, as wl_touch.cancel does.
func (in *remoteInput) touchCancel() error {
	in.touchMu.Lock()
	defer in.touchMu.Unlock()
	return in.cancelTouches()
}

func (in *remoteInput) cancelTouches() error {
	if len(in.touches) == 0 {
		return nil
	}
	clear(in.touches)
	in.touchIDs = 0
	return in.sink.TouchCancel()
}

// keysymKey is how a keysym is typed: its key, and whether shift and
// the level-3 key (AltGr) are held.
type keysymKey struct {
	code          uint32
	shift, level3 bool
	level3Code    uint32
}

// keysym types a keysym by its key in the seat's keymap, with shift
// and AltGr held as its level needs; one the keymap does not carry is
// dropped.
func (in *remoteInput) keysym(from inputSource, sym uint32, pressed bool) error {
	in.once.Do(func() { in.keysyms = keysymTable(in.sink.Keymap(), in.getenv) })
	k, ok := in.keysyms[sym]
	if !ok {
		return nil
	}
	codes := make([]uint32, 0, 3)
	if k.level3 {
		codes = append(codes, k.level3Code)
	}
	if k.shift {
		codes = append(codes, evdev.KeyLeftShift)
	}
	codes = append(codes, k.code)
	if !pressed {
		slices.Reverse(codes)
	}
	for _, code := range codes {
		if err := in.key(from, code, pressed); err != nil {
			return err
		}
	}
	return nil
}

// scrollDiscrete scrolls v120 120ths of a detent on axis: the smooth
// amount at once, and a wheel step each time the 120ths add up to one,
// so hi-res wheels below a detent are not dropped.
func (in *remoteInput) scrollDiscrete(axis vinput.ScrollAxis, v120 int32) error {
	if v120 == 0 {
		return nil
	}
	in.scrollMu.Lock()
	total := in.scrollRest[axis] + v120
	steps := total / evdev.WheelDetent
	in.scrollRest[axis] = total % evdev.WheelDetent
	in.scrollMu.Unlock()
	return in.sink.AxisDiscrete(vinput.SourceWheel, axis, float64(v120)*evdev.WheelAngle/evdev.WheelDetent, steps)
}

// keysymTable maps each keysym of the keymap's first group to the
// evdev key that types it, on the plainest level: unshifted, shifted,
// then with AltGr and with AltGr and shift. Level 3 is reached through
// the key carrying ISO_Level3_Shift, and only when the keymap puts
// that key in Mod5, the modifier the levels are computed with.
func keysymTable(keymap []byte, getenv func(string) string) map[uint32]keysymKey {
	table := map[uint32]keysymKey{}
	if len(keymap) == 0 {
		return table
	}
	km, err := xkb.NewContext(getenv, xkb.OSFiles{}).NewKeymapFromString(keymap)
	if err != nil {
		warnf("remotedesktop: the seat keymap does not parse: %v", err)
		return table
	}
	add := func(mods xkb.ModMask, k keysymKey) {
		state := km.NewState()
		state.UpdateMask(mods, 0, 0, 0, 0, 0)
		for kc := km.MinKeycode(); kc <= km.MaxKeycode(); kc++ {
			code, ok := kc.Evdev()
			if !ok {
				continue
			}
			for _, sym := range state.KeyGetSyms(kc) {
				if _, taken := table[uint32(sym)]; !taken && sym != 0 {
					k.code = code
					table[uint32(sym)] = k
				}
			}
		}
	}
	add(0, keysymKey{})
	add(xkb.ModShift, keysymKey{shift: true})
	level3, ok := table[uint32(xkb.KeyISOLevel3Shift)]
	if !ok || km.KeyModMap(xkb.FromEvdev(level3.code))&xkb.ModMod5 == 0 {
		return table
	}
	add(xkb.ModMod5, keysymKey{level3: true, level3Code: level3.code})
	add(xkb.ModMod5|xkb.ModShift, keysymKey{shift: true, level3: true, level3Code: level3.code})
	return table
}

// remoteState is a RemoteDesktop session's options and, once started,
// its devices; it lives on the session, guarded by its mu.
type remoteState struct {
	types, persistMode uint32
	restore            *restoreGrant
	input              *remoteInput
}

// started is whether Start created the session's devices.
func (r *remoteState) started() bool { return r.input != nil }

// remoteDesktop is the interface: its sessions' state lives on the
// session records.
type remoteDesktop struct {
	sessionRequests
	// cast shares the session's screens and knows its streams.
	cast *screenCast
	// seat is where the sessions' devices come from (compositorSeat; a
	// fake in tests).
	seat virtualSeat
}

func newRemoteDesktop(sr sessionRequests, cast *screenCast, seat virtualSeat) *remoteDesktop {
	return &remoteDesktop{sessionRequests: sr, cast: cast, seat: seat}
}

// offered is the device types AvailableDeviceTypes names.
func (r *remoteDesktop) offered() uint32 {
	if r.seat.touch() {
		return allDevices
	}
	return deviceKeyboard | devicePointer
}

func (r *remoteDesktop) iface() dbusx.Interface {
	return dbusx.Interface{
		Name:    RemoteDesktopIface,
		Methods: remoteDesktopObject{r},
		Ordered: inputMethods(),
		Properties: dbusx.Getters{
			"AvailableDeviceTypes": func() any { return r.offered() },
			"version":              func() any { return uint32(2) },
		},
	}
}

// inputMethods are the interface's Notify* methods: xdg-desktop-portal
// forwards input without waiting for each reply, so they run in
// arrival order, or a click could land before the motion that placed
// it.
func inputMethods() []string {
	var out []string
	for m := range reflect.TypeFor[remoteDesktopObject]().Methods() {
		if strings.HasPrefix(m.Name, "Notify") {
			out = append(out, m.Name)
		}
	}
	return out
}

// session is the live RemoteDesktop session at path.
func (r *remoteDesktop) session(path dbus.ObjectPath) (*session, error) {
	s, ok := r.sessions.get(path)
	if !ok || s.kind != kindRemoteDesktop {
		return nil, fmt.Errorf("no remote-desktop session at %s", path)
	}
	return s, nil
}

// input is the started session at path and its devices; an unknown or
// unstarted session is an error.
func (r *remoteDesktop) input(path dbus.ObjectPath) (*session, *remoteInput, error) {
	s, err := r.session(path)
	if err != nil {
		return nil, nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.remote.input == nil {
		return nil, nil, fmt.Errorf("remote-desktop session %s is not started", path)
	}
	return s, s.remote.input, nil
}

// inputLost ends s, whose input err kept from reaching the devices in: the
// app and the compositor no longer agree on what is held. Devices s has
// already given up end nothing.
func (r *remoteDesktop) inputLost(s *session, in *remoteInput, err error) {
	s.mu.Lock()
	current := s.remote.input == in
	if current {
		s.remote.input = nil
	}
	s.mu.Unlock()
	if !current {
		return
	}
	warnf("remotedesktop: ending session %s, whose input does not reach its devices: %v", s.path, errors.Join(err, in.close()))
	r.sessions.close(s)
}

// closeInput closes the devices in, which their session gave up.
func closeInput(s *session, in *remoteInput) {
	if err := in.close(); err != nil {
		warnf("remotedesktop: session %s: %v", s.path, err)
	}
}

// remoteDesktopObject carries the interface's D-Bus methods.
type remoteDesktopObject struct{ r *remoteDesktop }

// CreateSession opens a session.
func (o remoteDesktopObject) CreateSession(_, session dbus.ObjectPath, appID string, _ Vardict) (uint32, Vardict, *dbus.Error) {
	s, err := o.r.sessions.create(session, kindRemoteDesktop, appID)
	if err != nil {
		warnf("remotedesktop: cannot mount session: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	s.mu.Lock()
	s.remote = &remoteState{}
	s.mu.Unlock()
	s.onClose(func() {
		s.mu.Lock()
		in := s.remote.input
		s.remote.input = nil
		s.mu.Unlock()
		if in != nil {
			closeInput(s, in)
		}
	})
	return portalrequest.ResponseSuccess, Vardict{}, nil
}

// SelectDevices records the device types (both when none are named),
// the persist mode, and a replayed restore token.
func (o remoteDesktopObject) SelectDevices(_, session dbus.ObjectPath, appID string, sent Vardict) (uint32, Vardict, *dbus.Error) {
	options := readOptions("remotedesktop", appID, sent)
	s, err := o.r.sessions.lookup(session, appID, kindRemoteDesktop)
	if err != nil {
		warnf("remotedesktop: SelectDevices: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	offered := o.r.offered()
	types, ok := optU32(options, "types")
	if !ok {
		types = offered
	}
	if types == 0 || types&^offered != 0 {
		warnf("remotedesktop: SelectDevices: device types %#x, of %#x offered", types, offered)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	persist, _ := optU32(options, "persist_mode")
	var restore *restoreGrant
	if v, ok := sent["restore_data"]; ok {
		if r, ok := decodeRestore(v); ok && r.devices != 0 {
			restore = &r
		}
	}
	s.mu.Lock()
	s.remote.types, s.remote.persistMode, s.remote.restore = types, persist, restore
	s.mu.Unlock()
	return portalrequest.ResponseSuccess, Vardict{}, nil
}

// remoteConsentBody says what a session asks for: control of its device
// types, the screen when it shares one, and the clipboard when it asked.
func remoteConsentBody(types uint32, sharing, clipboard bool) string {
	var asks []string
	if types != 0 {
		asks = append(asks, shelllocale.T("portal-remote-control", i18n.Str("devices", phraseList(devicesNames(types)))))
	}
	if sharing {
		asks = append(asks, shelllocale.T("portal-remote-screen"))
	}
	if clipboard {
		asks = append(asks, shelllocale.T("portal-remote-clipboard"))
	}
	if len(asks) == 0 {
		return shelllocale.T("portal-remote-nothing")
	}
	return shelllocale.T("portal-remote-asks", i18n.Str("asks", phraseList(asks)))
}

// devicesNames names device types, each with "your".
func devicesNames(types uint32) []string {
	var names []string
	for _, d := range []struct {
		bit     uint32
		message string
	}{{deviceKeyboard, "portal-device-keyboard"}, {devicePointer, "portal-device-pointer"}, {deviceTouchscreen, "portal-device-touchscreen"}} {
		if types&d.bit != 0 {
			names = append(names, shelllocale.T(d.message))
		}
	}
	return names
}

// phraseList joins phrases as a sentence lists them: "a", "a and b",
// "a, b and c".
func phraseList(phrases []string) string {
	if len(phrases) == 1 {
		return phrases[0]
	}
	last := len(phrases) - 1
	return shelllocale.T("portal-phrases", i18n.Str("items", strings.Join(phrases[:last], ", ")), i18n.Str("last", phrases[last]))
}

// Start asks the user to allow control of the selected devices (and
// picks the screens when the session shares them), unless a restore
// token of the same devices replays an earlier grant; then it creates
// the devices and replies them, the streams, whether the clipboard is
// enabled, and a restore token when persisting.
func (o remoteDesktopObject) Start(handle, session dbus.ObjectPath, appID, parent string, _ Vardict) (uint32, Vardict, *dbus.Error) {
	s, err := o.r.sessions.lookup(session, appID, kindRemoteDesktop)
	if err != nil {
		warnf("remotedesktop: Start: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	dialogs := portaldialogs.NewClient(o.r.conn)
	c, ok := o.r.beginOnSession(handle, s, parent, func(ctx context.Context, h string) error {
		return errors.Join(dialogs.Dismiss(ctx, h), sharepickeripc.NewClient(o.r.conn).Dismiss(ctx, h))
	})
	if !ok {
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	defer c.end()
	s.mu.Lock()
	state, clipboard := *s.remote, s.clipboard
	s.mu.Unlock()
	sharing := sharesScreens(s)
	restoring := state.restore != nil && state.restore.devices == state.types
	if sharing {
		// The session's persist mode is RemoteDesktop's: it governs the
		// picker's token box, and a token replays the screens it kept.
		s.mu.Lock()
		s.cast.persistMode = state.persistMode
		if restoring && (len(state.restore.targets) > 0 || state.restore.virtual != nil) && state.restore.fits(s.cast.types) {
			s.cast.restore, s.cast.restoreVirtual, s.cast.restoreIssued = state.restore.targets, state.restore.virtual, state.restore.issued
		}
		s.mu.Unlock()
	}
	if !restoring {
		body := remoteConsentBody(state.types, sharing, clipboard)
		allowed, _, err := dialogs.Access(c.onShell(), c.caller, portaldialogs.AccessRequest{
			Title: shelllocale.T("portal-remote-title"), Body: body,
			GrantLabel: shelllocale.T("portal-allow"), DenyLabel: shelllocale.T("portal-deny"), Icon: remoteDesktopIcon,
		})
		if code := c.response("remotedesktop", allowed, err); code != portalrequest.ResponseSuccess {
			return portalrequest.ResponseCancelled, Vardict{}, nil
		}
	}
	results := Vardict{}
	var shared sharedScreens
	if sharing {
		var code uint32
		if shared, code = o.r.cast.share(c, s); code != portalrequest.ResponseSuccess {
			return code, Vardict{}, nil
		}
		results["streams"] = dbus.MakeVariant(shared.streams)
	}
	sink, err := o.r.seat.dial(state.types&deviceTouchscreen != 0)
	if err != nil {
		warnf("remotedesktop: cannot start virtual input: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	s.mu.Lock()
	if s.cleanups == nil {
		s.mu.Unlock()
		sink.Close()
		return portalrequest.ResponseCancelled, Vardict{}, nil
	}
	old := s.remote.input
	s.remote.input = &remoteInput{sink: sink, granted: state.types, getenv: o.r.seat.getenv}
	s.mu.Unlock()
	if old != nil {
		closeInput(s, old)
	}
	results["devices"] = dbus.MakeVariant(state.types)
	results["clipboard_enabled"] = dbus.MakeVariant(clipboard)
	if state.persistMode > 0 && (!sharing || shared.allowToken) {
		results["restore_data"] = dbus.MakeVariant(encodeRestore(o.r.cast.grant(state.types, shared)))
		results["persist_mode"] = dbus.MakeVariant(state.persistMode)
	}
	return portalrequest.ResponseSuccess, results, nil
}

// with sends input to the started session's devices when the user granted
// the device type it drives; an unknown or unstarted session, or a device
// type not granted, is an error, and input that fails to reach the
// devices is one that ends the session.
func (o remoteDesktopObject) with(session dbus.ObjectPath, device uint32, send func(*remoteInput) error) *dbus.Error {
	s, in, err := o.r.input(session)
	if err != nil {
		return dbusx.Failed(err.Error())
	}
	if in.granted&device == 0 {
		return dbusx.Failed(fmt.Sprintf("remote-desktop session %s was not granted device type %d", session, device))
	}
	if err := send(in); err != nil {
		o.r.inputLost(s, in, err)
		return dbusx.Failed(fmt.Sprintf("remote-desktop session %s ended, its input not reaching the devices: %v", session, err))
	}
	return nil
}

// NotifyPointerMotion moves the pointer relatively.
func (o remoteDesktopObject) NotifyPointerMotion(session dbus.ObjectPath, _ Vardict, dx, dy float64) *dbus.Error {
	return o.with(session, devicePointer, func(in *remoteInput) error { return in.sink.Motion(dx, dy) })
}

// absoluteScale keeps a fraction of a logical pixel in the virtual
// devices' whole-number absolute positions.
const absoluteScale = 256

// absolutePoint is a point of the layout as the virtual devices' absolute
// positions take it: offset from the layout's corner and scaled by
// absoluteScale, within the layout's scaled extent.
type absolutePoint struct{ x, y, width, height uint32 }

// layoutPoint is (x, y), offset from the layout box's corner in logical
// pixels and clamped into the box, as an absolutePoint.
func layoutPoint(box image.Rectangle, x, y float64) absolutePoint {
	x = min(max(x, 0), float64(box.Dx()))
	y = min(max(y, 0), float64(box.Dy()))
	return absolutePoint{
		uint32(x * absoluteScale), uint32(y * absoluteScale),
		intconv.Clamp[uint32](box.Dx() * absoluteScale), intconv.Clamp[uint32](box.Dy() * absoluteScale),
	}
}

// streamPoint places (x, y) of one of the session's monitor streams, in
// its logical coordinates and clamped into it, by the stream's position
// in the compositor's layout.
func (o remoteDesktopObject) streamPoint(session dbus.ObjectPath, stream uint32, x, y float64) (absolutePoint, *dbus.Error) {
	s, err := o.r.session(session)
	if err != nil {
		return absolutePoint{}, dbusx.Failed(err.Error())
	}
	st, ok := o.r.cast.stream(s, stream)
	if !ok {
		return absolutePoint{}, dbusx.Failed(fmt.Sprintf("session %s runs no stream %d", session, stream))
	}
	outputs, err := o.r.cast.outputs()
	if err != nil {
		return absolutePoint{}, dbusx.Failed(fmt.Sprintf("no output layout for absolute input: %v", err))
	}
	sx, sy, sw, sh, ok := targetGeometry(st.target, outputs)
	if !ok {
		return absolutePoint{}, dbusx.Failed(fmt.Sprintf("stream %d has no place in the layout", stream))
	}
	box := layoutBox(outputs)
	gx := float64(sx) + min(max(x, 0), float64(sw))
	gy := float64(sy) + min(max(y, 0), float64(sh))
	return layoutPoint(box, gx-float64(box.Min.X), gy-float64(box.Min.Y)), nil
}

// NotifyPointerMotionAbsolute moves the pointer to (x, y) of one of the
// session's monitor streams, in its logical coordinates.
func (o remoteDesktopObject) NotifyPointerMotionAbsolute(session dbus.ObjectPath, _ Vardict, stream uint32, x, y float64) *dbus.Error {
	p, derr := o.streamPoint(session, stream, x, y)
	if derr != nil {
		return derr
	}
	return o.with(session, devicePointer, func(in *remoteInput) error { return in.sink.MotionAbsolute(p.x, p.y, p.width, p.height) })
}

// eisRegions are the EIS regions of the session's monitor streams, cut
// from the layout box: one per output or region stream, offset from the
// box's corner, at its output's scale, with the stream's mapping_id. A
// session sharing no screen, or only windows, has none.
func (r *remoteDesktop) eisRegions(s *session) (image.Rectangle, []eis.Region, error) {
	streams := r.cast.streams(s)
	if !slices.ContainsFunc(streams, func(st startedStream) bool { return sourceTypeOf(st.target) == sourceMonitor }) {
		return image.Rectangle{}, nil, nil
	}
	outputs, err := r.cast.outputs()
	if err != nil {
		return image.Rectangle{}, nil, fmt.Errorf("no output layout for the EIS regions: %w", err)
	}
	box := layoutBox(outputs)
	var regions []eis.Region
	for _, st := range streams {
		x, y, w, h, ok := targetGeometry(st.target, outputs)
		if !ok {
			continue
		}
		i := slices.IndexFunc(outputs, func(o outputGeometry) bool { return o.name == st.target.Name })
		area := image.Rect(int(x), int(y), int(x)+int(w), int(y)+int(h)).Sub(box.Min)
		region, err := eisRegion(area, outputs[i].scale, mappingID(st))
		if err != nil {
			return image.Rectangle{}, nil, fmt.Errorf("stream %d: %w", st.node, err)
		}
		regions = append(regions, region)
	}
	return box, regions, nil
}

func eisRegion(area image.Rectangle, scale float32, mapping string) (eis.Region, error) {
	var r eis.Region
	var errs [4]error
	r.X, errs[0] = intconv.Exact[uint32](area.Min.X)
	r.Y, errs[1] = intconv.Exact[uint32](area.Min.Y)
	r.Width, errs[2] = intconv.Exact[uint32](area.Dx())
	r.Height, errs[3] = intconv.Exact[uint32](area.Dy())
	if err := errors.Join(errs[:]...); err != nil {
		return eis.Region{}, fmt.Errorf("region %v: %w", area, err)
	}
	r.Scale, r.MappingID = scale, mapping
	return r, nil
}

// layoutBox is the outputs' bounding box in the compositor's logical
// space.
func layoutBox(outputs []outputGeometry) image.Rectangle {
	var box image.Rectangle
	for _, o := range outputs {
		box = box.Union(image.Rect(int(o.x), int(o.y), int(o.x+o.width), int(o.y+o.height)))
	}
	return box
}

// NotifyPointerButton presses or releases an evdev button.
func (o remoteDesktopObject) NotifyPointerButton(session dbus.ObjectPath, _ Vardict, button int32, state uint32) *dbus.Error {
	code, derr := inputCode("button", button)
	if derr != nil {
		return derr
	}
	return o.with(session, devicePointer, func(in *remoteInput) error { return in.button(notifyCalls, code, state != 0) })
}

func inputCode(what string, v int32) (uint32, *dbus.Error) {
	code, err := intconv.Exact[uint32](v)
	if err != nil {
		return 0, dbusx.InvalidArgs(fmt.Sprintf("%s: %v", what, err))
	}
	return code, nil
}

// NotifyPointerAxis scrolls smoothly, vertical then horizontal, as a
// finger scroll does; finish ends the scroll on both axes (the fingers
// lifted), which lets the app run its kinetic scrolling.
func (o remoteDesktopObject) NotifyPointerAxis(session dbus.ObjectPath, sent Vardict, dx, dy float64) *dbus.Error {
	options := readOptions("remotedesktop", string(session), sent)
	finish := vardict.Value[bool](options, "finish")
	return o.with(session, devicePointer, func(in *remoteInput) error {
		if err := smoothScroll(in.sink, dx, dy); err != nil || !finish {
			return err
		}
		return stopScroll(in.sink, true, true)
	})
}

func smoothScroll(sink inputSink, dx, dy float64) error {
	if dy != 0 {
		if err := sink.Axis(vinput.SourceFinger, vinput.AxisVertical, dy); err != nil {
			return err
		}
	}
	if dx == 0 {
		return nil
	}
	return sink.Axis(vinput.SourceFinger, vinput.AxisHorizontal, dx)
}

// stopScroll ends a finger scroll on the axes set, vertical first.
func stopScroll(sink inputSink, horizontal, vertical bool) error {
	if vertical {
		if err := sink.AxisStop(vinput.SourceFinger, vinput.AxisVertical); err != nil {
			return err
		}
	}
	if !horizontal {
		return nil
	}
	return sink.AxisStop(vinput.SourceFinger, vinput.AxisHorizontal)
}

// axisOf is a wl_pointer axis: 1 horizontal, anything else vertical.
func axisOf(axis uint32) vinput.ScrollAxis {
	if axis == 1 {
		return vinput.AxisHorizontal
	}
	return vinput.AxisVertical
}

// NotifyPointerAxisDiscrete scrolls whole wheel steps.
func (o remoteDesktopObject) NotifyPointerAxisDiscrete(session dbus.ObjectPath, _ Vardict, axis uint32, steps int32) *dbus.Error {
	return o.with(session, devicePointer, func(in *remoteInput) error {
		return in.sink.AxisDiscrete(vinput.SourceWheel, axisOf(axis), float64(steps)*evdev.WheelAngle, steps)
	})
}

// NotifyKeyboardKeycode presses or releases an evdev key.
func (o remoteDesktopObject) NotifyKeyboardKeycode(session dbus.ObjectPath, _ Vardict, keycode int32, state uint32) *dbus.Error {
	code, derr := inputCode("keycode", keycode)
	if derr != nil {
		return derr
	}
	return o.with(session, deviceKeyboard, func(in *remoteInput) error { return in.key(notifyCalls, code, state != 0) })
}

// NotifyKeyboardKeysym types a keysym through the seat's keymap.
func (o remoteDesktopObject) NotifyKeyboardKeysym(session dbus.ObjectPath, _ Vardict, keysym int32, state uint32) *dbus.Error {
	sym, derr := inputCode("keysym", keysym)
	if derr != nil {
		return derr
	}
	return o.with(session, deviceKeyboard, func(in *remoteInput) error { return in.keysym(notifyCalls, sym, state != 0) })
}

// NotifyTouchDown puts touch point slot down at (x, y) of one of the
// session's monitor streams, as NotifyPointerMotionAbsolute places the
// pointer.
func (o remoteDesktopObject) NotifyTouchDown(session dbus.ObjectPath, _ Vardict, stream, slot uint32, x, y float64) *dbus.Error {
	p, derr := o.streamPoint(session, stream, x, y)
	if derr != nil {
		return derr
	}
	return o.with(session, deviceTouchscreen, func(in *remoteInput) error { return in.touchDown(touchKey{from: notifyCalls, id: slot}, p) })
}

// NotifyTouchMotion moves touch point slot to (x, y) of a stream.
func (o remoteDesktopObject) NotifyTouchMotion(session dbus.ObjectPath, _ Vardict, stream, slot uint32, x, y float64) *dbus.Error {
	p, derr := o.streamPoint(session, stream, x, y)
	if derr != nil {
		return derr
	}
	return o.with(session, deviceTouchscreen, func(in *remoteInput) error { return in.touchMotion(touchKey{from: notifyCalls, id: slot}, p) })
}

// NotifyTouchUp lifts touch point slot.
func (o remoteDesktopObject) NotifyTouchUp(session dbus.ObjectPath, _ Vardict, slot uint32) *dbus.Error {
	return o.with(session, deviceTouchscreen, func(in *remoteInput) error { return in.touchUp(touchKey{from: notifyCalls, id: slot}) })
}

// eisInput replays an EIS client's emulation onto a session's devices,
// the device types the user granted only. box is the layout the EIS
// regions were cut from: an absolute position is offset from its corner.
// from is the connection the input comes by, and lost hears of input that
// failed to reach the devices.
type eisInput struct {
	in   *remoteInput
	from inputSource
	box  image.Rectangle
	lost func(error)
}

func (e eisInput) with(device uint32, send func(*remoteInput) error) {
	if e.in.granted&device == 0 {
		return
	}
	if err := send(e.in); err != nil {
		e.lost(err)
	}
}

func (e eisInput) MotionAbsolute(x, y float64) {
	e.with(devicePointer, func(in *remoteInput) error {
		p := layoutPoint(e.box, x, y)
		return in.sink.MotionAbsolute(p.x, p.y, p.width, p.height)
	})
}

func (e eisInput) TouchDown(id uint32, x, y float64) {
	e.with(deviceTouchscreen, func(in *remoteInput) error {
		return in.touchDown(touchKey{from: e.from, id: id}, layoutPoint(e.box, x, y))
	})
}

func (e eisInput) TouchMotion(id uint32, x, y float64) {
	e.with(deviceTouchscreen, func(in *remoteInput) error {
		return in.touchMotion(touchKey{from: e.from, id: id}, layoutPoint(e.box, x, y))
	})
}

func (e eisInput) TouchUp(id uint32) {
	e.with(deviceTouchscreen, func(in *remoteInput) error { return in.touchUp(touchKey{from: e.from, id: id}) })
}

func (e eisInput) TouchCancel(uint32) {
	e.with(deviceTouchscreen, (*remoteInput).touchCancel)
}

func (e eisInput) Motion(dx, dy float64) {
	e.with(devicePointer, func(in *remoteInput) error { return in.sink.Motion(dx, dy) })
}

func (e eisInput) Button(code uint32, pressed bool) {
	e.with(devicePointer, func(in *remoteInput) error { return in.button(e.from, code, pressed) })
}

func (e eisInput) Scroll(dx, dy float64) {
	e.with(devicePointer, func(in *remoteInput) error { return smoothScroll(in.sink, dx, dy) })
}

func (e eisInput) Key(code uint32, pressed bool) {
	e.with(deviceKeyboard, func(in *remoteInput) error { return in.key(e.from, code, pressed) })
}

func (e eisInput) Keysym(sym uint32, pressed bool) {
	e.with(deviceKeyboard, func(in *remoteInput) error { return in.keysym(e.from, sym, pressed) })
}

// ScrollDiscrete scrolls 120ths of a detent, vertical then horizontal.
func (e eisInput) ScrollDiscrete(dx, dy int32) {
	e.with(devicePointer, func(in *remoteInput) error {
		if err := in.scrollDiscrete(vinput.AxisVertical, dy); err != nil {
			return err
		}
		return in.scrollDiscrete(vinput.AxisHorizontal, dx)
	})
}

// ScrollStop ends the client's finger scroll on the axes it names.
func (e eisInput) ScrollStop(x, y bool) {
	e.with(devicePointer, func(in *remoteInput) error { return stopScroll(in.sink, x, y) })
}

// ConnectToEIS hands the app an EIS socket for the started session,
// which libei clients prefer to the Notify* calls, with an absolute
// region per monitor stream carrying the stream's mapping_id; godbus
// closes this end's copy once the reply is out. The connection ends with
// the session.
func (o remoteDesktopObject) ConnectToEIS(session dbus.ObjectPath, _ string, _ Vardict) (*os.File, *dbus.Error) {
	s, in, err := o.r.input(session)
	if err != nil {
		return nil, dbusx.Failed(err.Error())
	}
	box, regions, err := o.r.eisRegions(s)
	if err != nil {
		return nil, dbusx.Failed(err.Error())
	}
	f, err := eisInput{in: in, box: box, lost: func(err error) { o.r.inputLost(s, in, err) }}.connect(regions)
	if err != nil {
		return nil, dbusx.Failed(err.Error())
	}
	return f, nil
}
