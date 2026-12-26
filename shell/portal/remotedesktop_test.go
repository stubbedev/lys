package portal

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/eis"
	"github.com/stubbedev/lys/lib/eis/eistest"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/portalrequest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/vinput"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
)

// fakeSink records the injected input. Input whose record starts with
// failing's prefix fails to arrive, and is recorded all the same.
type fakeSink struct {
	events  dbustest.Var[[]string]
	closed  dbustest.Var[bool]
	failing dbustest.Var[string]
	// touch is whether the last dial asked for a touchscreen.
	touch  dbustest.Var[bool]
	keymap []byte
}

var errSinkGone = errors.New("the compositor is gone")

func (f *fakeSink) log(s string) error {
	f.events.Update(func(e []string) []string { return append(e, s) })
	if prefix := f.failing.Load(); prefix != "" && strings.HasPrefix(s, prefix) {
		return errSinkGone
	}
	return nil
}

func (f *fakeSink) Motion(dx, dy float64) error { return f.log(sprint("motion", dx, dy)) }
func (f *fakeSink) MotionAbsolute(x, y, w, h uint32) error {
	return f.log(sprint("abs", x, y, w, h))
}
func (f *fakeSink) Button(c uint32, p bool) error { return f.log(sprint("button", c, p)) }

// sourceNames name the scroll sources in the log.
var sourceNames = map[vinput.AxisSource]string{vinput.SourceWheel: "wheel", vinput.SourceFinger: "finger"}

func (f *fakeSink) Axis(src vinput.AxisSource, a vinput.ScrollAxis, v float64) error {
	return f.log(sprint("axis", sourceNames[src], a, v))
}

func (f *fakeSink) AxisDiscrete(src vinput.AxisSource, a vinput.ScrollAxis, v float64, s int32) error {
	return f.log(sprint("discrete", sourceNames[src], a, v, s))
}

func (f *fakeSink) AxisStop(src vinput.AxisSource, a vinput.ScrollAxis) error {
	return f.log(sprint("stop", sourceNames[src], a))
}
func (f *fakeSink) Key(c uint32, p bool) error { return f.log(sprint("key", c, p)) }
func (f *fakeSink) TouchDown(id, x, y, w, h uint32) error {
	return f.log(sprint("touch down", id, x, y, w, h))
}

func (f *fakeSink) TouchMotion(id, x, y, w, h uint32) error {
	return f.log(sprint("touch motion", id, x, y, w, h))
}
func (f *fakeSink) TouchUp(id uint32) error { return f.log(sprint("touch up", id)) }
func (f *fakeSink) TouchCancel() error      { return f.log("touch cancel") }
func (f *fakeSink) Keymap() []byte          { return f.keymap }
func (f *fakeSink) Close()                  { f.closed.Store(true) }

func sprint(parts ...any) string { return strings.TrimSuffix(fmt.Sprintln(parts...), "\n") }

// testKeymap is an explicit two-key keymap: <AC01> types a / A (evdev
// 30), <LFSH> is shift.
const testKeymap = `xkb_keymap {
xkb_keycodes "test" { minimum = 8; maximum = 255; <AC01> = 38; <LFSH> = 50; };
xkb_types "test" {
  virtual_modifiers NumLock;
  type "ONE_LEVEL" { modifiers = none; level_name[Level1] = "Any"; };
  type "ALPHABETIC" { modifiers = Shift+Lock; map[Shift] = Level2; map[Lock] = Level2; level_name[Level1] = "Base"; level_name[Level2] = "Caps"; };
};
xkb_compat "test" { };
xkb_symbols "test" {
  key <AC01> { type = "ALPHABETIC", [ a, A ] };
  key <LFSH> { [ Shift_L ] };
  modifier_map Shift { <LFSH> };
};
};
`

// remoteRig has the fake virtual input, the fake streams over a
// 2x-scaled DP-1 left of a 1x DP-2, and a fake clipboard device.
func remoteRig(t *testing.T, dialErr error) (*rig, *fakeSink) {
	r, sink, _ := remoteRigStarts(t, dialErr, false)
	return r, sink
}

// touchRig is remoteRig on a compositor that takes touch.
func touchRig(t *testing.T) (*rig, *fakeSink) {
	r, sink, _ := remoteRigStarts(t, nil, true)
	return r, sink
}

// remoteRigStarts is remoteRig with its fake streams, for a test that
// steers them.
func remoteRigStarts(t *testing.T, dialErr error, touch bool) (*rig, *fakeSink, *fakeStarts) {
	sink := &fakeSink{keymap: []byte(testKeymap)}
	starts := &fakeStarts{fail: map[string]bool{}}
	r := newRig(t, func(b *Backend) {
		b.screenCast = starts.screenCast(b)
		b.remote = newRemoteDesktop(sessionRequestsOf(b), b.screenCast, virtualSeat{
			dial: func(touch bool) (inputSink, error) {
				if dialErr != nil {
					return nil, dialErr
				}
				sink.touch.Store(touch)
				return sink, nil
			},
			touch:  func() bool { return touch },
			getenv: noEnv,
		})
		b.clipboard = newClipboardBridge(b.conn, b.sessions, func(func(selectionChange)) (clipDevice, error) {
			return &fakeClip{data: "copied"}, nil
		})
	})
	return r, sink, starts
}

func (r *rig) remoteStart(t *testing.T, options Vardict) (uint32, map[string]dbus.Variant) {
	t.Helper()
	if _, live := r.backend.sessions.get(sessA); !live {
		r.interactive(t, RemoteDesktopIface+".CreateSession", handle, sessA, "org.app", Vardict{})
	}
	r.interactive(t, RemoteDesktopIface+".SelectDevices", handle, sessA, "org.app", options)
	return r.interactive(t, RemoteDesktopIface+".Start", handle, sessA, "org.app", "", Vardict{})
}

func (r *rig) notify(t *testing.T, method string, args ...any) {
	t.Helper()
	if err := r.notifyErr(method, args...); err != nil {
		t.Fatalf("%s: %v", method, err)
	}
}

func (r *rig) notifyErr(method string, args ...any) error {
	return r.obj.Call(RemoteDesktopIface+"."+method, 0, append([]any{sessA, Vardict{}}, args...)...).Err
}

