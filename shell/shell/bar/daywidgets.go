package bar

import (
	"context"
	"errors"
	"fmt"
	"log"
	"reflect"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/layers"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/compositor"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/shell/shell/layering"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	// dayWidgetsPoll names the reading of the day in the poll hub.
	dayWidgetsPoll = "day-widgets"

	dayWidgetsMarginRem = 1.5
	dayWidgetsWidthRem  = 20
)

// today is what the widgets on the wallpaper show: the events of today that are
// not over, and the open todos.
type today struct {
	calendarDay
	open  []calendarapi.Task
	lists []calendarapi.Calendar
}

func todayOf(ctx ModuleContext) today {
	now := ctx.Clock.Now()
	shown := today{near: -1, now: now}
	if ctx.Calendar == nil {
		return shown
	}
	events := ctx.Calendar.Month(now.Year(), now.Month()).Day(now.Day())
	shown.events = slices.DeleteFunc(slices.Clone(events), func(e agenda.Event) bool { return !e.AllDay && !now.Before(e.End) })
	shown.near = nearCall(ctx.Config, shown.events, now)
	todos := ctx.Calendar.Todos()
	shown.open, shown.lists = todos.Open, todos.Lists
	shown.todos = agenda.OnDay(todos.Open, now, now)
	return shown
}

func (d today) same(o today) bool {
	return d.calendarDay.same(o.calendarDay) && reflect.DeepEqual(d.lists, o.lists) && slices.EqualFunc(d.todos, o.todos, func(a, b calendarapi.Task) bool {
		return agenda.Late(a, d.now) == agenda.Late(b, o.now)
	})
}

// dayWidgets are the widgets on the wallpaper, one under another: the day as the
// dropdowns have it.
type dayWidgets struct {
	*widget.Box
	ctx   ModuleContext
	read  func() today
	kinds []config.WallpaperWidget
	rows  *calendarRows
	// day is what is on show.
	day today
}

func newDayWidgets(ctx ModuleContext, kinds []config.WallpaperWidget, read func() today) *dayWidgets {
	font, px := dropdownFont(ctx)
	w := &dayWidgets{Box: widget.NewBox(widget.Column, 2*widget.Current().Spacing, 0), ctx: ctx, read: read, kinds: kinds, rows: newCalendarRows(ctx, font, px, nil)}
	w.AddClass("day-widgets", "calendar-dropdown")
	w.SetSizeRequest(int(dayWidgetsWidthRem*styling.RemBase*float64(ctx.Config.Styling.Scale)), 0)
	return w
}

func (w *dayWidgets) show(d today) {
	if widget.DateOf(d.now) != widget.DateOf(w.day.now) {
		w.rows.forget()
	}
	w.day = d
	w.Clear()
	for _, kind := range w.kinds {
		switch kind {
		case config.WallpaperAgenda:
			w.Append(w.agendaCard(d), false)
		case config.WallpaperTodos:
			w.Append(w.todosCard(d), false)
		}
	}
}

func (w *dayWidgets) card(icon, title string, rows []widget.Widget) widget.Widget {
	content := dropdownContent()
	content.Append(dropdownGroup(rows...), false)
	card := widget.NewBox(widget.Column, 0, 0)
	card.AddClass("day-widget")
	card.Append(dropdownHeader(w.rows.font, icon, title), false)
	card.Append(content, false)
	return card
}

func (w *dayWidgets) empty(text string) []widget.Widget {
	return []widget.Widget{w.rows.label(styling.Body, text, css.DimLabel)}
}

func (w *dayWidgets) agendaCard(d today) widget.Widget {
	rows := w.empty(shelllocale.T("dropdown-calendar-nothing"))
	if len(d.events) > 0 {
		rows = w.rows.eventRows(d.events, d.near, shellClock(w.rows.ctx.Config))
	}
	return w.card(symbolic.Calendar, shelllocale.T("dropdown-calendar-title"), rows)
}

func (w *dayWidgets) todosCard(d today) widget.Widget {
	todos := agenda.OnDay(w.rows.kept(d.open), d.now, d.now)
	rows := w.empty(shelllocale.T("dropdown-todos-empty-title"))
	if len(todos) > 0 {
		lists, clock := agenda.Todos{Lists: d.lists}, shellClock(w.rows.ctx.Config)
		rows = w.rows.todoRows(todos, lists, func(t calendarapi.Task) todoTime { return dayTime(t, d.now, clock) })
	}
	return w.card(config.TodosIcon, shelllocale.T("dropdown-todos-title"), rows)
}

