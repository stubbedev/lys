package client

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/calendar/internal/reminding"
	"github.com/stubbedev/lys/calendar/wording"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// find is the event called title on the day.
func (hs *harness) find(t *testing.T, day widget.Date, title string) widget.Event {
	t.Helper()
	var found []widget.Event
	hs.run(func() {
		for _, e := range hs.c.book.Events(day, day) {
			if e.Title == title {
				found = append(found, e)
			}
		}
	})
	hs.settle()
	if len(found) != 1 {
		t.Fatalf("%d events called %q on %v", len(found), title, day)
	}
	return found[0]
}

func (hs *harness) popover(t *testing.T) *app.PopoverConfig {
	t.Helper()
	var p *app.PopoverConfig
	hs.run(func() {
		if len(hs.popovers) > 0 {
			p = hs.popovers[len(hs.popovers)-1]
		}
	})
	if p == nil {
		t.Fatal("nothing opened")
	}
	return p
}

// editing is the editor in the popover on show.
func (hs *harness) editing(t *testing.T) *editor {
	t.Helper()
	return treetest.First[*editor](t, hs.popover(t).Content)
}

// inSheet is the form E in the sheet, which has to be open.
func inSheet[E widget.Widget](t *testing.T, hs *harness) E {
	t.Helper()
	hs.run(func() {
		if !hs.c.sheet.Open() {
			t.Fatal("no sheet is open")
		}
	})
	return treetest.First[E](t, hs.c.sheetBody)
}

func (hs *harness) edit(t *testing.T, day widget.Date, title string) *editor {
	t.Helper()
	id := hs.find(t, day, title).ID
	hs.do(func() { hs.c.open(id) })
	return hs.editing(t)
}

func (hs *harness) press(t *testing.T, root widget.Widget, label string) {
	t.Helper()
	hs.do(treetest.Button(t, root, label).OnClick)
}

func (hs *harness) enter(e *editor, w widget.Widget) {
	hs.do(func() { e.InterceptKey(w, widget.KeyEnter, 0) })
}

// escape presses Escape in the popover on show.
func (hs *harness) escape(t *testing.T) {
	t.Helper()
	in := hs.popover(t).Content.(widget.KeyInterceptor)
	hs.do(func() {
		if !in.InterceptKey(nil, widget.KeyDismiss, 0) {
			t.Error("Escape does nothing")
		}
	})
}

// elsewhere closes the popover on show as a click beside it does.
func (hs *harness) elsewhere(t *testing.T) { hs.do(hs.popover(t).OnClosed) }

// fieldNamed is the field called name.
func fieldNamed(t *testing.T, root widget.Widget, name string) *widget.Entry {
	t.Helper()
	for _, e := range treetest.All[*widget.Entry](root) {
		if widget.Describe(e).Name == name {
			return e
		}
	}
	t.Fatalf("no field %q", name)
	return nil
}

func hoursOf(day, from, to int) widget.EventTimes {
	return widget.EventTimes{Start: time.Date(2026, time.October, day, from, 0, 0, 0, zone), End: time.Date(2026, time.October, day, to, 0, 0, 0, zone)}
}

func TestANewEventReadsItsWordsAsTheyAreTyped(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	hs.key(nil, 'n', app.ModCtrl)
	e := hs.editing(t)
	if hs.popover(t).Focus != widget.Widget(e.title) {
		t.Error("the title does not have the keyboard")
	}
	hs.run(func() {
		if e.reading.Visible() {
			t.Errorf("before a word it reads %q", e.reading.Text())
		}
		e.title.SetText("Lunch with Bea friday 12:30 at Noma")
		if got, want := e.reading.Text(), "Lunch with Bea · Fri, Oct 23, 12:30 – 13:30 · Noma"; !e.reading.Visible() || got != want {
			t.Errorf("reads %q, want %q", got, want)
		}
		if e.place.Text() != "Noma" || e.when.starts.Text() != "12:30" {
			t.Errorf("the fields say %q at %q", e.place.Text(), e.when.starts.Text())
		}
	})
	hs.enter(e, e.title)
	got := hs.find(t, october(23), "Lunch with Bea")
	if got.When != widget.EventWhen(widget.EventTimes{Start: got.When.(widget.EventTimes).Start, End: got.When.(widget.EventTimes).Start.Add(time.Hour)}) || got.Detail != "Noma" {
		t.Errorf("added %+v", got)
	}
	if calls := f.called("AddEvent"); !slices.Equal(calls, []string{"AddEvent work Lunch with Bea nobody"}) {
		t.Errorf("asked %q", calls)
	}
	if hs.said().text != "Event added" {
		t.Errorf("says %q", hs.said().text)
	}
	hs.key(nil, 'z', app.ModCtrl)
	if got := hs.titles(october(23), october(23)); slices.Contains(got, "Lunch with Bea") {
		t.Error("undoing leaves it")
	}
}

// drafted is a view that remembers what was drawn in it last.
type drafted struct {
	view
	last widget.EventDraft
}

func (d *drafted) draft(e widget.EventDraft) (render.Rect, bool) {
	d.last = e
	return d.view.draft(e)
}

