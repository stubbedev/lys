// Package accountsbus is lys-accounts on the session bus: the accounts file,
// the passwords and sign-ins of its accounts, and how their services do.
package accountsbus

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"reflect"
	"slices"
	"sync"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/accountsfile"
	"github.com/stubbedev/lys/accounts/credential"
	"github.com/stubbedev/lys/accounts/discover"
	"github.com/stubbedev/lys/accounts/oauth"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Announcer tells the user that an account has to sign in again. It returns
// once the user answered, or once ctx ended because the account has.
type Announcer interface {
	SignInEnded(ctx context.Context, a accountsapi.Account) error
}

// Gate refuses, with accountsapi.ErrRefused, the programs that have no use for
// what they ask.
type Gate interface {
	// Runs is asked before sender gets a password or a token for service, or
	// says how it does.
	Runs(sender string, service accountsapi.Service) error
	// Manages is asked before sender changes an account, a secret or an OAuth
	// client.
	Manages(sender string) error
	// Left is told that sender left the bus.
	Left(sender string)
}

// Config is what a Service works with.
type Config struct {
	Store    accountsfile.Store
	Effects  oauth.Effects
	Finder   discover.Finder
	Announce Announcer
	Gate     Gate
	// Start starts the program that runs a service unless it runs.
	Start func(ctx context.Context, service accountsapi.Service) error
	Log   *log.Logger
}

type statusKey struct {
	account accountsapi.ID
	service accountsapi.Service
}

type reported struct {
	state    accountsapi.State
	reason   string
	synced   int64
	reporter string
}

// login is what this run saw of the way an account logs in: that its password
// was handed out and that it was changed and has not worked since.
type login struct {
	used  bool
	fresh bool
}

// Service is the accounts of one session.
type Service struct {
	Config
	conn *dbus.Conn
	life context.Context
	end  context.CancelFunc
	work sync.WaitGroup

	// writing is held from reading the file to what comes of it.
	writing sync.Mutex

	mu        sync.Mutex
	ended     bool
	file      accountsfile.Config
	mistake   error
	tokens    map[accountsapi.ID]*oauth.Tokens
	status    map[statusKey]reported
	logins    map[accountsapi.ID]login
	signingIn map[accountsapi.ID]context.CancelFunc
	announced map[accountsapi.ID]context.CancelFunc
}

// New reads the accounts, having moved Mail's file over if it is still there.
// A file with a mistake is what Accounts answers with until it is mended.
func New(conn *dbus.Conn, cfg Config) *Service {
	s := &Service{
		Config: cfg, conn: conn,
		tokens: map[accountsapi.ID]*oauth.Tokens{}, status: map[statusKey]reported{}, logins: map[accountsapi.ID]login{},
		signingIn: map[accountsapi.ID]context.CancelFunc{}, announced: map[accountsapi.ID]context.CancelFunc{},
	}
	s.life, s.end = context.WithCancel(context.Background())
	moved, err := cfg.Store.Adopt()
	if err != nil {
		s.log(err)
	}
	if moved {
		cfg.Log.Printf("%s: moved %s to %s", accountsapi.Program, cfg.Store.Former, cfg.Store.File)
	}
	if s.file, s.mistake = cfg.Store.Load(); s.mistake != nil {
		s.log(s.mistake)
	}
	return s
}

func (s *Service) log(err error) {
	if err != nil {
		s.Log.Printf("%s: %v", accountsapi.Program, err)
	}
}

// Serve answers on the bus until release.
func (s *Service) Serve() (release func(), err error) {
	watch, err := dbusx.WatchSignals(s.life, s.conn, dbusx.FromBus(), s.log, dbusx.OnNameLost(func(name string, _ dbus.Sequence) error {
		s.Gate.Left(name)
		s.left(name)
		return nil
	}))
	if err != nil {
		return nil, fmt.Errorf("watch the programs of the services: %w", err)
	}
	drop, err := dbusx.Serve(s.conn, dbusx.Service{
		Name: accountsapi.ServiceAddress.Name, Path: accountsapi.ServiceAddress.Path, Interface: accountsapi.Interface,
		Methods: methods{s: s},
		Signals: []dbusx.SignalDecl{accountsapi.AccountsChanged, accountsapi.StatusChanged, accountsapi.CredentialsChanged, accountsapi.SyncAsked},
		Ordered: []string{accountsapi.ReportMethod},
	})
	if err != nil {
		s.log(watch.Stop())
		return nil, fmt.Errorf("serve %s: %w", accountsapi.ServiceAddress.Name, err)
	}
	return func() {
		drop()
		s.log(watch.Stop())
	}, nil
}

