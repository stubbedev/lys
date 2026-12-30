package bar

import (
	"image"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/shell/service/agenda"
	wallpapershell "github.com/stubbedev/lys/shell/shell/wallpaper"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// widgetsOf are the widgets as the day of ctx has them.
func widgetsOf(ctx ModuleContext, show ...config.WallpaperWidget) *dayWidgets {
	w := newDayWidgets(ctx, show, func() today { return todayOf(ctx) })
	w.show(w.read())
	return w
}

func TestTheWallpaperHasTheDayAsItWasAskedFor(t *testing.T) {
	ctx := calendarContext(t, marchStore(t))
	ctx.Clock = fakeWallAt(march10)
	agendaTitle, todosTitle := shelllocale.T("dropdown-calendar-title"), shelllocale.T("dropdown-todos-title")
	for _, c := range []struct {
		show []config.WallpaperWidget
		want []string
	}{
		{nil, nil},
		{[]config.WallpaperWidget{config.WallpaperAgenda}, []string{agendaTitle}},
		{[]config.WallpaperWidget{config.WallpaperTodos, config.WallpaperAgenda}, []string{todosTitle, agendaTitle}},
	} {
		w := widgetsOf(ctx, c.show...)
		titles := slices.DeleteFunc(treetest.Labels(w), func(s string) bool { return s != agendaTitle && s != todosTitle })
		if !slices.Equal(titles, c.want) {
			t.Errorf("%q shows %q, want %q", c.show, titles, c.want)
		}
	}
}

func TestTheWallpaperLetsGoOfWhatIsOver(t *testing.T) {
	ctx := calendarContext(t, nil)
	_, ctx.Calendar = calendarOf(t, standupAndReview()...)
	ten := time.Date(2027, time.March, 10, 10, 0, 0, 0, time.Local)
	ctx.Clock = fakeWallAt(ten)
	w := widgetsOf(ctx, config.WallpaperAgenda)
	if said := treetest.Labels(w); slices.Contains(said, "Standup") || !slices.Contains(said, "Review") {
		t.Errorf("at ten the wallpaper says %q", said)
	}
	ctx.Clock = fakeWallAt(ten.Add(6 * time.Hour))
	w.show(todayOf(ctx))
	if said := treetest.Labels(w); slices.Contains(said, "Review") || !slices.Contains(said, shelllocale.T("dropdown-calendar-nothing")) {
		t.Errorf("after the last event the wallpaper says %q", said)
	}
}

func TestADayWithNothingSaysSoInALine(t *testing.T) {
	ctx := calendarContext(t, nil)
	_, ctx.Calendar = calendarOf(t)
	ctx.Clock = fakeWallAt(march10)
	w := widgetsOf(ctx, config.WallpaperAgenda, config.WallpaperTodos)
	want := []string{shelllocale.T("dropdown-calendar-nothing"), shelllocale.T("dropdown-todos-empty-title")}
	var quiet []string
	for _, l := range treetest.WithClass(w, css.DimLabel) {
		quiet = append(quiet, l.(*widget.Label).Text())
	}
	if !slices.Equal(quiet, want) {
		t.Errorf("an empty day says %q, want %q", quiet, want)
	}
}

// A press on a row, or on what is said of those that have no room, opens
// Calendar as it does in the dropdowns.
func TestAPressOnTheWallpaperIsOneInTheDropdown(t *testing.T) {
	var events []calendarapi.Occurrence
	var todos []calendarapi.Task
	for i := range int64(maxDayRows + 3) {
		e := eventOn("Event", 10, 9*time.Hour+time.Duration(i)*time.Minute, 10*time.Hour)
		e.Key.Entry = i + 1
		events, todos = append(events, e), append(todos, todoAt(i+1, "Todo", dayOfMarch(10)))
	}
	ctx := todosContext(t, todos)
	_, ctx.Calendar = agendaOf(t, &calendarEvents{events: events, todos: todos, ticks: make(chan struct{})})
	waittest.Until(t, func() bool { return len(ctx.Calendar.Todos().Open) == len(todos) }, "the todos")
	ctx.Clock = fakeWallAt(time.Date(2027, time.March, 10, 8, 0, 0, 0, time.Local))
	asked := ctx.CalendarWindow.(*fakeCalendarWindow).asked
	for _, kind := range []config.WallpaperWidget{config.WallpaperAgenda, config.WallpaperTodos} {
		w := onLoopOf(ctx, func() *dayWidgets { return widgetsOf(ctx, kind) })
		rows, more := treetest.WithClass(w, calEventButtonClass), treetest.WithClass(w, "todos-more")
		if len(rows) != maxDayRows || len(more) != 1 {
			t.Fatalf("%s: %d rows and %d ways to the rest of %d", kind, len(rows), len(more), len(todos))
		}
		if said := treetest.Labels(more[0]); !slices.Equal(said, []string{shelllocale.T("dropdown-todos-more", i18n.Int("count", 3))}) {
			t.Errorf("%s: the rest is said to be %q", kind, said)
		}
		for entry, pressed := range map[int64]widget.Widget{1: rows[0], maxDayRows: rows[maxDayRows-1], maxDayRows + 1: more[0]} {
			doOnLoopOf(ctx, pressed.(*widget.Button).OnClick)
			if got := waittest.For(t, asked, "Calendar"); got.Entry != entry {
				t.Errorf("%s: a press opened %d, want %d", kind, got.Entry, entry)
			}
		}
	}
	w := onLoopOf(ctx, func() *dayWidgets { return widgetsOf(ctx, config.WallpaperTodos) })
	doOnLoopOf(ctx, func() { treetest.All[*widget.CheckButton](w)[1].OnChanged(true) })
	if got := waittest.For(t, ctx.CalendarTodos.(*fakeCalendarTodos).calls, "the todo to be checked off"); got.key.Entry != 2 || !got.done {
		t.Errorf("checked off %+v, want the second", got)
	}
}

func TestATodoCheckedOffOnTheWallpaperStaysForTheDay(t *testing.T) {
	ctx := calendarContext(t, marchStore(t))
	ctx.Clock = fakeWallAt(march10)
	w := widgetsOf(ctx, config.WallpaperTodos)
	checks := treetest.All[*widget.CheckButton](w)
	if len(checks) == 0 {
		t.Fatal("no todo is on the wallpaper")
	}
	d := todayOf(ctx)
	done := d.todos[0]
	w.rows.mark(done, widget.NewBox(widget.Row, 0, 0), true)
	d.open = slices.DeleteFunc(slices.Clone(d.open), func(task calendarapi.Task) bool { return task.Key == done.Key })
	w.show(d)
	if left := treetest.All[*widget.CheckButton](w); len(left) != len(checks) {
		t.Errorf("%d todos are left of %d after one was checked off", len(left), len(checks))
	}
	d.now = d.now.AddDate(0, 0, 1)
	w.show(d)
	if slices.Contains(treetest.Labels(w), done.Todo.Summary) {
		t.Errorf("%q is still there the day after", done.Todo.Summary)
	}
}

func TestTheWidgetsShowOnTheMonitorsTheyAreFor(t *testing.T) {
	cfg := config.Defaults()
	if _, shows := dayWidgetsFor(cfg, "DP-1"); shows {
		t.Error("the wallpaper has widgets by default")
	}
	cfg.Wallpaper.Widgets.Show = []config.WallpaperWidget{config.WallpaperAgenda}
	if _, shows := dayWidgetsFor(cfg, "DP-1"); !shows {
		t.Error("the widgets that were chosen show on no monitor")
	}
	cfg.Wallpaper.Widgets.Monitors = []string{"HDMI-A-1"}
	if _, shows := dayWidgetsFor(cfg, "DP-1"); shows {
		t.Error("the widgets show on a monitor they are not for")
	}
}

// drawnOnWallpaper has the widgets show in the corner of a monitor of size, and
// saves that as name. check looks at them first.
func drawnOnWallpaper(t *testing.T, ctx ModuleContext, size image.Point, scale int, name string, check func(w *dayWidgets)) {
	t.Helper()
	paper := image.NewRGBA(image.Rect(0, 0, size.X*scale/render.FractionalDenom, size.Y*scale/render.FractionalDenom))
	wallpapershell.PaintBuiltin(paper)
	shown := onLoopOf(ctx, func() *dayWidgets {
		return widgetsOf(ctx, config.WallpaperAgenda, config.WallpaperTodos, config.WallpaperNote)
	})
	doOnLoopOf(ctx, func() {
		root := widget.NewBox(widget.Column, 0, 24)
		root.Append(shown, false)
		wall := widget.NewImage(paper)
		wall.SetSizeRequest(size.X, size.Y)
		monitor := widget.NewOverlay().Append(wall).AppendAligned(root, widget.AlignEnd, widget.AlignStart)
		ctx.Theme.Attach(monitor)
		d := treetest.NewFrames(treetest.DrawRaster)
		d.Start(t, monitor, size.X, size.Y, scale, render.Color(0xff000000))
		d.Settle(t, 8)
		windowtest.Goldens{}.Keep(t, windowtest.Shown(t, d, monitor.Bounds()), name)
		check(shown)
	})
}

func TestTheWidgetsLayOutOnTheWallpaper(t *testing.T) {
	for name, appearance := range map[string]config.Appearance{"dark": config.AppearanceDark, "light": config.AppearanceLight} {
		ctx := pictured(t, appearance)
		withNote(t, &ctx, "Packing.md", packing)
		drawnOnWallpaper(t, ctx, image.Pt(1440, 900), render.FractionalDenom, "wallpaper-widgets-"+name, func(shown *dayWidgets) {
			card := shown.Bounds()
			for _, label := range treetest.All[*widget.Label](shown) {
				if b := label.Bounds(); !b.Empty() && (b.X < card.X || b.X+b.W > card.X+card.W) {
					t.Errorf("%s: %q lies at %+v outside of the widgets", name, label.Text(), b)
				}
			}
		})
	}
}

func TestTheWidgetsAreWhereTheirCornerIs(t *testing.T) {
	was, size := wmipc.Rect{X: 1000, Y: 40, Width: 400, Height: 300}, widget.Size{W: 420, H: 500}
	for anchor, want := range map[app.Anchor]wmipc.Rect{
		app.AnchorTop | app.AnchorLeft:     {X: 1000, Y: 40, Width: 420, Height: 500},
		app.AnchorTop | app.AnchorRight:    {X: 980, Y: 40, Width: 420, Height: 500},
		app.AnchorBottom | app.AnchorLeft:  {X: 1000, Y: -160, Width: 420, Height: 500},
		app.AnchorBottom | app.AnchorRight: {X: 980, Y: -160, Width: 420, Height: 500},
	} {
		if got := cornered(was, anchor, size); got != want {
			t.Errorf("anchored at %v they are at %+v, want %+v", anchor, got, want)
		}
	}
}

// dayWatched are widgets that are followed, whose day has another event each time
// it is read, so that no reading passes without a frame.
type dayWatched struct {
	*dayWatch
	ctx         ModuleContext
	frames      *treetest.Frames
	reads       atomic.Int32
	hidden      bool
	total, told dayCost
}

type dayCost struct{ reads, frames int }

func watchDay(t *testing.T) *dayWatched {
	t.Helper()
	ctx := calendarContext(t, nil)
	ctx.Clock, ctx.Polls = fakeWallAt(march10), testPollHub(t)
	w := &dayWatched{ctx: ctx, frames: treetest.NewFrames(treetest.DrawRaster)}
	read := func() today {
		d := todayOf(ctx)
		d.events = []agenda.Event{{Summary: strconv.Itoa(int(w.reads.Add(1))), Start: march10.Add(time.Hour), End: march10.Add(2 * time.Hour)}}
		return d
	}
	doOnLoopOf(ctx, func() {
		w.dayWatch = &dayWatch{widgets: newDayWidgets(ctx, []config.WallpaperWidget{config.WallpaperAgenda}, read), covered: func() bool { return w.hidden }}
		w.widgets.show(read())
		w.frames.Start(t, w.widgets, 400, 300, render.FractionalDenom, render.Color(0xff000000))
	})
	t.Cleanup(func() { doOnLoopOf(ctx, w.stop) })
	return w
}

// spent is how often the day was read and how many frames were drawn since the
// last time.
func (w *dayWatched) spent(t *testing.T) dayCost {
	t.Helper()
	doOnLoopOf(w.ctx, func() {
		for range 4 {
			if len(w.frames.Frame(t).Damage) > 0 {
				w.total.frames++
			}
		}
	})
	w.total.reads = int(w.reads.Load())
	spent := dayCost{w.total.reads - w.told.reads, w.total.frames - w.told.frames}
	w.told = w.total
	return spent
}

// shows waits for the widgets to have what reading n of the day had.
func (w *dayWatched) shows(t *testing.T, n int32) {
	t.Helper()
	waittest.Until(t, func() bool {
		return onLoopOf(w.ctx, func() bool { return slices.Contains(treetest.Labels(w.widgets), strconv.Itoa(int(n))) })
	}, "the day as it was read last")
}

func (w *dayWatched) look(covered bool) {
	doOnLoopOf(w.ctx, func() {
		w.hidden = covered
		w.attend()
	})
}

// minute is the time or the calendar telling the widgets of a change.
func (w *dayWatched) minute() {
	w.ctx.Polls.mu.Lock()
	m, followed := w.ctx.Polls.samplers[dayWidgetsPoll].(*sampler[today])
	w.ctx.Polls.mu.Unlock()
	if followed {
		m.fire()
	}
}

func TestTheWidgetsCostNothingWhileNobodySeesThem(t *testing.T) {
	w := watchDay(t)
	w.look(false)
	w.shows(t, 2)
	w.spent(t)
	w.minute()
	w.shows(t, 3)
	if cost := w.spent(t); cost.reads != 1 || cost.frames == 0 {
		t.Fatalf("a change of the day cost %+v, want it read once and drawn", cost)
	}

	w.ctx.Polls.setLocked(true)
	for range 3 {
		w.minute()
		w.look(false)
	}
	if cost := w.spent(t); cost != (dayCost{}) {
		t.Errorf("under the lock the widgets cost %+v", cost)
	}
	w.ctx.Polls.setLocked(false)
	w.shows(t, 4)
	w.spent(t)

	w.look(true)
	awaitWork(t, "the widgets to leave the day", w.ctx.Polls.waitWork)
	for range 3 {
		w.minute()
		w.look(true)
	}
	if cost := w.spent(t); cost != (dayCost{}) {
		t.Errorf("covered by a window the widgets cost %+v", cost)
	}
	w.look(false)
	w.shows(t, 5)
	if cost := w.spent(t); cost.reads != 1 || cost.frames == 0 {
		t.Errorf("back in view the widgets cost %+v, want the day read once and drawn", cost)
	}
}
