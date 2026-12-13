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

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/envelope"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/oauth"
	"github.com/stubbedev/lys/mail/store"
)

type State int

const (
	StateOffline State = iota
	StateSyncing
	StateOnline
	StateFailed
	StateSignIn
)

func (s State) String() string {
	switch s {
	case StateSyncing:
		return mailapi.StateSyncing
	case StateOnline:
		return mailapi.StateOnline
	case StateFailed:
		return mailapi.StateFailed
	case StateSignIn:
		return mailapi.StateSignIn
	default:
		return mailapi.StateOffline
	}
}

type Status struct {
	State State
	Err   error
}

type Events interface {
	Status(id account.ID, s Status)
	Counts(id account.ID, folder string, unread uint32)
	NewMail(id account.ID, folder string, msgs []store.Summary)
}

type Excerpter interface {
	Excerpts(ctx context.Context, raws [][]byte) ([]string, error)
}

type Backoff struct {
	Initial, Max time.Duration
	Attempts     int
}

var DefaultBackoff = Backoff{Initial: 2 * time.Second, Max: 5 * time.Minute, Attempts: 20}

func (b Backoff) Delay(attempt int) time.Duration {
	d := b.Initial
	for i := 1; i < attempt && d < b.Max; i++ {
		d *= 2
	}
	return min(d, b.Max)
}

const DefaultIdleRefresh = 10 * time.Minute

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
	Account     account.Account
	Dial        Dialer
	Credentials Credentials
	Store       *store.Store
	Excerpts    Excerpter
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
	Account account.ID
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
	stopped  chan struct{}
	status   atomic.Pointer[Status]
}

func New(ctx context.Context, cfg Config) (*Engine, error) {
	if cfg.Dial == nil || cfg.Credentials == nil || cfg.Store == nil || cfg.Excerpts == nil || cfg.Events == nil || cfg.Log == nil {
		return nil, fmt.Errorf("account %s: an engine needs a dialer, credentials, a store, an excerpter, events and a log", cfg.Account.ID)
	}
	if cfg.Backoff.Initial <= 0 || cfg.Backoff.Max < cfg.Backoff.Initial || cfg.Backoff.Attempts < 1 {
		return nil, fmt.Errorf("account %s: backoff %+v: want a positive start within the cap and at least one attempt", cfg.Account.ID, cfg.Backoff)
	}
	if cfg.Account.Poll <= 0 || cfg.Account.InitialFetch <= 0 {
		return nil, fmt.Errorf("account %s: a poll of %v and an initial fetch of %d: want both positive", cfg.Account.ID, cfg.Account.Poll, cfg.Account.InitialFetch)
	}
	if cfg.IdleRefresh <= 0 {
		return nil, fmt.Errorf("account %s: an idle refresh of %v is not positive", cfg.Account.ID, cfg.IdleRefresh)
	}
	id, err := cfg.Store.EnsureAccount(ctx, string(cfg.Account.ID))
	if err != nil {
		return nil, &Error{Account: cfg.Account.ID, Op: "open the store", Err: err}
	}
	e := &Engine{cfg: cfg, id: id, requests: make(chan request), kick: make(chan struct{}, 1), stopped: make(chan struct{})}
	e.status.Store(&Status{State: StateOffline})
	return e, nil
}

func (e *Engine) AccountID() store.AccountID { return e.id }

func (e *Engine) Status() Status { return *e.status.Load() }

func (e *Engine) setStatus(s Status) {
	e.status.Store(&s)
	e.cfg.Events.Status(e.cfg.Account.ID, s)
}

func (e *Engine) Kick() {
	select {
	case e.kick <- struct{}{}:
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
			e.setStatus(Status{State: StateOffline})
			return
		}
		if healthy {
			attempt = 0
		}
		attempt++
		signIn := errors.Is(err, oauth.ErrSignIn)
		terminal := signIn || errors.Is(err, ErrAuth) || errors.Is(err, account.ErrNoPassword)
		if terminal || attempt > e.cfg.Backoff.Attempts {
			if !terminal {
				err = fmt.Errorf("%w after %d attempts: %w", ErrGaveUp, e.cfg.Backoff.Attempts, err)
			}
			state := StateFailed
			if signIn {
				state = StateSignIn
			}
			e.cfg.Log.Printf("lys-mail: %v; waiting to be asked to sync", err)
			e.setStatus(Status{State: state, Err: err})
			select {
			case <-ctx.Done():
				e.setStatus(Status{State: StateOffline})
				return
			case <-e.kick:
				attempt = 0
				continue
			}
		}
		delay := e.cfg.Backoff.Delay(attempt)
		e.cfg.Log.Printf("lys-mail: %v; reconnecting in %v (attempt %d of %d)", err, delay, attempt, e.cfg.Backoff.Attempts)
		e.setStatus(Status{State: StateOffline, Err: err})
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			e.setStatus(Status{State: StateOffline})
			return
		case <-e.kick:
			timer.Stop()
		case <-timer.C:
		}
	}
}

type conn struct {
	e       *Engine
	c       *imapclient.Client
	changed chan struct{}
	stop    func() bool
	mailbox string
}