func TestWhatIsDrawnInTheViewsFollowsWhatIsWritten(t *testing.T) {
	for name, whole := range map[string]bool{"in the popover": false, "in the sheet": true} {
		t.Run(name, func(t *testing.T) {
			hs := newHarness(t, aWeek(t)).start()
			seen := &drafted{view: hs.c.views.shown}
			hs.run(func() { hs.c.views.shown = seen })
			expect := func(what, title string, when widget.EventWhen) {
				t.Helper()
				if want := (widget.EventDraft{Title: title, When: when}); seen.last != want {
					t.Errorf("%s: it draws %+v, want %+v", what, seen.last, want)
				}
			}
			var e *editor
			if whole {
				hs.do(func() { hs.c.begin(seed{when: hoursOf(22, 9, 10), title: "The long walk"}) })
				e = inSheet[*editor](t, hs)
				hs.run(func() { expect("opened", "The long walk", hoursOf(22, 9, 10)) })
			} else {
				hs.do(func() { hs.c.compose(hoursOf(22, 9, 10)) })
				e = hs.editing(t)
				hs.run(func() { expect("opened", "", hoursOf(22, 9, 10)) })
			}
			hs.run(func() {
				e.title.SetText("Coffee 15:00")
				expect("titled", "Coffee", hoursOf(22, 15, 16))
				e.title.SetText("Coffee")
				expect("retitled", "Coffee", hoursOf(22, 9, 10))
				e.when.starts.SetText("11:00")
				expect("timed", "Coffee", hoursOf(22, 11, 12))
			})
			hs.do(func() {
				e.leave()
				if whole {
					hs.c.sheet.OnClosed()
				}
			})
			hs.run(func() { expect("left", "", nil) })
		})
	}
}

func TestATimeSetByHandStaysWhateverTheWordsSay(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	hs.do(func() { hs.c.compose(hoursOf(22, 9, 10)) })
	e := hs.editing(t)
	hs.run(func() {
		e.when.starts.SetText("11:15")
		e.title.SetText("Coffee tomorrow 15:00")
		first, _ := wording.DaysOf(e.when.when)
		if first != october(22) || e.when.starts.Text() != "11:15" || e.when.ends.Text() != "12:15" {
			t.Errorf("it is on %v from %q to %q", first, e.when.starts.Text(), e.when.ends.Text())
		}
	})
}

func TestATimeInWordsIsOfTheDayTheEventWasBegunOn(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	hs.do(func() { hs.c.compose(hoursOf(24, 17, 18)) })
	e := hs.editing(t)
	hs.run(func() {
		e.title.SetText("Coffee 9:00")
		if got := e.when.when; got != widget.EventWhen(hoursOf(24, 9, 10)) {
			t.Errorf("it is at %v", got)
		}
	})
}

func TestAnEventBegunAndLeftIsNone(t *testing.T) {
	for _, tc := range []struct {
		name  string
		leave func(hs *harness, e *editor)
		added int
	}{
		{"Escape", func(hs *harness, e *editor) {
			hs.run(func() { e.title.SetText("Coffee") })
			hs.escape(t)
		}, 0},
		{"Enter without a title", func(hs *harness, e *editor) { hs.enter(e, e.title) }, 0},
		{"a click elsewhere without a title", func(hs *harness, _ *editor) { hs.do(hs.popovers[len(hs.popovers)-1].OnClosed) }, 0},
		{"a click elsewhere with one", func(hs *harness, e *editor) {
			hs.do(func() { e.title.SetText("Coffee"); hs.popovers[len(hs.popovers)-1].OnClosed() })
		}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := aWeek(t)
			hs := newHarness(t, f).start()
			hs.key(nil, 'n', app.ModCtrl)
			tc.leave(hs, hs.editing(t))
			if got := len(f.called("AddEvent")); got != tc.added {
				t.Errorf("added %d events, want %d", got, tc.added)
			}
		})
	}
}

func TestAnEventIsEditedInPlace(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	e := hs.edit(t, october(21), "Write the report")
	hs.run(func() {
		e.title.SetText("Write the plan friday")
		e.place.SetText("Library")
		e.when.starts.SetText("13:30")
		e.when.ends.SetText("14.45")
		e.note.SetText("Two pages")
		e.reminder.SetSelected(2)
	})
	hs.enter(e, e.place)
	got := hs.find(t, october(21), "Write the plan friday")
	if w := got.When.(widget.EventTimes); w.Start.Hour() != 13 || w.End.Sub(w.Start) != 75*time.Minute || got.Detail != "Library" {
		t.Errorf("it is %+v", got)
	}
	e = hs.edit(t, october(21), "Write the plan friday")
	if e.event.Description != "Two pages" || !slices.Equal(e.event.Alarms, []calendarapi.Alarm{reminding.Before(5 * time.Minute)}) {
		t.Errorf("it says %q and reminds %v", e.event.Description, e.event.Alarms)
	}
	hs.enter(e, e.title)
	if got := len(f.called("ChangeEvent")); got != 1 {
		t.Errorf("%d changes, want one: what did not change is not sent", got)
	}
}

func TestATimeThatDoesNotReadIsMarkedAndNotTaken(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	e := hs.edit(t, october(21), "Write the report")
	hs.run(func() {
		before := e.when.when
		e.when.starts.SetText("25:00")
		if !e.when.starts.HasClass("error") || e.when.when != before {
			t.Errorf("25:00 is taken: %v", e.when.when)
		}
		e.when.starts.SetText("15:00")
		if e.when.starts.HasClass("error") {
			t.Error("15:00 is still marked")
		}
	})
}

