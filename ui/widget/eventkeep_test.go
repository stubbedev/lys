package widget

import (
	"bytes"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
)

// eventViewer is a view of events as its tests see it.
type eventViewer interface {
	deckHost
	Refresh()
}

// diaryChanges are what may become of a diary between two Refreshes.
var diaryChanges = map[string]func(t *testing.T, d *diary){
	"nothing":                     func(*testing.T, *diary) {},
	"an event is renamed":         func(_ *testing.T, d *diary) { d.event("gym").Title = "Swimming" },
	"an event of days is renamed": func(_ *testing.T, d *diary) { d.event("leave").Title = "Holiday" },
	"an event moves": func(t *testing.T, d *diary) {
		d.event("gym").When = octoberAt(t, 24, "15:00", "16:30")
	},
	"an event of a day is one of three": func(_ *testing.T, d *diary) {
		d.event("birthday").When = EventDays{october(20), october(22)}
	},
	"an event gets a detail": func(_ *testing.T, d *diary) { d.event("interview").Detail = "Room 4" },
	"a task is checked off":  func(_ *testing.T, d *diary) { d.event("tax").Todo = TodoDone },
	"an event comes": func(t *testing.T, d *diary) {
		d.events = append(d.events, Event{ID: "new", Title: "New", When: octoberAt(t, 25, "10:00", "11:00")})
	},
	"an event of days comes": func(_ *testing.T, d *diary) {
		d.events = append(d.events, Event{ID: "new", Title: "New", When: EventDays{october(20), october(24)}})
	},
	"an event goes":         func(_ *testing.T, d *diary) { d.drop("course") },
	"an event of days goes": func(_ *testing.T, d *diary) { d.drop("leave") },
	"today's all go": func(_ *testing.T, d *diary) {
		d.drop("birthday", "tax", "visit", "sprint", "standup-wed", "review", "call", "course")
	},
	"all go": func(_ *testing.T, d *diary) { d.events = nil },
}

func (d *diary) event(id EventID) *Event {
	return &d.events[slices.IndexFunc(d.events, func(e Event) bool { return e.ID == id })]
}

func (d *diary) drop(ids ...EventID) {
	d.events = slices.DeleteFunc(d.events, func(e Event) bool { return slices.Contains(ids, e.ID) })
}

// diaryViewers are the views of events, by name.
var diaryViewers = map[string]func(t *testing.T, d *diary) eventViewer{
	"grid": func(t *testing.T, d *diary) eventViewer { return newDiaryGrid(t, d, weekDays) },
	"month": func(t *testing.T, d *diary) eventViewer {
		return NewMonthGrid(diaryText(t), diarySource(t, d), october(21))
	},
	"agenda": func(t *testing.T, d *diary) eventViewer {
		return NewAgendaList(diaryText(t), diarySource(t, d), october(21))
	},
}

// eventScene is a view of events of a diary, painted as its window paints it.
type eventScene struct {
	view eventViewer
	data []byte
	cv   *render.Canvas
}

const eventSceneW, eventSceneH = 1000, 640

func newEventScene(t *testing.T, name string, d *diary) *eventScene {
	t.Helper()
	data := make([]byte, render.Stride(eventSceneW)*eventSceneH)
	s := &eventScene{diaryViewers[name](t, d), data, render.New(data, render.Stride(eventSceneW), eventSceneW, eventSceneH)}
	t.Cleanup(Host(s.view, stillClock()))
	s.paint(render.Rect{W: eventSceneW, H: eventSceneH})
	return s
}

// paint draws a frame, stale with what the view owes, and is what it owed.
func (s *eventScene) paint(stale render.Rect) []render.Rect {
	var owed []render.Rect
	for range 3 {
		_, rects := paintFrame(s.cv, s.view, eventSceneW, eventSceneH, Current().Bg, stale)
		owed, stale = append(owed, rects...), render.Rect{}
	}
	return owed
}

// views are the views of the pieces of the events ids do not name.
func (s *eventScene) views(ids ...EventID) []*eventView {
	return slices.DeleteFunc(s.view.pieces(), func(v *eventView) bool { return slices.Contains(ids, v.event.ID) })
}

func TestRefreshedEventsShowAsInANewView(t *testing.T) {
	for name := range diaryViewers {
		for change, apply := range diaryChanges {
			t.Run(name+"/"+change, func(t *testing.T) {
				d := weekDiary(t)
				s := newEventScene(t, name, d)
				before := slices.Clone(s.data)
				d.events = slices.Clone(d.events)
				apply(t, d)
				s.view.Refresh()
				s.paint(render.Rect{})
				if !bytes.Equal(s.data, newEventScene(t, name, d).data) {
					t.Error("it shows other than a new view of the same events")
				}
				if back := weekDiary(t); !bytes.Equal(s.data, before) {
					d.events = back.events
					s.view.Refresh()
					s.paint(render.Rect{})
					if !bytes.Equal(s.data, before) {
						t.Error("changed back, it shows other than before")
					}
				}
			})
		}
	}
}

