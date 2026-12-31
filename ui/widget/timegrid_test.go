package widget

import (
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/anim"
)

// intent is one thing a view asked its owner for.
type intent struct {
	what string
	id   EventID
	when EventWhen
}

// hearIntents records what the view asks for.
func hearIntents(in *EventIntents) *[]intent {
	var heard []intent
	named := func(what string) func(EventID) {
		return func(id EventID) { heard = append(heard, intent{what: what, id: id}) }
	}
	in.OnOpen, in.OnDelete, in.OnToggle = named("open"), named("delete"), named("toggle")
	in.OnOpenDay = func(day Date) { heard = append(heard, intent{what: "day", when: EventDays{day, day}}) }
	return &heard
}

// hearEdits records what the view asks for, of its events' times too.
func hearEdits(d *dragDeck) *[]intent {
	heard := hearIntents(&d.EventIntents)
	placed := func(what string) func(EventID, EventWhen) {
		return func(id EventID, when EventWhen) { *heard = append(*heard, intent{what, id, when}) }
	}
	d.OnCreate = func(when EventWhen) { *heard = append(*heard, intent{what: "create", when: when}) }
	d.OnMove, d.OnResize, d.OnCopy = placed("move"), placed("resize"), placed("copy")
	return heard
}

func requireIntents(t *testing.T, got *[]intent, want ...intent) {
	t.Helper()
	same := func(a, b intent) bool {
		return a.what == b.what && a.id == b.id && (a.when == nil && b.when == nil || a.when != nil && b.when != nil && sameTime(a.when, b.when))
	}
	if !slices.EqualFunc(*got, want, same) {
		t.Errorf("asked for %v, want %v", *got, want)
	}
	*got = nil
}

// stage is a view in a frame, with the pointer and the keyboard on it.
type stage struct {
	t      *testing.T
	root   Widget
	router *Router
	size   render.Rect
	at     InputTime
}

func newStage(t *testing.T, clock *anim.Clock, root Widget, w, h int) *stage {
	t.Helper()
	arrangeTreeOn(t, clock, root, w, h)
	s := &stage{t: t, root: root, router: &Router{Root: root}, size: render.Rect{W: w, H: h}}
	if err := s.router.SetFocus(root); err != nil {
		t.Fatal(err)
	}
	CollectDamage(root)
	return s
}

func (s *stage) frame() {
	SizeWithin(s.root, Size{W: s.size.W, H: s.size.H})
	s.root.Arrange(s.size)
	CollectDamage(s.root)
}

func (s *stage) press(p Point, mods Mods) {
	s.at += InputTime(10 * time.Second)
	s.router.Move(p)
	s.router.Press(evdev.BTNLeft, p, mods, s.at)
}

func (s *stage) drag(p Point) {
	s.router.Move(p)
	s.frame()
}

func (s *stage) release(p Point) {
	s.router.Release(evdev.BTNLeft, p, s.at)
	s.frame()
}

func (s *stage) click(p Point) {
	s.press(p, 0)
	s.release(p)
}

func (s *stage) doubleClick(p Point) {
	s.click(p)
	s.router.Press(evdev.BTNLeft, p, 0, s.at)
	s.release(p)
}

func (s *stage) key(a KeyAction, mods Mods) {
	s.router.KeyAction(a, mods)
	s.frame()
}

func newGridStage(t *testing.T, d *diary, days int) (*stage, *TimeGrid, *[]intent) {
	t.Helper()
	g := newDiaryGrid(t, d, days)
	heard := hearEdits(&g.dragDeck)
	return newStage(t, stillClock(), g, 1000, 640), g, heard
}

func middle(r render.Rect) Point { return Point{X: r.X + r.W/2, Y: r.Y + r.H/2} }

type eventPlacer interface {
	EventBounds(id EventID) (render.Rect, bool)
}

func eventCenter(t *testing.T, d eventPlacer, id EventID) Point {
	t.Helper()
	r, ok := d.EventBounds(id)
	if !ok {
		t.Fatalf("%q shows nowhere", id)
	}
	return middle(r)
}

// pointAt is a point at a time of an October day on the grid.
func pointAt(g *TimeGrid, day, hour, minute int) Point {
	c := g.column(daysBetween(g.first, october(day)))
	return Point{X: c.x + c.w/2, Y: g.body.Bounds().Y + g.offsetOf(hour*hourMinutes+minute)}
}

func TestADraftIsDrawnAsItIsCalledAndWhereItIs(t *testing.T) {
	_, days, _ := newGridStage(t, &diary{}, 7)
	_, month, _ := newMonthStage(t, &diary{})
	noon := time.Date(2026, time.October, 21, 12, 0, 0, 0, days.zone)
	for name, deck := range map[string]*dragDeck{"a month": &month.dragDeck, "days": &days.dragDeck} {
		at := EventTimes{Start: noon, End: noon.Add(time.Hour)}
		for _, tc := range []struct {
			draft EventDraft
			title string
		}{
			{EventDraft{When: at}, "New event"},
			{EventDraft{Title: "The long walk", When: at}, "The long walk"},
			{EventDraft{Title: "The long walk", When: EventDays{october(22), october(22)}}, "The long walk"},
			{EventDraft{When: at}, "New event"},
		} {
			deck.SetDraft(tc.draft)
			if len(deck.ghosts) != 1 || deck.ghosts[0].view.event.Title != tc.title || deck.ghosts[0].view.when != tc.draft.When {
				t.Errorf("%s draws %+v as %+v", name, tc.draft, deck.ghosts)
			}
		}
		deck.SetDraft(EventDraft{})
		if _, drawn := deck.DraftBounds(); drawn || len(deck.ghosts) != 0 {
			t.Errorf("%s still draws %+v", name, deck.ghosts)
		}
	}
}

