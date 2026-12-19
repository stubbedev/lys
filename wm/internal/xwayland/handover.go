package xwayland

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"maps"
	"slices"

	"github.com/stubbedev/lys/wm/internal/data"
	sw "github.com/stubbedev/lys/wm/internal/protocol/server/wayland"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/internal/surface"
	"github.com/stubbedev/lys/wm/internal/xdamage"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

type WMState struct {
	Root       xproto.Window
	RootVisual xproto.Visualid
	IDBase     uint32
	IDMask     uint32
	Retained   []uint32
	Atoms      []uint32
	Windows    []WindowState
	Clients    []xproto.Window
	Stacking   []xproto.Window
	Focused    xproto.Window
	Order      []xproto.Window
	WorkArea   image.Rectangle
	Check      xproto.Window
	Sel        xproto.Window
	Proxy      xproto.Window
	TrayWindow xproto.Window
	Selections []SelectionState
	Tray       *TrayState
}

type WindowState struct {
	ID       xproto.Window
	Serial   uint64
	Surface  uint32
	Override bool
	Managed  bool
	Mapped   bool
	Shown    bool
	Docked   bool
	Remap    bool
	Hung     bool
	Rect     image.Rectangle
	Applied  State
	Props    map[string][]byte
}

type SelectionState struct {
	Kind   data.Kind
	Owned  bool
	Source *SourceState
}

type SourceState struct {
	Mimes []string
	Atoms map[string]uint32
}

type TrayState struct {
	Owned bool
	Icons []TrayIconState
}

type TrayIconState struct {
	ID        xproto.Window
	Container xproto.Window
	Colormap  xproto.Colormap
	Embedded  bool
	Viewable  bool
	OwnUnmaps int
	Image     *ImageState
}

type ImageState struct {
	Rect   image.Rectangle
	Stride int
	Pix    []byte
}

func atomIndex() map[string]atom {
	out := make(map[string]atom, atomCount)
	for a := range atomCount {
		out[atomNames[a]] = a
	}
	return out
}

func (m *wm) handoverState() *WMState {
	retained := slices.Clone(m.retained)
	if m.ids.base != 0 && !slices.Contains(retained, m.ids.base) {
		retained = append(retained, m.ids.base)
	}
	st := &WMState{
		Root: m.root, RootVisual: m.rootVisual, IDBase: m.ids.base, IDMask: m.ids.mask, Retained: retained,
		Clients: slices.Clone(m.clients), Stacking: slices.Clone(m.stacking), Focused: m.focused, WorkArea: m.workArea,
		Check: m.check, Sel: m.sel, Proxy: m.proxy, TrayWindow: m.trayWindow,
	}
	st.Atoms = make([]uint32, atomCount)
	for i, a := range m.atoms {
		st.Atoms[i] = uint32(a)
	}
	seen := map[xproto.Window]bool{}
	for _, id := range slices.Sorted(maps.Keys(m.windows)) {
		if !m.foreign(id) {
			continue
		}
		st.Windows = append(st.Windows, m.windowState(m.windows[id]))
		seen[id] = true
	}
	if m.tray != nil {
		for _, id := range slices.Sorted(maps.Keys(m.tray.icons)) {
			container := m.tray.icons[id].container
			if container == 0 || seen[container] {
				continue
			}
			if w, ok := m.windows[container]; ok {
				st.Windows = append(st.Windows, m.windowState(w))
				seen[container] = true
			}
		}
	}
	for _, sel := range m.selections {
		if sel == nil {
			continue
		}
		ss := SelectionState{Kind: sel.kind, Owned: sel.owned}
		switch {
		case sel.owned && (sel.wayland != nil || len(sel.targets) > 0):
			ss.Source = &SourceState{Atoms: make(map[string]uint32, len(sel.targets))}
			if sel.wayland != nil {
				ss.Source.Mimes = slices.Clone(sel.wayland.Mimes())
			}
			for a, mime := range sel.targets {
				ss.Source.Atoms[mime] = uint32(a)
			}
			if len(ss.Source.Mimes) == 0 && len(ss.Source.Atoms) > 0 {
				ss.Source.Mimes = slices.Sorted(maps.Keys(ss.Source.Atoms))
			}
		case !sel.owned && sel.x != nil:
			ss.Source = &SourceState{Mimes: slices.Clone(sel.x.mimes), Atoms: make(map[string]uint32, len(sel.x.atoms))}
			for mime, a := range sel.x.atoms {
				ss.Source.Atoms[mime] = uint32(a)
			}
		}
		st.Selections = append(st.Selections, ss)
	}
	if m.tray != nil {
		ts := &TrayState{Owned: m.tray.owned}
		for _, id := range slices.Sorted(maps.Keys(m.tray.icons)) {
			ti := m.tray.icons[id]
			is := TrayIconState{ID: id, Container: ti.container, Colormap: ti.colormap, Embedded: ti.embedded, Viewable: ti.viewable, OwnUnmaps: ti.ownUnmaps}
			if ti.image != nil {
				is.Image = &ImageState{Rect: ti.image.Rect, Stride: ti.image.Stride, Pix: slices.Clone(ti.image.Pix)}
			}
			ts.Icons = append(ts.Icons, is)
		}
		st.Tray = ts
	}
	return st
}

