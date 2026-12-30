package client

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/todofield"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

type look struct {
	name  string
	style func(*config.StylingConfig)
}

var looks = []look{
	{"dark", func(s *config.StylingConfig) { s.Appearance = config.AppearanceDark }},
	{"light", func(s *config.StylingConfig) {
		s.Appearance, s.PaletteBaseTheme = config.AppearanceLight, "gruvbox-dark"
	}},
}

// contrasted are the looks, and one of high contrast.
func contrasted() []look {
	return append(slices.Clone(looks), look{"contrast", func(s *config.StylingConfig) { s.HighContrast = true }})
}

// busy adds todos of every kind there is to f.
func busy(f *fakeCalendar) *fakeCalendar {
	f.todo(workTodos, "Renew the domain", due(onDay(19)), func(t *calendarapi.Task) { t.Todo.Priority = todofield.High.Priority(0) })
	f.todo(workTodos, "Prepare the release", due(at(23, 12, 0)), func(t *calendarapi.Task) { t.UID, t.Todo.Rule = "release", "FREQ=WEEKLY" })
	f.todo(workTodos, "Write the notes", partOf("release"))
	f.todo(workTodos, "Ask Grace for the numbers", partOf("release"), func(t *calendarapi.Task) { t.Todo.Description = "Those of the last quarter, not the forecast" })
	f.todo(groceries, "Milk")
	f.todo(groceries, "Bread", due(onDay(22)))
	f.todo(localCalendar, "Read a book")
	return f
}

// Every view lays out inside the window, wide and narrow, in both schemes and
// at twice the scale; with LYS_TEST_SHOTS set each is saved to be looked at.
func TestEveryViewLaysOutInsideTheWindow(t *testing.T) {
	treetest.BundledIcons(t)
	for _, l := range looks {
		for _, size := range []struct {
			w, h  int
			scale config.ScaleFactor
		}{{windowWidth, windowHeight, 1}, {620, 720, 1}, {2 * windowWidth, 2 * windowHeight, 2}} {
			t.Run(fmt.Sprintf("%s-%d", l.name, size.w), func(t *testing.T) {
				hs := newHarnessWith(t, busy(aWeek(t)), setup{style: func(s *config.StylingConfig) {
					l.style(s)
					s.Scale = size.scale
				}}).start()
				win := newFrames(t, hs, size.w, size.h)
				for _, v := range viewOrder {
					hs.do(func() { hs.c.views.open(v.kind) })
					if v.kind == todosView {
						hs.do(func() { hs.c.showTodos(todoFilter{scope: todosAll}) })
					}
					win.draw(t)
					win.shot(t, fmt.Sprintf("%s-%s-%d", viewNames[v.kind], l.name, size.w))
					hs.run(func() {
						for _, label := range treetest.All[*widget.Label](hs.c.root) {
							b, in := label.Bounds(), hs.c.root.Bounds()
							if label.Visible() && !b.Empty() && (b.X < in.X || b.X+b.W > in.X+in.W) {
								t.Errorf("%s: %q lies at %+v outside the window", viewNames[v.kind], label.Text(), b)
							}
						}
					})
				}
			})
		}
	}
}

// The todos by day, with one chosen and another being written.
func TestTheGroupsOfTheTodosLayOut(t *testing.T) {
	treetest.BundledIcons(t)
	for _, l := range looks {
		t.Run(l.name, func(t *testing.T) {
			hs := newHarnessWith(t, busy(aWeek(t)), setup{style: l.style}).start()
			win := newFrames(t, hs, windowWidth, windowHeight)
			v := hs.todoView(todoFilter{scope: todosAll})
			hs.group(v, byDay)
			hs.choose(v, "Call the printer")
			hs.do(func() {
				v.addTo(dayGroup{october(22)})
				v.inline.SetText("Buy flour !")
				hs.c.setDone(hs.fake.todos[0], true)
			})
			win.draw(t)
			win.shot(t, "todos-days-"+l.name)
			hs.run(func() {
				if !v.inline.Labels.Visible() || v.inline.root.Bounds().Empty() {
					t.Error("the field does not say what it read")
				}
			})
		})
	}
}

