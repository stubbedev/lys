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
	"github.com/stubbedev/lys/shell/service/wallnote"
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
// not over, the open todos and the note that was chosen.
type today struct {
	calendarDay
	open  []calendarapi.Task
	lists []calendarapi.Calendar
	note  wallnote.Note
}

func todayOf(ctx ModuleContext) today {
	now := ctx.Clock.Now()
	shown := today{near: -1, now: now}
	if ctx.WallNote != nil {
		shown.note = ctx.WallNote.Note()
	}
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
	return d.note == o.note && d.calendarDay.same(o.calendarDay) && reflect.DeepEqual(d.lists, o.lists) && slices.EqualFunc(d.todos, o.todos, func(a, b calendarapi.Task) bool {
		return agenda.Late(a, d.now) == agenda.Late(b, o.now)
	})
}

// dayWidgets are the widgets on the wallpaper, one under another: the day as the
// dropdowns have it.
type dayWidgets struct {
	*widget.Box
	ctx  ModuleContext
	read func() today
	rows *calendarRows
	// cards show the day, each its part of it.
	cards []func(today) widget.Widget
	// day is what is on show.
	day today
}

func newDayWidgets(ctx ModuleContext, kinds []config.WallpaperWidget, read func() today) *dayWidgets {
	font, px := dropdownFont(ctx)
	w := &dayWidgets{Box: widget.NewBox(widget.Column, 2*widget.Current().Spacing, 0), ctx: ctx, read: read, rows: newCalendarRows(ctx, font, px, nil)}
	w.AddClass("day-widgets", "calendar-dropdown")
	w.SetSizeRequest(int(dayWidgetsWidthRem*styling.RemBase*float64(ctx.Config.Styling.Scale)), 0)
	for _, kind := range kinds {
		switch kind {
		case config.WallpaperAgenda:
			w.cards = append(w.cards, w.agendaCard())
		case config.WallpaperTodos:
			w.cards = append(w.cards, w.todosCard())
		case config.WallpaperNote:
			w.cards = append(w.cards, w.noteCards())
		}
	}
	return w
}

func (w *dayWidgets) show(d today) {
	if widget.DateOf(d.now) != widget.DateOf(w.day.now) {
		w.rows.forget()
	}
	w.day = d
	shown := make([]widget.Widget, len(w.cards))
	for i, card := range w.cards {
		shown[i] = card(d)
	}
	w.SetChildren(shown...)
}

func (w *dayWidgets) card(icon, title string, rows widget.Widget, actions ...widget.Widget) widget.Widget {
	content := dropdownContent()
	content.Append(rows, false)
	card := widget.NewBox(widget.Column, 0, 0)
	card.AddClass("day-widget")
	card.Append(dropdownHeader(w.rows.font, icon, title, actions...), false)
	card.Append(content, false)
	return card
}

func (w *dayWidgets) empty(text string) widget.Widget {
	return w.rows.label(styling.Body, text, css.DimLabel)
}

func (w *dayWidgets) agendaCard() func(today) widget.Widget {
	nothing, group, events := w.empty(shelllocale.T("dropdown-calendar-nothing")), dropdownGroup(), w.rows.shortEvents()
	card := w.card(symbolic.Calendar, shelllocale.T("dropdown-calendar-title"), group)
	return func(d today) widget.Widget {
		rows := events.widgets(eventsShown(d.events, d.near))
		if len(rows) == 0 {
			rows = []widget.Widget{nothing}
		}
		group.SetChildren(rows...)
		return card
	}
}

func (w *dayWidgets) todosCard() func(today) widget.Widget {
	nothing, group, todos := w.empty(shelllocale.T("dropdown-todos-empty-title")), dropdownGroup(), w.rows.shortTodos()
	card := w.card(config.TodosIcon, shelllocale.T("dropdown-todos-title"), group)
	clock := shellClock(w.ctx.Config)
	return func(d today) widget.Widget {
		tasks := agenda.OnDay(w.rows.kept(d.open), d.now, d.now)
		rows := todos.widgets(todosShown(tasks, agenda.Todos{Lists: d.lists}, func(t calendarapi.Task) todoTime { return dayTime(t, d.now, clock) }))
		if len(rows) == 0 {
			rows = []widget.Widget{nothing}
		}
		group.SetChildren(rows...)
		return card
	}
}

