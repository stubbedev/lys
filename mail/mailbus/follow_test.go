package mailbus_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/imapsync"
	"github.com/stubbedev/lys/mail/imapsync/imaptest"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailbus"
	"github.com/stubbedev/lys/mail/mailtest"
	"github.com/stubbedev/lys/mail/oauth"
	"github.com/stubbedev/lys/mail/oauth/oauthtest"
	"github.com/stubbedev/lys/mail/rawcache"
	"github.com/stubbedev/lys/mail/store"
	"github.com/stubbedev/lys/mail/submit"
	"github.com/stubbedev/lys/mail/submit/smtptest"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapclient"
)

type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *logBuffer) has(s string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.Contains(b.buf.String(), s)
}

type followed struct {
	path    string
	store   *store.Store
	caches  string
	svc     *mailbus.Service
	client  mailapi.Client
	keyring *oauthtest.Keyring
	logs    *logBuffer
	servers map[uint16]*imaptest.Server
	smtp    *smtptest.Server
	lists   chan []mailapi.Account
}

var sentAt = time.Date(2026, 3, 2, 12, 30, 0, 0, time.UTC)

type drawn struct{}

func (drawn) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 0x2a
	}
	return len(p), nil
}

func startService(t testing.TB, hc *http.Client, servers ...*imaptest.Server) *followed {
	t.Helper()
	f := &followed{
		path: filepath.Join(t.TempDir(), mailapi.Program, account.FileName), keyring: oauthtest.NewKeyring(), logs: &logBuffer{},
		servers: map[uint16]*imaptest.Server{}, smtp: smtptest.Start(t, 0), lists: make(chan []mailapi.Account, 16),
	}
	for _, s := range servers {
		f.servers[s.Port()] = s
	}
	var err error
	if f.store, err = store.Open(filepath.Join(t.TempDir(), "mail.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.store.Close() })
	f.caches = t.TempDir()
	cache, err := rawcache.Open(f.caches, rawcache.DefaultLimit, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	parser, err := body.NewParser(helperPath, body.DefaultMemory, body.DefaultTimeout)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(parser.Close)
	logger := log.New(f.logs, "", 0)
	fx := oauth.Effects{Keyring: f.keyring, HTTP: hc, Now: time.Now, Random: rand.Reader}
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	f.svc = mailbus.NewService(conn, mailbus.Config{Store: f.store, Cache: cache, Parser: parser, Log: logger, Now: func() time.Time { return sentAt }, Random: drawn{}, SignIn: mailbus.SignInWith(fx), SenderFor: mailbus.SendersWith(fx, func(account.Server) submit.Dialer { return f.smtp.Dial }), EngineFor: func(ctx context.Context, a account.Account, events imapsync.Events) (mailbus.Engine, error) {
		srv, ok := f.servers[a.IMAP.Port]
		if !ok {
			return nil, fmt.Errorf("account %s: no test server on port %d", a.ID, a.IMAP.Port)
		}
		e, err := imapsync.New(ctx, imapsync.Config{
			Account: a, Dial: srv.Dial, Store: f.store, Excerpts: parser, Cache: cache, Events: events,
			Credentials: mailbus.Credentials(a, fx),
			Backoff:     imapsync.Backoff{Initial: time.Millisecond, Max: 4 * time.Millisecond, Attempts: 3},
			IdleRefresh: time.Hour,
			Log:         logger,
		})
		if err != nil {
			return nil, err
		}
		return e, nil
	}})
	release, err := mailbus.Serve(conn, f.svc)
	if err != nil {
		t.Fatal(err)
	}
	client := bus.Conn(t)
	f.client = mailapi.NewClient(client)
	w, err := dbusx.WatchSignals(context.Background(), client, dbusx.FromOwner(mailapi.ServiceAddress.Name), func(err error) { t.Error(err) },
		dbusx.On(mailapi.AccountsChanged, mailapi.ServiceAddress.Path, func(v mailapi.AccountsEvent, _ dbus.Sequence) error { f.lists <- v.Accounts; return nil }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		release()
		f.svc.Close()
		_ = w.Stop()
	})
	return f
}

func startFollowing(t *testing.T, servers ...*imaptest.Server) *followed {
	t.Helper()
	f := startService(t, &http.Client{Timeout: time.Second}, servers...)
	f.follow(t)
	return f
}

func startRunning(t *testing.T, srv *imaptest.Server, accounts ...account.Account) *followed {
	t.Helper()
	f := startService(t, &http.Client{Timeout: time.Second}, srv)
	f.write(t, accounts...)
	cfg, err := account.Load(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Apply(context.Background(), cfg.Accounts); err != nil {
		t.Fatal(err)
	}
	want := make([]string, len(cfg.Accounts))
	for i, a := range cfg.Accounts {
		want[i] = string(a.ID)
	}
	f.waitAccounts(t, want...)
	srv.WaitIdling(t, len(cfg.Accounts))
	f.follow(t)
	return f
}

func (f *followed) follow(t *testing.T) {
	t.Helper()
	watcher, err := account.Watch(f.path, time.Millisecond, func(err error) { t.Error(err) })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.svc.Follow(ctx, watcher)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
		_ = watcher.Close()
	})
}

func testAccount(id string, srv *imaptest.Server) account.Account {
	return account.Account{
		ID: account.ID(id), Identity: account.Identity{Address: mailtest.User},
		IMAP: account.Server{Host: "127.0.0.1", Port: srv.Port()}, SMTP: account.Server{Host: "127.0.0.1", Username: mailtest.User},
		Watch: []string{account.Inbox}, InitialFetch: account.DefaultInitialFetch, Poll: account.DefaultPoll,
	}
}

func (f *followed) passwords(t testing.TB, accounts ...account.Account) {
	t.Helper()
	for _, a := range accounts {
		if err := f.keyring.Store(context.Background(), "", account.Attributes(a.ID, account.IMAP), []byte(mailtest.Password)); err != nil {
			t.Fatal(err)
		}
		if err := f.keyring.Store(context.Background(), "", account.Attributes(a.ID, account.SMTP), []byte(mailtest.Password)); err != nil {
			t.Fatal(err)
		}
	}
}

func (f *followed) write(t *testing.T, accounts ...account.Account) {
	t.Helper()
	f.passwords(t, accounts...)
	if err := account.Save(f.path, account.Config{Accounts: accounts}); err != nil {
		t.Fatal(err)
	}
}

func ids(list []mailapi.Account) []string {
	out := make([]string, len(list))
	for i, a := range list {
		out[i] = a.ID
	}
	return out
}

func (f *followed) waitAccounts(t *testing.T, want ...string) {
	t.Helper()
	for {
		got := waittest.For(t, f.lists, fmt.Sprintf("the accounts %v", want))
		if slices.Equal(ids(got), want) {
			break
		}
	}
	listed, err := f.client.Accounts(context.Background())
	if err != nil || !slices.Equal(ids(listed), want) {
		t.Fatalf("Accounts lists %v (%v), want %v", ids(listed), err, want)
	}
}

func (f *followed) stored(t *testing.T) []string {
	t.Helper()
	accounts, err := f.store.Accounts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(accounts))
	for i, a := range accounts {
		out[i] = a.Name
	}
	slices.Sort(out)
	return out
}

func untouched(t *testing.T, what string, srv *imaptest.Server, accepted int) {
	t.Helper()
	if got := srv.Accepted(); got != accepted {
		t.Fatalf("%s: the server accepted %d connections, had %d: its account was reconnected", what, got, accepted)
	}
	srv.WaitIdling(t, 1)
}

func TestTheAccountsFileIsFollowedAccountByAccount(t *testing.T) {
	a, b, c := imaptest.Start(t), imaptest.Start(t), imaptest.Start(t)
	f := startFollowing(t, a, b, c)
	acctA, acctB, acctC := testAccount("a", a), testAccount("b", b), testAccount("c", c)

	f.write(t, acctA, acctB)
	f.waitAccounts(t, "a", "b")
	a.WaitIdling(t, 1)
	b.WaitIdling(t, 1)
	seenA, seenB := a.Accepted(), b.Accepted()

	f.write(t, acctA, acctB, acctC)
	f.waitAccounts(t, "a", "b", "c")
	c.WaitIdling(t, 1)
	untouched(t, "adding c", a, seenA)
	untouched(t, "adding c", b, seenB)
	seenC := c.Accepted()

	acctB.Poll = 30 * time.Minute
	f.write(t, acctA, acctB, acctC)
	f.waitAccounts(t, "a", "b", "c")
	b.WaitIdlingSince(t, 1, seenB)
	untouched(t, "changing b", a, seenA)
	untouched(t, "changing b", c, seenC)
	if got := f.stored(t); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Fatalf("the store holds %v after changing b", got)
	}

	f.write(t, acctA, acctC)
	f.waitAccounts(t, "a", "c")
	b.WaitOpen(t, 0)
	untouched(t, "removing b", a, seenA)
	untouched(t, "removing b", c, seenC)
	if got := f.stored(t); !slices.Equal(got, []string{"a", "c"}) {
		t.Fatalf("the store holds %v after removing b", got)
	}
	if _, err := f.client.Folders(context.Background(), "b"); !errors.Is(err, mailapi.ErrNoSuchAccount) {
		t.Fatalf("the folders of the removed account: %v", err)
	}
}

