// Package ipc serves lys-wm's state, actions and events over a Unix socket as
// JSON lines, for lys-wmctl, bars and scripts.
package ipc

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"math"
	"net"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/wmipc"

	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/virtual"
	"github.com/stubbedev/lys/wm/internal/binds"
	"github.com/stubbedev/lys/wm/internal/wm"
)

type Request struct {
	Request  wmipc.Kind  `json:"request"`
	Action   string      `json:"action,omitempty"`
	Actions  []string    `json:"actions,omitempty"`
	Snapshot bool        `json:"snapshot,omitempty"`
	Window   wm.WindowID `json:"window,omitempty"`
	Size     int         `json:"size,omitempty"`
	Binary   string      `json:"binary,omitempty"`
	DropX11  bool        `json:"drop_x11,omitempty"`
	Notice   bool        `json:"notice,omitempty"`
	Name     string      `json:"name,omitempty"`
	Mode     *wmipc.Mode `json:"mode,omitempty"`
	Scale    float64     `json:"scale,omitempty"`

	WorkspaceLayout *wmipc.WorkspaceLayout `json:"workspace_layout,omitempty"`
}

type OutputSpec struct {
	Name       string
	Size       image.Point
	RefreshMHz int32
	Scale      float64
}

type CreatedOutput struct {
	Name string `json:"name"`
}

type UpgradeRequest struct {
	Binary  string
	DropX11 bool
	Notice  bool
}

type UpgradeResult struct {
	PID       int    `json:"pid"`
	Binary    string `json:"binary"`
	Clients   int    `json:"clients"`
	Windows   int    `json:"windows"`
	Unchanged bool   `json:"unchanged,omitempty"`
	Refused   string `json:"refused,omitempty"`
}

var ErrBadRequest = errors.New("ipc: bad request")

type iconRequest struct {
	window wm.WindowID
	size   int
}

type request interface {
	serve(s *Server, conn *net.UnixConn, r *bufio.Reader)
}

type queryRequest struct {
	kind   wmipc.Kind
	answer func(Snapshot) any
}

type watchRequest struct{ snapshot bool }

type pickRequest struct{}

type upgradeRequest UpgradeRequest

type captureRequest struct{}

type binaryRequest struct{}

type dispatchRequest struct{ actions []wm.Action }

type createOutputRequest struct{ spec OutputSpec }

type removeOutputRequest struct{ name string }

type requestKind struct {
	kind  wmipc.Kind
	parse func(Request) (request, error)
}

func query(k wmipc.Kind, answer func(Snapshot) any) requestKind {
	return requestKind{k, func(Request) (request, error) { return queryRequest{kind: k, answer: answer}, nil }}
}

func plain(k wmipc.Kind, r request) requestKind {
	return requestKind{k, func(Request) (request, error) { return r, nil }}
}

var requestKinds = []requestKind{
	query(wmipc.KindVersion, func(Snapshot) any { return wmipc.Version }),
	query(wmipc.KindOutputs, func(s Snapshot) any { return nonNil(s.Outputs) }),
	query(wmipc.KindWorkspaces, func(s Snapshot) any { return nonNil(s.Workspaces) }),
	query(wmipc.KindWindows, func(s Snapshot) any { return nonNil(s.Windows) }),
	query(wmipc.KindActiveWindow, func(s Snapshot) any {
		if w, ok := s.active(); ok {
			return w
		}
		return nil
	}),
	query(wmipc.KindSubmap, func(s Snapshot) any { return s.Submap }),
	query(wmipc.KindLayout, func(s Snapshot) any { return s.KeyboardLayouts.Layout() }),
	query(wmipc.KindKeyboardLayouts, func(s Snapshot) any {
		return wmipc.KeyboardLayouts{Names: nonNil(s.KeyboardLayouts.Names), Active: s.KeyboardLayouts.Active}
	}),
	query(wmipc.KindLocks, func(s Snapshot) any { return s.Locks }),
	query(wmipc.KindReducedMotion, func(s Snapshot) any { return s.ReducedMotion }),
	{wmipc.KindDispatch, parseDispatch},
	{wmipc.KindWatch, func(raw Request) (request, error) { return watchRequest{snapshot: raw.Snapshot}, nil }},
	{wmipc.KindIcon, func(raw Request) (request, error) { return iconRequest{window: raw.Window, size: raw.Size}, nil }},
	query(wmipc.KindOverview, func(s Snapshot) any { return s.Overview }),
	query(wmipc.KindScratchpads, func(s Snapshot) any { return nonNil(s.Scratchpads) }),
	query(wmipc.KindConfigProblems, func(s Snapshot) any {
		return ConfigProblems{Rejected: s.ConfigProblems.Rejected, Messages: nonNil(s.ConfigProblems.Messages)}
	}),
	{wmipc.KindUpgrade, func(raw Request) (request, error) {
		return upgradeRequest{Binary: raw.Binary, DropX11: raw.DropX11, Notice: raw.Notice}, nil
	}},
	{wmipc.KindCreateOutput, parseCreateOutput},
	{wmipc.KindRemoveOutput, parseRemoveOutput},
	plain(wmipc.KindCapture, captureRequest{}),
	query(wmipc.KindLayers, func(s Snapshot) any { return nonNil(s.Layers) }),
	query(wmipc.KindDevices, func(s Snapshot) any { return nonNil(s.Devices) }),
	plain(wmipc.KindPickWindow, pickRequest{}),
	query(wmipc.KindBinds, func(s Snapshot) any { return nonNil(s.Binds) }),
	query(wmipc.KindCastTarget, func(s Snapshot) any { return s.CastTarget }),
	query(wmipc.KindFlips, func(s Snapshot) any { return nonNil(s.Flips) }),
	plain(wmipc.KindBinary, binaryRequest{}),
	plain(wmipc.KindWorkspaceLayouts, workspaceLayoutsRequest{}),
	{wmipc.KindSetWorkspaceLayout, parseSetWorkspaceLayout},
}

