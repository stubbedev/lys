// Package agenda is the events of lys-calendar as the shell shows them: the
// months that were asked for, read again after every change, and what each
// event offers.
package agenda

import (
	"cmp"
	"context"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/shell/internal/clock"
)

const (
	// nextHorizon is how far ahead the next event is looked for.
	nextHorizon = 7 * 24 * time.Hour
	// askTimeout ends a question nobody answers.
	askTimeout = 30 * time.Second
)

// Event is one time of an event, in the zone the clock is in.
type Event struct {
	Key        calendarapi.Key
	UID        string
	Summary    string
	Location   string
	Color      string
	Start, End time.Time
	AllDay     bool
	Call       calendarapi.Call
	// off is an event that does not take place or that the user does not go to.
	off bool
}

// EventOf is o for a reader in zone.
func EventOf(o calendarapi.Occurrence, zone *time.Location) Event {
	return Event{
		Key: o.Key, UID: o.UID, Summary: o.Summary, Location: o.Location, Color: o.Color, Call: o.Call,
		Start: o.Start.In(zone), End: o.End.In(zone), AllDay: o.Start.Kind == calendarapi.Day,
		off: o.Status == ical.StatusCancelled || o.Answer == ical.Declined,
	}
}

// Compare orders the events of a day: those of whole days first, then by when
// they start.
func Compare(a, b Event) int {
	if a.AllDay != b.AllDay {
		if a.AllDay {
			return -1
		}
		return 1
	}
	return cmp.Or(a.Start.Compare(b.Start), a.End.Compare(b.End), cmp.Compare(a.Summary, b.Summary))
}

// Calendars is what is asked of lys-calendar; a calendarapi.Client answers it.
type Calendars interface {
	Occurrences(ctx context.Context, from, to time.Time) ([]calendarapi.Occurrence, error)
	Changes(ctx context.Context) (<-chan struct{}, func() error, error)
}

type monthKey struct {
	year  int
	month time.Month
}

// Month is the events of a month by the days they are on.
type Month struct {
	days  [31][]Event
	stale bool
}

// Day is the events of the dth day; the events belong to the month.
func (m *Month) Day(d int) []Event {
	if m == nil || d < 1 || d > len(m.days) {
		return nil
	}
	return m.days[d-1]
}

// Agenda is the events, read in the background: a month that is not there yet
// is empty until Changes ticks.
type Agenda struct {
	calendars Calendars
	clock     clock.Changing
	failed    func(error)
	changes   *feed.Tick
	wake      chan struct{}
	stop      context.CancelFunc
	done      chan struct{}

	mu        sync.Mutex
	months    map[monthKey]*Month
	wanted    []monthKey
	available bool
}

// Follow reads the events of calendars until Close, this month's at once,
// which starts lys-calendar with the session.
func Follow(calendars Calendars, clk clock.Changing, failed func(error)) *Agenda {
	life, stop := context.WithCancel(context.Background())
	a := &Agenda{
		calendars: calendars, clock: clk, failed: failed, changes: feed.NewTick(), wake: make(chan struct{}, 1),
		stop: stop, done: make(chan struct{}), months: map[monthKey]*Month{},
	}
	now := clk.Now()
	a.Month(now.Year(), now.Month())
	go a.run(life)
	return a
}

// Close ends the reading and every feed of Changes.
func (a *Agenda) Close() {
	a.stop()
	<-a.done
	a.changes.Close()
}

// Changes ticks when the events may be others than before, until stop.
func (a *Agenda) Changes() (ticks <-chan struct{}, stop func()) { return a.changes.Subscribe() }

// Available reports whether there are calendars: whether lys-calendar answered.
func (a *Agenda) Available() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.available
}

// Month is the events of a month as they were last read.
func (a *Agenda) Month(year int, month time.Month) *Month {
	key := monthKey{year, month}
	a.mu.Lock()
	defer a.mu.Unlock()
	m := a.months[key]
	if (m == nil || m.stale) && !slices.Contains(a.wanted, key) {
		a.wanted = append(a.wanted, key)
		select {
		case a.wake <- struct{}{}:
		default:
		}
	}
	return m
}

