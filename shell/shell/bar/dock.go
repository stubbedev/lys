package bar

import (
	"fmt"
	"log"
	"slices"
	"strconv"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/dockview"
	"github.com/stubbedev/lys/desktop/shell/layers"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wmipc"
	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/shell/layering"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// dockPathPinned is the config path of the pinned apps the dock's menu
// writes.
const dockPathPinned = "dock.pinned"

// dockApp is one dock entry: a pinned app, or an app with windows open
// on the dock's output, with those windows in the order they appeared.
type dockApp struct {
	appID   string
	pinned  bool
	windows []taskWindow
}

// dockApps is the dock's entries: the pinned apps in their order, then
// every other app with a window on output, in the order its first window
// appeared.
func dockApps(pinned []string, windows []taskWindow, output string) []dockApp {
	apps := make([]dockApp, 0, len(pinned))
	for _, id := range pinned {
		if !slices.ContainsFunc(apps, func(a dockApp) bool { return a.appID == id }) {
			apps = append(apps, dockApp{appID: id, pinned: true})
		}
	}
	for _, w := range windows {
		if !w.OnOutput(output) {
			continue
		}
		i := slices.IndexFunc(apps, func(a dockApp) bool { return a.appID == w.AppID() })
		if i < 0 {
			apps = append(apps, dockApp{appID: w.AppID()})
			i = len(apps) - 1
		}
		apps[i].windows = append(apps[i].windows, w)
	}
	return apps
}

// dockPin pins appID after the apps the config has pinned, unless it is
// among them already.
func dockPin(appID string) config.Change {
	return config.Change{Path: dockPathPinned, To: func(cur *config.Config) (any, bool) {
		if slices.Contains(cur.Dock.Pinned, appID) {
			return nil, false
		}
		return config.Encode(append(slices.Clone(cur.Dock.Pinned), appID)), true
	}}
}

// dockUnpin takes appID out of the apps the config has pinned.
func dockUnpin(appID string) config.Change {
	return config.Change{Path: dockPathPinned, To: func(cur *config.Config) (any, bool) {
		if !slices.Contains(cur.Dock.Pinned, appID) {
			return nil, false
		}
		return config.Encode(slices.DeleteFunc(slices.Clone(cur.Dock.Pinned), func(id string) bool { return id == appID })), true
	}}
}

// running reports whether the app has a window open.
func (a dockApp) running() bool { return len(a.windows) > 0 }

// minimized reports whether every window of the app is minimized.
func (a dockApp) minimized() bool {
	return a.running() && !slices.ContainsFunc(a.windows, func(w taskWindow) bool { return !w.Minimized() })
}

// close closes each of the app's windows.
func (a dockApp) close() {
	for _, w := range a.windows {
		w.Close()
	}
}

// target is the window a click on the app brings up: after the focused
// one, so clicks cycle through the app's windows; else the first one
// shown, else the first, which a click brings back from minimized.
func (a dockApp) target() taskWindow {
	if i := slices.IndexFunc(a.windows, func(w taskWindow) bool { return w.Activated() && !w.Minimized() }); i >= 0 {
		return a.windows[(i+1)%len(a.windows)]
	}
	if i := slices.IndexFunc(a.windows, func(w taskWindow) bool { return !w.Minimized() }); i >= 0 {
		return a.windows[i]
	}
	return a.windows[0]
}

// dockSide is a dock edge's geometry: the layer anchor (that edge alone,
// so the compositor centers the dock along it), the slide that hides the
// entries toward it, and the corner of a dock of size on an output at
// out, in the compositor's global logical pixels.
type dockSide struct {
	anchor app.Anchor
	slide  widget.RevealTransition
	corner func(out wmipc.Rect, size widget.Size) (x, y int)
}

func dockSideOf(edge config.DockEdge) dockSide {
	switch edge {
	case config.DockEdgeBottom:
		return dockSide{anchor: app.AnchorBottom, slide: widget.RevealSlideUp, corner: func(out wmipc.Rect, size widget.Size) (int, int) {
			return out.X + (out.Width-size.W)/2, out.Y + out.Height - size.H
		}}
	case config.DockEdgeLeft:
		return dockSide{anchor: app.AnchorLeft, slide: widget.RevealSlideRight, corner: func(out wmipc.Rect, size widget.Size) (int, int) {
			return out.X, out.Y + (out.Height-size.H)/2
		}}
	case config.DockEdgeRight:
		return dockSide{anchor: app.AnchorRight, slide: widget.RevealSlideLeft, corner: func(out wmipc.Rect, size widget.Size) (int, int) {
			return out.X + out.Width - size.W, out.Y + (out.Height-size.H)/2
		}}
	}
	panic(fmt.Sprintf("dock: edge %q has no side", edge))
}

// dockArea is where a dock of size sits on an output at out: centered
// along its edge.
func dockArea(edge config.DockEdge, out wmipc.Rect, size widget.Size) wmipc.Rect {
	r := wmipc.Rect{Width: size.W, Height: size.H}
	r.X, r.Y = dockSideOf(edge).corner(out, size)
	return r
}

// covered reports whether a window shown on output overlaps area.
func covered(windows []wmipc.Window, output string, area wmipc.Rect) bool {
	return slices.ContainsFunc(windows, func(w wmipc.Window) bool { return showsOn(w, output) && overlap(w.Rect, area) })
}

// hidden reports whether the windows shown on output leave nothing of area in
// view.
func hidden(windows []wmipc.Window, output string, area wmipc.Rect) bool {
	left := []render.Rect{renderRect(area)}
	for _, w := range windows {
		if !showsOn(w, output) {
			continue
		}
		var after []render.Rect
		for _, piece := range left {
			after = piece.AppendSubtract(after, renderRect(w.Rect))
		}
		left = after
	}
	return len(left) == 0
}

func renderRect(r wmipc.Rect) render.Rect {
	return render.Rect{X: r.X, Y: r.Y, W: r.Width, H: r.Height}
}

func showsOn(w wmipc.Window, output string) bool {
	return w.Output == output && w.Stack != nil && !w.Minimized
}

func overlap(a, b wmipc.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

// dock is one output's dock:
//
//	box.dock-surface
//	├ revealer               (slides the entries to their edge and back)
//	│ └ box.dock.<edge>      (the entries; folded away while the dock hides)
//	│   └ button.task-item.dock-item[.running][.minimized]...
//	│     (the app icon and its running indicator, the app name as tooltip)
//	└ drawingarea.dock-reveal (the strip a hidden dock keeps)
//
// Hiding slides the entries out to the edge, then folds the surface to
// the strip; revealing unfolds it and slides them back in.
//
// A pinned app launches on click; an open app's click brings up its next
// window, restoring a minimized one, a middle click closes its windows,
// and a right click lists its windows beside pinning and closing it.
// Every window names its app's entry as its minimize rectangle, over the
// bar module's.
type dock struct {
	ctx     ModuleContext
	cfg     config.DockConfig
	hub     *taskHub
	output  *app.Output
	surface *dockSurface
	panel   *arrangedBox
	// slot holds the panel and nothing else: its bounds are the panel's
	// margin box, the room the resting dock takes from its edge.
	slot *widget.Box
	// fold slides slot to the edge and back; it is shown unless the
	// dock rests hidden, folded to its reveal strip.
	fold   *widget.Revealer
	slide  *edgeSlide
	reveal *widget.DrawingArea
	axis   widget.Axis
	zoom   dockview.Zoom
	// hovered is the app whose entry is under the pointer, empty for none.
	hovered string
	entries map[string]*dockEntry
	shown   []dockApp
	host    app.Host
	rects   *rectOwner
	// launch starts an app off the loop and hands a failure to failed,
	// on whichever goroutine it meets it.
	launch func(app taskApp, failed func(error))
	// hide is the dock's reveal controller, the bar's too.
	hide *autoHide
	// preview shows an app's windows on a hover rest over its entry.
	preview *windowPreview
	// size is the panel's size as last laid out shown and unzoomed, which
	// a hidden dock keeps for what would cover it and for its reveal strip.
	size widget.Size
	// rested hears each change of size.
	rested func()
	stops  []func()
}

type dockEntry struct {
	*dockview.TaskButton
	indicator *widget.DrawingArea
	app       dockApp
}

// newDock builds output's dock; after runs its delayed hides on the loop.
func newDock(ctx ModuleContext, cfg config.DockConfig, output *app.Output, after func(time.Duration, func()) func()) *dock {
	d := &dock{
		ctx:     ctx,
		cfg:     cfg,
		hub:     ctx.Tasks,
		output:  output,
		axis:    dockview.Axis(cfg.Edge),
		zoom:    dockview.ZoomOf(cfg, ctx.Config),
		entries: map[string]*dockEntry{},
		launch: func(app taskApp, failed func(error)) {
			launchApp(ctx, app, engine.AppContext(ctx.Spawner, engine.FindTerminal(ctx.Config.Launcher.Terminal, ctx.Getenv), ""), failed)
		},
	}
	d.panel = &arrangedBox{Box: dockview.NewPanel(cfg, ctx.Config), arranged: d.arranged}
	d.reveal = widget.NewDrawingArea(revealPx, revealPx)
	d.reveal.AddClass("dock-reveal")
	d.reveal.SetVisible(false)
	across := widget.Column
	if d.axis == widget.Column {
		across = widget.Row
	}
	d.surface = &dockSurface{Box: widget.NewBox(across, 0, 0), d: d}
	d.slot = widget.NewBox(d.axis, 0, 0)
	d.slot.Append(d.panel, true)
	d.fold = widget.NewRevealer(d.slot)
	dockview.Seat(d.fold, cfg.Edge)
	d.fold.SetTransition(dockSideOf(cfg.Edge).slide)
	d.slide = newEdgeSlide(d.fold, dockview.Motion(ctx.Config), d.setFolded, d.claim)
	d.surface.AddClass("dock-surface")
	d.surface.Append(d.fold, true)
	d.surface.Append(d.reveal, false)
	d.hide = &autoHide{
		mode:       dockMode(cfg),
		delay:      autoHideDelay(cfg.AutoHideDelayMs),
		after:      after,
		covered:    func() (bool, bool) { on, _, known := d.windows(); return on, known },
		fullscreen: func() (bool, bool) { _, on, known := d.windows(); return on, known },
		apply:      d.applyHidden,
	}
	d.surface.SetOnHoverWithin(d.hide.setHovered)
	d.preview = newWindowPreview(ctx, d.hide.hold)
	d.rects = d.hub.windows.owner()
	d.stops = append(d.stops, d.hub.windows.subscribe(d.render), d.hub.subscribeGeometry(d.syncHidden))
	d.render()
	return d
}

// close stops following the windows, withdraws the dock's rectangles
// and ends what it runs.
func (d *dock) close() {
	for _, stop := range d.stops {
		stop()
	}
	d.hide.close()
	d.preview.stop()
	d.rects.release()
	d.ctx.gen.retire()
}

// attach keeps the dock's surface, which its rectangles, menus and
// previews are on.
func (d *dock) attach(host app.Host) {
	d.host = host
	d.preview.Attach(host)
}

// render shows an entry per app, reusing each app's entry.
func (d *dock) render() {
	apps := dockApps(d.cfg.Pinned, d.hub.windows.windows(), d.output.Name)
	ids := make([]string, len(apps))
	for i, a := range apps {
		ids[i] = a.appID
	}
	d.hub.apps.want(ids)
	for id := range d.entries {
		if !slices.Contains(ids, id) {
			delete(d.entries, id)
		}
	}
	entries := make([]widget.Widget, len(apps))
	for i, a := range apps {
		e := d.entries[a.appID]
		if e == nil {
			e = d.newEntry()
			d.entries[a.appID] = e
		}
		e.app = a
		e.SetIcon(d.hub.appIcon(a.appID, d.cfg.Icon), d.cfg.Icon)
		e.SetTooltip(d.hub.appName(a.appID))
		e.SetClass("running", a.running())
		if faded := a.minimized(); faded != e.HasClass("minimized") {
			e.SetClass("minimized", faded)
			e.indicator.Invalidate()
		}
		e.indicator.SetVisible(a.running())
		entries[i] = e
	}
	d.shown = apps
	if !slices.Contains(ids, d.hovered) {
		d.hovered = ""
	}
	d.applyZoom()
	d.panel.show(entries)
	d.syncHidden()
}

func (d *dock) newEntry() *dockEntry {
	e := &dockEntry{}
	e.TaskButton, e.indicator = dockview.NewEntry(d.zoom, d.ctx.fileIcons(), func() bool { return e.app.minimized() })
	e.OnClick = func() { d.activate(e.app) }
	e.SetOnPointer(func(ev widget.PointerEvent) bool {
		switch {
		case ev.Button == evdev.BTNRight:
			openTaskMenu(d.ctx, d.host, e, d.menuItems(e.app))
		case ev.Button == evdev.BTNMiddle && e.app.running():
			e.app.close()
		default:
			return false
		}
		return true
	})
	e.SetOnHoverWithin(func(on bool) {
		d.hoverEntry(e.app.appID, on)
		d.preview.hover(on && len(e.app.windows) > 1, e, func() ([]previewWindow, previewActions) { return dockPreview(e.app) })
	})
	return e
}

// dockPreview is an app's windows as its entry's preview shows them.
func dockPreview(a dockApp) ([]previewWindow, previewActions) {
	actions := taskActions{windows: make(map[string]taskWindow, len(a.windows))}
	windows := make([]previewWindow, len(a.windows))
	for i, w := range a.windows {
		id := strconv.Itoa(i)
		actions.windows[id] = w
		windows[i] = previewWindow{id: id, title: w.Title(), appID: w.AppID()}
	}
	return windows, actions
}

// activate launches a closed app and brings up an open one's next
// window.
func (d *dock) activate(a dockApp) {
	if a.running() {
		a.target().Activate()
		return
	}
	app, ok := d.hub.apps.get(a.appID)
	if !ok {
		log.Printf("dock: %s is still being looked up", a.appID)
		return
	}
	if !app.found {
		toastFailure(d.ctx.Toast, "dock", shelllocale.T("dock-no-desktop-entry", i18n.Str("app", a.appID)), fmt.Errorf("no desktop entry for %s", a.appID))
		return
	}
	d.start(app)
}

// start launches app, toasting a launch that fails, or toasts that a
// Focus session blocks it.
func (d *dock) start(app taskApp) {
	if refusal, blocked := d.focusRefusal(app); blocked {
		if d.ctx.Toast != nil {
			d.ctx.Toast(refusal, config.FocusIcon)
		}
		return
	}
	d.launch(app, func(err error) {
		toastFailure(d.ctx.Toast, "dock", shelllocale.T("dock-launch-failed", i18n.Str("app", app.name)), err)
	})
}

// menuItems lists the app's windows, offers to open another, to pin or
// unpin the app, and to close its windows.
func (d *dock) menuItems(a dockApp) []widget.MenuItem {
	items := make([]widget.MenuItem, 0, len(a.windows)+3)
	for _, w := range a.windows {
		items = append(items, menuItem(d.hub.windowTooltip(w), w.Activate))
	}
	if app, ok := d.hub.apps.get(a.appID); ok && app.found {
		items = append(items, menuItem(shelllocale.T("bar-task-launch"), func() { d.start(app) }))
	}
	if a.pinned {
		items = append(items, menuItem(shelllocale.T("dock-unpin"), func() { d.changePinned(dockUnpin(a.appID), "dock-unpin-failed", a.appID) }))
	} else {
		items = append(items, menuItem(shelllocale.T("dock-pin"), func() { d.changePinned(dockPin(a.appID), "dock-pin-failed", a.appID) }))
	}
	if a.running() {
		items = append(items, menuItem(shelllocale.T("bar-task-close"), a.close))
	}
	return items
}

// changePinned saves a change of the dock's pinned apps, toasting the
// message failed names, about appID, when the save fails.
func (d *dock) changePinned(change config.Change, failed, appID string) {
	d.ctx.changeConfig(change, func(err error) {
		if err != nil {
			toastFailure(d.ctx.Toast, "dock", shelllocale.T(failed, i18n.Str("app", appID)), err)
		}
	})
}

// focusRefusal is what launching app says while a Focus session blocks
// it, as the launcher's Applications says it; false while none does.
func (d *dock) focusRefusal(app taskApp) (string, bool) {
	if d.ctx.Focus == nil {
		return "", false
	}
	return search.FocusRefusal(d.ctx.Focus, d.ctx.Clock.Now(), &app.entry)
}

// launchApp starts an app from its desktop entry off the loop, as work of
// the module's generation, a Terminal=true one inside the launcher's
// terminal.
func launchApp(ctx ModuleContext, app taskApp, launch desktopentry.LaunchContext, failed func(error)) {
	mountOffLoop(ctx, func() {
		if err := app.entry.Launch(launch); err != nil {
			failed(fmt.Errorf("launch %s: %w", app.entry.ID, err))
		}
	})
}

// arranged takes the size of the panel just laid out, when it rests,
// and names its entries' rectangles.
func (d *dock) arranged() {
	if d.hide.hidden {
		return
	}
	if d.resting() {
		d.measured(widget.Size{W: d.slot.Bounds().W, H: d.slot.Bounds().H})
	}
	d.claim()
}

// claim names each app's entry as the minimize rectangle of its windows.
func (d *dock) claim() {
	if d.hide.hidden || d.host == nil {
		return
	}
	claims := map[taskWindow]rectClaim{}
	for _, a := range d.shown {
		r := d.entries[a.appID].Bounds()
		for _, w := range a.windows {
			claims[w] = rectClaim{priority: rectFromDock, output: d.output.Name, host: d.host, rect: r}
		}
	}
	d.rects.set(claims)
}

// dockMode is the reveal mode an auto-hiding dock has: it hides while a
// window covers it.
func dockMode(cfg config.DockConfig) config.BarAutoHide {
	if cfg.AutoHide {
		return config.AutoHideWindowsOverlap
	}
	return config.AutoHideNever
}

// windows reports a window covering the dock where it shows and one
// filling its output; known is false without lys-wm's window geometry,
// so an auto-hiding dock shows only under the pointer.
func (d *dock) windows() (covering, fullscreen, known bool) {
	out := wmipc.Rect{X: int(d.output.LogicalX), Y: int(d.output.LogicalY), Width: int(d.output.LogicalW), Height: int(d.output.LogicalH)}
	return windowsOn(d.hub, d.output.Name, dockArea(d.cfg.Edge, out, d.size))
}

// syncHidden lets the reveal controller decide again.
func (d *dock) syncHidden() { d.hide.sync() }

// applyHidden slides the entries out to the edge, folding the surface
// to its reveal strip once they are gone, or unfolds it and slides them
// back in.
func (d *dock) applyHidden(hide bool) {
	if hide {
		d.rects.release()
	} else {
		widget.Rearrange(d.panel)
	}
	d.slide.apply(hide)
}

// setFolded swaps the entries for the reveal strip, or back.
func (d *dock) setFolded(folded bool) {
	if d.axis == widget.Row {
		d.reveal.SetContentSize(d.size.W, revealPx)
	} else {
		d.reveal.SetContentSize(revealPx, d.size.H)
	}
	d.fold.SetVisible(!folded)
	d.reveal.SetVisible(folded)
	d.fitHeadroom()
}

// folded reports whether the dock rests at its reveal strip.
func (d *dock) folded() bool { return d.slide.folded }

// hoverEntry zooms around the app whose entry the pointer entered, and
// back once it left without entering another.
func (d *dock) hoverEntry(appID string, on bool) {
	switch {
	case on:
		d.hovered = appID
	case d.hovered == appID:
		d.hovered = ""
	default:
		return
	}
	d.applyZoom()
}

// applyZoom eases every entry's icon to the size for its distance from
// the hovered one.
func (d *dock) applyZoom() {
	at := slices.IndexFunc(d.shown, func(a dockApp) bool { return a.appID == d.hovered })
	for i, a := range d.shown {
		d.entries[a.appID].ZoomTo(d.zoom.PxAt(i, at))
	}
}

// resting reports whether the panel lays out at its resting size: no
// entry hovered, and every one settled at its base size.
func (d *dock) resting() bool {
	return d.hovered == "" && !slices.ContainsFunc(d.shown, func(a dockApp) bool { return d.entries[a.appID].Shown() != float64(d.zoom.Base) })
}

// measure sizes the resting panel as its styles lay it out, before the
// first frame, so the surface reserves its edge from the start.
func (d *dock) measure() {
	d.measured(widget.SizeWithin(d.slot, widget.Size{W: int(d.output.LogicalW), H: int(d.output.LogicalH)}))
}

// measured takes the resting size of the laid-out panel, settling the
// headroom and the reveal decision after the frame when it changed.
func (d *dock) measured(size widget.Size) {
	if size == d.size {
		return
	}
	d.size = size
	d.ctx.Invoke(func() {
		d.fitHeadroom()
		d.hide.sync()
		if d.rested != nil {
			d.rested()
		}
	})
}

// fitHeadroom keeps the shown surface large enough for the zoomed
// entries, so hovering never resizes it; a hidden dock is its strip.
func (d *dock) fitHeadroom() {
	along, across := d.zoom.Growth()
	if d.folded() || along == 0 {
		d.surface.SetSizeRequest(0, 0)
		return
	}
	if d.axis == widget.Row {
		d.surface.SetSizeRequest(d.size.W+along, d.size.H+across)
	} else {
		d.surface.SetSizeRequest(d.size.W+across, d.size.H+along)
	}
}

// thickness is how far the resting dock reaches out from its edge.
func (d *dock) thickness() int {
	if d.axis == widget.Row {
		return d.size.H
	}
	return d.size.W
}

// dockSurface is the dock's root: it takes pointer input on the panel
// alone, so the headroom kept for zoom passes clicks to what is beneath.
type dockSurface struct {
	*widget.Box
	d *dock
}

// InputRegion is the shown panel with its margins, which reach the
// screen edge so a pointer pushed against it is on the dock, sliding
// included, or all of a folded dock's strip.
func (s *dockSurface) InputRegion() []render.Rect {
	if s.d.folded() {
		return nil
	}
	return []render.Rect{s.d.slot.Bounds()}
}

// dockHost opens the docks of the shell's mount generation.
type dockHost struct {
	app *app.Application
	rt  *barRuntime
	// after runs the docks' auto-hide timers, loopAfter of app.
	after func(time.Duration, func()) func()
}

// open shows one output's dock.
func (h *dockHost) open(output *app.Output, cfg config.DockConfig) (surfaceLayer[config.DockConfig], error) {
	if h.rt.ctx.Tasks == nil {
		return nil, errNoWindowList
	}
	ctx := h.rt.on(output)
	w := &dockWindow{host: h, output: output}
	w.build(ctx, cfg)
	layer, err := h.app.NewLayer(app.LayerConfig{
		Output:    output,
		Layer:     layering.For(ctx.Config.General, config.LayerTop),
		Anchor:    dockSideOf(cfg.Edge).anchor,
		Keyboard:  app.KeyboardNone,
		Namespace: layers.Dock.On(output.Name),
		Title:     layers.Dock.Title(),
		Root:      w.root,
		OnResize:  func(int, int) { w.reserve() },
	})
	if err != nil {
		w.dock.close()
		return nil, err
	}
	w.layer = layer
	w.dock.attach(layer)
	w.reserve()
	return w, nil
}

// dockWindow is an open dock: its layer and the dock it shows.
type dockWindow struct {
	host   *dockHost
	output *app.Output
	layer  *app.LayerWindow
	root   *widget.Box
	dock   *dock
	cfg    config.DockConfig
}

// build fills the window's root with a dock for cfg.
func (w *dockWindow) build(ctx ModuleContext, cfg config.DockConfig) {
	if w.root == nil {
		w.root = widget.NewBox(widget.Row, 0, 0)
		if ctx.Theme != nil {
			ctx.Theme.Attach(w.root)
		}
	}
	w.cfg = cfg
	w.dock = newDock(ctx, cfg, w.output, w.host.after)
	w.dock.rested = w.reserve
	w.root.Clear()
	w.root.Append(w.dock.surface, false)
	w.dock.measure()
}

// reserve keeps the resting dock's thickness clear of windows while it
// does not auto-hide, never the headroom kept for zoom.
func (w *dockWindow) reserve() {
	if w.layer == nil {
		return
	}
	zone := int32(0)
	if !w.cfg.AutoHide {
		zone = intconv.Clamp[int32](w.dock.thickness())
	}
	if err := w.layer.SetExclusiveZone(zone); err != nil {
		log.Printf("dock %s: exclusive zone %d: %v", w.output.Name, zone, err)
	}
}

// Rebuild shows the dock for cfg on the same surface, moving it to the
// new edge.
func (w *dockWindow) Rebuild(cfg config.DockConfig) error {
	if cfg.Edge != w.cfg.Edge {
		if err := w.layer.SetAnchor(dockSideOf(cfg.Edge).anchor); err != nil {
			return fmt.Errorf("move to %s: %w", cfg.Edge, err)
		}
	}
	w.dock.close()
	w.build(w.host.rt.on(w.output), cfg)
	w.dock.attach(w.layer)
	w.reserve()
	return nil
}

func (w *dockWindow) Close() {
	w.dock.close()
	w.layer.Close()
}

// dockFor is the dock config an output shows, and whether it shows one.
func dockFor(cfg *config.Config, connector string) (config.DockConfig, bool) {
	return cfg.Dock, cfg.Dock.ShowsOn(connector)
}