func TestDraggingEmptyTimeAsksForARange(t *testing.T) {
	s, g, heard := newGridStage(t, &diary{}, 7)
	from := pointAt(g, 20, 13, 7)
	for _, tc := range []struct {
		name string
		to   Point
		mods Mods
		want EventWhen
	}{
		{"down", pointAt(g, 20, 14, 28), 0, octoberAt(t, 20, "13:00", "14:30")},
		{"up", pointAt(g, 20, 11, 0), 0, octoberAt(t, 20, "11:00", "13:00")},
		{"with Shift", pointAt(g, 20, 14, 28), ModShift, octoberAt(t, 20, "13:05", "14:30")},
		{"over midnight", pointAt(g, 21, 11, 0), 0, EventTimes{octoberAt(t, 20, "13:00", "13:00").Start, octoberAt(t, 21, "11:00", "11:00").Start}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s.press(from, tc.mods)
			s.router.HoldMods(tc.mods)
			s.drag(tc.to)
			s.release(tc.to)
			requireIntents(t, heard, intent{what: "create", when: tc.want})
			if _, ok := g.DraftBounds(); !ok {
				t.Error("the range asked for is gone")
			}
			g.Refresh()
			if _, ok := g.DraftBounds(); ok {
				t.Error("the range asked for stays once the model answered")
			}
		})
	}
	lane := func(day int) Point { return Point{X: pointAt(g, day, 0, 0).X, Y: g.laneTop() + 4} }
	s.press(lane(22), 0)
	s.drag(lane(20))
	s.release(lane(20))
	requireIntents(t, heard, intent{what: "create", when: EventDays{october(20), october(22)}})
}

func TestDraggingAnEventPlacesIt(t *testing.T) {
	lane := func(g *TimeGrid, day int) Point { return Point{X: pointAt(g, day, 0, 0).X, Y: g.laneTop() + 4} }
	by := func(g *TimeGrid, id EventID, minutes int) Point {
		p := eventCenter(t, g, id)
		return Point{X: p.X, Y: p.Y + g.offsetOf(minutes)}
	}
	for _, tc := range []struct {
		name string
		id   EventID
		mods Mods
		to   func(g *TimeGrid) Point
		want []intent
	}{
		{"later", "gym", 0, func(g *TimeGrid) Point { return by(g, "gym", 62) }, []intent{{"move", "gym", octoberAt(t, 22, "13:30", "14:30")}}},
		{"later, finely", "gym", ModShift, func(g *TimeGrid) Point { return by(g, "gym", 65) }, []intent{{"move", "gym", octoberAt(t, 22, "13:35", "14:35")}}},
		{"another day", "gym", 0, func(g *TimeGrid) Point { return Point{X: pointAt(g, 20, 0, 0).X, Y: by(g, "gym", 0).Y} }, []intent{{"move", "gym", octoberAt(t, 20, "12:30", "13:30")}}},
		{"a copy", "gym", ModAlt, func(g *TimeGrid) Point { return by(g, "gym", 60) }, []intent{{"copy", "gym", octoberAt(t, 22, "13:30", "14:30")}}},
		{"to the lane", "gym", 0, func(g *TimeGrid) Point { return lane(g, 20) }, []intent{{"move", "gym", EventDays{october(20), october(20)}}}},
		{"back where it was", "gym", 0, func(g *TimeGrid) Point { return by(g, "gym", 5) }, nil},
		{"whole days along the lane", "sprint", 0, func(g *TimeGrid) Point {
			p := eventCenter(t, g, "sprint")
			return Point{X: p.X + g.column(1).w, Y: p.Y}
		}, []intent{{"move", "sprint", EventDays{october(20), october(22)}}}},
		{"out of the lane", "birthday", 0, func(g *TimeGrid) Point { return pointAt(g, 23, 12, 4) }, []intent{{"move", "birthday", octoberAt(t, 23, "12:00", "13:00")}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, g, heard := newGridStage(t, weekDiary(t), 7)
			g.SetLaneOpen(true)
			s.frame()
			from := eventCenter(t, g, tc.id)
			s.press(from, tc.mods)
			to := tc.to(g)
			s.drag(to)
			s.release(to)
			requireIntents(t, heard, tc.want...)
			if len(g.ghosts) != 0 {
				t.Error("the drag's ghost outlived it")
			}
		})
	}
}

func TestAltAndShiftCountWhileTheDragLasts(t *testing.T) {
	s, g, heard := newGridStage(t, weekDiary(t), 7)
	from := eventCenter(t, g, "gym")
	to := Point{X: from.X, Y: from.Y + g.offsetOf(60)}
	s.press(from, ModAlt)
	s.drag(to)
	s.router.HoldMods(0)
	s.release(to)
	requireIntents(t, heard, intent{"move", "gym", octoberAt(t, 22, "13:30", "14:30")})
}

