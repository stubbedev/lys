package widget

import (
	"fmt"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/anim"
)

func newMonthStage(t *testing.T, d *diary) (*stage, *MonthGrid, *[]intent) {
	t.Helper()
	g := NewMonthGrid(diaryText(t), diarySource(t, d), october(21))
	heard := hearIntents(&g.EventIntents)
	return newStage(t, stillClock(), g, 980, 900), g, heard
}

// emptyOn is a point low in a day's cell, under its events.
func emptyOn(g *MonthGrid, day Date) Point {
	i := g.weekOf(day)
	r := g.list.cellRect(i)
	c := columnOf(r, daysBetween(g.weekAt(i), day))
	return Point{X: c.x + c.w/2, Y: r.Y + r.H - 4}
}

func TestAMonthNamesItselfAndItsWeeks(t *testing.T) {
	s, g, _ := newMonthStage(t, &diary{})
	first, last := g.shownWeeks()
	if g.weekAt(first) != (Date{2026, time.September, 27}) || last-first != monthWeeks || g.Month() != october(1) {
		t.Fatalf("shows %d weeks from %v named %v", last-first, g.weekAt(first), g.Month())
	}
	var named []Date
	g.OnMonth = func(first Date) { named = append(named, first) }
	g.list.setOffset(g.list.offY + 4*g.list.even.rowH)
	s.frame()
	if want := (Date{2026, time.November, 1}); g.Month() != want || len(named) != 1 || named[0] != want {
		t.Errorf("scrolled on it is %v, heard %v, want %v", g.Month(), named, want)
	}
	g.ShowDay(Date{2027, time.February, 28})
	s.frame()
	if first, _ := g.shownWeeks(); g.weekAt(first) != (Date{2027, time.January, 31}) {
		t.Errorf("February starts at %v", g.weekAt(first))
	}
}

func TestTheMonthsNameTurnsOnlyWhereMotionTravels(t *testing.T) {
	for name, motion := range map[string]anim.Motion{"full": anim.MotionFull, "reduced": anim.MotionReduced} {
		t.Run(name, func(t *testing.T) {
			c := pinAnimClock(t)
			c.clock.SetMotion(motion)
			g := NewMonthGrid(diaryText(t), diarySource(t, &diary{}), october(21))
			s := newStage(t, c.clock, g, 980, 900)
			s.frame()
			g.ShowDay(Date{2026, time.December, 1})
			s.frame()
			if turning := g.turned < 1; turning != motion.Travels() {
				t.Errorf("the name turns: %v", turning)
			}
			c.tick(c.now().Add(time.Second))
			if g.turned != 1 {
				t.Errorf("the name is %v on its way after a second", g.turned)
			}
		})
	}
}

func TestAWeekFoldsWhatItHasNoRoomFor(t *testing.T) {
	s, g, heard := newMonthStage(t, monthDiary(t))
	var week *monthWeek
	g.eachWeek(func(w *monthWeek) {
		if w.index == g.weekOf(october(21)) {
			week = w
		}
	})
	const wednesday = 3
	shown := 0
	for _, p := range week.pieces {
		if p.view.Visible() && p.days.meets(dateSpan{october(21), october(21)}) {
			shown++
		}
	}
	const all = 8
	if left := week.more[wednesday].n; left == 0 || shown+left != all {
		t.Fatalf("Wednesday shows %d and leaves out %d, want %d in all", shown, left, all)
	}
	s.click(middle(week.moreRect(wednesday)))
	s.click(middle(week.numberRect(wednesday)))
	day := intent{what: "day", when: EventDays{october(21), october(21)}}
	requireIntents(t, heard, day, day)
	if week.more[0].n != 0 {
		t.Errorf("Sunday leaves out %d", week.more[0].n)
	}
}

func TestDraggingOverAMonth(t *testing.T) {
	onto := func(g *MonthGrid, day Date) Point { return emptyOn(g, day) }
	for _, tc := range []struct {
		name string
		from func(g *MonthGrid) Point
		to   Date
		mods Mods
		want []intent
	}{
		{"empty days", func(g *MonthGrid) Point { return emptyOn(g, october(15)) }, october(12), 0, []intent{{what: "create", when: EventDays{october(12), october(15)}}}},
		{"a timed event keeps its time", func(g *MonthGrid) Point { return eventCenter(t, g, "physio") }, october(13), 0, []intent{{"move", "physio", octoberAt(t, 13, "08:00", "08:45")}}},
		{"a copy", func(g *MonthGrid) Point { return eventCenter(t, g, "physio") }, october(9), ModAlt, []intent{{"copy", "physio", octoberAt(t, 9, "08:00", "08:45")}}},
		{"whole days", func(g *MonthGrid) Point { return eventCenter(t, g, "halloween") }, october(30), 0, []intent{{"move", "halloween", EventDays{october(30), october(30)}}}},
		{"back again", func(g *MonthGrid) Point { return eventCenter(t, g, "physio") }, october(8), 0, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, g, heard := newMonthStage(t, monthDiary(t))
			s.press(tc.from(g), tc.mods)
			to := onto(g, tc.to)
			s.drag(to)
			s.release(to)
			requireIntents(t, heard, tc.want...)
		})
	}
}

func TestDraggingABarsEndOverAMonth(t *testing.T) {
	s, g, heard := newMonthStage(t, monthDiary(t))
	r, _ := g.EventBounds("sprint")
	s.press(Point{X: r.X + r.W - 1, Y: r.Y + r.H/2}, 0)
	to := emptyOn(g, october(23))
	s.drag(to)
	s.release(to)
	requireIntents(t, heard, intent{"resize", "sprint", EventDays{october(19), october(23)}})
}

