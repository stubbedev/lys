package imapsync

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/lib/backoff"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/envelope"
	"github.com/stubbedev/lys/mail/imapsync/greeting"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/rawcache"
	"github.com/stubbedev/lys/mail/store"
	"github.com/stubbedev/lys/mail/third_party/goimap"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapclient"
)

type Status struct {
	State mailapi.State
	Err   error
}

type Events interface {
	Status(id accountsapi.ID, s Status)
	// Synced is told each time every folder was looked at.
	Synced(id accountsapi.ID)
	Counts(id accountsapi.ID, folder string, unread uint32)
	NewMail(id accountsapi.ID, folder string, msgs []store.Summary)
}

type shown struct {
	Events
	account accountsapi.Account
}

func (s shown) Counts(id accountsapi.ID, folder string, unread uint32) {
	if !s.account.Mail.Hides(folder) {
		s.Events.Counts(id, folder, unread)
	}
}

func (s shown) NewMail(id accountsapi.ID, folder string, msgs []store.Summary) {
	if !s.account.Mail.Hides(folder) {
		s.Events.NewMail(id, folder, msgs)
	}
}

type Excerpter interface {
	Excerpts(ctx context.Context, raws []body.Message) ([]string, error)
}

type Backoff struct {
	backoff.Exponential
	Attempts int
}

const DefaultIdleRefresh = 10 * time.Minute

type Prefetch struct {
	Messages int
	Bytes    int64
}

var DefaultPrefetch = Prefetch{Messages: 20, Bytes: 16 << 20}

type Credentials interface {
	Login(ctx context.Context, c *imapclient.Client, username string) error
}

type Password func(ctx context.Context) ([]byte, error)

func (p Password) Login(ctx context.Context, c *imapclient.Client, username string) error {
	password, err := p(ctx)
	if err != nil {
		return err
	}
	defer clear(password)
	return c.Login(username, string(password)).Wait()
}

type Config struct {
	Account     accountsapi.Account
	Dial        Dialer
	Credentials Credentials
	Store       *store.Store
	Excerpts    Excerpter
	Cache       *rawcache.Cache
	Prefetch    Prefetch
	Events      Events
	Backoff     Backoff
	IdleRefresh time.Duration
	Log         *log.Logger
}

var (
	ErrOffline  = errors.New("not connected")
	ErrAuth     = errors.New("the server refused the login")
	ErrGaveUp   = errors.New("gave up reconnecting")
	ErrNoFolder = errors.New("no such folder")
)

type Error struct {
	Account accountsapi.ID
	Folder  string
	Op      string
	Err     error
}

func (e *Error) Error() string {
	if e.Folder == "" {
		return fmt.Sprintf("account %s: %s: %v", e.Account, e.Op, e.Err)
	}
	return fmt.Sprintf("account %s: folder %q: %s: %v", e.Account, e.Folder, e.Op, e.Err)
}

func (e *Error) Unwrap() error { return e.Err }

type request struct {
	do   func(ctx context.Context, c *conn) error
	done chan error
}

type Engine struct {
	cfg      Config
	id       store.AccountID
	requests chan request
	kick     chan struct{}
	dirty    chan struct{}
	stopped  chan struct{}
	status   atomic.Pointer[Status]
	pulling  sync.Mutex
	pulls    map[store.FolderID]*pulled
}

