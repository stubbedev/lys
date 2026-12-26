package harness

import (
	"errors"
	"image"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	cvk "github.com/stubbedev/lys/wm/internal/protocol/client/virtualkeyboard"
	cw "github.com/stubbedev/lys/wm/internal/protocol/client/wayland"
	cvp "github.com/stubbedev/lys/wm/internal/protocol/client/wlrvirtualpointer"
	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/testenv"
)

func (r *inputRig) nothingMore(what string) {
	r.t.Helper()
	r.c.Sync()
	if got := r.in.Log[r.seen:]; len(got) != 0 {
		r.t.Fatalf("%s sent the window %q, want nothing", what, got)
	}
}

type virtualKeys struct {
	t  *testing.T
	c  *testclient.Client
	kb *cvk.ZwpVirtualKeyboardV1
}

func virtualKeysOn(t *testing.T, c *testclient.Client) *virtualKeys {
	t.Helper()
	return &virtualKeys{t: t, c: c, kb: virtualKeyboardWith(t, c, testenv.Keymap(t).Text()+"\n")}
}

func newVirtualKeys(t *testing.T, h *Harness) *virtualKeys {
	t.Helper()
	return virtualKeysOn(t, testclient.Connect(t, h.Socket()))
}

func (v *virtualKeys) send(errs ...error) {
	v.t.Helper()
	if err := errors.Join(errors.Join(errs...), v.c.Display.Flush()); err != nil {
		v.t.Fatal(err)
	}
}

func (v *virtualKeys) key(code uint32, state cw.WlKeyboardKeyState) {
	v.t.Helper()
	v.send(v.kb.Key(1, code, uint32(state)))
}

func (v *virtualKeys) destroy() {
	v.t.Helper()
	v.send(v.kb.Destroy())
	v.c.Sync()
}

type virtualButtons struct {
	t  *testing.T
	c  *testclient.Client
	vp *cvp.ZwlrVirtualPointerV1
}

func newVirtualButtons(t *testing.T, h *Harness) *virtualButtons {
	t.Helper()
	c := testclient.Connect(t, h.Socket())
	seat, _ := c.Seat()
	mgr, err := cvp.NewZwlrVirtualPointerManagerV1(c.Display, 2)
	if err != nil {
		t.Fatal(err)
	}
	c.Bind(mgr)
	vp, err := mgr.CreateVirtualPointer(seat)
	if err != nil {
		t.Fatal(err)
	}
	return &virtualButtons{t: t, c: c, vp: vp}
}

func (v *virtualButtons) button(code uint32, state cw.WlPointerButtonState) {
	v.t.Helper()
	if err := errors.Join(v.vp.Button(1, code, state), v.vp.Frame()); err != nil {
		v.t.Fatal(err)
	}
	v.c.Sync()
}

func (v *virtualButtons) destroy() {
	v.t.Helper()
	if err := v.vp.Destroy(); err != nil {
		v.t.Fatal(err)
	}
	v.c.Sync()
}

func TestAVirtualKeyboardThatLeavesReleasesWhatItHolds(t *testing.T) {
	t.Parallel()
	for name, leave := range map[string]func(*virtualKeys) error{
		"destroyed":    func(v *virtualKeys) error { return errors.Join(v.kb.Destroy(), v.c.Display.Flush()) },
		"disconnected": func(v *virtualKeys) error { return v.c.Display.Close() },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := startInput(t)
			r.focused()
			real := r.in.KeymapSize
			shift, err := testenv.Keymap(t).ModMask("Shift")
			if err != nil {
				t.Fatal(err)
			}
			v := newVirtualKeys(t, r.h)
			v.key(evdev.KeyLeftShift, cw.WlKeyboardKeyStatePressed)
			v.send(v.kb.Modifiers(shift, 0, 0, 0))
			v.key(evdev.KeyA, cw.WlKeyboardKeyStatePressed)
			v.key(evdev.KeyS, cw.WlKeyboardKeyStatePressed)
			v.key(evdev.KeyS, cw.WlKeyboardKeyStateReleased)
			r.expect("key 42 1", "key 30 1", "key 31 1", "key 31 0")
			r.c.Sync()
			if r.in.Depressed != shift || r.in.KeymapSize == real {
				t.Fatalf("held under modifiers %#x and a %d-byte keymap, want %#x and the virtual keyboard's own", r.in.Depressed, r.in.KeymapSize, shift)
			}

			if err := leave(v); err != nil {
				t.Fatal(err)
			}
			r.expect("key 30 0", "key 42 0")
			r.nothingMore("a virtual keyboard that released what it held")
			if r.in.Depressed != 0 || r.in.KeymapSize != real {
				t.Fatalf("after it left, the window has modifiers %#x and a %d-byte keymap, want none and the seat's %d", r.in.Depressed, r.in.KeymapSize, real)
			}
		})
	}
}