func (f *followed) kept(err error) string {
	return fmt.Sprintf("lys-mail: %s: %v; keeping the 1 running accounts", f.path, err)
}

func (f *followed) quiet(t *testing.T, what string) {
	t.Helper()
	select {
	case got := <-f.lists:
		t.Fatalf("%s announced the accounts %v", what, ids(got))
	default:
	}
}

func TestAMalformedAccountsFileKeepsTheRunningAccounts(t *testing.T) {
	a := imaptest.Start(t)
	f := startRunning(t, a, testAccount("a", a))
	seen := a.Accepted()
	for name, data := range map[string]string{
		"not yaml":        "accounts: [",
		"an unknown key":  "accounts:\n  - id: a\n    colour: red\n",
		"a plain-text id": "accounts:\n  - id: A B\n",
		"no accounts":     "",
	} {
		_, parseErr := account.Parse([]byte(data))
		if parseErr == nil {
			t.Fatalf("%s: parsed", name)
		}
		if err := atomicfile.WriteFile(f.path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		want := f.kept(parseErr)
		waittest.UntilShowing(t, func() bool { return f.logs.has(want) }, name+": the malformed file reported", f.logs.String)
		listed, err := f.client.Accounts(context.Background())
		if err != nil || !slices.Equal(ids(listed), []string{"a"}) {
			t.Fatalf("%s: Accounts lists %v (%v), want the running account", name, ids(listed), err)
		}
		untouched(t, name, a, seen)
		if got := f.stored(t); !slices.Equal(got, []string{"a"}) {
			t.Fatalf("%s: the store holds %v", name, got)
		}
	}
	f.quiet(t, "a malformed file")
}

func TestAnAccountsFileRewrittenInPlaceKeepsTheRunningAccounts(t *testing.T) {
	a := imaptest.Start(t)
	acct := testAccount("a", a)
	f := startRunning(t, a, acct)
	seen := a.Accepted()
	data, err := account.Encode(account.Config{Accounts: []account.Account{acct}})
	if err != nil {
		t.Fatal(err)
	}
	_, emptied := account.Parse(nil)
	file, err := os.OpenFile(f.path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	reloaded := func() bool { return f.logs.has("keeping the") || f.logs.has("serving") }
	waittest.UntilShowing(t, reloaded, "the emptied file reloaded", f.logs.String)
	if want := f.kept(emptied); !f.logs.has(want) {
		t.Fatalf("the emptied file was not kept as %q:\n%s", want, f.logs.String())
	}
	f.quiet(t, "the emptied file")
	if _, err := file.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	served := fmt.Sprintf("lys-mail: %s changed; serving 1 accounts", f.path)
	waittest.UntilShowing(t, func() bool { return f.logs.has(served) }, "the rewritten file served", f.logs.String)
	f.waitAccounts(t, "a")
	untouched(t, "rewriting the file in place", a, seen)
	if f.logs.has("serving 0 accounts") {
		t.Fatalf("the emptied file stopped the accounts:\n%s", f.logs.String())
	}
}

func messageIDs(t testing.TB, f *followed, id string) []store.MessageID {
	t.Helper()
	ctx := context.Background()
	accounts, err := f.store.Accounts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(accounts, func(a store.Account) bool { return a.Name == id })
	if at < 0 {
		return nil
	}
	inbox, err := f.store.FolderByName(ctx, accounts[at].ID, account.Inbox)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	page, err := f.store.Page(ctx, inbox.ID, store.Filter{}, nil, store.MaxPage)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]store.MessageID, len(page))
	for i, m := range page {
		out[i] = m.ID
	}
	return out
}

