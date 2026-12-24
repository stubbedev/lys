// Package inspect is lys-ui's debug inspector (the GTK-inspector
// counterpart): the widget tree drawn over the live UI with what each
// frame cost it, a widget picked off the screen, the tree dump for bug
// reports, and the doctor diagnostics block.
//
// Prod visibility: everything here is always compiled in but inert
// until asked for - LYS_UI_INSPECT=1 at startup, an explicit
// Application.SetInspect/ToggleInspect call, or (for the dump and
// doctor) an explicit call. With the inspector off, an app pays a nil
// check per frame pass, per painted widget and per key press; nothing
// traces, draws, or allocates. The lysdebug build tag was deliberately
// NOT used: the inspector exists to debug prod binaries in the field,
// where tagged builds do not exist. Real trace instrumentation stays
// behind the tag (internal/debug).
package inspect

import (
	"fmt"
	"strings"

	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/widget"
)

// Requested reports whether env asked for the inspector at startup:
// LYS_UI_INSPECT set to 1, true, yes, or on (case-insensitive).
// Anything else - unset, empty, 0, off - leaves it off.
func Requested(env xdg.Env) bool { return switchedOn(env("LYS_UI_INSPECT")) }

// DoctorRequested reports whether env asked for the diagnostics block
// at startup: LYS_UI_DOCTOR read like LYS_UI_INSPECT.
func DoctorRequested(env xdg.Env) bool { return switchedOn(env("LYS_UI_DOCTOR")) }

func switchedOn(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// Dump renders the tree dump for bug reports: one banner line, then
// the stable widget.DumpTree format (one indented line per widget
// with type, debug name, bounds, role, tooltip, and input-state
// flags). Print it to stdout on demand; the exact bytes are pinned by
// tests, so a dump in an issue means the same thing to everyone.
func Dump(root widget.Widget, r *widget.Router) string {
	nodes := widget.InspectTree(root, r)
	var b strings.Builder
	fmt.Fprintf(&b, "lys-ui tree dump: %d widgets\n", len(nodes))
	b.WriteString(widget.DumpTree(root, r))
	return b.String()
}
