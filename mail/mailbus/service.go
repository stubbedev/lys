package mailbus

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/imapsync"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/rawcache"
	"github.com/stubbedev/lys/mail/store"
)

const MaxIDs = 1000

type Engine interface {
	AccountID() store.AccountID
	Status() imapsync.Status
	Run(ctx context.Context)
	Kick()
	SetSeen(ctx context.Context, locs []store.Location, seen bool) error
	SetFlagged(ctx context.Context, locs []store.Location, flagged bool) error
	Move(ctx context.Context, locs []store.Location, to imapsync.Destination) ([]imapsync.Moved, error)
	Archive(ctx context.Context, locs []store.Location) error
	Delete(ctx context.Context, locs []store.Location) error
	Raw(ctx context.Context, loc store.Location) ([]byte, error)
	Header(ctx context.Context, loc store.Location) ([]byte, error)
	SetAnswered(ctx context.Context, locs []store.Location) error
	Append(ctx context.Context, role mailapi.Role, raw []byte, flags store.Flags) (store.MessageID, error)
	Expunge(ctx context.Context, locs []store.Location) error
}

type Parser interface {
	Body(ctx context.Context, raw []byte) (body.Body, error)
	Display(ctx context.Context, raw []byte) (body.Display, error)
	Part(ctx context.Context, raw []byte, part string) ([]byte, error)
}

type Fetcher interface {
	Fetch(ctx context.Context, urls []string) ([]body.Resource, error)
}

type entry struct {
	account accountsapi.Account
	engine  Engine
	stop    context.CancelFunc
	done    <-chan struct{}
}

type Config struct {
	Store     *store.Store
	Cache     *rawcache.Cache
	Parser    Parser
	Remote    Fetcher
	Log       *log.Logger
	EngineFor EngineFor
	Report    Report
	SenderFor SenderFor
	Now       func() time.Time
	Random    io.Reader
}

type Service struct {
	conn      *dbus.Conn
	store     *store.Store
	cache     *rawcache.Cache
	parser    Parser
	remote    Fetcher
	log       *log.Logger
	engineFor EngineFor
	report    Report
	senderFor SenderFor
	now       func() time.Time
	random    io.Reader
	applying  sync.Mutex
	accounts  atomic.Pointer[[]entry]

	telling sync.Mutex
	synced  map[accountsapi.ID]time.Time
}

type EngineFor func(ctx context.Context, a accountsapi.Account, events imapsync.Events) (Engine, error)

// Report tells the accounts how Mail does with one of them.
type Report func(st accountsapi.Status) error

func NewService(conn *dbus.Conn, cfg Config) *Service {
	s := &Service{conn: conn, store: cfg.Store, cache: cfg.Cache, parser: cfg.Parser, remote: cfg.Remote, log: cfg.Log, engineFor: cfg.EngineFor, report: cfg.Report, senderFor: cfg.SenderFor, now: cfg.Now, random: cfg.Random, synced: map[accountsapi.ID]time.Time{}}
	s.accounts.Store(&[]entry{})
	return s
}

func (s *Service) entries() []entry { return *s.accounts.Load() }

func (s *Service) publish(list []entry) { s.accounts.Store(&list) }

func sameMailbox(a, b accountsapi.Account) bool {
	return a.Mail.IMAP.Host == b.Mail.IMAP.Host && a.Mail.IMAP.Username == b.Mail.IMAP.Username
}

func stopAll(list []entry) {
	for _, e := range list {
		e.stop()
	}
	for _, e := range list {
		<-e.done
	}
}

func (s *Service) start(ctx context.Context, a accountsapi.Account) (entry, error) {
	eng, err := s.engineFor(ctx, a, s)
	if err != nil {
		return entry{}, err
	}
	run, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		eng.Run(run)
	}()
	return entry{account: a, engine: eng, stop: stop, done: done}, nil
}

