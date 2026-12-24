// Package wmipc is the wire contract of lys-wm's IPC socket: JSON lines,
// each Request answered by a Response, and a watch stream of events. The
// compositor serves it and wmclient speaks it. Every request, result and
// event is declared here. Window, Device and Bind are what most clients
// ask of a window, a device and a bind, and WindowDetails, DeviceDetails
// and BindDetails all that lys-wm answers, so that a list of windows
// does not decode every window's icon.
package wmipc

import "strconv"

// Program is the compositor's executable, and the name of what it keeps: the
// directories of its config and its sockets, and the desktop of its session.
const Program = "lys-wm"

// SocketEnv is the variable lys-wm exports its socket path in.
const SocketEnv = "LYS_WM_SOCKET"

// QuickLookAppID is the app id of lys's Quick Look panel, which lys-wm
// floats above every layer surface, centred on the active output, and
// reopens where the last one closed.
const QuickLookAppID = "dev.stubbe.lys.QuickLook"

// NoteAppID is the app id of lys's note windows, which lys-wm floats,
// pins to every workspace of their output, and opens where the last one
// closed.
const NoteAppID = "dev.stubbe.lys.Note"

// Version is the protocol version every Response carries.
const Version = 2

// Kind names a request.
type Kind string

// The requests.
const (
	KindVersion         Kind = "version"
	KindOutputs         Kind = "outputs"
	KindWorkspaces      Kind = "workspaces"
	KindWindows         Kind = "windows"
	KindActiveWindow    Kind = "active_window"
	KindSubmap          Kind = "submap"
	KindLayout          Kind = "layout"
	KindKeyboardLayouts Kind = "keyboard_layouts"
	KindLocks           Kind = "locks"
	KindReducedMotion   Kind = "reduced_motion"
	KindDispatch        Kind = "dispatch"
	KindWatch           Kind = "watch"
	KindIcon            Kind = "icon"
	KindOverview        Kind = "overview"
	KindScratchpads     Kind = "scratchpads"
	KindConfigProblems  Kind = "config_problems"
	KindUpgrade         Kind = "upgrade"
	KindCreateOutput    Kind = "create_output"
	KindRemoveOutput    Kind = "remove_output"
	KindCapture         Kind = "capture"
	KindLayers          Kind = "layers"
	KindDevices         Kind = "devices"
	KindPickWindow      Kind = "pick_window"
	KindCastTarget      Kind = "cast_target"
	KindBinds           Kind = "binds"
	KindFlips           Kind = "flips"
	KindBinary          Kind = "binary"
	// KindWorkspaceLayouts answers every numbered workspace that holds a
	// tiled or floating window as a WorkspaceLayout, in workspace order.
	KindWorkspaceLayouts Kind = "workspace_layouts"
	// KindSetWorkspaceLayout takes one WorkspaceLayout and builds it.
	KindSetWorkspaceLayout Kind = "set_workspace_layout"
	// KindSetWatchKinds changes the events of an open watch stream, which
	// carries the new ones once it is answered.
	KindSetWatchKinds Kind = "set_watch_kinds"
	// KindOutputModes answers every connected output, one that is off
	// too, as an OutputModes, in the order of their names.
	KindOutputModes Kind = "output_modes"
	// KindSetOutput changes an output until lys-wm reads its config again.
	KindSetOutput Kind = "set_output"
)

// ActionReload has lys-wm read its config again.
const ActionReload = "reload"

// ActionSubmap switches to the submap it takes, SubmapReset back to the
// default binds.
const (
	ActionSubmap = "submap"
	SubmapReset  = "reset"
)

// The actions that change the outputs' roles at runtime, until the next
// reload: ActionMirror takes the output and the output it shows,
// ActionUnmirror and ActionPrimaryOutput the output, and
// ActionClearPrimaryOutput nothing.
const (
	ActionMirror             = "mirror"
	ActionUnmirror           = "unmirror"
	ActionPrimaryOutput      = "primaryoutput"
	ActionClearPrimaryOutput = "clearprimaryoutput"
)

// NextOutput stands, where an action takes an output, for the one after
// the focused output, from left to right and from the last to the first.
const NextOutput = "next"

// WindowID names one window for as long as lys-wm runs.
type WindowID uint64

// ToplevelIdentifier is the ext-foreign-toplevel-list identifier lys-wm
// gives the window.
func (id WindowID) ToplevelIdentifier() string {
	return Program + "-" + strconv.FormatUint(uint64(id), 10)
}
