package compositor

import (
	"image"
	"slices"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/frametrace"
	"github.com/stubbedev/lys/wm/internal/ipc"
	"github.com/stubbedev/lys/wm/internal/output"
	swlr "github.com/stubbedev/lys/wm/internal/protocol/server/wlrlayershell"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/shell"
	"github.com/stubbedev/lys/wm/internal/tabletinput"
	"github.com/stubbedev/lys/wm/internal/wm"
)

func (c *Compositor) TraceFrames(r *frametrace.Recorder) {
	c.spent()
	c.frames = r
}

type IPCEvents interface {
	Dispatched(a wm.Action)
	Announce(e wmipc.Event)
}

func (c *Compositor) OnIPCEvents(e IPCEvents) {
	c.ipcEvents = e
}

func (c *Compositor) flips(o *output.Output) uint64 {
	if sc, ok := c.scenes[o]; ok {
		return sc.flips
	}
	return 0
}

func (c *Compositor) Snapshot() ipc.Snapshot {
	s := c.wm
	focusedOutput := s.FocusedOutput()
	locks := c.seat.Locks()
	snap := ipc.Snapshot{
		Submap:          c.submap,
		Overview:        c.overviewHolds(),
		KeyboardLayouts: c.keyboardLayouts(),
		Locks:           wmipc.Locks{Caps: locks.Caps, Num: locks.Num, Scroll: locks.Scroll},
		ReducedMotion:   c.animations.Reduced(),
		ConfigProblems:  wmipc.ConfigProblems(c.configProblems),
	}
	primary := c.primary()
	for _, o := range c.outputs {
		b := o.Backend()
		mode := b.State().Mode
		active, _ := s.ActiveOn(b.Name())
		shader, shaderError := c.shaderReport(o)
		snap.Outputs = append(snap.Outputs, wmipc.Output{
			Name:         b.Name(),
			Description:  b.Description(),
			Rect:         ipc.RectOf(o.Logical()),
			Scale:        o.Scale().Float(),
			Mode:         wmipc.Mode{Width: mode.Size.X, Height: mode.Size.Y, RefreshMHz: mode.RefreshMHz},
			Workspace:    int(active),
			Focused:      b.Name() == focusedOutput,
			Powered:      c.Powered(o),
			Shader:       shader,
			ShaderError:  shaderError,
			HDR:          b.State().HDR.Active,
			Zoom:         c.ipcZoom(o),
			Transform:    ipcTransform(o.Transform()),
			Capabilities: c.capabilities[b],
			Primary:      o == primary,
		})
		snap.Flips = append(snap.Flips, wmipc.OutputFlips{Output: b.Name(), Flips: c.flips(o)})
	}
	for _, m := range c.mirrors {
		mode := m.out.State().Mode
		snap.Outputs = append(snap.Outputs, wmipc.Output{
			Name:         m.out.Name(),
			Description:  m.out.Description(),
			Scale:        1,
			Mode:         wmipc.Mode{Width: mode.Size.X, Height: mode.Size.Y, RefreshMHz: mode.RefreshMHz},
			Powered:      m.out.State().Lit(),
			Transform:    ipcTransform(m.transform),
			MirrorOf:     c.mirrorName(m),
			Capabilities: c.capabilities[m.out],
		})
	}
	for _, w := range s.Workspaces() {
		visible := s.Shown(w)
		snap.Workspaces = append(snap.Workspaces, wmipc.Workspace{
			ID:      int(w.ID),
			Name:    s.WorkspaceName(w.ID),
			Output:  w.Output,
			Windows: len(w.Tree.Windows()) + len(w.Floating) + len(w.Minimized),
			Visible: visible,
			Focused: visible && w.Output == focusedOutput,
		})
	}
	for _, o := range c.outputs {
		if c.peeking(o) {
			snap.ShowDesktop = append(snap.ShowDesktop, o.Backend().Name())
		}
	}
	for _, w := range s.Scratchpads() {
		snap.Scratchpads = append(snap.Scratchpads, wmipc.Scratchpad{
			Name:    string(w.Scratch.Name),
			Output:  w.Output,
			Shown:   s.Shown(w),
			Windows: len(w.Tree.Windows()) + len(w.Floating) + len(w.Minimized),
		})
	}
	focused, hasFocus := s.Focused()
	stack := c.stacking()
	for _, w := range c.windows {
		id, ok := s.WorkspaceOf(w.id)
		if !ok {
			continue
		}
		ws, _ := s.Workspace(id)
		if ws.Scratch.Name != "" {
			id = 0
		}
		contentType, contentSource := c.contentOf(w.top.Surface())
		snap.Windows = append(snap.Windows, wmipc.WindowDetails{
			ID:                w.id,
			AppID:             w.top.AppID(),
			Title:             w.top.Title(),
			PID:               w.top.pid(),
			Workspace:         int(id),
			Scratchpad:        string(ws.Scratch.Name),
			Output:            ws.Output,
			Rect:              ipc.RectOf(w.goal),
			Floating:          s.Floats(w.id),
			Fullscreen:        s.Fullscreen(w.id),
			Maximized:         s.Maximized(w.id),
			ClientFullscreen:  s.Fullscreen(w.id) || s.FakeFullscreen(w.id),
			Pinned:            s.Pinned(w.id),
			Minimized:         s.Minimized(w.id),
			Asleep:            w.rest.asleep,
			Urgent:            w.urgent,
			Unresponsive:      w.hung,
			Focused:           hasFocus && w.id == focused,
			InhibitsShortcuts: c.inhibiting != nil && c.inhibiting.surface == w.top.Surface(),
			ContentType:       contentType,
			ContentSource:     contentSource,
			Icon:              ipcIcon(w.top.Icon()),
			Stack:             stackOf(stack, w.id),
			SwallowedBy:       swallowedBy(s, w.id),
			FocusTimestamp:    c.mru.stamp(w.id),
			Group:             ipcGroup(ws, w.id),
		})
	}
	snap.Layers = c.ipcLayers()
	snap.CastTarget = c.ipcCastTarget()
	snap.Devices = c.ipcDevices()
	snap.Binds = c.ipcBinds
	snap.MRU = slices.Clone(c.mru.order)
	snap.Switcher = c.ipcSwitcher()
	return snap
}

