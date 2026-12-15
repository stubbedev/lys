// Package typetext enters text in the focused window through a virtual
// keyboard, whatever the seat's layout can reach: the keyboard carries a
// keymap of its own with one key per character. It also pastes, with a
// keyboard whose keymap holds the paste chord alone.
package typetext

import (
	"bytes"
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/vinput"
)

// keycodeOffset is what xkb adds to an evdev code; evdev 0 is reserved,
// so the first key is evdev 1.
const keycodeOffset = 8

// maxKeys is how many evdev codes fit below xkb's largest keycode.
const maxKeys = 255 - keycodeOffset

// controlKeys are the characters a keymap binds to the key that enters
// them, where a character's own keysym enters nothing.
var controlKeys = map[rune]string{'\n': "Return", '\t': "Tab"}

// caretKey is the key that steps the caret back over one character.
const caretKey = "Left"

// Keymap is xkb_v1 text binding one key to each of the distinct
// characters of text, and a Left key when caretBack is above zero, and
// the evdev codes that enter text and then step the caret back
// caretBack characters. It spells out every section: it includes
// nothing a client's xkb would have to find.
func Keymap(text string, caretBack int) (keymap []byte, codes []uint32, err error) {
	if text == "" {
		return nil, nil, errors.New("typetext: no text to enter")
	}
	if caretBack < 0 {
		return nil, nil, fmt.Errorf("typetext: the caret cannot step %d characters back", caretBack)
	}
	var syms []string
	code := func(sym string) uint32 {
		at := slices.Index(syms, sym)
		if at < 0 {
			at = len(syms)
			syms = append(syms, sym)
		}
		return uint32(at) + 1 //nolint:gosec // at is below maxKeys once checked, and small either way
	}
	for _, r := range text {
		sym, ok := controlKeys[r]
		if !ok {
			sym = fmt.Sprintf("U%04X", r)
		}
		codes = append(codes, code(sym))
	}
	if caretBack > 0 {
		left := code(caretKey)
		for range caretBack {
			codes = append(codes, left)
		}
	}
	if len(syms) > maxKeys {
		return nil, nil, fmt.Errorf("typetext: %d distinct characters do not fit a keymap's %d keys", len(syms), maxKeys)
	}
	keys := make([]key, len(syms))
	for i, sym := range syms {
		keys[i] = key{code: uint32(i) + 1, sym: sym}
	}
	return keymapOf(keys), codes, nil
}

// key is one key of a keymap: its evdev code, its keysym, and whether
// it is the Shift modifier.
type key struct {
	code  uint32
	sym   string
	shift bool
}

// keymapOf is xkb_v1 text binding each key, one level each, with the
// Shift key setting Shift. It spells out every section.
func keymapOf(keys []key) []byte {
	var b bytes.Buffer
	b.WriteString("xkb_keymap {\nxkb_keycodes \"typetext\" {\n\tminimum = 8;\n\tmaximum = 255;\n")
	for _, k := range keys {
		fmt.Fprintf(&b, "\t<K%d> = %d;\n", k.code, k.code+keycodeOffset)
	}
	b.WriteString("};\nxkb_types \"typetext\" {\n\ttype \"ONE_LEVEL\" {\n\t\tmodifiers = none;\n\t\tlevel_name[Level1] = \"Any\";\n\t};\n};\n")
	b.WriteString("xkb_compat \"typetext\" {\n\tinterpret Shift_L + AnyOfOrNone(all) {\n\t\taction = SetMods(modifiers = Shift);\n\t};\n\tinterpret Any + AnyOf(all) {\n\t\taction = NoAction();\n\t};\n};\n")
	b.WriteString("xkb_symbols \"typetext\" {\n")
	for _, k := range keys {
		fmt.Fprintf(&b, "\tkey <K%d> { type = \"ONE_LEVEL\", [ %s ] };\n", k.code, k.sym)
	}
	for _, k := range keys {
		if k.shift {
			fmt.Fprintf(&b, "\tmodifier_map Shift { <K%d> };\n", k.code)
		}
	}
	b.WriteString("};\n};\n")
	return b.Bytes()
}

// The paste chord's keys, under their evdev codes (KEY_LEFTSHIFT,
// KEY_INSERT), so a client that reads codes sees them too.
const (
	leftShift = 42
	insert    = 110
)

// shiftMask is xkb's Shift modifier mask.
const shiftMask = 1

// PasteKeymap is xkb_v1 text holding the paste chord, Shift and Insert.
func PasteKeymap() []byte {
	return keymapOf([]key{{code: leftShift, sym: "Shift_L", shift: true}, {code: insert, sym: "Insert"}})
}

// Paste presses Shift+Insert in the focused window, the compositor having
// taken it when it returns. Shift+Insert is the one chord that pastes in
// toolkits and terminals alike: toolkits paste the regular selection on
// it, terminals the primary one, where Ctrl+V is a terminal's literal
// next character.
func Paste() error {
	dev, err := vinput.Dial("", vinput.Options{Keyboard: true, Keymap: PasteKeymap()})
	if err != nil {
		return fmt.Errorf("typetext: a virtual keyboard to paste with: %w", err)
	}
	defer dev.Close()
	err = errors.Join(
		dev.Key(leftShift, true),
		dev.Modifiers(shiftMask, 0, 0, 0),
		dev.Key(insert, true),
		dev.Key(insert, false),
		dev.Key(leftShift, false),
		dev.Modifiers(0, 0, 0, 0),
	)
	if err != nil {
		return fmt.Errorf("typetext: press Shift+Insert: %w", err)
	}
	if err := dev.Roundtrip(); err != nil {
		return fmt.Errorf("typetext: press Shift+Insert: %w", err)
	}
	return nil
}

// Type enters text in the focused window, each character a key press and
// release, then steps the caret back caretBack characters, the
// compositor having taken every key when it returns.
func Type(text string, caretBack int) error {
	keymap, codes, err := Keymap(text, caretBack)
	if err != nil {
		return err
	}
	dev, err := vinput.Dial("", vinput.Options{Keyboard: true, Keymap: keymap})
	if err != nil {
		return fmt.Errorf("typetext: a virtual keyboard to enter %q with: %w", text, err)
	}
	defer dev.Close()
	for _, code := range codes {
		if err := errors.Join(dev.Key(code, true), dev.Key(code, false)); err != nil {
			return fmt.Errorf("typetext: enter %q: %w", text, err)
		}
	}
	if err := dev.Roundtrip(); err != nil {
		return fmt.Errorf("typetext: enter %q: %w", text, err)
	}
	return nil
}