// The user is asked first, told which devices; nothing is injected
// before an allowed Start, and the devices granted are the ones asked.
func TestRemoteDesktopAsksFirst(t *testing.T) {
	r, sink := remoteRig(t, nil)
	if code, _ := r.remoteStart(t, Vardict{}); code != portalrequest.ResponseCancelled {
		t.Errorf("no shell = %d", code)
	}
	d := serveDialogs(t, r, false)
	if code, _ := r.remoteStart(t, Vardict{}); code != portalrequest.ResponseCancelled {
		t.Errorf("denied = %d", code)
	}
	if got := d.asked.Load(); len(got) == 0 || got[0].(portaldialogs.AccessRequest).Body != remoteConsentBody(deviceKeyboard|devicePointer, false, false) {
		t.Errorf("consent asked %v, want the devices named", got)
	}
	if err := r.notifyErr("NotifyPointerMotion", 1.0, 2.0); err == nil {
		t.Error("input before an allowed Start was accepted")
	}
	if len(sink.events.Load()) != 0 {
		t.Error("input before an allowed Start")
	}
	d.yes.Store(true)
	code, res := r.remoteStart(t, Vardict{"types": dbus.MakeVariant(devicePointer)})
	if code != portalrequest.ResponseSuccess || res["devices"].Value() != devicePointer || res["clipboard_enabled"].Value() != false {
		t.Errorf("Start = %d %v", code, res)
	}
	if body := d.asked.Load()[0].(portaldialogs.AccessRequest).Body; !strings.Contains(body, "your pointer") || strings.Contains(body, "keyboard") {
		t.Errorf("a pointer-only consent says %q", body)
	}
	if _, has := res["streams"]; has {
		t.Errorf("streams without screen sharing: %v", res)
	}
	if code, _ := r.interactive(t, RemoteDesktopIface+".SelectDevices", handle, sessA, "org.app", Vardict{"types": dbus.MakeVariant(uint32(4))}); code != portalrequest.ResponseOther {
		t.Errorf("touch, not offered = %d", code)
	}
}

// startSharing starts sessA as a remote-desktop session that also
// shares the screen the picker replies.
func (r *rig) startSharing(t *testing.T, reply string, devices Vardict) map[string]dbus.Variant {
	t.Helper()
	serveSharePicker(t, r, reply)
	r.interactive(t, RemoteDesktopIface+".CreateSession", handle, sessA, "org.app", Vardict{})
	r.interactive(t, ScreenCastIface+".SelectSources", handle, sessA, "org.app", Vardict{"types": dbus.MakeVariant(sourceMonitor | sourceWindow)})
	code, res := r.remoteStart(t, devices)
	if code != portalrequest.ResponseSuccess {
		t.Fatalf("Start = %d", code)
	}
	return res
}

func TestRemoteDesktopReplaysInput(t *testing.T) {
	r, sink := remoteRig(t, nil)
	serveDialogs(t, r, true)
	res := r.startSharing(t, "/screen:DP-2;window:w1", Vardict{})
	if res["devices"].Value() != uint32(3) {
		t.Fatalf("Start = %v", res)
	}
	r.notify(t, "NotifyPointerMotion", 1.5, -2.0)
	// DP-2 is at (1280, 0) in a layout 3200x1080: (100.5, -5) is
	// (1380.5, 0), in 256ths of a pixel.
	r.notify(t, "NotifyPointerMotionAbsolute", uint32(40), 100.5, -5.0)
	if err := r.notifyErr("NotifyPointerMotionAbsolute", uint32(99), 1.0, 1.0); err == nil {
		t.Error("a stream the session does not run took absolute motion")
	}
	if err := r.notifyErr("NotifyPointerMotionAbsolute", uint32(41), 1.0, 1.0); err == nil {
		t.Error("a window stream, whose place is unknown, took absolute motion")
	}
	r.notify(t, "NotifyPointerButton", int32(evdev.BTNLeft), uint32(1))
	r.notify(t, "NotifyPointerAxis", 0.0, 3.0)
	r.notify(t, "NotifyPointerAxis", 2.0, 0.0)
	r.notify(t, "NotifyPointerAxisDiscrete", uint32(1), int32(-2))
	r.notify(t, "NotifyPointerAxisDiscrete", uint32(7), int32(1))
	r.notify(t, "NotifyKeyboardKeycode", int32(30), uint32(1))
	r.notify(t, "NotifyKeyboardKeysym", int32(0x41), uint32(1)) // A: shift + a
	r.notify(t, "NotifyKeyboardKeysym", int32(0x41), uint32(0))
	r.notify(t, "NotifyKeyboardKeysym", int32(0x61), uint32(1)) // a
	r.notify(t, "NotifyKeyboardKeysym", int32(0x7a), uint32(1)) // z: not in the keymap
	if err := r.notifyErr("NotifyTouchDown", uint32(40), uint32(0), 1.0, 1.0); err == nil {
		t.Error("a session not granted the touchscreen took a touch")
	}
	want := []string{
		"motion 1.5 -2",
		"abs 353408 0 819200 276480",
		"button 272 true",
		"axis finger 0 3",
		"axis finger 1 2",
		"discrete wheel 1 -30 -2",
		"discrete wheel 0 15 1",
		"key 30 true",
		"key 42 true", "key 30 true",
		"key 30 false", "key 42 false",
		"key 30 true",
	}
	if got := sink.events.Load(); !slices.Equal(got, want) {
		t.Errorf("input =\n%q\nwant\n%q", got, want)
	}
	if err := r.client.Object(BusName, sessA).Call(SessionIface+".Close", 0).Err; err != nil {
		t.Fatal(err)
	}
	if !sink.closed.Load() {
		t.Error("the devices outlived the session")
	}
}

// Start shares the screens a remote-desktop session selected, with
// their places, and says whether the clipboard is enabled; the
// clipboard then works for the session.
func TestRemoteDesktopSharesScreensAndClipboard(t *testing.T) {
	r, _ := remoteRig(t, nil)
	serveDialogs(t, r, true)
	r.interactive(t, RemoteDesktopIface+".CreateSession", handle, sessA, "org.app", Vardict{})
	if err := r.obj.Call(ClipboardIface+".RequestClipboard", 0, sessA, Vardict{}).Err; err != nil {
		t.Fatal(err)
	}
	res := r.startSharing(t, "/screen:DP-1", Vardict{})
	if res["clipboard_enabled"].Value() != true {
		t.Errorf("clipboard_enabled = %v after RequestClipboard", res["clipboard_enabled"])
	}
	streams := castStreams(t, res)
	if len(streams) != 1 || pair(streams[0].Props["position"]) != [2]int32{0, 0} || pair(streams[0].Props["size"]) != [2]int32{1280, 720} {
		t.Errorf("streams = %+v", streams)
	}
	var fd dbus.UnixFD
	if err := r.obj.Call(ClipboardIface+".SelectionRead", 0, sessA, mediatype.Text).Store(&fd); err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(os.NewFile(uintptr(fd), "read"))
	if string(got) != "copied" {
		t.Errorf("read %q through the remote-desktop session", got)
	}
}

