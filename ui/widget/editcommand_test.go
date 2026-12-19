package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/xkb"
)

func TestEditCommandFor(t *testing.T) {
	const numLock Mods = 1 << 4
	for _, tc := range []struct {
		name string
		sym  xkb.Keysym
		mods Mods
		want EditCommand
		ok   bool
	}{
		{"ctrl+c copies", xkb.Keysym('c'), ModCtrl, EditCopy, true},
		{"caps lock and num lock do not count", xkb.Keysym('C'), ModCtrl | ModCapsLock | numLock, EditCopy, true},
		{"ctrl+x cuts", xkb.Keysym('x'), ModCtrl, EditCut, true},
		{"ctrl+v pastes", xkb.Keysym('v'), ModCtrl, EditPaste, true},
		{"shift+Insert pastes", xkb.KeyInsert, ModShift, EditPaste, true},
		{"ctrl+a selects all", xkb.Keysym('a'), ModCtrl, EditSelectAll, true},
		{"ctrl+z undoes", xkb.Keysym('z'), ModCtrl, EditUndo, true},
		{"ctrl+shift+Z redoes", xkb.Keysym('Z'), ModCtrl | ModShift, EditRedo, true},
		{"ctrl+y redoes", xkb.Keysym('y'), ModCtrl, EditRedo, true},
		{"a bare c types", xkb.Keysym('c'), 0, 0, false},
		{"ctrl+shift+c is left to accelerators", xkb.Keysym('C'), ModCtrl | ModShift, 0, false},
		{"ctrl+alt+c is left to accelerators", xkb.Keysym('c'), ModCtrl | ModAlt, 0, false},
		{"ctrl+Insert is no paste", xkb.KeyInsert, ModCtrl, 0, false},
		{"super+v is no paste", xkb.Keysym('v'), ModSuper, 0, false},
		{"ctrl+V pastes", xkb.Keysym('V'), ModCtrl, EditPaste, true},
		{"ctrl+alt+v is left to accelerators", xkb.Keysym('v'), ModCtrl | ModAlt, 0, false},
		{"ctrl+shift+v is left to accelerators", xkb.Keysym('V'), ModCtrl | ModShift, 0, false},
		{"a bare Insert is no paste", xkb.KeyInsert, 0, 0, false},
		{"ctrl+shift+Insert is no paste", xkb.KeyInsert, ModCtrl | ModShift, 0, false},
		{"shift+alt+Insert is no paste", xkb.KeyInsert, ModShift | ModAlt, 0, false},
		{"shift+super+Insert is no paste", xkb.KeyInsert, ModShift | ModSuper, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := EditCommandFor(tc.sym, tc.mods)
			if ok != tc.ok || got != tc.want {
				t.Errorf("EditCommandFor = %d, %v; want %d, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}
