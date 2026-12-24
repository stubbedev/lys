package wlsession

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/logutil"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/xkb"
)

// findXKBData locates the system xkeyboard-config data directory; tests
// that need a real keymap skip without it.
func findXKBData(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("XKB_DATA_DIR"); p != "" {
		return p
	}
	matches, _ := filepath.Glob("/nix/store/*xkeyboard-config*/share/X11/xkb")
	if len(matches) == 0 {
		matches, _ = filepath.Glob(xkb.LegacyRoot)
	}
	if len(matches) == 0 {
		t.Skip("no xkeyboard-config data found")
	}
	return matches[0]
}

func usKeymap(t *testing.T) *Session {
	t.Helper()
	root := findXKBData(t)
	ctx := xkb.NewContext(mapEnv(map[string]string{xkb.ConfigRootEnv: root}), xkb.OSFiles{})
	km, err := ctx.NewKeymapFromNames(xkb.Names{Layout: "us"})
	if err != nil {
		t.Skip("us keymap unavailable:", err)
	}
	return &Session{xkbContext: ctx, xkbKeymap: km, xkbState: km.NewState()}
}

func TestTheEvdevKeysTypeWhatAUSKeyboardLabelsThem(t *testing.T) {
	s := usKeymap(t)
	for code, want := range map[uint32]xkb.Keysym{
		evdev.KeyEsc:        xkb.KeyEscape,
		evdev.Key1:          xkb.Key1,
		evdev.Key2:          xkb.Key2,
		evdev.Key3:          xkb.Key3,
		evdev.Key4:          xkb.Key4,
		evdev.Key5:          xkb.Key5,
		evdev.Key6:          xkb.Key6,
		evdev.Key7:          xkb.Key7,
		evdev.Key8:          xkb.Key8,
		evdev.Key9:          xkb.Key9,
		evdev.Key0:          xkb.Key0,
		evdev.KeyMinus:      xkb.KeyMinus,
		evdev.KeyEqual:      xkb.KeyEqual,
		evdev.KeyBackspace:  xkb.KeyBackSpace,
		evdev.KeyTab:        xkb.KeyTab,
		evdev.KeyQ:          xkb.Keyq,
		evdev.KeyW:          xkb.Keyw,
		evdev.KeyE:          xkb.Keye,
		evdev.KeyR:          xkb.Keyr,
		evdev.KeyT:          xkb.Keyt,
		evdev.KeyY:          xkb.Keyy,
		evdev.KeyU:          xkb.Keyu,
		evdev.KeyI:          xkb.Keyi,
		evdev.KeyO:          xkb.Keyo,
		evdev.KeyP:          xkb.Keyp,
		evdev.KeyLeftBrace:  xkb.KeyBracketleft,
		evdev.KeyRightBrace: xkb.KeyBracketright,
		evdev.KeyEnter:      xkb.KeyReturn,
		evdev.KeyLeftCtrl:   xkb.KeyControlL,
		evdev.KeyA:          xkb.Keya,
		evdev.KeyS:          xkb.Keys,
		evdev.KeyD:          xkb.Keyd,
		evdev.KeyF:          xkb.Keyf,
		evdev.KeyG:          xkb.Keyg,
		evdev.KeyH:          xkb.Keyh,
		evdev.KeyJ:          xkb.Keyj,
		evdev.KeyK:          xkb.Keyk,
		evdev.KeyL:          xkb.Keyl,
		evdev.KeySemicolon:  xkb.KeySemicolon,
		evdev.KeyApostrophe: xkb.KeyApostrophe,
		evdev.KeyGrave:      xkb.KeyGrave,
		evdev.KeyLeftShift:  xkb.KeyShiftL,
		evdev.KeyBackslash:  xkb.KeyBackslash,
		evdev.KeyZ:          xkb.Keyz,
		evdev.KeyX:          xkb.Keyx,
		evdev.KeyC:          xkb.Keyc,
		evdev.KeyV:          xkb.Keyv,
		evdev.KeyB:          xkb.Keyb,
		evdev.KeyN:          xkb.Keyn,
		evdev.KeyM:          xkb.Keym,
		evdev.KeyComma:      xkb.KeyComma,
		evdev.KeyDot:        xkb.KeyPeriod,
		evdev.KeySlash:      xkb.KeySlash,
		evdev.KeyLeftAlt:    xkb.KeyAltL,
		evdev.KeySpace:      xkb.KeySpace,
		evdev.KeyCapsLock:   xkb.KeyCapsLock,
		evdev.KeyF1:         xkb.KeyF1,
		evdev.KeyF2:         xkb.KeyF2,
		evdev.KeyF3:         xkb.KeyF3,
		evdev.KeyF9:         xkb.KeyF9,
		evdev.KeyNumLock:    xkb.KeyNumLock,
		evdev.KeyScrollLock: xkb.KeyScrollLock,
		evdev.KeyKP1:        xkb.KeyKPEnd,
		evdev.KeyRightAlt:   xkb.KeyAltR,
		evdev.KeyHome:       xkb.KeyHome,
		evdev.KeyUp:         xkb.KeyUp,
		evdev.KeyLeft:       xkb.KeyLeft,
		evdev.KeyRight:      xkb.KeyRight,
		evdev.KeyEnd:        xkb.KeyEnd,
		evdev.KeyDown:       xkb.KeyDown,
		evdev.KeyInsert:     xkb.KeyInsert,
		evdev.KeyDelete:     xkb.KeyDelete,
		evdev.KeyLeftMeta:   xkb.KeySuperL,
	} {
		if got := s.KeySym(code); got != want {
			t.Errorf("evdev code %d is %s, want %s", code, xkb.KeysymGetName(got), xkb.KeysymGetName(want))
		}
	}
}

