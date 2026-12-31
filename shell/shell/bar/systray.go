package bar

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/desktop/colors"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/sni"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// errSystrayNoStore guards the wiring: the module needs the shared
// store RunWith owns.
var errSystrayNoStore = errors.New("systray: no SNI store available")

// Tray icon constants.
const (
	trayCallTimeout = 5 * time.Second
	// trayScrollStep is one wheel step in an SNI Scroll delta: Qt's
	// angle delta for a notch, which KDE's tray hosts send.
	trayScrollStep = 120
)

// trayIconExtensions are tried, in order, in an item's IconThemePath.
var trayIconExtensions = []string{"png", "svg", "xpm"}

// TrayService is what the tray module drives: the item controls, the
// DBusMenu calls, and the open-menu change feed. The shell wires the
// SNI host; tests fake it.
type TrayService interface {
	Activate(ctx context.Context, it sni.Item, at trayPoint) error
	SecondaryActivate(ctx context.Context, it sni.Item, at trayPoint) error
	ContextMenu(ctx context.Context, it sni.Item, at trayPoint) error
	Scroll(ctx context.Context, it sni.Item, delta int32, orientation sni.ScrollOrientation) error
	// MenuOpening is AboutToShow for the root, once per showing, sent
	// without waiting for the app's answer.
	MenuOpening(ctx context.Context, it sni.Item) error
	// MenuLayout reads the menu's layout without AboutToShow.
	MenuLayout(ctx context.Context, it sni.Item) (sni.MenuItem, error)
	// SubmenuOpening is AboutToShow for a submenu as it opens; true asks
	// for the layout to be read again.
	SubmenuOpening(ctx context.Context, it sni.Item, id int32) (bool, error)
	MenuClicked(ctx context.Context, it sni.Item, id int32) error
	// WatchMenu ticks on the item's menu changes until stop, which
	// closes the feed and may be called more than once.
	WatchMenu(key string) (<-chan struct{}, func())
	// WantPixmapSize keeps the items' pixmaps for px device pixels
	// until release.
	WantPixmapSize(px int) (release func())
}

// NewTrayService adapts a running SNI host.
func NewTrayService(h *sni.Host) TrayService { return hostTray{h: h, a: h.Actions()} }

// trayPoint is a position in the compositor's global layout, the x
// and y an SNI activation carries.
type trayPoint struct{ x, y int32 }

// hostTray is the live TrayService.
type hostTray struct {
	h *sni.Host
	a *sni.Actions
}

func (t hostTray) Activate(ctx context.Context, it sni.Item, at trayPoint) error {
	return t.a.Activate(ctx, it, at.x, at.y)
}

func (t hostTray) SecondaryActivate(ctx context.Context, it sni.Item, at trayPoint) error {
	return t.a.SecondaryActivate(ctx, it, at.x, at.y)
}

func (t hostTray) ContextMenu(ctx context.Context, it sni.Item, at trayPoint) error {
	return t.a.ContextMenu(ctx, it, at.x, at.y)
}

func (t hostTray) Scroll(ctx context.Context, it sni.Item, delta int32, orientation sni.ScrollOrientation) error {
	return t.a.Scroll(ctx, it, delta, orientation)
}

func (t hostTray) MenuOpening(ctx context.Context, it sni.Item) error {
	return t.a.MenuOpening(ctx, it)
}

func (t hostTray) MenuLayout(ctx context.Context, it sni.Item) (sni.MenuItem, error) {
	return t.a.MenuLayout(ctx, it)
}

func (t hostTray) SubmenuOpening(ctx context.Context, it sni.Item, id int32) (bool, error) {
	return t.a.AboutToShow(ctx, it, id)
}

func (t hostTray) MenuClicked(ctx context.Context, it sni.Item, id int32) error {
	return t.a.MenuClicked(ctx, it, id)
}

func (t hostTray) WatchMenu(key string) (<-chan struct{}, func()) { return t.h.WatchMenu(key) }

func (t hostTray) WantPixmapSize(px int) func() { return t.h.WantPixmapSize(px) }

// themePathIcon: <path>/<name>.<ext>.
func themePathIcon(themePath, name string) (string, bool) {
	if themePath == "" {
		return "", false
	}
	for _, ext := range trayIconExtensions {
		file := filepath.Join(themePath, name+"."+ext)
		if st, err := os.Stat(file); err == nil && st.Mode().IsRegular() {
			return file, true
		}
	}
	return "", false
}

// isFile reports whether name is a readable regular file path.
func isFile(name string) bool {
	st, err := os.Stat(name)
	return err == nil && st.Mode().IsRegular()
}

// trayIconKind is where a glyph comes from.
type trayIconKind uint8

const (
	trayIconFile trayIconKind = iota
	trayIconNamed
	trayIconPixmap
	trayIconFallback
)

// trayIconSource is the resolved source of a glyph, and its identity
// for change detection.
type trayIconSource struct {
	kind   trayIconKind
	name   string
	pixmap sni.Pixmap
}