func (m *wm) windowState(w *Window) WindowState {
	ws := WindowState{
		ID: w.id, Serial: w.serial, Override: w.override, Managed: w.managed, Mapped: w.mapped, Shown: w.shown,
		Docked: w.docked, Remap: w.remap, Hung: w.hung, Rect: w.rect, Applied: w.applied,
	}
	if w.surface != nil {
		ws.Surface = uint32(w.surface.Resource().Base().ID())
	}
	if len(w.raw) > 0 || len(w.props.states) > 0 {
		ws.Props = make(map[string][]byte, len(w.raw)+1)
		for a, v := range w.raw {
			ws.Props[a.String()] = slices.Clone(v)
		}
		states := make([]byte, 0, 4*len(w.props.states))
		for _, a := range w.props.states {
			states = binary.LittleEndian.AppendUint32(states, uint32(a))
		}
		ws.Props[atomNetWMState.String()] = states
	}
	return ws
}

func (s *Server) RestoreHandover() error {
	st, p := s.handover, s.proc
	if st == nil || p == nil {
		return nil
	}
	if len(st.Atoms) != int(atomCount) {
		return fmt.Errorf("xwayland: the handover carries %d atoms, this lys-wm knows %d", len(st.Atoms), atomCount)
	}
	var a atoms
	for i, v := range st.Atoms {
		a[i] = xproto.Atom(v)
	}
	names := atomIndex()
	m := &wm{
		root: st.Root, rootVisual: st.RootVisual, atoms: a, ids: idSpace{base: st.IDBase, mask: st.IDMask}, retained: slices.Clone(st.Retained),
		windows: map[xproto.Window]*Window{}, shell: s.shell, windowEvents: s.opts.Listener, selectionEvents: s.opts.Listener,
		drags: s.opts.Listener, trayTaps: s.opts.Listener, loop: s.loop, client: s.clientOf(p), report: s.report,
		post: func(func(*wm) error) {}, transfer: s.opts.TransferTimeout, outgoing: map[outKey]*outgoing{},
		clients: slices.Clone(st.Clients), stacking: slices.Clone(st.Stacking), focused: st.Focused, workArea: st.WorkArea,
	}
	for _, ws := range st.Windows {
		w := &Window{
			wm: m, id: ws.ID, override: ws.Override, managed: ws.Managed, mapped: ws.Mapped, shown: ws.Shown,
			docked: ws.Docked, remap: ws.Remap, hung: ws.Hung, rect: ws.Rect, applied: ws.Applied, serial: ws.Serial,
		}
		if ws.Surface != 0 {
			if sf, ok := s.shell.Surface(ws.Serial); ok {
				w.surface = sf
			} else if sf := s.surfaceByID(m.client, ws.Surface); sf != nil {
				w.surface = sf
				s.shell.adopt(ws.Serial, sf)
			}
		}
		raw := rawProps{}
		for name, v := range ws.Props {
			if atom, ok := names[name]; ok {
				raw[atom] = v
			}
		}
		if len(raw) > 0 {
			m.setProps(w, raw)
		}
		m.windows[w.id] = w
	}
	s.restoring = m
	for _, ws := range st.Windows {
		w := m.windows[ws.ID]
		if w.shown && !w.docked && w.surface != nil {
			if err := s.opts.Listener.XWindowMapped(w); err != nil {
				return fmt.Errorf("xwayland: restore window %#x: %w", w.id, err)
			}
		}
	}
	return nil
}

