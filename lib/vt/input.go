package vt

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Mods are the modifiers held with a key or a button.
type Mods uint8

// The modifiers a program is told of.
const (
	Shift Mods = 1 << iota
	Alt
	Ctrl
)

// Key is a key that writes no character of its own.
type Key uint8

// The keys a program knows by a sequence.
const (
	KeyEnter Key = iota
	KeyTab
	KeyBackspace
	KeyEscape
	KeyUp
	KeyDown
	KeyRight
	KeyLeft
	KeyHome
	KeyEnd
	KeyInsert
	KeyDelete
	KeyPageUp
	KeyPageDown
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
)

// plainKeys are the keys that write a control character, letterKeys
// those whose sequence ends in a letter and numberKeys those named by a
// number.
var (
	plainKeys  = map[Key]string{KeyEnter: "\r", KeyTab: "\t", KeyBackspace: "\x7f", KeyEscape: "\x1b"}
	letterKeys = map[Key]byte{
		KeyUp: 'A', KeyDown: 'B', KeyRight: 'C', KeyLeft: 'D', KeyHome: 'H', KeyEnd: 'F',
		KeyF1: 'P', KeyF2: 'Q', KeyF3: 'R', KeyF4: 'S',
	}
	numberKeys = map[Key]int{
		KeyInsert: 2, KeyDelete: 3, KeyPageUp: 5, KeyPageDown: 6,
		KeyF5: 15, KeyF6: 17, KeyF7: 18, KeyF8: 19, KeyF9: 20, KeyF10: 21, KeyF11: 23, KeyF12: 24,
	}
)

// Key is what the program reads when k is pressed with mods held.
func (t *Terminal) Key(k Key, mods Mods) []byte {
	if s, ok := plainKeys[k]; ok {
		switch {
		case k == KeyTab && mods&Shift != 0:
			s = "\x1b[Z"
		case k == KeyBackspace && mods&Ctrl != 0:
			s = "\b"
		}
		if mods&Alt != 0 {
			s = "\x1b" + s
		}
		return []byte(s)
	}
	if final, ok := letterKeys[k]; ok {
		switch {
		case mods != 0:
			return fmt.Appendf(nil, "\x1b[1;%d%c", 1+mods, final)
		case k >= KeyF1 || t.modes.cursorKeys:
			return []byte{esc, 'O', final}
		}
		return []byte{esc, '[', final}
	}
	if mods != 0 {
		return fmt.Appendf(nil, "\x1b[%d;%d~", numberKeys[k], 1+mods)
	}
	return fmt.Appendf(nil, "\x1b[%d~", numberKeys[k])
}

// Typed is what the program reads when the character r is typed with
// mods held.
func (t *Terminal) Typed(r rune, mods Mods) []byte {
	var out []byte
	if mods&Alt != 0 {
		out = append(out, esc)
	}
	if mods&Ctrl != 0 {
		switch {
		case r == ' ' || r == '@' || r == '2':
			return append(out, 0)
		case r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '[' && r <= '_':
			return append(out, byte(r&0x1f))
		case r == '/' || r == '-':
			return append(out, 0x1f)
		case r == '?':
			return append(out, del)
		}
	}
	return utf8.AppendRune(out, r)
}

const (
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
)

// Paste is what the program reads when text is pasted: marked as pasted
// where it asked for that, line breaks as Enter types them, and without
// the characters that would act as keys, so that a pasted text can not
// end the paste and go on as commands.
func (t *Terminal) Paste(text string) []byte {
	text = strings.NewReplacer("\r\n", "\r", "\n", "\r").Replace(text)
	text = strings.Map(func(r rune) rune {
		if r < special && r != '\r' && r != '\t' || r >= del && r < 0xa0 {
			return -1
		}
		return r
	}, text)
	if t.modes.paste {
		return []byte(pasteStart + text + pasteEnd)
	}
	return []byte(text)
}

// PastesMarked reports whether the program tells a paste from typing: a
// line break pasted to one that does not runs what stands before it.
func (t *Terminal) PastesMarked() bool { return t.modes.paste }

// Focus is what the program reads as the terminal gets or loses the
// keyboard, nil where it did not ask.
func (t *Terminal) Focus(on bool) []byte {
	switch {
	case !t.modes.focus:
		return nil
	case on:
		return []byte("\x1b[I")
	}
	return []byte("\x1b[O")
}

// Button is a button of the pointer, or a step of its wheel.
type Button uint8

// The buttons a program is told of; NoButton is motion with none held.
const (
	ButtonLeft Button = iota
	ButtonMiddle
	ButtonRight
	NoButton
	WheelUp
	WheelDown
	WheelLeft
	WheelRight
)

// Action is what happened to a button.
type Action uint8

// A button goes down, comes up, or is held over a motion.
const (
	Press Action = iota
	Release
	Motion
)

// Pointer is an event of the pointer over the cell at Column and Row of
// the screen, from zero.
type Pointer struct {
	Button      Button
	Action      Action
	Mods        Mods
	Column, Row int
}

// Mouse is what the program reads of p, nil for an event it did not ask
// for.
func (t *Terminal) Mouse(p Pointer) []byte {
	if !t.wants(p) {
		return nil
	}
	const (
		motion    = 32
		wheel     = 64
		released  = 3
		offset    = 32
		mostPlain = 0xff - offset - 1
	)
	code := int(p.Button)
	if p.Button >= WheelUp {
		code = wheel + int(p.Button-WheelUp)
	}
	if t.modes.tracking != TrackPresses {
		code += int(p.Mods) << 2
	}
	if p.Action == Motion {
		code += motion
	}
	column := min(max(p.Column, 0), t.size.Columns-1)
	row := min(max(p.Row, 0), t.size.Rows-1)
	if t.modes.sgrMouse {
		final := 'M'
		if p.Action == Release {
			final = 'm'
		}
		return fmt.Appendf(nil, "\x1b[<%d;%d;%d%c", code, column+1, row+1, final)
	}
	if p.Action == Release {
		code = code&^released | released
	}
	if max(column, row) > mostPlain {
		return nil
	}
	return []byte{esc, '[', 'M', byte((code + offset) & 0xff), byte((column + 1 + offset) & 0xff), byte((row + 1 + offset) & 0xff)}
}

func (t *Terminal) wants(p Pointer) bool {
	switch t.modes.tracking {
	case TrackPresses:
		return p.Action == Press
	case TrackButtons:
		return p.Action != Motion
	case TrackDrags:
		return p.Action != Motion || p.Button != NoButton
	case TrackMotion:
		return true
	case TrackNone:
	}
	return false
}

// Wheel is what the program reads when the wheel turns lines down, or up
// for a negative number, over a full-screen program that did not ask for
// the pointer: the arrow keys. Nil where the wheel is the terminal's own,
// to scroll its history.
func (t *Terminal) Wheel(lines int) []byte {
	if !t.alternate || !t.modes.wheelKeys || t.modes.tracking != TrackNone {
		return nil
	}
	k := KeyDown
	if lines < 0 {
		k, lines = KeyUp, -lines
	}
	return []byte(strings.Repeat(string(t.Key(k, 0)), lines))
}
