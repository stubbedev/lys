package harness

import (
	"errors"
	"image"
	"os"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	cksi "github.com/stubbedev/lys/wm/internal/protocol/client/keyboardshortcutsinhibit"
	cle "github.com/stubbedev/lys/wm/internal/protocol/client/lysescape"
	cvk "github.com/stubbedev/lys/wm/internal/protocol/client/virtualkeyboard"
	cw "github.com/stubbedev/lys/wm/internal/protocol/client/wayland"
	cwlr "github.com/stubbedev/lys/wm/internal/protocol/client/wlrlayershell"
	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/testenv"
)

type escapeEvents struct{ log testclient.Log }

func (e *escapeEvents) Pressed(*cle.LysEscapeArmV1) error { return e.log.Note("pressed") }

type escapeArmer struct {
	t   *testing.T
	c   *testclient.Client
	mgr *cle.LysEscapeManagerV1
}

func escapeClient(t *testing.T, h *Harness) *escapeArmer {
	t.Helper()
	return armerOn(t, testclient.Connect(t, h.Socket()))
}

func armerOn(t *testing.T, c *testclient.Client) *escapeArmer {
	t.Helper()
	mgr, err := cle.NewLysEscapeManagerV1(c.Display, 1)
	if err != nil {
		t.Fatal(err)
	}
	c.Bind(mgr)
	return &escapeArmer{t: t, c: c, mgr: mgr}
}

func (a *escapeArmer) arm() (*cle.LysEscapeArmV1, *escapeEvents) {
	a.t.Helper()
	ev := &escapeEvents{}
	arm, err := a.mgr.Arm(ev)
	if err != nil {
		a.t.Fatal(err)
	}
	a.c.Sync()
	return arm, ev
}

func (a *escapeArmer) fired(ev *escapeEvents) {
	a.t.Helper()
	a.c.DispatchUntil("the escape arm firing", func() bool { return slices.Contains(ev.log, "pressed") })
}

func (a *escapeArmer) neverFired(ev *escapeEvents) {
	a.t.Helper()
	a.c.Sync()
	if len(ev.log) != 0 {
		a.t.Fatalf("the arm fired: %q", ev.log)
	}
}

func (r *inputRig) focused() {
	r.t.Helper()
	r.expect("kb_enter win", "enter win 80,50", "frame")
}

func (r *inputRig) escapeReachesTheWindow() {
	r.t.Helper()
	r.h.tap(evdev.KeyEsc)
	r.expect("key 1 1", "key 1 0")
}

func (r *inputRig) nothingLeakedBeforeASentinel() {
	r.t.Helper()
	r.h.tap(evdev.KeyA)
	r.expect("key 30 1", "key 30 0")
}

func TestAnArmTakesOneEscapeAndItsRelease(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	a := escapeClient(t, r.h)
	_, ev := a.arm()

	r.h.tap(evdev.KeyEsc)
	a.fired(ev)
	r.nothingLeakedBeforeASentinel()

	r.escapeReachesTheWindow()
	a.c.Sync()
	if len(ev.log) != 1 {
		t.Fatalf("a spent arm fired again: %q", ev.log)
	}
}

func TestEscapeReachesTheWindowWithoutAnArm(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	r.escapeReachesTheWindow()

	a := escapeClient(t, r.h)
	arm, ev := a.arm()
	if err := arm.Destroy(); err != nil {
		t.Fatal(err)
	}
	a.c.Sync()
	r.escapeReachesTheWindow()
	a.neverFired(ev)
}

func TestOtherKeysPassAnArm(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	a := escapeClient(t, r.h)
	_, ev := a.arm()
	r.nothingLeakedBeforeASentinel()
	a.neverFired(ev)
}

func TestAModifiedEscapeReachesTheWindow(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	a := escapeClient(t, r.h)
	_, ev := a.arm()
	r.h.key(evdev.KeyLeftShift, true)
	r.h.tap(evdev.KeyEsc)
	r.h.key(evdev.KeyLeftShift, false)
	r.expect("key 42 1", "key 1 1", "key 1 0", "key 42 0")
	a.neverFired(ev)
}

func TestADisarmDuringThePressKeepsTheReleaseFromTheWindow(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	a := escapeClient(t, r.h)
	arm, ev := a.arm()
	r.h.key(evdev.KeyEsc, true)
	a.fired(ev)
	if err := arm.Destroy(); err != nil {
		t.Fatal(err)
	}
	a.c.Sync()
	r.h.key(evdev.KeyEsc, false)
	r.nothingLeakedBeforeASentinel()
}