// Only the device types granted reach the devices, over D-Bus and EIS.
func TestRemoteDesktopEnforcesTheGrantedDevices(t *testing.T) {
	r, sink := remoteRig(t, nil)
	serveDialogs(t, r, true)
	if code, _ := r.remoteStart(t, Vardict{"types": dbus.MakeVariant(devicePointer)}); code != portalrequest.ResponseSuccess {
		t.Fatal("Start failed")
	}
	for _, call := range [][]any{
		{"NotifyKeyboardKeycode", int32(30), uint32(1)},
		{"NotifyKeyboardKeysym", int32(0x61), uint32(1)},
	} {
		if err := r.notifyErr(call[0].(string), call[1:]...); err == nil {
			t.Errorf("%s without the keyboard granted succeeded", call[0])
		}
	}
	_, in, err := r.backend.remote.input(sessA)
	if err != nil {
		t.Fatal(err)
	}
	e := eisInput{in: in}
	e.Key(evdev.KeyA, true)
	e.Keysym(0x61, true)
	e.Motion(1, 1)
	if got := sink.events.Load(); !slices.Equal(got, []string{"motion 1 1"}) {
		t.Errorf("injected %q, want the pointer only", got)
	}
}

// A restore token of the same devices replays the grant and the shared
// screens without asking; one of other devices asks again.
func TestRemoteDesktopRestoreToken(t *testing.T) {
	r, _ := remoteRig(t, nil)
	d := serveDialogs(t, r, true)
	res := r.startSharing(t, "r/screen:DP-2", Vardict{"persist_mode": dbus.MakeVariant(uint32(2))})
	kept, ok := decodeRestore(res["restore_data"])
	if !ok || res["persist_mode"].Value() != uint32(2) || kept.devices != 3 || !slices.Equal(payloads(pickedOf(kept.targets)), []string{"screen:DP-2"}) {
		t.Fatalf("token keeps %+v, %v (results %v)", kept, ok, res)
	}
	// The frontend hands the token back as the (suv) it got.
	token := dbus.MakeVariant(encodeRestore(kept))

	r2, sink2 := remoteRig(t, nil)
	d2 := serveDialogs(t, r2, false)
	p2 := serveSharePicker(t, r2, "")
	r2.interactive(t, RemoteDesktopIface+".CreateSession", handle, sessA, "org.app", Vardict{})
	r2.interactive(t, ScreenCastIface+".SelectSources", handle, sessA, "org.app", Vardict{})
	code, res2 := r2.remoteStart(t, Vardict{"restore_data": token, "persist_mode": dbus.MakeVariant(uint32(2))})
	if code != portalrequest.ResponseSuccess || len(d2.asked.Load()) != 0 || len(p2.asked.Load()) != 0 {
		t.Fatalf("replay = %d, asked consent %v, picker %v", code, d2.asked.Load(), p2.asked.Load())
	}
	if streams := castStreams(t, res2); len(streams) != 1 || pair(streams[0].Props["position"]) != [2]int32{1280, 0} {
		t.Errorf("replayed streams %+v", streams)
	}
	if _, ok := res2["restore_data"]; !ok {
		t.Error("a replayed grant was not reissued")
	}
	r2.notify(t, "NotifyPointerMotion", 1.0, 0.0)
	if len(sink2.events.Load()) != 1 {
		t.Error("the replayed session takes no input")
	}

	r3, _ := remoteRig(t, nil)
	d3 := serveDialogs(t, r3, false)
	if code, _ := r3.remoteStart(t, Vardict{"restore_data": token, "types": dbus.MakeVariant(deviceKeyboard)}); code != portalrequest.ResponseCancelled || len(d3.asked.Load()) != 1 {
		t.Errorf("a token of other devices = %d, asked %d times", code, len(d3.asked.Load()))
	}
	r4, _ := remoteRig(t, nil)
	d4 := serveDialogs(t, r4, false)
	castToken := dbus.MakeVariant(encodeRestore(grantOf(sharepickeripc.Target{Kind: sharepickeripc.TargetOutput, Name: "DP-1"})))
	if code, _ := r4.remoteStart(t, Vardict{"restore_data": castToken}); code != portalrequest.ResponseCancelled || len(d4.asked.Load()) != 1 {
		t.Errorf("a ScreenCast token replayed a RemoteDesktop grant: %d, asked %d times", code, len(d4.asked.Load()))
	}
	if len(d.asked.Load()) != 1 {
		t.Errorf("the first start asked %d times", len(d.asked.Load()))
	}
}

func TestRemoteDesktopWithoutVirtualInput(t *testing.T) {
	r, _ := remoteRig(t, errors.New("no zwlr_virtual_pointer_manager_v1"))
	serveDialogs(t, r, true)
	if code, _ := r.remoteStart(t, Vardict{}); code != portalrequest.ResponseOther {
		t.Errorf("Start = %d, want other", code)
	}
	if got := keysymTable([]byte("not a keymap"), noEnv); len(got) != 0 {
		t.Errorf("a garbage keymap mapped %v", got)
	}
}

// level3Keymap has AltGr in Mod5 and a four-level key: e, E, €, ¢.
const level3Keymap = `xkb_keymap {
xkb_keycodes "test" { minimum = 8; maximum = 255; <AD03> = 26; <LFSH> = 50; <RALT> = 108; };
xkb_types "test" {
  type "ONE_LEVEL" { modifiers = none; level_name[Level1] = "Any"; };
  type "FOUR_LEVEL" { modifiers = Shift+Mod5; map[Shift] = Level2; map[Mod5] = Level3; map[Shift+Mod5] = Level4;
    level_name[Level1] = "Base"; level_name[Level2] = "Shift"; level_name[Level3] = "AltGr"; level_name[Level4] = "Shift AltGr"; };
};
xkb_compat "test" { };
xkb_symbols "test" {
  key <AD03> { type = "FOUR_LEVEL", [ e, E, EuroSign, cent ] };
  key <LFSH> { [ Shift_L ] };
  key <RALT> { [ ISO_Level3_Shift ] };
  modifier_map Shift { <LFSH> };
  modifier_map Mod5 { <RALT> };
};
};
`

