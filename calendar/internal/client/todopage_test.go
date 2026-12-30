package client

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/todofield"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// onPage is what the page at the right of the todos has of the one it is of.
func (hs *harness) onPage(t *testing.T, v *todos) (e *todoEditor) {
	t.Helper()
	hs.run(func() { e = v.page.form })
	if e == nil {
		t.Fatal("no page is open")
	}
	return e
}

// parts are the names of the parts on the page, those done with a mark.
func (hs *harness) parts(v *todos) (out []string) {
	hs.run(func() {
		for _, t := range v.page.parts {
			name := t.Todo.Summary
			if t.Done != 0 {
				name = "x " + name
			}
			out = append(out, name)
		}
	})
	return out
}

func TestATodoOpensAtTheRight(t *testing.T) {
	f := aList(t)
	f.todo(groceries, "Balloons", partOf("party"), func(t *calendarapi.Task) { t.Done = 1 })
	hs := newHarness(t, f).start()
	v := hs.todoView(ofGroceries)
	hs.choose(v, "Party")
	hs.key(v.list, xkb.KeyReturn, 0)
	e := hs.onPage(t, v)
	if hs.focused != widget.Widget(e.title) || len(hs.popovers) != 0 {
		t.Errorf("the keyboard is at %T, with %d popovers", hs.focused, len(hs.popovers))
	}
	if got := hs.parts(v); !slices.Equal(got, []string{"Cake", "Candles", "x Balloons"}) {
		t.Errorf("its parts are %q", got)
	}
	hs.run(func() {
		if !v.page.slide.Visible() || !v.clamp.Visible() {
			t.Error("the page is not beside the todos")
		}
	})
	hs.key(e.title, xkb.KeyEscape, 0)
	hs.run(func() {
		if v.page.shows() || v.page.slide.Visible() || hs.focused != widget.Widget(v.list) {
			t.Errorf("the page is still there, or the keyboard is at %T", hs.focused)
		}
	})
	if got := f.called("ChangeTodo"); got != nil {
		t.Errorf("nothing was written, but %q", got)
	}
}

func TestThePageGoesWithTheChosenTodo(t *testing.T) {
	hs := newHarness(t, aList(t)).start()
	v := hs.todoView(ofGroceries)
	hs.choose(v, "Milk")
	hs.key(v.list, xkb.KeyDown, 0)
	hs.run(func() {
		if v.page.shows() {
			t.Error("choosing a todo opened a page")
		}
	})
	hs.choose(v, "Milk")
	hs.do(func() { v.list.OnActivate(v.list.Selected()) })
	hs.key(v.list, xkb.KeyDown, 0)
	hs.run(func() {
		if got := v.page.form.title.Text(); got != "Bread" {
			t.Errorf("the page is of %q", got)
		}
	})
	hs.do(func() { hs.c.removeTodo(v.page.task) })
	hs.run(func() {
		if v.page.shows() {
			t.Error("the page of a deleted todo stays")
		}
	})
}

func TestWhatIsWrittenOnThePageIsKeptOnceItRests(t *testing.T) {
	f := aList(t)
	hs := newHarness(t, f).start()
	hs.held = []func(){}
	v := hs.todoView(ofGroceries)
	hs.choose(v, "Milk")
	hs.key(v.list, xkb.KeyReturn, 0)
	e := hs.onPage(t, v)
	hs.do(func() {
		e.title.SetText("Oat")
		e.title.SetText("Oat milk")
	})
	if got := f.called("ChangeTodo"); got != nil {
		t.Fatalf("kept while it was written: %q", got)
	}
	hs.do(hs.elapse)
	hs.do(hs.elapse)
	hs.do(v.page.close)
	if got := f.called("ChangeTodo"); !slices.Equal(got, []string{"ChangeTodo all Oat milk"}) {
		t.Errorf("kept %q", got)
	}
	hs.expect(v, "Party", "  Cake", "  Candles", "Oat milk", "Bread")
}

