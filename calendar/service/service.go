// Package service keeps the user's calendars: it answers what is in them,
// changes them, syncs them with where they are kept, tells guests, and reminds.
package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/digest"
	"github.com/stubbedev/lys/calendar/source"
	"github.com/stubbedev/lys/calendar/store"
	"github.com/stubbedev/lys/lib/backoff"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/undolog"
)

// Server is where the calendars of an account are.
type Server interface {
	Collections(ctx context.Context) ([]source.Collection, error)
	Remote(place string) itemsync.Remote
	Make(ctx context.Context, name, color string, holds calendarapi.Holds) (source.Collection, error)
	Restyle(ctx context.Context, place, name, color string) error
	Remove(ctx context.Context, place string) error
	// Schedules reports a server that itself tells guests of what is put there.
	Schedules(ctx context.Context) (bool, error)
	// Busy answers question, a message that asks when people are busy.
	Busy(ctx context.Context, question *ical.Calendar) ([]ical.FreeBusy, error)
}

// Account is an account of the user's: who they are in it, whom it invites as
// first, and where its calendars are, nil for one that has none.
type Account struct {
	ID     string
	People []ical.Person
	Server Server
}

// Signals are told what changed.
type Signals interface {
	Entries(calendars []calendarapi.CalendarID)
	Calendars(all []calendarapi.Calendar)
	Reminders(e calendarapi.RemindersEvent)
	// Settled names reminders that were put off or away.
	Settled(ids []int64)
}

// Clock is the time of day, and one alarm by it. What is armed is run on its
// invoke at its time, or at once when the clock or its zone is set.
type Clock interface {
	Now() time.Time
	Arm(at time.Time, fn func())
	Disarm()
	Close() error
}

// Mailer sends messages of calendars.
type Mailer interface {
	Send(ctx context.Context, l Letter) error
}

// Config is what a Service is made of.
type Config struct {
	Store   *store.Store
	Rules   itemsync.Rules
	Signals Signals
	Mailer  Mailer
	// HTTP reads the calendars on the web.
	HTTP *http.Client
	// Clock makes the clock, which runs what is armed through invoke.
	Clock func(invoke func(func())) (Clock, error)
	// Zone is the zone the machine is in, by its name.
	Zone func() (*time.Location, error)
	// After is a channel that gets a value once d passed, of time awake.
	After func(d time.Duration) <-chan time.Time
	NewID func() string
	// NeedsSignIn reports a failure that signing in mends.
	NeedsSignIn func(error) bool
	// LocalName is what the calendar that is always there is first called.
	LocalName string
	Log       func(error)
}

// product is who made a calendar (PRODID).
const product = "-//lys//lys-calendar//EN"

// How often to look for what changed where nothing tells, and how long to wait
// after a failure.
const (
	never     = 100 * 366 * 24 * time.Hour
	pollWeb   = time.Hour
	pollLists = 6 * time.Hour
	pollDAV   = 15 * time.Minute
	firstWait = 10 * time.Second
	lastWait  = time.Hour
)

func retry() backoff.Exponential { return backoff.Exponential{Initial: firstWait, Max: lastWait} }

// Service keeps the calendars.
type Service struct {
	cfg   Config
	store *store.Store
	clock Clock

	life context.Context
	end  context.CancelFunc
	work sync.WaitGroup
	// loop runs what the clock invokes, in the herald.
	loop  chan func()
	woken chan struct{}
	posts chan struct{}

	// changing has room for the one change that is made at a time.
	changing chan struct{}
	undoing  undolog.Log[calendarapi.Token]

	mu       sync.Mutex
	calendar map[calendarapi.CalendarID]*open
	accounts map[string]*online
	people   []ical.Person
	// removing are the calendars whose removal can be undone.
	removing map[calendarapi.CalendarID]bool
	news     news
}

// open is a calendar that is synced.
type open struct {
	kind    calendarapi.Kind
	account string
	engine  *itemsync.Engine
	stop    context.CancelFunc
	done    chan struct{}

	state   calendarapi.State
	failure string
	waiting int32
}

// online is an account whose calendars are looked for.
type online struct {
	Account
	kick chan struct{}
	life context.Context
	stop context.CancelFunc
	done chan struct{}
}