func (c *Compositor) WorkspaceLayouts() []wm.WorkspaceLayout {
	return c.wm.WorkspaceLayouts()
}

func ipcGroup(ws wm.Workspace, id wm.WindowID) *wmipc.Group {
	m, ok := ws.Tree.MembershipOf(id)
	if !ok {
		return nil
	}
	return &wmipc.Group{ID: uint64(uint32(ws.ID))<<32 | uint64(m.Group), Layout: wmipc.GroupLayout(m.Layout.String()), Index: m.Index} //nolint:gosec // workspace IDs fit in 32 bits, and scratchpads' negative ones wrap to distinct values
}

var (
	ipcLayerLevels = [...]wmipc.LayerLevel{
		swlr.ZwlrLayerShellV1LayerBackground: wmipc.LayerBackground,
		swlr.ZwlrLayerShellV1LayerBottom:     wmipc.LayerBottom,
		swlr.ZwlrLayerShellV1LayerTop:        wmipc.LayerTop,
		swlr.ZwlrLayerShellV1LayerOverlay:    wmipc.LayerOverlay,
	}
	ipcKeyboard = [...]wmipc.KeyboardInteractivity{
		swlr.ZwlrLayerSurfaceV1KeyboardInteractivityNone:      wmipc.KeyboardNone,
		swlr.ZwlrLayerSurfaceV1KeyboardInteractivityExclusive: wmipc.KeyboardExclusive,
		swlr.ZwlrLayerSurfaceV1KeyboardInteractivityOnDemand:  wmipc.KeyboardOnDemand,
	}
)

func (c *Compositor) ipcLayers() []wmipc.Layer {
	var out []wmipc.Layer
	for _, e := range c.layers {
		if !e.shown() {
			continue
		}
		st := e.surface.Current()
		out = append(out, wmipc.Layer{
			ID:        e.id,
			Namespace: e.surface.Namespace(),
			Layer:     ipcLayerLevels[st.Layer],
			Output:    e.output.Backend().Name(),
			Rect:      ipc.RectOf(e.bounds()),
			Keyboard:  ipcKeyboard[st.Interactivity],
		})
	}
	return out
}

var ipcDeviceClasses = [backend.DeviceClassCount]wmipc.DeviceClass{
	backend.ClassPointer:    wmipc.ClassPointer,
	backend.ClassTouchpad:   wmipc.ClassTouchpad,
	backend.ClassTrackpoint: wmipc.ClassTrackpoint,
}

func ipcDeviceClass(d backend.Device) wmipc.DeviceClass {
	if k, ok := backend.ClassOf(d); ok {
		return ipcDeviceClasses[k]
	}
	return wmipc.ClassNone
}