func TestATodoThatRepeatsWaitsUntilItsPageIsLeft(t *testing.T) {
	f := aList(t)
	f.todos[3].Todo.Rule = "FREQ=WEEKLY"
	hs := newHarness(t, f).start()
	v := hs.todoView(ofGroceries)
	hs.choose(v, "Milk")
	hs.key(v.list, xkb.KeyReturn, 0)
	e := hs.onPage(t, v)
	hs.do(func() { e.title.SetText("Oat milk") })
	if len(hs.popovers) != 0 {
		t.Fatal("asked while it was written")
	}
	hs.do(func() {
		v.page.FocusMoved(nil, e.title)
		v.page.FocusMoved(e.title, v.list)
	})
	hs.press(t, hs.popover(t).Content, "All of Them")
	if got := f.called("ChangeTodo"); !slices.Equal(got, []string{"ChangeTodo all Oat milk"}) {
		t.Errorf("kept %q", got)
	}
}

func TestTheNoteOfATodoIsMarkdown(t *testing.T) {
	const written = "* one\n* two\n\nand   three"
	for _, c := range []struct {
		name   string
		change func(e *todoEditor)
		want   string
	}{
		{"left alone", func(e *todoEditor) { e.title.SetText("Oat milk") }, written},
		{"written in", func(e *todoEditor) { e.blocks.InsertDocument(richtext.ReadMarkdown("zero")) }, "* zeroone\n* two\n\nand   three"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := aList(t)
			f.todos[3].Todo.Description = written
			hs := newHarness(t, f).start()
			v := hs.todoView(ofGroceries)
			hs.choose(v, "Milk")
			hs.key(v.list, xkb.KeyReturn, 0)
			e := hs.onPage(t, v)
			hs.do(func() { c.change(e) })
			hs.do(v.page.close)
			at := slices.IndexFunc(f.todos, func(o calendarapi.Task) bool { return o.Key == e.was.Key })
			if got := f.todos[at].Todo.Description; got != c.want {
				t.Errorf("the note is %q, want %q", got, c.want)
			}
		})
	}
}

func TestALinkSaysWhatItOpens(t *testing.T) {
	for address, want := range map[string]string{
		"lys:note/Work/Release.md": "Open the note",
		"lys:contact/ada":          "Open the contact",
		"lys:message/1@mail":       "Open the message",
		"lys:event/dinner@home":    "Open the event",
		"lys:todo/bread@home":      "Open the todo",
		"lys:day/2026-10-21":       "Open the day",
		"lys:elsewhere/1":          "Open",
		"https://example.org/a":    "https://example.org/a",
	} {
		if got, _ := sayLink(address); got != want {
			t.Errorf("%s says %q, want %q", address, got, want)
		}
	}
}

func TestAPartIsAddedOnThePage(t *testing.T) {
	f := aList(t)
	hs := newHarness(t, f).start()
	v := hs.todoView(ofGroceries)
	hs.choose(v, "Party")
	hs.key(v.list, xkb.KeyReturn, 0)
	hs.run(func() {
		for _, e := range treetest.All[*widget.Entry](v.page) {
			if e.AccessibleName() == "Add a part" {
				e.SetText("Music tomorrow #work")
				hs.Invoke(func() { e.OnActivate(e.Text()) })
			}
		}
	})
	hs.settle()
	hs.expect(v, "Party", "  Cake", "  Candles", "  Music", "Milk", "Bread")
	if got := hs.parts(v); !slices.Equal(got, []string{"Cake", "Candles", "Music"}) {
		t.Errorf("its parts are %q", got)
	}
}

func TestATodoThatCannotBeChangedIsOnlyRead(t *testing.T) {
	f := aList(t)
	f.todos[0].ReadOnly, f.todos[0].Todo.URL = true, aboutDinner
	hs := newHarness(t, f).start()
	v := hs.todoView(ofGroceries)
	hs.choose(v, "Party")
	hs.key(v.list, xkb.KeyReturn, 0)
	e := hs.onPage(t, v)
	hs.run(func() {
		if len(removers(e)) != 0 {
			t.Error("its link can be taken away")
		}
		if e.blocks != nil || v.page.check.Enabled() || len(treetest.All[*widget.Entry](v.page)) != 2 {
			t.Error("the page can be written on")
		}
	})
}