func (s *Service) Apply(ctx context.Context, accounts []accountsapi.Account) error {
	s.applying.Lock()
	defer s.applying.Unlock()
	configured := func(id accountsapi.ID) (accountsapi.Account, bool) {
		at := slices.IndexFunc(accounts, func(a accountsapi.Account) bool { return a.ID == id })
		if at < 0 {
			return accountsapi.Account{}, false
		}
		return accounts[at], true
	}
	before := s.entries()
	var kept, stopping []entry
	var moved []accountsapi.ID
	for _, e := range before {
		next, ok := configured(e.account.ID)
		switch {
		case ok && next.Equal(e.account):
			kept = append(kept, e)
		case ok && !sameMailbox(next, e.account):
			moved = append(moved, e.account.ID)
			stopping = append(stopping, e)
		default:
			stopping = append(stopping, e)
		}
	}
	s.publish(kept)
	stopAll(stopping)
	var errs []error
	for _, id := range moved {
		if err := s.drop(ctx, id); err != nil {
			errs = append(errs, fmt.Errorf("account %s: its server changed: %w", id, err))
		}
	}
	next := make([]entry, 0, len(accounts))
	for _, a := range accounts {
		if at := slices.IndexFunc(kept, func(e entry) bool { return e.account.ID == a.ID }); at >= 0 {
			next = append(next, kept[at])
			continue
		}
		e, err := s.start(ctx, a)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		next = append(next, e)
	}
	s.publish(next)
	errs = append(errs, s.dropUnconfigured(ctx, accounts))
	if slices.EqualFunc(before, next, func(a, b entry) bool { return a.engine == b.engine }) {
		return errors.Join(errs...)
	}
	s.emit(mailapi.AccountsChanged.Emit(s.conn, mailapi.ServiceAddress.Path, mailapi.AccountsEvent{Accounts: s.list()}))
	return errors.Join(errs...)
}