func TestWholeDaysAndBack(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	e := hs.edit(t, october(21), "Write the report")
	hs.run(func() {
		e.when.allDay.SetOn(true)
		if e.event.Start != onDay(21) || e.event.End != onDay(22) || e.when.starts.Visible() {
			t.Errorf("all day it is from %+v to %+v", e.event.Start, e.event.End)
		}
		e.when.allDay.SetOn(false)
		if e.event.Start != at(21, 14, 0) || e.event.End != at(21, 16, 30) {
			t.Errorf("back it is from %+v to %+v", e.event.Start, e.event.End)
		}
	})
}

func TestAChangeOfASeriesAsksOnceWhichTimes(t *testing.T) {
	for _, tc := range []struct {
		answer string
		scope  calendarapi.Scope
		moved  []int
	}{
		{"Only This One", calendarapi.This, []int{21}},
		{"This and Later Ones", calendarapi.Later, []int{21, 22, 23}},
		{"All of Them", calendarapi.All, []int{19, 20, 21, 22, 23}},
	} {
		t.Run(tc.answer, func(t *testing.T) {
			f := aWeek(t)
			hs := newHarness(t, f).start()
			id := hs.find(t, october(21), "Standup").ID
			when := widget.EventTimes{Start: now.Add(time.Hour), End: now.Add(75 * time.Minute)}
			hs.do(func() { hs.c.reschedule(id, when) })
			p := hs.popover(t)
			if first := treetest.First[*widget.Button](t, p.Content); p.Focus != widget.Widget(first) {
				t.Error("the usual answer does not have the keyboard")
			}
			hs.press(t, p.Content, tc.answer)
			if len(hs.popovers) != 1 {
				t.Errorf("asked %d times", len(hs.popovers))
			}
			var moved []int
			for day := 19; day <= 23; day++ {
				if hs.find(t, october(day), "Standup").When.(widget.EventTimes).Start.Hour() == 11 {
					moved = append(moved, day)
				}
			}
			if !slices.Equal(moved, tc.moved) || !slices.Equal(f.called("ChangeEvent"), []string{"ChangeEvent " + string(tc.scope) + " nobody Standup"}) {
				t.Errorf("moved those of %v with %q", moved, f.called("ChangeEvent"))
			}
			hs.key(nil, 'z', app.ModCtrl)
			if hs.find(t, october(21), "Standup").When.(widget.EventTimes).Start.Hour() != 9 {
				t.Error("undoing leaves it moved")
			}
		})
	}
}

func TestAnUnansweredQuestionLeavesTheEventAsItWas(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	id := hs.find(t, october(21), "Standup").ID
	hs.do(func() {
		hs.c.reschedule(id, widget.EventTimes{Start: now.Add(time.Hour), End: now.Add(2 * time.Hour)})
	})
	hs.do(hs.popover(t).OnClosed)
	if got := hs.find(t, october(21), "Standup").When.(widget.EventTimes); got.Start.Hour() != 9 || len(f.called("ChangeEvent")) != 0 {
		t.Errorf("it is at %v after %q", got.Start, f.called("ChangeEvent"))
	}
}

func TestAnEditThatIsNotAgreedToIsOfferedAgain(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	e := hs.edit(t, october(21), "Standup")
	hs.run(func() { e.title.SetText("Sit down") })
	hs.enter(e, e.title)
	hs.do(hs.popover(t).OnClosed)
	o := hs.said()
	if o.text != "Event not changed" || o.label != "Edit" {
		t.Fatalf("says %+v", o)
	}
	hs.do(o.do)
	if got := hs.editing(t).title.Text(); got != "Sit down" {
		t.Errorf("the editor has %q", got)
	}
}

func TestTheGuestsAreToldUnlessTheUserSaysNot(t *testing.T) {
	for _, tell := range []calendarapi.Tell{calendarapi.TellGuests, calendarapi.TellNobody} {
		f := aWeek(t)
		f.event(workCalendar, "Review", at(21, 17, 0), at(21, 18, 0), func(d *calendarapi.Details) {
			d.Event.Guests = []calendarapi.Guest{{Person: calendarapi.Person{Name: "Bea", Address: "bea@example.org"}}}
		})
		hs := newHarness(t, f).start()
		id := hs.find(t, october(21), "Review").ID
		hs.do(func() { hs.c.removeByID(id) })
		p := hs.popover(t)
		if tell == calendarapi.TellNobody {
			hs.do(treetest.First[*widget.CheckButton](t, p.Content).Toggle)
		}
		hs.press(t, p.Content, "Delete")
		if want := []string{"DeleteEvent all " + string(tell)}; !slices.Equal(f.called("DeleteEvent"), want) {
			t.Errorf("asked %q, want %q", f.called("DeleteEvent"), want)
		}
	}
}