func TestALinkIsTakenFromATodoAndBroughtBack(t *testing.T) {
	for _, address := range []string{aboutDinner, "https://example.org/a"} {
		t.Run(address, func(t *testing.T) {
			f := aList(t)
			milk := slices.IndexFunc(f.todos, func(k calendarapi.Task) bool { return k.Todo.Summary == "Milk" })
			f.todos[milk].Todo.URL = address
			hs := newHarness(t, f).start()
			v := hs.todoView(ofGroceries)
			hs.choose(v, "Milk")
			hs.key(v.list, xkb.KeyReturn, 0)
			e := hs.onPage(t, v)
			hs.do(func() { v.page.FocusMoved(nil, e.title) })
			hs.key(removers(e)[0], xkb.KeyReturn, 0)
			hs.run(func() {
				if len(removers(e)) != 0 || hs.focused != widget.Widget(e.title) {
					t.Errorf("%d links are left to take away, the keyboard is at %T", len(removers(e)), hs.focused)
				}
			})
			if got := f.todos[milk].Todo.URL; got != "" {
				t.Fatalf("it is about %q still", got)
			}
			hs.do(hs.said().do)
			if got := f.todos[milk].Todo.URL; got != address {
				t.Errorf("undone it is about %q", got)
			}
			hs.run(func() {
				if len(removers(v.page)) != 1 {
					t.Error("the page does not have the link again")
				}
			})
		})
	}
}

func TestThePageShowsAtOnceWhatIsUndone(t *testing.T) {
	f := aList(t)
	hs := newHarness(t, f).start()
	v := hs.todoView(ofGroceries)
	hs.choose(v, "Milk")
	hs.key(v.list, xkb.KeyReturn, 0)
	e := hs.onPage(t, v)
	milk := slices.IndexFunc(f.todos, func(k calendarapi.Task) bool { return k.Key == e.was.Key })
	hs.do(func() {
		v.page.FocusMoved(nil, e.blocks)
		e.title.SetText("Oat milk")
		e.planOn(october(23))
		e.blocks.InsertDocument(richtext.ReadMarkdown("kept"))
	})
	hs.held = []func(){}
	hs.do(func() { e.blocks.InsertDocument(richtext.ReadMarkdown(" not yet ")) })
	written := e.todo.Description
	if written == f.todos[milk].Todo.Description {
		t.Fatal("the note was kept already")
	}
	hs.do(hs.c.history.Back)
	hs.do(hs.c.history.Back)
	hs.do(hs.c.history.Back)
	hs.run(func() {
		if v.page.form != e || e.title.Text() != "Milk" || !e.todo.Planned().IsZero() || e.clear.Visible() {
			t.Errorf("the page says %q on %v", e.title.Text(), e.todo.Planned())
		}
		if got := e.blocks.Document().Markdown(); got != written {
			t.Errorf("the note says %q, want %q", got, written)
		}
	})
	hs.do(hs.elapse)
	if got := f.todos[milk].Todo; got.Summary != "Milk" || got.Description != written {
		t.Errorf("kept %q and %q", got.Summary, got.Description)
	}
}

func TestWhatIsReadWhileAChangeIsOnItsWayIsNotShown(t *testing.T) {
	f := aList(t)
	hs := newHarness(t, f).start()
	v := hs.todoView(ofGroceries)
	hs.choose(v, "Milk")
	hs.key(v.list, xkb.KeyReturn, 0)
	e := hs.onPage(t, v)
	milk := slices.IndexFunc(f.todos, func(k calendarapi.Task) bool { return k.Key == e.was.Key })
	f.todos[milk].Todo.Summary = "Before it"
	for _, tc := range []struct {
		writes writes
		want   string
	}{{writes{begun: 1}, "Milk"}, {writes{begun: 1, ended: 1}, "Before it"}} {
		hs.do(func() {
			hs.c.writes = tc.writes
			hs.c.Changed()
		})
		hs.run(func() {
			if got := e.title.Text(); got != tc.want {
				t.Errorf("with %+v the title is %q, want %q", tc.writes, got, tc.want)
			}
		})
	}
}

