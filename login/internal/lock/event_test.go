package lock

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/calendartest"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/lockview"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/ical"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

type fakeEvents struct {
	onChange       func(lockview.Event, bool)
	watches, asked int
}

func (e *fakeEvents) Watch(onChange func(lockview.Event, bool)) func() {
	e.watches++
	e.onChange = onChange
	return func() { e.onChange = nil }
}

func (e *fakeEvents) Again() { e.asked++ }

func eventRig(t *testing.T, shown config.LockEvent) (*harness, *fakeEvents) {
	t.Helper()
	events := &fakeEvents{}
	h := newHarnessWith(t, func(l *config.LoginConfig) { l.Lock.NextEvent, l.ShowClock = shown, false }, func(d *Deps) { d.Events = events })
	h.lock(t)
	return h, events
}

func (h *harness) saysOfTheEvent(t *testing.T, want string) {
	t.Helper()
	h.eachFace(t, func(f *face) {
		if got := f.event.Label.Text(); got != want || f.event.Root.Visible() != (want != "") {
			t.Errorf("the lock says %q, shown %v, want %q", got, f.event.Root.Visible(), want)
		}
	})
}

func TestTheLockShowsTheNextEventUntilItBegins(t *testing.T) {
	h, events := eventRig(t, config.LockEventTitle)
	h.saysOfTheEvent(t, "")
	events.onChange(lockview.Event{Start: h.now.Add(2 * time.Minute), Title: "Standup"}, true)
	h.saysOfTheEvent(t, "09:09 · Standup")
	h.locker.plug()
	h.saysOfTheEvent(t, "09:09 · Standup")
	h.now = h.now.Add(time.Minute)
	h.wall.fire()
	h.saysOfTheEvent(t, "09:09 · Standup")
	if events.asked != 0 {
		t.Error("the lock asked for the event after one that has not begun")
	}
	h.now = h.now.Add(time.Minute)
	h.wall.fire()
	h.saysOfTheEvent(t, "")
	h.now = h.now.Add(time.Minute)
	h.wall.fire()
	if events.asked != 1 {
		t.Errorf("the lock asked %d times for the event after it, want once", events.asked)
	}
	events.onChange(lockview.Event{Start: h.now.Add(time.Hour), Title: "Lunch"}, true)
	h.saysOfTheEvent(t, "10:10 · Lunch")
	events.onChange(lockview.Event{}, false)
	h.saysOfTheEvent(t, "")
}

func TestAnEventThatWasCancelledLeavesTheLock(t *testing.T) {
	h, events := eventRig(t, config.LockEventTitle)
	events.onChange(lockview.Event{Start: h.now.Add(time.Hour), Title: "Standup"}, true)
	h.saysOfTheEvent(t, "10:07 · Standup")
	events.onChange(lockview.Event{}, false)
	h.saysOfTheEvent(t, "")
}

func TestTheLockAsksForNoEventByDefault(t *testing.T) {
	h, events := eventRig(t, config.Defaults().Login.Lock.NextEvent)
	if events.watches != 0 {
		t.Error("the lock follows the events")
	}
	h.eachFace(t, func(f *face) {
		if f.event != nil {
			t.Error("the lock has a line for an event")
		}
	})
}

// The calendar of this session is asked nothing, not even whether it is there,
// unless the lock is to say something of an event.
func TestTheCalendarIsAskedOnlyWhereTheLockSaysSomething(t *testing.T) {
	for shown, asks := range map[config.LockEvent]bool{config.LockEventNothing: false, config.LockEventTime: true, config.LockEventTitle: true} {
		bus := dbustest.Session(t)
		calendar := bus.Conn(t)
		if _, err := calendar.RequestName(calendarapi.Interface, dbus.NameFlagDoNotQueue); err != nil {
			t.Fatal(err)
		}
		asked := make(chan *dbus.Message, 64)
		calendar.Eavesdrop(asked)
		watches := &busWatches{invoke: func(func()) {}}
		h := newHarnessWith(t, func(l *config.LoginConfig) { l.Lock.NextEvent = shown }, func(d *Deps) {
			d.Events = newSessionEvents(watches, func() time.Time { return time.Date(2026, 6, 2, 10, 0, 0, 0, time.UTC) })
		})
		h.lock(t)
		h.wall.fire()
		if asks {
			waittest.For(t, asked, "the calendar to be asked")
		}
		for _, stop := range h.s.stops {
			stop()
		}
		watches.wait()
		if asks {
			continue
		}
		const last = "Last"
		if err := bus.Conn(t).Object(calendarapi.Interface, "/").Go(calendarapi.Interface+"."+last, dbus.FlagNoReplyExpected, nil).Err; err != nil {
			t.Fatal(err)
		}
		if first := waittest.For(t, asked, "the last message"); first.Headers[dbus.FieldMember].Value() != last {
			t.Errorf("the calendar was told %v with nothing to be said", first)
		}
	}
}

type eventSeen struct {
	event lockview.Event
	ok    bool
}

func TestTheNextEventComesFromTheCalendars(t *testing.T) {
	now := time.Date(2026, 6, 2, 10, 0, 0, 0, time.UTC)
	bus := dbustest.Session(t)
	calendartest.Serve(t, bus.Conn(t), now)
	calendars := calendarapi.NewClient(bus.Conn(t))
	loop := make(loopQueue, 8)
	watches := &busWatches{invoke: loop.Invoke}
	var ahead atomic.Int64
	events := newSessionEvents(watches, func() time.Time { return now.Add(time.Duration(ahead.Load())) })
	seen := make(chan eventSeen, 8)
	stop := events.Watch(func(e lockview.Event, ok bool) { seen <- eventSeen{e, ok} })
	next := func(what string) eventSeen {
		t.Helper()
		loop.next(t, what)
		return waittest.For(t, seen, what)
	}
	if got := next("no event"); got.ok {
		t.Errorf("an empty calendar has %+v", got.event)
	}
	add := func(title string, start time.Time, privacy ical.Privacy) calendarapi.Changed {
		t.Helper()
		e := calendarapi.Event{Summary: title, Start: calendarapi.At(start), End: calendarapi.At(start.Add(time.Hour)), Privacy: privacy}
		added, err := calendars.AddEvent(t.Context(), "", e, calendarapi.TellNobody)
		if err != nil {
			t.Fatal(err)
		}
		return added
	}
	is := func(what, title string, in time.Duration) {
		t.Helper()
		for {
			got := next(what + ", and " + title + " to be next")
			if got.event.Title == "Dentist" || got.event.Title == "Interview" {
				t.Fatalf("after %s the title of %+v is told", what, got.event)
			}
			if got.ok && got.event.Title == title && got.event.Start.Equal(now.Add(in)) {
				return
			}
		}
	}
	standup := add("Standup", now.Add(3*time.Hour), "")
	is("an event that was added", "Standup", 3*time.Hour)
	add("Dentist", now.Add(2*time.Hour), ical.Private)
	is("a private one before it", "", 2*time.Hour)
	add("Interview", now.Add(time.Hour), ical.Confidential)
	is("a confidential one before that", "", time.Hour)
	ahead.Store(int64(2 * time.Hour))
	events.Again()
	is("the others have begun", "Standup", 3*time.Hour)
	add("Lunch", now.Add(4*time.Hour), "")
	is("one to come later", "Standup", 3*time.Hour)
	if _, err := calendars.DeleteEvent(t.Context(), standup.Key, calendarapi.All, calendarapi.TellNobody); err != nil {
		t.Fatal(err)
	}
	is("it was cancelled", "Lunch", 4*time.Hour)
	stop()
	watches.wait()
}