func (c *Compositor) ipcDevices() []wmipc.DeviceDetails {
	out := make([]wmipc.DeviceDetails, 0, len(c.devices))
	layout := c.keyboardLayouts().Layout()
	for _, d := range c.devices {
		dev := wmipc.DeviceDetails{Name: d.Name(), Capabilities: []wmipc.Capability{}, Class: ipcDeviceClass(d)}
		caps := d.Capabilities()
		if caps.Has(backend.Keyboard) {
			dev.Capabilities, dev.Layout = append(dev.Capabilities, wmipc.CapKeyboard), &layout
		}
		if caps.Has(backend.Pointer) {
			dev.Capabilities = append(dev.Capabilities, wmipc.CapPointer)
		}
		if caps.Has(backend.Touch) {
			dev.Capabilities = append(dev.Capabilities, wmipc.CapTouch)
		}
		if t, ok := d.(tabletinput.Tablet); ok {
			if _, tablet := t.Tablet(); tablet {
				dev.Capabilities = append(dev.Capabilities, wmipc.CapTablet)
			}
		}
		if p, ok := d.(tabletinput.Pad); ok {
			if _, pad := p.Pad(); pad {
				dev.Capabilities = append(dev.Capabilities, wmipc.CapTabletPad)
			}
		}
		out = append(out, dev)
	}
	return out
}

func (c *Compositor) ipcZoom(o *output.Output) float64 {
	if sc, ok := c.scenes[o]; ok && sc.zoom != nil && sc.zoom.told != 1 {
		return sc.zoom.told
	}
	return 0
}

func (c *Compositor) shaderReport(o *output.Output) (path, problem string) {
	s, ok := c.shaders[c.configuredRule(o.Backend()).Shader]
	if !ok {
		return "", ""
	}
	if s.err != nil {
		return s.path, s.err.Error()
	}
	return s.path, ""
}

func ipcIcon(i *shell.Icon) *wmipc.Icon {
	if i == nil {
		return nil
	}
	out := &wmipc.Icon{Serial: i.Serial, Name: i.Name}
	for _, img := range i.Images {
		out.Sizes = append(out.Sizes, img.Pixels())
	}
	return out
}

func (c *Compositor) Icon(id wm.WindowID, size int) (*image.RGBA, int, error) {
	w := c.windowByID(id)
	if w == nil {
		return nil, 0, wmipc.NotFound("compositor: no window %d", id)
	}
	img, ok := w.top.Icon().Best(size)
	if !ok {
		return nil, 0, wmipc.NotFound("compositor: window %d has no icon buffer", id)
	}
	return img.Image, img.Scale, nil
}

func (c *Compositor) keyboardLayouts() wmipc.KeyboardLayouts {
	return wmipc.KeyboardLayouts{Names: c.seat.Keymap().Layouts(), Active: c.seat.Layout()}
}

func (c *Compositor) OnStateChange(f func()) {
	c.changed = f
}

func (c *Compositor) stateChanged() {
	if c.changed != nil {
		c.changed()
	}
}

func (c *Compositor) KeyboardStateChanged() {
	c.stateChanged()
}

var stackLayers = [...]wm.PlacementLayer{wm.LayerFullscreen, wm.LayerMaximized, wm.LayerFloating, wm.LayerTiled}

func (c *Compositor) stacking() map[wm.WindowID]int {
	order := map[wm.WindowID]int{}
	for _, o := range c.outputs {
		n := 0
		for _, scratch := range [...]bool{true, false} {
			for _, layer := range stackLayers {
				for _, w := range slices.Backward(c.stack) {
					if w.scratch == scratch && w.layer == layer && w.visible && !w.minimized && w.output == o {
						order[w.id] = n
						n++
					}
				}
			}
		}
	}
	return order
}

func stackOf(order map[wm.WindowID]int, id wm.WindowID) *int {
	if n, ok := order[id]; ok {
		return &n
	}
	return nil
}

func (c *Compositor) showWindowMenu(w *window, t *shell.Toplevel, r shell.ShowWindowMenu) error {
	if c.ipcEvents == nil || !c.seat.PressSerial(t.Surface().Client(), r.Serial) {
		return nil
	}
	at := c.windowOrigin(w).global(point{float64(r.At.X), float64(r.At.Y)}).pixel()
	c.ipcEvents.Announce(wmipc.WindowMenuEvent{Window: w.id, X: at.X, Y: at.Y})
	return nil
}

func ipcTransform(t render.Transform) string {
	if t == render.Normal {
		return ""
	}
	return t.String()
}
