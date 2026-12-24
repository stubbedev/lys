// Package ipc serves lys-wm's state, actions and events over a Unix socket as
// JSON lines: the server side of lib/wmipc.
package ipc

import (
	"bufio"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"image"
	"net"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/virtual"
	"github.com/stubbedev/lys/wm/internal/binds"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/wm"
)

type OutputSpec struct {
	Name       string
	Size       image.Point
	RefreshMHz int32
	Scale      float64
}

type request interface {
	serve(s *Server, conn *net.UnixConn, r *bufio.Reader)
}

type queryRequest struct {
	kind   wmipc.Kind
	answer func(Snapshot) (any, error)
}

type watchRequest wmipc.WatchParams

type watchKindsRequest wmipc.SetWatchKindsParams

type iconRequest wmipc.IconParams

type pickRequest struct{}

type upgradeRequest wmipc.UpgradeParams

type captureRequest struct{}

type binaryRequest struct{}

type dispatchRequest struct{ actions []wm.Action }

type createOutputRequest struct{ spec OutputSpec }

// OutputChange is what of an output changes: a nil field, and a scale of 0,
// for nothing.
type OutputChange struct {
	Name      string
	Enabled   *bool
	Mode      *OutputMode
	Scale     float64
	Transform *render.Transform
}

// OutputMode is a mode to look for among those of an output, a rate of 0 for
// its fastest.
type OutputMode struct {
	Size       image.Point
	RefreshMHz int32
}

type setOutputRequest struct{ change OutputChange }

type outputModesRequest struct{}

type removeOutputRequest wmipc.RemoveOutputParams

type requestKind struct {
	kind  wmipc.Kind
	parse func(params jsontext.Value) (request, error)
}

func with[P any](k wmipc.Kind, parse func(P) (request, error)) requestKind {
	return requestKind{k, func(raw jsontext.Value) (request, error) {
		if len(raw) == 0 {
			var none P
			return parse(none)
		}
		var params P
		if err := decodeStrictly(raw, &params); err != nil {
			return nil, fmt.Errorf("the params: %w", err)
		}
		return parse(params)
	}}
}

func plain(k wmipc.Kind, r request) requestKind {
	return with(k, func(wmipc.None) (request, error) { return r, nil })
}

func query(k wmipc.Kind, answer func(Snapshot) any) requestKind {
	return plain(k, queryRequest{kind: k, answer: func(s Snapshot) (any, error) { return answer(s), nil }})
}

var requestKinds = []requestKind{
	query(wmipc.KindVersion, func(Snapshot) any { return wmipc.Version }),
	query(wmipc.KindOutputs, func(s Snapshot) any { return nonNil(s.Outputs) }),
	query(wmipc.KindWorkspaces, func(s Snapshot) any { return nonNil(s.Workspaces) }),
	query(wmipc.KindWindows, func(s Snapshot) any { return nonNil(s.Windows) }),
	plain(wmipc.KindActiveWindow, queryRequest{kind: wmipc.KindActiveWindow, answer: activeWindow}),
	query(wmipc.KindSubmap, func(s Snapshot) any { return s.Submap }),
	query(wmipc.KindLayout, func(s Snapshot) any { return s.KeyboardLayouts.Layout() }),
	query(wmipc.KindKeyboardLayouts, func(s Snapshot) any {
		return wmipc.KeyboardLayouts{Names: nonNil(s.KeyboardLayouts.Names), Active: s.KeyboardLayouts.Active}
	}),
	query(wmipc.KindLocks, func(s Snapshot) any { return s.Locks }),
	query(wmipc.KindReducedMotion, func(s Snapshot) any { return s.ReducedMotion }),
	with(wmipc.KindDispatch, parseDispatch),
	with(wmipc.KindWatch, parseWatch),
	with(wmipc.KindSetWatchKinds, parseSetWatchKinds),
	with(wmipc.KindIcon, parseIcon),
	query(wmipc.KindOverview, func(s Snapshot) any { return s.Overview }),
	query(wmipc.KindScratchpads, func(s Snapshot) any { return nonNil(s.Scratchpads) }),
	query(wmipc.KindConfigProblems, func(s Snapshot) any { return listed(s.ConfigProblems) }),
	with(wmipc.KindUpgrade, parseUpgrade),
	with(wmipc.KindCreateOutput, parseCreateOutput),
	with(wmipc.KindRemoveOutput, parseRemoveOutput),
	plain(wmipc.KindCapture, captureRequest{}),
	query(wmipc.KindLayers, func(s Snapshot) any { return nonNil(s.Layers) }),
	query(wmipc.KindDevices, func(s Snapshot) any { return nonNil(s.Devices) }),
	plain(wmipc.KindPickWindow, pickRequest{}),
	query(wmipc.KindBinds, func(s Snapshot) any { return nonNil(s.Binds) }),
	query(wmipc.KindCastTarget, func(s Snapshot) any { return s.CastTarget }),
	query(wmipc.KindFlips, func(s Snapshot) any { return nonNil(s.Flips) }),
	plain(wmipc.KindBinary, binaryRequest{}),
	plain(wmipc.KindOutputModes, outputModesRequest{}),
	with(wmipc.KindSetOutput, parseSetOutput),
	plain(wmipc.KindWorkspaceLayouts, workspaceLayoutsRequest{}),
	with(wmipc.KindSetWorkspaceLayout, parseSetWorkspaceLayout),
}