// Where the server tells the others whatever is asked, there is nothing to
// choose, and the question says so.
func TestWhomTheServerTellsIsSaidAndNotAsked(t *testing.T) {
	bea := calendarapi.Person{Name: "Bea", Address: "bea@example.org"}
	mine := func(d *calendarapi.Details) {
		d.Told, d.Event.Guests = true, []calendarapi.Guest{{Person: bea}}
	}
	hers := func(d *calendarapi.Details) {
		mine(d)
		d.Mine, d.Organizer = false, bea
	}
	alone := func(d *calendarapi.Details) { d.Told = true }
	const guests, organizer = "The calendar’s server tells the guests by itself.", "The calendar’s server tells the organizer that you are not coming."
	remove := func(hs *harness, d calendarapi.Details) { hs.c.remove(d) }
	move := func(hs *harness, d calendarapi.Details) {
		to := newDraft(d)
		to.calendar = localCalendar
		hs.c.change(to, func() {})
	}
	rename := func(hs *harness, d calendarapi.Details) {
		to := newDraft(d)
		to.event.Summary = "Retro"
		hs.c.change(to, func() {})
	}
	for name, tt := range map[string]struct {
		event func(*calendarapi.Details)
		do    func(*harness, calendarapi.Details)
		// said is what the question says, "" for none, and call what is
		// asked of the service once it is agreed to.
		said, verb, call string
	}{
		"deleting with guests":     {mine, remove, guests, "Delete", "DeleteEvent all guests"},
		"changing with guests":     {mine, rename, guests, "Save", "ChangeEvent all guests"},
		"moving with guests":       {mine, move, guests, "Save", "MoveEntry"},
		"deleting an invitation":   {hers, remove, organizer, "Delete", "DeleteEvent all guests"},
		"moving an invitation":     {hers, move, organizer, "Save", "MoveEntry"},
		"changing an invitation":   {hers, rename, "", "", "ChangeEvent all nobody"},
		"deleting without guests":  {alone, remove, "", "", "DeleteEvent all nobody"},
		"moving one of no guests":  {alone, move, "", "", "MoveEntry"},
		"changing one of no guest": {alone, rename, "", "", "ChangeEvent all nobody"},
	} {
		t.Run(name, func(t *testing.T) {
			f := aWeek(t)
			f.event(workCalendar, "Review", at(21, 17, 0), at(21, 18, 0), tt.event)
			hs := newHarness(t, f).start()
			d := f.events[len(f.events)-1]
			hs.do(func() { tt.do(hs, d) })
			if tt.said != "" {
				card := hs.popover(t).Content
				if n := len(treetest.All[*widget.CheckButton](card)); n != 0 {
					t.Errorf("it asks with %d boxes", n)
				}
				if !slices.ContainsFunc(treetest.All[*widget.Label](card), func(l *widget.Label) bool { return l.Text() == tt.said }) {
					t.Errorf("it does not say %q", tt.said)
				}
				hs.press(t, card, tt.verb)
			}
			method, _, _ := strings.Cut(tt.call, " ")
			if got := f.called(method); len(got) != 1 || !strings.HasPrefix(got[0], tt.call) {
				t.Errorf("asked %q, want %q", got, tt.call)
			}
		})
	}
}

func TestAnEventIsDeletedAndBroughtBack(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	hs.edit(t, october(21), "Lunch with Ana")
	hs.press(t, hs.popover(t).Content, "Delete")
	if got := hs.titles(october(21), october(21)); slices.Contains(got, "Lunch with Ana") {
		t.Fatal("it is still there")
	}
	hs.do(hs.said().do)
	hs.find(t, october(21), "Lunch with Ana")
}

func TestAChangeThatFailsIsTakenBackAndOfferedAgain(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	f.refuse("ChangeEvent", errDown)
	id := hs.find(t, october(21), "Lunch with Ana").ID
	hs.do(func() { hs.c.reschedule(id, hoursOf(22, 12, 13)) })
	if got := hs.titles(october(21), october(21)); !slices.Contains(got, "Lunch with Ana") {
		t.Error("it stays where it could not go")
	}
	f.refuse("ChangeEvent", nil)
	hs.do(hs.said().do)
	hs.find(t, october(22), "Lunch with Ana")
}

func TestAnEventMovesToAnotherCalendar(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	e := hs.edit(t, october(21), "Lunch with Ana")
	hs.run(func() {
		for _, d := range treetest.All[*widget.Dropdown](e) {
			if at := slices.Index(d.Items(), "Family"); at >= 0 {
				d.SetSelected(at)
			}
			if slices.Contains(d.Items(), "Holidays") {
				t.Error("a calendar that cannot be changed is offered")
			}
		}
	})
	hs.enter(e, e.title)
	if got := f.called("MoveEntry"); !slices.Equal(got, []string{"MoveEntry family"}) || len(f.called("ChangeEvent")) != 0 {
		t.Errorf("asked %q", got)
	}
}

func TestACopyIsAnEventOfItsOwn(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	id := hs.find(t, october(21), "Standup").ID
	hs.do(func() { hs.c.copyTo(id, hoursOf(24, 12, 13)) })
	hs.find(t, october(24), "Standup")
	hs.find(t, october(21), "Standup")
	if len(hs.popovers) != 0 {
		t.Error("a copy asks which times")
	}
}

