// Package service keeps the user's contacts: it answers who people are, changes
// their cards, syncs the address books with where they are kept, and shows the
// cards of one person as one.
package service

import (
	"context"
	"errors"
	"fmt"
	"image"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/store"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/keeper"
	"github.com/stubbedev/lys/lib/itemsync/remote"
	"github.com/stubbedev/lys/lib/itemsync/sqlstore"
	"github.com/stubbedev/lys/lib/itemsync/vdir"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/undolog"
	"github.com/stubbedev/lys/lib/vcard"
)

// Collection is an address book as a server has it. Place is where, and names it
// among the server's.
type Collection struct {
	Place    string
	Name     string
	ReadOnly bool
}

// Server is where the address books of an account are.
type Server interface {
	Collections(ctx context.Context) ([]Collection, error)
	Remote(place string) itemsync.Remote
	Rename(ctx context.Context, place, name string) error
	// Groups reports a server that has groups.
	Groups() bool
}

// Account is an account of the user's that has address books on Server.
type Account struct {
	ID     string
	Server Server
}

// Signals are told what changed.
type Signals interface {
	People(books []contactsapi.BookID)
	Books(all []contactsapi.Book)
}

// Config is what a Service is made of.
type Config struct {
	Store   *store.Store
	Signals Signals
	Now     func() time.Time
	// After is a channel that gets a value once d passed, of time awake.
	After func(d time.Duration) <-chan time.Time
	NewID func() string
	// FirstUndo is where the tokens of changes are counted from, another in each
	// run.
	FirstUndo uint64
	// NeedsSignIn reports a failure that signing in mends.
	NeedsSignIn func(error) bool
	// Decode is the picture that a file of one has.
	Decode func(data []byte) (image.Image, error)
	// Fetch is the file at an address on the web.
	Fetch func(ctx context.Context, address string) ([]byte, error)
	// LocalName is what the address book that is always there is first called.
	LocalName string
	// Stands is told how the address books of an account stand, after each look
	// at its server, never of two at once.
	Stands func(account string, at keeper.Standing)
	Log    func(error)
}

// pollDAV is how often a server is asked what changed.
const pollDAV = 15 * time.Minute

// Extensions are those of the files of contacts in a folder, the first that of a
// new one.
func Extensions() []string { return []string{".vcf", ".vcard"} }

func files() vdir.Files { return vdir.Files{Type: mediatype.VCard, Extensions: Extensions()} }

// Service keeps the contacts.
type Service struct {
	cfg   Config
	store *store.Store

	life  context.Context
	end   context.CancelFunc
	work  sync.WaitGroup
	woken chan struct{}

	turns    keeper.Turns
	undoing  *undolog.Log[contactsapi.Token]
	keeper   *keeper.Keeper[contactsapi.BookID]
	followed keeper.Accounts
	faces    faces
	// telling is held from looking how an account stands to having told it.
	telling sync.Mutex

	mu       sync.Mutex
	accounts map[string]Account
	news     news
}

// news is what changed and was not told of yet.
type news struct {
	people map[contactsapi.BookID]bool
	books  bool
}

