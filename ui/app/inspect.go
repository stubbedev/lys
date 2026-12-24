// The inspector's switches: key chords, the application's calls and the
// tree dump. What the inspector shows lives in internal/inspect, and how
// it follows the surfaces in inspector.go. The chords fire only while the
// inspector is armed - LYS_UI_INSPECT=1 at startup or an explicit
// SetInspect/ToggleInspect - so an app that never asks for the inspector
// keeps them to itself.
package app

import (
	"fmt"

	"github.com/stubbedev/lys/lib/logutil"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/internal/inspect"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// inspectAction is what an inspector chord asks for.
type inspectAction uint8

const (
	inspectToggle inspectAction = iota + 1
	inspectDump
	inspectPick
)

// inspectKey maps an inspector chord to its action, the GTK inspector's
// muscle memory: ctrl+shift+i toggles the inspector, ctrl+shift+d dumps
// the tree to stdout, ctrl+shift+c arms a pick or ends it. All require
// ctrl and shift, and none fires with alt held. ok is false for
// everything else.
func inspectKey(sym xkb.Keysym, mods wlsession.Mods) (inspectAction, bool) {
	if mods&wlsession.ModCtrl == 0 || mods&wlsession.ModShift == 0 || mods&wlsession.ModAlt != 0 {
		return 0, false
	}
	switch widget.AccelKeysym(sym) {
	case xkb.Keysym('i'):
		return inspectToggle, true
	case xkb.Keysym('d'):
		return inspectDump, true
	case xkb.Keysym('c'):
		return inspectPick, true
	}
	return 0, false
}

// SetInspect arms the inspector and turns it on or off: the widget tree
// drawn over every window with what each frame cost it. Arming enables
// the chords (ctrl+shift+i toggles, ctrl+shift+c picks a widget,
// ctrl+shift+d dumps the tree to stdout); apps binding those chords
// themselves while armed lose out - the inspector consumes them first,
// exactly like the GTK inspector's own binding.
func (a *Application) SetInspect(on bool) { a.setInspect(on) }

// ToggleInspect turns the inspector on or off, arming it on the way.
func (a *Application) ToggleInspect() { a.setInspect(!a.Inspect()) }

// Inspect reports whether the inspector is on.
func (a *Application) Inspect() bool { return a.inspector != nil }

func (a *Application) setInspect(on bool) {
	a.inspectArmed = true
	switch {
	case on == a.Inspect():
	case on:
		a.inspector = &inspector{open: a.openInspectPlane, wake: func() { a.sess.WakeAfter(0) }}
		a.inspector.wake()
	default:
		a.setPicking(false)
		a.inspector.close()
		a.inspector = nil
	}
}

// inspectorKey takes a key press while the inspector is armed: its chords,
// and every key while a pick is, which the application then never sees. It
// reports whether the press was the inspector's.
func (a *Application) inspectorKey(sym xkb.Keysym, mods wlsession.Mods) bool {
	if act, ok := inspectKey(sym, mods); ok {
		a.rep.stop()
		switch act {
		case inspectToggle:
			a.ToggleInspect()
		case inspectDump:
			a.dumpTree()
		case inspectPick:
			picking := a.inspector != nil && a.inspector.picking
			a.setInspect(true)
			a.setPicking(!picking)
		}
		return true
	}
	if a.inspector == nil || !a.inspector.picking {
		return false
	}
	var from *inspectedSurface
	if on := a.keyboardSurface(); on != nil {
		from = a.inspector.of(on)
	}
	if a.inspector.pickKey(sym, from) {
		a.rep.stop()
		a.setPicking(false)
	}
	return true
}

// keyboardSurface is the surface whose widgets have the keyboard, nil
// without one.
func (a *Application) keyboardSurface() inspectable {
	if op := a.keyPopover(); op != nil {
		return op
	}
	if w := a.focused(); w != nil {
		return w
	}
	return nil
}

// dumpColumns is the width of the dump's lines that can break.
const dumpColumns = 80

// dumpTree prints the widget tree of the surface with the keyboard to
// stdout, the on-demand text form of the overlay with live
// focus/hover/press state, and the selected widget in full.
func (a *Application) dumpTree() {
	on := a.keyboardSurface()
	if on == nil {
		return
	}
	var text string
	dump := func() { text = inspect.Dump(on.inspectRoots()[0], on.inspectRouter()) }
	if a.followSurfaces(); a.inspector == nil {
		dump()
	} else {
		a.inspector.of(on).view.Uncounted(dump)
		text += a.inspector.selectionText()
	}
	if _, err := fmt.Fprint(a.stdout, text); err != nil {
		logutil.L().Error("app: print the widget tree", "err", err)
	}
}