// noteCards are the cards of the note, another for each that says something else.
func (w *dayWidgets) noteCards() func(today) widget.Widget {
	var card widget.Widget
	var of wallnote.Note
	return func(d today) widget.Widget {
		if card == nil || d.note != of {
			card, of = w.noteCard(d.note), d.note
		}
		return card
	}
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
			if ctx.WallNote != nil {
				changes, stop := ctx.WallNote.Changes()
				spawn(func() { fireOnTicks(life, changes, stop, fire) })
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
	w := &dayWidgetsWindow{host: h, output: output, root: widget.NewBox(widget.Column, 0, 0), place: place, room: int(output.LogicalH)}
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
	if w.unwatch, err = h.app.WatchUsable(output, func(s widget.Size) {
		w.room = s.H
		w.fit()
	}); err != nil {
		w.Close()
		return nil, err
	}
	return w, nil
}

// dayWidgetsPlace is where the config has the widgets, and whether what is behind
// them is blurred.
type dayWidgetsPlace struct {
	anchor app.Anchor
	margin app.Margins
	// inset is how far they stay from the edges of the screen.
	inset   int
	blurred bool
}

func placeOf(cfg *config.Config, widgets config.WallpaperWidgetsConfig) dayWidgetsPlace {
	anchor := layering.ScreenAnchors(widgets.Position)
	inset := int32(dayWidgetsMarginRem * styling.RemBase * float64(cfg.Styling.Scale))
	return dayWidgetsPlace{
		anchor: anchor, margin: layering.Margins(anchor, inset), inset: int(inset),
		blurred: cfg.Styling.SurfaceOpacity(cfg.Bar.DropdownOpacity) < 100,
	}
}

// dayWidgetsWindow is the open layer with the widgets of an output.
type dayWidgetsWindow struct {
	host   *dayWidgetsHost
	ctx    ModuleContext
	output *app.Output
	layer  *app.LayerWindow
	root   *widget.Box
	place  dayWidgetsPlace
	watch  *dayWatch
	scroll *widget.Scroll
	// room is how high the output is beside its bars, 0 while that is not known,
	// and unwatch ends the
	// following of it.
	room    int
	unwatch func()
	// area is where lys-wm has the layer, empty while that is not known, and size
	// how large it is.
	area wmipc.Rect
	size widget.Size
	// asking is set while lys-wm is asked for area.
	asking bool
	unhear func()
}

func (w *dayWidgetsWindow) build(cfg config.WallpaperWidgetsConfig) {
	ctx := w.host.rt.on(w.output)
	w.ctx, w.asking = ctx, false
	w.watch = &dayWatch{widgets: newDayWidgets(ctx, cfg.Shown(), func() today { return todayOf(ctx) }), covered: w.covered}
	w.root.Clear()
	w.scroll = wallScroll(w.watch.widgets)
	w.fit()
	w.root.Append(w.scroll, false)
	w.watch.widgets.show(w.watch.widgets.read())
	w.watch.attend()
	w.unhear = func() {}
	if ctx.Tasks != nil {
		w.unhear = ctx.Tasks.subscribeGeometry(w.look)
	}
}

// fit has the widgets end within the room of the output, past which they scroll.
func (w *dayWidgetsWindow) fit() {
	most := 0
	if w.room > 0 {
		most = max(1, w.room-2*w.place.inset)
	}
	w.scroll.SetMaxContentHeight(most)
}

// wallScroll is what the widgets scroll in where they are higher than the screen.
func wallScroll(widgets *dayWidgets) *widget.Scroll {
	s := widget.NewScroll(widgets)
	s.VerticalOnly, s.PropagateNaturalWidth, s.PropagateNaturalHeight = true, true, true
	s.ShowBars, s.Overlay = true, true
	return s
}

// leave stops following the day and the windows, and ends what the widgets run.
func (w *dayWidgetsWindow) leave() {
	w.unhear()
	w.watch.stop()
	w.ctx.gen.retire()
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
	hub := w.ctx.Tasks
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
	ctx := w.ctx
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
				w.area = cornered(all[at].Rect, w.place.anchor, w.size)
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
	w.place, w.area = place, wmipc.Rect{}
	w.build(cfg)
	w.locate()
	return nil
}

func (w *dayWidgetsWindow) Close() {
	w.leave()
	if w.unwatch != nil {
		w.unwatch()
	}
	w.layer.Close()
}

// dayWidgetsFor is the widgets an output shows, and whether it shows any.
func dayWidgetsFor(cfg *config.Config, connector string) (config.WallpaperWidgetsConfig, bool) {
	widgets := cfg.Wallpaper.Widgets
	return widgets, widgets.ShowsOn(connector)
}