// same reports equal sources, which keep the widget.
func (s trayIconSource) same(o trayIconSource) bool {
	return s.kind == o.kind && s.name == o.name && s.pixmap.Width == o.pixmap.Width &&
		s.pixmap.Height == o.pixmap.Height && bytes.Equal(s.pixmap.Data, o.pixmap.Data)
}

// iconSource is the source of one SNI name and pixmap pair: the name -
// as a file in IconThemePath, a file path, or a theme name - else the
// pixmap sni.BestPixmap picks for devicePx; false without either.
func iconSource(name, themePath string, pixmaps []sni.Pixmap, devicePx int) (trayIconSource, bool) {
	if name != "" {
		if file, ok := themePathIcon(themePath, name); ok {
			return trayIconSource{kind: trayIconFile, name: file}, true
		}
		if isFile(name) {
			return trayIconSource{kind: trayIconFile, name: name}, true
		}
		return trayIconSource{kind: trayIconNamed, name: name}, true
	}
	if p, ok := sni.BestPixmap(pixmaps, devicePx); ok {
		return trayIconSource{kind: trayIconPixmap, pixmap: p}, true
	}
	return trayIconSource{}, false
}

// trayLook is what an item's button draws: its icon, whether that is
// the item's attention icon, and the overlay composited over it.
type trayLook struct {
	icon       trayIconSource
	attention  bool
	overlay    trayIconSource
	hasOverlay bool
}

// same reports equal looks, which keep the widgets.
func (l trayLook) same(o trayLook) bool {
	return l.icon.same(o.icon) && l.hasOverlay == o.hasOverlay && (!l.hasOverlay || l.overlay.same(o.overlay))
}

// resolveTrayLook picks the icon source. A NeedsAttention item
// draws its AttentionIconName, else its AttentionIconPixmap, over an
// override's icon. Otherwise, or without either, it draws the override
// icon or its IconName, else its IconPixmap, else the fallback glyph.
// OverlayIconName, else OverlayIconPixmap, composites over the icon
// drawn.
func resolveTrayLook(cfg config.SystrayConfig, it sni.Item, devicePx int) trayLook {
	var l trayLook
	l.overlay, l.hasOverlay = iconSource(it.OverlayIconName, it.IconThemePath, it.OverlayIconPixmap, devicePx)
	if it.Status == sni.StatusNeedsAttention {
		if src, ok := iconSource(it.AttentionName, it.IconThemePath, it.AttentionIconPixmap, devicePx); ok {
			l.icon, l.attention = src, true
			return l
		}
	}
	name := it.IconName
	if o, ok := cfg.Override(it.ID, it.Title); ok && o.Icon != nil && *o.Icon != "" {
		name = *o.Icon
	}
	src, ok := iconSource(name, it.IconThemePath, it.IconPixmap, devicePx)
	if !ok {
		src = trayIconSource{kind: trayIconFallback, name: symbolic.NoApp}
	}
	l.icon = src
	return l
}

// trayGlyph is an item's icon widget.
type trayGlyph interface {
	widget.Widget
	Bounds() render.Rect
	SetTint(render.Color)
}

// trayGlyphEnv is what a tray glyph is built in: the device scale the
// tray last drew at, what a pixmap reports to the tray, and what shows
// a file icon.
type trayGlyphEnv struct {
	scale render.DeviceScale
	hooks trayPixmapHooks
	icons *widgets.FileIcons
}

// buildTrayIcon makes the widget for a source at px logical pixels; a
// pixmap rasterizes at the env's scale and falls back to the generic
// glyph when it does not decode.
func buildTrayIcon(src trayIconSource, px int, env trayGlyphEnv) trayGlyph {
	switch src.kind {
	case trayIconFile:
		return env.icons.Icon(widgets.FileIcon{Path: src.name, Fallback: symbolic.NoApp, Size: px}, nil)
	case trayIconPixmap:
		if g, err := newTrayPixmap(src.pixmap, px, env.scale, env.hooks); err == nil {
			return g
		}
		return widget.NewThemeIcon(symbolic.NoApp, px)
	}
	return widget.NewThemeIconFallback(src.name, px)
}

// deviceBox is the device pixels covering px logical ones at scale,
// rounded up as a theme icon's device box is.
func deviceBox(scale render.DeviceScale, px int) int {
	return (px*scale.Num + scale.Denom - 1) / scale.Denom
}

// trayPixmapHooks are what a pixmap glyph reports to its tray: the
// device scale it drew at, and the rasters it stops drawing.
type trayPixmapHooks struct {
	scaled func(render.DeviceScale)
	forget func(render.ImageID)
}

// trayPixmap draws an item's pixmap rasterized at the canvas device
// scale, one raster at a time: a scale change re-rasterizes the same
// pixmap before the frame draws, and the raster it replaces, or the
// last one on retire, is forgotten.
type trayPixmap struct {
	*widget.DrawingArea
	pixmap sni.Pixmap
	px     int
	scale  render.DeviceScale
	tint   render.Color
	ic     *render.Icon
	hooks  trayPixmapHooks
}

