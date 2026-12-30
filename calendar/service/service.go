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
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/keeper"
	"github.com/stubbedev/lys/lib/itemsync/remote"
	"github.com/stubbedev/lys/lib/itemsync/sqlstore"
	"github.com/stubbedev/lys/lib/itemsync/vdir"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/undolog"
)

// Server is where the calendars of an account are.
type Server interface {
	Collections(ctx context.Context) ([]source.Collection, error)
	// Has reports a place that is the server's, of those that no server of the
	// account before it has.
	Has(place string) bool
	// Takes is what a calendar that is made there may hold.
	Takes() calendarapi.Holds
	// Lacks are the details of a todo that it has no place for, which are kept
	// here alone.
	Lacks() []source.Detail
	Remote(place string) itemsync.Remote
	Make(ctx context.Context, name, color string, holds calendarapi.Holds) (source.Collection, error)
	Restyle(ctx context.Context, place, name, color string) error
	Remove(ctx context.Context, place string) error
	// Busy answers question, a message that asks when people are busy.
	Busy(ctx context.Context, question *ical.Calendar) ([]ical.FreeBusy, error)
}

// Account is an account of the user's: who they are in it, whom it invites as
// first, and where its calendars are, on none, one or several servers.
type Account struct {
	ID      string
	People  []ical.Person
	Servers []Server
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
	Invites Invites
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
	// FirstUndo is where the tokens of changes are counted from, another in each
	// run.
	FirstUndo uint64
	// NeedsSignIn reports a failure that signing in mends.
	NeedsSignIn func(error) bool
	// Settings reads what the user chose about the calendar.
	Settings func() (config.CalendarConfig, error)
	// LocalName is what the calendar that is always there is first called.
	LocalName string
	// Contacts know the birthdays there are, each called DayName in a calendar
	// first called ContactsName. They are nil for none.
	Contacts     source.Contacts
	DayName      func(contactsapi.Day) string
	ContactsName string
	// Lacks tells the user that the server of a calendar has no place for
	// details of todos, once for each calendar.
	Lacks func(calendar string, details []source.Detail)
	// Stands is told how what an account is used for stands, after each look at
	// its servers, never of two at once.
	Stands func(account string, of Use, at keeper.Standing)
	Log    func(error)
}

// product is who made a calendar (PRODID).
const product = "-//lys//lys-calendar//EN"

// How often to look for what changed where nothing tells.
const (
	pollWeb = time.Hour
	pollDAV = 15 * time.Minute
)

// icsFiles are those of a calendar that is a folder.
func icsFiles() vdir.Files {
	return vdir.Files{Type: mediatype.Calendar, Extensions: []string{ical.Extension}}
}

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

	turns    keeper.Turns
	undoing  *undolog.Log[calendarapi.Token]
	keeper   *keeper.Keeper[calendarapi.CalendarID]
	followed keeper.Accounts
	// telling is held from looking how an account stands to having told it.
	telling sync.Mutex

	mu       sync.Mutex
	accounts map[string]Account
	people   []ical.Person
	// removing are the calendars whose removal can be undone.
	removing map[calendarapi.CalendarID]bool
	news     news
}