func appendOne(t *testing.T, srv *imaptest.Server) *imapclient.Client {
	t.Helper()
	admin := srv.Admin()
	imaptest.Append(t, admin, account.Inbox, imaptest.RFC822("kept", "k@x", "", "text"))
	return admin
}

func TestAServerChangeDropsTheAccountsStoredMailAndAnotherChangeKeepsIt(t *testing.T) {
	a := imaptest.Start(t)
	appendOne(t, a)
	f := startFollowing(t, a)
	acct := testAccount("a", a)
	f.write(t, acct)
	f.waitAccounts(t, "a")
	waittest.Until(t, func() bool { return len(messageIDs(t, f, "a")) == 1 }, "the first sync")
	first := messageIDs(t, f, "a")

	acct.Name = "Renamed"
	before := a.Accepted()
	f.write(t, acct)
	f.waitAccounts(t, "a")
	a.WaitIdlingSince(t, 1, before)
	if got := messageIDs(t, f, "a"); !slices.Equal(got, first) {
		t.Fatalf("a rename refetched the mail: %v, had %v", got, first)
	}

	shown, err := f.client.Display(context.Background(), int64(first[0]))
	if err != nil {
		t.Fatal(err)
	}
	_ = shown.Message.Close()
	cached := filepath.Join(f.caches, "a")
	if _, err := os.Stat(cached); err != nil {
		t.Fatalf("the displayed message was not cached: %v", err)
	}

	acct.IMAP.Host = "localhost"
	f.write(t, acct)
	f.waitAccounts(t, "a")
	waittest.Until(t, func() bool {
		got := messageIDs(t, f, "a")
		return len(got) == 1 && got[0] != first[0]
	}, "the mail fetched again from the new server")
	if _, err := f.store.Message(context.Background(), first[0]); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the old server's message survived: %v", err)
	}
	if _, err := os.Stat(cached); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the old server's cached messages survived: %v", err)
	}
}

