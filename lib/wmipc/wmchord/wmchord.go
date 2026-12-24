// Package wmchord is the words a chord is written with in lys-wm's config,
// for lys-wm itself and for an editor of its binds.
package wmchord

import (
	"strings"

	"github.com/stubbedev/lys/lib/xkb"
)

// Separator is between the parts of a chord, with or without space around it,
// and Join is it as lys writes it.
const (
	Separator = "+"
	Join      = " " + Separator + " "
)

// The triggers that are no key: a step of the wheel, and a button, whose
// number follows ButtonPrefix.
const (
	WheelUp      = "mouse_up"
	WheelDown    = "mouse_down"
	ButtonPrefix = "mouse:"
)

// Modifier is one modifier of a chord.
type Modifier uint8

// The modifiers, in the order a chord names them.
const (
	Super Modifier = iota
	Control
	Alt
	Shift
)

// Modifiers are all of them, in the order a chord names them.
func Modifiers() [4]Modifier { return [...]Modifier{Super, Control, Alt, Shift} }

func (m Modifier) String() string {
	return [...]string{Super: "SUPER", Control: "CTRL", Alt: "ALT", Shift: "SHIFT"}[m]
}

// Named is the modifier called name, in any case.
func Named(name string) (Modifier, bool) {
	switch strings.ToUpper(name) {
	case Super.String(), "MOD4", "WIN", "LOGO":
		return Super, true
	case Control.String(), "CONTROL":
		return Control, true
	case Alt.String(), "MOD1":
		return Alt, true
	case Shift.String():
		return Shift, true
	}
	return 0, false
}

// OfKey is the modifier that the key sym is of.
func OfKey(sym xkb.Keysym) (Modifier, bool) {
	switch sym {
	case xkb.KeySuperL, xkb.KeySuperR:
		return Super, true
	case xkb.KeyControlL, xkb.KeyControlR:
		return Control, true
	case xkb.KeyAltL, xkb.KeyAltR:
		return Alt, true
	case xkb.KeyShiftL, xkb.KeyShiftR:
		return Shift, true
	}
	return 0, false
}

// Tapped is the modifier that name, the last part of a chord, is a tap of:
// the modifier's own name or that of one of its keys, in any case.
func Tapped(name string) (Modifier, bool) {
	if m, ok := Named(name); ok {
		return m, true
	}
	return OfKey(xkb.KeysymFromName(name, xkb.KeysymNameCaseInsensitive))
}
