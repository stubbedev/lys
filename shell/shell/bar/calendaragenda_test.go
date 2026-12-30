package bar

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/shell/service/undoing/undoingtest"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// march10 is in the middle of the day that the fixtures have most on.
var march10 = time.Date(2027, time.March, 10, 8, 50, 0, 0, time.Local)

type addCall struct {
	at calendarapi.Place
	t  calendarapi.Todo
	r  calendarapi.Remind
}

type doneCall struct {
	key  calendarapi.Key
	done bool
}

// fakeCalendarTodos records what was checked off.
type fakeCalendarTodos struct {
	calls chan doneCall
	added chan addCall
	// undone answers an undo; nil has none.
	undone func(calendarapi.Token) error
	err    error
}

func (f *fakeCalendarTodos) SetDone(_ context.Context, keys []calendarapi.Key, done bool) (calendarapi.Token, error) {
	f.calls <- doneCall{keys[0], done}
	return "done", f.err
}

func (f *fakeCalendarTodos) Undo(_ context.Context, token calendarapi.Token) (calendarapi.Token, error) {
	return "", f.undone(token)
}

func (f *fakeCalendarTodos) AddTodo(_ context.Context, at calendarapi.Place, t calendarapi.Todo, r calendarapi.Remind) (calendarapi.Changed, error) {
	f.added <- addCall{at, t, r}
	return calendarapi.Changed{}, f.err
}

func todoAt(entry int64, name string, due calendarapi.Moment) calendarapi.Task {
	return calendarapi.Task{Key: calendarapi.Key{Entry: entry}, List: "work", Todo: calendarapi.Todo{Summary: name, Due: due}}
}

func dayOfMarch(d int) calendarapi.Moment {
	return calendarapi.DayOf(time.Date(2027, time.March, d, 0, 0, 0, 0, time.UTC))
}

func marchTodos() []calendarapi.Task {
	return []calendarapi.Task{
		todoAt(1, "Send the invoice", dayOfMarch(10)), todoAt(2, "Renew the domain", dayOfMarch(8)),
		todoAt(3, "Call the printer", calendarapi.At(time.Date(2027, time.March, 10, 17, 30, 0, 0, time.Local))),
		todoAt(4, "Bread", dayOfMarch(11)), todoAt(5, "Read a book", calendarapi.Moment{}),
	}
}

type calendarDayView struct {
	*calendarView
	source *calendarEvents
	window *fakeCalendarWindow
	todos  *fakeCalendarTodos
	toasts chan string
	offers undoingtest.Offers
}

func openCalendarDay(t *testing.T, fails error) *calendarDayView {
	t.Helper()
	source, store := agendaOf(t, &calendarEvents{events: callAndReview(), todos: marchTodos(), ticks: make(chan struct{})})
	changes, stop := store.Changes()
	defer stop()
	for len(store.Todos().Open) == 0 {
		waittest.For(t, changes, "the todos")
	}
	d := &calendarDayView{
		source: source, window: &fakeCalendarWindow{asked: make(chan calendarapi.Key, 1)},
		todos: &fakeCalendarTodos{calls: make(chan doneCall, 1), added: make(chan addCall, 1), err: fails}, toasts: make(chan string, 1),
	}
	ctx := calendarContext(t, store)
	ctx.Clock, ctx.CalendarWindow, ctx.CalendarTodos = fakeWallAt(march10), d.window, d.todos
	ctx.Toast = func(label, _ string) { d.toasts <- label }
	ctx.Undo = d.offers.Offer
	d.calendarView = openView(t, ctx, calendarDropdown).(*calendarView)
	return d
}

func (d *calendarDayView) row(name string) (*widget.Box, *widget.CheckButton) {
	var row *widget.Box
	var check *widget.CheckButton
	doOnLoopOf(d.ctx, func() {
		for _, w := range treetest.WithClass(d.agenda, calTodoClass) {
			if slices.Contains(treetest.Labels(w), name) {
				row = w.(*widget.Box)
				check = treetest.WithClass(w, "calendar-todo-check")[0].(*widget.CheckButton)
			}
		}
	})
	return row, check
}

func (d *calendarDayView) said() []string {
	return onLoopOf(d.ctx, func() []string { return treetest.Labels(d.agenda) })
}

