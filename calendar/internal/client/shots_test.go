package client

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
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

// busy adds todos of every kind there is to f.
func busy(f *fakeCalendar) *fakeCalendar {
	f.todo(workTodos, "Renew the domain", due(onDay(19)), func(t *calendarapi.Task) { t.Todo.Priority = levelPriorities[levelHigh] })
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
				{"asked", func() { hs.do(func() { hs.c.take("i.ics", calendarFile("REQUEST", "Board meeting"), dropPlace{}) }) }},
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
