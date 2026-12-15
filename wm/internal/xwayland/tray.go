package xwayland

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"maps"
	"slices"

	"github.com/stubbedev/lys/wm/internal/xdamage"
	"github.com/stubbedev/lys/wm/third_party/xgb"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

const trayIconSize = 32

const containerEvents = xproto.EventMaskSubstructureNotify | xproto.EventMaskEnterWindow | xproto.EventMaskLeaveWindow

const (
	trayRequestDock      = 0
	trayOrientationHorz  = 0
	xembedEmbeddedNotify = 0
	xembedVersion        = 0
	xembedMapped         = 1 << 0
)

type TrayButton uint8

const (
	TrayButtonLeft TrayButton = iota + 1
	TrayButtonMiddle
	TrayButtonRight
	TrayScrollUp
	TrayScrollDown
	TrayScrollLeft
	TrayScrollRight
)

type TrayIcon struct {
	ID, Title string
	Image     *image.NRGBA
}

type Tray interface {
	Dock(icon TrayIcon, press func(TrayButton)) TrayItem
}

type TrayItem interface {
	Update(icon TrayIcon)
	Close()
}

type tray struct {
	host    Tray
	owner   xproto.Window
	owned   bool
	icons   map[xproto.Window]*trayIcon
	presses []trayPress
}

type trayPress struct {
	icon   xproto.Window
	button TrayButton
	tapped bool
}

type iconLook struct {
	depth  byte
	visual xproto.Visualid
}

type trayIcon struct {
	container xproto.Window
	colormap  xproto.Colormap
	damage    xdamage.Damage
	embedded  bool
	viewable  bool
	ownUnmaps int
	image     *image.NRGBA
	item      TrayItem
}

type undocking uint8

const (
	iconDestroyed undocking = iota
	iconMovedAway
	iconReturned
)

func newTray(host Tray, owner xproto.Window) *tray {
	if host == nil {
		return nil
	}
	return &tray{host: host, owner: owner, owned: true, icons: map[xproto.Window]*trayIcon{}}
}

func trayVisual(screen *xproto.ScreenInfo) xproto.Visualid {
	for _, d := range screen.AllowedDepths {
		if d.Depth != 32 {
			continue
		}
		for _, v := range d.Visuals {
			if v.Class == xproto.VisualClassTrueColor {
				return v.VisualId
			}
		}
	}
	return screen.RootVisual
}

type clientMessage struct {
	window xproto.Window
	typ    xproto.Atom
	data   [5]uint32
}

func (msg clientMessage) send(x *xgb.Conn, dest xproto.Window, mask uint32) {
	ev := xproto.ClientMessageEvent{Format: 32, Window: msg.window, Type: msg.typ, Data: xproto.ClientMessageDataUnionData32New(msg.data[:])}
	xproto.SendEvent(x, false, dest, mask, string(ev.Bytes()))
}

func claimTray(x *xgb.Conn, root, owner xproto.Window, a *atoms) {
	xproto.SetSelectionOwner(x, owner, a[atomNetSystemTrayS0], xproto.TimeCurrentTime)
	clientMessage{window: root, typ: a[atomManager], data: [5]uint32{xproto.TimeCurrentTime, uint32(a[atomNetSystemTrayS0]), uint32(owner)}}.send(x, root, xproto.EventMaskStructureNotify)
}

func (m *wm) dockedIcon(id xproto.Window) *trayIcon {
	if m.tray == nil {
		return nil
	}
	return m.tray.icons[id]
}

func (c *xconn) readDock(icon xproto.Window) {
	attrs, geom := xproto.GetWindowAttributes(c.x, icon), xproto.GetGeometry(c.x, xproto.Drawable(icon))
	a, aerr := attrs.Reply()
	g, gerr := geom.Reply()
	if err := errors.Join(aerr, gerr); err != nil {
		if !hiddenOrGone(err) {
			c.report(fmt.Errorf("xwayland: read the visual of tray icon %#x: %w", icon, err))
		}
		return
	}
	look := iconLook{depth: g.Depth, visual: a.Visual}
	c.post(func(m *wm) error { return m.dockRequested(icon, look) })
}