func TestDraggingAnEdgeResizes(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   EventID
		from func(r render.Rect) Point
		by   func(g *TimeGrid) Point
		want intent
	}{
		{"the end", "gym", func(r render.Rect) Point { return Point{X: r.X + 20, Y: r.Y + r.H - 1} }, func(g *TimeGrid) Point { return Point{Y: g.offsetOf(60)} }, intent{"resize", "gym", octoberAt(t, 22, "12:30", "14:30")}},
		{"the start", "gym", func(r render.Rect) Point { return Point{X: r.X + 20, Y: r.Y + 1} }, func(g *TimeGrid) Point { return Point{Y: -g.offsetOf(60)} }, intent{"resize", "gym", octoberAt(t, 22, "11:30", "13:30")}},
		{"past the start", "gym", func(r render.Rect) Point { return Point{X: r.X + 20, Y: r.Y + r.H - 1} }, func(g *TimeGrid) Point { return Point{Y: -g.offsetOf(180)} }, intent{"resize", "gym", octoberAt(t, 22, "12:30", "12:45")}},
		{"the last day", "sprint", func(r render.Rect) Point { return Point{X: r.X + r.W - 1, Y: r.Y + 5} }, func(g *TimeGrid) Point { return Point{X: g.column(1).w} }, intent{"resize", "sprint", EventDays{october(19), october(22)}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, g, heard := newGridStage(t, weekDiary(t), 7)
			r, _ := g.EventBounds(tc.id)
			from, by := tc.from(r), tc.by(g)
			to := Point{X: from.X + by.X, Y: from.Y + by.Y}
			s.press(from, 0)
			s.drag(to)
			s.release(to)
			requireIntents(t, heard, tc.want)
		})
	}
}

func TestEscapePutsADraggedEventBack(t *testing.T) {
	for name, motion := range map[string]anim.Motion{"gliding": anim.MotionFull, "at once with reduced motion": anim.MotionReduced} {
		t.Run(name, func(t *testing.T) {
			c := pinAnimClock(t)
			c.clock.SetMotion(motion)
			g := newDiaryGrid(t, weekDiary(t), 7)
			heard := hearEdits(&g.dragDeck)
			s := newStage(t, c.clock, g, 1000, 640)
			from := eventCenter(t, g, "gym")
			to := Point{X: from.X - 200, Y: from.Y + 90}
			s.press(from, 0)
			s.drag(to)
			if len(g.ghosts) != 1 {
				t.Fatalf("the drag draws %d ghosts, want 1", len(g.ghosts))
			}
			s.key(KeyDismiss, 0)
			if gliding := len(g.ghosts) == 1; gliding != motion.Travels() {
				t.Errorf("the ghost glides back: %v", gliding)
			}
			c.tick(c.now().Add(time.Second))
			s.frame()
			s.drag(Point{X: to.X + 40, Y: to.Y})
			s.release(to)
			requireIntents(t, heard)
			if len(g.ghosts) != 0 {
				t.Error("the ghost stayed")
			}
			if !g.ConsumeEscape() || g.Selected() != "" {
				t.Error("the next Escape does not let the selection go")
			}
			if g.ConsumeEscape() {
				t.Error("Escape is taken with nothing to let go of")
			}
		})
	}
}

func TestAFixedEventStaysPut(t *testing.T) {
	d := &diary{events: []Event{{ID: "holiday", Title: "Closed", When: octoberAt(t, 21, "11:00", "13:00"), Fixed: true}}}
	s, g, heard := newGridStage(t, d, 7)
	from := eventCenter(t, g, "holiday")
	to := Point{X: from.X, Y: from.Y + 100}
	s.press(from, 0)
	s.drag(to)
	s.release(to)
	g.Select("holiday")
	s.key(KeyDown, ModAlt)
	s.key(KeyDelete, 0)
	requireIntents(t, heard)
	s.key(KeyEnter, 0)
	requireIntents(t, heard, intent{what: "open", id: "holiday"})
}

func TestADragAtTheEdgeScrollsTheHours(t *testing.T) {
	s, g, heard := newGridStage(t, weekDiary(t), 7)
	from := eventCenter(t, g, "gym")
	_, before := g.scroll.Offset()
	bottom := Point{X: from.X, Y: g.scroll.view.Y + g.scroll.view.H - 2}
	s.press(from, 0)
	for range 3 {
		s.drag(bottom)
	}
	if _, after := g.scroll.Offset(); after <= before {
		t.Fatalf("scrolled from %d to %d, want further down", before, after)
	}
	s.release(bottom)
	if len(*heard) != 1 || !(*heard)[0].when.(EventTimes).Start.After(octoberAt(t, 22, "18:00", "18:00").Start) {
		t.Errorf("asked for %v, want the gym moved to the evening scrolled to", *heard)
	}
}