func (s *Service) dropUnconfigured(ctx context.Context, accounts []accountsapi.Account) error {
	stored, err := s.store.Accounts(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, a := range stored {
		if slices.ContainsFunc(accounts, func(c accountsapi.Account) bool { return string(c.ID) == a.Name }) {
			continue
		}
		errs = append(errs, s.drop(ctx, accountsapi.ID(a.Name)))
	}
	return errors.Join(errs...)
}

func (s *Service) drop(ctx context.Context, id accountsapi.ID) error {
	s.telling.Lock()
	delete(s.synced, id)
	s.telling.Unlock()
	return errors.Join(s.store.DropAccount(ctx, string(id)), s.cache.DropAccount(id))
}

func (s *Service) Close() {
	s.applying.Lock()
	defer s.applying.Unlock()
	running := s.entries()
	s.publish(nil)
	stopAll(running)
}

func (s *Service) Follow(ctx context.Context, accounts accountsapi.Client) error {
	return accounts.Follow(ctx, accountsapi.Follower{
		Accounts:    func(all []accountsapi.Account) { s.reload(ctx, accountsapi.Using(all, accountsapi.ServiceMail)) },
		Credentials: s.retry,
		Sync:        s.retry,
		Failed: func(err error) {
			s.log.Printf("lys-mail: %v; keeping the %d running accounts", err, len(s.entries()))
		},
	})
}

func (s *Service) reload(ctx context.Context, accounts []accountsapi.Account) {
	if err := s.Apply(ctx, accounts); err != nil {
		s.log.Printf("lys-mail: apply the accounts: %v", err)
	}
	for _, e := range s.entries() {
		s.tell(e.account.ID, e.engine.Status)
	}
	s.log.Printf("lys-mail: serving %d accounts", len(accounts))
}

func (s *Service) retry(id accountsapi.ID) {
	for _, e := range s.entries() {
		if e.account.ID == id {
			e.engine.Kick()
		}
	}
}

func stateOf(st imapsync.Status) accountsapi.State {
	switch st.State {
	case mailapi.StateOnline:
		return accountsapi.StateConnected
	case mailapi.StateSyncing:
		return accountsapi.StateSyncing
	case mailapi.StateSignIn:
		return accountsapi.StateSignIn
	default:
		if errors.Is(st.Err, imapsync.ErrAuth) || errors.Is(st.Err, accountsapi.ErrNoPassword) {
			return accountsapi.StateSignIn
		}
		return accountsapi.StateOffline
	}
}

func (s *Service) tell(id accountsapi.ID, now func() imapsync.Status) {
	s.telling.Lock()
	defer s.telling.Unlock()
	st := now()
	told := accountsapi.Status{Account: id, Service: accountsapi.ServiceMail, State: stateOf(st)}
	if st.Err != nil {
		told.Error = st.Err.Error()
	}
	if at, ok := s.synced[id]; ok {
		told.Synced = at.Unix()
	}
	s.emit(s.report(told))
}

func Serve(conn *dbus.Conn, s *Service) (func(), error) {
	release, err := dbusx.Serve(conn, dbusx.Service{
		Name:      mailapi.ServiceAddress.Name,
		Path:      mailapi.ServiceAddress.Path,
		Interface: mailapi.Interface,
		Methods:   methods{s: s},
		Signals:   []dbusx.SignalDecl{mailapi.CountsChanged, mailapi.NewMail, mailapi.AccountChanged, mailapi.AccountsChanged},
	})
	if err != nil {
		return nil, fmt.Errorf("serve %s: %w", mailapi.ServiceAddress.Name, err)
	}
	return release, nil
}

func (s *Service) emit(err error) {
	if err != nil {
		s.log.Printf("lys-mail: %v", err)
	}
}

func (s *Service) Status(id accountsapi.ID, st imapsync.Status) {
	ev := mailapi.AccountEvent{Account: string(id), State: st.State}
	if st.Err != nil {
		ev.Error = st.Err.Error()
	}
	s.emit(mailapi.AccountChanged.Emit(s.conn, mailapi.ServiceAddress.Path, ev))
	s.tell(id, func() imapsync.Status { return st })
}

// Synced notes when the account was last synced and says it.
func (s *Service) Synced(id accountsapi.ID) {
	s.telling.Lock()
	s.synced[id] = s.now()
	s.telling.Unlock()
	s.tell(id, func() imapsync.Status { return imapsync.Status{State: mailapi.StateOnline} })
}

func (s *Service) Counts(id accountsapi.ID, folder string, unread uint32) {
	s.emit(mailapi.CountsChanged.Emit(s.conn, mailapi.ServiceAddress.Path, mailapi.CountsEvent{Account: string(id), Folder: folder, Unread: unread}))
}

func (s *Service) NewMail(id accountsapi.ID, folder string, msgs []store.Summary) {
	list := summaries(msgs)
	for i := range list {
		list[i].Account, list[i].Folder = string(id), folder
	}
	s.emit(mailapi.NewMail.Emit(s.conn, mailapi.ServiceAddress.Path, mailapi.NewMailEvent{Account: string(id), Folder: folder, Messages: list}))
}

func (s *Service) find(id string) (entry, *dbus.Error) {
	for _, e := range s.entries() {
		if string(e.account.ID) == id {
			return e, nil
		}
	}
	return entry{}, dbusx.Refuse(fmt.Errorf("%w: %q", mailapi.ErrNoSuchAccount, id))
}

func (s *Service) byStoreID(id store.AccountID) (entry, bool) {
	for _, e := range s.entries() {
		if e.engine.AccountID() == id {
			return e, true
		}
	}
	return entry{}, false
}

func (s *Service) owner(id store.AccountID, what string) (entry, *dbus.Error) {
	e, ok := s.byStoreID(id)
	if !ok {
		return entry{}, failed(fmt.Errorf("%s: %w: its account is not configured", what, store.ErrNotFound))
	}
	return e, nil
}

func failed(err error) *dbus.Error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return dbusx.Refuse(fmt.Errorf("%w: %w", mailapi.ErrNoSuchMessage, err))
	case errors.Is(err, store.ErrNoAddress):
		return dbusx.InvalidArgs(err.Error())
	case errors.Is(err, imapsync.ErrOffline):
		return dbusx.Refuse(fmt.Errorf("%w: %w", mailapi.ErrOffline, err))
	case errors.Is(err, imapsync.ErrNoRole):
		return dbusx.Refuse(fmt.Errorf("%w: %w", mailapi.ErrNoFolder, err))
	default:
		return dbusx.Failed(err.Error())
	}
}