func New(ctx context.Context, cfg Config) (*Engine, error) {
	if cfg.Dial == nil || cfg.Credentials == nil || cfg.Store == nil || cfg.Excerpts == nil || cfg.Cache == nil || cfg.Events == nil || cfg.Log == nil {
		return nil, fmt.Errorf("account %s: an engine needs a dialer, credentials, a store, an excerpter, a message cache, events and a log", cfg.Account.ID)
	}
	if cfg.Prefetch.Messages < 0 || cfg.Prefetch.Messages > store.MaxPage || cfg.Prefetch.Bytes < 0 {
		return nil, fmt.Errorf("account %s: a prefetch of %d messages in %d bytes: want 0 to %d messages and bytes not negative", cfg.Account.ID, cfg.Prefetch.Messages, cfg.Prefetch.Bytes, store.MaxPage)
	}
	if err := cfg.Backoff.Check(); err != nil {
		return nil, fmt.Errorf("account %s: backoff: %w", cfg.Account.ID, err)
	}
	if cfg.Backoff.Attempts < 1 {
		return nil, fmt.Errorf("account %s: backoff: %d attempts: want at least one", cfg.Account.ID, cfg.Backoff.Attempts)
	}
	if cfg.Account.Mail.Poll <= 0 || cfg.Account.Mail.InitialFetch == 0 {
		return nil, fmt.Errorf("account %s: a poll of %v and an initial fetch of %d: want both positive", cfg.Account.ID, cfg.Account.Mail.Poll, cfg.Account.Mail.InitialFetch)
	}
	if cfg.IdleRefresh <= 0 {
		return nil, fmt.Errorf("account %s: an idle refresh of %v is not positive", cfg.Account.ID, cfg.IdleRefresh)
	}
	id, err := cfg.Store.EnsureAccount(ctx, string(cfg.Account.ID))
	if err != nil {
		return nil, &Error{Account: cfg.Account.ID, Op: "open the store", Err: err}
	}
	cfg.Events = shown{Events: cfg.Events, account: cfg.Account}
	e := &Engine{cfg: cfg, id: id, requests: make(chan request), kick: make(chan struct{}, 1), dirty: make(chan struct{}, 1), stopped: make(chan struct{}), pulls: map[store.FolderID]*pulled{}}
	e.status.Store(&Status{State: mailapi.StateOffline})
	return e, nil
}

func (e *Engine) AccountID() store.AccountID { return e.id }

func (e *Engine) Status() Status { return *e.status.Load() }

func (e *Engine) setStatus(s Status) {
	e.status.Store(&s)
	e.cfg.Events.Status(e.cfg.Account.ID, s)
}

func (e *Engine) Kick() { signal(e.kick) }

func signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (e *Engine) fail(folder, op string, err error) error {
	if _, ok := errors.AsType[*Error](err); ok {
		return err
	}
	return &Error{Account: e.cfg.Account.ID, Folder: folder, Op: op, Err: err}
}

func (e *Engine) Run(ctx context.Context) {
	defer close(e.stopped)
	attempt := 0
	for {
		healthy, err := e.session(ctx)
		if ctx.Err() != nil {
			e.setStatus(Status{State: mailapi.StateOffline})
			return
		}
		if healthy {
			attempt = 0
		}
		attempt++
		signIn := errors.Is(err, accountsapi.ErrSignIn) || errors.Is(err, accountsapi.ErrNotAllowed) || errors.Is(err, accountsapi.ErrNoClient)
		terminal := signIn || errors.Is(err, ErrAuth) || errors.Is(err, accountsapi.ErrNoPassword)
		if terminal || attempt > e.cfg.Backoff.Attempts {
			if !terminal {
				err = fmt.Errorf("%w after %d attempts: %w", ErrGaveUp, e.cfg.Backoff.Attempts, err)
			}
			state := mailapi.StateFailed
			if signIn {
				state = mailapi.StateSignIn
			}
			e.cfg.Log.Printf("lys-mail: %v; waiting to be asked to sync", err)
			e.setStatus(Status{State: state, Err: err})
			select {
			case <-ctx.Done():
				e.setStatus(Status{State: mailapi.StateOffline})
				return
			case <-e.kick:
				attempt = 0
				continue
			}
		}
		delay := e.cfg.Backoff.Delay(attempt)
		e.cfg.Log.Printf("lys-mail: %v; reconnecting in %v (attempt %d of %d)", err, delay, attempt, e.cfg.Backoff.Attempts)
		e.setStatus(Status{State: mailapi.StateOffline, Err: err})
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			e.setStatus(Status{State: mailapi.StateOffline})
			return
		case <-e.kick:
			timer.Stop()
		case <-timer.C:
		}
	}
}

type conn struct {
	e        *Engine
	c        *imapclient.Client
	greeting *greeting.Conn
	changed  chan struct{}
	stop     func() bool
	mailbox  string
	qresync  bool
}