func TestADayListsItsTodosAfterItsEvents(t *testing.T) {
	d := openCalendarDay(t, nil)
	want := []string{
		"Standup", "09:00 – 09:15 · Room 2", "Review", "14:00 – 15:00 · Room 2",
		"Renew the domain", shelllocale.T("dropdown-calendar-late"), "Send the invoice", "Call the printer", "17:30",
	}
	if got := d.said(); !slices.Equal(got, want) {
		t.Errorf("March 10 has %q, want %q", got, want)
	}
	doOnLoopOf(d.ctx, func() { d.cal.Select(widget.Date{Year: 2027, Month: time.March, Day: 11}) })
	if got := d.said(); !slices.Equal(got, []string{"Bread"}) {
		t.Errorf("March 11 has %q", got)
	}
	doOnLoopOf(d.ctx, func() { d.cal.Select(widget.Date{Year: 2027, Month: time.March, Day: 12}) })
	if got := d.said(); !slices.Equal(got, []string{shelllocale.T("dropdown-calendar-nothing")}) {
		t.Errorf("a day without anything has %q", got)
	}
}

func TestOnlyTheCallThatIsNearStandsOut(t *testing.T) {
	d := openCalendarDay(t, nil)
	stands := func() bool {
		return onLoopOf(d.ctx, func() bool {
			return treetest.WithClass(d.agenda, calEventJoinClass)[0].(*widget.Button).HasClass(css.SuggestedAction)
		})
	}
	if !stands() {
		t.Error("ten minutes before the call its button does not stand out")
	}
	doOnLoopOf(d.ctx, func() { d.ctx.Clock = fakeWallAt(march10.Add(-time.Hour)); d.tick() })
	if stands() {
		t.Error("an hour before the call its button stands out")
	}
}

func TestATodoCheckedOffStaysUntilTheDropdownCloses(t *testing.T) {
	d := openCalendarDay(t, nil)
	row, check := d.row("Send the invoice")
	doOnLoopOf(d.ctx, check.Toggle)
	if got, want := waittest.For(t, d.todos.calls, "the check"), (doneCall{calendarapi.Key{Entry: 1}, true}); got != want {
		t.Fatalf("asked %+v, want %+v", got, want)
	}
	d.source.mu.Lock()
	d.source.todos = d.source.todos[1:]
	d.source.mu.Unlock()
	changes, stop := d.ctx.Calendar.Changes()
	defer stop()
	d.source.set(callAndReview()...)
	for len(d.ctx.Calendar.Todos().Open) != 4 {
		waittest.For(t, changes, "the todo to be done")
	}
	doOnLoopOf(d.ctx, d.refreshEvents)
	if again, _ := d.row("Send the invoice"); again != row || !row.HasClass("done") {
		t.Error("the todo that was checked off is not where it was")
	}
	doOnLoopOf(d.ctx, check.Toggle)
	if got := waittest.For(t, d.todos.calls, "the check"); got.done {
		t.Error("a second click does not open it again")
	}
	doOnLoopOf(d.ctx, func() { d.dropdownHidden(); d.dropdownOpened() })
	if again, _ := d.row("Send the invoice"); again != nil {
		t.Error("the todo is still there as the dropdown opens again")
	}
}

func TestATodoThatCannotBeCheckedOffIsOpenAgainAndSaysSo(t *testing.T) {
	d := openCalendarDay(t, errors.New("no such service"))
	row, check := d.row("Send the invoice")
	doOnLoopOf(d.ctx, check.Toggle)
	waittest.For(t, d.todos.calls, "the check")
	if got, want := waittest.For(t, d.toasts, "the toast"), shelllocale.T("dropdown-calendar-todo-failed"); got != want {
		t.Errorf("it says %q, want %q", got, want)
	}
	waittest.Until(t, func() bool { return onLoopOf(d.ctx, func() bool { return !check.Checked() && !row.HasClass("done") }) }, "the todo to be open again")
	if len(d.todos.calls) != 0 {
		t.Error("putting it back asked again")
	}
}