func (e *Engine) connect(ctx context.Context) (*conn, error) {
	changed := make(chan struct{}, 1)
	notify := func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	}
	opts := &imapclient.Options{
		WordDecoder: envelope.WordDecoder,
		UnilateralDataHandler: &imapclient.UnilateralDataHandler{
			Expunge: func(uint32) { notify() },
			Mailbox: func(*imapclient.UnilateralDataMailbox) { notify() },
			Fetch: func(m *imapclient.FetchMessageData) {
				_, _ = m.Collect()
				notify()
			},
		},
	}
	c, err := e.cfg.Dial(ctx, opts)
	if err != nil {
		return nil, e.fail("", "connect", err)
	}
	cn := &conn{e: e, c: c, changed: changed}
	cn.stop = context.AfterFunc(ctx, func() { _ = c.Close() })
	if err := e.cfg.Credentials.Login(ctx, c, e.cfg.Account.IMAP.Username); err != nil {
		cn.close()
		if _, ok := errors.AsType[*imap.Error](err); ok {
			return nil, e.fail("", "log in as "+e.cfg.Account.IMAP.Username, fmt.Errorf("%w: %w", ErrAuth, err))
		}
		return nil, e.fail("", "log in as "+e.cfg.Account.IMAP.Username, err)
	}
	return cn, nil
}

func (c *conn) close() {
	c.stop()
	_ = c.c.Close()
}

func (c *conn) caps() imap.CapSet { return c.c.Caps() }

func roleOf(a account.Account, l *imap.ListData) store.Role {
	if strings.EqualFold(l.Mailbox, account.Inbox) {
		return store.RoleInbox
	}
	named := [...]struct {
		name string
		attr imap.MailboxAttr
		role store.Role
	}{
		{a.Archive, imap.MailboxAttrArchive, store.RoleArchive},
		{a.Trash, imap.MailboxAttrTrash, store.RoleTrash},
		{a.Sent, imap.MailboxAttrSent, store.RoleSent},
		{a.Drafts, imap.MailboxAttrDrafts, store.RoleDrafts},
		{"", imap.MailboxAttrJunk, store.RoleJunk},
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
	return store.RoleNone
}

func selectable(l *imap.ListData) bool {
	for _, a := range l.Attrs {
		if a == imap.MailboxAttrNoSelect || a == imap.MailboxAttrNonExistent {
			return false
		}
	}
	return true
}

func (c *conn) syncFolders(ctx context.Context) ([]store.Folder, error) {
	e := c.e
	lists, err := c.c.List("", "*", nil).Collect()
	if err != nil {
		return nil, e.fail("", "list the folders", err)
	}
	seen := make(map[string]bool, len(lists))
	for _, l := range lists {
		if !selectable(l) {
			continue
		}
		name := l.Mailbox
		if strings.EqualFold(name, account.Inbox) {
			name = account.Inbox
		}
		seen[name] = true
		if _, err := e.cfg.Store.UpsertFolder(ctx, e.id, name, roleOf(e.cfg.Account, l)); err != nil {
			return nil, e.fail(name, "store the folder", err)
		}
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
	}
	return kept, nil
}

func (e *Engine) session(ctx context.Context) (healthy bool, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	e.setStatus(Status{State: StateSyncing})
	main, err := e.connect(ctx)
	if err != nil {
		return false, err
	}
	defer main.close()
	folders, err := main.syncFolders(ctx)
	if err != nil {
		return false, err
	}
	var inbox store.Folder
	var watched, polled []store.Folder
	for _, f := range folders {
		switch {
		case f.Name == account.Inbox:
			inbox = f
		case slices.Contains(e.cfg.Account.Watch, f.Name):
			watched = append(watched, f)
		default:
			polled = append(polled, f)
		}
	}
	if inbox.ID == 0 {
		return false, e.fail(account.Inbox, "find the inbox", ErrNoFolder)
	}
	for _, w := range e.cfg.Account.Watch {
		if w != account.Inbox && !slices.ContainsFunc(watched, func(f store.Folder) bool { return f.Name == w }) {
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
	e.setStatus(Status{State: StateOnline})
	return true, main.serve(ctx, inbox.ID, polled, errs)
}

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

func (c *conn) serve(ctx context.Context, inbox store.FolderID, polled []store.Folder, watchers <-chan error) error {
	e := c.e
	poll := time.NewTicker(e.cfg.Account.Poll)
	defer poll.Stop()
	for {
		if err := c.sync(ctx, inbox); err != nil {
			return err
		}
		req, polling, err := c.idle(ctx, inbox, poll.C, watchers)
		if err != nil {
			return err
		}
		if req != nil {
			req.done <- req.do(ctx, c)
		}
		if polling {
			for _, f := range polled {
				if err := c.sync(ctx, f.ID); err != nil {
					return err
				}
			}
		}
	}
}

func (c *conn) idle(ctx context.Context, folder store.FolderID, poll <-chan time.Time, watchers <-chan error) (*request, bool, error) {
	e := c.e
	var requests chan request
	var kick chan struct{}
	if poll != nil {
		requests, kick = e.requests, e.kick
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
	if s := e.Status(); s.State != StateOnline {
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