func (e *Engine) connect(ctx context.Context) (*conn, error) {
	changed := make(chan struct{}, 1)
	notify := func() { signal(changed) }
	opts := &imapclient.Options{
		DecodeText: envelope.Words,
		UnilateralDataHandler: &imapclient.UnilateralDataHandler{
			Expunge:  func(uint32) { notify() },
			Vanished: func(imap.UIDSet, bool) { notify() },
			Mailbox:  func(*imapclient.UnilateralDataMailbox) { notify() },
			Fetch: func(m *imapclient.FetchMessageData) {
				_, _ = m.Collect()
				notify()
			},
		},
	}
	c, greeted, err := e.cfg.Dial(ctx, opts)
	if err != nil {
		return nil, e.fail("", "connect", err)
	}
	cn := &conn{e: e, c: c, greeting: greeted, changed: changed}
	cn.stop = context.AfterFunc(ctx, func() { _ = c.Close() })
	if err := e.cfg.Credentials.Login(ctx, c, e.cfg.Account.Mail.IMAP.Username); err != nil {
		cn.close()
		if _, ok := errors.AsType[*imap.Error](err); ok {
			return nil, e.fail("", "log in as "+e.cfg.Account.Mail.IMAP.Username, fmt.Errorf("%w: %w", ErrAuth, err))
		}
		return nil, e.fail("", "log in as "+e.cfg.Account.Mail.IMAP.Username, err)
	}
	if c.Caps().Has(imap.CapQResync) {
		if _, err := c.Enable(imap.CapQResync).Wait(); err != nil {
			cn.close()
			return nil, e.fail("", "enable QRESYNC", err)
		}
		cn.qresync = true
	}
	return cn, nil
}

func (c *conn) close() {
	c.stop()
	_ = c.c.Close()
}

func (c *conn) caps() imap.CapSet { return c.c.Caps() }

func roleOf(a accountsapi.Account, l *imap.ListData) mailapi.Role {
	if strings.EqualFold(l.Mailbox, mailapi.Inbox) {
		return mailapi.RoleInbox
	}
	named := [...]struct {
		name string
		attr imap.MailboxAttr
		role mailapi.Role
	}{
		{a.Mail.Archive, imap.MailboxAttrArchive, mailapi.RoleArchive},
		{a.Mail.Trash, imap.MailboxAttrTrash, mailapi.RoleTrash},
		{a.Mail.Sent, imap.MailboxAttrSent, mailapi.RoleSent},
		{a.Mail.Drafts, imap.MailboxAttrDrafts, mailapi.RoleDrafts},
		{"", imap.MailboxAttrJunk, mailapi.RoleJunk},
	}
	for _, n := range named {
		if n.name != "" && l.Mailbox == n.name {
			return n.role
		}
	}
	for _, attr := range l.Attrs {
		for _, n := range named {
			if n.name == "" && attr == n.attr {
				return n.role
			}
		}
	}
	return mailapi.RoleNone
}

func selectable(l *imap.ListData) bool {
	for _, a := range l.Attrs {
		if a == imap.MailboxAttrNoSelect || a == imap.MailboxAttrNonExistent {
			return false
		}
	}
	return true
}

type server uint8

const (
	otherServer server = iota
	exchangeServer
)

const exchangeGreeting = "Microsoft Exchange"

var exchangeNonMail = [...]string{"Calendar", "Contacts", "Conversation History", "Journal", "Notes", "Outbox", "Sync Issues", "Tasks"}

func identify(greeting string) server {
	if strings.Contains(greeting, exchangeGreeting) {
		return exchangeServer
	}
	return otherServer
}

func (s server) holdsMail(l *imap.ListData) bool {
	if s != exchangeServer {
		return true
	}
	for _, n := range exchangeNonMail {
		if l.Mailbox == n || l.Delim != 0 && strings.HasPrefix(l.Mailbox, n+string(l.Delim)) {
			return false
		}
	}
	return true
}

func delim(l *imap.ListData) string {
	if l.Delim == 0 {
		return ""
	}
	return string(l.Delim)
}