func TestApplyDropsStoredAccountsNoLongerConfigured(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	for _, name := range []string{"work", "old"} {
		if _, err := st.EnsureAccount(ctx, name); err != nil {
			t.Fatal(err)
		}
	}
	bus := dbustest.Start(t)
	svc := mailbus.NewService(bus.Conn(t), mailbus.Config{Store: st, Cache: newCache(t), Log: log.New(io.Discard, "", 0), EngineFor: func(ctx context.Context, a account.Account, _ imapsync.Events) (mailbus.Engine, error) {
		id, err := st.EnsureAccount(ctx, string(a.ID))
		return &engine{id: id}, err
	}})
	t.Cleanup(svc.Close)
	if err := svc.Apply(ctx, []account.Account{{ID: "work"}}); err != nil {
		t.Fatal(err)
	}
	accounts, err := st.Accounts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(accounts) != 1 || accounts[0].Name != "work" {
		t.Fatalf("accounts after applying %+v", accounts)
	}
}

func (f *followed) waitState(t *testing.T, id string, state mailapi.State) mailapi.Account {
	t.Helper()
	var got mailapi.Account
	waittest.Until(t, func() bool {
		listed, err := f.client.Accounts(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		at := slices.IndexFunc(listed, func(a mailapi.Account) bool { return a.ID == id })
		if at < 0 {
			return false
		}
		got = listed[at]
		return got.State == state
	}, fmt.Sprintf("account %s to be %s", id, state))
	return got
}

func TestSigningInOverTheBusBringsAnAccountOnlineAndARevocationAsksAgain(t *testing.T) {
	auth := oauthtest.Start(t)
	srv := imaptest.Start(t)
	srv.AcceptTokens(func(user, token string) bool { return user == mailtest.User && auth.Valid(token) })
	f := startService(t, auth.HTTP(), srv)
	gmail := testAccount("gmail", srv)
	gmail.IMAP.Username = mailtest.User
	gmail.OAuth = &account.OAuth{Provider: auth.Provider(oauth.XOAuth2), Client: auth.Client()}
	plain := testAccount("plain", srv)
	f.passwords(t, plain)
	if err := f.svc.Apply(context.Background(), []account.Account{gmail, plain}); err != nil {
		t.Fatal(err)
	}
	if got := f.waitState(t, "gmail", mailapi.StateSignIn); !strings.Contains(got.Error, "no test token") {
		t.Fatalf("an account never signed in: %+v", got)
	}
	ctx := context.Background()
	if _, err := f.client.SignIn(ctx, "plain"); errorName(err) != dbusx.NameInvalidArgs {
		t.Fatalf("signing in a password account: %v", err)
	}
	if _, err := f.client.SignIn(ctx, "nobody"); !errors.Is(err, mailapi.ErrNoSuchAccount) {
		t.Fatalf("signing in an unknown account: %v", err)
	}

	link, err := f.client.SignIn(ctx, "gmail")
	if err != nil {
		t.Fatal(err)
	}
	if got := oauthtest.Visit(t, auth.Authorize(t, link)); got != http.StatusOK {
		t.Fatalf("the redirect answered HTTP %d", got)
	}
	f.waitState(t, "gmail", mailapi.StateOnline)
	tok, ok := f.keyring.Token(t, "gmail", gmail.OAuth.Provider)
	if !ok || !auth.Valid(tok.Access) {
		t.Fatalf("the signed-in token %+v (%v)", tok, ok)
	}

	auth.Expire(tok.Access)
	auth.Revoke(tok.Refresh)
	srv.Drop()
	if got := f.waitState(t, "gmail", mailapi.StateSignIn); !strings.Contains(got.Error, "revoked") {
		t.Fatalf("a revoked sign-in: %+v", got)
	}
	if _, refreshes := auth.Counts(); refreshes != 1 {
		t.Fatalf("%d refreshes of a revoked token, want 1", refreshes)
	}
}