func (m *wm) dockRequested(id xproto.Window, look iconLook) error {
	t := m.tray
	if t == nil || !t.owned || t.icons[id] != nil {
		return nil
	}
	w, ok := m.windows[id]
	if !ok || !m.ids.foreign(id) || w.override {
		m.report(fmt.Errorf("xwayland: refuse to dock window %#x in the system tray: it is no client's top-level window", id))
		return nil
	}
	container, err := m.x.NewId()
	if err != nil {
		return fmt.Errorf("xwayland: allocate the tray container of window %#x: %w", id, err)
	}
	damage, err := m.x.NewId()
	if err != nil {
		return fmt.Errorf("xwayland: allocate the damage object of tray icon %#x: %w", id, err)
	}
	ti := &trayIcon{container: xproto.Window(container), damage: xdamage.Damage(damage)}
	var (
		depth  byte
		visual xproto.Visualid
		mask   uint32 = xproto.CwBackPixel | xproto.CwOverrideRedirect | xproto.CwEventMask
		values        = []uint32{0, 1, containerEvents}
	)
	if look.visual != m.rootVisual {
		colormap, err := m.x.NewId()
		if err != nil {
			return fmt.Errorf("xwayland: allocate the colormap of tray icon %#x: %w", id, err)
		}
		ti.colormap = xproto.Colormap(colormap)
		depth, visual = look.depth, look.visual
		mask = xproto.CwBackPixel | xproto.CwBorderPixel | xproto.CwOverrideRedirect | xproto.CwEventMask | xproto.CwColormap
		values = []uint32{0, 0, 1, containerEvents, colormap}
	}
	if err := m.hide(w); err != nil {
		return err
	}
	w.docked, w.managed, w.remap = true, false, false
	t.icons[id] = ti
	m.window(ti.container).docked = true
	x := m.x
	if ti.colormap != 0 {
		xproto.CreateColormap(x, xproto.ColormapAllocNone, ti.colormap, m.root, visual)
	}
	xproto.CreateWindow(x, depth, ti.container, m.root, 0, 0, trayIconSize, trayIconSize, 0, xproto.WindowClassInputOutput, visual, mask, values)
	xproto.ChangeSaveSet(x, xproto.SetModeInsert, id)
	xproto.ReparentWindow(x, id, ti.container, 0, 0)
	xproto.ConfigureWindow(x, id, xproto.ConfigWindowWidth|xproto.ConfigWindowHeight, []uint32{trayIconSize, trayIconSize})
	xdamage.Create(x, ti.damage, xproto.Drawable(id), xdamage.ReportNonEmpty)
	if !w.props.embedHidden {
		xproto.MapWindow(x, id)
	}
	xproto.MapWindow(x, ti.container)
	m.lowerContainer(ti)
	clientMessage{window: id, typ: m.atoms[atomXembed], data: [5]uint32{xproto.TimeCurrentTime, xembedEmbeddedNotify, 0, uint32(ti.container), xembedVersion}}.send(x, id, xproto.EventMaskNoEvent)
	return nil
}

func (m *wm) trayReparented(id, parent xproto.Window) error {
	ti := m.dockedIcon(id)
	switch {
	case ti == nil:
		return nil
	case parent == ti.container:
		ti.embedded = true
		return nil
	}
	m.undock(id, ti, iconMovedAway)
	return nil
}

func (m *wm) trayUnmapped(id xproto.Window, ti *trayIcon) {
	if !ti.embedded {
		return
	}
	ti.viewable = false
	if ti.ownUnmaps > 0 {
		ti.ownUnmaps--
		return
	}
	m.undock(id, ti, iconReturned)
}

func (m *wm) trayMapped(w *Window, ti *trayIcon) {
	ti.viewable = true
	m.trayVisibility(w, ti)
}

func (m *wm) trayVisibility(w *Window, ti *trayIcon) bool {
	switch {
	case w.props.embedHidden && ti.viewable:
		ti.ownUnmaps++
		xproto.UnmapWindow(m.x, w.id)
		m.withdraw(ti)
		return true
	case !w.props.embedHidden && ti.embedded && !ti.viewable:
		xproto.MapWindow(m.x, w.id)
		return true
	}
	return false
}

func (m *wm) trayChanged(w *Window, ti *trayIcon) {
	if !m.trayVisibility(w, ti) && ti.item != nil {
		ti.item.Update(m.trayIconOf(w, ti.image))
	}
}

func (m *wm) withdraw(ti *trayIcon) {
	if ti.item == nil {
		return
	}
	ti.item.Close()
	ti.item = nil
}

func (m *wm) trayPainted(id xproto.Window, img *image.NRGBA) error {
	ti := m.dockedIcon(id)
	if ti == nil {
		return nil
	}
	ti.image = img
	w := m.windows[id]
	if w == nil || w.props.embedHidden {
		return nil
	}
	icon := m.trayIconOf(w, img)
	if ti.item != nil {
		ti.item.Update(icon)
		return nil
	}
	ti.item = m.tray.host.Dock(icon, func(b TrayButton) {
		m.post(func(m *wm) error { return m.trayPressed(id, b) })
	})
	return nil
}

func (m *wm) trayIconOf(w *Window, img *image.NRGBA) TrayIcon {
	c := w.props.class
	id := cmp.Or(c.Instance, c.Class, fmt.Sprintf("xembed-%#x", uint32(w.id)))
	return TrayIcon{ID: id, Title: cmp.Or(w.props.title, c.Class, id), Image: img}
}