func syncedFolders(a accountsapi.Account, s server, lists []*imap.ListData) []store.Mailbox {
	out := make([]store.Mailbox, 0, len(lists))
	for _, l := range lists {
		name := l.Mailbox
		if strings.EqualFold(name, mailapi.Inbox) {
			name = mailapi.Inbox
		}
		if !selectable(l) || !a.Mail.Watches(name) && (a.Mail.Hides(name) || !s.holdsMail(l)) {
			continue
		}
		out = append(out, store.Mailbox{Name: name, Role: roleOf(a, l), Delim: delim(l)})
	}
	return out
}

func (c *conn) syncFolders(ctx context.Context) ([]store.Folder, error) {
	e := c.e
	srv := identify(c.greeting.Text())
	lists, err := c.c.List("", "*", nil).Collect()
	if err != nil {
		return nil, e.fail("", "list the folders", err)
	}
	synced := syncedFolders(e.cfg.Account, srv, lists)
	if err := e.cfg.Store.UpsertFolders(ctx, e.id, synced); err != nil {
		return nil, e.fail("", "store the folders", err)
	}
	seen := make(map[string]bool, len(synced))
	for _, m := range synced {
		seen[m.Name] = true
	}
	folders, err := e.cfg.Store.Folders(ctx, e.id)
	if err != nil {
		return nil, e.fail("", "list the stored folders", err)
	}
	kept := folders[:0]
	for _, f := range folders {
		if seen[f.Name] {
			kept = append(kept, f)
			continue
		}
		if err := e.cfg.Store.DropFolder(ctx, f.ID); err != nil {
			return nil, e.fail(f.Name, "drop the folder the server no longer has", err)
		}
		if err := e.cfg.Cache.DropFolder(e.cached(f.Name)); err != nil {
			return nil, e.fail(f.Name, "drop the folder the server no longer has", err)
		}
	}
	return kept, nil
}

func (e *Engine) session(ctx context.Context) (healthy bool, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	e.setStatus(Status{State: mailapi.StateSyncing})
	main, err := e.connect(ctx)
	if err != nil {
		return false, err
	}
	defer main.close()
	folders, err := main.syncFolders(ctx)
	if err != nil {
		return false, err
	}
	if err := main.push(ctx); err != nil {
		return false, err
	}
	var inbox store.Folder
	var watched, polled []store.Folder
	for _, f := range folders {
		switch {
		case f.Name == mailapi.Inbox:
			inbox = f
		case e.cfg.Account.Mail.Watches(f.Name):
			watched = append(watched, f)
		default:
			polled = append(polled, f)
		}
	}
	if inbox.ID == 0 {
		return false, e.fail(mailapi.Inbox, "find the inbox", ErrNoFolder)
	}
	for _, w := range e.cfg.Account.Mail.Watch {
		if w != mailapi.Inbox && !slices.ContainsFunc(watched, func(f store.Folder) bool { return f.Name == w }) {
			e.cfg.Log.Printf("lys-mail: account %s: the watched folder %q is not on the server", e.cfg.Account.ID, w)
		}
	}
	for _, f := range slices.Concat([]store.Folder{inbox}, watched, polled) {
		if err := main.sync(ctx, f.ID); err != nil {
			return false, err
		}
	}
	var wg sync.WaitGroup
	errs := make(chan error, len(watched))
	for _, f := range watched {
		wg.Go(func() { errs <- e.watch(ctx, f.ID) })
	}
	defer func() {
		cancel()
		wg.Wait()
	}()
	e.cfg.Events.Synced(e.cfg.Account.ID)
	e.setStatus(Status{State: mailapi.StateOnline})
	return true, main.serve(ctx, inbox.ID, folders, watched, errs)
}

func (c *conn) poll(ctx context.Context, before, watched []store.Folder) ([]store.Folder, error) {
	folders, err := c.syncFolders(ctx)
	if err != nil {
		return nil, err
	}
	for _, f := range folders {
		if f.Name == mailapi.Inbox || slices.ContainsFunc(watched, func(w store.Folder) bool { return w.ID == f.ID }) {
			continue
		}
		if err := c.sync(ctx, f.ID); err != nil {
			return nil, err
		}
	}
	if !slices.EqualFunc(before, folders, sameFolder) {
		c.e.setStatus(Status{State: mailapi.StateOnline})
	}
	c.e.cfg.Events.Synced(c.e.cfg.Account.ID)
	return folders, nil
}