func (s *Server) surfaceByID(c *server.Client, id uint32) *surface.Surface {
	if c == nil {
		return nil
	}
	for _, r := range c.Objects() {
		res, ok := r.(*sw.WlSurface)
		if !ok || uint32(res.Base().ID()) != id {
			continue
		}
		if sf, err := surface.From(res); err == nil {
			return sf
		}
	}
	return nil
}

func (m *wm) restoreState(st *WMState, c *xconn, host Tray) {
	m.x, m.root, m.rootVisual = c.x, c.root, c.visual
	m.check, m.sel, m.proxy, m.trayWindow = c.check, c.sel, c.proxy, c.tray
	m.atoms, m.ids = c.atoms, c.ids
	m.tray = newTray(host, c.tray)
	m.post = c.post
	m.report = c.report
	m.reap, m.stall = nil, nil
	for _, k := range []data.Kind{data.Clipboard, data.Primary} {
		m.selections[k] = &selection{kind: k, atom: c.atoms[[]atom{atomClipboard, atomPrimary}[k]]}
	}
	m.dndSel = &selection{atom: c.atoms[atomXdndSelection]}
	if st != nil && st.Tray != nil && m.tray != nil {
		m.tray.owned = st.Tray.Owned
	}
}

func (m *wm) restoreWindows() {
	for _, id := range slices.Sorted(maps.Keys(m.windows)) {
		if !m.foreign(id) {
			continue
		}
		xproto.ChangeWindowAttributes(m.x, id, xproto.CwEventMask, []uint32{xproto.EventMaskPropertyChange})
	}
}

func (m *wm) restoreRoot(st *WMState) error {
	if st == nil {
		return nil
	}
	keep := func(ids []xproto.Window) []xproto.Window {
		if ids == nil {
			return nil
		}
		out := make([]xproto.Window, 0, len(ids))
		for _, id := range ids {
			if _, ok := m.windows[id]; ok {
				out = append(out, id)
			}
		}
		return out
	}
	m.clients, m.stacking, m.focused = keep(st.Clients), keep(st.Stacking), st.Focused
	if _, ok := m.windows[m.focused]; !ok {
		m.focused = 0
	}
	m.changeWindows(m.root, atomNetClientList, m.clients)
	m.changeWindows(m.root, atomNetClientListStacking, m.stacking)
	m.changeWindows(m.root, atomNetActiveWindow, []xproto.Window{m.focused})
	if m.check != 0 {
		m.changeWindows(m.root, atomNetSupportingWMCheck, []xproto.Window{m.check})
	}
	m.setWorkArea(m.workArea)
	return m.restoreStacking(st.Order)
}

func (m *wm) clientOrder() ([]xproto.Window, error) {
	if m.x == nil {
		return nil, nil
	}
	tree, err := xproto.QueryTree(m.x, m.root).Reply()
	if err != nil {
		return nil, fmt.Errorf("xwayland: list the root's windows: %w", err)
	}
	out := make([]xproto.Window, 0, len(tree.Children))
	for _, id := range tree.Children {
		if m.foreign(id) {
			out = append(out, id)
		}
	}
	return out, nil
}

type merged struct {
	kept   []xproto.Window
	raised []xproto.Window
}

func (r merged) order() []xproto.Window {
	return slices.Concat(r.kept, r.raised)
}