func TestKeymapTranslation(t *testing.T) {
	s := usKeymap(t)

	t.Run("unshifted a is lowercase", func(t *testing.T) {
		if got := s.KeyUTF8(evdev.KeyA); got != "a" {
			t.Errorf("KeyUTF8 = %q, want a", got)
		}
	})

	t.Run("the shift modifier yields uppercase", func(t *testing.T) {
		if got := s.KeyUTF8(evdev.KeyA); got != "a" {
			t.Fatalf("precondition: %q", got)
		}
		s.HandleKeyboardModifiers(wl.KeyboardModifiersEvent{ModsDepressed: 1})
		if got := s.KeyUTF8(evdev.KeyA); got != "A" {
			t.Errorf("KeyUTF8 with shift = %q, want A", got)
		}
		if s.Mods()&ModShift == 0 {
			t.Error("Mods must report shift after the modifiers event")
		}
	})

	t.Run("arrows produce no text but map to keysyms", func(t *testing.T) {
		if got := s.KeyUTF8(evdev.KeyLeft); got != "" {
			t.Errorf("left arrow produced text %q", got)
		}
		if s.KeySym(evdev.KeyLeft) != xkb.KeyLeft {
			t.Errorf("keysym = %v, want KeyLeft", s.KeySym(evdev.KeyLeft))
		}
	})

	t.Run("without a keymap translation is empty", func(t *testing.T) {
		empty := &Session{}
		if got := empty.KeyUTF8(evdev.KeyA); got != "" {
			t.Errorf("no-keymap text = %q", got)
		}
		if empty.KeySym(evdev.KeyA) != xkb.KeyNoSymbol {
			t.Error("no-keymap keysym must be KeyNoSymbol")
		}
	})
}

const wtypeKeymap = `xkb_keymap {
xkb_keycodes "(unnamed)" {
	minimum = 8;
	maximum = 10;
	<K1> = 9;
	<K2> = 10;
};
xkb_types "(unnamed)" { include "complete" };
xkb_compatibility "(unnamed)" { include "complete" };
xkb_symbols "(unnamed)" {
	key <K1> {[Return]};
	key <K2> {[a]};
};
};
`

const backgroundPatience = 10 * time.Second

func settleBackground(t *testing.T, s *Session) {
	t.Helper()
	if !s.background().Settle(backgroundPatience) {
		t.Fatal("the background goroutine never settled")
	}
	s.runPosted()
}