func TestCheckingOffATodoCanBeUndone(t *testing.T) {
	for name, c := range map[string]struct {
		fails error
		done  bool
	}{
		"undone":   {nil, false},
		"too late": {calendarapi.ErrNoUndo, true},
	} {
		t.Run(name, func(t *testing.T) {
			d := openCalendarDay(t, nil)
			undone := make(chan calendarapi.Token, 1)
			d.todos.undone = func(token calendarapi.Token) error { undone <- token; return c.fails }
			row, check := d.row("Send the invoice")
			doOnLoopOf(d.ctx, check.Toggle)
			want := []string{shelllocale.T("undo-checked-off", i18n.Str("what", "Send the invoice"))}
			waittest.Until(t, func() bool { return slices.Equal(d.offers.Said(), want) }, "the undo to be offered")
			if err := d.offers.Undo(t); !errors.Is(err, c.fails) || waittest.For(t, undone, "the undo") != "done" {
				t.Fatalf("the undo ended with %v", err)
			}
			waittest.Until(t, func() bool {
				return onLoopOf(d.ctx, func() bool { return check.Checked() == c.done && row.HasClass("done") == c.done })
			}, "the row to follow the undo")
			if len(d.todos.calls) != 1 {
				t.Errorf("the todo was set %d times, want once", len(d.todos.calls))
			}
		})
	}
}

func TestATodoOpensInCalendar(t *testing.T) {
	d := openCalendarDay(t, nil)
	doOnLoopOf(d.ctx, func() { treetest.WithClass(d.agenda, calEventButtonClass)[2].(*widget.Button).OnClick() })
	if got := waittest.For(t, d.window.asked, "Calendar"); got != (calendarapi.Key{Entry: 2}) {
		t.Errorf("it shows %+v, want the todo that is late", got)
	}
}

func TestTheMonthMarksTheDaysThatHaveATodo(t *testing.T) {
	d := openCalendarDay(t, nil)
	doOnLoopOf(d.ctx, func() {
		for day, want := range map[int]bool{8: true, 9: false, 10: true, 11: true, 12: false} {
			if got := d.cal.DayMarked(widget.Date{Year: 2027, Month: time.March, Day: day}); got != want {
				t.Errorf("March %d is marked: %v, want %v", day, got, want)
			}
		}
	})
}

func TestTheFieldAddsATodoToTheDayOnShow(t *testing.T) {
	due := func(d, hour int) calendarapi.Moment {
		if hour == 0 {
			return dayOfMarch(d)
		}
		return calendarapi.At(time.Date(2027, time.March, d, hour, 0, 0, 0, time.Local))
	}
	for _, c := range []struct {
		text    string
		picked  int
		labels  int
		at      calendarapi.Place
		summary string
		due     calendarapi.Moment
		shows   int
	}{
		{"Buy flour", 12, 0, calendarapi.Place{}, "Buy flour", due(12, 0), 12},
		{"Buy flour", 9, 0, calendarapi.Place{}, "Buy flour", due(10, 0), 10},
		{"Call Ana tomorrow 9:00 !high #work", 10, 3, calendarapi.Place{List: "work", After: 5}, "Call Ana", due(11, 9), 11},
	} {
		t.Run(c.text, func(t *testing.T) {
			d := openCalendarDay(t, nil)
			doOnLoopOf(d.ctx, func() {
				d.cal.Select(widget.Date{Year: 2027, Month: time.March, Day: c.picked})
				d.add.field.SetText(c.text)
				if got := d.add.field.Labels.Len(); got != c.labels {
					t.Errorf("%d labels, want %d", got, c.labels)
				}
				d.add.field.OnActivate(c.text)
				if got := d.add.field.Text(); got != "" {
					t.Errorf("%q stays", got)
				}
			})
			got := waittest.For(t, d.todos.added, "the todo")
			if got.at != c.at || got.t.Summary != c.summary || !got.t.Due.In(time.Local).Equal(c.due.In(time.Local)) || got.t.Due.Kind != c.due.Kind {
				t.Errorf("added %+v, want %q at %+v on %+v", got, c.summary, c.at, c.due)
			}
			if got.r != calendarapi.RemindUsually || len(got.t.Alarms) != 0 {
				t.Errorf("it reminds %q %+v, want the usual reminders", got.r, got.t.Alarms)
			}
			waittest.Until(t, func() bool { return onLoopOf(d.ctx, func() int { return d.cal.Selection().Day }) == c.shows }, "its day to be on show")
		})
	}
}