func mergeStacking(captured, current []xproto.Window) merged {
	common := make([][]int, len(captured)+1)
	for i := range common {
		common[i] = make([]int, len(current)+1)
	}
	for i, c := range slices.Backward(captured) {
		for j, w := range slices.Backward(current) {
			if c == w {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}
	kept := make(map[xproto.Window]bool, common[0][0])
	for i, j := 0, 0; i < len(captured) && j < len(current); {
		switch {
		case captured[i] == current[j]:
			kept[current[j]] = true
			i, j = i+1, j+1
		case common[i+1][j] >= common[i][j+1]:
			i++
		default:
			j++
		}
	}
	var r merged
	for _, id := range current {
		if kept[id] {
			r.kept = append(r.kept, id)
		} else {
			r.raised = append(r.raised, id)
		}
	}
	return r
}

func (m *wm) restoreStacking(captured []xproto.Window) error {
	xproto.GrabServer(m.x)
	defer xproto.UngrabServer(m.x)
	current, err := m.clientOrder()
	if err != nil {
		return err
	}
	r := mergeStacking(captured, current)
	if slices.Equal(r.order(), current) {
		return nil
	}
	below := []uint32{uint32(r.raised[0]), xproto.StackModeBelow}
	cookies := make([]xproto.ConfigureWindowCookie, 0, len(r.kept))
	for _, id := range r.kept {
		cookies = append(cookies, xproto.ConfigureWindowChecked(m.x, id, xproto.ConfigWindowSibling|xproto.ConfigWindowStackMode, below))
	}
	var errs []error
	for _, c := range cookies {
		if err := c.Check(); err != nil {
			if _, gone := errors.AsType[xproto.WindowError](err); gone {
				continue
			}
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (m *wm) restoreSelections(st *WMState) error {
	if st == nil {
		return nil
	}
	var errs []error
	for _, ss := range st.Selections {
		if int(ss.Kind) >= len(m.selections) || m.selections[ss.Kind] == nil {
			continue
		}
		sel := m.selections[ss.Kind]
		if ss.Owned {
			sel.owned = true
			if ss.Source != nil {
				sel.targets = make(map[xproto.Atom]string, len(ss.Source.Atoms))
				for mime, a := range ss.Source.Atoms {
					sel.targets[xproto.Atom(a)] = mime
				}
			}
			continue
		}
		if ss.Source == nil {
			continue
		}
		atoms := make(map[string]xproto.Atom, len(ss.Source.Atoms))
		for mime, a := range ss.Source.Atoms {
			atoms[mime] = xproto.Atom(a)
		}
		src := &xSource{m: m, sel: sel, mimes: slices.Clone(ss.Source.Mimes), atoms: atoms}
		sel.x = src
		if err := m.selectionEvents.SetSelection(sel.kind, src); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (m *wm) restoreTray(st *WMState) error {
	if st == nil || st.Tray == nil || m.tray == nil {
		return nil
	}
	var errs []error
	for _, is := range st.Tray.Icons {
		w, ok := m.windows[is.ID]
		if !ok || !m.foreign(is.ID) || w.override {
			continue
		}
		if err := m.reembedTray(is, w); err != nil {
			look, lookErr := m.iconLook(is.ID)
			if lookErr != nil {
				errs = append(errs, lookErr)
				continue
			}
			if err := m.dockRequested(is.ID, look); err != nil {
				errs = append(errs, err)
				continue
			}
		}
		ti := m.tray.icons[is.ID]
		if ti == nil {
			continue
		}
		ti.embedded, ti.viewable, ti.ownUnmaps = is.Embedded, is.Viewable, is.OwnUnmaps
		if is.Image != nil {
			img := &image.NRGBA{Rect: is.Image.Rect, Stride: is.Image.Stride, Pix: slices.Clone(is.Image.Pix)}
			ti.image = img
			if !w.props.embedHidden {
				icon := m.trayIconOf(w, img)
				ti.item = m.tray.host.Dock(icon, func(b TrayButton) {
					m.post(func(m *wm) error { return m.trayPressed(is.ID, b) })
				})
			}
		}
	}
	return errors.Join(errs...)
}

func (m *wm) reembedTray(is TrayIconState, w *Window) error {
	if is.Container == 0 {
		return errors.New("the handover has no tray container")
	}
	if err := xproto.ChangeWindowAttributesChecked(m.x, is.Container, xproto.CwEventMask, []uint32{containerEvents}).Check(); err != nil {
		return err
	}
	damage, err := m.x.NewId()
	if err != nil {
		return fmt.Errorf("xwayland: allocate the damage object of tray icon %#x: %w", is.ID, err)
	}
	if err := m.hide(w); err != nil {
		return err
	}
	ti := &trayIcon{container: is.Container, colormap: is.Colormap, damage: xdamage.Damage(damage)}
	w.docked, w.managed, w.remap = true, false, false
	m.tray.icons[is.ID] = ti
	m.window(ti.container).docked = true
	x := m.x
	xproto.ChangeSaveSet(x, xproto.SetModeInsert, is.ID)
	xdamage.Create(x, ti.damage, xproto.Drawable(is.ID), xdamage.ReportNonEmpty)
	return nil
}

func (m *wm) iconLook(id xproto.Window) (iconLook, error) {
	a, err := xproto.GetWindowAttributes(m.x, id).Reply()
	if err != nil {
		return iconLook{}, fmt.Errorf("xwayland: read the visual of tray icon %#x: %w", id, err)
	}
	g, err := xproto.GetGeometry(m.x, xproto.Drawable(id)).Reply()
	if err != nil {
		return iconLook{}, fmt.Errorf("xwayland: read the visual of tray icon %#x: %w", id, err)
	}
	return iconLook{depth: g.Depth, visual: a.Visual}, nil
}

func (c *xconn) adoptMissing(m *wm) error {
	x := c.x
	xproto.GrabServer(x)
	defer xproto.UngrabServer(x)
	tree, err := xproto.QueryTree(x, m.root).Reply()
	if err != nil {
		return fmt.Errorf("list the windows Xwayland has: %w", err)
	}
	present := map[xproto.Window]bool{}
	for _, w := range tree.Children {
		present[w] = true
	}
	var check []xproto.Window
	for id := range m.windows {
		if m.foreign(id) && !present[id] {
			check = append(check, id)
		}
	}
	slices.Sort(check)
	for _, id := range check {
		if _, err := xproto.GetWindowAttributes(x, id).Reply(); err != nil {
			if _, gone := errors.AsType[xproto.WindowError](err); gone {
				if err := m.destroyed(id); err != nil {
					return err
				}
				continue
			}
			return fmt.Errorf("check window %#x: %w", id, err)
		}
	}
	var missing []xproto.Window
	for _, w := range tree.Children {
		if m.foreign(w) {
			if _, ok := m.windows[w]; !ok {
				missing = append(missing, w)
			}
		}
	}
	if len(missing) == 0 {
		return nil
	}
	attrs := make([]xproto.GetWindowAttributesCookie, len(missing))
	geoms := make([]xproto.GetGeometryCookie, len(missing))
	for i, w := range missing {
		attrs[i] = xproto.GetWindowAttributes(x, w)
		geoms[i] = xproto.GetGeometry(x, xproto.Drawable(w))
	}
	for i, w := range missing {
		a, aerr := attrs[i].Reply()
		g, gerr := geoms[i].Reply()
		if err := errors.Join(aerr, gerr); err != nil {
			return fmt.Errorf("read window %#x: %w", w, err)
		}
		xproto.ChangeWindowAttributes(x, w, xproto.CwEventMask, []uint32{xproto.EventMaskPropertyChange})
		raw, ok := c.props(w)
		if !ok {
			return fmt.Errorf("read the properties of window %#x", w)
		}
		rect, override := rectOf(g.X, g.Y, g.Width, g.Height), a.OverrideRedirect
		if err := m.created(w, rect, override, raw); err != nil {
			return err
		}
		if a.MapState != xproto.MapStateUnmapped {
			if err := m.remapping(w); err != nil {
				return err
			}
			xproto.UnmapWindow(x, w)
		}
	}
	return nil
}