// Level-3 symbols are typed with AltGr held (and shift for level 4),
// but only when the keymap puts AltGr in Mod5.
func TestKeysymsReachLevelThree(t *testing.T) {
	sink := &fakeSink{keymap: []byte(level3Keymap)}
	in := &remoteInput{sink: sink, granted: deviceKeyboard, getenv: noEnv}
	const euroSign, cent = 0x20ac, 0xa2
	for _, err := range []error{in.keysym(notifyCalls, euroSign, true), in.keysym(notifyCalls, euroSign, false), in.keysym(notifyCalls, cent, true)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"key 100 true", "key 18 true", "key 18 false", "key 100 false", "key 100 true", "key 42 true", "key 18 true"}
	if got := sink.events.Load(); !slices.Equal(got, want) {
		t.Errorf("typed %q, want %q", got, want)
	}
	notMod5 := strings.Replace(level3Keymap, "modifier_map Mod5 { <RALT> };", "modifier_map Mod4 { <RALT> };", 1)
	if k, ok := keysymTable([]byte(notMod5), noEnv)[0x20ac]; ok {
		t.Errorf("AltGr outside Mod5 still types € as %+v", k)
	}
}

// Hi-res wheel steps below a detent scroll smoothly and add up to whole
// steps instead of being dropped.
// A smooth scroll with finish ends the scroll on both axes after its
// deltas, as lifted fingers do, over D-Bus and EIS; without finish no
// scroll ends, and without the pointer granted nothing reaches the
// devices.
func TestRemoteDesktopFinishEndsTheScroll(t *testing.T) {
	r, sink := remoteRig(t, nil)
	serveDialogs(t, r, true)
	if code, _ := r.remoteStart(t, Vardict{"types": dbus.MakeVariant(devicePointer)}); code != portalrequest.ResponseSuccess {
		t.Fatal("Start failed")
	}
	axis := func(options Vardict, dx, dy float64) {
		t.Helper()
		if err := r.obj.Call(RemoteDesktopIface+".NotifyPointerAxis", 0, sessA, options, dx, dy).Err; err != nil {
			t.Fatal(err)
		}
	}
	axis(Vardict{}, 0, 2)
	axis(Vardict{"finish": dbus.MakeVariant(true)}, 1, 3)
	axis(Vardict{"finish": dbus.MakeVariant(false)}, 0, 1)
	_, in, err := r.backend.remote.input(sessA)
	if err != nil {
		t.Fatal(err)
	}
	eisInput{in: in}.ScrollStop(true, false)
	want := []string{
		"axis finger 0 2",
		"axis finger 0 3", "axis finger 1 1", "stop finger 0", "stop finger 1",
		"axis finger 0 1",
		"stop finger 1",
	}
	if got := sink.events.Load(); !slices.Equal(got, want) {
		t.Errorf("input =\n%q\nwant\n%q", got, want)
	}

	keyboardOnly := &remoteInput{sink: sink, granted: deviceKeyboard, getenv: noEnv}
	sink.events.Store(nil)
	eisInput{in: keyboardOnly}.ScrollStop(true, true)
	if got := sink.events.Load(); len(got) != 0 {
		t.Errorf("a scroll stop without the pointer granted reached the devices: %q", got)
	}
}

func TestEISScrollAddsUpHiResSteps(t *testing.T) {
	sink := &fakeSink{}
	e := eisInput{in: &remoteInput{sink: sink, granted: devicePointer}}
	e.ScrollDiscrete(0, 60)
	e.ScrollDiscrete(0, 60)
	e.ScrollDiscrete(-240, 0)
	e.ScrollDiscrete(0, 0)
	want := []string{"discrete wheel 0 7.5 0", "discrete wheel 0 7.5 1", "discrete wheel 1 -30 -2"}
	if got := sink.events.Load(); !slices.Equal(got, want) {
		t.Errorf("scrolled %q, want %q", got, want)
	}
}

func TestRemoteDesktopConnectToEIS(t *testing.T) {
	r, sink := remoteRig(t, nil)
	serveDialogs(t, r, true)
	r.interactive(t, RemoteDesktopIface+".CreateSession", handle, sessA, "org.app", Vardict{})
	var fd dbus.UnixFD
	err := r.obj.Call(RemoteDesktopIface+".ConnectToEIS", 0, sessA, "org.app", Vardict{}).Store(&fd)
	var de dbus.Error
	if !errors.As(err, &de) || !strings.Contains(de.Body[0].(string), "is not started") {
		t.Errorf("ConnectToEIS before Start = %v", err)
	}
	r.interactive(t, RemoteDesktopIface+".SelectDevices", handle, sessA, "org.app", Vardict{})
	r.interactive(t, RemoteDesktopIface+".Start", handle, sessA, "org.app", "", Vardict{})
	if err := r.obj.Call(RemoteDesktopIface+".ConnectToEIS", 0, sessA, "org.app", Vardict{}).Store(&fd); err != nil {
		t.Fatal(err)
	}
	f := os.NewFile(uintptr(fd), "eis")
	defer f.Close()
	// An EIS server answers on the other end: it opens with its
	// handshake version, ei_handshake (object 0) opcode 0.
	_ = f.SetReadDeadline(time.Now().Add(2 * time.Second))
	head := make([]byte, 20)
	if _, err := io.ReadFull(f, head); err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint64(head) != 0 || binary.LittleEndian.Uint32(head[8:]) != 20 || binary.LittleEndian.Uint32(head[12:]) != 0 || binary.LittleEndian.Uint32(head[16:]) != 1 {
		t.Errorf("first message = %x", head)
	}

	// The handler replays onto the session's devices.
	_, in, err := r.backend.remote.input(sessA)
	if err != nil {
		t.Fatal(err)
	}
	e := eisInput{in: in}
	e.ScrollDiscrete(-120, 240)
	e.ScrollDiscrete(0, 0)
	e.Scroll(1, 0)
	e.Keysym(0x41, true)
	want := []string{"discrete wheel 0 30 2", "discrete wheel 1 -15 -1", "axis finger 1 1", "key 42 true", "key 30 true"}
	if got := sink.events.Load(); !slices.Equal(got, want) {
		t.Errorf("replayed %q, want %q", got, want)
	}
}