func TestATakenEscapeHeldAcrossAModifierStaysTaken(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	a := escapeClient(t, r.h)
	_, ev := a.arm()
	r.h.key(evdev.KeyEsc, true)
	a.fired(ev)
	r.h.key(evdev.KeyLeftShift, true)
	r.h.key(evdev.KeyEsc, false)
	r.h.key(evdev.KeyLeftShift, false)
	r.expect("key 42 1", "key 42 0")
	r.nothingLeakedBeforeASentinel()
}

func TestAPressRepeatedWhileTakenStaysTaken(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	a := escapeClient(t, r.h)
	_, first := a.arm()
	r.h.key(evdev.KeyEsc, true)
	a.fired(first)
	_, second := a.arm()
	r.h.key(evdev.KeyEsc, true)
	r.h.key(evdev.KeyEsc, false)
	r.nothingLeakedBeforeASentinel()
	a.neverFired(second)
}

func TestAKeyTheWindowSawDownIsNotTakenByALaterArm(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	r.h.key(evdev.KeyEsc, true)
	r.expect("key 1 1")
	a := escapeClient(t, r.h)
	_, ev := a.arm()
	r.h.key(evdev.KeyEsc, true)
	r.h.key(evdev.KeyEsc, false)
	r.expect("key 1 0")
	a.neverFired(ev)
}

func TestTheArmDiesWithItsClient(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	a := escapeClient(t, r.h)
	a.arm()
	w := a.c.Window("armer", testclient.Fill(0x10, 0x20, 0x30))
	w.AwaitMapped("the armer's window to map")
	r.c.DispatchUntil("the armer focused", func() bool { return slices.Contains(r.in.Log, "kb_leave win") })
	if err := a.c.Display.Close(); err != nil {
		t.Fatal(err)
	}
	kbEnters := func() int {
		n := 0
		for _, e := range r.in.Log {
			if e == "kb_enter win" {
				n++
			}
		}
		return n
	}
	r.c.DispatchUntil("the keyboard back on the window", func() bool { return kbEnters() == 2 })
	r.h.tap(evdev.KeyEsc)
	r.c.DispatchUntil("Escape at the window", func() bool { return slices.Contains(r.in.Log, "key 1 0") })
}

func TestTheNewestArmTakesThePress(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	older, newer := escapeClient(t, r.h), escapeClient(t, r.h)
	_, oldEv := older.arm()
	_, newEv := newer.arm()
	r.h.tap(evdev.KeyEsc)
	newer.fired(newEv)
	older.neverFired(oldEv)
	r.nothingLeakedBeforeASentinel()
	r.h.tap(evdev.KeyEsc)
	older.fired(oldEv)
	r.nothingLeakedBeforeASentinel()
}

func TestABindOnEscapeWinsOverAnArm(t *testing.T) {
	t.Parallel()
	h := StartWith(t, withBinds(t, bindSpec{chord: "Escape", action: "workspace 2"}), small)
	r := inputOn(t, h)
	r.focused()
	a := escapeClient(t, h)
	_, ev := a.arm()
	h.tap(evdev.KeyEsc)
	h.Eventually("the bind ran", showingWorkspace(2))
	a.neverFired(ev)
}

func TestAnArmGivesWayToTheSessionLock(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	a := escapeClient(t, r.h)
	_, ev := a.arm()
	l := lockSession(t, r.h)
	l.seen("locked")
	l.cover(image.Pt(160, 100), 0xff, 0, 0)
	l.c.DispatchUntil("the keyboard on the lock surface", func() bool { return slices.Contains(l.in.Log, "kb_enter lock") })
	r.h.tap(evdev.KeyEsc)
	l.c.DispatchUntil("Escape at the lock", func() bool { return slices.Contains(l.in.Log, "key 1 0") })
	if !slices.Contains(l.in.Log, "key 1 1") {
		t.Fatalf("the lock surface saw %q", l.in.Log)
	}
	a.neverFired(ev)
}

func TestAnArmGivesWayToAnExclusiveLayer(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	a := escapeClient(t, r.h)
	_, ev := a.arm()
	c := testclient.Connect(t, r.h.Socket())
	_, in := c.Seat()
	launcher := c.Layer(testclient.LayerSpec{
		Layer:         cwlr.ZwlrLayerShellV1LayerOverlay,
		Size:          image.Pt(60, 30),
		Interactivity: cwlr.ZwlrLayerSurfaceV1KeyboardInteractivityExclusive,
	}, testclient.Fill(0x10, 0x20, 0x30))
	in.Name(launcher.Surface, "launcher")
	c.DispatchUntil("the launcher focused", func() bool { return slices.Contains(in.Log, "kb_enter launcher") })
	r.h.tap(evdev.KeyEsc)
	c.DispatchUntil("Escape at the launcher", func() bool { return slices.Contains(in.Log, "key 1 0") })
	a.neverFired(ev)
}