func TestAnEventOfAReadOnlyCalendarOnlyShows(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	e := hs.edit(t, october(21), "Autumn holidays")
	if !e.title.ReadOnly() || !e.place.ReadOnly() || widget.IsEnabled(e.repeat.usual) {
		t.Error("its fields can be changed")
	}
	hs.enter(e, e.title)
	hs.do(func() { hs.c.removeByID(occurrenceID(e.was.Key)) })
	if len(f.called("ChangeEvent"))+len(f.called("DeleteEvent")) != 0 {
		t.Error("it was changed")
	}
}

func TestACallIsJoinedFromItsEvent(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	e := hs.edit(t, october(21), "Demo")
	hs.press(t, e, "Join")
	if !slices.Equal(hs.opened, []string{"https://meet.example.org/demo"}) {
		t.Errorf("opened %q", hs.opened)
	}
}

func TestMoreHasWhatWasWrittenAndTheRest(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	e := hs.edit(t, october(21), "Lunch with Ana")
	hs.run(func() { e.title.SetText("Dinner with Ana") })
	hs.press(t, hs.popover(t).Content, "More…")
	full := treetest.First[*editor](t, hs.c.sheetBody)
	if full.title.Text() != "Dinner with Ana" || full.extent != whole || !hs.c.sheet.Open() {
		t.Errorf("the sheet has %q", full.title.Text())
	}
	link := fieldNamed(t, full, "Link")
	hs.run(func() { link.SetText("https://example.org") })
	hs.do(func() {
		hs.c.sheet.SetOpen(false)
		hs.c.sheet.OnClosed()
	})
	got := hs.edit(t, october(21), "Dinner with Ana")
	if got.event.URL != "https://example.org" || hs.c.sheet.Open() {
		t.Errorf("it links to %q", got.event.URL)
	}
}

// What is in an app of lys has a button to open it and no address to read, and
// stays what the event is about; the web has its address in a field.
func TestTheAddressFieldIsForTheWeb(t *testing.T) {
	for address, opens := range map[string]string{
		"lys:message/work/dinner@example.org": "Open the message",
		"lys:contact/ana":                     "Open the contact",
		"lys:todo/bread@home":                 "Open the todo",
		"lys:note/Work/Release.md":            "Open the note",
		"https://example.org/a":               "https://example.org/a",
		"":                                    "",
	} {
		t.Run(address, func(t *testing.T) {
			f := aWeek(t)
			f.event(teamCalendar, "Linked", at(21, 20, 0), at(21, 21, 0), func(d *calendarapi.Details) { d.Event.URL = address })
			hs := newHarness(t, f).start()
			hs.edit(t, october(21), "Linked")
			hs.press(t, hs.popover(t).Content, "More…")
			e := treetest.First[*editor](t, hs.c.sheetBody)
			hs.run(func() {
				var written []string
				for _, w := range heard(e) {
					if entry, ok := w.(*widget.Entry); ok && entry.AccessibleName() == "Link" {
						written = append(written, entry.Text())
					}
				}
				want := []string{address}
				if strings.HasPrefix(address, "lys:") {
					want = nil
				}
				if !slices.Equal(written, want) {
					t.Errorf("the field for an address has %q, want %q", written, want)
				}
				if opens != "" && !slices.Contains(treetest.Labels(e), opens) {
					t.Errorf("nothing says %q in %q", opens, treetest.Labels(e))
				}
				for _, b := range treetest.All[*widget.Button](e) {
					if strings.Contains(b.TooltipText(), "lys:") {
						t.Errorf("a button has the address %q", b.TooltipText())
					}
				}
				e.title.SetText("Linked anew")
			})
			hs.do(func() {
				hs.c.sheet.SetOpen(false)
				hs.c.sheet.OnClosed()
			})
			if got := hs.edit(t, october(21), "Linked anew").event.URL; got != address {
				t.Errorf("it is about %q now", got)
			}
		})
	}
}

// heard is what a screen reader finds under root: nothing that is hidden.
func heard(root widget.Widget) []widget.Widget {
	out := []widget.Widget{root}
	for _, w := range widget.AppendAccessibleChildren(root, nil) {
		out = append(out, heard(w)...)
	}
	return out
}

// removers are the buttons on show under root that take a link away.
func removers(root widget.Widget) (out []*widget.Button) {
	for _, w := range heard(root) {
		if b, ok := w.(*widget.Button); ok && b.AccessibleName() == "Remove link" {
			out = append(out, b)
		}
	}
	return out
}

func TestALinkIntoLysIsTakenFromAnEventAndBroughtBack(t *testing.T) {
	f := aWeek(t)
	f.event(teamCalendar, "Linked", at(21, 20, 0), at(21, 21, 0), func(d *calendarapi.Details) { d.Event.URL = aboutDinner })
	hs := newHarness(t, f).start()
	linked := func() string { return f.events[len(f.events)-1].Event.URL }
	full := func() *editor {
		hs.edit(t, october(21), "Linked")
		if got := removers(hs.popover(t).Content); len(got) != 0 {
			t.Errorf("the popover has %d buttons to take the link away", len(got))
		}
		hs.press(t, hs.popover(t).Content, "More…")
		return inSheet[*editor](t, hs)
	}
	closed := func() {
		hs.do(func() {
			hs.c.sheet.SetOpen(false)
			hs.c.sheet.OnClosed()
		})
	}
	e := full()
	hs.key(removers(e)[0], xkb.KeyReturn, 0)
	hs.run(func() {
		if len(removers(e)) != 0 {
			t.Error("a link that is gone can be taken away")
		}
		if field, ok := hs.focused.(*widget.Entry); !ok || field.AccessibleName() != "Link" || field.Text() != "" || !slices.Contains(heard(e), widget.Widget(field)) {
			t.Errorf("the keyboard is at %T", hs.focused)
		}
		hs.c.sheetBody.InterceptKey(e.title, widget.KeyDismiss, 0)
	})
	closed()
	if got := linked(); got != aboutDinner || len(f.called("ChangeEvent")) != 0 {
		t.Fatalf("after Escape it is about %q", got)
	}
	hs.do(removers(full())[0].OnClick)
	closed()
	if got := linked(); got != "" {
		t.Fatalf("it is about %q still", got)
	}
	hs.do(hs.said().do)
	if got := linked(); got != aboutDinner {
		t.Errorf("undone it is about %q", got)
	}
}