func newTrayPixmap(p sni.Pixmap, px int, scale render.DeviceScale, hooks trayPixmapHooks) (*trayPixmap, error) {
	g := &trayPixmap{DrawingArea: widget.NewDrawingArea(px, px), pixmap: p, px: px, hooks: hooks}
	if err := g.rasterize(scale); err != nil {
		return nil, err
	}
	g.OnDraw = g.draw
	return g, nil
}

// rasterize replaces the raster with one made for scale and the tint.
func (g *trayPixmap) rasterize(scale render.DeviceScale) error {
	box := deviceBox(scale, g.px)
	ic, err := render.IconFromARGB32(int(g.pixmap.Width), int(g.pixmap.Height), g.pixmap.Data, box, box)
	if err != nil {
		return fmt.Errorf("systray: pixmap %dx%d at %d px: %w", g.pixmap.Width, g.pixmap.Height, box, err)
	}
	ic = ic.AtScale(scale)
	if g.tint != 0 {
		ic = ic.Tint(g.tint)
	}
	g.retire()
	g.ic, g.scale = ic, scale
	return nil
}

// retire forgets the raster drawn so far.
func (g *trayPixmap) retire() {
	if g.ic != nil {
		g.hooks.forget(g.ic.Still().ID)
		g.ic = nil
	}
}

// SetTint recolors the pixmap as a mask, as a static icon's tint does.
// The pixmap decoded when the glyph was built, so it decodes again.
func (g *trayPixmap) SetTint(tint render.Color) {
	if tint == g.tint {
		return
	}
	g.tint = tint
	if err := g.rasterize(g.scale); err != nil {
		panic(err)
	}
	g.QueueDraw()
}

// draw re-rasterizes for a new device scale, then reports it, before
// drawing centered in the area.
func (g *trayPixmap) draw(cv *render.Canvas, area render.Rect) {
	if s := cv.DeviceScale(); s != g.scale {
		if err := g.rasterize(s); err != nil {
			panic(err)
		}
		g.hooks.scaled(s)
	}
	w, h := g.ic.LogicalSize()
	g.ic.Draw(cv, area.X+(area.W-w)/2, area.Y+(area.H-h)/2)
}

// trayEntryButton is one tray entry's button config: the item's icon
// alone, its title in the tooltip and its accessible name. A tray entry
// shows no label, the title being the tooltip's: a row of titles would
// widen every entry instead of the one under the pointer.
var trayEntryButton = config.ButtonConfig{IconShow: true, Label: config.LabelNever, Tooltip: true}

// trayEntry is one rendered item.
type trayEntry struct {
	item   sni.Item
	button *barview.Button
	slot   *widget.Box
	icon   trayGlyph
	// overlay is the glyph composited over icon's bottom-right quarter,
	// nil without one.
	overlay trayGlyph
	look    trayLook
	// title is the item's title the button was last titled with.
	title string
	// leftAt is where the last left press on the button landed, in root
	// coordinates; leftDown holds while no click has taken it.
	leftAt   widget.Point
	leftDown bool
}

// clickAt is where a left click on the entry happened: the press that
// led to it while the pointer still rests on the button, else, for a
// keyboard or accessibility activation, the button's centre.
func (e *trayEntry) clickAt() widget.Point {
	pressed := e.leftDown && e.button.Hovered
	e.leftDown = false
	if pressed {
		return e.leftAt
	}
	return e.centre()
}

// centre is the middle of the entry's button, in root coordinates.
func (e *trayEntry) centre() widget.Point {
	b := e.button.Bounds()
	return widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
}

// setTitle titles the entry's button after the item: what its tooltip
// and its accessible name say, applied when the title changed.
func (e *trayEntry) setTitle(title string) {
	if e.title == title {
		return
	}
	e.title = title
	e.button.Configure(title, trayEntryButton)
}

// retireIcon drops the entry's glyphs, forgetting their pixmap rasters.
func (e *trayEntry) retireIcon() {
	for _, g := range []trayGlyph{e.icon, e.overlay} {
		if r, ok := g.(interface{ retire() }); ok {
			r.retire()
		}
	}
	e.icon, e.overlay = nil, nil
}

// trayButtons is the row of the tray's buttons. A restyle of the bar in
// place tints their icons in its palette.
type trayButtons struct {
	*widget.Box
	retint func()
}

// RestyleFor has the icons follow the palette the bar was restyled in.
func (b *trayButtons) RestyleFor(*config.Config) { b.retint() }

