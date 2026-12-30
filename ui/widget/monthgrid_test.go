package widget

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/anim"
)

func newMonthStage(t *testing.T, d *diary) (*stage, *MonthGrid, *[]intent) {
	t.Helper()
	g := NewMonthGrid(diaryText(t), diarySource(t, d), october(21))
	heard := hearEdits(&g.dragDeck)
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

func TestAMonthWithoutItsNameGivesTheRoomToTheWeeks(t *testing.T) {
	s, g, _ := newMonthStage(t, &diary{})
	titled := g.list.view.Y
	var named []Date
	g.OnMonth = func(first Date) { named = append(named, first) }
	g.SetTitled(false)
	s.frame()
	if want := titled - atScale(monthTitleH); g.list.view.Y != want {
		t.Errorf("the weeks start at %d, want %d", g.list.view.Y, want)
	}
	g.ShowDay(october(1).AddMonths(1))
	s.frame()
	if want := (Date{2026, time.November, 1}); len(named) != 1 || named[0] != want {
		t.Errorf("heard %v, want %v", named, want)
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
	wednesday := dateSpan{october(21), october(21)}
	shown := 0
	for _, p := range week.pieces {
		if p.days.meets(wednesday) {
			shown++
		}
	}
	const all = 8
	i := slices.IndexFunc(week.more, func(m *eventMore) bool { return m.day == wednesday.first })
	if i < 0 || week.more[i].text != fmt.Sprintf("%d more", all-shown) {
		t.Fatalf("Wednesday shows %d of %d and leaves out %v", shown, all, week.more)
	}
	s.click(middle(week.more[i].Bounds()))
	s.click(middle(week.numberRect(daysBetween(week.first, wednesday.first))))
	day := intent{what: "day", when: EventDays{october(21), october(21)}}
	requireIntents(t, heard, day, day)
	if first := week.more[0].day; first == week.first {
		t.Errorf("Sunday, without events, leaves some out")
	}
}

// moreOn is what assistive technology reads of what day leaves out.
func moreOn(t *testing.T, view Widget, day string) Widget {
	t.Helper()
	for _, k := range AppendAccessibleChildren(view, nil) {
		if d := Describe(k); d.Role == RoleButton && d.Description == day && strings.HasSuffix(d.Name, " more") {
			return k
		}
	}
	return nil
}

func TestWhatAMonthLeavesOutIsPressedByAssistiveTechnology(t *testing.T) {
	_, g, heard := newMonthStage(t, monthDiary(t))
	more := moreOn(t, g, "Wednesday, October 21, 2026")
	if more == nil {
		t.Fatal("what Wednesday leaves out does not read")
	}
	more.(AccessibleActivator).AccessibleActivate()
	requireIntents(t, heard, intent{what: "day", when: EventDays{october(21), october(21)}})
	if moreOn(t, g, "Thursday, October 8, 2026") != nil {
		t.Error("a day with room for all leaves some out")
	}
	g.OnOpenDay = nil
	more.(AccessibleActivator).AccessibleActivate()
	requireIntents(t, heard)
}

func TestAWeekFillsTheRowsItHasRoomFor(t *testing.T) {
	s, g, _ := newMonthStage(t, monthDiary(t))
	for h := 400; h <= 1200; h += 7 {
		s.size.H = h
		s.frame()
		g.eachWeek(func(w *monthWeek) {
			used := w.Bounds().Y + atScale(monthDayH) + w.room*g.lineH()
			if left := w.Bounds().Y + w.Bounds().H - used; w.room > 1 && left < 0 || left >= g.lineH() {
				t.Fatalf("at %d high a week of %d lines leaves %d", h, w.room, left)
			}
			for _, k := range w.Children() {
				if b := boundsOf(k); w.room > 1 && b.Y+b.H > w.Bounds().Y+w.Bounds().H {
					t.Fatalf("at %d high %v reaches out of its week", h, b)
				}
			}
		})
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

func TestTheDayAtAPointOfAMonth(t *testing.T) {
	_, g, heard := newMonthStage(t, &diary{})
	r := g.weekUnder(Point{X: g.list.view.X + 1, Y: g.list.view.Y + 1}).Bounds()
	first := g.dayAt(Point{X: r.X + 1, Y: r.Y + 1})
	third := first.AddDays(2)
	if got := g.WhenAt(Point{X: g.bounds.X + g.bounds.W*5/14, Y: r.Y + r.H/2}); got != (EventDays{third, third}) || len(*heard) != 0 {
		t.Errorf("it is %v, want %v", got, third)
	}
}

func TestTheLinesOfAGridAreStyledOnTheirOwn(t *testing.T) {
	red := render.RGB(0xff, 0, 0)
	st, _, _ := newMonthStage(t, &diary{})
	painted := func() (n int) {
		data := paintTree(st.root, st.size.W, st.size.H)
		for at := 0; at < len(data); at += 4 {
			if render.ColorFromBytes(data[at:]) == red {
				n++
			}
		}
		return n
	}
	addCSS(t, `monthgrid .lines { color: #ff0000 }`, StylePriorityUser)
	if n := painted(); n > 0 {
		t.Errorf("lines take the colour of text: %d pixels", n)
	}
	addCSS(t, `monthgrid .lines { border-color: #ff0000 }`, StylePriorityUser)
	if n := painted(); n < st.size.W {
		t.Errorf("lines do not take their own colour: %d pixels", n)
	}
}

func TestTheWeeksOfAMonthHaveTheirNumbers(t *testing.T) {
	st, g, _ := newMonthStage(t, &diary{})
	without := string(paintTree(st.root, st.size.W, st.size.H))
	g.SetWeekNumbers(true)
	if string(paintTree(st.root, st.size.W, st.size.H)) == without {
		t.Error("the weeks have no numbers")
	}
	g.SetWeekNumbers(false)
	if string(paintTree(st.root, st.size.W, st.size.H)) != without {
		t.Error("without the numbers the weeks are not as they were")
	}
}