func TestOnlyALinkIntoLysOfAnEventThatChangesIsTakenAway(t *testing.T) {
	for _, tc := range []struct {
		name, address string
		readOnly      bool
		want          int
	}{
		{"a message", aboutDinner, false, 1},
		{"a message of an event that cannot be changed", aboutDinner, true, 0},
		{"a page", "https://example.org/a", false, 0},
		{"nothing", "", false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := aWeek(t)
			f.event(teamCalendar, "Linked", at(21, 20, 0), at(21, 21, 0), func(d *calendarapi.Details) { d.Event.URL, d.ReadOnly = tc.address, tc.readOnly })
			hs := newHarness(t, f).start()
			hs.edit(t, october(21), "Linked")
			hs.press(t, hs.popover(t).Content, "More…")
			e := inSheet[*editor](t, hs)
			hs.run(func() {
				if got := len(removers(e)); got != tc.want {
					t.Errorf("%d buttons take it away, want %d", got, tc.want)
				}
			})
		})
	}
}

func TestTheSheetShowsAtOnceWhatIsUndone(t *testing.T) {
	f := aWeek(t)
	f.event(teamCalendar, "Lunch out", at(21, 12, 0), at(21, 13, 0), func(d *calendarapi.Details) {
		d.Event.Location, d.Event.Guests = "Noma", []calendarapi.Guest{invited(calendarapi.Person{Name: "Bea", Address: "bea@example.org"})}
	})
	hs := newHarness(t, f).start()
	now := func() calendarapi.Event { return f.events[len(f.events)-1].Event }
	was := now()
	key := f.events[len(f.events)-1].Key
	to := newDraft(f.events[len(f.events)-1])
	to.event.Summary, to.event.Location, to.event.URL, to.event.Free, to.event.Guests = "Dinner", "Home", aboutDinner, true, nil
	to.event.Start, to.event.End = at(21, 19, 0), at(21, 20, 0)
	hs.do(func() { hs.c.apply(to, calendarapi.All, calendarapi.TellNobody) })
	hs.do(func() {
		hs.c.details(key, "calendar-change-failed", func(d calendarapi.Details) { hs.c.openSheet(newDraft(d)) })
	})
	e := inSheet[*editor](t, hs)
	hs.do(func() { e.note.SetText("Bring wine") })
	hs.do(hs.c.history.Back)
	hs.run(func() {
		if e.over {
			t.Fatal("the sheet was closed")
		}
		if e.title.Text() != "Lunch out" || e.place.Text() != "Noma" || len(removers(e)) != 0 || len(e.guests.field.Chosen()) != 1 || e.when.starts.Text() != "12:00" {
			t.Errorf("the sheet says %q at %q at %s with %d links and %v", e.title.Text(), e.place.Text(), e.when.starts.Text(), len(removers(e)), e.guests.field.Chosen())
		}
		if e.note.Text() != "Bring wine" {
			t.Errorf("the note says %q", e.note.Text())
		}
		want := was
		want.Description = "Bring wine"
		if differ := differing(e.event, want); len(differ) != 0 {
			t.Errorf("it would be %+v, want %+v", e.event, want)
		}
	})
}

func TestTheFormOfAnEventThatIsGoneCloses(t *testing.T) {
	for _, written := range []string{"", "Bring wine"} {
		f := aWeek(t)
		f.event(teamCalendar, "Linked", at(21, 20, 0), at(21, 21, 0))
		hs := newHarness(t, f).start()
		hs.edit(t, october(21), "Linked")
		hs.press(t, hs.popover(t).Content, "More…")
		e := inSheet[*editor](t, hs)
		hs.do(func() { e.note.SetText(written) })
		f.events = f.events[:len(f.events)-1]
		hs.do(hs.c.Changed)
		hs.run(func() {
			if open := hs.c.sheet.Open(); open != (written != "") {
				t.Errorf("with the note %q the sheet is open: %t", written, open)
			}
		})
	}
}