// Next is the first event to start at now or later within a week, but for
// those of whole days.
func (a *Agenda) Next(now time.Time) (Event, bool) {
	return a.nextWhere(now, func(Event) bool { return true })
}

// NextAway is the first event with a location to start after now within a
// week: one the user leaves the desk for.
func (a *Agenda) NextAway(now time.Time) (Event, bool) {
	return a.nextWhere(now, func(e Event) bool { return e.Location != "" && e.Location != e.Call.URL && e.Start.After(now) })
}

func (a *Agenda) nextWhere(now time.Time, fits func(Event) bool) (Event, bool) {
	until := now.Add(nextHorizon)
	for day := now; ; day = day.AddDate(0, 0, 1) {
		for _, e := range a.Month(day.Year(), day.Month()).Day(day.Day()) {
			if !e.AllDay && !e.off && !e.Start.Before(now) && e.Start.Before(until) && fits(e) {
				return e, true
			}
		}
		if !day.Before(until) {
			return Event{}, false
		}
	}
}

func (a *Agenda) run(life context.Context) {
	defer close(a.done)
	changed, stop, err := a.calendars.Changes(life)
	if err != nil {
		a.failed(err)
	} else {
		defer func() { _ = stop() }()
	}
	zones, stopZones := a.clock.Changes()
	defer stopZones()
	for {
		select {
		case <-life.Done():
			return
		case _, more := <-changed:
			if !more {
				changed = nil
				continue
			}
			a.outdate()
		case _, more := <-zones:
			if !more {
				zones = nil
				continue
			}
			a.outdate()
		case <-a.wake:
			a.read(life)
		}
	}
}

// outdate has the months be read again as they are asked for, which this one
// is at once: it is what tells that lys-calendar answers.
func (a *Agenda) outdate() {
	a.mu.Lock()
	for _, m := range a.months {
		m.stale = true
	}
	a.mu.Unlock()
	now := a.clock.Now()
	a.Month(now.Year(), now.Month())
	feed.Notify(a.changes)
}

// read reads the months that are wanted. One that cannot be read stays as it
// was until the next change.
func (a *Agenda) read(life context.Context) {
	a.mu.Lock()
	wanted := a.wanted
	a.wanted = nil
	a.mu.Unlock()
	zone := a.clock.Now().Location()
	for _, key := range wanted {
		m, err := a.month(life, key, zone)
		if life.Err() != nil {
			return
		}
		if err != nil {
			a.failed(err)
		}
		a.mu.Lock()
		if err == nil {
			a.months[key], a.available = m, true
		} else if old := a.months[key]; old != nil {
			a.months[key] = &Month{days: old.days}
		} else {
			a.months[key] = &Month{}
		}
		a.mu.Unlock()
	}
	if len(wanted) > 0 {
		feed.Notify(a.changes)
	}
}

func (a *Agenda) month(life context.Context, key monthKey, zone *time.Location) (*Month, error) {
	ctx, cancel := context.WithTimeout(life, askTimeout)
	defer cancel()
	first := time.Date(key.year, key.month, 1, 0, 0, 0, 0, zone)
	next := first.AddDate(0, 1, 0)
	listed, err := a.calendars.Occurrences(ctx, first, next)
	if err != nil {
		return nil, err
	}
	m := &Month{}
	for _, o := range listed {
		e := EventOf(o, zone)
		for day := first; day.Before(next); day = day.AddDate(0, 0, 1) {
			if ical.Overlaps(e.Start, e.End, day, day.AddDate(0, 0, 1)) {
				m.days[day.Day()-1] = append(m.days[day.Day()-1], e)
			}
		}
	}
	for d := range m.days {
		slices.SortStableFunc(m.days[d], Compare)
	}
	return m, nil
}
