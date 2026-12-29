package widget

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
)

func newAgendaStage(t *testing.T, d *diary) (*stage, *AgendaList, *[]intent) {
	t.Helper()
	a := NewAgendaList(diaryText(t), diarySource(t, d), october(21))
	heard := hearIntents(&a.EventIntents)
	return newStage(t, stillClock(), a, 480, 400), a, heard
}

func TestAnAgendaListsDaysWithEventsAndToday(t *testing.T) {
	christmas := Date{2026, time.December, 24}
	d := &diary{events: []Event{
		{ID: "a", Title: "A", When: octoberAt(t, 19, "09:00", "10:00")},
		{ID: "b", Title: "B", When: EventDays{october(19), october(20)}},
		{ID: "out", Title: "Out", When: EventDays{christmas, christmas}},
	}}
	_, a, _ := newAgendaStage(t, d)
	want := []struct {
		day Date
		id  EventID
	}{{october(19), ""}, {october(19), "b"}, {october(19), "a"}, {october(20), ""}, {october(20), "b"}, {october(21), ""}, {christmas, ""}, {christmas, "out"}}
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
}

// fridays is a model with an event every Friday there ever was, noting the
// days it is asked for.
type fridays struct{ asked []dateSpan }

func (f *fridays) Events(first, last Date) []Event {
	f.asked = append(f.asked, dateSpan{first, last})
	var events []Event
	for day := first.WeekStart(time.Friday); !last.Before(day); day = day.AddDays(weekDays) {
		events = append(events, Event{ID: EventID(day.String()), Title: "Friday bar", When: EventDays{day, day}})
	}
	return events
}

func TestAnAgendaScrollsOnWithoutEnd(t *testing.T) {
	for name, tc := range map[string]struct {
		way     int
		reaches func(top Date) bool
	}{
		"to what comes next": {1, func(top Date) bool { return top.Year >= 2029 }},
		"back":               {-1, func(top Date) bool { return top.Year <= 2023 }},
	} {
		t.Run(name, func(t *testing.T) {
			model := &fridays{}
			src := diarySource(t, &diary{})
			src.Model = model
			a := NewAgendaList(diaryText(t), src, october(21))
			s := newStage(t, stillClock(), a, 480, 400)
			top, _ := a.top()
			if top != october(21) {
				t.Fatalf("opens at %v, want today", top)
			}
			for range 400 {
				was, into := a.top()
				moved := a.list.lines.top(a.headFrom(was)) + into + tc.way*150
				a.list.setOffset(moved)
				before, at := a.top()
				s.frame()
				if after, still := a.top(); after != before || still != at {
					t.Fatalf("asking for more moved the top from %d into %v to %d into %v", at, before, still, after)
				}
				if daysBetween(was, before)*tc.way < 0 {
					t.Fatalf("a step from %v goes to %v", was, before)
				}
				top = before
			}
			if !tc.reaches(top) {
				t.Errorf("four hundred steps reach %v", top)
			}
			for i, at := range a.heads[1:] {
				last := a.items[a.heads[i]].day
				if day := a.items[at].day; day != october(21) && last != october(21) && daysBetween(last, day) != weekDays {
					t.Fatalf("%v follows %v", day, last)
				}
			}
			for i, x := range model.asked {
				for _, y := range model.asked[:i] {
					if x.meets(y) {
						t.Fatalf("asked for %v and %v", y, x)
					}
				}
			}
			if !slices.IsSortedFunc(a.events, func(x, y Event) int { return compareEvents(x, y, a.zone) }) {
				t.Error("the events are out of order")
			}
			model.asked = nil
			a.Refresh()
			s.frame()
			if after, _ := a.top(); after != top {
				t.Errorf("a change takes the top from %v to %v", top, after)
			}
			again := 0
			for _, span := range model.asked {
				again += daysBetween(span.first, span.last) + 1
			}
			if again > 6*agendaAsk {
				t.Errorf("a change asks for %d days again, want those around the view", again)
			}
		})
	}
}

func TestAnAgendaLooksPastYearsWithoutEvents(t *testing.T) {
	far := Date{2041, time.May, 2}
	d := &diary{events: []Event{{ID: "far", Title: "Reunion", When: EventDays{far, far}}}}
	s, a, _ := newAgendaStage(t, d)
	if first, last := a.items[0].day, a.items[len(a.items)-1].day; first != october(21) || last != far {
		t.Errorf("lists from %v to %v, want today and the reunion", first, last)
	}
	if d.asked > 24 {
		t.Errorf("asked %d times for years without events", d.asked)
	}
	s.key(KeyDown, 0)
	if a.Selected() != "far" {
		t.Errorf("Down selects %q, want the reunion", a.Selected())
	}
	asked := d.asked
	s.key(KeyUp, 0)
	s.frame()
	if d.asked != asked {
		t.Errorf("asked %d times more past the ends of the calendar", d.asked-asked)
	}
}

func TestAnAgendaShowsADayItHasNotAskedFor(t *testing.T) {
	model := &fridays{}
	src := diarySource(t, &diary{})
	src.Model = model
	a := NewAgendaList(diaryText(t), src, october(21))
	s := newStage(t, stillClock(), a, 480, 400)
	a.ShowDay(Date{2035, time.March, 1})
	s.frame()
	if top, into := a.top(); top != (Date{2035, time.March, 2}) || into != 0 {
		t.Errorf("shows %d into %v, want the Friday from March 1 on", into, top)
	}
	s.key(KeyHome, 0)
	if top, _ := a.top(); top != october(21) {
		t.Errorf("Home shows %v, want today", top)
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
	if a.Selected() != "" || a.stuck.day != october(21) {
		t.Errorf("Home selects %q under %v, want today at the top", a.Selected(), a.stuck.day)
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
	a := NewAgendaList(diaryText(t), diarySource(t, monthDiary(t)), october(21))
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
	a := NewAgendaList(diaryText(t), diarySource(t, monthDiary(t)), october(21))
	y := 0
	requireNoAllocs(t, a, render.Rect{W: 480, H: 600}, func() {
		y = 30 - y
		a.list.place(a.headFrom(october(21)), -y)
	})
}