func TestRefreshedEventsThatStayedCostNothing(t *testing.T) {
	for name := range diaryViewers {
		t.Run(name, func(t *testing.T) {
			d := weekDiary(t)
			s := newEventScene(t, name, d)
			c := &setterCall{rig: setterRig{s.view, s.view}}
			settleSetters(s.view)
			idle := c.cost(func() {})
			for _, again := range [][]Event{slices.Clone(d.events), weekDiary(t).events} {
				d.events = again
				if cost := c.cost(s.view.Refresh).since(idle); cost != (setterFrame{}) {
					t.Errorf("the events it has cost %+v, want nothing", cost)
				}
			}
			d.event("standup-wed").Title = "Stand-up, moved online"
			if cost := c.cost(s.view.Refresh).since(idle); cost == (setterFrame{}) {
				t.Error("another title costs nothing")
			}
		})
	}
}

func TestOnlyTheEventsThatChangedShowAgain(t *testing.T) {
	for name := range diaryViewers {
		for change, id := range map[string]EventID{
			"an event is renamed":         "gym",
			"an event of days is renamed": "leave",
			"an event comes":              "new",
		} {
			t.Run(name+"/"+change, func(t *testing.T) {
				d := weekDiary(t)
				s := newEventScene(t, name, d)
				before := s.views(id)
				d.events = slices.Clone(d.events)
				diaryChanges[change](t, d)
				s.view.Refresh()
				owed := s.paint(render.Rect{})
				if !slices.Equal(before, s.views(id)) {
					t.Error("the events that stayed have other views")
				}
				if id == "new" {
					return
				}
				var pieces []render.Rect
				for _, v := range s.view.pieces() {
					if v.event.ID == id {
						pieces = append(pieces, v.Bounds())
					}
				}
				got, want := render.UnionAll(owed), render.UnionAll(pieces)
				if got.Empty() != want.Empty() || got.Intersect(want) != got {
					t.Errorf("it draws %v again, want the event at %v alone", got, want)
				}
			})
		}
	}
}

func TestAScrolledAgendaKeepsTheDaysItAskedFor(t *testing.T) {
	d := monthDiary(t)
	s, a, _ := newAgendaStage(t, d)
	a.list.place(a.headFrom(october(8)), 0)
	s.frame()
	settleSetters(a)
	items, asked := len(a.items), a.asked
	c := &setterCall{rig: setterRig{a, a}}
	idle := c.cost(func() {})
	if cost := c.cost(a.Refresh).since(idle); cost != (setterFrame{}) || len(a.items) != items || a.asked != asked {
		t.Errorf("a refresh costs %+v and lists %d rows of %v, want nothing, %d and %v", cost, len(a.items), a.asked, items, asked)
	}
}

func TestAnEventIsTheSameInEveryField(t *testing.T) {
	m := argMaker{t, fixedArgs(t)}
	made := func(other bool) Event { return m.value(reflect.TypeFor[Event](), 0, other).Interface().(Event) }
	one, two := made(false), made(true)
	if !one.same(made(false)) {
		t.Error("an event is not the same as itself")
	}
	for i, f := range reflect.VisibleFields(reflect.TypeFor[Event]()) {
		changed := one
		reflect.ValueOf(&changed).Elem().Field(i).Set(reflect.ValueOf(two).Field(i))
		if one.same(changed) {
			t.Errorf("an event of another %s is the same", f.Name)
		}
	}
	utc := octoberAt(t, 21, "09:00", "10:00")
	for i := range 2 {
		at := EventTimes{utc.Start.UTC(), utc.End.UTC()}
		at.End = at.End.Add(time.Duration(i) * time.Minute)
		if got := (Event{When: utc}).same(Event{When: at}); got != (i == 0) {
			t.Errorf("an event %d minutes longer, by another zone's clock, is the same: %v", i, got)
		}
	}
}

func TestAgendaEditsAreTheRowsThatDiffer(t *testing.T) {
	first, second := october(20), october(21)
	head := func(d Date) agendaItem { return agendaItem{day: d, head: true} }
	row := func(d Date, id EventID) agendaItem { return agendaItem{day: d, event: Event{ID: id}} }
	was := []agendaItem{head(first), row(first, "a"), row(first, "b"), head(second), row(second, "c")}
	for name, c := range map[string]struct {
		now  []agendaItem
		want []agendaEdit
	}{
		"nothing":              {was, nil},
		"a row goes":           {[]agendaItem{was[0], was[2], was[3], was[4]}, []agendaEdit{{1, 1, 1, 1}}},
		"a row comes":          {slices.Insert(slices.Clone(was), 2, row(first, "new")), []agendaEdit{{2, 0, 2, 3}}},
		"a day goes":           {was[:3], []agendaEdit{{3, 2, 3, 3}}},
		"another in its place": {[]agendaItem{was[0], was[1], row(first, "new"), was[3], was[4]}, []agendaEdit{{2, 1, 2, 3}}},
		"all go":               {nil, []agendaEdit{{0, 5, 0, 0}}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := agendaEdits(was, c.now); !slices.Equal(got, c.want) {
				t.Errorf("the edits are %v, want %v", got, c.want)
			}
		})
	}
}