func (m *wm) trayPressed(id xproto.Window, b TrayButton) error {
	if b < TrayButtonLeft || b > TrayScrollRight {
		m.report(fmt.Errorf("xwayland: tray icon %#x pressed with button %d, which X has no meaning for", id, b))
		return nil
	}
	t := m.tray
	t.presses = append(t.presses, trayPress{icon: id, button: b})
	if len(t.presses) == 1 {
		m.raiseForPress()
	}
	return nil
}

func (m *wm) raiseForPress() {
	t := m.tray
	for len(t.presses) > 0 {
		ti := m.dockedIcon(t.presses[0].icon)
		if ti != nil && ti.viewable {
			xproto.ConfigureWindow(m.x, ti.container, xproto.ConfigWindowStackMode, []uint32{xproto.StackModeAbove})
			m.afterRoundTrip(m.trayTap)
			return
		}
		t.presses = t.presses[1:]
	}
}

func (m *wm) afterRoundTrip(then func(error) error) {
	sync := xproto.GetInputFocus(m.x)
	go func() {
		_, err := sync.Reply()
		m.post(func(*wm) error { return then(err) })
	}()
}

func (m *wm) nextPress() {
	m.tray.presses = m.tray.presses[1:]
	m.raiseForPress()
}

func (m *wm) trayTap(raised error) error {
	p := m.tray.presses[0]
	ti, w := m.dockedIcon(p.icon), m.windows[p.icon]
	switch {
	case ti == nil || w == nil:
		m.nextPress()
		return nil
	case raised != nil:
		m.report(fmt.Errorf("xwayland: raise the container of tray icon %#x for a press: %w", p.icon, raised))
		m.nextPress()
		return nil
	}
	err := errors.New("its container has no Wayland surface")
	if c := m.windows[ti.container]; c != nil && c.surface != nil {
		err = m.trayTaps.XTrayTap(c.surface, w.rect.Min.Add(w.rect.Size().Div(2)), p.button)
	}
	if err != nil {
		m.lowerContainer(ti)
		m.report(fmt.Errorf("xwayland: press tray icon %#x with button %d: %w", p.icon, p.button, err))
		m.nextPress()
		return nil
	}
	m.tray.presses[0].tapped = true
	return nil
}

func (m *wm) trayEntered(container xproto.Window) error {
	t := m.tray
	if t == nil || len(t.presses) == 0 || !t.presses[0].tapped {
		return nil
	}
	if ti := m.dockedIcon(t.presses[0].icon); ti == nil || ti.container != container {
		return nil
	}
	m.endTap()
	return nil
}

func (m *wm) endTap() {
	p := m.tray.presses[0]
	if err := m.trayTaps.XTrayTapDone(); err != nil {
		m.report(fmt.Errorf("xwayland: end the press of tray icon %#x with button %d: %w", p.icon, p.button, err))
	}
	m.nextPress()
}

func (m *wm) trayLeft(container xproto.Window) error {
	if m.tray == nil {
		return nil
	}
	for _, ti := range m.tray.icons {
		if ti.container == container {
			m.lowerContainer(ti)
		}
	}
	return nil
}

func (m *wm) lowerContainer(ti *trayIcon) {
	xproto.ConfigureWindow(m.x, ti.container, xproto.ConfigWindowStackMode, []uint32{xproto.StackModeBelow})
}

func (m *wm) undock(id xproto.Window, ti *trayIcon, how undocking) {
	delete(m.tray.icons, id)
	if w := m.windows[id]; w != nil {
		w.docked = false
	}
	m.withdraw(ti)
	if how != iconDestroyed {
		xdamage.Destroy(m.x, ti.damage)
		xproto.ChangeSaveSet(m.x, xproto.SetModeDelete, id)
	}
	if how == iconReturned {
		xproto.UnmapWindow(m.x, id)
		xproto.ReparentWindow(m.x, id, m.root, 0, 0)
	}
	xproto.DestroyWindow(m.x, ti.container)
	if ti.colormap != 0 {
		xproto.FreeColormap(m.x, ti.colormap)
	}
	if p := m.tray.presses; len(p) > 0 && p[0].icon == id && p[0].tapped {
		m.endTap()
	}
}

func (m *wm) undockAll() {
	for _, id := range slices.Sorted(maps.Keys(m.tray.icons)) {
		m.undock(id, m.tray.icons[id], iconReturned)
	}
}

func (m *wm) trayOwned(owner xproto.Window) error {
	t := m.tray
	switch {
	case owner == t.owner:
		return nil
	case owner != 0:
		t.owned = false
		m.undockAll()
		return nil
	}
	t.owned = true
	claimTray(m.x, m.root, t.owner, &m.atoms)
	return nil
}

func (m *wm) closeTray() error {
	t := m.tray
	if t == nil {
		return nil
	}
	for _, id := range slices.Sorted(maps.Keys(t.icons)) {
		m.withdraw(t.icons[id])
	}
	clear(t.icons)
	var err error
	if len(t.presses) > 0 && t.presses[0].tapped {
		err = m.trayTaps.XTrayTapDone()
	}
	t.presses = nil
	return err
}