func TestAVirtualKeyboardThatLeavesHoldingOnlyModifiersGivesThemBack(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	real := r.in.KeymapSize
	v := newVirtualKeys(t, r.h)
	v.key(evdev.KeyA, cw.WlKeyboardKeyStatePressed)
	v.key(evdev.KeyA, cw.WlKeyboardKeyStateReleased)
	v.send(v.kb.Modifiers(1, 0, 2, 1))
	r.expect("key 30 1", "key 30 0")
	r.c.DispatchUntil("the modifiers", func() bool { return r.in.Depressed == 1 && r.in.Locked == 2 })
	v.destroy()
	r.nothingMore("a virtual keyboard that held no key")
	if r.in.Depressed != 0 || r.in.Locked != 0 || r.in.KeymapSize != real {
		t.Fatalf("after it left, the window has modifiers %#x, locks %#x and a %d-byte keymap, want none and the seat's %d", r.in.Depressed, r.in.Locked, r.in.KeymapSize, real)
	}
}

func TestAVirtualKeyboardThatHoldsNothingLeavesNoTrace(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	v := newVirtualKeys(t, r.h)
	v.key(evdev.KeyA, cw.WlKeyboardKeyStatePressed)
	v.key(evdev.KeyA, cw.WlKeyboardKeyStateReleased)
	r.expect("key 30 1", "key 30 0")
	keymaps := r.in.Keymaps
	v.destroy()
	r.nothingMore("a virtual keyboard that held nothing")
	if r.in.Keymaps != keymaps {
		t.Fatalf("it left behind %d keymaps, want none before the next key", r.in.Keymaps-keymaps)
	}
}

func TestAKeyAnotherDeviceHoldsOutlivesAVirtualKeyboard(t *testing.T) {
	t.Parallel()
	physical := func(r *inputRig, pressed bool) {
		r.t.Helper()
		r.inject(func(b *headless.Backend, _ *headless.Output) error { return b.Keyboard().Key(evdev.KeyA, pressed) })
	}
	for name, hold := range map[string]func(*inputRig) (release func()){
		"a physical keyboard": func(r *inputRig) func() {
			physical(r, true)
			return func() { physical(r, false) }
		},
		"another virtual keyboard": func(r *inputRig) func() {
			other := newVirtualKeys(r.t, r.h)
			other.key(evdev.KeyA, cw.WlKeyboardKeyStatePressed)
			return other.destroy
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := startInput(t)
			r.focused()
			release := hold(r)
			r.expect("key 30 1")
			v := newVirtualKeys(t, r.h)
			v.key(evdev.KeyA, cw.WlKeyboardKeyStatePressed)
			v.key(evdev.KeyS, cw.WlKeyboardKeyStatePressed)
			r.expect("key 30 1", "key 31 1")
			v.destroy()
			r.expect("key 31 0")
			r.nothingMore("a virtual keyboard whose key another device holds")
			release()
			r.expect("key 30 0")
			r.nothingMore("the last holder")
		})
	}
}

func TestAKeyAlreadyLetGoIsNotReleasedAgain(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	v := newVirtualKeys(t, r.h)
	v.key(evdev.KeyA, cw.WlKeyboardKeyStatePressed)
	r.expect("key 30 1")
	r.h.tap(evdev.KeyA)
	r.expect("key 30 1", "key 30 0")
	v.destroy()
	r.nothingMore("a virtual keyboard whose key a physical one let go")
}

func TestAWindowFocusedAfterAVirtualPressGetsNoRelease(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	v := newVirtualKeys(t, r.h)
	v.key(evdev.KeyA, cw.WlKeyboardKeyStatePressed)
	r.expect("key 30 1")
	next := inputOn(t, r.h)
	r.c.DispatchUntil("the first window losing the keyboard", func() bool { return slices.Contains(r.in.Log, "kb_leave win") })
	next.c.DispatchUntil("the second window getting the keyboard", func() bool { return slices.Contains(next.in.Log, "kb_enter win") })
	v.destroy()
	r.c.Sync()
	next.c.Sync()
	for name, in := range map[string]*testclient.Input{"left": r.in, "entered": next.in} {
		if slices.Contains(in.Log, "key 30 0") {
			t.Errorf("the window the keyboard %s got a release for a key it does not hold: %q", name, in.Log)
		}
	}
}