func TestClicksSelectOpenAndCheckOff(t *testing.T) {
	s, g, heard := newGridStage(t, weekDiary(t), 7)
	s.click(eventCenter(t, g, "gym"))
	if g.Selected() != "gym" {
		t.Errorf("a click selects %q, want the gym", g.Selected())
	}
	requireIntents(t, heard)
	s.doubleClick(eventCenter(t, g, "gym"))
	requireIntents(t, heard, intent{what: "open", id: "gym"})
	parcel := g.views[eventPiece{"parcel", october(22), eventBlock, false}]
	s.click(middle(parcel.check.Shifted(parcel.Bounds().X, parcel.Bounds().Y)))
	requireIntents(t, heard, intent{what: "toggle", id: "parcel"})
	empty := pointAt(g, 24, 16, 10)
	s.click(empty)
	if g.Selected() != "" {
		t.Error("a click on empty time keeps the selection")
	}
	s.doubleClick(empty)
	requireIntents(t, heard, intent{what: "create", when: octoberAt(t, 24, "16:00", "17:00")})
	s.click(Point{X: empty.X, Y: g.Bounds().Y + 10})
	requireIntents(t, heard, intent{what: "day", when: EventDays{october(24), october(24)}})
}

func TestTheLaneFoldsAndGrows(t *testing.T) {
	s, g, _ := newGridStage(t, weekDiary(t), 7)
	folded := g.laneH
	if g.views[eventPiece{"birthday", october(21), eventBar, false}].Visible() {
		t.Fatal("a row past the fold shows")
	}
	s.click(middle(moreAt(g.more, middle(g.laneRect(dateSpan{october(21), october(21)}, timeGridLane-1))).Bounds()))
	if !g.LaneOpen() || g.laneH <= folded {
		t.Errorf("the lane is open %v, %d high, want it open past %d", g.LaneOpen(), g.laneH, folded)
	}
	if !g.views[eventPiece{"birthday", october(21), eventBar, false}].Visible() {
		t.Error("the open lane leaves the birthday out")
	}
	s.click(middle(g.fold.Bounds()))
	if g.LaneOpen() || g.laneH != folded {
		t.Errorf("the lane is open %v, %d high, want it folded at %d", g.LaneOpen(), g.laneH, folded)
	}
	_, few, _ := newGridStage(t, &diary{}, 7)
	if few.fold.Visible() || few.laneH >= folded {
		t.Error("an empty lane folds, or is as high as a full one")
	}
}

func TestWhatTheLaneLeavesOutIsPressedByAssistiveTechnology(t *testing.T) {
	s, g, heard := newGridStage(t, weekDiary(t), 7)
	const day = "Wednesday, October 21, 2026"
	more := moreOn(t, g, day)
	if more == nil {
		t.Fatal("what Wednesday leaves out does not read")
	}
	more.(AccessibleActivator).AccessibleActivate()
	s.frame()
	if !g.LaneOpen() || moreOn(t, g, day) != nil {
		t.Errorf("the lane is open %v, and what it left out still reads", g.LaneOpen())
	}
	requireIntents(t, heard)
}

func TestTheFoldedLaneShowsPartOfAnEventWhereItIsTheOnlyOneLeftOut(t *testing.T) {
	d := &diary{}
	for i, days := range []EventDays{{october(19), october(20)}, {october(19), october(20)}, {october(19), october(21)}, {october(19), october(19)}, {october(22), october(22)}, {october(23), october(23)}, {october(24), october(24)}, {october(25), october(25)}} {
		d.events = append(d.events, Event{ID: EventID(strconv.Itoa(i)), Title: strconv.Itoa(i), When: days})
	}
	s, g, _ := newGridStage(t, d, 7)
	if len(g.more) != 1 || g.more[0].day != october(19) || g.more[0].text != "2 more" {
		t.Fatalf("the lane leaves out %+v, want two on Monday", g.more)
	}
	last := slices.IndexFunc(g.lane, func(l laneEvent) bool { return l.shows == laneFolded })
	if last < 0 || g.lane[last].span != (dateSpan{october(20), october(20)}) || !g.lane[last].view.before {
		t.Fatalf("the lane shows %+v folded, want Tuesday of one", g.lane)
	}
	for _, l := range g.lane {
		if later := !l.span.first.Before(october(22)); later && !l.view.Visible() {
			t.Errorf("%v shows nothing of %q, which has the lane to itself", l.span.first, l.view.event.ID)
		}
	}
	g.SetLaneOpen(true)
	s.frame()
	if g.lane[last].view.Visible() {
		t.Error("the open lane shows an event in parts")
	}
}

func TestASecondZoneMovesTheEventsBesideItsHours(t *testing.T) {
	d := &diary{events: []Event{{ID: "standup", Title: "Standup", When: octoberAt(t, 21, "11:00", "12:00")}}}
	s, g, _ := newGridStage(t, d, 7)
	stood := func() render.Rect {
		t.Helper()
		r, ok := g.EventBounds("standup")
		if !ok {
			t.Fatal("the event shows nowhere")
		}
		return r
	}
	alone := stood()
	g.SetSecondZone(zoneOf(t, "Asia/Kolkata"))
	s.frame()
	if beside, c := stood(), g.column(daysBetween(g.first, october(21))); beside.X <= alone.X || beside.X < c.x || beside.X+beside.W > c.x+c.w {
		t.Errorf("the event stands at %v, was at %v, want it in its day's column from %d, %d wide", beside, alone, c.x, c.w)
	}
	g.SetSecondZone(nil)
	s.frame()
	if again := stood(); again != alone {
		t.Errorf("without the zone the event stands at %v, want %v", again, alone)
	}
}