// systrayModule is the tray: one button per SNI item, following the
// store, with DBusMenu menus in a popover.
type systrayModule struct {
	ctx   ModuleContext
	store *sni.Store
	tray  TrayService
	host  app.Host

	entries map[string]*trayEntry
	root    *trayButtons
	// chrome is the module wrapper, hidden while the tray is empty; shown
	// mirrors its visibility for
	// a chrome that arrives later.
	chrome moduleChrome
	shown  bool

	// menu is the open menu, nil while none is.
	menu *trayMenu
	// accels binds the open menu's shortcuts (nil: the application);
	// accelKeys are the bindings made, undone on refresh and close.
	accels    accelBinder
	accelKeys []string

	// scale is the device scale the tray last drew at; unwant releases
	// the pixmap size wanted for it.
	scale  render.DeviceScale
	unwant func()
	px     atomic.Int64
	reads  *offLoopRead[[]trayView]
	order  []*trayEntry
	// forget drops a raster's GPU copy (nil: the application's).
	forget func(render.ImageID)
	// outputs lists the session's outputs, which place the bar in the
	// compositor's layout; nil without a session.
	outputs func() []*app.Output
}

// trayMenu is an open menu: its item key, its popover (nil headless),
// the rows last built and the layout they show, the right click that
// asked for it, and the release of its change feed.
type trayMenu struct {
	key string
	// at is the right click that asked for the menu, in root
	// coordinates; the item's own ContextMenu falls back to it.
	at  widget.Point
	pop *app.MenuPopover
	// layout is the layout items were built from.
	layout []sni.MenuItem
	items  []widget.MenuItem
	stop   func()
	// release ends the item's held button state (:checked), which marks
	// the entry while its menu is open as a dropdown marks its module.
	release func()
}

// releaseHeld ends the held button state, once, whether the menu closed
// by a click outside it or by closeMenu.
func (o *trayMenu) releaseHeld() {
	if o.release == nil {
		return
	}
	o.release()
	o.release = nil
}

// accelBinder is the application accelerator table the tray menu's
// shortcuts go into (app.Application).
type accelBinder interface {
	AddAccel(keys string, action widget.Activatable) error
	RemoveAccel(keys string) error
}

func newSystray(ctx ModuleContext) (Module, error) {
	if ctx.SNI == nil {
		return nil, errSystrayNoStore
	}
	// The tray spaces its entries as a status group spaces its members:
	// the bar's module spacing, and nothing at its ends.
	m := &systrayModule{
		ctx:     ctx,
		store:   ctx.SNI,
		tray:    ctx.Tray,
		entries: make(map[string]*trayEntry),
		scale:   render.DeviceScale{Num: 1, Denom: 1},
	}
	m.root = &trayButtons{Box: widget.NewBox(widget.Row, barview.ModuleSpacing(ctx.Config), 0), retint: m.retint}
	m.root.AddClass("systray")
	if ctx.App != nil {
		m.outputs = func() []*app.Output { return ctx.App.Session().Outputs() }
	}
	m.px.Store(int64(m.devicePx()))
	m.want()
	ticks, stop := ctx.SNI.Subscribe()
	m.reads = newOffLoopRead(ctx, "systray", m.read, m.apply)
	m.reads.first()
	m.reads.on(ticks, stop)
	ctx.Go(func() {
		<-ctx.gen.ended()
		m.ctx.onLoop(m.retire)
	})
	return m, nil
}

// want asks the host for the pixmaps the tray draws at its scale, then
// releases the size wanted before.
func (m *systrayModule) want() {
	if m.tray == nil {
		return
	}
	prev := m.unwant
	m.unwant = m.tray.WantPixmapSize(m.devicePx())
	if prev != nil {
		prev()
	}
}

// devicePx is the icon box in device pixels at the tray's scale.
func (m *systrayModule) devicePx() int { return deviceBox(m.scale, m.iconPx()) }

// scaled follows a pixmap glyph to the device scale it drew at: the
// host keeps the pixmaps for the new size, and the refresh that follows
// picks from them.
func (m *systrayModule) scaled(s render.DeviceScale) {
	if s == m.scale {
		return
	}
	m.scale = s
	m.px.Store(int64(m.devicePx()))
	m.want()
	m.reads.request()
}

// pixmapHooks wire a pixmap glyph to the tray.
func (m *systrayModule) pixmapHooks() trayPixmapHooks {
	return trayPixmapHooks{scaled: m.scaled, forget: m.forgetImage}
}

func (m *systrayModule) forgetImage(id render.ImageID) {
	switch {
	case m.forget != nil:
		m.forget(id)
	case m.ctx.App != nil:
		m.ctx.App.ForgetImage(id)
	}
}

// retire releases the wanted pixmap size and forgets every raster as
// the module's generation ends.
func (m *systrayModule) retire() {
	if m.unwant != nil {
		m.unwant()
		m.unwant = nil
	}
	for _, e := range m.entries {
		e.retireIcon()
	}
}

// iconPx is icon-scale resolved at the 1.25 rem base.
func (m *systrayModule) iconPx() int {
	return int(math.Round(m.ctx.Config.Systray.IconScale.ResolvePx(config.SystrayIconBaseRem*styling.RemBase, float64(m.ctx.Config.Bar.Scale))))
}

// Attach records the layer the menus open on.
func (m *systrayModule) Attach(host app.Host) { m.host = host }