// New opens the calendars of cfg's store and keeps them until Close.
func New(ctx context.Context, cfg Config) (*Service, error) {
	s := &Service{
		cfg: cfg, store: cfg.Store, loop: make(chan func()), woken: make(chan struct{}, 1), posts: make(chan struct{}, 1),
		calendar: map[calendarapi.CalendarID]*open{}, accounts: map[string]*online{}, news: news{entries: map[calendarapi.CalendarID]bool{}},
		changing: make(chan struct{}, 1), removing: map[calendarapi.CalendarID]bool{},
	}
	s.life, s.end = context.WithCancel(context.WithoutCancel(ctx))
	clock, err := cfg.Clock(func(fn func()) {
		select {
		case s.loop <- fn:
		case <-s.life.Done():
		}
	})
	if err != nil {
		s.end()
		return nil, err
	}
	s.clock = clock
	if err := s.start(ctx); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

func (s *Service) start(ctx context.Context) error {
	if err := s.purge(ctx, ""); err != nil {
		return err
	}
	if err := s.haveLocal(ctx); err != nil {
		return err
	}
	all, err := s.store.Calendars(ctx)
	if err != nil {
		return err
	}
	for _, c := range all {
		if err := s.open(ctx, c); err != nil {
			return err
		}
	}
	s.wake()
	s.work.Go(s.herald)
	s.work.Go(s.post)
	return nil
}

// log says what failed, but for what the service's end cut short.
func (s *Service) log(err error) {
	if s.life.Err() == nil {
		s.cfg.Log(err)
	}
}

// begin waits for its turn to change something, which release ends.
func (s *Service) begin(ctx context.Context) (release func(), err error) {
	select {
	case s.changing <- struct{}{}:
		return func() { <-s.changing }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Close stops the syncing. The store stays open.
func (s *Service) Close() error {
	s.end()
	err := s.clock.Close()
	s.mu.Lock()
	var waits []chan struct{}
	for _, c := range s.calendar {
		waits = append(waits, c.done)
	}
	for _, a := range s.accounts {
		waits = append(waits, a.done)
	}
	s.mu.Unlock()
	for _, done := range waits {
		<-done
	}
	s.work.Wait()
	return err
}

// haveLocal makes the calendar that is always there, where none takes events or
// none todos.
func (s *Service) haveLocal(ctx context.Context) error {
	all, err := s.store.Calendars(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(all, func(c store.Calendar) bool { return c.Kind == calendarapi.Local }) {
		return nil
	}
	return s.store.AddCalendar(ctx, store.Calendar{
		ID: calendarapi.CalendarID(s.cfg.NewID()), Kind: calendarapi.Local, Holds: calendarapi.Holds{Events: true, Todos: true},
		Look: calendarapi.Look{Name: s.cfg.LocalName, Color: paletteColor(len(all)), Shown: true, Order: nextOrder(all)},
	})
}

// paletteColor is what the nth calendar is coloured that has no colour.
func paletteColor(n int) string {
	palette := [...]string{"#3584e4", "#33a07a", "#e66100", "#9141ac", "#c64600", "#1c71d8", "#a51d2d", "#865e3c"}
	return palette[n%len(palette)]
}

func nextOrder(all []store.Calendar) int32 {
	last := int32(0)
	for _, c := range all {
		last = max(last, c.Look.Order)
	}
	return last + 1
}

// remote is where a calendar is kept, and how often it is looked at.
func (s *Service) remote(c store.Calendar) (itemsync.Remote, time.Duration, error) {
	switch c.Kind {
	case calendarapi.Local:
		return source.Local{}, never, nil
	case calendarapi.Folder:
		return source.NewFolder(c.Place), never, nil
	case calendarapi.Subscription:
		u, err := source.ParseAddress(c.Place)
		if err != nil {
			return nil, 0, err
		}
		web, err := source.NewWeb(u, s.cfg.HTTP)
		return web, pollWeb, err
	case calendarapi.Online:
		return source.Late(func(context.Context) (itemsync.Remote, error) {
			server, err := s.server(c.Account)
			if err != nil {
				return nil, err
			}
			return server.Remote(c.Place), nil
		}), pollDAV, nil
	default:
		return nil, 0, fmt.Errorf("the calendar %q is kept in a way there is none of, %q", c.Look.Name, c.Kind)
	}
}

// open syncs a calendar from now on.
func (s *Service) open(ctx context.Context, c store.Calendar) error {
	items, err := s.store.Items(ctx, c.ID)
	if err != nil {
		return err
	}
	remote, poll, err := s.remote(c)
	if err != nil {
		return err
	}
	engine, err := itemsync.New(itemsync.Config{
		Remote: remote, Store: items, Rules: s.cfg.Rules, Events: follower{s, c.ID}, NewID: s.cfg.NewID, Now: s.clock.Now, After: s.cfg.After, Retry: retry(),
	})
	if err != nil {
		return err
	}
	life, stop := context.WithCancel(s.life)
	o := &open{kind: c.Kind, account: c.Account, engine: engine, stop: stop, done: make(chan struct{}), state: calendarapi.Syncing}
	if c.Kind == calendarapi.Local {
		o.state = calendarapi.Ready
	}
	s.mu.Lock()
	s.calendar[c.ID] = o
	s.mu.Unlock()
	var running sync.WaitGroup
	running.Go(func() { _ = engine.Run(life, poll) })
	if c.Kind == calendarapi.Folder {
		running.Go(func() { s.watch(life, source.NewFolder(c.Place), engine) })
	}
	go func() {
		defer close(o.done)
		running.Wait()
	}()
	return nil
}

// watch has a folder be read when its files change. One that cannot be watched
// is tried again.
func (s *Service) watch(ctx context.Context, f source.Folder, engine *itemsync.Engine) {
	for failures := 1; ; failures++ {
		err := f.Watch(ctx, func() { failures = 1; engine.Kick() })
		if ctx.Err() != nil {
			return
		}
		if failures == 1 {
			s.log(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-s.cfg.After(retry().Delay(failures)):
			engine.Kick()
		}
	}
}

// shut stops syncing a calendar.
func (s *Service) shut(id calendarapi.CalendarID) {
	s.mu.Lock()
	o := s.calendar[id]
	delete(s.calendar, id)
	s.mu.Unlock()
	if o != nil {
		o.stop()
		<-o.done
	}
}

// opened is a calendar as it stands.
func (s *Service) opened(id calendarapi.CalendarID) (open, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.calendar[id]
	if !ok {
		return open{}, calendarapi.ErrNoSuchCalendar.Errorf("no such calendar: %q", id)
	}
	return *o, nil
}

// follower hears what the engine of a calendar did. It implements
// itemsync.Events.
type follower struct {
	s  *Service
	id calendarapi.CalendarID
}

// Changed implements itemsync.Events.
func (f follower) Changed([]itemsync.ID) { f.s.tellEntries(f.id) }

// Conflicted implements itemsync.Events.
func (f follower) Conflicted(conflicts []itemsync.Conflict) {
	kinds := map[itemsync.ConflictKind]calendarapi.ProblemKind{
		itemsync.Copied: calendarapi.Copied, itemsync.Revived: calendarapi.Revived, itemsync.Restored: calendarapi.Restored,
	}
	items := make([]itemsync.ID, len(conflicts))
	for i, c := range conflicts {
		items[i] = c.ID
	}
	entries, err := f.s.store.InItems(f.s.life, f.id, items)
	if err != nil {
		f.s.log(err)
	}
	for _, c := range conflicts {
		p := store.Problem{Kind: kinds[c.Kind], Calendar: f.id, Item: c.ID, Copy: c.Copy, At: f.s.clock.Now()}
		if at := slices.IndexFunc(entries, func(e store.Entry) bool { return e.Item == c.ID }); at >= 0 {
			p.Summary = entries[at].Series.Entry.Summary
		}
		if err := f.s.store.AddProblem(f.s.life, p); err != nil {
			f.s.log(err)
		}
	}
	f.s.tellEntries(f.id)
}

// Synced implements itemsync.Events.
func (f follower) Synced(err error) {
	s := f.s
	waiting, refusedErr := s.sort(f.id)
	if refusedErr != nil {
		s.log(refusedErr)
	}
	state, failure := calendarapi.Ready, ""
	switch {
	case err == nil:
	case s.cfg.NeedsSignIn(err):
		state, failure = calendarapi.SignIn, err.Error()
	default:
		state, failure = calendarapi.Offline, err.Error()
	}
	s.mu.Lock()
	o := s.calendar[f.id]
	changed := o != nil && (o.state != state || o.failure != failure || o.waiting != waiting)
	if changed {
		o.state, o.failure, o.waiting = state, failure, waiting
	}
	s.mu.Unlock()
	if changed {
		s.tellCalendars()
	}
}

// sort counts the changes of a calendar that wait, and has those its server
// refused be problems.
func (s *Service) sort(id calendarapi.CalendarID) (waiting int32, err error) {
	c, err := s.opened(id)
	if err != nil {
		return 0, nil
	}
	edits, err := c.engine.Edits(s.life)
	if err != nil {
		return 0, err
	}
	var refused []store.Problem
	for _, r := range edits {
		if r.Edit.State != itemsync.Refused {
			waiting++
			continue
		}
		content := r.Edit.Content
		if content == nil && r.Base != nil {
			content = &r.Base.Content
		}
		refused = append(refused, store.Problem{Item: r.ID, Said: r.Edit.Failure, Summary: s.summary(content), At: s.clock.Now()})
	}
	changed, err := s.store.SetRefused(s.life, id, refused)
	if changed {
		s.tellEntries(id)
	}
	return waiting, err
}

// summary is what content is called, "" for what does not read.
func (s *Service) summary(content *itemsync.Content) string {
	if content == nil {
		return ""
	}
	file, err := ical.Read([]byte(content.Data), time.UTC)
	if err != nil || len(file.Entries()) == 0 {
		return ""
	}
	return file.Entries()[0].Summary
}

// reader is who reads the calendars.
func (s *Service) reader() digest.Reader { return s.store.Reader() }

// readAs has the calendars be read in zone, by a user who is each of people.
func (s *Service) readAs(ctx context.Context, zone *time.Location, people []ical.Person) error {
	s.mu.Lock()
	same := slices.Equal(people, s.people) && zone.String() == s.reader().Zone.String()
	s.people = people
	s.mu.Unlock()
	if same {
		return nil
	}
	return s.store.SetReader(ctx, digest.Reader{Zone: zone, Me: func(p ical.Person) bool { return slices.ContainsFunc(people, p.Is) }})
}