// New opens the address books of cfg's store and keeps them until Close.
func New(ctx context.Context, cfg Config) (*Service, error) {
	s := &Service{
		cfg: cfg, store: cfg.Store, woken: make(chan struct{}, 1), accounts: map[string]Account{}, news: news{people: map[contactsapi.BookID]bool{}},
		undoing: undolog.From[contactsapi.Token](cfg.FirstUndo), turns: keeper.NewTurns(), followed: keeper.Accounts{After: cfg.After, Now: cfg.Now, NeedsSignIn: cfg.NeedsSignIn},
	}
	s.followed.Log = s.log
	s.life, s.end = context.WithCancel(context.WithoutCancel(ctx))
	s.keeper = keeper.New(s.life, keeper.Config[contactsapi.BookID]{
		Rules: vcard.Rules{}, Events: follower{s}, NewID: cfg.NewID, Now: cfg.Now, After: cfg.After, NeedsSignIn: cfg.NeedsSignIn, Log: s.log,
	})
	if err := s.start(ctx); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

func (s *Service) start(ctx context.Context) error {
	removed, err := s.store.Removed(ctx)
	if err != nil {
		return err
	}
	for _, b := range removed {
		if err := s.store.Forget(ctx, b.ID); err != nil {
			return err
		}
	}
	if err := s.store.Tidy(ctx); err != nil {
		return err
	}
	all, err := s.store.Books(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(all, func(b store.Book) bool { return b.Kind == contactsapi.Local }) {
		own := store.Book{ID: contactsapi.BookID(s.cfg.NewID()), Kind: contactsapi.Local, Name: s.cfg.LocalName}
		if err := s.store.AddBook(ctx, own); err != nil {
			return err
		}
		all = append(all, own)
	}
	for _, b := range all {
		if err := s.open(ctx, b); err != nil {
			return err
		}
	}
	s.work.Go(s.herald)
	return nil
}

// Close stops the syncing. The store stays open.
func (s *Service) Close() error {
	s.end()
	s.keeper.Close()
	s.followed.Stop()
	s.work.Wait()
	return nil
}

// log says what failed, but for what the service's end cut short.
func (s *Service) log(err error) {
	if s.life.Err() == nil {
		s.cfg.Log(err)
	}
}

// remote is where an address book is kept.
func (s *Service) remote(b store.Book) (itemsync.Remote, time.Duration, error) {
	switch b.Kind {
	case contactsapi.Local:
		return remote.Local{}, keeper.Never, nil
	case contactsapi.Folder:
		return vdir.New(b.Place, files()), keeper.Never, nil
	case contactsapi.Online:
		return remote.NewLate(func(context.Context) (itemsync.Remote, error) {
			server, err := s.server(b.Account)
			if err != nil {
				return nil, err
			}
			return server.Remote(b.Place), nil
		}), pollDAV, nil
	default:
		return nil, 0, fmt.Errorf("the address book %q is kept in a way there is none of, %q", b.Name, b.Kind)
	}
}

// open syncs an address book from now on.
func (s *Service) open(ctx context.Context, b store.Book) error {
	items, err := s.store.Items(ctx, b.ID)
	if err != nil {
		return err
	}
	from, poll, err := s.remote(b)
	if err != nil {
		return err
	}
	kept := keeper.Collection{Items: items, Remote: from, Poll: poll, Account: b.Account, Alone: b.Kind == contactsapi.Local}
	if f, ok := from.(vdir.Folder); ok {
		kept.Watch = f.Watch
	}
	return s.keeper.Open(b.ID, kept)
}

// follower hears what became of the address books. It implements keeper.Events.
type follower struct{ s *Service }

// Changed implements keeper.Events.
func (f follower) Changed(id contactsapi.BookID) { f.s.tellPeople(id) }

// Stands implements keeper.Events.
func (f follower) Stands(contactsapi.BookID) { f.s.tellBooks() }

// Synced implements keeper.Events.
func (f follower) Synced(id contactsapi.BookID) {
	if account := f.s.keeper.Account(id); account != "" {
		f.s.tellAccount(account)
	}
}

// Conflicted implements keeper.Events.
func (f follower) Conflicted(id contactsapi.BookID, kept []keeper.Conflict) {
	items := make([]itemsync.ID, len(kept))
	for i, c := range kept {
		items[i] = c.Item
	}
	cards, err := f.s.store.Contents(f.s.life, id, items)
	if err != nil {
		f.s.log(err)
	}
	problems := make([]sqlstore.Problem, len(kept))
	for i, c := range kept {
		problems[i] = sqlstore.Problem{Kind: c.Kind, Collection: string(id), Item: c.Item, Copy: c.Copy, At: f.s.cfg.Now(), Title: title(cards[c.Item])}
	}
	if err := f.s.store.Problems().Add(f.s.life, problems...); err != nil {
		f.s.log(err)
	}
	f.s.tellPeople(id)
}

// Refused implements keeper.Events.
func (f follower) Refused(id contactsapi.BookID, changes []itemsync.Record) error {
	var refused []sqlstore.Problem
	for _, r := range changes {
		p := sqlstore.Problem{Item: r.ID, Said: r.Edit.Failure, At: f.s.cfg.Now()}
		if r.Edit.Content != nil {
			p.Title = title(*r.Edit.Content)
		} else if r.Base != nil {
			p.Title = title(r.Base.Content)
		}
		refused = append(refused, p)
	}
	changed, err := f.s.store.Problems().SetRefused(f.s.life, string(id), refused)
	if changed {
		f.s.tellPeople(id)
	}
	return err
}

// title is what content is called, "" for what does not read.
func title(content itemsync.Content) string {
	cards, err := vcard.Read([]byte(content.Data))
	if err != nil || len(cards) == 0 {
		return ""
	}
	return cards[0].DisplayName()
}

func (s *Service) wake() {
	select {
	case s.woken <- struct{}{}:
	default:
	}
}

// tellPeople has the people of address books be told to have changed, once for
// changes that come together.
func (s *Service) tellPeople(ids ...contactsapi.BookID) {
	s.mu.Lock()
	for _, id := range ids {
		s.news.people[id] = true
	}
	s.mu.Unlock()
	s.wake()
}

func (s *Service) tellBooks() {
	s.mu.Lock()
	s.news.books = true
	s.mu.Unlock()
	s.wake()
}

// herald tells what changed.
func (s *Service) herald() {
	for {
		select {
		case <-s.life.Done():
			return
		case <-s.woken:
		}
		s.mu.Lock()
		told := s.news
		s.news = news{people: map[contactsapi.BookID]bool{}}
		s.mu.Unlock()
		if told.books {
			if all, err := s.Books(s.life); err != nil {
				s.log(err)
			} else {
				s.cfg.Signals.Books(all)
			}
		}
		if len(told.people) > 0 {
			s.cfg.Signals.People(slices.Sorted(maps.Keys(told.people)))
		}
	}
}

// refusal is err as the clients of the service know it.
func refusal(err error) error {
	if err == nil {
		return nil
	}
	if _, named := errors.AsType[*dbusx.NamedError](err); named {
		return err
	}
	for _, known := range [...]struct {
		is error
		as *dbusx.NamedError
	}{
		{keeper.ErrNotKept, contactsapi.ErrNoSuchBook},
		{store.ErrNoBook, contactsapi.ErrNoSuchBook},
		{store.ErrNoGroup, contactsapi.ErrNoSuchGroup},
		{vcard.ErrCard, dbusx.ErrInvalidArgs},
		{itemsync.ErrChanged, contactsapi.ErrChanged},
	} {
		if errors.Is(err, known.is) {
			return known.as.Errorf("%v", err)
		}
	}
	return err
}

// changing makes a change in its turn, and gives what undoes it a Token.
func (s *Service) changing(ctx context.Context, do func() (undo, error)) (contactsapi.Token, error) {
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	back, err := do()
	if err != nil {
		return "", refusal(err)
	}
	return s.undoing.Add(back), nil
}

// undo undoes a change, and gives what undoes that.
type undo = undolog.Step

// both undoes two changes, the later first.
func both(first, later undo) undo {
	return func(ctx context.Context) (undo, error) {
		laterAgain, err := later(ctx)
		if err != nil {
			return nil, err
		}
		firstAgain, err := first(ctx)
		if err != nil {
			return nil, err
		}
		return both(laterAgain, firstAgain), nil
	}
}

// Undo undoes a change.
func (s *Service) Undo(ctx context.Context, token contactsapi.Token) (contactsapi.Token, error) {
	return s.changing(ctx, func() (undo, error) {
		u, ok := s.undoing.Take(token)
		if !ok {
			return nil, contactsapi.ErrNoUndo
		}
		return u(ctx)
	})
}