type methods struct{ s *Service }

func callContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), mailapi.CallTimeout)
}

func (s *Service) list() []mailapi.Account {
	running := s.entries()
	out := make([]mailapi.Account, len(running))
	for i, e := range running {
		st := e.engine.Status()
		out[i] = mailapi.Account{ID: string(e.account.ID), Name: e.account.Name, Address: e.account.Identity.Address, State: st.State}
		if st.Err != nil {
			out[i].Error = st.Err.Error()
		}
	}
	return out
}

func (m methods) Accounts() ([]mailapi.Account, *dbus.Error) { return m.s.list(), nil }

func (m methods) Folders(id string) ([]mailapi.Folder, *dbus.Error) {
	e, derr := m.s.find(id)
	if derr != nil {
		return nil, derr
	}
	ctx, cancel := callContext()
	defer cancel()
	folders, err := m.s.store.Folders(ctx, e.engine.AccountID())
	if err != nil {
		return nil, failed(fmt.Errorf("account %s: %w", id, err))
	}
	out := make([]mailapi.Folder, 0, len(folders))
	for _, f := range folders {
		if !e.account.Mail.Hides(f.Name) {
			out = append(out, mailapi.Folder{Name: f.Name, Role: f.Role, Delim: f.Delim, Unread: f.Unread})
		}
	}
	return out, nil
}

func (m methods) folder(ctx context.Context, e entry, name string) (store.Folder, *dbus.Error) {
	f, err := m.s.store.FolderByName(ctx, e.engine.AccountID(), name)
	if !errors.Is(err, store.ErrNotFound) {
		if err != nil {
			return store.Folder{}, failed(fmt.Errorf("account %s: %w", e.account.ID, err))
		}
		return f, nil
	}
	listed, lerr := m.s.store.FoldersListed(ctx, e.engine.AccountID())
	switch {
	case lerr != nil:
		return store.Folder{}, failed(fmt.Errorf("account %s: %w", e.account.ID, lerr))
	case listed:
		return store.Folder{}, dbusx.Refuse(fmt.Errorf("%w: account %s: %w", mailapi.ErrNoFolder, e.account.ID, err))
	default:
		return store.Folder{}, dbusx.Refuse(fmt.Errorf("%w: account %s: %w: the account has not listed its folders yet", mailapi.ErrNotSynced, e.account.ID, err))
	}
}

func (m methods) NewestUnread(id, folder string, limit uint32) ([]mailapi.Summary, *dbus.Error) {
	e, derr := m.s.find(id)
	if derr != nil {
		return nil, derr
	}
	if derr := pageLimit(limit); derr != nil {
		return nil, derr
	}
	ctx, cancel := callContext()
	defer cancel()
	f, derr := m.folder(ctx, e, folder)
	if derr != nil {
		return nil, derr
	}
	list, err := m.s.store.Page(ctx, f.ID, store.Filter{Read: mailapi.ReadUnread}, nil, int(limit))
	if err != nil {
		return nil, failed(fmt.Errorf("account %s: %w", id, err))
	}
	return summaries(list), nil
}

func (m methods) Envelope(id int64) (mailapi.Envelope, *dbus.Error) {
	ctx, cancel := callContext()
	defer cancel()
	msg, err := m.s.store.Message(ctx, store.MessageID(id))
	if err != nil {
		return mailapi.Envelope{}, failed(err)
	}
	e, derr := m.s.owner(msg.Account, fmt.Sprintf("message %d", id))
	if derr != nil {
		return mailapi.Envelope{}, derr
	}
	return mailapi.Envelope{
		ID: int64(msg.ID), Account: string(e.account.ID), Folder: msg.FolderName, Thread: int64(msg.Thread),
		MessageID: msg.MessageID, InReplyTo: msg.InReplyTo, Date: msg.Date.Unix(), Subject: msg.Subject,
		From: mailapi.Address(msg.From), To: addresses(msg.Recipients.To), Cc: addresses(msg.Recipients.Cc),
		ReplyTo: addresses(msg.Recipients.ReplyTo), Size: msg.Size, Flags: flags(msg.Flags),
	}, nil
}