func TestAnInputMethodThatDiesMidKeyLetsTheKeyGo(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	ty := typing(t, h, "editor")
	until(t, ty.c, "the focused text input entered", &ty.log.log, "enter")
	m := inputMethod(t, h)
	grab := &grabLog{}
	if _, err := m.im.GrabKeyboard(grab); err != nil {
		t.Fatal(err)
	}
	m.c.DispatchUntil("the grab's keymap", func() bool { return grab.keymap != 0 })
	replay := virtualKeysOn(t, m.c)
	h.key(evdev.KeyA, true)
	m.c.DispatchUntil("the grabbed key", func() bool { return slices.Contains(grab.log, "key 30 1") })
	replay.key(evdev.KeyA, cw.WlKeyboardKeyStatePressed)
	ty.c.DispatchUntil("the replayed key", func() bool { return slices.Contains(ty.in.Log, "key 30 1") })
	if err := m.c.Display.Close(); err != nil {
		t.Fatal(err)
	}
	ty.c.DispatchUntil("the release of the replayed key", func() bool { return slices.Contains(ty.in.Log, "key 30 0") })

	h.key(evdev.KeyA, false)
	h.tap(evdev.KeyB)
	ty.c.DispatchUntil("a key without the input method", func() bool { return slices.Contains(ty.in.Log, "key 48 0") })
	var keys []string
	for _, e := range ty.in.Log {
		if e == "key 30 1" || e == "key 30 0" {
			keys = append(keys, e)
		}
	}
	if !slices.Equal(keys, []string{"key 30 1", "key 30 0"}) {
		t.Fatalf("the editor saw %q, want the key pressed and released once", keys)
	}
}

func TestAVirtualPointerThatLeavesReleasesWhatItHolds(t *testing.T) {
	t.Parallel()
	for name, leave := range map[string]func(*virtualButtons) error{
		"destroyed":    func(v *virtualButtons) error { return errors.Join(v.vp.Destroy(), v.c.Display.Flush()) },
		"disconnected": func(v *virtualButtons) error { return v.c.Display.Close() },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := startInput(t)
			r.focused()
			v := newVirtualButtons(t, r.h)
			v.button(evdev.BTNLeft, cw.WlPointerButtonStatePressed)
			v.button(evdev.BTNRight, cw.WlPointerButtonStatePressed)
			v.button(evdev.BTNMiddle, cw.WlPointerButtonStatePressed)
			v.button(evdev.BTNMiddle, cw.WlPointerButtonStateReleased)
			r.expect("button 272 1", "frame", "button 273 1", "frame", "button 274 1", "frame", "button 274 0", "frame")
			if err := leave(v); err != nil {
				t.Fatal(err)
			}
			r.expect("button 273 0", "button 272 0", "frame")
			r.nothingMore("a virtual pointer that released what it held")
		})
	}
}

func TestAVirtualPointerThatHoldsNothingLeavesNoTrace(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	v := newVirtualButtons(t, r.h)
	v.button(evdev.BTNLeft, cw.WlPointerButtonStatePressed)
	v.button(evdev.BTNLeft, cw.WlPointerButtonStateReleased)
	r.expect("button 272 1", "frame", "button 272 0", "frame")
	v.destroy()
	r.nothingMore("a virtual pointer that held nothing")
}

func TestAButtonAnotherDeviceHoldsOutlivesAVirtualPointer(t *testing.T) {
	t.Parallel()
	for name, hold := range map[string]func(*inputRig) (release func()){
		"a physical pointer": func(r *inputRig) func() {
			r.h.button(true)
			return func() { r.h.button(false) }
		},
		"another virtual pointer": func(r *inputRig) func() {
			other := newVirtualButtons(r.t, r.h)
			other.button(evdev.BTNLeft, cw.WlPointerButtonStatePressed)
			return other.destroy
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := startInput(t)
			r.focused()
			release := hold(r)
			r.expect("button 272 1", "frame")
			v := newVirtualButtons(t, r.h)
			v.button(evdev.BTNLeft, cw.WlPointerButtonStatePressed)
			r.expect("frame")
			v.destroy()
			r.nothingMore("a virtual pointer whose button another device holds")
			release()
			r.expect("button 272 0", "frame")
			r.nothingMore("the last holder")
		})
	}
}

func TestAButtonAlreadyLetGoIsNotReleasedAgain(t *testing.T) {
	t.Parallel()
	r := startInput(t)
	r.focused()
	v := newVirtualButtons(t, r.h)
	v.button(evdev.BTNLeft, cw.WlPointerButtonStatePressed)
	r.h.button(false)
	r.expect("button 272 1", "frame", "button 272 0", "frame")
	v.destroy()
	r.nothingMore("a virtual pointer whose button a physical one let go")
}

func TestAWindowMoveEndsWithTheVirtualPointerThatHeldIt(t *testing.T) {
	t.Parallel()
	h := StartWith(t, clientDragConfig, small)
	c, seat, in, w := floatingClient(t, h, "app", noSetup)
	h.movePointer(image.Pt(50, 40))
	v := newVirtualButtons(t, h)
	before := in.Press
	v.button(evdev.BTNLeft, cw.WlPointerButtonStatePressed)
	c.DispatchUntil("the press", func() bool { return in.Press != before })
	request(t, c, func() error { return w.Toplevel.Move(seat, in.Press) })
	if !h.dragging() {
		t.Fatal("the window is not being moved")
	}
	v.destroy()
	if h.dragging() {
		t.Fatal("the window still follows the pointer after the virtual pointer that held it left")
	}
}