func TestATodoThatCannotBeAddedIsInTheFieldAgain(t *testing.T) {
	d := openCalendarDay(t, errors.New("no such service"))
	doOnLoopOf(d.ctx, func() {
		d.add.field.OnActivate("")
		d.add.field.SetText("Buy flour")
		d.add.field.OnActivate("Buy flour")
	})
	if got, want := waittest.For(t, d.toasts, "the toast"), shelllocale.T("dropdown-calendar-add-failed"); got != want {
		t.Errorf("it says %q, want %q", got, want)
	}
	waittest.Until(t, func() bool { return onLoopOf(d.ctx, d.add.field.Text) == "Buy flour" }, "the words to be back")
	if got := waittest.For(t, d.todos.added, "the todo"); got.t.Summary != "Buy flour" || len(d.todos.added) != 0 {
		t.Errorf("added %+v", got)
	}
}

func clockAt(t *testing.T, now time.Time, change func(*config.Config)) (*clock, *fakeCalendarWindow, *[]string) {
	t.Helper()
	_, store := calendarOf(t, callAndReview()...)
	ctx := calendarContext(t, store)
	change(ctx.Config)
	window, opened := &fakeCalendarWindow{asked: make(chan calendarapi.Key, 1)}, &[]string{}
	ctx.Clock, ctx.CalendarWindow = fakeWallAt(now), window
	ctx.OpenTarget = func(target, _ string) error { *opened = append(*opened, target); return nil }
	m, err := newClock(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return m.(*clock), window, opened
}

func TestTheEventThatIsNearStandsBesideTheClock(t *testing.T) {
	usual := func(*config.Config) {}
	for name, c := range map[string]struct {
		now    time.Time
		change func(*config.Config)
		want   []string
	}{
		"near":              {march10, usual, []string{"09:00 Standup"}},
		"just begun":        {march10.Add(14 * time.Minute), usual, []string{"09:00 Standup"}},
		"far":               {march10.Add(-time.Hour), usual, nil},
		"never":             {march10, func(cfg *config.Config) { cfg.Clock.NextEventMinutes = 0 }, nil},
		"on a vertical bar": {march10, func(cfg *config.Config) { cfg.Bar.Location = config.LocationLeft }, nil},
	} {
		t.Run(name, func(t *testing.T) {
			m, _, _ := clockAt(t, c.now, c.change)
			var got []string
			if m.next.Visible() {
				got = treetest.Labels(m.next)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("beside the clock stands %q, want %q", got, c.want)
			}
		})
	}
}

func TestTheEventBesideTheClockJoinsItsCallOrOpensInCalendar(t *testing.T) {
	click := func(m *clock) {
		size := widget.SizeWithinAsChild(m.next, widget.Size{W: 400, H: 40})
		m.next.Arrange(render.Rect{W: size.W, H: size.H})
		clickCenter(&widget.Router{Root: m.next}, m.next.Children()[0].(widget.Boundser), evdev.BTNLeft)
	}
	m, window, opened := clockAt(t, march10, func(*config.Config) {})
	click(m)
	if !slices.Equal(*opened, []string{calendarCallLink}) || len(window.asked) != 0 {
		t.Errorf("the call opened %q", *opened)
	}
	m, window, opened = clockAt(t, march10.Add(5*time.Hour), func(*config.Config) {})
	click(m)
	if got := waittest.For(t, window.asked, "Calendar"); got != callAndReview()[1].Key || len(*opened) != 0 {
		t.Errorf("the review shows %+v and opened %q", got, *opened)
	}
}

// marchStore is an agenda that has read its todos.
func marchStore(t *testing.T) *agenda.Agenda {
	t.Helper()
	return storeWith(t, callAndReview(), marchTodos())
}

// storeWith has events and todos, all of them read.
func storeWith(t *testing.T, events []calendarapi.Occurrence, todos []calendarapi.Task) *agenda.Agenda {
	t.Helper()
	_, store := agendaOf(t, &calendarEvents{events: events, todos: todos, ticks: make(chan struct{})})
	changes, stop := store.Changes()
	defer stop()
	for len(store.Todos().Open) == 0 {
		waittest.For(t, changes, "the todos")
	}
	return store
}

// pictured is the shell on march10 with the look of appearance and its icons.
func pictured(t *testing.T, appearance config.Appearance) ModuleContext {
	t.Helper()
	if testbuild.Race {
		t.Skip("the race detector draws nothing")
	}
	treetest.BundledIcons(t)
	cfg := config.Defaults()
	cfg.Animations.Enabled = false
	cfg.Clock.Format = mustStrftimeFormat(t, "%H:%M")
	cfg.Styling.PaletteBaseTheme, cfg.Styling.Appearance, cfg.Styling.ReduceTransparency = "catppuccin-mocha", appearance, true
	ctx := styledContext(t, cfg)
	ctx.Calendar, ctx.Clock = marchStore(t), fakeWallAt(march10)
	return ctx
}

// drawnDropdown is a dropdown as large as what it has, once it lies still. set
// changes it first.
func drawnDropdown(t *testing.T, ctx ModuleContext, scale int, name config.Dropdown, build func(ModuleContext) widget.Widget, set func(view widget.Widget)) *frameDropdown {
	t.Helper()
	f := buildFrameDropdown(t, ctx, treetest.DrawRaster, scale, name, build)
	f.openUntil(t, func() {})
	doOnLoopOf(ctx, func() { set(f.view) })
	f.settle(t, 8)
	doOnLoopOf(ctx, func() {
		if panel, ok := f.content.(*panelBox); ok {
			panel.clamp(1000 + panelMonitorMargin)
		}
		size := widget.SizeWithinAsChild(f.host, widget.Size{W: 1920, H: 1000})
		f.d.Resize(size.W+2*widget.PopoverGap(), size.H+2*widget.PopoverGap())
	})
	f.settle(t, 8)
	return f
}

// kept saves what f shows for a person to look at.
func (f *frameDropdown) kept(t *testing.T, name string) {
	t.Helper()
	doOnLoopOf(f.ctx, func() { windowtest.Goldens{}.Keep(t, windowtest.Shown(t, f.d, f.host.Bounds()), name) })
}

func asItOpens(widget.Widget) {}

func TestTheCalendarDropdownLaysOut(t *testing.T) {
	for _, c := range []struct {
		name       string
		appearance config.Appearance
		day        int
		add        string
		groups     int
	}{
		{"dark", config.AppearanceDark, 10, "Call Ana tomorrow 9:00 !high #work", 2},
		{"light", config.AppearanceLight, 10, "Call Ana tomorrow 9:00 !high #work", 2},
		{"todos", config.AppearanceDark, 11, "", 1},
		{"nothing", config.AppearanceDark, 12, "", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := pictured(t, c.appearance)
			f := drawnDropdown(t, ctx, render.FractionalDenom, config.DropdownCalendar, calendarDropdown, func(view widget.Widget) {
				v := view.(*calendarView)
				v.cal.Select(widget.Date{Year: 2027, Month: time.March, Day: c.day})
				v.add.field.SetText(c.add)
			})
			v := f.view.(*calendarView)
			doOnLoopOf(ctx, func() {
				if got := len(v.agenda.Children()); got != c.groups {
					t.Errorf("the day has %d groups, want %d", got, c.groups)
				}
				card := f.content.(widget.Boundser).Bounds()
				for _, l := range []widget.Boundser{v.agenda, v.add} {
					if b := l.Bounds(); b.Empty() || b.Intersect(card) != b {
						t.Errorf("the day lies at %+v in %+v", b, card)
					}
				}
			})
			f.kept(t, "shell-calendar-"+c.name)
		})
	}
}