func (r *rig) connectSender(t *testing.T) *os.File {
	t.Helper()
	var fd dbus.UnixFD
	if err := r.obj.Call(RemoteDesktopIface+".ConnectToEIS", 0, sessA, "org.app", Vardict{}).Store(&fd); err != nil {
		t.Fatal(err)
	}
	f := os.NewFile(uintptr(fd), "eis")
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// senders are the live EIS connections of the session's devices.
func (r *rig) senders(t *testing.T) []*eis.Sender {
	t.Helper()
	_, in, err := r.backend.remote.input(sessA)
	if err != nil {
		t.Fatal(err)
	}
	in.eisMu.Lock()
	defer in.eisMu.Unlock()
	return slices.Clone(in.senders)
}

// However a session gives up its devices, the EIS connections that drove
// them end at both ends, and none ends before.
func TestASessionsEISConnectionsEndWithItsDevices(t *testing.T) {
	for name, end := range map[string]func(*testing.T, *rig, *fakeSink){
		"the app closes the session": func(t *testing.T, r *rig, _ *fakeSink) { r.closeSession(t, sessA) },
		"the devices are lost": func(t *testing.T, r *rig, sink *fakeSink) {
			sink.failing.Store("motion")
			if err := r.notifyErr("NotifyPointerMotion", 1.0, 1.0); err == nil {
				t.Error("the lost input was reported as sent")
			}
		},
		"the session starts anew": func(t *testing.T, r *rig, _ *fakeSink) { r.remoteStart(t, Vardict{}) },
	} {
		t.Run(name, func(t *testing.T) {
			r, sink := remoteRig(t, nil)
			serveDialogs(t, r, true)
			r.remoteStart(t, Vardict{})
			clients := []*os.File{r.connectSender(t), r.connectSender(t)}
			senders := r.senders(t)
			if len(senders) != len(clients) {
				t.Fatalf("%d connections for %d clients", len(senders), len(clients))
			}
			for i, s := range senders {
				if disconnected(s) {
					t.Fatalf("connection %d ended while its session runs", i)
				}
			}
			end(t, r, sink)
			for i, client := range clients {
				waittest.For(t, senders[i].Done(), "the serving goroutine to end")
				ended := make(chan error, 1)
				go func() {
					_, err := io.Copy(io.Discard, client)
					ended <- err
				}()
				if err := waittest.For(t, ended, "the client's connection to end"); err != nil {
					t.Error(err)
				}
			}
		})
	}
}

func TestAnEISClientThatLeavesIsForgotten(t *testing.T) {
	r, _ := remoteRig(t, nil)
	serveDialogs(t, r, true)
	r.remoteStart(t, Vardict{})
	first := r.connectSender(t)
	left := r.senders(t)[0]
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, left.Done(), "the connection of the client that left to end")
	r.connectSender(t)
	if got := r.senders(t); len(got) != 1 || got[0] == left || disconnected(got[0]) {
		t.Errorf("%d connections are kept, want only the live one", len(got))
	}
}

func TestClosedDevicesTakeNoEISClient(t *testing.T) {
	in := &remoteInput{sink: &fakeSink{}, granted: allDevices}
	if err := in.close(); err != nil {
		t.Fatal(err)
	}
	if f, err := (eisInput{in: in}).connect(nil); f != nil || err == nil || !strings.Contains(err.Error(), "devices are closed") {
		t.Errorf("connecting to closed devices = %v, %v", f, err)
	}
}

// drive runs a libei client of the session that emulates input on each of
// the devices it binds with caps, and leaves.
func (r *rig) drive(t *testing.T, caps []uintptr, devices int, emulate func(eistest.Device)) {
	t.Helper()
	var fd dbus.UnixFD
	if err := r.obj.Call(RemoteDesktopIface+".ConnectToEIS", 0, sessA, "org.app", Vardict{}).Store(&fd); err != nil {
		t.Fatal(err)
	}
	eistest.Load(t).Drive(t, int(fd), "lys-shell-test", caps, devices, 5*time.Second, func(d eistest.Device) {
		d.Start()
		emulate(d)
		d.Frame()
	})
}

// Each EIS client that leaves mid-press releases what it alone holds: not
// what a Notify* call holds, nor what the session's other client does.
func TestAnEISClientThatLeavesReleasesOnlyWhatItAloneHolds(t *testing.T) {
	r, sink := remoteRig(t, nil)
	serveDialogs(t, r, true)
	r.remoteStart(t, Vardict{})
	releases := func() []string {
		return slices.DeleteFunc(slices.Clone(sink.events.Load()), func(e string) bool { return !strings.HasSuffix(e, " false") })
	}
	released := func(want ...string) {
		t.Helper()
		waittest.Until(t, func() bool { return len(releases()) >= len(want) }, "the releases")
		if got := releases(); !slices.Equal(got, want) {
			t.Fatalf("released %q, want %q", got, want)
		}
	}
	r.notify(t, "NotifyKeyboardKeycode", int32(evdev.KeyLeftCtrl), uint32(1))
	r.notify(t, "NotifyPointerButton", int32(evdev.BTNRight), uint32(1))
	r.drive(t, []uintptr{eistest.CapKeyboard}, 1, func(stays eistest.Device) {
		stays.Key(evdev.KeyS, true)
		stays.Frame()
		waittest.Until(t, func() bool { return slices.Contains(sink.events.Load(), sprint("key", evdev.KeyS, true)) }, "the staying client's key")
		r.drive(t, []uintptr{eistest.CapKeyboard, eistest.CapPointer, eistest.CapButton}, 2, func(leaves eistest.Device) {
			if leaves.Has(eistest.CapKeyboard) {
				for _, code := range []uint32{evdev.KeyA, evdev.KeyS, evdev.KeyLeftCtrl, evdev.KeyLeftShift} {
					leaves.Key(code, true)
				}
				return
			}
			leaves.Button(evdev.BTNLeft, true)
			leaves.Button(evdev.BTNRight, true)
		})
		released(sprint("key", evdev.KeyLeftShift, false), sprint("key", evdev.KeyA, false), sprint("button", evdev.BTNLeft, false))
	})
	released(sprint("key", evdev.KeyLeftShift, false), sprint("key", evdev.KeyA, false), sprint("button", evdev.BTNLeft, false), sprint("key", evdev.KeyS, false))

	sink.events.Store(nil)
	r.closeSession(t, sessA)
	released(sprint("key", evdev.KeyLeftCtrl, false), sprint("button", evdev.BTNRight, false))
}

func TestAnEISClientsTouchesEndWithIt(t *testing.T) {
	const leaving, staying inputSource = 1, 2
	at := absolutePoint{1, 2, 10, 10}
	for name, tc := range map[string]struct {
		others []inputSource
		want   []string
	}{
		"alone on the screen":             {nil, []string{"touch cancel"}},
		"beside a client and a D-Bus one": {[]inputSource{notifyCalls, staying}, []string{"touch up 2", "touch up 3"}},
	} {
		t.Run(name, func(t *testing.T) {
			sink := &fakeSink{}
			in := &remoteInput{sink: sink, granted: allDevices}
			downs := make([]error, 0, 4)
			for _, from := range tc.others {
				downs = append(downs, in.touchDown(touchKey{from: from, id: 7}, at))
			}
			downs = append(downs, in.touchDown(touchKey{from: leaving, id: 7}, at), in.touchDown(touchKey{from: leaving, id: 8}, at))
			if err := errors.Join(downs...); err != nil {
				t.Fatal(err)
			}
			sink.events.Store(nil)
			for range 2 {
				if err := in.release(leaving); err != nil {
					t.Fatal(err)
				}
			}
			if got := sink.events.Load(); !slices.Equal(got, tc.want) {
				t.Errorf("leaving sent %q, want %q", got, tc.want)
			}
			if len(in.touches) != len(tc.others) {
				t.Errorf("%d points are down, want the %d of the others", len(in.touches), len(tc.others))
			}
		})
	}
}