func decodeStrictly(line []byte, into any) error {
	err := json.Unmarshal(line, into, json.RejectUnknownMembers(true))
	if at, unknown := errors.AsType[*json.SemanticError](err); unknown && errors.Is(at.Err, json.ErrUnknownName) {
		return fmt.Errorf("unknown field %q", at.JSONPointer.LastToken())
	}
	return err
}

func parseRequest(line []byte) (request, error) {
	var raw wmipc.Request[jsontext.Value]
	if err := decodeStrictly(line, &raw); err != nil {
		return nil, fmt.Errorf("%w: %w", wmipc.ErrInvalid, err)
	}
	i := slices.IndexFunc(requestKinds, func(k requestKind) bool { return k.kind == raw.Request })
	if i < 0 {
		return nil, fmt.Errorf("%w %q (known: %s)", wmipc.ErrUnknownRequest, raw.Request, kindList())
	}
	req, err := requestKinds[i].parse(raw.Params)
	if err != nil {
		return nil, invalid(raw.Request, err)
	}
	return req, nil
}

func invalid(kind wmipc.Kind, err error) error {
	if _, coded := errors.AsType[*wmipc.Error](err); coded {
		return fmt.Errorf("%s: %w", kind, err)
	}
	return fmt.Errorf("%w: %s: %w", wmipc.ErrInvalid, kind, err)
}

func activeWindow(s Snapshot) (any, error) {
	if w := s.active(); w != nil {
		return *w, nil
	}
	return nil, wmipc.NotFound("no window has the focus")
}

func parseDispatch(p wmipc.DispatchParams) (request, error) {
	if len(p.Actions) == 0 {
		return nil, errors.New("needs at least one action")
	}
	actions := make([]wm.Action, len(p.Actions))
	for i, text := range p.Actions {
		a, err := wm.ParseAction(text)
		if err == nil && p.Window != nil {
			a, err = onWindow(*p.Window, a)
		}
		if err != nil {
			return nil, batchError(len(p.Actions), i, text, err)
		}
		actions[i] = a
	}
	return dispatchRequest{actions: actions}, nil
}

func onWindow(window wm.WindowID, a wm.Action) (wm.Action, error) {
	on, ok := a.(wm.WindowAction)
	if !ok {
		return nil, fmt.Errorf("%s acts on no window", a)
	}
	return wm.OnWindowAction{Window: window, Action: on}, nil
}

func parseWatch(p wmipc.WatchParams) (request, error) {
	return watchRequest(p), declared(p.Kinds)
}

func parseSetWatchKinds(p wmipc.SetWatchKindsParams) (request, error) {
	if p.Stream == "" {
		return nil, errors.New("needs the stream that watch answered")
	}
	return watchKindsRequest(p), declared(p.Kinds)
}

