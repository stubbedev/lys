package widget

import (
	"fmt"

	"github.com/stubbedev/lys/lib/xkb"
)

// EditCommand is a built-in edit: a key chord runs it on the focused
// widget, and the text menu offers it as a row labelled with its
// chord.
type EditCommand uint8

// The built-in edits.
const (
	EditCopy EditCommand = iota
	EditCut
	EditPaste
	EditSelectAll
	EditUndo
	EditRedo
)

var editChords = [...]struct {
	sym     xkb.Keysym
	mods    Mods
	command EditCommand
}{
	{xkb.Keysym('c'), ModCtrl, EditCopy},
	{xkb.Keysym('x'), ModCtrl, EditCut},
	{xkb.Keysym('v'), ModCtrl, EditPaste},
	{xkb.KeyInsert, ModShift, EditPaste},
	{xkb.Keysym('a'), ModCtrl, EditSelectAll},
	{xkb.Keysym('z'), ModCtrl, EditUndo},
	{xkb.Keysym('z'), ModCtrl | ModShift, EditRedo},
	{xkb.Keysym('y'), ModCtrl, EditRedo},
}

// EditCommandFor is the built-in edit sym runs under mods: the keysym
// folded as AccelKeysym does, and only the accelerator modifiers
// counted, each held exactly as the chord holds it.
func EditCommandFor(sym xkb.Keysym, mods Mods) (EditCommand, bool) {
	sym, mods = AccelKeysym(sym), accelHeld(mods)
	for _, c := range editChords {
		if c.sym == sym && c.mods == mods {
			return c.command, true
		}
	}
	return 0, false
}

func (c EditCommand) accel() string {
	for _, chord := range editChords {
		if chord.command == c {
			return AccelLabel(chord.sym, chord.mods)
		}
	}
	panic(fmt.Sprintf("widget: no chord runs edit command %d", c))
}

func accelHeld(mods Mods) Mods {
	var held Mods
	for mod := range AccelModifiers() {
		held |= mods & mod
	}
	return held
}