func TestThePageTakesThePlaceOfTheTodosWhereItIsTight(t *testing.T) {
	hs := newHarness(t, aList(t)).start()
	win := newFrames(t, hs, 700, windowHeight)
	v := hs.todoView(ofGroceries)
	hs.choose(v, "Milk")
	hs.do(func() { hs.c.openTodo(v.rows[v.list.Selected()].task) })
	win.draw(t)
	hs.run(func() {
		if v.clamp.Visible() || v.page.slide.Bounds() != v.root.Bounds() {
			t.Errorf("the page has %+v of %+v", v.page.slide.Bounds(), v.root.Bounds())
		}
	})
	hs.do(v.page.close)
	win.draw(t)
	hs.run(func() {
		if !v.clamp.Visible() || v.page.slide.Visible() {
			t.Error("the todos do not come back")
		}
	})
}

// released is a week with the todos of every kind, of which a release has all
// that the page of a todo shows.
func released(t *testing.T) *fakeCalendar {
	t.Helper()
	f := busy(aWeek(t))
	f.todo(workTodos, "Print the notes", partOf("release"), func(t *calendarapi.Task) { t.Done = 1 })
	for i := range f.todos {
		if f.todos[i].UID == "release" {
			f.todos[i].Todo.URL = "lys:note/Work/Release.md"
			f.todos[i].Todo.Priority = todofield.High.Priority(0)
			f.todos[i].Todo.Description = "What goes out **on Friday**:\n\n- the board of the todos\n- the page of a todo\n\n> Ask Grace first."
		}
	}
	return f
}

// opensRelease has the release on its page, beside all todos.
func (hs *harness) opensRelease(t *testing.T) *todos {
	t.Helper()
	v := hs.todoView(todoFilter{scope: todosAll})
	hs.choose(v, "Prepare the release")
	hs.do(func() { hs.c.openTodo(v.rows[v.list.Selected()].task) })
	return v
}

func TestThePageLaysOut(t *testing.T) {
	treetest.BundledIcons(t)
	for _, l := range looks {
		t.Run(l.name, func(t *testing.T) {
			hs := newHarnessWith(t, released(t), setup{style: l.style}).start()
			win := newFrames(t, hs, 1240, windowHeight)
			v := hs.opensRelease(t)
			for range framesToArrive {
				win.frame(t)
			}
			win.shot(t, "todos-page-"+l.name)
			hs.run(func() {
				in := v.page.Bounds()
				if in.X+in.W != v.root.Bounds().X+v.root.Bounds().W || in.W != hs.c.cfg.Px(pageW) {
					t.Errorf("the page is at %+v", in)
				}
				for _, label := range treetest.All[*widget.Label](v.page) {
					if b := label.Bounds(); label.Visible() && !b.Empty() && !insideAcross(b, in) {
						t.Errorf("%q lies at %+v outside of it", label.Text(), b)
					}
				}
			})
			hs.named(t, "the page", v.page)
		})
	}
}

// framesToArrive is more frames than the page takes to slide in.
const framesToArrive = 40

func insideAcross(b, in render.Rect) bool { return b.X >= in.X && b.X+b.W <= in.X+in.W }

// What is fixed in size grows with the scale of the interface.
func TestThePageOfATodoScales(t *testing.T) {
	heights := func(scale config.ScaleFactor) map[string][]int {
		hs := newHarnessWith(t, released(t), setup{style: func(s *config.StylingConfig) { s.Scale = scale }}).start()
		hs.opensRelease(t)
		out := map[string][]int{}
		hs.run(func() {
			widget.ArrangeOwn(hs.c.Root(), render.Rect{W: int(scale) * windowWidth, H: int(scale) * windowHeight})
			for _, w := range treetest.All[widget.Widget](hs.c.Root()) {
				for _, class := range []string{"calendar-field-icon", "calendar-field-row", "calendar-label"} {
					if b, ok := w.(widget.Boundser); ok && widget.HasClass(w, class) && !b.Bounds().Empty() {
						out[class] = append(out[class], b.Bounds().H)
					}
				}
			}
		})
		return out
	}
	once, twice := heights(1), heights(2)
	if len(once["calendar-field-icon"]) == 0 {
		t.Fatal("the page shows no field")
	}
	for class, at := range once {
		if len(twice[class]) != len(at) {
			t.Fatalf("%d %s at scale 1 and %d at 2", len(at), class, len(twice[class]))
		}
		for i, h := range at {
			if got := twice[class][i]; got < 2*h-2 || got > 2*h+2 {
				t.Errorf("%s %d is %d high at scale 1 and %d at 2", class, i, h, got)
			}
		}
	}
}