func TestAnArmGivesWayToAPopupGrab(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	r.moveOn(0, 70, 40)
	r.expect("motion 70,40", "frame")
	r.click()
	r.expect("button 272 1", "frame", "button 272 0", "frame")
	menu := r.c.Popup(r.w, menuAt(image.Pt(70, 40), image.Pt(40, 30)), &testclient.Grab{Seat: r.seat, Serial: r.in.Press}, testclient.Fill(0x80, 0x80, 0x80))
	r.in.Name(menu.Surface, "menu")
	menu.AwaitMapped("the menu to map")
	r.expect("kb_leave win", "kb_enter menu")
	a := escapeClient(t, r.h)
	_, ev := a.arm()
	r.escapeReachesTheWindow()
	a.neverFired(ev)
}

func TestAnArmGivesWayToAnInputMethodGrab(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	ty := typing(t, h, "editor")
	until(t, ty.c, "the focused text input entered", &ty.log.log, "enter")
	a := escapeClient(t, h)
	_, ev := a.arm()
	m := inputMethod(t, h)
	grab := &grabLog{}
	if _, err := m.im.GrabKeyboard(grab); err != nil {
		t.Fatal(err)
	}
	m.c.DispatchUntil("the grab's keymap", func() bool { return grab.keymap != 0 })
	h.tap(evdev.KeyEsc)
	m.c.DispatchUntil("the grabbed Escape", func() bool { return len(grab.log) == 2 })
	a.neverFired(ev)
}

