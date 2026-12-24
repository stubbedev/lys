package wmipc

// Rect is a rectangle in logical pixels of the output layout.
type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Overlaps reports whether r and other have a part in common.
func (r Rect) Overlaps(other Rect) bool {
	return r.X < other.X+other.Width && other.X < r.X+r.Width && r.Y < other.Y+other.Height && other.Y < r.Y+r.Height &&
		min(r.Width, r.Height, other.Width, other.Height) > 0
}

// Mode is an output mode: its size in pixels and its refresh rate in
// millihertz.
type Mode struct {
	Width      int   `json:"width"`
	Height     int   `json:"height"`
	RefreshMHz int32 `json:"refresh_mhz"`
}

// OfferedMode is a mode that an output can show. Preferred is what the
// monitor says it shows best, and Current what it shows now.
type OfferedMode struct {
	Mode

	Preferred bool `json:"preferred,omitempty"`
	Current   bool `json:"current,omitempty"`
}

// OutputModes is what an output can show. Enabled is false for one that is
// connected and has no part in the layout.
type OutputModes struct {
	Output      string        `json:"output"`
	Description string        `json:"description"`
	Enabled     bool          `json:"enabled"`
	Modes       []OfferedMode `json:"modes"`
}

// Transform is how an output is turned: counter-clockwise by so many degrees,
// after a flip around the vertical axis for the flipped ones.
type Transform string

// The transforms.
const (
	TransformNormal     Transform = "normal"
	Transform90         Transform = "90"
	Transform180        Transform = "180"
	Transform270        Transform = "270"
	TransformFlipped    Transform = "flipped"
	TransformFlipped90  Transform = "flipped-90"
	TransformFlipped180 Transform = "flipped-180"
	TransformFlipped270 Transform = "flipped-270"
)