// dayWatch keeps the widgets at what the day has while they can be seen: covered
// by windows it follows nothing, and under the lock it reads nothing.
type dayWatch struct {
	widgets *dayWidgets
	// covered reports whether windows hide the widgets.
	covered func() bool
	// leave ends the following, nil while there is none.
	leave context.CancelFunc
}

// attend follows the day or stops, as the widgets came into view or went out of
// it.
func (w *dayWatch) attend() {
	switch covered := w.covered(); {
	case covered:
		w.stop()
	case w.leave == nil:
		if err := w.follow(); err != nil {
			log.Printf("widgets on the wallpaper: they stay as they are: %v", err)
		}
	}
}

func (w *dayWatch) follow() error {
	ctx, shown := w.widgets.ctx, w.widgets
	life, leave := context.WithCancel(ctx.Life())
	w.leave = leave
	follow := wallSource(ctx.Calendar, ctx.Clock, time.Minute)
	return joinSampler(life, ctx.Polls, samplerSpec[today]{
		key:   dayWidgetsPoll,
		pause: pauseLocked,
		source: func(life context.Context, spawn func(func()), fire func(), pace func(time.Duration) time.Duration) error {
			if err := follow(life, spawn, fire, pace); err != nil {
				return err
			}
			spawn(fire)
			return nil
		},
		sample: func() (today, bool) { return shown.read(), true },
		same:   today.same,
	}, func(d today) {
		ctx.Invoke(func() {
			if life.Err() == nil && !d.same(shown.day) {
				shown.show(d)
			}
		})
	})
}

func (w *dayWatch) stop() {
	if w.leave != nil {
		w.leave()
		w.leave = nil
	}
}

// dayWidgetsHost opens the widgets on the wallpaper of the shell's mount
// generation.
type dayWidgetsHost struct {
	app *app.Application
	rt  *barRuntime
}

// open shows the widgets of one output.
func (h *dayWidgetsHost) open(output *app.Output, cfg config.WallpaperWidgetsConfig) (surfaceLayer[config.WallpaperWidgetsConfig], error) {
	ctx := h.rt.ctx
	place := placeOf(ctx.Config, cfg)
	w := &dayWidgetsWindow{host: h, output: output, root: widget.NewBox(widget.Column, 0, 0), anchor: place.anchor}
	if ctx.Theme != nil {
		ctx.Theme.Attach(w.root)
	}
	w.build(cfg)
	layer, err := h.app.NewLayer(app.LayerConfig{
		Output:         output,
		Layer:          app.LayerBottom,
		Anchor:         place.anchor,
		Margin:         place.margin,
		Keyboard:       app.KeyboardNone,
		Namespace:      layers.WallpaperWidgets.On(output.Name),
		Title:          layers.WallpaperWidgets.Title(),
		Root:           w.root,
		BackgroundBlur: place.blurred,
		OnResize: func(width, height int) {
			w.size = widget.Size{W: width, H: height}
			w.locate()
		},
	})
	if err != nil {
		w.leave()
		return nil, err
	}
	w.layer = layer
	return w, nil
}

// dayWidgetsPlace is where the config has the widgets, and whether what is behind
// them is blurred.
type dayWidgetsPlace struct {
	anchor  app.Anchor
	margin  app.Margins
	blurred bool
}

func placeOf(cfg *config.Config, widgets config.WallpaperWidgetsConfig) dayWidgetsPlace {
	anchor := layering.ScreenAnchors(widgets.Position)
	return dayWidgetsPlace{
		anchor: anchor, margin: layering.Margins(anchor, int32(dayWidgetsMarginRem*styling.RemBase*float64(cfg.Styling.Scale))),
		blurred: cfg.Styling.SurfaceOpacity(cfg.Bar.DropdownOpacity) < 100,
	}
}