// ownsChrome keeps the tray out of the module-button wrapper: each
// item is its own button.
func (m *systrayModule) ownsChrome() {}

type trayView struct {
	item sni.Item
	look trayLook
}

func (m *systrayModule) read(context.Context) ([]trayView, error) {
	cfg := m.ctx.Config.Systray
	px := int(m.px.Load())
	items := m.store.Items()
	views := make([]trayView, 0, len(items))
	for _, it := range items {
		if !cfg.Hidden(it.ID, it.Title) {
			views = append(views, trayView{item: it, look: resolveTrayLook(cfg, it, px)})
		}
	}
	return views, nil
}

// apply reconciles the buttons with the store: each icon
// rebuilds only when its source changed, and the row only when its order did.
func (m *systrayModule) apply(views []trayView) {
	live := make(map[string]bool, len(views))
	order := make([]*trayEntry, 0, len(views))
	for _, v := range views {
		key := v.item.Key()
		live[key] = true
		e, ok := m.entries[key]
		if !ok {
			e = m.newEntry(v.item)
			m.entries[key] = e
		}
		e.item = v.item
		e.setTitle(trayTooltip(v.item))
		m.updateIcon(e, v.look)
		order = append(order, e)
	}
	for key := range m.entries {
		if !live[key] {
			m.entries[key].retireIcon()
			delete(m.entries, key)
			if m.menu != nil && key == m.menu.key {
				m.closeMenu()
			}
		}
	}
	if !slices.Equal(order, m.order) {
		buttons := make([]widget.Widget, len(order))
		for i, e := range order {
			buttons[i] = e.button
		}
		m.root.SetChildren(buttons...)
		m.order = order
	}
	m.shown = len(order) > 0
	m.showChrome()
}

func (m *systrayModule) showChrome() {
	if m.chrome != nil {
		m.chrome.SetVisible(m.shown)
	}
}

func (m *systrayModule) setChrome(c moduleChrome) {
	m.chrome = c
	m.showChrome()
}

// newEntry builds one item's button and wires its clicks. The entry is
// a status icon button (barview.Button) like the bar's own: its icon
// alone at rest at the button's one width, the pointer's hover tint and
// the open menu's held state from the same stylesheet.
func (m *systrayModule) newEntry(it sni.Item) *trayEntry {
	e := &trayEntry{item: it}
	px := m.iconPx()
	e.slot = widget.NewBox(widget.Row, 0, 0)
	e.button = barview.NewButtonAround(m.ctx.Config, m.ctx.Font, widgets.Center(widgets.Pin(e.slot, px, px)))
	e.title = trayTooltip(it)
	e.button.Configure(e.title, trayEntryButton)
	key := it.Key()
	e.button.OnClick = func() { m.leftClick(key, e.clickAt()) }
	e.button.SetOnPointer(func(ev widget.PointerEvent) bool {
		switch ev.Button {
		case evdev.BTNLeft:
			e.leftAt, e.leftDown = ev.At, true
			return false
		case evdev.BTNMiddle:
			m.middleClick(key, ev.At)
		case evdev.BTNRight:
			m.rightClick(key, ev.At)
		default:
			return false
		}
		return true
	})
	e.button.SetOnScroll(func(ev widget.ScrollEvent) bool {
		m.scroll(key, ev)
		return true
	})
	return e
}

// trayTooltip is what hovering an item says: its tooltip's title, else
// its title, else its id.
func trayTooltip(it sni.Item) string {
	for _, s := range []string{it.Tooltip.Title, it.Title, it.ID} {
		if s != "" {
			return s
		}
	}
	return ""
}

// trayScrollDeltas are an SNI Scroll per axis a wheel step moves along,
// positive up and left as KDE's hosts send them.
func trayScrollDeltas(ev widget.ScrollEvent) []trayScroll {
	var out []trayScroll
	if ev.DY != 0 {
		out = append(out, trayScroll{delta: intconv.Clamp[int32](-ev.DY * trayScrollStep), orientation: sni.ScrollVertical})
	}
	if ev.DX != 0 {
		out = append(out, trayScroll{delta: intconv.Clamp[int32](-ev.DX * trayScrollStep), orientation: sni.ScrollHorizontal})
	}
	return out
}

// trayScroll is one SNI Scroll call.
type trayScroll struct {
	delta       int32
	orientation sni.ScrollOrientation
}

// updateIcon applies the resolved look and the override tint, which
// recolors the item's own icon but neither its attention icon nor its
// overlay.
func (m *systrayModule) updateIcon(e *trayEntry, look trayLook) {
	if e.icon == nil || !look.same(e.look) {
		e.retireIcon()
		m.buildLook(e, look)
	}
	e.look = look
	e.icon.SetTint(m.overrideTint(e))
}

func (m *systrayModule) retint() {
	for _, e := range m.order {
		e.icon.SetTint(m.overrideTint(e))
	}
}