// Values are the transforms, in the order wl_output numbers them.
func (Transform) Values() []string {
	return []string{
		string(TransformNormal), string(Transform90), string(Transform180), string(Transform270),
		string(TransformFlipped), string(TransformFlipped90), string(TransformFlipped180), string(TransformFlipped270),
	}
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

// Output is one connected output. Shader is the screen shader's path and
// ShaderError why it does not run, HDR whether an HDR signal is sent,
// Zoom the magnification, 0 for none, and Transform the rotation, "" for
// none. Primary marks the output primary_output or ActionPrimaryOutput
// names; none is primary when neither names a connected output. MirrorOf
// is the output a mirror shows, "" on every other output.
type Output struct {
	Name         string             `json:"name"`
	Description  string             `json:"description"`
	Rect         Rect               `json:"rect"`
	Scale        float64            `json:"scale"`
	Mode         Mode               `json:"mode"`
	Workspace    int                `json:"workspace"`
	Focused      bool               `json:"focused"`
	Powered      bool               `json:"powered"`
	Shader       string             `json:"shader,omitempty"`
	ShaderError  string             `json:"shader_error,omitempty"`
	HDR          bool               `json:"hdr,omitempty"`
	Zoom         float64            `json:"zoom,omitempty"`
	Transform    Transform          `json:"transform,omitempty"`
	MirrorOf     string             `json:"mirror_of,omitempty"`
	Capabilities OutputCapabilities `json:"capabilities"`
	Primary      bool               `json:"primary,omitempty"`
}

// OutputFlips counts the frames an output has shown.
type OutputFlips struct {
	Output string `json:"output"`
	Flips  uint64 `json:"flips"`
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

// Device is one input device.
type Device struct {
	Name         string       `json:"name"`
	Capabilities []Capability `json:"capabilities"`
	Class        DeviceClass  `json:"class"`
}

// DeviceDetails is all that lys-wm answers of a device: Layout is the
// active layout of a keyboard, nil on every other device.
type DeviceDetails struct {
	Device
	Layout *Layout `json:"layout,omitempty"`
}

// Workspace is one open workspace. Name is the name
// a workspace rule gives it, "" for none.
type Workspace struct {
	ID      int    `json:"id"`
	Name    string `json:"name,omitempty"`
	Output  string `json:"output"`
	Windows int    `json:"windows"`
	Visible bool   `json:"visible"`
	Focused bool   `json:"focused"`
}

// Scratchpad is one open scratchpad and the output it shows on or was
// last shown on.
type Scratchpad struct {
	Name    string `json:"name"`
	Output  string `json:"output"`
	Shown   bool   `json:"shown"`
	Windows int    `json:"windows"`
}

// Window is one mapped window. Workspace is 0 in a scratchpad.
type Window struct {
	ID         WindowID `json:"id"`
	AppID      string   `json:"app_id"`
	Title      string   `json:"title"`
	PID        int32    `json:"pid"`
	Workspace  int      `json:"workspace"`
	Output     string   `json:"output"`
	Rect       Rect     `json:"rect"`
	Floating   bool     `json:"floating"`
	Fullscreen bool     `json:"fullscreen"`
	Minimized  bool     `json:"minimized"`
	Asleep     bool     `json:"asleep"`
	Urgent     bool     `json:"urgent"`
	Focused    bool     `json:"focused"`
	// Stack is the window's front-to-back index among the windows its
	// output shows, 0 on top; nil while no output shows it.
	Stack *int `json:"stack,omitempty"`
}

// WindowDetails is all that lys-wm answers of a window. ContentType is
// what its surface shows, none, photo, video or game, and ContentSource
// whether the client or a rule said so. FocusTimestamp grows with every
// focus and is 0 for a window that never had it.
type WindowDetails struct {
	Window
	Scratchpad        string        `json:"scratchpad,omitempty"`
	Maximized         bool          `json:"maximized"`
	ClientFullscreen  bool          `json:"client_fullscreen"`
	Pinned            bool          `json:"pinned"`
	Unresponsive      bool          `json:"unresponsive"`
	InhibitsShortcuts bool          `json:"inhibits_shortcuts"`
	ContentType       ContentType   `json:"content_type"`
	ContentSource     ContentSource `json:"content_source"`
	Icon              *Icon         `json:"icon"`
	SwallowedBy       WindowID      `json:"swallowed_by,omitempty"`
	FocusTimestamp    uint64        `json:"focus_timestamp"`
	Group             *Group        `json:"group"`
}

// Icon is what a window's icon is: a theme name, the edges in pixels of
// its images, or both. Serial changes with the icon.
type Icon struct {
	Serial uint64 `json:"serial"`
	Name   string `json:"name,omitempty"`
	Sizes  []int  `json:"sizes,omitempty"`
}

// IconImage is one image of a window's icon: its edge in pixels, the
// scale it was drawn for and its PNG.
type IconImage struct {
	Size  int    `json:"size"`
	Scale int    `json:"scale"`
	PNG   []byte `json:"png"`
}

// Group is the group a tiled window is in and its index among the
// group's children.
type Group struct {
	ID     uint64      `json:"id"`
	Layout GroupLayout `json:"layout"`
	Index  int         `json:"index"`
}

// LayerLevel is the level a layer surface is stacked at.
type LayerLevel string

// The layer levels, bottom to top.
const (
	LayerBackground LayerLevel = "background"
	LayerBottom     LayerLevel = "bottom"
	LayerTop        LayerLevel = "top"
	LayerOverlay    LayerLevel = "overlay"
)

// KeyboardInteractivity is how a layer surface takes the keyboard.
type KeyboardInteractivity string

// The keyboard interactivities.
const (
	KeyboardNone      KeyboardInteractivity = "none"
	KeyboardExclusive KeyboardInteractivity = "exclusive"
	KeyboardOnDemand  KeyboardInteractivity = "on_demand"
)

// Layer is one mapped layer surface.
type Layer struct {
	ID        uint64                `json:"id"`
	Namespace string                `json:"namespace"`
	Layer     LayerLevel            `json:"layer"`
	Output    string                `json:"output"`
	Rect      Rect                  `json:"rect"`
	Keyboard  KeyboardInteractivity `json:"keyboard_interactivity"`
}

// CastKind is what a CastTarget names.
type CastKind string

// The kinds of cast target.
const (
	CastNone   CastKind = "none"
	CastWindow CastKind = "window"
	CastOutput CastKind = "output"
)

// CastTarget is what the dynamic cast source shows: Window with
// CastWindow, Output with CastOutput.
type CastTarget struct {
	Kind   CastKind `json:"kind"`
	Window WindowID `json:"window,omitempty"`
	Output string   `json:"output,omitempty"`
}

// ConfigProblems is what is wrong with the config file: Rejected when
// lys-wm kept the previous config over it.
type ConfigProblems struct {
	Rejected bool     `json:"rejected"`
	Messages []string `json:"messages"`
}

// Bind is one bind of the loaded config: Submap is ""
// for the default binds, Chord is as written, Action is the action it
// runs as dispatch takes it, and Description is "" where the config
// gives none.
type Bind struct {
	Submap      string `json:"submap"`
	Chord       string `json:"chord"`
	Action      string `json:"action"`
	Description string `json:"description"`
}

// BindDetails is all that lys-wm answers of a bind: its flags as the
// config names them, and the times its long_press and cooldown take.
type BindDetails struct {
	Bind
	Flags       []string `json:"flags"`
	LongPressMS int64    `json:"long_press_ms,omitempty"`
	CooldownMS  int64    `json:"cooldown_ms,omitempty"`
}