func (m methods) locate(ctx context.Context, ids []int64) ([]store.Location, *dbus.Error) {
	if len(ids) == 0 || len(ids) > MaxIDs {
		return nil, dbusx.InvalidArgs(fmt.Sprintf("%d messages: want 1 to %d", len(ids), MaxIDs))
	}
	mids := make([]store.MessageID, len(ids))
	for i, id := range ids {
		mids[i] = store.MessageID(id)
	}
	locs, err := m.s.store.Locate(ctx, mids)
	if err != nil {
		return nil, failed(err)
	}
	return locs, nil
}

type fetched struct {
	raw  []byte
	what string
}

func (f fetched) failed(err error) *dbus.Error { return failed(fmt.Errorf("%s: %w", f.what, err)) }

type located struct {
	loc   store.Location
	entry entry
}

func (m methods) one(ctx context.Context, id int64) (located, *dbus.Error) {
	locs, derr := m.locate(ctx, []int64{id})
	if derr != nil {
		return located{}, derr
	}
	e, derr := m.s.owner(locs[0].Account, fmt.Sprintf("message %d", id))
	if derr != nil {
		return located{}, derr
	}
	return located{loc: locs[0], entry: e}, nil
}

func (l located) fetch(ctx context.Context) (fetched, *dbus.Error) {
	raw, err := l.entry.engine.Raw(ctx, l.loc)
	if err != nil {
		return fetched{}, failed(err)
	}
	return fetched{raw: raw, what: fmt.Sprintf("account %s: folder %q: message %d", l.entry.account.ID, l.loc.Name, l.loc.ID)}, nil
}

func (m methods) raw(ctx context.Context, id int64) (fetched, *dbus.Error) {
	l, derr := m.one(ctx, id)
	if derr != nil {
		return fetched{}, derr
	}
	return l.fetch(ctx)
}

func (m methods) Body(id int64) (mailapi.Body, *dbus.Error) {
	ctx, cancel := callContext()
	defer cancel()
	f, derr := m.raw(ctx, id)
	if derr != nil {
		return mailapi.Body{}, derr
	}
	b, err := m.s.parser.Body(ctx, f.raw)
	if err != nil {
		return mailapi.Body{}, f.failed(err)
	}
	return wireBody(b), nil
}

func (m methods) each(ids []int64, act func(ctx context.Context, e Engine, locs []store.Location) error) *dbus.Error {
	ctx, cancel := callContext()
	defer cancel()
	locs, derr := m.locate(ctx, ids)
	if derr != nil {
		return derr
	}
	accounts := make([]store.AccountID, 0, 1)
	for _, l := range locs {
		if !slices.Contains(accounts, l.Account) {
			accounts = append(accounts, l.Account)
		}
	}
	for _, a := range accounts {
		e, derr := m.s.owner(a, fmt.Sprintf("messages of account %d", a))
		if derr != nil {
			return derr
		}
		mine := slices.DeleteFunc(slices.Clone(locs), func(l store.Location) bool { return l.Account != a })
		if err := act(ctx, e.engine, mine); err != nil {
			return failed(err)
		}
	}
	return nil
}

func (m methods) MarkRead(ids []int64, read bool) *dbus.Error {
	return m.each(ids, func(ctx context.Context, e Engine, locs []store.Location) error { return e.SetSeen(ctx, locs, read) })
}

func (m methods) Archive(ids []int64) *dbus.Error {
	return m.each(ids, func(ctx context.Context, e Engine, locs []store.Location) error { return e.Archive(ctx, locs) })
}

func (m methods) Delete(ids []int64) *dbus.Error {
	return m.each(ids, func(ctx context.Context, e Engine, locs []store.Location) error { return e.Delete(ctx, locs) })
}

func (m methods) Sync(id string) *dbus.Error {
	e, derr := m.s.find(id)
	if derr != nil {
		return derr
	}
	e.engine.Kick()
	return nil
}
