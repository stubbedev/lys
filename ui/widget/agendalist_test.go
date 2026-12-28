package widget

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
)

func newAgendaStage(t *testing.T, d *diary) (*stage, *AgendaList, *[]intent) {
	t.Helper()
	a := NewAgendaList(diaryText(t), diarySource(t, d), october(1), 45)
	heard := hearIntents(&a.EventIntents)
	return newStage(t, stillClock(), a, 480, 400), a, heard
}

func TestAnAgendaListsDaysWithEventsAndToday(t *testing.T) {
	d := &diary{events: []Event{
		{ID: "a", Title: "A", When: octoberAt(t, 19, "09:00", "10:00")},
		{ID: "b", Title: "B", When: EventDays{october(19), october(20)}},
		{ID: "out", Title: "Out", When: EventDays{Date{2026, time.December, 24}, Date{2026, time.December, 24}}},
	}}
	_, a, _ := newAgendaStage(t, d)
	want := []struct {
		day Date
		id  EventID
	}{{october(19), ""}, {october(19), "b"}, {october(19), "a"}, {october(20), ""}, {october(20), "b"}, {october(21), ""}}
	if len(a.items) != len(want) {
		t.Fatalf("lists %d rows, want %d: %+v", len(a.items), len(want), a.items)
	}
	for i, w := range want {
		if got := a.items[i]; got.day != w.day || got.event.ID != w.id || got.head != (w.id == "") {
			t.Errorf("row %d is %+v, want %+v", i, got, w)
		}
	}
	if !a.isEmpty(october(21)) || a.isEmpty(october(20)) {
		t.Error("only today is without events")
	}
	_, none, _ := newAgendaStage(t, &diary{})
	none.SetDays(october(25), 3)
	if none.Len() != 0 {
		t.Errorf("days without events list %d rows", none.Len())
	}
	none.Arrange(none.Bounds())
	if none.stuck.Visible() {
		t.Error("a day is named with none listed")
	}
}

func TestTheDaysNameSticksUntilTheNextPushesIt(t *testing.T) {
	s, a, _ := newAgendaStage(t, monthDiary(t))
	if a.stuck.day != october(21) || a.stuck.name != "Today" || a.stuck.Bounds().Y != a.list.view.Y {
		t.Fatalf("opens with %v %q at %d", a.stuck.day, a.stuck.name, a.stuck.Bounds().Y)
	}
	a.list.setOffset(a.list.offY + 90)
	s.frame()
	if a.stuck.day != october(21) || a.stuck.Bounds().Y != a.list.view.Y {
		t.Errorf("among today's events the top names %v at %d", a.stuck.day, a.stuck.Bounds().Y)
	}
	next := a.headFrom(october(22))
	a.list.place(next, a.stuckH()-10)
	s.frame()
	if a.stuck.day != october(21) || a.stuck.Bounds().Y != a.list.view.Y-10 {
		t.Errorf("tomorrow coming leaves %v at %d, want today pushed up by 10", a.stuck.day, a.stuck.Bounds().Y)
	}
	a.list.place(next, 0)
	s.frame()
	if a.stuck.day != october(22) || a.stuck.Bounds().Y != a.list.view.Y {
		t.Errorf("tomorrow at the top names %v at %d", a.stuck.day, a.stuck.Bounds().Y)
	}
}

func TestAnAgendasPointerAndKeyboard(t *testing.T) {
	s, a, heard := newAgendaStage(t, weekDiary(t))
	s.click(middle(a.stuck.Bounds()))
	requireIntents(t, heard, intent{what: "day", when: EventDays{october(21), october(21)}})
	s.key(KeyDown, 0)
	first := a.Selected()
	if e, _ := a.find(first); eventDays(e.When, a.zone).first != october(21) {
		t.Errorf("Down selects %q, want today's first", first)
	}
	for range 12 {
		s.key(KeyDown, 0)
		if !a.clear(a.accessibleFocus().(*eventView)) {
			t.Fatalf("%q is selected out of sight", a.Selected())
		}
	}
	s.key(KeyHome, 0)
	if a.Selected() != a.events[0].ID || !a.clear(a.accessibleFocus().(*eventView)) {
		t.Errorf("Home selects %q", a.Selected())
	}
	before := a.list.offY
	s.key(KeyNextPage, 0)
	if a.list.offY <= before || !a.clear(a.accessibleFocus().(*eventView)) {
		t.Error("a page on stays, or selects nothing in sight")
	}
	a.Select("bins")
	s.key(KeySpace, 0)
	s.key(KeyEnter, 0)
	s.key(KeyDelete, 0)
	requireIntents(t, heard, intent{what: "toggle", id: "bins"}, intent{what: "open", id: "bins"}, intent{what: "delete", id: "bins"})
	s.key(KeyDismiss, 0)
	if a.Selected() != "" {
		t.Error("Escape keeps the selection")
	}
	a.ShowDay(october(23))
	s.frame()
	s.doubleClick(eventCenter(t, a, "leave"))
	if a.Selected() != "leave" {
		t.Errorf("a click selects %q", a.Selected())
	}
	requireIntents(t, heard, intent{what: "open", id: "leave"})
}

func TestAnAgendaKeepsItsPlaceAsEventsChange(t *testing.T) {
	d := monthDiary(t)
	s, a, _ := newAgendaStage(t, d)
	a.list.place(a.headFrom(october(23)), -30)
	s.frame()
	d.events = append(d.events, Event{ID: "early", Title: "Early", When: octoberAt(t, 2, "08:00", "09:00")})
	a.Refresh()
	s.frame()
	if day, into := a.top(); day != october(23) || into != 30 {
		t.Errorf("the top is %d into %v, want 30 into October 23", into, day)
	}
}

func TestAnAgendaReachesAssistiveTechnology(t *testing.T) {
	_, a, _ := newAgendaStage(t, weekDiary(t))
	kids := AppendAccessibleChildren(a, nil)
	head, first := Describe(kids[0]), Describe(kids[1])
	if head.Role != RoleHeading || head.Level != 2 || head.Name != "Today, October 21, 2026" {
		t.Errorf("the day reads %+v", head)
	}
	if first.Role != RoleListItem && first.Role != RoleCheckBox {
		t.Errorf("the first event reads %+v", first)
	}
}

func TestScrollingAnAgendaMovesPixels(t *testing.T) {
	a := NewAgendaList(diaryText(t), diarySource(t, monthDiary(t)), october(1), 45)
	const step = 12
	moves, painted := movedFrame(t, a, 480, 600, 120, func() { a.list.setOffset(a.list.offY + step) })
	if len(moves) != 1 || moves[0].DY != -step {
		t.Fatalf("moves %+v, want the rows moved up by %d", moves, step)
	}
	if limit := 480 * (step + 2*a.stuckH()) * 3 / 2; painted > limit {
		t.Errorf("repainted %d px, want the strip and the day's name, at most %d", painted, limit)
	}
}

func TestAStepOfAnAgendaAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	a := NewAgendaList(diaryText(t), diarySource(t, monthDiary(t)), october(1), 45)
	y := 0
	requireNoAllocs(t, a, render.Rect{W: 480, H: 600}, func() {
		y = 30 - y
		a.list.place(a.headFrom(october(21)), -y)
	})
}