func parseRequest(line []byte) (request, error) {
	var raw Request
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBadRequest, err)
	}
	i := slices.IndexFunc(requestKinds, func(k requestKind) bool { return k.kind == raw.Request })
	if i < 0 {
		return nil, fmt.Errorf("%w: unknown request %q (known: %s)", ErrBadRequest, raw.Request, kindList())
	}
	if (raw.Request == wmipc.KindDispatch) != ((raw.Action != "") != (len(raw.Actions) > 0)) {
		return nil, fmt.Errorf("%w: only dispatch takes an action or a list of actions, and it needs exactly one of them", ErrBadRequest)
	}
	if raw.Snapshot && raw.Request != wmipc.KindWatch {
		return nil, fmt.Errorf("%w: only watch takes a snapshot", ErrBadRequest)
	}
	icon := raw.Window != 0 && raw.Size > 0
	if raw.Request == wmipc.KindIcon && !icon || raw.Request != wmipc.KindIcon && (raw.Window != 0 || raw.Size != 0) {
		return nil, fmt.Errorf("%w: only icon takes a window and a size, and it needs both, the size above 0", ErrBadRequest)
	}
	if (raw.Request == wmipc.KindUpgrade) != (raw.Binary != "") {
		return nil, fmt.Errorf("%w: only upgrade takes a binary, and it needs one", ErrBadRequest)
	}
	if raw.Request != wmipc.KindUpgrade && (raw.DropX11 || raw.Notice) {
		return nil, fmt.Errorf("%w: only upgrade takes drop_x11 and notice", ErrBadRequest)
	}
	if raw.Request != wmipc.KindCreateOutput && raw.Request != wmipc.KindRemoveOutput && (raw.Name != "" || raw.Mode != nil || raw.Scale != 0) {
		return nil, fmt.Errorf("%w: only createoutput and removeoutput take a name, and only createoutput a mode and a scale", ErrBadRequest)
	}
	if (raw.Request == wmipc.KindSetWorkspaceLayout) != (raw.WorkspaceLayout != nil) {
		return nil, fmt.Errorf("%w: only setworkspacelayout takes a workspace_layout, and it needs one", ErrBadRequest)
	}
	return requestKinds[i].parse(raw)
}

func parseDispatch(raw Request) (request, error) {
	if raw.Action != "" {
		raw.Actions = []string{raw.Action}
	}
	actions := make([]wm.Action, len(raw.Actions))
	for i, text := range raw.Actions {
		a, err := wm.ParseAction(text)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrBadRequest, batchError(len(raw.Actions), i, text, err))
		}
		actions[i] = a
	}
	return dispatchRequest{actions: actions}, nil
}

func parseCreateOutput(raw Request) (request, error) {
	m := raw.Mode
	if m == nil || m.Width <= 0 || m.Height <= 0 || m.RefreshMHz <= 0 {
		return nil, fmt.Errorf("%w: createoutput needs a mode with a width, a height and a refresh_mhz above 0", ErrBadRequest)
	}
	if err := virtual.Fits(backend.Mode{Size: image.Pt(m.Width, m.Height), RefreshMHz: m.RefreshMHz}); err != nil {
		return nil, fmt.Errorf("%w: createoutput: %w", ErrBadRequest, err)
	}
	if raw.Scale < 0 {
		return nil, fmt.Errorf("%w: createoutput's scale %g is negative", ErrBadRequest, raw.Scale)
	}
	return createOutputRequest{spec: OutputSpec{Name: raw.Name, Size: image.Pt(m.Width, m.Height), RefreshMHz: m.RefreshMHz, Scale: raw.Scale}}, nil
}