func TestWhatIsWrittenInTheSheetTakesNothingBackThatChangedElsewhere(t *testing.T) {
	const written = "Bring wine"
	days := []int{14, 21, 28}
	later := func(d *calendarapi.Details, day int) {
		d.Event.Location, d.Event.Start, d.Event.End = "Noma", at(day, 19, 0), at(day, 20, 0)
	}
	for name, change := range map[string]func(all []calendarapi.Details){
		"this day": func(all []calendarapi.Details) { later(&all[1], days[1]) },
		"the whole series": func(all []calendarapi.Details) {
			for i, day := range days {
				later(&all[i], day)
				all[i].Key.Time = all[i].Event.Start
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := aWeek(t)
			f.events = nil
			f.daily(teamCalendar, "Dinner", days, 12, 0, 60)
			hs := newHarness(t, f).start()
			hs.do(func() { hs.c.openSheet(newDraft(f.events[1])) })
			e := inSheet[*editor](t, hs)
			hs.do(func() { e.note.SetText(written) })
			change(f.events)
			want := slices.Clone(f.events)
			want[1].Event.Description = written
			hs.do(hs.c.Changed)
			hs.run(func() {
				if e.over || e.place.Text() != "Noma" || e.note.Text() != written || e.event.Start != at(days[1], 19, 0) {
					t.Errorf("the sheet says %q at %q from %v", e.note.Text(), e.place.Text(), e.event.Start)
				}
			})
			hs.do(func() {
				hs.c.sheet.SetOpen(false)
				hs.c.sheet.OnClosed()
			})
			hs.press(t, hs.popover(t).Content, "Only This One")
			for i, got := range f.events {
				if len(differing(got.Event, want[i].Event)) != 0 {
					t.Errorf("on %d there is %+v, want %+v", days[i], got.Event, want[i].Event)
				}
			}
		})
	}
}

func TestADayThatLeftItsSeriesIsNotSavedToWhatIsLeftOfIt(t *testing.T) {
	const written = "Bring wine"
	for name, left := range map[string]bool{"a series": true, "one event": false} {
		t.Run(name, func(t *testing.T) {
			f := aWeek(t)
			f.events = nil
			f.daily(teamCalendar, "Dinner", []int{14, 21}, 12, 0, 60)
			hs := newHarness(t, f).start()
			hs.do(func() { hs.c.openSheet(newDraft(f.events[1])) })
			e := inSheet[*editor](t, hs)
			hs.do(func() { e.note.SetText(written) })
			was := e.was.Key
			f.events[0].Repeats = left
			f.events = f.events[:1]
			if !left {
				f.events[0].Key = was
			}
			f.event(teamCalendar, "Dinner", at(21, 19, 0), at(21, 20, 0))
			f.events[1].Repeats = true
			want := slices.Clone(f.events)
			gone := locale.T().Get("calendar-event-gone")
			hs.do(hs.c.Changed)
			if got := hs.said().text; got != gone {
				t.Errorf("it says %q, want %q", got, gone)
			}
			hs.run(func() {
				if e.over || e.note.Text() != written {
					t.Errorf("the sheet says %q", e.note.Text())
				}
			})
			hs.do(func() {
				hs.c.sheet.SetOpen(false)
				hs.c.sheet.OnClosed()
			})
			for i, got := range f.events {
				if len(differing(got.Event, want[i].Event)) != 0 {
					t.Errorf("%+v became %+v", want[i].Event, got.Event)
				}
			}
			if got := hs.said().text; got != gone {
				t.Errorf("it says %q, want %q", got, gone)
			}
			hs.do(hs.said().do)
			if got := hs.editing(t).note.Text(); got != written {
				t.Errorf("what was written is %q", got)
			}
		})
	}
}

func TestTheSheetIsLeftByEscapeAsItWas(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	hs.edit(t, october(21), "Lunch with Ana")
	hs.press(t, hs.popover(t).Content, "More…")
	full := treetest.First[*editor](t, hs.c.sheetBody)
	hs.do(func() {
		full.title.SetText("Dinner with Ana")
		hs.c.sheetBody.InterceptKey(full.title, widget.KeyDismiss, 0)
	})
	if hs.c.sheet.Open() || len(f.called("ChangeEvent")) != 0 {
		t.Errorf("asked %q", f.called("ChangeEvent"))
	}
}

func TestLeavingAnEventSavesItButByEscape(t *testing.T) {
	for _, tc := range []struct {
		name  string
		write string
		leave func(hs *harness, t *testing.T)
		saved int
	}{
		{"elsewhere", "Dinner with Ana", (*harness).elsewhere, 1},
		{"Escape", "Dinner with Ana", (*harness).escape, 0},
		{"elsewhere with nothing changed", "Lunch with Ana", (*harness).elsewhere, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := aWeek(t)
			hs := newHarness(t, f).start()
			e := hs.edit(t, october(21), "Lunch with Ana")
			for _, label := range treetest.All[*widget.Label](hs.popover(t).Content) {
				if label.Text() == "Save" {
					t.Error("there is a button to save what is saved by itself")
				}
			}
			hs.run(func() { e.title.SetText(tc.write) })
			tc.leave(hs, t)
			if got := len(f.called("ChangeEvent")); got != tc.saved {
				t.Fatalf("%d changes, want %d", got, tc.saved)
			}
			if tc.saved > 0 {
				hs.do(hs.said().do)
				hs.find(t, october(21), "Lunch with Ana")
			}
		})
	}
}