// Close ends what is under way.
func (s *Service) Close() {
	s.mu.Lock()
	s.ended = true
	s.mu.Unlock()
	s.end()
	s.work.Wait()
}

// goes runs work beside the callers until it is done or the service closes.
func (s *Service) goes(work func()) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return false
	}
	s.work.Go(work)
	return true
}

// Follow reads the file again now, for what changed before changed told of it,
// and at each change until ctx ends.
func (s *Service) Follow(ctx context.Context, changed <-chan struct{}) {
	s.reload()
	for {
		select {
		case <-ctx.Done():
			return
		case <-changed:
			s.reload()
		}
	}
}

func (s *Service) reload() {
	s.writing.Lock()
	defer s.writing.Unlock()
	if _, err := s.Store.Adopt(); err != nil && !errors.Is(err, accountsapi.ErrLinked) {
		s.log(err)
	}
	if !s.read() {
		return
	}
	renamed, err := s.Store.RenameKeys()
	s.log(err)
	for _, r := range renamed {
		s.Log.Printf("%s: %s: %s", accountsapi.Program, s.Store.File, r)
	}
}

// read takes what the file says now for the accounts. One with a mistake, or
// that is gone, leaves those there were to be used and is reported as false.
func (s *Service) read() bool {
	file, err := s.Store.Load()
	s.log(err)
	s.mu.Lock()
	mended := s.mistake != nil
	s.mistake = err
	changed := err != nil || mended || !reflect.DeepEqual(file, s.file)
	if err == nil {
		s.file = file
		s.pruneLocked()
	}
	s.mu.Unlock()
	if changed {
		s.log(accountsapi.AccountsChanged.Emit(s.conn, accountsapi.ServiceAddress.Path, struct{}{}))
	}
	return err == nil
}

func (s *Service) pruneLocked() {
	gone := func(id accountsapi.ID) bool { _, ok := s.findLocked(id); return !ok }
	maps.DeleteFunc(s.status, func(k statusKey, _ reported) bool {
		a, ok := s.findLocked(k.account)
		return !ok || !a.Uses(k.service)
	})
	maps.DeleteFunc(s.tokens, func(id accountsapi.ID, _ *oauth.Tokens) bool { return gone(id) })
	maps.DeleteFunc(s.logins, func(id accountsapi.ID, _ login) bool { return gone(id) })
	for _, running := range []map[accountsapi.ID]context.CancelFunc{s.signingIn, s.announced} {
		maps.DeleteFunc(running, func(id accountsapi.ID, cancel context.CancelFunc) bool {
			if gone(id) {
				cancel()
				return true
			}
			return false
		})
	}
}

func (s *Service) findLocked(id accountsapi.ID) (accountsapi.Account, bool) {
	at := slices.IndexFunc(s.file.Accounts, func(a accountsapi.Account) bool { return a.ID == id })
	if at < 0 {
		return accountsapi.Account{}, false
	}
	return s.file.Accounts[at], true
}

func noAccount(id accountsapi.ID) error {
	return accountsapi.ErrNoSuchAccount.Errorf("no account is called %q", id)
}

func (s *Service) find(id accountsapi.ID) (accountsapi.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.findLocked(id)
	if !ok {
		return accountsapi.Account{}, noAccount(id)
	}
	return a, nil
}

// standing is a copy of what the last file that was read said.
func (s *Service) standing() accountsfile.Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return accountsfile.Config{Accounts: slices.Clone(s.file.Accounts), OAuthClients: s.file.OAuthClients}
}

