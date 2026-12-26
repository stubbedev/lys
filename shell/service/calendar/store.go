package calendar

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/shell/internal/clock"
)

const (
	maxFileBytes  = 4 << 20
	nextHorizon   = 7 * 24 * time.Hour
	alarmLookBack = 7 * 24 * time.Hour
	alarmHorizon  = 14 * 24 * time.Hour
)

// Source is one vdir directory of .ics files and the color its events
// wear.
type Source struct {
	Dir   string
	Color string
}

// Occurrence is one instance of an event, in the store's location.
type Occurrence struct {
	Summary  string
	Location string
	Start    time.Time
	End      time.Time
	AllDay   bool
	Color    string
	// UID is the event's, Description and URL its own, Attendees those
	// reached by mail.
	UID         string
	Description string
	URL         string
	Attendees   []Attendee
	// Calendar names the source it is from: the vdir's displayname, else
	// the directory's name. Path is the .ics file it is in.
	Calendar string
	Path     string
}

// Reminder is an alarm of an occurrence coming due.
type Reminder struct {
	Occurrence
	At time.Time
}

// Clock is the time source reminders are scheduled on.
type Clock = clock.Clock

type calFile struct {
	source int
	events []Event
}

// displayNameFile is the vdir metadata file naming a collection.
const displayNameFile = "displayname"

// sourceName is what dir's calendar is called: its vdir displayname,
// else the directory's own name.
func sourceName(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, displayNameFile)) //nolint:gosec // a configured calendar directory
	if err == nil {
		if name := strings.TrimSpace(string(data)); name != "" {
			return name
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		log.Printf("calendar: the name of %s: %v", dir, err)
	}
	return filepath.Base(dir)
}

type monthKey struct {
	year  int
	month time.Month
}

// Month is a month's occurrences by day of the month.
type Month struct {
	days [31][]Occurrence
}

// Day lists day d's occurrences: all-day ones first, then by start.
func (m *Month) Day(d int) []Occurrence {
	if d < 1 || d > len(m.days) {
		return nil
	}
	return m.days[d-1]
}

// Store holds the events of the configured vdir directories, follows
// their changes, expands them per month on demand, and keeps each
// expansion until a file changes.
type Store struct {
	clock Clock
	loc   *time.Location

	mu       sync.Mutex
	sources  []Source
	names    []string
	files    map[string]calFile
	months   map[monthKey]*Month
	watchers []*fsd.Watcher
	changes  *feed.Tick

	parses     int
	expansions int

	alarmNotify func(Reminder)
	alarmLast   time.Time
	alarmStop   func() bool
}

// NewStore is an empty store reading times in loc and scheduling
// reminders on clock.
func NewStore(clock Clock, loc *time.Location) *Store {
	return &Store{clock: clock, loc: loc, files: map[string]calFile{}, months: map[monthKey]*Month{}, changes: feed.NewTick()}
}

// Changes ticks after every change of the events; stop ends the feed.
func (s *Store) Changes() (<-chan struct{}, func()) { return s.changes.Subscribe() }

// Configured reports whether any source is configured.
func (s *Store) Configured() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sources) > 0
}

// Configure replaces the sources: every .ics file under each directory
// is read and the directories are watched. A directory that cannot be
// read or watched is reported and left out; the others still load.
func (s *Store) Configure(sources []Source) error {
	s.mu.Lock()
	for _, w := range s.watchers {
		_ = w.Close()
	}
	s.watchers = nil
	s.sources = slices.Clone(sources)
	s.names = make([]string, len(sources))
	for i, src := range sources {
		s.names[i] = sourceName(src.Dir)
	}
	s.files = map[string]calFile{}
	var errs []error
	for i := range s.sources {
		dir := s.sources[i].Dir
		if err := s.loadDirLocked(i); err != nil {
			errs = append(errs, err)
			continue
		}
		w, err := fsd.New(fsd.WithBaseDir(dir), fsd.WithPaths("*"), fsd.WithKinds(fsd.Create, fsd.Delete, fsd.CloseWrite))
		if err != nil {
			errs = append(errs, fmt.Errorf("calendar: watch %s: %w", dir, err))
			continue
		}
		s.watchers = append(s.watchers, w)
		go s.follow(w, i, w.Events(), w.Errors())
	}
	s.changedLocked()
	s.mu.Unlock()
	feed.Notify(s.changes)
	return errors.Join(errs...)
}

// Rezone reads the events again in loc, the times without a zone of their own
// and the days every event falls on, and reschedules the reminders.
func (s *Store) Rezone(loc *time.Location) {
	s.mu.Lock()
	s.loc = loc
	s.files = map[string]calFile{}
	for i := range s.sources {
		if err := s.loadDirLocked(i); err != nil {
			log.Print(err)
		}
	}
	s.changedLocked()
	s.mu.Unlock()
	feed.Notify(s.changes)
}

