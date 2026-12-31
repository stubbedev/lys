package client

import (
	"bytes"
	"errors"
	"image"
	"reflect"
	"slices"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

var windowBounds = render.Rect{W: windowWidth, H: windowHeight}

func TestWhatOthersAskForWaitsForTheCalendars(t *testing.T) {
	hs := newHarness(t, aWeek(t))
	hs.do(func() { hs.c.ShowDay(onDay(29)) })
	if hs.c.day == october(29) {
		t.Error("it moved before there is anything to show")
	}
	hs.startUnused()
	if hs.c.day != october(29) {
		t.Errorf("it is at %v", hs.c.day)
	}
}

func TestOthersOpenAnEventATodoAndANewEvent(t *testing.T) {
	f := busy(aWeek(t))
	hs := newHarness(t, f).startUnused()
	d := f.events[0]
	hs.do(func() { hs.c.ShowEvent(d) })
	if e := inSheet[*editor](t, hs); e.title.Text() != d.Event.Summary || hs.c.day != hs.c.dayOf(d.Event.Start) {
		t.Errorf("%q is open on %v", e.title.Text(), hs.c.day)
	}
	hs.do(func() { hs.c.ShowTodo(f.todos[0]) })
	if hs.c.views.kind != todosView {
		t.Error("the todos are not on show")
	}
	hs.do(func() {
		hs.c.Begin(calendarapi.Draft{Words: "Lunch", Start: at(28, 12, 0), People: []calendarapi.Person{{Address: bea}}})
	})
	e := inSheet[*editor](t, hs)
	hs.run(func() {
		got := e.event
		if got.Summary != "Lunch" || got.Start.Seconds != at(28, 12, 0).Seconds || got.End.Seconds != at(28, 13, 0).Seconds || len(got.Guests) != 1 {
			t.Errorf("it begins %+v", got)
		}
	})
}

func TestLinksOpenAnEventAndATodo(t *testing.T) {
	f := busy(aWeek(t))
	f.events[0].UID, f.todos[0].UID = "dinner@example.org", "tickets/1"
	hs := newHarness(t, f)
	hs.do(func() { hs.c.Open([]string{link.Address{Kind: link.Event, ID: f.events[0].UID}.String()}) })
	hs.startUnused()
	if e := inSheet[*editor](t, hs); e.title.Text() != f.events[0].Event.Summary {
		t.Errorf("%q is open", e.title.Text())
	}
	hs.do(func() { hs.c.Open([]string{link.Address{Kind: link.Todo, ID: f.todos[0].UID}.String()}) })
	todo := hs.onPage(t, hs.c.views.todos)
	if hs.c.views.kind != todosView || todo.todo.Summary != f.todos[0].Todo.Summary {
		t.Errorf("%q is open", todo.todo.Summary)
	}
}

func TestALinkOpensADay(t *testing.T) {
	hs := newHarness(t, busy(aWeek(t))).startUnused()
	day := now.AddDate(0, 0, 40)
	hs.do(func() { hs.c.Open([]string{link.DayOf(day).String()}) })
	if got := hs.c.day; got != widget.DateOf(day) {
		t.Errorf("it shows %v", got)
	}
	if IsAddress("lys:day/someday") {
		t.Error("a link to no day is taken")
	}
}

func TestALinkToWhatIsGoneSaysSo(t *testing.T) {
	f := busy(aWeek(t))
	f.events[0].UID = "dinner"
	hs := newHarness(t, f).startUnused()
	for address, want := range map[string]string{
		"lys:event/gone":  "calendar-event-gone",
		"lys:todo/gone":   "calendar-todo-gone",
		"lys:todo/dinner": "calendar-todo-gone",
	} {
		hs.do(func() { hs.c.Open([]string{address}) })
		if said := hs.said(); said.text != locale.T().Get(want) || said.do != nil {
			t.Errorf("%s says %q", address, said.text)
		}
	}
	f.refuse("ByUID", errDown)
	hs.do(func() { hs.c.Open([]string{"lys:event/dinner"}) })
	f.refuse("ByUID", nil)
	hs.do(hs.said().do)
	if e := inSheet[*editor](t, hs); e.title.Text() != f.events[0].Event.Summary {
		t.Errorf("tried again %q is open", e.title.Text())
	}
}

func TestOthersBeginAnEventAndATodoAboutAMessage(t *testing.T) {
	hs := newHarness(t, aWeek(t)).startUnused()
	const said = "Lunch friday 12:30?"
	hs.do(func() { hs.c.Begin(calendarapi.Draft{Title: said, Link: aboutDinner}) })
	e := inSheet[*editor](t, hs)
	hs.run(func() {
		if got := e.event; got.Summary != said || got.URL != aboutDinner || got.Start.Seconds == at(23, 12, 30).Seconds {
			t.Errorf("the event begins %+v", got)
		}
	})
	hs.do(e.leave)
	hs.do(func() { hs.c.BeginTodo(calendarapi.TodoDraft{Title: said, Link: aboutDinner}) })
	todo := inSheet[*todoEditor](t, hs)
	hs.run(func() {
		if got := todo.todo; got.Summary != said || got.URL != aboutDinner || !got.Due.IsZero() {
			t.Errorf("the todo begins %+v", got)
		}
	})
}

// What was being written in the sheet is kept as another thing opens there.
func TestWhatOthersOpenKeepsWhatWasWritten(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).startUnused()
	hs.do(func() { hs.c.Begin(calendarapi.Draft{Title: "Lunch"}) })
	hs.do(func() { hs.c.ShowEvent(f.events[0]) })
	if got := inSheet[*editor](t, hs).title.Text(); got != f.events[0].Event.Summary {
		t.Errorf("%q is open", got)
	}
	if got := f.called("AddEvent"); len(got) != 1 {
		t.Errorf("it added %q", got)
	}
}