func TestTheNextEventStandsBesideTheClockInTheBar(t *testing.T) {
	const width = 640
	ctx := pictured(t, config.AppearanceDark)
	module, err := newClock(ctx)
	if err != nil {
		t.Fatal(err)
	}
	bar := buildRootOnHeadlessLoop(ctx, config.BarLayout{Monitor: "*"}, "DP-1")
	doOnLoopOf(ctx, func() {
		row := widget.NewBox(widget.Row, 0, 0)
		if err := mountModule(row, config.BarItem{Module: config.ModuleClock}, module, ctx); err != nil {
			t.Error(err)
		}
		bar.Center().Append(row, false)
		thick := barThickness(bar, widget.Size{W: width, H: 400})
		d := treetest.NewFrames(treetest.DrawRaster)
		d.Start(t, bar, width, thick, 2*render.FractionalDenom, render.Color(0))
		for range 8 {
			d.Frame(t)
		}
		c := module.(*clock)
		clock, event := c.btn.Bounds(), c.next.Bounds()
		if event.Empty() || event.X < clock.X+clock.W || event.X+event.W > width {
			t.Errorf("the event lies at %+v beside the clock at %+v", event, clock)
		}
		windowtest.Goldens{}.Keep(t, windowtest.Shown(t, d, bar.Bounds()), "shell-bar")
	})
}