// A release that does not reach the devices ends the session, as any other
// lost input does.
func TestALostReleaseOfAnEISClientThatLeftEndsTheSession(t *testing.T) {
	r, sink := remoteRig(t, nil)
	serveDialogs(t, r, true)
	r.remoteStart(t, Vardict{})
	if err := r.client.AddMatchSignal(dbus.WithMatchObjectPath(sessA)); err != nil {
		t.Fatal(err)
	}
	sink.failing.Store(sprint("key", evdev.KeyA, false))
	r.drive(t, []uintptr{eistest.CapKeyboard}, 1, func(d eistest.Device) { d.Key(evdev.KeyA, true) })
	for nextSignal(t, r.signals, SessionIface+".Closed").Path != sessA {
	}
	if !sink.closed.Load() {
		t.Error("the devices outlived the session")
	}
}

type inputLoss struct {
	name string
	// lost is the prefix of the record that fails to arrive.
	lost string
	send func(r *rig, e eisInput) error
}

func inputLosses() []inputLoss {
	notify := func(method string, args ...any) func(*rig, eisInput) error {
		return func(r *rig, _ eisInput) error { return r.notifyErr(method, args...) }
	}
	overEIS := func(send func(eisInput)) func(*rig, eisInput) error {
		return func(_ *rig, e eisInput) error { send(e); return errSinkGone }
	}
	const stream = uint32(40)
	return []inputLoss{
		{"motion", "motion", notify("NotifyPointerMotion", 1.0, 1.0)},
		{"absolute motion", "abs", notify("NotifyPointerMotionAbsolute", stream, 1.0, 1.0)},
		{"button down", "button", notify("NotifyPointerButton", int32(evdev.BTNLeft), uint32(1))},
		{"smooth scroll", "axis", notify("NotifyPointerAxis", 1.0, 0.0)},
		{"scroll stop", "stop", func(r *rig, _ eisInput) error {
			return r.obj.Call(RemoteDesktopIface+".NotifyPointerAxis", 0, sessA, Vardict{"finish": dbus.MakeVariant(true)}, 0.0, 0.0).Err
		}},
		{"wheel", "discrete", notify("NotifyPointerAxisDiscrete", uint32(0), int32(1))},
		{"key down", "key", notify("NotifyKeyboardKeycode", int32(evdev.KeyA), uint32(1))},
		{"keysym's shift", "key 42", notify("NotifyKeyboardKeysym", int32(0x41), uint32(1))},
		{"touch down", "touch down", notify("NotifyTouchDown", stream, uint32(9), 1.0, 1.0)},
		{"touch motion", "touch motion", notify("NotifyTouchMotion", stream, uint32(1), 1.0, 1.0)},
		{"touch up", "touch up", notify("NotifyTouchUp", uint32(1))},
		{"EIS motion", "motion", overEIS(func(e eisInput) { e.Motion(1, 1) })},
		{"EIS button", "button", overEIS(func(e eisInput) { e.Button(evdev.BTNLeft, true) })},
		{"EIS key", "key", overEIS(func(e eisInput) { e.Key(evdev.KeyA, true) })},
		{"EIS keysym", "key", overEIS(func(e eisInput) { e.Keysym(0x61, true) })},
		{"EIS wheel", "discrete wheel 0", overEIS(func(e eisInput) { e.ScrollDiscrete(0, 120) })},
		{"EIS scroll stop", "stop", overEIS(func(e eisInput) { e.ScrollStop(true, false) })},
		{"EIS touch", "touch down", overEIS(func(e eisInput) { e.TouchDown(3, 1, 1) })},
	}
}

func TestInputThatDoesNotReachTheDevicesEndsTheSession(t *testing.T) {
	for _, tc := range inputLosses() {
		t.Run(tc.name, func(t *testing.T) {
			r, sink := touchRig(t)
			serveDialogs(t, r, true)
			r.startSharing(t, "/screen:DP-2", Vardict{})
			if err := r.client.AddMatchSignal(dbus.WithMatchObjectPath(sessA)); err != nil {
				t.Fatal(err)
			}
			s, in, err := r.backend.remote.input(sessA)
			if err != nil {
				t.Fatal(err)
			}
			r.notify(t, "NotifyKeyboardKeycode", int32(evdev.KeyLeftCtrl), uint32(1))
			r.notify(t, "NotifyPointerButton", int32(evdev.BTNRight), uint32(1))
			r.notify(t, "NotifyTouchDown", uint32(40), uint32(1), 1.0, 1.0)
			sink.events.Store(nil)
			sink.failing.Store(tc.lost)
			e := eisInput{in: in, box: image.Rect(0, 0, 3200, 1080), lost: func(err error) { r.backend.remote.inputLost(s, in, err) }}
			if err := tc.send(r, e); err == nil {
				t.Error("the lost input was reported as sent")
			}
			for nextSignal(t, r.signals, SessionIface+".Closed").Path != sessA {
			}
			if _, live := r.backend.sessions.get(sessA); live || !sink.closed.Load() {
				t.Errorf("session live %v, devices closed %v, want the session over", live, sink.closed.Load())
			}
			released := sink.events.Load()
			for _, want := range []string{sprint("key", evdev.KeyLeftCtrl, false), sprint("button", evdev.BTNRight, false), "touch cancel"} {
				if !slices.Contains(released, want) {
					t.Errorf("the devices got %q, want %q among it", released, want)
				}
			}
		})
	}
}