// overrideTint is the override's color for the entry's icon, 0 for none.
func (m *systrayModule) overrideTint(e *trayEntry) render.Color {
	o, ok := m.ctx.Config.Systray.Override(e.item.ID, e.item.Title)
	if !ok || o.Color == nil || e.look.attention {
		return 0
	}
	tint, _ := colors.Resolve(*o.Color, m.ctx.Style.palette)
	return tint
}

// buildLook fills the entry's slot: the icon centered, and the overlay
// at half the icon size in its bottom-right corner.
func (m *systrayModule) buildLook(e *trayEntry, look trayLook) {
	px, env := m.iconPx(), trayGlyphEnv{scale: m.scale, hooks: m.pixmapHooks(), icons: m.ctx.fileIcons()}
	e.icon = buildTrayIcon(look.icon, px, env)
	e.slot.Clear()
	if !look.hasOverlay {
		e.slot.Append(widgets.Center(e.icon), true)
		return
	}
	e.overlay = buildTrayIcon(look.overlay, px/2, env)
	stack := widget.NewOverlay().
		Append(widgets.Center(e.icon)).
		AppendAligned(e.overlay, widget.AlignEnd, widget.AlignEnd)
	e.slot.Append(stack, true)
}

// call runs one item control off the loop, logging failures.
func (m *systrayModule) call(what string, key string, fn func(ctx context.Context, it sni.Item) error) {
	e, ok := m.entries[key]
	if !ok || m.tray == nil {
		return
	}
	it := e.item
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), trayCallTimeout)
		defer cancel()
		if err := fn(ctx, it); err != nil {
			log.Printf("systray: %s %s: %v", it.ID, what, err)
		}
	}()
}

// activation is an SNI call that carries where the click happened.
type activation func(ctx context.Context, it sni.Item, at trayPoint) error

// activate sends the item an activation at at, a point in the bar
// surface's root coordinates, placed in the compositor's layout. An
// activation whose place cannot be known still goes, at (0, 0), and
// says why.
func (m *systrayModule) activate(what, key string, at widget.Point, fn activation) {
	global, err := m.globalAt(at)
	if err != nil {
		log.Printf("systray: %s %s at (0, 0): %v", key, what, err)
	}
	m.call(what, key, func(ctx context.Context, it sni.Item) error { return fn(ctx, it, global) })
}

// globalAt is where at, in the bar surface's root coordinates, lies in
// the compositor's global layout: offset by the bar's place on its
// output, which is anchored to its edge and stretched along it.
func (m *systrayModule) globalAt(at widget.Point) (trayPoint, error) {
	if m.host == nil {
		return trayPoint{}, errors.New("no bar surface")
	}
	if m.outputs == nil {
		return trayPoint{}, errors.New("no outputs")
	}
	outputs := m.outputs()
	i := slices.IndexFunc(outputs, func(o *app.Output) bool { return o.Name == m.ctx.Connector })
	if i < 0 {
		return trayPoint{}, fmt.Errorf("output %q is not known", m.ctx.Connector)
	}
	edge := barview.Edge(m.ctx.Config.Bar.Location)
	width, height := m.host.Size()
	origin := barArea(edge, outputs[i], acrossEdge(edge, width, height))
	return trayPoint{x: intconv.Clamp[int32](origin.X + at.X), y: intconv.Clamp[int32](origin.Y + at.Y)}, nil
}

// leftClick activates the item at at, or asks for its own menu when the
// item is menu-only (ItemIsMenu).
func (m *systrayModule) leftClick(key string, at widget.Point) {
	e, ok := m.entries[key]
	if !ok || m.tray == nil {
		return
	}
	if e.item.ItemIsMenu {
		m.activate("context menu", key, at, m.tray.ContextMenu)
		return
	}
	m.activate("activate", key, at, m.tray.Activate)
}

// scroll sends the item the wheel step, one Scroll per axis.
func (m *systrayModule) scroll(key string, ev widget.ScrollEvent) {
	if m.tray == nil {
		return
	}
	for _, sc := range trayScrollDeltas(ev) {
		m.call("scroll", key, func(ctx context.Context, it sni.Item) error {
			return m.tray.Scroll(ctx, it, sc.delta, sc.orientation)
		})
	}
}

// middleClick is SecondaryActivate at at.
func (m *systrayModule) middleClick(key string, at widget.Point) {
	if m.tray != nil {
		m.activate("secondary activate", key, at, m.tray.SecondaryActivate)
	}
}

// rightClick toggles the menu: a second right-click closes the open
// menu; otherwise AboutToShow, not waited on, and a fresh layout shown
// as soon as it is read - or the item's own ContextMenu when it
// publishes none. The menu's change feed starts before AboutToShow, so
// a layout the app changes in answer to it still reaches the open menu.
func (m *systrayModule) rightClick(key string, at widget.Point) {
	if m.menu != nil && m.menu.key == key && m.menu.pop != nil && !m.menu.pop.Closed() {
		m.closeMenu()
		return
	}
	e, ok := m.entries[key]
	if !ok || m.tray == nil {
		return
	}
	it := e.item
	go func() {
		feed, stop := m.tray.WatchMenu(key)
		open := &trayMenu{key: key, at: at, stop: stop}
		ctx, cancel := context.WithTimeout(context.Background(), trayCallTimeout)
		if err := m.tray.MenuOpening(ctx, it); err != nil {
			log.Printf("systray: %s menu opening: %v", it.ID, err)
		}
		menu, err := m.tray.MenuLayout(ctx, it)
		cancel()
		m.ctx.Invoke(func() { m.showMenu(open, menu, err) })
		m.followMenu(open, it, feed)
	}()
}