func TestZoomKeepsTheTimeUnderThePointer(t *testing.T) {
	s, g, _ := newGridStage(t, weekDiary(t), 7)
	at := pointAt(g, 22, 14, 0)
	zoomed := 0.0
	g.OnZoom = func(h float64) { zoomed = h }
	s.router.Move(at)
	s.router.Axis(0, -2, ModCtrl)
	s.frame()
	if g.HourHeight() <= timeGridHour || zoomed != g.HourHeight() {
		t.Errorf("an hour is %v high, heard %v, want it higher", g.HourHeight(), zoomed)
	}
	if got := g.minuteAt(at.Y); max(got-14*60, 14*60-got) > 2 {
		t.Errorf("the pointer is over %d:%02d, want 14:00", got/60, got%60)
	}
	for range 40 {
		s.router.Axis(0, -1, ModCtrl)
	}
	if g.HourHeight() != timeGridHourMax {
		t.Errorf("zoomed in to %v, want it to stop at %v", g.HourHeight(), timeGridHourMax)
	}
	before := g.HourHeight()
	s.router.Axis(0, 1, 0)
	if g.HourHeight() != before {
		t.Error("the wheel alone zooms")
	}
}

func TestTheKeyboardWalksTimeAndEvents(t *testing.T) {
	s, g, heard := newGridStage(t, weekDiary(t), 7)
	slot := func(day, hour, minute int) slotTime { return slotTime{october(day), hour*60 + minute} }
	if g.cursor != slot(21, 10, 0) {
		t.Fatalf("the keyboard starts at %v, want this hour", g.cursor)
	}
	s.key(KeyDown, 0)
	s.key(KeyRight, 0)
	if g.cursor != slot(22, 10, 30) {
		t.Errorf("at %v, want Thursday 10:30", g.cursor)
	}
	s.key(KeyEnter, 0)
	requireIntents(t, heard, intent{what: "create", when: octoberAt(t, 22, "10:30", "11:30")})
	s.key(KeyDismiss, 0)
	s.key(KeyDown, ModShift)
	s.key(KeyDown, ModShift)
	s.key(KeyEnter, 0)
	requireIntents(t, heard, intent{what: "create", when: octoberAt(t, 22, "10:30", "11:00")})
	s.key(KeyDismiss, 0)

	s.key(KeyDown, ModCtrl)
	if g.Selected() != "gym" {
		t.Errorf("the next event is %q, want the gym", g.Selected())
	}
	s.key(KeyDown, ModCtrl)
	s.key(KeySpace, 0)
	requireIntents(t, heard, intent{what: "toggle", id: "parcel"})
	s.key(KeyUp, ModCtrl)
	s.key(KeyDown, ModAlt)
	s.key(KeyDown, ModAlt|ModShift)
	s.key(KeyLeft, ModAlt)
	s.key(KeyPriorPage, ModAlt)
	s.key(KeyDelete, 0)
	requireIntents(t, heard,
		intent{"move", "gym", octoberAt(t, 22, "12:45", "13:45")},
		intent{"resize", "gym", octoberAt(t, 22, "12:30", "13:45")},
		intent{"move", "gym", octoberAt(t, 21, "12:30", "13:30")},
		intent{"move", "gym", EventDays{october(22), october(22)}},
		intent{what: "delete", id: "gym"},
	)
	s.key(KeyDown, 0)
	if g.Selected() != "" || g.cursor.day != october(22) {
		t.Errorf("an arrow leaves %q selected at %v", g.Selected(), g.cursor)
	}
}

func TestWalkingPastTheLastDayMovesOn(t *testing.T) {
	s, g, _ := newGridStage(t, weekDiary(t), 7)
	var moved Date
	g.OnDays = func(first Date) { moved = first }
	for range 5 {
		s.key(KeyRight, 0)
	}
	if first, _ := g.Days(); first != october(26) || moved != first || g.cursor.day != october(26) {
		t.Errorf("shows from %v, heard %v, keyboard on %v, want the next week", first, moved, g.cursor.day)
	}
	s.key(KeyLeft, 0)
	if first, _ := g.Days(); first != october(19) {
		t.Errorf("shows from %v, want the week back", first)
	}
}

func TestPagesWithoutTheirWeekends(t *testing.T) {
	d := weekDiary(t)
	d.events = append(d.events, Event{ID: "saturday", Title: "Swim", When: octoberAt(t, 24, "09:00", "10:00")})
	s, g, _ := newGridStage(t, d, 5)
	g.SetDays(october(19), 5)
	g.SetStride(7)
	s.frame()
	g.cursor.day = october(23)
	s.key(KeyRight, 0)
	if first, days := g.Days(); first != october(26) || days != 5 || g.cursor.day != october(26) {
		t.Errorf("past Friday it shows %d days from %v, keyboard on %v", days, first, g.cursor.day)
	}
	s.key(KeyLeft, 0)
	if first, _ := g.Days(); first != october(19) || g.cursor.day != october(23) {
		t.Errorf("back past Monday it shows from %v, keyboard on %v", first, g.cursor.day)
	}
	g.ScrollPixels(300, 0)
	s.frame()
	if _, ok := g.EventBounds("saturday"); ok {
		t.Error("an event of the weekend shows between the pages")
	}
	if got := g.dayOf(5); got != october(26) {
		t.Errorf("after Friday comes %v", got)
	}
	if got := g.indexOf(october(16)); got != -1 {
		t.Errorf("the Friday before is in column %d", got)
	}
	g.ScrollEnd()
}