func sameFolder(a, b store.Folder) bool { return a.ID == b.ID && a.Role == b.Role }

func (e *Engine) watch(ctx context.Context, folder store.FolderID) error {
	c, err := e.connect(ctx)
	if err != nil {
		return err
	}
	defer c.close()
	for {
		if err := c.sync(ctx, folder); err != nil {
			return err
		}
		if _, _, err := c.idle(ctx, folder, nil, nil); err != nil {
			return err
		}
	}
}

func (c *conn) serve(ctx context.Context, inbox store.FolderID, folders, watched []store.Folder, watchers <-chan error) error {
	e := c.e
	ticks := time.NewTicker(e.cfg.Account.Mail.Poll)
	defer ticks.Stop()
	for {
		if err := c.sync(ctx, inbox); err != nil {
			return err
		}
		if err := c.prefetch(ctx, inbox); err != nil {
			return err
		}
		req, polling, err := c.idle(ctx, inbox, ticks.C, watchers)
		if err != nil {
			return err
		}
		if err := c.push(ctx); err != nil {
			return err
		}
		if req != nil {
			req.done <- req.do(ctx, c)
		}
		if polling {
			if folders, err = c.poll(ctx, folders, watched); err != nil {
				return err
			}
		}
	}
}

func (c *conn) idle(ctx context.Context, folder store.FolderID, poll <-chan time.Time, watchers <-chan error) (*request, bool, error) {
	e := c.e
	var requests chan request
	var kick, dirty chan struct{}
	if poll != nil {
		requests, kick, dirty = e.requests, e.kick, e.dirty
	}
	f, err := e.cfg.Store.Folder(ctx, folder)
	if err != nil {
		return nil, false, e.fail("", "read the folder", err)
	}
	var cmd *imapclient.IdleCommand
	if c.caps().Has(imap.CapIdle) {
		if cmd, err = c.c.Idle(); err != nil {
			return nil, false, e.fail(f.Name, "idle", err)
		}
	}
	refresh := time.NewTimer(e.cfg.IdleRefresh)
	defer refresh.Stop()
	var req *request
	polling := false
	var waitErr error
	select {
	case <-ctx.Done():
		waitErr = ctx.Err()
	case <-c.c.Closed():
		waitErr = errors.New("the server closed the connection")
	case <-c.changed:
	case <-refresh.C:
	case r := <-requests:
		req = &r
	case <-poll:
		polling = true
	case <-kick:
		polling = true
	case <-dirty:
	case werr := <-watchers:
		waitErr = werr
	}
	if cmd != nil {
		if err := errors.Join(cmd.Close(), cmd.Wait()); err != nil && waitErr == nil {
			waitErr = err
		}
	} else if waitErr == nil {
		if err := c.c.Noop().Wait(); err != nil {
			waitErr = err
		}
	}
	if waitErr != nil {
		if req != nil {
			req.done <- e.fail(f.Name, "idle", waitErr)
		}
		return nil, false, e.fail(f.Name, "idle", waitErr)
	}
	return req, polling, nil
}

func (e *Engine) do(ctx context.Context, op string, fn func(ctx context.Context, c *conn) error) error {
	if s := e.Status(); s.State != mailapi.StateOnline {
		err := ErrOffline
		if s.Err != nil {
			err = fmt.Errorf("%w: %w", ErrOffline, s.Err)
		}
		return &Error{Account: e.cfg.Account.ID, Op: op, Err: err}
	}
	r := request{do: fn, done: make(chan error, 1)}
	select {
	case e.requests <- r:
	case <-e.stopped:
		return &Error{Account: e.cfg.Account.ID, Op: op, Err: ErrOffline}
	case <-ctx.Done():
		return &Error{Account: e.cfg.Account.ID, Op: op, Err: ctx.Err()}
	}
	select {
	case err := <-r.done:
		return err
	case <-e.stopped:
		return &Error{Account: e.cfg.Account.ID, Op: op, Err: ErrOffline}
	case <-ctx.Done():
		return &Error{Account: e.cfg.Account.ID, Op: op, Err: ctx.Err()}
	}
}