// list is the accounts in use. Those whose file is gone are, until a file says
// otherwise.
func (s *Service) list() ([]accountsapi.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.file.Accounts) > 0 && errors.Is(s.mistake, accountsapi.ErrNoFile) {
		return s.file.Accounts, nil
	}
	return s.file.Accounts, s.mistake
}

// change rewrites the file with what edit makes of it, and the credentials
// that go with it, before anyone is told.
func (s *Service) change(edit func(*accountsfile.Config) error, credentials func() error) error {
	s.writing.Lock()
	defer s.writing.Unlock()
	file, err := s.Store.Load()
	if errors.Is(err, accountsapi.ErrNoFile) {
		file, err = s.standing(), nil
	}
	if err != nil {
		return err
	}
	if err := edit(&file); err != nil {
		return err
	}
	if err := s.Store.Save(file); err != nil {
		return err
	}
	err = credentials()
	s.read()
	return err
}

func (s *Service) save(a accountsapi.Account, password []byte) error {
	var former accountsapi.Account
	return s.change(func(file *accountsfile.Config) error {
		at := slices.IndexFunc(file.Accounts, func(o accountsapi.Account) bool { return o.ID == a.ID })
		if at < 0 {
			file.Accounts = append(file.Accounts, a)
			return nil
		}
		former, file.Accounts[at] = file.Accounts[at], a
		return nil
	}, func() error {
		if former.Provider != a.Provider {
			if err := s.forgetSignIn(former); err != nil {
				return err
			}
		}
		if len(password) == 0 {
			return nil
		}
		return s.setPassword(a.ID, "", password)
	})
}

func (s *Service) remove(id accountsapi.ID) error {
	var former accountsapi.Account
	return s.change(func(file *accountsfile.Config) error {
		at := slices.IndexFunc(file.Accounts, func(o accountsapi.Account) bool { return o.ID == id })
		if at < 0 {
			return noAccount(id)
		}
		former = file.Accounts[at]
		file.Accounts = slices.Delete(file.Accounts, at, at+1)
		return nil
	}, func() error {
		return errors.Join(s.forgetSignIn(former), credential.ForgetPasswords(s.life, s.Effects.Keyring, id))
	})
}

func (s *Service) forgetSignIn(a accountsapi.Account) error {
	t, err := s.signIn(a)
	if err != nil {
		return nil //nolint:nilerr // an account without a sign-in has none to forget
	}
	return t.Forget(s.life)
}

func (s *Service) setClient(name string, c provider.Client) error {
	return s.change(func(file *accountsfile.Config) error {
		file.OAuthClients = maps.Clone(file.OAuthClients)
		if file.OAuthClients == nil {
			file.OAuthClients = map[string]provider.Client{}
		}
		file.OAuthClients[name] = c
		return nil
	}, func() error { return nil })
}

// clients is the client of each provider that has one signing in, without an
// id where the user has not given it.
func (s *Service) clients() []accountsapi.OAuthClient {
	s.mu.Lock()
	defer s.mu.Unlock()
	signingIn := s.Store.Table.SigningIn()
	out := make([]accountsapi.OAuthClient, len(signingIn))
	for i, p := range signingIn {
		out[i] = accountsapi.OAuthClient{Provider: p.Name, Title: p.Title, Guide: p.Guide, ID: s.file.OAuthClients[p.Name].ID}
	}
	return out
}

func (s *Service) setPassword(id accountsapi.ID, own accountsapi.Service, password []byte) error {
	if err := credential.SetPassword(s.life, s.Effects.Keyring, id, own, password); err != nil {
		return err
	}
	s.renewed(id, login{fresh: true})
	return nil
}

// renewed is an account having new credentials: what its services said of the
// old ones is over.
func (s *Service) renewed(id accountsapi.ID, l login) {
	s.mu.Lock()
	s.logins[id] = l
	s.calmLocked(id)
	for k, r := range s.status {
		if k.account == id && r.state == accountsapi.StateSignIn {
			s.status[k] = reported{state: accountsapi.StateOffline, synced: r.synced, reporter: r.reporter}
		}
	}
	s.mu.Unlock()
	s.log(accountsapi.CredentialsChanged.Emit(s.conn, accountsapi.ServiceAddress.Path, accountsapi.CredentialsEvent{Account: id}))
	s.emitStatus()
}