func TestClosingASessionReleasesWhatItHolds(t *testing.T) {
	r, sink := remoteRig(t, nil)
	serveDialogs(t, r, true)
	r.remoteStart(t, Vardict{})
	r.notify(t, "NotifyKeyboardKeycode", int32(evdev.KeyLeftCtrl), uint32(1))
	r.notify(t, "NotifyKeyboardKeycode", int32(evdev.KeyA), uint32(1))
	r.notify(t, "NotifyKeyboardKeycode", int32(evdev.KeyA), uint32(0))
	r.notify(t, "NotifyPointerButton", int32(evdev.BTNLeft), uint32(1))
	sink.events.Store(nil)
	r.closeSession(t, sessA)
	want := []string{sprint("key", evdev.KeyLeftCtrl, false), sprint("button", evdev.BTNLeft, false)}
	if got := sink.events.Load(); !slices.Equal(got, want) || !sink.closed.Load() {
		t.Errorf("closing sent %q, devices closed %v, want %q before they close", got, sink.closed.Load(), want)
	}
}

func TestInputLostOnReplacedDevicesLeavesTheSession(t *testing.T) {
	r, sink := remoteRig(t, nil)
	serveDialogs(t, r, true)
	r.remoteStart(t, Vardict{})
	s, _, err := r.backend.remote.input(sessA)
	if err != nil {
		t.Fatal(err)
	}
	r.backend.remote.inputLost(s, &remoteInput{sink: &fakeSink{}}, errSinkGone)
	r.notify(t, "NotifyPointerMotion", 1.0, 1.0)
	if sink.closed.Load() {
		t.Error("the session's own devices were closed")
	}
}

// Input reaches the devices in the order it was sent even when the
// sender does not wait for replies, as xdg-desktop-portal forwards it:
// a button and a scroll sent after an absolute motion whose layout
// query is slow do not overtake it.
func TestRemoteInputKeepsItsOrder(t *testing.T) {
	r, sink, starts := remoteRigStarts(t, nil, false)
	serveDialogs(t, r, true)
	r.startSharing(t, "/screen:DP-2", Vardict{})
	starts.slowOutputs.Store(100 * time.Millisecond)
	send := func(method string, args ...any) {
		r.obj.Go(RemoteDesktopIface+"."+method, dbus.FlagNoReplyExpected, nil, append([]any{sessA, Vardict{}}, args...)...)
	}
	send("NotifyPointerMotionAbsolute", uint32(40), 0.0, 0.0)
	send("NotifyPointerButton", int32(evdev.BTNLeft), uint32(1))
	send("NotifyPointerAxis", 0.0, 3.0)
	want := []string{"abs 327680 0 819200 276480", "button 272 true", "axis finger 0 3"}
	waittest.Until(t, func() bool { return len(sink.events.Load()) >= len(want) }, "the sink to receive the input")
	if got := sink.events.Load(); !slices.Equal(got, want) {
		t.Errorf("input = %q, want %q", got, want)
	}
}

// The input methods run in order, and only they: Start waits on the
// user, so ordering it would hold every session's input behind it.
func TestOnlyInputMethodsAreOrdered(t *testing.T) {
	got := inputMethods()
	for _, m := range []string{"NotifyPointerMotion", "NotifyPointerMotionAbsolute", "NotifyPointerButton", "NotifyPointerAxis", "NotifyPointerAxisDiscrete", "NotifyKeyboardKeycode", "NotifyKeyboardKeysym", "NotifyTouchDown", "NotifyTouchMotion", "NotifyTouchUp"} {
		if !slices.Contains(got, m) {
			t.Errorf("%s is not ordered", m)
		}
	}
	for _, m := range []string{"CreateSession", "SelectDevices", "Start"} {
		if slices.Contains(got, m) {
			t.Errorf("%s is ordered", m)
		}
	}
}

// The consent reads as one sentence whatever a session asks for.
func TestTheRemoteConsentReadsAsASentence(t *testing.T) {
	const devices = deviceKeyboard | devicePointer | deviceTouchscreen
	for _, tc := range []struct {
		types              uint32
		sharing, clipboard bool
		want               string
	}{
		{deviceKeyboard, false, false, "It asks to control your keyboard."},
		{deviceKeyboard | devicePointer, false, false, "It asks to control your keyboard and your pointer."},
		{devices, true, false, "It asks to control your keyboard, your pointer and your touchscreen and to see your screen."},
		{devicePointer, true, true, "It asks to control your pointer, to see your screen and to use your clipboard."},
		{0, true, false, "It asks to see your screen."},
		{0, false, false, "It asks for a remote desktop session with no devices."},
	} {
		if got := isolates.Replace(remoteConsentBody(tc.types, tc.sharing, tc.clipboard)); got != tc.want {
			t.Errorf("devices %#x, screen %v, clipboard %v: %q, want %q", tc.types, tc.sharing, tc.clipboard, got, tc.want)
		}
	}
}

// isolates drops the marks that set a variable of a message apart.
var isolates = strings.NewReplacer("\u2068", "", "\u2069", "")

// A compositor that takes touch offers the touchscreen; a granted
// session's touches land in the layout as absolute motion does, each
// slot on a virtual point of its own, and a point not down moves and
// lifts nothing.
func TestRemoteDesktopTouch(t *testing.T) {
	plain, _ := remoteRig(t, nil)
	if v, err := plain.obj.GetProperty(RemoteDesktopIface + ".AvailableDeviceTypes"); err != nil || v.Value() != uint32(3) {
		t.Errorf("AvailableDeviceTypes without touch = %v, %v", v, err)
	}
	r, sink := touchRig(t)
	if v, err := r.obj.GetProperty(RemoteDesktopIface + ".AvailableDeviceTypes"); err != nil || v.Value() != uint32(7) {
		t.Errorf("AvailableDeviceTypes with touch = %v, %v", v, err)
	}
	d := serveDialogs(t, r, true)
	res := r.startSharing(t, "/screen:DP-2;window:w1", Vardict{})
	if res["devices"].Value() != uint32(7) || !sink.touch.Load() {
		t.Fatalf("Start = %v, touchscreen dialed %v", res, sink.touch.Load())
	}
	if body := d.asked.Load()[0].(portaldialogs.AccessRequest).Body; body != remoteConsentBody(deviceKeyboard|devicePointer|deviceTouchscreen, true, false) {
		t.Errorf("consent body %q", body)
	}
	r.notify(t, "NotifyTouchDown", uint32(40), uint32(3), 10.0, 20.0)
	r.notify(t, "NotifyTouchDown", uint32(40), uint32(5), 1920.0, 2000.0)
	r.notify(t, "NotifyTouchDown", uint32(40), uint32(3), 50.0, 50.0)
	r.notify(t, "NotifyTouchMotion", uint32(40), uint32(3), 30.0, 40.0)
	r.notify(t, "NotifyTouchUp", uint32(3))
	r.notify(t, "NotifyTouchUp", uint32(3))
	r.notify(t, "NotifyTouchMotion", uint32(40), uint32(3), 1.0, 1.0)
	r.notify(t, "NotifyTouchDown", uint32(40), uint32(9), 0.0, 0.0)
	if err := r.notifyErr("NotifyTouchDown", uint32(41), uint32(1), 1.0, 1.0); err == nil {
		t.Error("a window stream, whose place is unknown, took a touch")
	}
	want := []string{
		"touch down 0 330240 5120 819200 276480",
		"touch down 1 819200 276480 819200 276480",
		"touch motion 0 335360 10240 819200 276480",
		"touch up 0",
		"touch down 0 327680 0 819200 276480",
	}
	if got := sink.events.Load(); !slices.Equal(got, want) {
		t.Errorf("touch =\n%q\nwant\n%q", got, want)
	}
	_, in, err := r.backend.remote.input(sessA)
	if err != nil {
		t.Fatal(err)
	}
	sink.events.Store(nil)
	eisInput{in: in, box: image.Rect(0, 0, 3200, 1080)}.TouchCancel(1)
	if got := sink.events.Load(); !slices.Equal(got, []string{"touch cancel"}) {
		t.Errorf("an EIS cancel = %q, want every point cancelled", got)
	}
}