func TestAnArmGivesWayToAShortcutsInhibitor(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	mgr, err := cksi.NewZwpKeyboardShortcutsInhibitManagerV1(r.c.Display, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.c.Bind(mgr)
	l := &constraintLog{}
	if _, err := mgr.InhibitShortcuts(l, r.w.Surface, r.seat); err != nil {
		t.Fatal(err)
	}
	r.await(l, "active")
	a := escapeClient(t, r.h)
	_, ev := a.arm()
	r.escapeReachesTheWindow()
	a.neverFired(ev)
}

func TestAnArmedClientHoldingTheKeyboardGetsEscapeAsAKey(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	a := armerOn(t, r.c)
	_, ev := a.arm()
	r.escapeReachesTheWindow()
	a.neverFired(ev)
}

func TestAnArmFiresWithNothingFocused(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	a := escapeClient(t, h)
	_, ev := a.arm()
	h.tap(evdev.KeyEsc)
	a.fired(ev)
}

func virtualKeyboardWith(t *testing.T, c *testclient.Client, text string) *cvk.ZwpVirtualKeyboardV1 {
	t.Helper()
	seat, _ := c.Seat()
	mgr, err := cvk.NewZwpVirtualKeyboardManagerV1(c.Display, 1)
	if err != nil {
		t.Fatal(err)
	}
	c.Bind(mgr)
	kb, err := mgr.CreateVirtualKeyboard(seat)
	if err != nil {
		t.Fatal(err)
	}
	fd, err := unix.MemfdCreate("keymap", unix.MFD_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	f := os.NewFile(uintptr(fd), "keymap")
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(text + "\x00"); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(kb.Keymap(uint32(cw.WlKeyboardKeymapFormatXkbV1), fd, uint32(len(text)+1)), c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	return kb
}

func virtualTap(t *testing.T, c *testclient.Client, kb *cvk.ZwpVirtualKeyboardV1, code uint32) {
	t.Helper()
	if err := errors.Join(kb.Key(1, code, uint32(cw.WlKeyboardKeyStatePressed)), kb.Key(2, code, uint32(cw.WlKeyboardKeyStateReleased)), c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
}

func TestAnArmTakesEscapeFromAVirtualKeyboard(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	typist := testclient.Connect(t, r.h.Socket())
	kb := virtualKeyboardWith(t, typist, testenv.Keymap(t).Text())
	a := escapeClient(t, r.h)
	_, ev := a.arm()

	virtualTap(t, typist, kb, evdev.KeyEsc)
	a.fired(ev)
	virtualTap(t, typist, kb, evdev.KeyA)
	r.expect("key 30 1", "key 30 0")

	virtualTap(t, typist, kb, evdev.KeyEsc)
	r.expect("key 1 1", "key 1 0")
}

func TestAVirtualModifiedEscapeReachesTheWindow(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	typist := testclient.Connect(t, r.h.Socket())
	kb := virtualKeyboardWith(t, typist, testenv.Keymap(t).Text())
	a := escapeClient(t, r.h)
	_, ev := a.arm()
	shift, err := testenv.Keymap(t).ModMask("Shift")
	if err != nil {
		t.Fatal(err)
	}
	if err := kb.Modifiers(shift, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	virtualTap(t, typist, kb, evdev.KeyEsc)
	r.expect("key 1 1", "key 1 0")
	a.neverFired(ev)
}

func TestAVirtualKeymapDecidesWhatIsEscape(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	remapped := strings.ReplaceAll(testenv.Keymap(t).Text(), "[ 0xff1b ]", "[ a ]")
	typist := testclient.Connect(t, r.h.Socket())
	kb := virtualKeyboardWith(t, typist, remapped)
	a := escapeClient(t, r.h)
	_, ev := a.arm()
	virtualTap(t, typist, kb, evdev.KeyEsc)
	r.expect("key 1 1", "key 1 0")
	a.neverFired(ev)
}

func TestAnUncompilableVirtualKeymapPassesItsKeys(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	typist := testclient.Connect(t, r.h.Socket())
	kb := virtualKeyboardWith(t, typist, "xkb_keymap {")
	a := escapeClient(t, r.h)
	_, ev := a.arm()
	virtualTap(t, typist, kb, evdev.KeyEsc)
	virtualTap(t, typist, kb, evdev.KeyEsc)
	r.expect("key 1 1", "key 1 0", "key 1 1", "key 1 0")
	a.neverFired(ev)
}

type pressEvents struct{ log testclient.Log }

func (e *pressEvents) Pressed(*cle.LysPressWatchV1) error { return e.log.Note("pressed") }

func (r *inputRig) watchPresses() (*cle.LysPressWatchV1, *pressEvents) {
	r.t.Helper()
	mgr, err := cle.NewLysEscapeManagerV1(r.c.Display, 2)
	if err != nil {
		r.t.Fatal(err)
	}
	r.c.Bind(mgr)
	ev := &pressEvents{}
	w, err := mgr.WatchPresses(ev)
	if err != nil {
		r.t.Fatal(err)
	}
	r.c.Sync()
	return w, ev
}

func (r *inputRig) clickAt(x, y float64) {
	r.inject(func(b *headless.Backend, o *headless.Output) error {
		p := b.Pointer()
		return errors.Join(p.MoveTo(o, x/160, y/100), p.Frame(), p.Button(evdev.BTNLeft, true), p.Frame(), p.Button(evdev.BTNLeft, false), p.Frame())
	})
}

func heardPresses(t *testing.T, c *testclient.Client, ev *pressEvents, want int) {
	t.Helper()
	c.Sync()
	if got := len(ev.log); got != want {
		t.Fatalf("the watch heard %d presses, want %d", got, want)
	}
}

func TestAPressWatchHearsPressesOutsideItsSurfacesAndLeavesThemWhereTheyLand(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	watch, ev := r.watchPresses()

	r.clickAt(40, 50)
	r.expect("motion 40,50", "frame", "button 272 1", "frame", "button 272 0", "frame")
	heardPresses(t, r.c, ev, 1)

	if err := watch.Ignore(r.w.Surface); err != nil {
		t.Fatal(err)
	}
	r.c.Sync()
	r.clickAt(40, 50)
	r.expect("motion 40,50", "frame", "button 272 1", "frame", "button 272 0", "frame")
	heardPresses(t, r.c, ev, 1)

	r.child()
	r.expect("leave win", "enter child 40,50", "frame", "leave child", "enter win 40,50", "frame")
	r.clickAt(120, 50)
	r.expect("leave win", "enter child 40,50", "frame", "button 272 1", "frame", "button 272 0", "frame")
	r.inject(func(b *headless.Backend, o *headless.Output) error {
		return errors.Join(b.Touch().Down(1, o, 0.75, 0.5), b.Touch().Frame(), b.Touch().Up(1), b.Touch().Frame())
	})
	r.expect("down 1 child 40,50", "touch_frame", "up 1", "touch_frame")
	heardPresses(t, r.c, ev, 1)

	if err := watch.Destroy(); err != nil {
		t.Fatal(err)
	}
	r.c.Sync()
	r.inject(func(b *headless.Backend, o *headless.Output) error {
		return errors.Join(b.Touch().Down(1, o, 0.25, 0.5), b.Touch().Frame(), b.Touch().Up(1), b.Touch().Frame())
	})
	r.expect("down 1 win 40,50", "touch_frame", "up 1", "touch_frame")
	heardPresses(t, r.c, ev, 1)
}

func TestAPressWatchHearsATouchOutsideItsSurfaces(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	_, ev := r.watchPresses()
	r.inject(func(b *headless.Backend, o *headless.Output) error {
		return errors.Join(b.Touch().Down(1, o, 0.25, 0.5), b.Touch().Frame(), b.Touch().Up(1), b.Touch().Frame())
	})
	r.expect("down 1 win 40,50", "touch_frame", "up 1", "touch_frame")
	heardPresses(t, r.c, ev, 1)
}