func (s *Service) password(id accountsapi.ID, p accountsapi.Protocol) ([]byte, error) {
	if _, err := s.find(id); err != nil {
		return nil, err
	}
	value, err := credential.Password(s.life, s.Effects.Keyring, id, p)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.logins[id]
	l.used = true
	s.logins[id] = l
	return value, nil
}

// signIn is a's sign-in, one for all who use it as long as it is with the
// same client.
func (s *Service) signIn(a accountsapi.Account) (*oauth.Tokens, error) {
	p, _ := s.Store.Table.Lookup(a.Provider)
	if p.OAuth == nil {
		return nil, dbusx.ErrInvalidArgs.Errorf("account %s logs in with a password, not in a browser", a.ID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	client := s.file.OAuthClients[a.Provider]
	if t, ok := s.tokens[a.ID]; ok && t.Grant().Provider.Name == p.Name && t.Grant().Client == client {
		return t, nil
	}
	t := oauth.NewTokens(oauth.Grant{Provider: p, Client: client, Account: a.ID}, s.Effects)
	s.tokens[a.ID] = t
	return t, nil
}

func (s *Service) token(id accountsapi.ID, service accountsapi.Service, refused string) (accountsapi.Token, error) {
	a, err := s.find(id)
	if err != nil {
		return accountsapi.Token{}, err
	}
	if !a.Uses(service) {
		return accountsapi.Token{}, dbusx.ErrInvalidArgs.Errorf("account %s is not used for %s", id, service)
	}
	t, err := s.signIn(a)
	if err != nil {
		return accountsapi.Token{}, err
	}
	token, err := t.Refresh(s.life, service, refused)
	switch {
	case errors.Is(err, accountsapi.ErrNotAllowed):
		s.stuck(a, []accountsapi.Service{service}, err)
	case errors.Is(err, accountsapi.ErrSignIn):
		s.stuck(a, a.Services, err)
	}
	if errors.Is(err, oauth.ErrEnded) {
		s.announce(a)
	}
	return token, err
}

// stuck is services of a waiting for the user to sign in, for the reason
// given.
func (s *Service) stuck(a accountsapi.Account, services []accountsapi.Service, reason error) {
	s.mu.Lock()
	for _, service := range services {
		k := statusKey{a.ID, service}
		s.status[k] = reported{state: accountsapi.StateSignIn, reason: reason.Error(), synced: s.status[k].synced, reporter: s.status[k].reporter}
	}
	s.mu.Unlock()
	s.emitStatus()
}

// beginSignIn opens a sign-in in place of one of the account that is still
// waiting for its browser.
func (s *Service) beginSignIn(id accountsapi.ID) (page string, err error) {
	a, err := s.find(id)
	if err != nil {
		return "", err
	}
	t, err := s.signIn(a)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(s.life, oauth.SignInTimeout)
	page, done, err := t.SignIn(ctx, a.Services, cmp.Or(a.Mail.IMAP.Username, a.Identity.Address))
	if err != nil {
		cancel()
		return "", err
	}
	s.mu.Lock()
	if former, ok := s.signingIn[id]; ok {
		former()
	}
	s.signingIn[id] = cancel
	s.mu.Unlock()
	if !s.goes(func() {
		defer cancel()
		s.finishSignIn(ctx, a, <-done)
	}) {
		cancel()
		return "", fmt.Errorf("account %s: sign in: %s is stopping", id, accountsapi.Program)
	}
	return page, nil
}

func (s *Service) finishSignIn(ctx context.Context, a accountsapi.Account, err error) {
	if err == nil {
		s.renewed(a.ID, login{})
		return
	}
	s.log(err)
	if errors.Is(ctx.Err(), context.Canceled) {
		return
	}
	s.mu.Lock()
	waiting := slices.DeleteFunc(slices.Clone(a.Services), func(service accountsapi.Service) bool {
		state := s.status[statusKey{a.ID, service}].state
		return state == accountsapi.StateConnected || state == accountsapi.StateSyncing
	})
	s.mu.Unlock()
	s.stuck(a, waiting, err)
}

func (s *Service) report(reporter string, st accountsapi.Status) error {
	a, err := s.find(st.Account)
	if err != nil {
		return err
	}
	if !a.Uses(st.Service) {
		return dbusx.ErrInvalidArgs.Errorf("account %s is not used for %s", st.Account, st.Service)
	}
	k, r := statusKey{st.Account, st.Service}, reported{state: st.State, reason: st.Error, synced: st.Synced, reporter: reporter}
	s.mu.Lock()
	changed := s.status[k] != r
	s.status[k] = r
	l := s.logins[a.ID]
	if st.State == accountsapi.StateConnected {
		s.calmLocked(a.ID)
		l.fresh = false
		s.logins[a.ID] = l
	}
	s.mu.Unlock()
	if st.State == accountsapi.StateSignIn && l.used && !l.fresh {
		s.announce(a)
	}
	if changed {
		s.emitStatus()
	}
	return nil
}

// left is a program having left the bus with the services it ran.
func (s *Service) left(name string) {
	s.mu.Lock()
	changed := false
	for k, r := range s.status {
		if r.reporter == name && r.state != accountsapi.StateSignIn {
			s.status[k] = reported{synced: r.synced}
			changed = true
		}
	}
	s.mu.Unlock()
	if changed {
		s.emitStatus()
	}
}

// states is every service in use, one nobody spoke for being offline.
func (s *Service) states() []accountsapi.Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []accountsapi.Status{}
	for _, a := range s.file.Accounts {
		for _, service := range a.Services {
			r := s.status[statusKey{a.ID, service}]
			out = append(out, accountsapi.Status{Account: a.ID, Service: service, State: cmp.Or(r.state, accountsapi.StateOffline), Error: r.reason, Synced: r.synced})
		}
	}
	return out
}

// sync has the programs of the services of an account sync it, and starts those
// that do not run, which then do so on their own. The services of a program that
// cannot be started stay as they are.
func (s *Service) sync(ctx context.Context, id accountsapi.ID) error {
	a, err := s.find(id)
	if err != nil {
		return err
	}
	var errs []error
	running := slices.DeleteFunc(slices.Clone(a.Services), func(service accountsapi.Service) bool {
		err := s.Start(ctx, service)
		if err != nil {
			errs = append(errs, fmt.Errorf("sync the %s of account %s: %w", service, id, err))
		}
		return err != nil
	})
	s.mu.Lock()
	for _, service := range running {
		k := statusKey{id, service}
		r := s.status[k]
		s.status[k] = reported{state: accountsapi.StateSyncing, synced: r.synced, reporter: r.reporter}
	}
	s.mu.Unlock()
	s.emitStatus()
	errs = append(errs, accountsapi.SyncAsked.Emit(s.conn, accountsapi.ServiceAddress.Path, accountsapi.SyncEvent{Account: id}))
	return errors.Join(errs...)
}

func (s *Service) emitStatus() {
	s.log(accountsapi.StatusChanged.Emit(s.conn, accountsapi.ServiceAddress.Path, accountsapi.StatusEvent{Status: s.states()}))
}

// announce tells the user once until the account is calm again, however many
// of its services find out.
func (s *Service) announce(a accountsapi.Account) {
	s.mu.Lock()
	if _, already := s.announced[a.ID]; already {
		s.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(s.life)
	s.announced[a.ID] = cancel
	s.mu.Unlock()
	if !s.goes(func() {
		if err := s.Announce.SignInEnded(ctx, a); err != nil {
			s.log(fmt.Errorf("account %s: say that it has to sign in: %w", a.ID, err))
		}
	}) {
		cancel()
	}
}

func (s *Service) calmLocked(id accountsapi.ID) {
	if cancel, ok := s.announced[id]; ok {
		cancel()
		delete(s.announced, id)
	}
}