// showMenu opens the popover over the item, or falls back to the
// item's ContextMenu for an absent or empty menu, releasing the
// menu's change feed.
func (m *systrayModule) showMenu(open *trayMenu, menu sni.MenuItem, err error) {
	e, ok := m.entries[open.key]
	if !ok {
		open.stop()
		return
	}
	if err != nil || len(menu.Children) == 0 {
		open.stop()
		m.activate("context menu", open.key, open.at, m.tray.ContextMenu)
		return
	}
	m.closeMenu()
	it := e.item
	open.layout, open.items = menu.Children, m.menuRows(it, menu.Children)
	if m.ctx.App != nil && m.host != nil {
		font, px := dropdownFont(m.ctx)
		// Submenus open as their own popovers beside their rows.
		pop, err := m.ctx.App.OpenMenuPopover(m.host, trayMenuConfig(e.button, font, px, open.items, func() {
			open.stop()
			m.unbindAccels()
			open.releaseHeld()
		}))
		if err != nil {
			open.stop()
			log.Printf("systray: %s menu: %v", it.ID, err)
			return
		}
		open.pop = pop
	}
	m.menu = open
	open.release = e.button.HoldOpen(barview.LabelFollows)
	m.bindAccels(it, menu.Children)
}

// followMenu re-reads the open menu's layout on each change until its
// feed closes or the module retires. It never calls AboutToShow: the
// menu is already shown, and an app that answers AboutToShow with
// LayoutUpdated would keep it refreshing forever.
func (m *systrayModule) followMenu(open *trayMenu, it sni.Item, feed <-chan struct{}) {
	for {
		select {
		case <-m.ctx.gen.ended():
			open.stop()
			return
		case _, ok := <-feed:
			if !ok {
				return
			}
		}
		m.reread(open, it)
	}
}

// reread reads the open menu's layout again and shows it, unless
// another menu replaced it meanwhile.
func (m *systrayModule) reread(open *trayMenu, it sni.Item) {
	ctx, cancel := context.WithTimeout(context.Background(), trayCallTimeout)
	fresh, err := m.tray.MenuLayout(ctx, it)
	cancel()
	if err != nil {
		log.Printf("systray: %s menu layout: %v", it.ID, err)
		return
	}
	m.ctx.Invoke(func() {
		if m.menu != open || reflect.DeepEqual(fresh.Children, open.layout) {
			return
		}
		open.layout, open.items = fresh.Children, m.menuRows(it, fresh.Children)
		if open.pop != nil {
			open.pop.SetItems(open.items...)
		}
		m.bindAccels(it, fresh.Children)
	})
}

// submenuOpener is a submenu row's OnOpen: AboutToShow for that
// submenu, and the layout read again when the app asks for it.
func (m *systrayModule) submenuOpener(it sni.Item, id int32) func() {
	return func() {
		open := m.menu
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), trayCallTimeout)
			need, err := m.tray.SubmenuOpening(ctx, it, id)
			cancel()
			if err != nil {
				log.Printf("systray: %s submenu %d: %v", it.ID, id, err)
				return
			}
			if need {
				m.reread(open, it)
			}
		}()
	}
}

// closeMenu dismisses the open menu and releases its change feed.
func (m *systrayModule) closeMenu() {
	if m.menu == nil {
		return
	}
	if m.menu.pop != nil {
		m.menu.pop.Dismiss()
	}
	m.menu.stop()
	m.menu.releaseHeld()
	m.menu = nil
}

// menuRows builds the menu model: invisible rows drop,
// separators split sections (never leading, trailing, or doubled),
// labels lose their leading mnemonic underscores, toggles become
// check/radio rows, disabled rows stay visible but inert, submenus
// nest, and every leaf sends the clicked event.
func (m *systrayModule) menuRows(it sni.Item, nodes []sni.MenuItem) []widget.MenuItem {
	_, px := dropdownFont(m.ctx)
	var rows []widget.MenuItem
	pendingSep := false
	for _, n := range nodes {
		if !n.Visible {
			continue
		}
		if n.Separator {
			pendingSep = len(rows) > 0
			continue
		}
		if pendingSep {
			rows = append(rows, widget.MenuSeparator())
			pendingSep = false
		}
		row := widget.MenuItem{
			Label:    n.Text(),
			Disabled: !n.Enabled,
			Accel:    trayAccel(n.Shortcut),
			Icon:     trayMenuIcon(n, int(px)),
		}
		if len(n.Children) > 0 {
			row.Items = m.menuRows(it, n.Children)
			row.OnOpen = m.submenuOpener(it, n.ID)
			rows = append(rows, row)
			continue
		}
		switch n.Toggle {
		case sni.ToggleCheckmark:
			row.Kind, row.Checked = widget.ItemCheck, n.ToggleState == sni.ToggleChecked
		case sni.ToggleRadio:
			row.Kind, row.Checked, row.Group = widget.ItemRadio, n.ToggleState == sni.ToggleChecked, "radio"
		}
		row.OnClick = m.clicker(it, n.ID)
		rows = append(rows, row)
	}
	return rows
}