// What opens beside an event, a new one and a todo is as tall as it asks for,
// with every word inside it.
func TestThePopoversLayOut(t *testing.T) {
	treetest.BundledIcons(t)
	for _, l := range looks {
		t.Run(l.name, func(t *testing.T) {
			f := aWeek(t)
			hs := newHarnessWith(t, f, setup{style: l.style}).start()
			for _, c := range []struct {
				name string
				open func()
			}{
				{"event", func() { hs.edit(t, october(21), "Demo") }},
				{"invitation", func() { hs.edit(t, october(20), "Interview: Alan") }},
				{"new", func() {
					hs.key(nil, 'n', app.ModCtrl)
					e := hs.editing(t)
					hs.run(func() { e.title.SetText("Lunch with Bea friday 12:30 at Noma") })
				}},
				{"people", func() {
					f.busy = map[string][]calendarapi.Taken{"bea@example.org": {taken(at(21, 14, 0), at(21, 17, 0))}, "alan@example.net": {}}
					e := hs.edit(t, october(21), "Write the report")
					hs.do(func() { e.guests.field.Input.SetText("Bea Smith <bea@example.org>, alan@example.net, ") })
					hs.do(e.guests.find.OnClick)
				}},
				{"custom", func() {
					e := hs.edit(t, october(21), "Lunch with Ana")
					hs.run(func() { e.repeat.choose(len(e.repeat.rules)) })
				}},
				{"todo", func() { hs.do(func() { hs.c.openTodo(f.todos[1]) }) }},
				{"found", func() {
					hs.do(hs.c.find)
					v := hs.finder(t)
					hs.do(func() { v.input.SetText("re") })
				}},
				{"problems", func() {
					hs.changed(func() { f.problems = troubled(t).problems[:2] })
					hs.problems(t)
				}},
			} {
				c.open()
				card := hs.popover(t).Content
				var h int
				under := widget.NewBox(widget.Column, 0, 0)
				hs.run(func() {
					under.AddClass("calendar-sidebar")
					under.AttachStylesheet(hs.c.cfg.Sheet)
					under.Append(card, true)
				})
				hs.run(func() { h = card.Measure(widget.Column, hs.c.cfg.Px(popoverW)).Nat })
				win := newFramesOf(t, hs, under, hs.c.cfg.Px(popoverW), h)
				win.shot(t, "popover-"+c.name+"-"+l.name)
				hs.run(func() {
					for _, label := range treetest.All[*widget.Label](card) {
						if b := label.Bounds(); label.Visible() && (b.X < 0 || b.X+b.W > win.size.W || b.Y+b.H > win.size.H) {
							t.Errorf("%s: %q lies at %+v outside of it", c.name, label.Text(), b)
						}
					}
				})
			}
		})
	}
}

// What others open stands beside the views, in a window that nobody pressed
// anything in.
func TestWhatOthersOpenLaysOut(t *testing.T) {
	treetest.BundledIcons(t)
	const tall = 1200
	for _, l := range looks {
		t.Run(l.name, func(t *testing.T) {
			f := aWeek(t)
			hs := newHarnessWith(t, f, setup{style: l.style}).startUnused()
			win := newFrames(t, hs, windowWidth, tall)
			win.d.SetMotion(anim.MotionNone)
			for _, c := range []struct {
				name string
				open func()
			}{
				{"event", func() { hs.c.ShowEvent(f.events[0]) }},
				{"new", func() { hs.c.Begin(calendarapi.Draft{Words: "Lunch with Bea friday 12:30 at Noma"}) }},
				{"todo-new", func() {
					hs.c.BeginTodo(calendarapi.TodoDraft{Title: "Answer Bea about dinner on Friday", Link: aboutDinner})
				}},
				{"asked", func() { hs.c.take("i.ics", calendarFile("REQUEST", "Board meeting"), dropPlace{}) }},
			} {
				hs.do(c.open)
				win.draw(t)
				win.shot(t, "sheet-"+c.name+"-"+l.name)
				hs.run(func() {
					if !hs.c.sheet.Open() || len(hs.popovers) != 0 {
						t.Errorf("%s: the sheet is open: %v, and %d popovers", c.name, hs.c.sheet.Open(), len(hs.popovers))
					}
					for _, label := range treetest.All[*widget.Label](hs.c.sheetBody) {
						if b := label.Bounds(); label.Visible() && !b.Empty() && b.X+b.W > windowWidth {
							t.Errorf("%s: %q lies at %+v outside of the window", c.name, label.Text(), b)
						}
					}
				})
			}
		})
	}
}