// Close stops following the directories and the reminders.
func (s *Store) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, w := range s.watchers {
		_ = w.Close()
	}
	s.watchers = nil
	if s.alarmStop != nil {
		s.alarmStop()
		s.alarmStop = nil
	}
	s.alarmNotify = nil
}

func (s *Store) loadDirLocked(source int) error {
	dir := s.sources[source].Dir
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("calendar: read %s: %w", dir, err)
	}
	for path, f := range s.files {
		if f.source == source {
			delete(s.files, path)
		}
	}
	for _, e := range entries {
		if e.Type().IsRegular() && isCalendarFile(e.Name()) {
			s.loadFileLocked(source, filepath.Join(dir, e.Name()))
		}
	}
	return nil
}

func (s *Store) loadFileLocked(source int, path string) {
	delete(s.files, path)
	data, err := readFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	s.parses++
	if err != nil {
		log.Printf("calendar: skipping %s: %v", path, err)
		return
	}
	events, skips, err := Parse(data, s.loc)
	if err != nil {
		log.Printf("calendar: skipping %s: %v", path, err)
		return
	}
	if len(skips) > 0 {
		reasons := make([]string, len(skips))
		for i, sk := range skips {
			reasons[i] = fmt.Sprintf("%q: %s", sk.UID, sk.Reason)
		}
		log.Printf("calendar: %s: skipping %d unsupported event(s): %s", path, len(skips), strings.Join(reasons, "; "))
	}
	s.files[path] = calFile{source: source, events: events}
}

func readFile(path string) (string, error) {
	f, err := os.Open(path) //nolint:gosec // a file of a configured calendar directory
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFileBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxFileBytes {
		return "", fmt.Errorf("larger than %d bytes", maxFileBytes)
	}
	return string(data), nil
}

func (s *Store) follow(w *fsd.Watcher, source int, events <-chan fsd.Event, errs <-chan error) {
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				return
			}
			paths, open := calendarFiles(ev, events)
			if len(paths) > 0 && !s.reload(w, func() {
				for _, path := range paths {
					s.loadFileLocked(source, path)
				}
			}) || !open {
				return
			}
		case err, ok := <-errs:
			if !ok {
				errs = nil
				continue
			}
			if !errors.Is(err, fsd.ErrOverflow) {
				log.Printf("calendar: watch %s: %v", s.sources[source].Dir, err)
				continue
			}
			if !s.reload(w, func() {
				if err := s.loadDirLocked(source); err != nil {
					log.Print(err)
				}
			}) {
				return
			}
		}
	}
}

// calendarFiles are the .ics files that ev and the events already waiting
// after it name, each once: a sync writes one a file, and the months and
// the next alarm are worked out from all of them, so once for them all.
// It reports false for open once events closed.
func calendarFiles(ev fsd.Event, events <-chan fsd.Event) (paths []string, open bool) {
	seen := map[string]bool{}
	for {
		if !seen[ev.Path] && isCalendarFile(ev.Path) {
			seen[ev.Path] = true
			paths = append(paths, ev.Path)
		}
		select {
		case next, ok := <-events:
			if !ok {
				return paths, false
			}
			ev = next
		default:
			return paths, true
		}
	}
}

func isCalendarFile(path string) bool { return strings.EqualFold(filepath.Ext(path), ".ics") }

// reload runs load on the store, locked, and tells the followers of the
// change; false, and nothing done, once the store watches w no more.
func (s *Store) reload(w *fsd.Watcher, load func()) bool {
	s.mu.Lock()
	if !slices.Contains(s.watchers, w) {
		s.mu.Unlock()
		return false
	}
	load()
	s.changedLocked()
	s.mu.Unlock()
	feed.Notify(s.changes)
	return true
}

func (s *Store) changedLocked() {
	clear(s.months)
	if s.alarmNotify != nil {
		s.scheduleLocked()
	}
}

func (s *Store) sortedPathsLocked() []string {
	return slices.Sorted(maps.Keys(s.files))
}

func (s *Store) occurrence(ev *Event, f calFile, path string, start time.Time) Occurrence {
	return Occurrence{
		Summary: ev.Summary, Location: ev.Location, AllDay: ev.AllDay,
		Start: start.In(s.loc), End: ev.endOf(start).In(s.loc), Color: s.sources[f.source].Color,
		UID: ev.UID, Description: ev.Description, URL: ev.URL, Attendees: ev.Attendees,
		Calendar: s.names[f.source], Path: path,
	}
}

// Between is every occurrence overlapping [from, until), each once, by
// the day it starts on, and within a day in the order Month lists it:
// all-day ones first, then by start.
func (s *Store) Between(from, until time.Time) []Occurrence {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Occurrence
	for _, path := range s.sortedPathsLocked() {
		f := s.files[path]
		for i := range f.events {
			ev := &f.events[i]
			ev.occurrences(from, until, func(start time.Time) bool {
				out = append(out, s.occurrence(ev, f, path, start))
				return true
			})
		}
	}
	slices.SortStableFunc(out, func(a, b Occurrence) int {
		return cmp.Or(civilDay(a.Start).Compare(civilDay(b.Start)), compareOccurrences(a, b))
	})
	return out
}

