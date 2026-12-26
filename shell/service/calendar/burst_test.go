package calendar

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/desktop/fakeclock"
)

// planningClock counts the alarms planned on it.
type planningClock struct {
	*fakeclock.Clock
	plans int
}

func (c *planningClock) At(at time.Time, fn func()) (stop func() bool) {
	c.plans++
	return c.Clock.At(at, fn)
}

// followed is a store that watches a folder of files and has taken the
// burst of paths, all of them waiting when it looked.
func followed(t *testing.T, files map[string]string, burst []string) (s *Store, c *planningClock, ticked bool) {
	t.Helper()
	c = &planningClock{Clock: fakeclock.New()}
	s = NewStore(c, time.UTC)
	t.Cleanup(s.Close)
	w, err := fsd.New()
	if err != nil {
		t.Fatal(err)
	}
	dir := writeFixture(t, files)
	s.sources, s.names, s.watchers = []Source{{Dir: dir}}, []string{"x"}, []*fsd.Watcher{w}
	s.RunReminders(func(Reminder) {})
	c.plans = 0
	changes, stop := s.Changes()
	defer stop()
	events := make(chan fsd.Event, len(burst))
	for _, name := range burst {
		events <- fsd.Event{Path: filepath.Join(dir, name), Kind: fsd.CloseWrite}
	}
	close(events)
	s.follow(w, 0, events, nil)
	select {
	case <-changes:
		ticked = true
	default:
	}
	return s, c, ticked
}

func TestABurstOfFilesPlansTheAlarmsOnce(t *testing.T) {
	start := fakeclock.New().Now().UTC().Add(48 * time.Hour)
	for _, n := range []int{20, 200} {
		files := map[string]string{}
		var burst []string
		for i := range n {
			name := fmt.Sprintf("%d.ics", i)
			files[name] = vevent(fmt.Sprintf("UID:%d", i), "SUMMARY:x", "DTSTART:"+start.Format("20060102T150405Z"), "BEGIN:VALARM", "TRIGGER:-PT5M", "END:VALARM")
			burst = append(burst, name, name)
		}
		s, c, ticked := followed(t, files, burst)
		if got := len(s.Between(start, start.Add(time.Hour))); got != n || !ticked {
			t.Errorf("a burst of %d files left %d events, told of: %v", n, got, ticked)
		}
		if parses, _ := s.counts(); parses != n || c.plans != 1 {
			t.Errorf("a burst of %d files, each named twice, parsed %d and planned the alarms %d times, want %d and once", n, parses, c.plans, n)
		}
	}
}

func TestAFileThatIsNoCalendarChangesNothing(t *testing.T) {
	s, c, ticked := followed(t, map[string]string{"color": "#ff0000", "displayname": "Work"}, []string{"color", "displayname", "a.ics.tmp"})
	if parses, _ := s.counts(); parses != 0 || c.plans != 0 || ticked {
		t.Errorf("%d parses, %d plans, told of a change: %v; want none", parses, c.plans, ticked)
	}
}