// What is asked before something changes fits in the narrowest window, however
// long its note is.
func TestTheQuestionsLayOut(t *testing.T) {
	const narrow = 420
	for _, l := range contrasted() {
		t.Run(l.name, func(t *testing.T) {
			f := aWeek(t)
			f.event(workCalendar, "Review", at(21, 17, 0), at(21, 18, 0), func(d *calendarapi.Details) {
				d.Told, d.Event.Guests = true, []calendarapi.Guest{{Person: calendarapi.Person{Name: "Bea", Address: "bea@example.org"}}}
			})
			f.todo(groceries, "Review", func(t *calendarapi.Task) { t.Assigned.From = ical.OriginChat })
			hs := newHarnessWith(t, f, setup{style: l.style}).start()
			for _, c := range []struct {
				name string
				open func()
			}{
				{"originals", func() { hs.c.askOriginals(f.todos[len(f.todos)-1], deletingOriginals, func() {}) }},
				{"guests", func() { hs.c.remove(f.events[len(f.events)-1]) }},
			} {
				hs.do(c.open)
				card := hs.popover(t).Content
				var size widget.Size
				under := widget.NewBox(widget.Column, 0, 0)
				hs.run(func() {
					under.AddClass("calendar-sidebar")
					under.AttachStylesheet(hs.c.cfg.Sheet)
					under.Append(card, true)
					size.W = min(card.Measure(widget.Row, widget.Unknown).Nat, narrow)
					size.H = card.Measure(widget.Column, size.W).Nat
				})
				newFramesOf(t, hs, under, size.W, size.H).shot(t, "question-"+c.name+"-"+l.name)
				hs.run(func() {
					if needs := card.Measure(widget.Row, widget.Unknown).Nat; needs > narrow {
						t.Errorf("%s: it is %d wide", c.name, needs)
					}
					for _, label := range treetest.All[*widget.Label](card) {
						if b := label.Bounds(); b.X < 0 || b.X+b.W > size.W || b.Y+b.H > size.H {
							t.Errorf("%s: %q lies at %+v outside of it", c.name, label.Text(), b)
						}
					}
				})
			}
		})
	}
}

// Something that did not go through is seen in every view, wide and narrow.
func TestWhatDidNotGoThroughIsMarked(t *testing.T) {
	treetest.BundledIcons(t)
	for _, l := range contrasted() {
		for _, w := range []int{windowWidth, 420} {
			hs := newHarnessWith(t, troubled(t), setup{style: l.style}).start()
			win := newFrames(t, hs, w, windowHeight)
			for _, kind := range []viewKind{weekView, monthView, agendaView, todosView} {
				hs.do(func() { hs.c.views.open(kind) })
				if kind == todosView {
					hs.do(func() { hs.c.showTodos(todoFilter{scope: todosAll}) })
				}
				win.draw(t)
				win.shot(t, fmt.Sprintf("problems-%s-%s-%d", viewNames[kind], l.name, w))
			}
		}
	}
}

// The month on show is named whole at every width.
func TestTheTitleHasRoom(t *testing.T) {
	treetest.BundledIcons(t)
	hs := newHarness(t, aWeek(t)).start()
	for _, w := range []int{620, 800, 940, windowWidth, 1400, 1600} {
		win := newFrames(t, hs, w, windowHeight)
		win.draw(t)
		hs.run(func() {
			text := hs.c.bar.text
			if need := text.Measure(widget.Row, widget.Unknown).Nat; text.Bounds().W < need {
				t.Errorf("in %d the title has %d of the %d it needs", w, text.Bounds().W, need)
			}
		})
	}
}