// New opens the calendars of cfg's store and keeps them until Close.
func New(ctx context.Context, cfg Config) (*Service, error) {
	s := &Service{
		cfg: cfg, store: cfg.Store, loop: make(chan func()), woken: make(chan struct{}, 1), posts: make(chan struct{}, 1),
		accounts: map[string]Account{}, news: news{entries: map[calendarapi.CalendarID]bool{}},
		undoing: undolog.From[calendarapi.Token](cfg.FirstUndo), turns: keeper.NewTurns(), followed: keeper.Accounts{After: cfg.After, NeedsSignIn: cfg.NeedsSignIn}, removing: map[calendarapi.CalendarID]bool{},
	}
	s.followed.Log = s.log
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
	s.clock, s.followed.Now = clock, clock.Now
	s.keeper = keeper.New(s.life, keeper.Config[calendarapi.CalendarID]{
		Rules: cfg.Rules, Events: follower{s}, NewID: cfg.NewID, Now: clock.Now, After: cfg.After, NeedsSignIn: cfg.NeedsSignIn, Log: s.log,
	})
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

// Close stops the syncing. The store stays open.
func (s *Service) Close() error {
	s.end()
	s.keeper.Close()
	s.followed.Stop()
	s.work.Wait()
	return s.clock.Close()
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
		ID: calendarapi.CalendarID(s.cfg.NewID()), Kind: calendarapi.Local, Holds: calendarapi.Holds{Events: true, Todos: true}, Teller: calendarapi.Asked,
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
		return remote.Local{}, keeper.Never, nil
	case calendarapi.Folder:
		return vdir.New(c.Place, icsFiles()), keeper.Never, nil
	case calendarapi.Subscription:
		u, err := source.ParseAddress(c.Place)
		if err != nil {
			return nil, 0, err
		}
		web, err := source.NewWeb(u, s.cfg.HTTP)
		return web, pollWeb, err
	case calendarapi.Contacts:
		return source.NewDays(s.cfg.Contacts, product, s.cfg.DayName), keeper.Never, nil
	case calendarapi.Online:
		return remote.NewLate(func(context.Context) (itemsync.Remote, error) {
			server, err := s.server(c)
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
	from, poll, err := s.remote(c)
	if err != nil {
		return err
	}
	kept := keeper.Collection{Items: items, Remote: from, Poll: poll, Account: c.Account, Alone: c.Kind == calendarapi.Local}
	if f, ok := from.(vdir.Folder); ok {
		kept.Watch = f.Watch
	}
	return s.keeper.Open(c.ID, kept)
}

// follower hears what became of the calendars. It implements keeper.Events.
type follower struct{ s *Service }

// Changed implements keeper.Events.
func (f follower) Changed(id calendarapi.CalendarID) { f.s.tellEntries(id) }

// Stands implements keeper.Events.
func (f follower) Stands(calendarapi.CalendarID) { f.s.tellCalendars() }

// Synced implements keeper.Events.
func (f follower) Synced(id calendarapi.CalendarID) {
	if account := f.s.keeper.Account(id); account != "" {
		f.s.tellAccount(account)
	}
}

// Conflicted implements keeper.Events.
func (f follower) Conflicted(id calendarapi.CalendarID, kept []keeper.Conflict) {
	items := make([]itemsync.ID, len(kept))
	for i, c := range kept {
		items[i] = c.Item
	}
	entries, err := f.s.store.InItems(f.s.life, id, items)
	if err != nil {
		f.s.log(err)
	}
	problems := make([]sqlstore.Problem, len(kept))
	for i, c := range kept {
		problems[i] = sqlstore.Problem{Kind: c.Kind, Collection: string(id), Item: c.Item, Copy: c.Copy, At: f.s.clock.Now()}
		if at := slices.IndexFunc(entries, func(e store.Entry) bool { return e.Item == c.Item }); at >= 0 {
			problems[i].Title = entries[at].Series.Entry.Summary
		}
	}
	if err := f.s.store.Problems().Add(f.s.life, problems...); err != nil {
		f.s.log(err)
	}
	f.s.tellEntries(id)
}

// Refused implements keeper.Events.
func (f follower) Refused(id calendarapi.CalendarID, changes []itemsync.Record) error {
	var refused []sqlstore.Problem
	for _, r := range changes {
		content := r.Edit.Content
		if content == nil && r.Base != nil {
			content = &r.Base.Content
		}
		refused = append(refused, sqlstore.Problem{Item: r.ID, Said: r.Edit.Failure, Title: f.s.summary(content), At: f.s.clock.Now()})
	}
	changed, err := f.s.store.Problems().SetRefused(f.s.life, string(id), refused)
	if changed {
		f.s.tellEntries(id)
	}
	return err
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
	if err := s.store.SetReader(ctx, digest.Reader{Zone: zone, Me: func(p ical.Person) bool { return slices.ContainsFunc(people, p.Is) }}); err != nil {
		return err
	}
	s.wake()
	return nil
}