func (hs *harness) finder(t *testing.T) *finder {
	t.Helper()
	f, ok := hs.popover(t).Content.(*finder)
	if !ok {
		t.Fatalf("%T is open", hs.popover(t).Content)
	}
	return f
}

func TestEventsAndTodosAreFoundByTheirWords(t *testing.T) {
	f := busy(aWeek(t))
	hs := newHarness(t, f).start()
	hs.key(nil, 'f', app.ModCtrl)
	v := hs.finder(t)
	hs.do(func() { v.input.SetText("re") })
	hs.run(func() {
		if len(v.found.Events) == 0 || len(v.found.Todos) == 0 || v.list.Len() != len(v.found.Events)+len(v.found.Todos) || v.list.Selected() != 0 {
			t.Fatalf("found %+v and lists %d", v.found, v.list.Len())
		}
		if v.InterceptKey(v.input, widget.KeyLeft, 0) || !v.InterceptKey(v.input, widget.KeyDown, 0) || v.list.Selected() != 1 {
			t.Error("the arrows do not go through what was found")
		}
		v.InterceptKey(v.input, widget.KeyUp, 0)
	})
	want := v.found.Events[0]
	hs.do(func() { v.InterceptKey(v.input, widget.KeyEnter, 0) })
	if e := hs.editing(t); e.was.Key != want.Key || hs.c.day != hs.c.dayOf(want.Start) {
		t.Errorf("%v is open on %v", e.was.Key, hs.c.day)
	}
}

func TestWhatIsFoundAgainStaysAsItIs(t *testing.T) {
	hs := newHarness(t, busy(aWeek(t))).start()
	hs.do(hs.c.find)
	v := hs.finder(t)
	hs.do(func() { v.input.SetText("re") })
	hs.run(func() { v.InterceptKey(v.input, widget.KeyDown, 0) })
	at, rows, was := v.list.Selected(), v.list.Rows(), widget.DamageGeneration()
	hs.run(func() { v.show(v.found) })
	if widget.DamageGeneration() != was || v.list.Selected() != at {
		t.Errorf("the same answer again costs something, with row %d chosen after it, want %d", v.list.Selected(), at)
	}
	hs.do(func() { v.input.SetText("RE") })
	if len(rows) == 0 || !slices.Equal(v.list.Rows(), rows) {
		t.Errorf("what is found still has other rows, of %d", len(rows))
	}
	hs.do(func() { v.input.SetText("demo") })
	if slices.Equal(v.list.Rows(), rows) || v.list.Selected() != 0 {
		t.Errorf("of another search row %d of %d is chosen", v.list.Selected(), v.list.Len())
	}
}

func TestASearchThatFindsNothingOrFailsSaysSo(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	hs.do(hs.c.find)
	v := hs.finder(t)
	hs.do(func() { v.input.SetText("zebra") })
	if !v.none.Visible() || v.InterceptKey(v.input, widget.KeyEnter, 0) {
		t.Error("nothing found is not said")
	}
	hs.do(func() { v.input.SetText("") })
	if v.none.Visible() {
		t.Error("nothing was looked for, and it is said there is none")
	}
	f.refuse("Find", errDown)
	hs.do(func() { v.input.SetText("demo") })
	f.refuse("Find", nil)
	hs.do(hs.said().do)
	if v.list.Len() == 0 {
		t.Error("tried again it finds nothing")
	}
}

func TestAMistypedSearchSaysWhatItLookedFor(t *testing.T) {
	f := aWeek(t)
	f.meant = map[string]string{"dmeo": "demo"}
	hs := newHarness(t, f).start()
	hs.do(hs.c.find)
	v := hs.finder(t)
	hs.do(func() { v.input.SetText("dmeo") })
	if line := treetest.Labels(v.instead); v.list.Len() == 0 || !v.instead.Visible() || !slices.Equal(line, []string{shelllocale.InsteadOf("demo")}) {
		t.Errorf("it lists %d and says %q", v.list.Len(), line)
	}
	for _, typed := range []string{"demo", ""} {
		hs.do(func() { v.input.SetText("dmeo") })
		hs.do(func() { v.input.SetText(typed) })
		if v.instead.Visible() {
			t.Errorf("for %q it says %q", typed, treetest.Labels(v.instead))
		}
	}
}