func TestEscapeCallsOffAMonthsDrag(t *testing.T) {
	s, g, heard := newMonthStage(t, monthDiary(t))
	s.press(eventCenter(t, g, "physio"), 0)
	to := emptyOn(g, october(14))
	s.drag(to)
	if len(g.ghosts) != 1 {
		t.Fatalf("the drag draws %d ghosts, want 1", len(g.ghosts))
	}
	s.key(KeyDismiss, 0)
	s.release(to)
	requireIntents(t, heard)
	if len(g.ghosts) != 0 {
		t.Error("the ghost stayed")
	}
}

func TestADragAtTheEdgeScrollsTheWeeks(t *testing.T) {
	s, g, heard := newMonthStage(t, monthDiary(t))
	from := eventCenter(t, g, "physio")
	before := g.list.offY
	bottom := Point{X: from.X, Y: g.list.view.Y + g.list.view.H - 2}
	s.press(from, 0)
	for range 8 {
		s.drag(bottom)
	}
	if g.list.offY <= before {
		t.Fatal("the weeks stay")
	}
	want := movedDays(octoberAt(t, 8, "08:00", "08:45"), daysBetween(october(8), g.dayAt(bottom)), g.zone)
	s.release(bottom)
	requireIntents(t, heard, intent{"move", "physio", want})
}

func TestTheKeyboardWalksAMonth(t *testing.T) {
	s, g, heard := newMonthStage(t, monthDiary(t))
	at := func(want Date) {
		t.Helper()
		if g.cursor.day != want {
			t.Errorf("the keyboard is on %v, want %v", g.cursor.day, want)
		}
	}
	at(october(21))
	s.key(KeyLeft, 0)
	s.key(KeyUp, 0)
	at(october(13))
	s.key(KeyEnd, 0)
	at(october(17))
	s.key(KeySpace, 0)
	s.key(KeyEnter, 0)
	requireIntents(t, heard, intent{what: "day", when: EventDays{october(17), october(17)}}, intent{what: "create", when: EventDays{october(17), october(17)}})
	s.key(KeyDismiss, 0)
	s.key(KeyRight, ModShift)
	s.key(KeyRight, ModShift)
	s.key(KeyEnter, 0)
	requireIntents(t, heard, intent{what: "create", when: EventDays{october(17), october(19)}})
	s.key(KeyDismiss, 0)
	s.key(KeyRight, ModCtrl)
	if g.Selected() != "sprint" {
		t.Errorf("the next event is %q, want the sprint", g.Selected())
	}
	s.key(KeyDown, ModAlt)
	s.key(KeyRight, ModAlt|ModShift)
	s.key(KeyEnter, 0)
	requireIntents(t, heard,
		intent{"move", "sprint", EventDays{october(26), october(28)}},
		intent{"resize", "sprint", EventDays{october(19), october(22)}},
		intent{what: "open", id: "sprint"})
	s.key(KeyDismiss, 0)
	s.key(KeyNextPage, 0)
	at(Date{2026, time.November, 19})
	if g.Month() != (Date{2026, time.November, 1}) {
		t.Errorf("a page on shows %v", g.Month())
	}
}

func TestAMonthsEventsReachAssistiveTechnology(t *testing.T) {
	_, g, _ := newMonthStage(t, monthDiary(t))
	st := Describe(g)
	if st.Role != RoleCalendar || st.Name != "October 2026" || st.Description != "Wednesday, October 21, 2026, 8 events" {
		t.Errorf("the month reads %v %q %q", st.Role, st.Name, st.Description)
	}
	for _, k := range AppendAccessibleChildren(g, nil) {
		if d := Describe(k); d.Name == "Physio" && d.Description == "Thursday, October 8, 2026, 08:00 – 08:45" {
			return
		}
	}
	t.Error("the physio does not read")
}

// crowdedDiary has n events over October.
func crowdedDiary(tb testing.TB, n int) *diary {
	d := &diary{}
	for i := range n {
		day := i%31 + 1
		d.events = append(d.events, Event{ID: EventID(fmt.Sprint("e", i)), Title: fmt.Sprint("Event ", i), When: octoberAt(tb, day, "09:00", "10:00"), Color: diaryWork})
	}
	return d
}

func TestAMonthOfTwoThousandEventsReadsTheModelOnce(t *testing.T) {
	const crowd = 2000
	d := crowdedDiary(t, crowd)
	s, g, _ := newMonthStage(t, d)
	for range 12 {
		g.list.setOffset(g.list.offY + g.list.even.rowH/2)
		s.frame()
	}
	s.key(KeyDown, 0)
	if d.asked != 1 {
		t.Errorf("asked %d times, want once", d.asked)
	}
	g.ShowDay(Date{2030, time.May, 1})
	s.frame()
	if d.asked != 2 {
		t.Errorf("years on asked %d times, want once more", d.asked)
	}
}

func TestScrollingTheWeeksMovesPixels(t *testing.T) {
	g := NewMonthGrid(diaryText(t), diarySource(t, monthDiary(t)), october(21))
	const step = 24
	moves, painted := movedFrame(t, g, 980, 900, 120, func() { g.list.setOffset(g.list.offY + step) })
	if len(moves) != 1 || moves[0].DY != -step {
		t.Fatalf("moves %+v, want the weeks moved up by %d", moves, step)
	}
	if limit := 980 * step * 3 / 2; painted > limit {
		t.Errorf("repainted %d px, want the strip of at most %d", painted, limit)
	}
}

func TestAStepOfTheWeeksAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	g := NewMonthGrid(diaryText(t), diarySource(t, monthDiary(t)), october(21))
	r := render.Rect{W: 980, H: 900}
	y := 0
	requireNoAllocs(t, g, r, func() {
		y = 40 - y
		g.list.setOffset(g.list.lines.top(g.weekOf(october(1))) + y)
	})
}