// civilDay is the midnight that starts t's day, in t's location.
func civilDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// Month returns the occurrences of year's month, expanding them once
// until the files change.
func (s *Store) Month(year int, month time.Month) *Month {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.monthLocked(year, month)
}

func (s *Store) monthLocked(year int, month time.Month) *Month {
	key := monthKey{year, month}
	if m, ok := s.months[key]; ok {
		return m
	}
	s.expansions++
	first := time.Date(year, month, 1, 0, 0, 0, 0, s.loc)
	next := first.AddDate(0, 1, 0)
	m := &Month{}
	for _, path := range s.sortedPathsLocked() {
		f := s.files[path]
		for i := range f.events {
			ev := &f.events[i]
			ev.occurrences(first, next, func(start time.Time) bool {
				o := s.occurrence(ev, f, path, start)
				for day := first; day.Before(next); day = day.AddDate(0, 0, 1) {
					if overlaps(o.Start, o.End, day, day.AddDate(0, 0, 1)) {
						m.days[day.Day()-1] = append(m.days[day.Day()-1], o)
					}
				}
				return true
			})
		}
	}
	for d := range m.days {
		slices.SortStableFunc(m.days[d], compareOccurrences)
	}
	s.months[key] = m
	return m
}

func compareOccurrences(a, b Occurrence) int {
	switch {
	case a.AllDay != b.AllDay:
		if a.AllDay {
			return -1
		}
		return 1
	case !a.Start.Equal(b.Start):
		return a.Start.Compare(b.Start)
	}
	return cmp.Compare(a.Summary, b.Summary)
}

// Next is the first timed occurrence starting at now or later, within a
// week.
func (s *Store) Next(now time.Time) (Occurrence, bool) {
	return s.nextWhere(now, func(Occurrence) bool { return true })
}

// NextAway is the first timed occurrence with a location starting after
// now, within a week: one the user leaves the desk for.
func (s *Store) NextAway(now time.Time) (Occurrence, bool) {
	return s.nextWhere(now, func(o Occurrence) bool { return o.Location != "" && o.Start.After(now) })
}

func (s *Store) nextWhere(now time.Time, match func(Occurrence) bool) (Occurrence, bool) {
	now = now.In(s.loc)
	until := now.Add(nextHorizon)
	s.mu.Lock()
	defer s.mu.Unlock()
	for first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, s.loc); first.Before(until); first = first.AddDate(0, 1, 0) {
		m := s.monthLocked(first.Year(), first.Month())
		startDay := 1
		if first.Month() == now.Month() && first.Year() == now.Year() {
			startDay = now.Day()
		}
		for d := startDay; d <= len(m.days); d++ {
			for _, o := range m.days[d-1] {
				if !o.AllDay && !o.Start.Before(now) && o.Start.Before(until) && match(o) {
					return o, true
				}
			}
		}
	}
	return Occurrence{}, false
}

// RunReminders fires notify for every alarm coming due from now on,
// one timer to the next alarm, until Close. A change of the files
// reschedules it.
func (s *Store) RunReminders(notify func(Reminder)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.alarmNotify = notify
	s.alarmLast = s.clock.Now()
	s.scheduleLocked()
}

func (s *Store) remindersLocked(after, upTo time.Time, yield func(Reminder)) {
	for _, path := range s.sortedPathsLocked() {
		f := s.files[path]
		for i := range f.events {
			ev := &f.events[i]
			if len(ev.Alarms) == 0 {
				continue
			}
			ev.occurrences(after.Add(-alarmLookBack), upTo.Add(alarmLookBack), func(start time.Time) bool {
				o := s.occurrence(ev, f, path, start)
				for _, a := range ev.Alarms {
					if at := a.trigger(o.Start, o.End); at.After(after) && !at.After(upTo) {
						yield(Reminder{Occurrence: o, At: at})
					}
				}
				return true
			})
		}
	}
}

func (s *Store) scheduleLocked() {
	if s.alarmStop != nil {
		s.alarmStop()
		s.alarmStop = nil
	}
	horizon := s.alarmLast.Add(alarmHorizon)
	next := horizon
	s.remindersLocked(s.alarmLast, horizon, func(r Reminder) {
		if r.At.Before(next) {
			next = r.At
		}
	})
	s.alarmStop = s.clock.At(next, s.fire)
}

func (s *Store) fire() {
	s.mu.Lock()
	notify := s.alarmNotify
	if notify == nil {
		s.mu.Unlock()
		return
	}
	now := s.clock.Now()
	var due []Reminder
	s.remindersLocked(s.alarmLast, now, func(r Reminder) { due = append(due, r) })
	s.alarmLast = now
	s.scheduleLocked()
	s.mu.Unlock()
	slices.SortStableFunc(due, func(a, b Reminder) int { return a.At.Compare(b.At) })
	for _, r := range due {
		notify(r)
	}
}