func TestOtherDaysKeepTheHourInSight(t *testing.T) {
	s, g, _ := newGridStage(t, weekDiary(t), 7)
	g.ShowTime(6 * 60)
	s.frame()
	_, before := g.scroll.Offset()
	g.SetDays(october(26), 7)
	s.frame()
	if _, after := g.scroll.Offset(); after != before {
		t.Errorf("scrolled to %d, want %d as before", after, before)
	}
}

func TestASwipeTurnsThePage(t *testing.T) {
	const frame = 16 * time.Millisecond
	for _, tc := range []struct {
		name  string
		days  int
		moves []Point
		// rests is whether the fingers rest before they lift.
		rests bool
		want  Date
	}{
		{"past the middle", 7, []Point{{X: 300}, {X: 300, Y: 20}}, true, october(26)},
		{"back past the middle", 7, []Point{{X: -300}, {X: -300}}, true, october(12)},
		{"short of the middle", 7, []Point{{X: 100}, {X: 100}}, true, october(19)},
		{"flicked", 7, []Point{{X: 20}, {X: 20}, {X: 20}}, false, october(26)},
		{"flicked back again", 7, []Point{{X: 500}, {X: -30}, {X: -30}, {X: -30}}, false, october(19)},
		{"by a day", 1, []Point{{X: 300}, {X: 300}}, true, october(22)},
		{"along the hours", 7, []Point{{X: 2, Y: 30}, {X: 600}}, true, october(19)},
	} {
		for name, motion := range map[string]anim.Motion{"full": anim.MotionFull, "reduced": anim.MotionReduced} {
			t.Run(tc.name+" with motion "+name, func(t *testing.T) {
				c := pinAnimClock(t)
				c.clock.SetMotion(motion)
				g := newDiaryGrid(t, monthDiary(t), tc.days)
				start, _ := g.Days()
				var heard []Date
				g.OnDays = func(first Date) { heard = append(heard, first) }
				s := newStage(t, c.clock, g, 1000, 640)
				s.router.Move(middle(g.scroll.view))
				for _, by := range tc.moves {
					s.router.AxisPixels(float64(by.X), float64(by.Y), 0)
					s.frame()
					c.tick(c.now().Add(frame))
				}
				if tc.rests {
					c.tick(c.now().Add(time.Second))
				}
				if first, _ := g.Days(); first != start || len(heard) != 0 {
					t.Fatalf("the page turned to %v with the fingers down", first)
				}
				turning := g.swipe.off != 0
				s.router.AxisEnd()
				if moving := g.swipe.around; moving != (turning && motion.Travels()) {
					t.Errorf("the days glide on: %v", moving)
				}
				c.tick(c.now().Add(time.Second))
				s.frame()
				if first, days := g.Days(); first != tc.want || days != tc.days || g.swipe.around || g.swipe.off != 0 {
					t.Errorf("settles on %d days from %v, %v px on, want %v", days, first, g.swipe.off, tc.want)
				}
				if turned := tc.want != start; turned != (len(heard) == 1) || turned && heard[0] != tc.want {
					t.Errorf("heard %v, want %v", heard, tc.want)
				}
			})
		}
	}
}

func TestDaysFollowTheFingersAndLandUnderAPress(t *testing.T) {
	c := pinAnimClock(t)
	g := newDiaryGrid(t, monthDiary(t), 7)
	s := newStage(t, c.clock, g, 1000, 640)
	before, _ := g.EventBounds("gym")
	s.router.Move(middle(g.scroll.view))
	s.router.AxisPixels(600, 0, 0)
	s.frame()
	if after, _ := g.EventBounds("gym"); after.X != before.X-600 {
		t.Errorf("the gym went from %d to %d, want 600 back", before.X, after.X)
	}
	if next, ok := g.EventBounds("sprint-42"); !ok || next.Intersect(g.Bounds()).Empty() {
		t.Error("the next week is out of sight")
	}
	s.router.AxisEnd()
	s.press(middle(g.scroll.view), 0)
	s.release(middle(g.scroll.view))
	if first, _ := g.Days(); first != october(26) || g.swipe.around || g.cursor.day.Before(first) {
		t.Errorf("a press on days still moving finds them from %v, the keyboard on %v", first, g.cursor.day)
	}
}

func TestTheModelIsAskedOnlyForAChange(t *testing.T) {
	d := weekDiary(t)
	s, g, _ := newGridStage(t, d, 7)
	asked := d.asked
	s.key(KeyDown, 0)
	g.SetHourHeight(80)
	g.SetLaneOpen(true)
	s.frame()
	s.click(eventCenter(t, g, "gym"))
	if d.asked != asked {
		t.Errorf("asked %d times more", d.asked-asked)
	}
	d.events = slices.DeleteFunc(d.events, func(e Event) bool { return e.ID == "gym" })
	g.Refresh()
	if _, ok := g.EventBounds("gym"); ok || g.Selected() != "" || d.asked != asked+1 {
		t.Errorf("after the gym went it shows %v, %q is selected, asked %d times", ok, g.Selected(), d.asked-asked)
	}
}