func TestTheYearMarksItsDaysAndOpensThem(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	hs.key(nil, '5', 0)
	y, ok := hs.c.views.shown.(*year)
	if !ok {
		t.Fatalf("%T is on show", hs.c.views.shown)
	}
	hs.run(func() {
		if got := y.title(); got != "2026" {
			t.Errorf("titled %q", got)
		}
		if y.told(october(21)) == "" || y.told(widget.Date{Year: 2026, Month: 2, Day: 3}) != "" {
			t.Errorf("the 21st has %q", y.told(october(21)))
		}
	})
	hs.run(func() {
		if !y.months[9].DayMarked(october(21)) || y.months[1].DayMarked(widget.Date{Year: 2026, Month: 2, Day: 3}) {
			t.Error("the marks are not the days that have something")
		}
		was := widget.DamageGeneration()
		y.refresh()
		if widget.DamageGeneration() != was {
			t.Error("the same events again repaint the year")
		}
	})
	hs.do(func() { y.months[9].OnSelect(october(30)) })
	if hs.c.day != october(30) || hs.c.views.shown != view(y) {
		t.Errorf("a day selected has the window at %v", hs.c.day)
	}
	hs.key(y.focus(), xkb.KeyReturn, 0)
	if _, still := hs.c.views.shown.(*year); still || hs.c.day != october(30) {
		t.Errorf("Enter shows %T at %v", hs.c.views.shown, hs.c.day)
	}
	hs.do(func() { hs.c.views.open(yearView) })
	hs.key(nil, xkb.KeyPageDown, app.ModCtrl)
	if hs.c.day.Year != 2027 {
		t.Errorf("a page on is %v", hs.c.day)
	}
}

func TestThePrintedPageIsTheViewsOnWhitePaper(t *testing.T) {
	treetest.BundledIcons(t)
	for _, tc := range []struct {
		name        string
		view        viewKind
		title       string
		orientation app.PageOrientation
	}{
		{"day", dayView, "Wednesday, October 21, 2026", app.Portrait},
		{"week", weekView, "", app.Landscape},
		{"month", monthView, "October 2026", app.Landscape},
		{"todos", todosView, "October 2026", app.Landscape},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hs := newHarnessWith(t, aWeek(t), setup{style: looks[0].style}).start()
			hs.do(func() { hs.c.goTo(october(21)); hs.c.views.open(tc.view) })
			hs.key(nil, 'p', app.ModCtrl)
			if len(hs.printed) != 1 {
				t.Fatalf("printed %d times", len(hs.printed))
			}
			job := hs.printed[0]
			if job.Setup.Orientation != tc.orientation || job.Setup.Paper != app.PaperA4 || tc.title != "" && job.Title != tc.title {
				t.Errorf("printed %q as %+v", job.Title, job.Setup)
			}
			before := widget.Current()
			w, h := 1123, 794
			if tc.orientation == app.Portrait {
				w, h = h, w
			}
			data := bytes.Repeat([]byte{0xff}, render.Stride(w)*h)
			hs.run(func() {
				job.Paint(render.New(data, render.Stride(w), w, h), 0, app.PageLayout{Setup: job.Setup, Size: widget.Size{W: w, H: h}, Printable: render.Rect{X: 45, Y: 45, W: w - 90, H: h - 90}})
			})
			if widget.Current() != before {
				t.Error("the window keeps the theme of paper")
			}
			img := image.NewNRGBA(image.Rect(0, 0, w, h))
			for i := range w * h {
				from := data[i/w*render.Stride(w)+i%w*4:]
				copy(img.Pix[i*4:], []byte{from[2], from[1], from[0], from[3]})
			}
			saveShot(t, img, "page-"+tc.name)
		})
	}
}

func TestPrintingThatFailsSaysSoAndACancelledOneDoesNot(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	hs.unprinted = app.ErrPortalDenied
	hs.do(hs.c.print)
	if len(hs.offers) != 0 {
		t.Errorf("cancelled it says %q", hs.said().text)
	}
	hs.unprinted = errors.New("out of paper")
	hs.do(hs.c.print)
	if hs.said().do == nil {
		t.Error("a failure says nothing")
	}
}

func TestSettingsAndAccountsOpenTheirPages(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	hs.key(nil, ',', app.ModCtrl)
	hs.do(func() { accountsAction.Run(hs.c, nil) })
	if want := []settingspage.Setting{{Path: settingspage.CalendarsPath}, {Path: settingspage.AccountsPath}}; !reflect.DeepEqual(hs.settings, want) {
		t.Errorf("it opened %+v, want %+v", hs.settings, want)
	}
}

func TestEveryActionOfTheMenuHasItsKeyInTheSheet(t *testing.T) {
	var listed []string
	for _, s := range keySections {
		for _, a := range s.Actions {
			listed = append(listed, a.Name)
		}
	}
	for _, g := range moreGroups {
		for _, a := range g {
			if !slices.Contains(listed, a.Name) {
				t.Errorf("%s is only in the menu", a.Name)
			}
		}
	}
}