func parseRemoveOutput(raw Request) (request, error) {
	if raw.Name == "" || raw.Mode != nil || raw.Scale != 0 {
		return nil, fmt.Errorf("%w: removeoutput takes the name of the output and nothing else", ErrBadRequest)
	}
	return removeOutputRequest{name: raw.Name}, nil
}

func ParseMode(s string) (wmipc.Mode, error) {
	size, rate, hasRate := strings.Cut(s, "@")
	w, h, ok := strings.Cut(size, "x")
	width, errW := strconv.Atoi(w)
	height, errH := strconv.Atoi(h)
	if !ok || errW != nil || errH != nil || width <= 0 || height <= 0 {
		return wmipc.Mode{}, fmt.Errorf("ipc: mode %q is not <width>x<height>[@<hz>]", s)
	}
	m := wmipc.Mode{Width: width, Height: height}
	if !hasRate {
		return m, nil
	}
	hz, err := strconv.ParseFloat(rate, 64)
	if err != nil || !(hz > 0 && hz*1000 <= math.MaxInt32) {
		return wmipc.Mode{}, fmt.Errorf("ipc: mode %q has no refresh rate in hertz above 0 after the @", s)
	}
	m.RefreshMHz = int32(math.Round(hz * 1000))
	return m, nil
}

func kindList() string {
	names := make([]string, len(requestKinds))
	for i, k := range requestKinds {
		names[i] = string(k.kind)
	}
	return strings.Join(names, ", ")
}

func RectOf(r image.Rectangle) wmipc.Rect {
	return wmipc.Rect{X: r.Min.X, Y: r.Min.Y, Width: r.Dx(), Height: r.Dy()}
}

func RectangleOf(r wmipc.Rect) image.Rectangle {
	return image.Rect(r.X, r.Y, r.X+r.Width, r.Y+r.Height)
}

type Output struct {
	Name         string                   `json:"name"`
	Description  string                   `json:"description"`
	Rect         wmipc.Rect               `json:"rect"`
	Scale        float64                  `json:"scale"`
	Mode         wmipc.Mode               `json:"mode"`
	Workspace    wm.WorkspaceID           `json:"workspace"`
	Focused      bool                     `json:"focused"`
	Powered      bool                     `json:"powered"`
	Shader       string                   `json:"shader,omitempty"`
	ShaderError  string                   `json:"shader_error,omitempty"`
	HDR          bool                     `json:"hdr,omitempty"`
	Zoom         float64                  `json:"zoom,omitempty"`
	Transform    string                   `json:"transform,omitempty"`
	MirrorOf     string                   `json:"mirror_of,omitempty"`
	Capabilities wmipc.OutputCapabilities `json:"capabilities"`
	Primary      bool                     `json:"primary,omitempty"`
}

type Workspace struct {
	ID      wm.WorkspaceID `json:"id"`
	Name    string         `json:"name,omitempty"`
	Output  string         `json:"output"`
	Windows int            `json:"windows"`
	Visible bool           `json:"visible"`
	Focused bool           `json:"focused"`
}

type Scratchpad struct {
	Name    wm.ScratchpadName `json:"name"`
	Output  string            `json:"output"`
	Shown   bool              `json:"shown"`
	Windows int               `json:"windows"`
}

type Window struct {
	ID             wm.WindowID       `json:"id"`
	AppID          string            `json:"app_id"`
	Title          string            `json:"title"`
	PID            int32             `json:"pid"`
	Workspace      wm.WorkspaceID    `json:"workspace"`
	Scratchpad     wm.ScratchpadName `json:"scratchpad,omitempty"`
	Output         string            `json:"output"`
	Rect           wmipc.Rect        `json:"rect"`
	Floating       bool              `json:"floating"`
	Fullscreen     bool              `json:"fullscreen"`
	Maximized      bool              `json:"maximized"`
	ClientFull     bool              `json:"client_fullscreen"`
	Pinned         bool              `json:"pinned"`
	Minimized      bool              `json:"minimized"`
	Asleep         bool              `json:"asleep"`
	Urgent         bool              `json:"urgent"`
	Unresponsive   bool              `json:"unresponsive"`
	Focused        bool              `json:"focused"`
	InhibitsKeys   bool              `json:"inhibits_shortcuts"`
	ContentType    wm.ContentType    `json:"content_type"`
	ContentSource  wm.ContentSource  `json:"content_source"`
	Icon           *Icon             `json:"icon"`
	Stack          *int              `json:"stack,omitempty"`
	SwallowedBy    wm.WindowID       `json:"swallowed_by,omitempty"`
	FocusTimestamp uint64            `json:"focus_timestamp"`
	Group          *Group            `json:"group"`
}