func TestTheLineOfNowFollowsTheClock(t *testing.T) {
	c := pinAnimClock(t)
	now := diaryNow(t)
	src := diarySource(t, weekDiary(t))
	src.Now = func() time.Time { return now }
	g := NewTimeGrid(diaryText(t), src, october(19), 7)
	s := newStage(t, c.clock, g, 1000, 640)
	_, before, _ := g.body.nowAt()
	past := func() bool { return g.views[eventPiece{"call", october(21), eventBlock, false}].past }
	if past() {
		t.Fatal("a call still to come is past")
	}
	now = now.Add(45 * time.Minute)
	c.tick(c.now().Add(time.Minute))
	s.root.Arrange(s.size)
	if _, after, _ := g.body.nowAt(); after-before != g.offsetOf(45) {
		t.Errorf("the line moved by %d, want %d", after-before, g.offsetOf(45))
	}
	if !past() {
		t.Error("the call is over and not past")
	}
	rects, _ := CollectDamage(g)
	if area := DamageArea(rects); area == 0 || area > 1000*640/4 {
		t.Errorf("a minute owes %d px, want the line and what it passed", area)
	}
}

func TestAnHourGivesWayToTheTimeOfNowNextToIt(t *testing.T) {
	g := newDiaryGrid(t, weekDiary(t), weekDays)
	arrangeTree(t, g, 1000, 640)
	line := g.body.now.LineHeight()
	for _, tc := range []struct {
		apart int
		gives bool
	}{{0, true}, {line, true}, {-line, true}, {line + atScale(nowLabelGap), false}, {-2 * line, false}} {
		if got := g.body.nowCovers(500+tc.apart, 500); got != tc.gives {
			t.Errorf("an hour %d px from now gives way: %v, want %v", tc.apart, got, tc.gives)
		}
	}
}

func TestAGridsEventsReachAssistiveTechnology(t *testing.T) {
	s, g, heard := newGridStage(t, weekDiary(t), 7)
	kids := AppendAccessibleChildren(g, nil)
	find := func(name string) Widget {
		for _, k := range kids {
			if Describe(k).Name == name {
				return k
			}
		}
		t.Fatalf("nothing is named %q", name)
		return nil
	}
	course := Describe(find("Accessibility course"))
	if want := "Wednesday, October 21, 2026, 13:00 – 15:30, Online, tentative"; course.Role != RoleListItem || course.Description != want {
		t.Errorf("the course reads %v %q, want %q", course.Role, course.Description, want)
	}
	parcel := find("Collect the parcel")
	if st := Describe(parcel); st.Role != RoleCheckBox || st.Checked {
		t.Errorf("the parcel reads %+v, want an open check box", st)
	}
	parcel.(AccessibleActivator).AccessibleActivate()
	requireIntents(t, heard, intent{what: "toggle", id: "parcel"})
	s.key(KeyDown, ModCtrl)
	if got := AccessibleFocusOf(g); Describe(got).Name != "Interview" && !Describe(got).Selected {
		t.Errorf("the focus reads %+v, want the selected event", Describe(got))
	}
}

func TestScrollingTheHoursMovesPixels(t *testing.T) {
	g := newDiaryGrid(t, weekDiary(t), 7)
	root := NewBox(Column, 0, 0).Append(g, true)
	g.scroll.ShowBars = false
	const step = 24
	moves, painted := movedFrame(t, root, 1000, 640, 120, func() {
		_, y := g.scroll.Offset()
		g.scroll.SetOffset(0, y+step)
	})
	if len(moves) != 1 || moves[0].DY != -step {
		t.Fatalf("moves %+v, want the hours moved up by %d", moves, step)
	}
	if limit := 1000 * step; painted > limit {
		t.Errorf("repainted %d px, want the strip of at most %d", painted, limit)
	}
}

func TestAStepOfTheHoursAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	g := newDiaryGrid(t, weekDiary(t), 7)
	y := 100
	requireNoAllocs(t, g, render.Rect{W: 1000, H: 640}, func() {
		y = 300 - y
		g.scroll.SetOffset(0, y)
	})
}

// requireNoAllocs fails where a frame of root at r after change, painted
// often enough to have settled, allocates.
func requireNoAllocs(t *testing.T, root Widget, r render.Rect, change func()) {
	t.Helper()
	SizeWithin(root, Size{W: r.W, H: r.H})
	root.Arrange(r)
	cv := render.New(make([]byte, render.Stride(r.W)*r.H), render.Stride(r.W), r.W, r.H)
	var damage DamageCollector
	step := func() {
		change()
		root.Arrange(r)
		damage.CollectFrame(root)
		PaintRoot(cv, root)
	}
	for range 20 {
		step()
	}
	if allocs := testbuild.AllocsPerRun(50, step); allocs > 0 {
		t.Errorf("a step allocates %v, want none", allocs)
	}
}

