// Package wmipc is the wire contract of lys-wm's IPC socket: JSON lines,
// each request answered by a Response, and a watch stream of events. The
// compositor serves it and its clients speak it. Output, Workspace and
// Window are the views clients decode, a subset of what the compositor
// sends, so that a list of windows does not decode every window's icon.
package wmipc

import (
	"encoding/json"
	"errors"
)

// SocketEnv is the variable lys-wm exports its socket path in.
const SocketEnv = "LYS_WM_SOCKET"

// QuickLookAppID is the app id of lys's Quick Look panel, which lys-wm
// floats above every layer surface, centred on the active output, and
// reopens where the last one closed.
const QuickLookAppID = "dev.stubbe.lys.QuickLook"

// Version is the protocol version every Response carries.
const Version = 1

// Kind names a request.
type Kind string

// The requests.
const (
	KindVersion         Kind = "version"
	KindOutputs         Kind = "outputs"
	KindWorkspaces      Kind = "workspaces"
	KindWindows         Kind = "windows"
	KindActiveWindow    Kind = "activewindow"
	KindSubmap          Kind = "submap"
	KindLayout          Kind = "layout"
	KindKeyboardLayouts Kind = "keyboardlayouts"
	KindLocks           Kind = "locks"
	KindReducedMotion   Kind = "reducedmotion"
	KindDispatch        Kind = "dispatch"
	KindWatch           Kind = "watch"
	KindIcon            Kind = "icon"
	KindOverview        Kind = "overview"
	KindScratchpads     Kind = "scratchpads"
	KindConfigProblems  Kind = "configproblems"
	KindUpgrade         Kind = "upgrade"
	KindCreateOutput    Kind = "createoutput"
	KindRemoveOutput    Kind = "removeoutput"
	KindCapture         Kind = "capture"
	KindLayers          Kind = "layers"
	KindDevices         Kind = "devices"
	KindPickWindow      Kind = "pickwindow"
	KindCastTarget      Kind = "casttarget"
	KindBinds           Kind = "binds"
	KindFlips           Kind = "flips"
	KindBinary          Kind = "binary"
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

// ErrNoOutputLit is a change of the outputs refused because it would
// leave none showing the desktop: every output off, or every one left
// mirroring another. lys-wm's error answer carries its text.
var ErrNoOutputLit = errors.New("the change would leave no output showing the desktop")

// OutputChange is what an output event says happened to its output.
type OutputChange string

// The output changes.
const (
	OutputAdded   OutputChange = "added"
	OutputRemoved OutputChange = "removed"
	OutputChanged OutputChange = "changed"
)

// EventKind names one event of the watch stream.
type EventKind string

// The watch events.
const (
	EventOutput         EventKind = "output"
	EventWorkspace      EventKind = "workspace"
	EventFocusedOutput  EventKind = "focusedoutput"
	EventOpen           EventKind = "open"
	EventClose          EventKind = "close"
	EventMove           EventKind = "move"
	EventTitle          EventKind = "title"
	EventAppID          EventKind = "appid"
	EventRect           EventKind = "rect"
	EventIcon           EventKind = "icon"
	EventUrgent         EventKind = "urgent"
	EventMinimized      EventKind = "minimized"
	EventAsleep         EventKind = "asleep"
	EventMode           EventKind = "mode"
	EventUnresponsive   EventKind = "unresponsive"
	EventPin            EventKind = "pin"
	EventSwallow        EventKind = "swallow"
	EventStack          EventKind = "stack"
	EventFocus          EventKind = "focus"
	EventSubmap         EventKind = "submap"
	EventLayout         EventKind = "layout"
	EventLocks          EventKind = "locks"
	EventReducedMotion  EventKind = "reducedmotion"
	EventDispatch       EventKind = "dispatch"
	EventOverview       EventKind = "overview"
	EventConfigProblems EventKind = "configproblems"
	EventWindowMenu     EventKind = "windowmenu"
	EventShowDesktop    EventKind = "showdesktop"
	EventScratchpad     EventKind = "scratchpad"
	EventLayer          EventKind = "layer"
	EventGroup          EventKind = "group"
	EventBell           EventKind = "bell"
	EventCastTarget     EventKind = "casttarget"
	EventBinds          EventKind = "binds"
	EventMRU            EventKind = "mru"
	EventSwitcher       EventKind = "switcher"
)

// CaptureEventKind names one event of an input capture stream.
type CaptureEventKind string

// The input capture events.
const (
	CaptureKeymap         CaptureEventKind = "keymap"
	CaptureActivated      CaptureEventKind = "activated"
	CaptureDeactivated    CaptureEventKind = "deactivated"
	CaptureDisabled       CaptureEventKind = "disabled"
	CaptureMotion         CaptureEventKind = "motion"
	CaptureButton         CaptureEventKind = "button"
	CaptureScroll         CaptureEventKind = "scroll"
	CaptureScrollDiscrete CaptureEventKind = "scroll_discrete"
	CaptureScrollStop     CaptureEventKind = "scroll_stop"
	CaptureFrame          CaptureEventKind = "frame"
	CaptureKey            CaptureEventKind = "key"
	CaptureModifiers      CaptureEventKind = "modifiers"
	CaptureError          CaptureEventKind = "error"
	CaptureApplied        CaptureEventKind = "applied"
)

// Response answers one request: Error when the compositor refused it,
// otherwise Result.
type Response struct {
	Version int             `json:"version"`
	Error   string          `json:"error,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
}

// Rect is a rectangle in logical pixels of the output layout.
type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Mode is an output mode: its size in pixels and its refresh rate in
// millihertz.
type Mode struct {
	Width      int   `json:"width"`
	Height     int   `json:"height"`
	RefreshMHz int32 `json:"refresh_mhz"`
}

// Layout is the active keyboard layout group.
type Layout struct {
	Index uint32 `json:"index"`
	Name  string `json:"name"`
}

// KeyboardLayouts are the keyboard's layouts in keymap order, named as
// xkb names them, and the index of the active one.
type KeyboardLayouts struct {
	Names  []string `json:"names"`
	Active uint32   `json:"active"`
}

// Layout is the active layout, named "" where Names has no entry at
// Active.
func (k KeyboardLayouts) Layout() Layout {
	l := Layout{Index: k.Active}
	if int(k.Active) < len(k.Names) {
		l.Name = k.Names[k.Active]
	}
	return l
}

// Locks is the lock keys' state as the keymap's LEDs show it.
type Locks struct {
	Caps   bool `json:"caps"`
	Num    bool `json:"num"`
	Scroll bool `json:"scroll"`
}

// CapturePoint is a point of the layout in logical pixels.
type CapturePoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// BitDepth is the bits per colour channel of an output's frames.
type BitDepth int

// The bit depths an output can show.
const (
	Depth8  BitDepth = 8
	Depth10 BitDepth = 10
)

// OutputCapabilities is what an output can do, whatever its config asks:
// carry an HDR signal, vary its refresh rate, and show frames this deep.
// OLED is a panel whose EDID says it is organic LED, where dark pixels
// draw less power.
type OutputCapabilities struct {
	HDR         bool     `json:"hdr"`
	VRR         bool     `json:"vrr"`
	MaxBitDepth BitDepth `json:"max_bitdepth"`
	OLED        bool     `json:"oled"`
}

// Output is a client's view of one entry of the outputs result.
// Capabilities is nil from a lys-wm that predates them. Primary marks the
// output primary_output or ActionPrimaryOutput names; none is primary when
// neither names a connected output. MirrorOf is the output a mirror shows,
// "" on every other output.
type Output struct {
	Name         string              `json:"name"`
	Description  string              `json:"description"`
	Rect         Rect                `json:"rect"`
	Scale        float64             `json:"scale"`
	Mode         Mode                `json:"mode"`
	Workspace    int                 `json:"workspace"`
	Focused      bool                `json:"focused"`
	Powered      bool                `json:"powered"`
	Capabilities *OutputCapabilities `json:"capabilities,omitempty"`
	Primary      bool                `json:"primary,omitempty"`
	MirrorOf     string              `json:"mirror_of,omitempty"`
}

// Capability is one kind of input an input device sends.
type Capability string

// The input capabilities.
const (
	CapKeyboard  Capability = "keyboard"
	CapPointer   Capability = "pointer"
	CapTouch     Capability = "touch"
	CapTablet    Capability = "tablet"
	CapTabletPad Capability = "tablet_pad"
)

// DeviceClass is the input config section that configures a device:
// input.pointer, input.touchpad or input.trackpoint, or none.
type DeviceClass string

// The device classes; ClassNone is a device no input section configures,
// such as a keyboard or a virtual pointer.
const (
	ClassNone       DeviceClass = "none"
	ClassPointer    DeviceClass = "pointer"
	ClassTouchpad   DeviceClass = "touchpad"
	ClassTrackpoint DeviceClass = "trackpoint"
)

// Device is a client's view of one entry of the devices result. Class is
// empty from a lys-wm that predates it.
type Device struct {
	Name         string       `json:"name"`
	Capabilities []Capability `json:"capabilities"`
	Class        DeviceClass  `json:"class"`
}

// Workspace is a client's view of one open workspace. Name is the name
// a workspace rule gives it, "" for none.
type Workspace struct {
	ID      int    `json:"id"`
	Name    string `json:"name,omitempty"`
	Output  string `json:"output"`
	Windows int    `json:"windows"`
	Visible bool   `json:"visible"`
	Focused bool   `json:"focused"`
}

// Window is a client's view of one mapped window.
type Window struct {
	ID         uint64 `json:"id"`
	AppID      string `json:"app_id"`
	Title      string `json:"title"`
	PID        int32  `json:"pid"`
	Workspace  int    `json:"workspace"`
	Output     string `json:"output"`
	Rect       Rect   `json:"rect"`
	Floating   bool   `json:"floating"`
	Fullscreen bool   `json:"fullscreen"`
	Minimized  bool   `json:"minimized"`
	Asleep     bool   `json:"asleep"`
	Urgent     bool   `json:"urgent"`
	Focused    bool   `json:"focused"`
	// Stack is the window's front-to-back index among the windows its
	// output shows, 0 on top; nil while no output shows it.
	Stack *int `json:"stack,omitempty"`
}

// Bind is a client's view of one bind of the loaded config: Submap is ""
// for the default binds, Chord is as written, Action is the action it
// runs as dispatch takes it, and Description is "" where the config
// gives none.
type Bind struct {
	Submap      string `json:"submap"`
	Chord       string `json:"chord"`
	Action      string `json:"action"`
	Description string `json:"description"`
}