func TestJoinLeadsFromTenMinutesBeforeUntilTheEnd(t *testing.T) {
	for _, tc := range []struct {
		name       string
		start, end calendarapi.Moment
		leads      bool
	}{
		{"in eleven minutes", at(21, 10, 31), at(21, 11, 0), false},
		{"in ten", at(21, 10, 30), at(21, 11, 0), true},
		{"under way", at(21, 10, 0), at(21, 11, 0), true},
		{"just over", at(21, 10, 0), at(21, 10, 20), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := aWeek(t)
			f.event(teamCalendar, "Call", tc.start, tc.end, func(d *calendarapi.Details) { d.Call.URL = "https://meet.example.org/call" })
			hs := newHarness(t, f).start()
			e := hs.edit(t, october(21), "Call")
			if got := treetest.Button(t, e, "Join").HasClass(css.SuggestedAction); got != tc.leads {
				t.Errorf("it leads: %v, want %v", got, tc.leads)
			}
		})
	}
}

func TestReadTime(t *testing.T) {
	for _, tc := range []struct {
		text string
		want string
	}{
		{"9", "09:00"},
		{"09:05", "09:05"},
		{"930", "09:30"},
		{"2130", "21:30"},
		{"9.30", "09:30"},
		{"21h30", "21:30"},
		{" 7 ", "07:00"},
		{"9 pm", "21:00"},
		{"9:15PM", "21:15"},
		{"12 am", "00:00"},
		{"12 pm", "12:00"},
		{"9 a.m.", "09:00"},
		{"9 vorm.", "09:00"},
		{"", ""},
		{"24", ""},
		{"9:60", ""},
		{"9:5", ""},
		{"13 pm", ""},
		{"noon", ""},
		{"9 to 10", ""},
		{"9:00:00", ""},
		{"0 am", ""},
	} {
		got, ok := readTime(tc.text, "vorm", "nachm")
		if ok != (tc.want != "") || ok && got.String() != tc.want {
			t.Errorf("%q is %v, %v; want %q", tc.text, got, ok, tc.want)
		}
	}
}

func FuzzReadTime(f *testing.F) {
	for _, s := range []string{"9", "9:30 pm", "21h30", "0930", ":", "٣"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if at, ok := readTime(s, "AM", "PM"); ok && (at.Hour < 0 || at.Hour > 23 || at.Minute < 0 || at.Minute > 59) {
			t.Errorf("%q is %v", s, at)
		}
	})
}

func TestHowItRepeatsInWords(t *testing.T) {
	hs := newHarness(t, aWeek(t))
	for rule, want := range map[string]string{
		"": "Does not repeat", "FREQ=DAILY": "Every day", "FREQ=WEEKLY;INTERVAL=2": "Every 2 weeks", "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR": "Every workday",
		"FREQ=WEEKLY;BYDAY=MO,TH": "Every week on Mon, Thu", "FREQ=MONTHLY;COUNT=3": "Every month, 3 times", "FREQ=YEARLY;UNTIL=20281224": "Every year until Sun, Dec 24, 2028",
		"FREQ=MONTHLY;BYDAY=2TU": "Every month on the second Tuesday", "FREQ=MONTHLY;BYDAY=-1FR;INTERVAL=2": "Every 2 months on the last Friday",
		"FREQ=MONTHLY;BYMONTHDAY=21": "Every month on day 21", "FREQ=MONTHLY;BYMONTHDAY=1,15": "Repeats its own way", "FREQ=YEARLY;BYDAY=2TU": "Repeats its own way", "FREQ=HOURLY": "Repeats its own way", "nonsense": "Repeats its own way",
	} {
		hs.run(func() {
			if got := hs.c.words.Rule(rule); got != want {
				t.Errorf("%q reads %q, want %q", rule, got, want)
			}
		})
	}
}

func TestWhenItRemindsInWords(t *testing.T) {
	hs := newHarness(t, aWeek(t))
	for _, tc := range []struct {
		alarm calendarapi.Alarm
		days  bool
		want  string
	}{
		{calendarapi.Alarm{}, false, "When it starts"},
		{reminding.Before(time.Minute), false, "1 minute before"},
		{reminding.Before(90 * time.Minute), false, "90 minutes before"},
		{calendarapi.Alarm{Days: -1}, false, "1 day before"},
		{reminding.Before(2 * time.Hour), false, "2 hours before"},
		{calendarapi.Alarm{Seconds: 60}, false, "At a time of its own"},
		{calendarapi.Alarm{FromEnd: true}, false, "At a time of its own"},
		{reminding.Morning(0), true, "On the day at 09:00"},
		{reminding.Morning(1), true, "The day before at 09:00"},
		{reminding.Morning(7), true, "7 days before at 09:00"},
	} {
		hs.run(func() {
			if got := i18n.Unisolated(hs.c.sayAlarm(tc.alarm, tc.days)); got != tc.want {
				t.Errorf("%+v reads %q, want %q", tc.alarm, got, tc.want)
			}
		})
	}
}

func TestDeleteOnTheKeyboardDeletesWhatIsSelected(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	id := hs.find(t, october(21), "Lunch with Ana").ID
	hs.run(func() { hs.c.views.shown.(*hours).grid.Select(id) })
	hs.key(hs.c.views.shown.focus(), xkb.KeyDelete, 0)
	if got := f.called("DeleteEvent"); len(got) != 1 || !strings.HasSuffix(got[0], "all nobody") {
		t.Errorf("asked %q", got)
	}
}