func declared(kinds wmipc.Kinds) error {
	for _, kind := range kinds {
		if !kind.Declared() {
			return fmt.Errorf("unknown event %q", kind)
		}
	}
	return nil
}

func parseIcon(p wmipc.IconParams) (request, error) {
	if p.Window == 0 || p.Size <= 0 {
		return nil, errors.New("needs a window and a size above 0")
	}
	return iconRequest(p), nil
}

func parseUpgrade(p wmipc.UpgradeParams) (request, error) {
	if p.Binary == "" {
		return nil, errors.New("needs a binary")
	}
	return upgradeRequest(p), nil
}

func parseCreateOutput(p wmipc.CreateOutputParams) (request, error) {
	m := p.Mode
	if m.Width <= 0 || m.Height <= 0 || m.RefreshMHz <= 0 {
		return nil, errors.New("needs a mode with a width, a height and a refresh_mhz above 0")
	}
	if err := virtual.Fits(backend.Mode{Size: image.Pt(m.Width, m.Height), RefreshMHz: m.RefreshMHz}); err != nil {
		return nil, err
	}
	if p.Scale < 0 {
		return nil, fmt.Errorf("scale %g is negative", p.Scale)
	}
	return createOutputRequest{spec: OutputSpec{Name: p.Name, Size: image.Pt(m.Width, m.Height), RefreshMHz: m.RefreshMHz, Scale: p.Scale}}, nil
}

func parseSetOutput(p wmipc.SetOutputParams) (request, error) {
	change := OutputChange{Name: p.Name, Enabled: p.Enabled, Scale: p.Scale}
	switch {
	case p.Name == "":
		return nil, errNoOutputNamed
	case p.Enabled == nil && p.Mode == nil && p.Scale == 0 && p.Transform == "":
		return nil, errors.New("needs an enabled, a mode, a scale or a transform to change")
	case p.Scale < 0:
		return nil, fmt.Errorf("scale %g is negative", p.Scale)
	}
	if m := p.Mode; m != nil {
		if m.Width <= 0 || m.Height <= 0 || m.RefreshMHz < 0 {
			return nil, errors.New("needs a mode with a width and a height above 0, and no refresh_mhz below it")
		}
		change.Mode = &OutputMode{Size: image.Pt(m.Width, m.Height), RefreshMHz: m.RefreshMHz}
	}
	if p.Transform != "" {
		t, ok := render.ParseTransform(p.Transform)
		if !ok {
			return nil, fmt.Errorf("transform %q is not one of %s", p.Transform, strings.Join(p.Transform.Values(), ", "))
		}
		change.Transform = &t
	}
	return setOutputRequest{change}, nil
}

var errNoOutputNamed = errors.New("needs the name of the output")

func parseRemoveOutput(p wmipc.RemoveOutputParams) (request, error) {
	if p.Name == "" {
		return nil, errNoOutputNamed
	}
	return removeOutputRequest(p), nil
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

func iconSerial(i *wmipc.Icon) uint64 {
	if i == nil {
		return 0
	}
	return i.Serial
}

type Snapshot struct {
	WatchState
	Workspaces []wmipc.Workspace
	Devices    []wmipc.DeviceDetails
	Flips      []wmipc.OutputFlips
}

func listed(p wmipc.ConfigProblems) wmipc.ConfigProblems {
	return wmipc.ConfigProblems{Rejected: p.Rejected, Messages: nonNil(p.Messages)}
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

func BindOf(b binds.Bind) wmipc.BindDetails {
	return wmipc.BindDetails{
		Submap: b.Submap, Chord: b.Text, Action: b.Action.String(), Description: b.Description, Flags: b.Flags.Names(),
		LongPressMS: b.Flags.LongPress.Milliseconds(), CooldownMS: b.Flags.Cooldown.Milliseconds(),
	}
}

func sameBinds(a, b []wmipc.BindDetails) bool {
	return slices.EqualFunc(a, b, func(x, y wmipc.BindDetails) bool {
		return x.Bind == y.Bind && x.LongPressMS == y.LongPressMS && x.CooldownMS == y.CooldownMS && slices.Equal(x.Flags, y.Flags)
	})
}
