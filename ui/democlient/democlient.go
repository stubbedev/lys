// Package democlient is what a demo client that the headless suite drives
// and the suite agree on: the app_id the compositor's window rules match, and
// the size of the floating window they pin, so that the coordinates a client
// traces are the compositor's.
package democlient

// The showcase, cmd/lys-ui-hello.
const (
	ShowcaseAppID  = "dev.stubbe.lys.ui.hello"
	ShowcaseWidth  = 640
	ShowcaseHeight = 470
)

// The window-state client, cmd/lys-ui-states: its floating size is the one an
// unmaximized or unfullscreened window returns to.
const (
	StatesAppID  = "dev.stubbe.lys.ui.states"
	StatesWidth  = 420
	StatesHeight = 280
)

// The multi-select list client, cmd/lys-ui-multilist.
const (
	MultilistAppID  = "dev.stubbe.lys.ui.multilist"
	MultilistWidth  = 300
	MultilistHeight = 300
	MultilistRows   = 10
)

// The popover client, cmd/lys-ui-popover: a layer surface anchored top left.
const (
	PopoverWidth  = 300
	PopoverHeight = 200
)