func TestTheLineOfNowGoesAroundTheTextOfEvents(t *testing.T) {
	g := newDiaryGrid(t, weekDiary(t), 1)
	g.SetHourHeight(84)
	size := render.Rect{W: 520, H: 560}
	SizeWithin(g, Size{W: size.W, H: size.H})
	g.Arrange(size)
	stride := render.Stride(size.W)
	data := make([]byte, stride*size.H)
	PaintRoot(render.New(data, stride, size.W, size.H), g)
	line, ok := g.body.nowLine()
	review := g.views[eventPiece{"review", october(21), eventBlock, false}]
	if !ok || line.Intersect(review.Bounds()).Empty() {
		t.Fatalf("the line of now at %v does not cross the review at %v", line, review.Bounds())
	}
	drawn := func(x int) bool { return pixel(data, stride, x, line.Y) == g.body.nowInk() }
	crossed := 0
	for _, l := range review.lines {
		box := l.box().Shifted(review.Bounds().X, review.Bounds().Y)
		if box.Intersect(line).Empty() {
			continue
		}
		crossed++
		for x := box.X; x < box.X+box.W; x++ {
			if drawn(x) {
				t.Fatalf("the line crosses the text at %d", x)
			}
		}
		if !drawn(box.X + box.W + atScale(eventPadX)) {
			t.Error("the line stops after the text")
		}
	}
	if crossed == 0 {
		t.Fatal("no text lies where the line of now is")
	}
}

func TestTheTimeAtAPoint(t *testing.T) {
	_, g, heard := newGridStage(t, &diary{}, 7)
	lane := Point{X: pointAt(g, 22, 0, 0).X, Y: g.laneTop() + 4}
	for _, tc := range []struct {
		name string
		at   Point
		want EventWhen
	}{
		{"in the hours", pointAt(g, 20, 13, 7), octoberAt(t, 20, "13:00", "14:00")},
		{"in the lane", lane, EventDays{october(22), october(22)}},
		{"on the name of a day", Point{X: lane.X, Y: g.bounds.Y + 2}, EventDays{october(22), october(22)}},
	} {
		if got := g.WhenAt(tc.at); fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
	if len(*heard) != 0 {
		t.Errorf("asking where a point is asked for %v", *heard)
	}
}

func TestAZoomLeavesTheSizeTheGridAsksFor(t *testing.T) {
	s, g, _ := newGridStage(t, &diary{}, 1)
	s.frame()
	want := g.Measure(Column, -1)
	for name, zoom := range map[string]func(){
		"by hand": func() { g.SetHourHeight(timeGridHourMax) }, "to the hours of a day": func() { g.ShowHours(7, 19) },
	} {
		zoom()
		s.frame()
		if g.HourHeight() == timeGridHour {
			t.Errorf("%s: the grid did not zoom", name)
		}
		g.InvalidateLayout()
		if got := g.Measure(Column, -1); got != want {
			t.Errorf("%s: the grid asks for %v, want %v", name, got, want)
		}
	}
}

func TestTheHoursAskedForFillTheView(t *testing.T) {
	s, g, _ := newGridStage(t, &diary{}, 1)
	for _, tc := range []struct{ from, to, first, last int }{{7, 19, 7, 19}, {0, 24, 0, 24}, {22, 40, 21, 24}} {
		g.ShowHours(tc.from, tc.to)
		s.frame()
		view, margin := g.scroll.view, atScale(timeGridGutter)
		if first, last := g.minuteAt(view.Y+margin+1), g.minuteAt(view.Y+view.H-margin-1); first/hourMinutes != tc.first || (last+hourMinutes-1)/hourMinutes != tc.last {
			t.Errorf("%d to %d shows from minute %d to %d", tc.from, tc.to, first, last)
		}
	}
	g.SetHourHeight(100)
	s.frame()
	if g.HourHeight() != 100 {
		t.Error("the hours keep to the view once they are zoomed")
	}
}

func TestTheHoursOutsideWorkAreTinted(t *testing.T) {
	st, g, _ := newGridStage(t, &diary{}, weekDays)
	red := render.RGB(0xff, 0, 0)
	addCSS(t, `timegrid .weekend, timegrid .off-hours { background-color: #ff0000 }`, StylePriorityUser)
	tinted := func(day, hour int) bool {
		at := pointAt(g, day, hour, 20)
		data := paintTree(st.root, st.size.W, st.size.H)
		return render.ColorFromBytes(data[4*(at.Y*st.size.W+at.X):]) == red
	}
	g.ShowTime(8 * hourMinutes)
	st.frame()
	weekday, weekend := 0, 0
	for day := range weekDays {
		d := g.first.AddDays(day)
		if d.IsWeekend() {
			weekend = d.Day
		} else {
			weekday = d.Day
		}
	}
	for _, c := range []struct {
		from, to             int
		early, noon, evening bool
	}{
		{0, dayMinutes, false, false, false},
		{9 * hourMinutes, 17 * hourMinutes, true, false, true},
		{0, 17 * hourMinutes, false, false, true},
		{0, dayMinutes, false, false, false},
	} {
		g.SetWorkHours(c.from, c.to)
		if tinted(weekday, 8) != c.early || tinted(weekday, 12) != c.noon || tinted(weekday, 18) != c.evening {
			t.Errorf("with work from %d to %d 8, 12 and 18 are tinted: %v, %v, %v", c.from, c.to, tinted(weekday, 8), tinted(weekday, 12), tinted(weekday, 18))
		}
		if !tinted(weekend, 12) {
			t.Errorf("with work from %d to %d the weekend is not tinted", c.from, c.to)
		}
	}
}
