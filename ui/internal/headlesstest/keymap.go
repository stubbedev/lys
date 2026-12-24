package headlesstest

import (
	"fmt"

	"github.com/stubbedev/lys/lib/evdev"
)

// KeyFor maps a rune to the evdev key code that produces it under the
// US layout the test keymap carries, plus whether shift must be held.
// The table covers exactly what the suite types; an unmapped rune is a
// harness bug and errors instead of silently typing the wrong key.
func KeyFor(r rune) (code uint32, shift bool, err error) {
	if c, ok := runeKeys[r]; ok {
		return c, false, nil
	}
	if c, ok := shiftedKeys[r]; ok {
		return c, true, nil
	}
	return 0, false, fmt.Errorf("headlesstest: no key code for %q; extend the table in keymap.go", r)
}

// runeKeys holds the unshifted keys the suite uses.
var runeKeys = map[rune]uint32{
	' ':  evdev.KeySpace,
	'1':  evdev.Key1,
	'2':  evdev.Key2,
	'3':  evdev.Key3,
	'4':  evdev.Key4,
	'5':  evdev.Key5,
	'6':  evdev.Key6,
	'7':  evdev.Key7,
	'8':  evdev.Key8,
	'9':  evdev.Key9,
	'0':  evdev.Key0,
	'-':  evdev.KeyMinus,
	'=':  evdev.KeyEqual,
	'\t': evdev.KeyTab,
	'q':  evdev.KeyQ,
	'w':  evdev.KeyW,
	'e':  evdev.KeyE,
	'r':  evdev.KeyR,
	't':  evdev.KeyT,
	'y':  evdev.KeyY,
	'u':  evdev.KeyU,
	'i':  evdev.KeyI,
	'o':  evdev.KeyO,
	'p':  evdev.KeyP,
	'[':  evdev.KeyLeftBrace,
	']':  evdev.KeyRightBrace,
	'a':  evdev.KeyA,
	's':  evdev.KeyS,
	'd':  evdev.KeyD,
	'f':  evdev.KeyF,
	'g':  evdev.KeyG,
	'h':  evdev.KeyH,
	'j':  evdev.KeyJ,
	'k':  evdev.KeyK,
	'l':  evdev.KeyL,
	';':  evdev.KeySemicolon,
	'\'': evdev.KeyApostrophe,
	'z':  evdev.KeyZ,
	'x':  evdev.KeyX,
	'c':  evdev.KeyC,
	'v':  evdev.KeyV,
	'b':  evdev.KeyB,
	'n':  evdev.KeyN,
	'm':  evdev.KeyM,
	',':  evdev.KeyComma,
	'.':  evdev.KeyDot,
	'/':  evdev.KeySlash,
}

// shiftedKeys holds the shifted keys the suite uses.
var shiftedKeys = map[rune]uint32{
	'!': evdev.Key1,
	'@': evdev.Key2,
	'#': evdev.Key3,
	'$': evdev.Key4,
	'%': evdev.Key5,
	'^': evdev.Key6,
	'&': evdev.Key7,
	'*': evdev.Key8,
	'(': evdev.Key9,
	')': evdev.Key0,
	'A': evdev.KeyA,
	'B': evdev.KeyB,
	'C': evdev.KeyC,
	'D': evdev.KeyD,
	'E': evdev.KeyE,
	'F': evdev.KeyF,
	'G': evdev.KeyG,
	'H': evdev.KeyH,
	'I': evdev.KeyI,
	'J': evdev.KeyJ,
	'K': evdev.KeyK,
	'L': evdev.KeyL,
	'M': evdev.KeyM,
	'N': evdev.KeyN,
	'O': evdev.KeyO,
	'P': evdev.KeyP,
	'Q': evdev.KeyQ,
	'R': evdev.KeyR,
	'S': evdev.KeyS,
	'T': evdev.KeyT,
	'U': evdev.KeyU,
	'V': evdev.KeyV,
	'W': evdev.KeyW,
	'X': evdev.KeyX,
	'Y': evdev.KeyY,
	'Z': evdev.KeyZ,
}