type Group struct {
	ID     uint64 `json:"id"`
	Layout string `json:"layout"`
	Index  int    `json:"index"`
}

type LayerLevel string

const (
	LayerBackground LayerLevel = "background"
	LayerBottom     LayerLevel = "bottom"
	LayerTop        LayerLevel = "top"
	LayerOverlay    LayerLevel = "overlay"
)

type KeyboardInteractivity string

const (
	KeyboardNone      KeyboardInteractivity = "none"
	KeyboardExclusive KeyboardInteractivity = "exclusive"
	KeyboardOnDemand  KeyboardInteractivity = "on_demand"
)

type Layer struct {
	ID        uint64                `json:"id"`
	Namespace string                `json:"namespace"`
	Layer     LayerLevel            `json:"layer"`
	Output    string                `json:"output"`
	Rect      wmipc.Rect            `json:"rect"`
	Keyboard  KeyboardInteractivity `json:"keyboard_interactivity"`
}

type CastKind string

const (
	CastNone   CastKind = "none"
	CastWindow CastKind = "window"
	CastOutput CastKind = "output"
)

type CastTarget struct {
	Kind   CastKind    `json:"kind"`
	Window wm.WindowID `json:"window,omitempty"`
	Output string      `json:"output,omitempty"`
}

type Device struct {
	Name         string             `json:"name"`
	Capabilities []wmipc.Capability `json:"capabilities"`
	Class        wmipc.DeviceClass  `json:"class"`
	Layout       *wmipc.Layout      `json:"layout,omitempty"`
}

type Icon struct {
	Serial uint64 `json:"serial"`
	Name   string `json:"name,omitempty"`
	Sizes  []int  `json:"sizes,omitempty"`
}

func (i *Icon) serial() uint64 {
	if i == nil {
		return 0
	}
	return i.Serial
}

type IconImage struct {
	Size  int    `json:"size"`
	Scale int    `json:"scale"`
	PNG   []byte `json:"png"`
}

type Snapshot struct {
	Outputs         []Output
	Workspaces      []Workspace
	Scratchpads     []Scratchpad
	ShowDesktop     []string
	Windows         []Window
	Layers          []Layer
	CastTarget      CastTarget
	Devices         []Device
	Binds           []Bind
	Flips           []OutputFlips
	MRU             []wm.WindowID
	Switcher        *Switcher
	Submap          string
	KeyboardLayouts wmipc.KeyboardLayouts
	Locks           wmipc.Locks
	ReducedMotion   bool
	Overview        bool
	ConfigProblems  ConfigProblems
}

type OutputFlips struct {
	Output string `json:"output"`
	Flips  uint64 `json:"flips"`
}

type ConfigProblems struct {
	Rejected bool     `json:"rejected"`
	Messages []string `json:"messages"`
}

func (s Snapshot) active() (Window, bool) {
	i := slices.IndexFunc(s.Windows, func(w Window) bool { return w.Focused })
	if i < 0 {
		return Window{}, false
	}
	return s.Windows[i], true
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func batchError(n, i int, action string, err error) error {
	if n == 1 {
		return err
	}
	return fmt.Errorf("action %d (%s): %w", i, action, err)
}

type Bind struct {
	Submap      string   `json:"submap"`
	Chord       string   `json:"chord"`
	Action      string   `json:"action"`
	Description string   `json:"description"`
	Flags       []string `json:"flags"`
	LongPressMS int64    `json:"long_press_ms,omitempty"`
	CooldownMS  int64    `json:"cooldown_ms,omitempty"`
}

func BindOf(b binds.Bind) Bind {
	return Bind{
		Submap: b.Submap, Chord: b.Text, Action: b.Action.String(), Description: b.Description, Flags: b.Flags.Names(),
		LongPressMS: b.Flags.LongPress.Milliseconds(), CooldownMS: b.Flags.Cooldown.Milliseconds(),
	}
}

func sameBinds(a, b []Bind) bool {
	return slices.EqualFunc(a, b, func(x, y Bind) bool {
		return x.Submap == y.Submap && x.Chord == y.Chord && x.Action == y.Action && x.Description == y.Description &&
			x.LongPressMS == y.LongPressMS && x.CooldownMS == y.CooldownMS && slices.Equal(x.Flags, y.Flags)
	})
}

type Switcher struct {
	Selected wm.WindowID `json:"selected"`
	Title    string      `json:"title"`
}