func deliverKeymap(t *testing.T, s *Session, text string) {
	t.Helper()
	fd, err := unix.MemfdCreate("keymap", unix.MFD_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := unix.Write(fd, append([]byte(text), 0)); err != nil {
		t.Fatal(err)
	}
	s.HandleKeyboardKeymap(wl.KeyboardKeymapEvent{Format: 1, Fd: uintptr(fd), Size: uint32(len(text) + 1)})
	settleBackground(t, s)
}

func TestVirtualKeyboardKeymapWithIncludesTranslates(t *testing.T) {
	s := usKeymap(t)
	deliverKeymap(t, s, wtypeKeymap)
	if got := s.KeySym(evdev.KeyEsc); got != xkb.KeyReturn {
		t.Errorf("keycode 9 (evdev 1, Escape on a real layout) = %v, want Return", got)
	}
	if got := s.KeyUTF8(evdev.Key1); got != "a" {
		t.Errorf("keycode 10 = %q, want a", got)
	}
}

func TestKeymapThatDoesNotCompileLeavesNoKeyTranslated(t *testing.T) {
	s := usKeymap(t)
	if got := s.KeySym(evdev.KeyEsc); got != xkb.KeyEscape {
		t.Fatalf("precondition: evdev 1 = %v, want Escape", got)
	}
	var logged bytes.Buffer
	previous := logutil.L()
	logutil.Set(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { logutil.Set(previous) })
	deliverKeymap(t, s, "xkb_keymap { this does not compile")
	if got := s.KeySym(evdev.KeyEsc); got != xkb.KeyNoSymbol {
		t.Errorf("after a bad keymap evdev 1 = %v, want no keysym rather than the old keymap's", got)
	}
	if got := s.KeyUTF8(evdev.KeyA); got != "" {
		t.Errorf("after a bad keymap the A key typed %q", got)
	}
	if !strings.Contains(logged.String(), "level=ERROR") {
		t.Errorf("no error logged: %q", logged.String())
	}
	s.HandleKeyboardModifiers(wl.KeyboardModifiersEvent{ModsDepressed: 1})
	if s.Mods()&ModShift == 0 {
		t.Error("modifiers still track without a keymap")
	}
}

func TestControlCharactersAreNotText(t *testing.T) {
	s := usKeymap(t)
	for name, code := range map[string]uint32{"Escape": 1, "Backspace": 14, "Tab": 15, "Return": 28, "Delete": 111} {
		if got := s.KeyUTF8(code); got != "" {
			t.Errorf("%s typed %q", name, got)
		}
	}
	s.HandleKeyboardModifiers(wl.KeyboardModifiersEvent{ModsDepressed: 4})
	if got := s.KeyUTF8(evdev.KeyA); got != "" {
		t.Errorf("Ctrl+A typed %q", got)
	}
}

func TestLocksFollowTheCompositor(t *testing.T) {
	s := usKeymap(t)
	const capsLocked, numLocked = 2, 16
	var seen []Locks
	s.OnLocks = func(l Locks) { seen = append(seen, l) }

	s.HandleKeyboardModifiers(wl.KeyboardModifiersEvent{})
	if len(seen) != 0 {
		t.Fatalf("an event with no lock on reported %v", seen)
	}
	s.HandleKeyboardModifiers(wl.KeyboardModifiersEvent{ModsLocked: capsLocked})
	if got := s.Locks(); !got.Caps || got.Num || got.Scroll {
		t.Errorf("Locks with Caps locked = %+v", got)
	}
	if len(seen) != 1 || !seen[0].Caps {
		t.Errorf("Caps already on at the first modifiers event reported %v", seen)
	}
	if s.Mods()&ModCapsLock != 0 {
		t.Error("Mods reports a lock as a held key")
	}
	s.HandleKeyboardModifiers(wl.KeyboardModifiersEvent{ModsLocked: capsLocked, ModsDepressed: 1})
	if len(seen) != 1 {
		t.Errorf("holding Shift reported a lock change: %v", seen)
	}
	s.HandleKeyboardModifiers(wl.KeyboardModifiersEvent{ModsLocked: capsLocked | numLocked})
	if got := s.Locks(); !got.Caps || !got.Num {
		t.Errorf("Locks with Caps and Num locked = %+v", got)
	}
	s.HandleKeyboardModifiers(wl.KeyboardModifiersEvent{})
	if got := s.Locks(); got != (Locks{}) || len(seen) != 3 {
		t.Errorf("after unlocking: Locks = %+v, reported %v", got, seen)
	}
}

func TestKeyboardLayoutFollowsTheKeymapAndTheGroup(t *testing.T) {
	t.Setenv(xkb.ConfigRootEnv, findXKBData(t))
	km, err := xkb.NewContext(os.Getenv, xkb.OSFiles{}).NewKeymapFromNames(xkb.Names{Layout: "us,de"})
	if err != nil {
		t.Fatalf("compile us,de: %v", err)
	}
	s := &Session{}
	var seen []KeyboardLayout
	s.OnKeyboardLayout = func(l KeyboardLayout) { seen = append(seen, l) }
	s.installKeymap(compiledKeymap{keymap: km, state: km.NewState()})
	if got := s.KeyboardLayout(); len(got.Names) != 2 || got.Names[0] != "English (US)" || got.Names[1] != "German" || got.Active != 0 {
		t.Fatalf("after the keymap: %+v", got)
	}
	if len(seen) != 1 {
		t.Fatalf("the keymap reported %d changes, want 1", len(seen))
	}
	s.HandleKeyboardModifiers(wl.KeyboardModifiersEvent{ModsDepressed: 1})
	if len(seen) != 1 {
		t.Errorf("Shift alone reported a layout change: %v", seen)
	}
	s.HandleKeyboardModifiers(wl.KeyboardModifiersEvent{Group: 1})
	if got := s.KeyboardLayout(); got.Active != 1 || len(seen) != 2 {
		t.Errorf("group 1: %+v, reported %v", got, seen)
	}
	if got := s.KeyUTF8(evdev.KeyY); got != "z" {
		t.Errorf("the Y key in group 1 typed %q, want z", got)
	}
	s.installKeymap(compiledKeymap{keymap: km, state: km.NewState()})
	if got := s.KeyboardLayout(); got.Active != 0 || len(seen) != 3 {
		t.Errorf("a fresh keymap: %+v, reported %v", got, seen)
	}
	s.dropKeymap(os.ErrInvalid)
	if got := s.KeyboardLayout(); len(got.Names) != 0 || len(seen) != 4 {
		t.Errorf("a dropped keymap: %+v, reported %v", got, seen)
	}
}