// clicker sends a leaf's clicked event, for its row and its shortcut.
func (m *systrayModule) clicker(it sni.Item, id int32) func() {
	return func() {
		m.call("menu event", it.Key(), func(ctx context.Context, item sni.Item) error {
			return m.tray.MenuClicked(ctx, item, id)
		})
	}
}

// binder is the accelerator table: the injected one, else the app's.
func (m *systrayModule) binder() accelBinder {
	if m.accels != nil {
		return m.accels
	}
	if m.ctx.App != nil {
		return m.ctx.App
	}
	return nil
}

// bindAccels is every visible, enabled leaf with
// a shortcut fires its clicked event on that key while the menu is
// open. A rebuilt menu drops the previous bindings first; a key already
// taken is skipped.
func (m *systrayModule) bindAccels(it sni.Item, nodes []sni.MenuItem) {
	m.unbindAccels()
	b := m.binder()
	if b == nil {
		return
	}
	var walk func([]sni.MenuItem)
	walk = func(nodes []sni.MenuItem) {
		for _, n := range nodes {
			if !n.Visible || n.Separator {
				continue
			}
			if len(n.Children) > 0 {
				walk(n.Children)
				continue
			}
			spec := trayAccelSpec(n.Shortcut)
			if spec == "" || !n.Enabled {
				continue
			}
			action := fmt.Sprintf("systray.%s.%d", it.Key(), n.ID)
			if err := b.AddAccel(spec, widget.NewAction(action, m.clicker(it, n.ID))); err != nil {
				log.Printf("systray: %s shortcut %s: %v", it.ID, spec, err)
				continue
			}
			m.accelKeys = append(m.accelKeys, spec)
		}
	}
	walk(nodes)
}

func (m *systrayModule) unbindAccels() {
	if b := m.binder(); b != nil {
		for _, spec := range m.accelKeys {
			if err := b.RemoveAccel(spec); err != nil {
				log.Printf("systray: drop the shortcut %s: %v", spec, err)
			}
		}
	}
	m.accelKeys = nil
}

// trayAccelSpec is the first shortcut as a GTK
// accelerator ("<Control><Shift>q"), modifiers outside Control, Shift,
// Alt and Super dropped; empty without one.
func trayAccelSpec(shortcut [][]string) string {
	if len(shortcut) == 0 || len(shortcut[0]) == 0 {
		return ""
	}
	keys := shortcut[0]
	var b strings.Builder
	for _, mod := range keys[:len(keys)-1] {
		switch mod {
		case "Control", "Shift", "Alt", "Super":
			b.WriteString("<" + mod + ">")
		}
	}
	return b.String() + keys[len(keys)-1]
}

// trayMenuIcon is a row's icon: icon-name from the theme, else the PNG
// icon-data; nil without either.
func trayMenuIcon(n sni.MenuItem, px int) *widget.Icon {
	if n.IconName != "" {
		return widget.NewThemeIconFallback(n.IconName, px)
	}
	if len(n.IconData) > 0 {
		if ic, err := render.LoadPNG(n.IconData, px, px); err == nil {
			return widget.NewIcon(ic)
		}
	}
	return nil
}

// trayAccel renders the first shortcut as an accelerator label
// (Control, Shift, Alt, Super; other modifiers drop).
func trayAccel(shortcut [][]string) string {
	if len(shortcut) == 0 || len(shortcut[0]) == 0 {
		return ""
	}
	keys := shortcut[0]
	var parts []string
	for _, mod := range keys[:len(keys)-1] {
		switch mod {
		case "Control":
			parts = append(parts, "Ctrl")
		case "Shift", "Alt", "Super":
			parts = append(parts, mod)
		}
	}
	return strings.Join(append(parts, keys[len(keys)-1]), "+")
}

func (m *systrayModule) Root() widget.Widget { return m.root }

// trayMenuConfig is a tray item's menu: it opens from the item's button
// at lys-ui's popover gap.
func trayMenuConfig(anchor widget.Boundser, font render.Font, px float64, rows []widget.MenuItem, onClosed func()) app.MenuPopoverConfig {
	return app.MenuPopoverConfig{
		Anchor:   anchor,
		Face:     font,
		SizePx:   px,
		Items:    rows,
		Gap:      widget.PopoverGap(),
		OnClosed: onClosed,
	}
}