// dayWidgetsWindow is the open layer with the widgets of an output.
type dayWidgetsWindow struct {
	host   *dayWidgetsHost
	output *app.Output
	layer  *app.LayerWindow
	root   *widget.Box
	anchor app.Anchor
	watch  *dayWatch
	// area is where lys-wm has the layer, empty while that is not known, and size
	// how large it is.
	area wmipc.Rect
	size widget.Size
	// asking is set while lys-wm is asked for area.
	asking bool
	unhear func()
}

func (w *dayWidgetsWindow) build(cfg config.WallpaperWidgetsConfig) {
	ctx := w.host.rt.ctx
	ctx.Connector = w.output.Name
	w.watch = &dayWatch{widgets: newDayWidgets(ctx, cfg.Show, func() today { return todayOf(ctx) }), covered: w.covered}
	w.root.Clear()
	w.root.Append(w.watch.widgets, false)
	w.watch.widgets.show(w.watch.widgets.read())
	w.watch.attend()
	w.unhear = func() {}
	if ctx.Tasks != nil {
		w.unhear = ctx.Tasks.subscribeGeometry(w.look)
	}
}

// leave stops following the day and the windows.
func (w *dayWidgetsWindow) leave() {
	w.unhear()
	w.watch.stop()
}

// look has the widgets followed or left as the windows now lie. That they are
// covered goes by where they are now, as a bar may have moved them.
func (w *dayWidgetsWindow) look() {
	if w.area == (wmipc.Rect{}) || w.watch.leave != nil && w.covered() {
		w.locate()
		return
	}
	w.watch.attend()
}

func (w *dayWidgetsWindow) covered() bool {
	hub := w.host.rt.ctx.Tasks
	if hub == nil || w.area == (wmipc.Rect{}) {
		return false
	}
	windows, known := hub.geometry()
	return known && hidden(windows, w.output.Name, w.area)
}

// cornered is r at another size, with the corner that anchor holds where it is:
// lys-wm may not have shown the layer at that size yet.
func cornered(r wmipc.Rect, anchor app.Anchor, size widget.Size) wmipc.Rect {
	if anchor&app.AnchorRight != 0 {
		r.X += r.Width - size.W
	}
	if anchor&app.AnchorBottom != 0 {
		r.Y += r.Height - size.H
	}
	r.Width, r.Height = size.W, size.H
	return r
}

// locate asks lys-wm where the layer is.
func (w *dayWidgetsWindow) locate() {
	ctx := w.host.rt.ctx
	if ctx.Compositor != compositor.LysWM || w.asking {
		return
	}
	w.asking = true
	mountOffLoop(ctx, func() {
		var all []wmipc.Layer
		err := boundedWrite(ctx, func(asked context.Context) (err error) {
			all, err = ctx.WM.Layers(asked)
			return err
		})
		if err != nil {
			log.Printf("widgets on the wallpaper of %s: where they are: %v", w.output.Name, err)
		}
		at := slices.IndexFunc(all, func(l wmipc.Layer) bool { return l.Namespace == layers.WallpaperWidgets.On(w.output.Name) })
		returnToLoop(ctx, func() {
			w.asking = false
			if at >= 0 {
				w.area = cornered(all[at].Rect, w.anchor, w.size)
				w.watch.attend()
			}
		})
	})
}

// Rebuild shows the widgets of cfg on the same surface, moving it to where they
// now lie.
func (w *dayWidgetsWindow) Rebuild(cfg config.WallpaperWidgetsConfig) error {
	place := placeOf(w.host.rt.ctx.Config, cfg)
	if err := errors.Join(w.layer.SetAnchor(place.anchor), w.layer.SetMargin(place.margin)); err != nil {
		return fmt.Errorf("move the widgets to %s: %w", cfg.Position, err)
	}
	w.layer.SetBackgroundBlur(place.blurred)
	w.leave()
	w.anchor, w.area = place.anchor, wmipc.Rect{}
	w.build(cfg)
	w.locate()
	return nil
}

func (w *dayWidgetsWindow) Close() {
	w.leave()
	w.layer.Close()
}

// dayWidgetsFor is the widgets an output shows, and whether it shows any.
func dayWidgetsFor(cfg *config.Config, connector string) (config.WallpaperWidgetsConfig, bool) {
	widgets := cfg.Wallpaper.Widgets
	return widgets, widgets.ShowsOn(connector)
}