// A session granted no touchscreen drops an EIS client's touches, and
// one granted no pointer its absolute motion.
func TestEISDropsUngrantedAbsoluteInput(t *testing.T) {
	sink := &fakeSink{}
	box := image.Rect(0, 0, 3200, 1080)
	eisInput{in: &remoteInput{sink: sink, granted: deviceKeyboard | devicePointer}, box: box}.TouchDown(1, 10, 10)
	eisInput{in: &remoteInput{sink: sink, granted: deviceKeyboard | deviceTouchscreen}, box: box}.MotionAbsolute(10, 10)
	if got := sink.events.Load(); len(got) != 0 {
		t.Errorf("ungranted input reached the devices: %q", got)
	}
	eisInput{in: &remoteInput{sink: sink, granted: devicePointer}, box: box}.MotionAbsolute(1280+960, 540)
	if got := sink.events.Load(); !slices.Equal(got, []string{"abs 573440 138240 819200 276480"}) {
		t.Errorf("absolute motion to DP-2's centre = %q", got)
	}
}

// Every stream carries its pipewire-serial; a monitor stream carries a
// mapping_id, and the session's EIS regions are one per monitor stream
// with that id, placed in the layout at its output's scale. A window
// stream carries no mapping_id and gets no region.
func TestStreamsPairWithTheirEISRegions(t *testing.T) {
	r, _ := touchRig(t)
	serveDialogs(t, r, true)
	res := r.startSharing(t, "/screen:DP-2;region:DP-1@10,20,300,200;window:w1", Vardict{})
	streams := castStreams(t, res)
	if len(streams) != 3 {
		t.Fatalf("streams = %+v", streams)
	}
	var mappings []string
	for _, st := range streams {
		if st.Props["pipewire-serial"].Value() != uint64(st.Node)+fakeSerialOffset {
			t.Errorf("stream %d: pipewire-serial %v, want its node's serial %d", st.Node, st.Props["pipewire-serial"], uint64(st.Node)+fakeSerialOffset)
		}
		id, has := st.Props["mapping_id"]
		if st.Props["source_type"].Value() == sourceWindow {
			if has {
				t.Errorf("window stream %d has mapping_id %v", st.Node, id)
			}
			continue
		}
		if want := strconv.FormatUint(uint64(st.Node)+fakeSerialOffset, 10); !has || id.Value() != want {
			t.Errorf("stream %d: mapping_id %v, want %q", st.Node, id, want)
		}
		mappings = append(mappings, id.Value().(string))
	}
	s, _ := r.backend.sessions.get(sessA)
	box, regions, err := r.backend.remote.eisRegions(s)
	if err != nil {
		t.Fatal(err)
	}
	want := []eis.Region{
		{X: 1280, Y: 0, Width: 1920, Height: 1080, Scale: 1, MappingID: mappings[0]},
		{X: 10, Y: 20, Width: 300, Height: 200, Scale: 2, MappingID: mappings[1]},
	}
	if box != image.Rect(0, 0, 3200, 1080) || !slices.Equal(regions, want) {
		t.Errorf("EIS layout %v regions %+v, want %+v", box, regions, want)
	}
}

// A libei client on the session's EIS socket sees one absolute region
// per monitor stream, carrying the stream's mapping_id, and none for a
// window stream; absolute motion to the centre of DP-2's region lands
// the pointer at DP-2's centre in the layout, and a touch inside it
// reaches the touchscreen.
func TestLibeiSeesARegionPerMonitorStream(t *testing.T) {
	l := eistest.Load(t)
	r, sink := touchRig(t)
	serveDialogs(t, r, true)
	streams := castStreams(t, r.startSharing(t, "/screen:DP-2;window:w1", Vardict{}))
	mapping, _ := streams[0].Props["mapping_id"].Value().(string)
	var fd dbus.UnixFD
	if err := r.obj.Call(RemoteDesktopIface+".ConnectToEIS", 0, sessA, "org.app", Vardict{}).Store(&fd); err != nil {
		t.Fatal(err)
	}
	sink.events.Store(nil)
	got := l.Drive(t, int(fd), "lys-shell-test", []uintptr{eistest.CapAbsolute, eistest.CapTouch}, 2, 5*time.Second, func(d eistest.Device) {
		d.Start()
		if d.Has(eistest.CapAbsolute) {
			d.MotionAbsolute(1280+960, 540)
		}
		if d.Has(eistest.CapTouch) {
			d.Touch(1300, 10, 1310, 20)
		}
		d.Frame()
		d.Stop()
	})
	want := []eistest.Region{{X: 1280, Y: 0, Width: 1920, Height: 1080, MappingID: mapping}}
	if len(got.Devices) != 2 {
		t.Fatalf("devices %q resumed, want an absolute pointer and a touchscreen", got.Devices)
	}
	for _, dev := range got.Devices {
		if !slices.Equal(got.Regions[dev], want) {
			t.Errorf("%s regions %+v, want %+v", dev, got.Regions[dev], want)
		}
	}
	events := []string{
		"abs 573440 138240 819200 276480",
		"touch down 0 332800 2560 819200 276480",
		"touch motion 0 335360 5120 819200 276480",
		"touch up 0",
	}
	waittest.Until(t, func() bool { return len(sink.events.Load()) >= len(events) }, "the sink to receive the replayed input")
	if got := sink.events.Load(); !slices.Equal(got, events) {
		t.Errorf("replayed %q, want %q", got, events)
	}
}
