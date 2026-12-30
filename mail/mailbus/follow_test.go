package mailbus_test

import (
	"bytes"
	"context"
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

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/accountsfile"
	"github.com/stubbedev/lys/accounts/accountstest"
	"github.com/stubbedev/lys/accounts/credential"
	"github.com/stubbedev/lys/accounts/oauth"
	"github.com/stubbedev/lys/accounts/oauth/oauthtest"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/imapsync"
	"github.com/stubbedev/lys/mail/imapsync/imaptest"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailbus"
	"github.com/stubbedev/lys/mail/mailtest"
	"github.com/stubbedev/lys/mail/rawcache"
	"github.com/stubbedev/lys/mail/store"
	"github.com/stubbedev/lys/mail/submit"
	"github.com/stubbedev/lys/mail/submit/smtptest"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapclient"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/secrets/secretstest"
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
	accounts *accountstest.Service
	store    *store.Store
	caches   string
	svc      *mailbus.Service
	client   mailapi.Client
	logs     *logBuffer
	servers  map[uint16]*imaptest.Server
	smtp     *smtptest.Server
	lists    chan []mailapi.Account
}

var sentAt = time.Date(2026, 3, 2, 12, 30, 0, 0, time.UTC)

type drawn struct{}

func (drawn) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 0x2a
	}
	return len(p), nil
}

func startService(t testing.TB, servers ...*imaptest.Server) *followed {
	t.Helper()
	return startServiceWith(t, accountstest.New(t, dbustest.Start(t), provider.Known), servers...)
}

func startServiceWith(t testing.TB, accounts *accountstest.Service, servers ...*imaptest.Server) *followed {
	t.Helper()
	accounts.Serve(t)
	accounts.FollowFile(t)
	f := &followed{
		accounts: accounts, logs: &logBuffer{},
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
	conn := accounts.Bus.Conn(t)
	served := accountsapi.NewClient(conn)
	logins := mailbus.Logins{Credentials: served, Providers: accounts.Store.Table}
	f.svc = mailbus.NewService(conn, mailbus.Config{Store: f.store, Cache: cache, Parser: parser, Log: logger, Now: func() time.Time { return sentAt }, Random: drawn{}, Report: func(st accountsapi.Status) error { return served.Report(context.Background(), st) }, SenderFor: logins.Senders(func(accountsapi.Server) submit.Dialer { return f.smtp.Dial }), EngineFor: func(ctx context.Context, a accountsapi.Account, events imapsync.Events) (mailbus.Engine, error) {
		srv, ok := f.servers[a.Mail.IMAP.Port]
		if !ok {
			return nil, fmt.Errorf("account %s: no test server on port %d", a.ID, a.Mail.IMAP.Port)
		}
		e, err := imapsync.New(ctx, imapsync.Config{
			Account: a, Dial: srv.Dial, Store: f.store, Excerpts: parser, Cache: cache, Events: events,
			Credentials: logins.Reader(a),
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
	client := accounts.Bus.Conn(t)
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
	f := startService(t, servers...)
	f.follow(t)
	return f
}

func startRunning(t *testing.T, srv *imaptest.Server, accounts ...accountsapi.Account) *followed {
	t.Helper()
	f := startFollowing(t, srv)
	f.write(t, accounts...)
	want := make([]string, len(accounts))
	for i, a := range accounts {
		want[i] = string(a.ID)
	}
	f.waitAccounts(t, want...)
	srv.WaitIdling(t, len(accounts))
	return f
}

func (f *followed) follow(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	client := f.accounts.Client(t)
	go func() { done <- f.svc.Follow(ctx, client) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
}

func testAccount(id string, srv *imaptest.Server) accountsapi.Account {
	return accountsapi.Account{
		ID: accountsapi.ID(id), Identity: accountsapi.Identity{Address: mailtest.User},
		Services: []accountsapi.Service{accountsapi.ServiceMail},
		Mail: accountsapi.MailSettings{
			IMAP: accountsapi.Server{Host: "127.0.0.1", Port: srv.Port()}, SMTP: accountsapi.Server{Host: "127.0.0.1", Username: mailtest.User},
			Watch: []string{mailapi.Inbox}, InitialFetch: accountsfile.DefaultInitialFetch, Poll: accountsfile.DefaultPoll,
		},
	}
}

func (f *followed) passwords(t testing.TB, accounts ...accountsapi.Account) {
	t.Helper()
	for _, a := range accounts {
		if err := f.accounts.Keyring.Store(context.Background(), "", credential.OfMail(a.ID, accountsapi.IMAP), []byte(mailtest.Password)); err != nil {
			t.Fatal(err)
		}
		if err := f.accounts.Keyring.Store(context.Background(), "", credential.OfMail(a.ID, accountsapi.SMTP), []byte(mailtest.Password)); err != nil {
			t.Fatal(err)
		}
	}
}

func (f *followed) write(t *testing.T, accounts ...accountsapi.Account) {
	t.Helper()
	f.passwords(t, accounts...)
	if err := f.accounts.Store.Save(accountsfile.Config{Accounts: accounts}); err != nil {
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

	acctB.Mail.Poll = 30 * time.Minute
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

func (f *followed) quiet(t *testing.T, what string) {
	t.Helper()
	select {
	case got := <-f.lists:
		t.Fatalf("%s announced the accounts %v", what, ids(got))
	default:
	}
}

func TestAnAccountsFileWithAMistakeKeepsTheRunningAccounts(t *testing.T) {
	a := imaptest.Start(t)
	acct := testAccount("a", a)
	f := startRunning(t, a, acct)
	seen := a.Accepted()
	for name, data := range map[string]string{
		"not yaml":        "accounts: [",
		"an unknown key":  "accounts:\n  - id: a\n    colour: red\n",
		"a plain-text id": "accounts:\n  - id: A B\n",
		"emptied":         "",
	} {
		_, mistake := accountsfile.Parse(provider.Known, []byte(data))
		if mistake == nil {
			t.Fatalf("%s: parsed", name)
		}
		if err := atomicfile.WriteFile(f.accounts.Store.File, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		waittest.UntilShowing(t, func() bool { return f.logs.has(mistake.Error()) && f.logs.has("keeping the 1 running accounts") }, name+": the mistake reported", f.logs.String)
		listed, err := f.client.Accounts(context.Background())
		if err != nil || !slices.Equal(ids(listed), []string{"a"}) {
			t.Fatalf("%s: Accounts lists %v (%v), want the running account", name, ids(listed), err)
		}
		untouched(t, name, a, seen)
		if got := f.stored(t); !slices.Equal(got, []string{"a"}) {
			t.Fatalf("%s: the store holds %v", name, got)
		}
	}
	served := func() int { return strings.Count(f.logs.String(), "serving 1 accounts") }
	before := served()
	f.write(t, acct)
	waittest.UntilShowing(t, func() bool { return served() > before }, "the mended file served", f.logs.String)
	untouched(t, "mending the file", a, seen)
	f.quiet(t, "a file with a mistake, or the same accounts again,")
	if f.logs.has("serving 0 accounts") && strings.LastIndex(f.logs.String(), "serving 0 accounts") > strings.Index(f.logs.String(), "serving 1 accounts") {
		t.Fatalf("a mistake stopped the accounts:\n%s", f.logs.String())
	}
}

// unread are the ways an accounts file is there no more to be read.
var unread = map[string]func(t *testing.T, path string){
	"gone": func(*testing.T, string) {},
	"unreadable": func(t *testing.T, path string) {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
	},
}

func TestAnAccountsFileThatIsGoneOrUnreadableDeletesNoMail(t *testing.T) {
	for name, lose := range unread {
		t.Run(name, func(t *testing.T) {
			a := imaptest.Start(t)
			f := startRunning(t, a, testAccount("a", a))
			seen := a.Accepted()
			if err := os.Remove(f.accounts.Store.File); err != nil {
				t.Fatal(err)
			}
			lose(t, f.accounts.Store.File)
			waittest.UntilShowing(t, func() bool { return strings.Contains(f.accounts.Logs.String(), f.accounts.Store.File) }, "the file missed", f.accounts.Logs.String)
			untouched(t, "a file that is "+name, a, seen)
			if got := f.stored(t); !slices.Equal(got, []string{"a"}) {
				t.Errorf("the store holds %v", got)
			}
		})
		t.Run(name+" when the session starts", func(t *testing.T) {
			f := startServiceWith(t, accountstest.New(t, dbustest.Start(t), provider.Known))
			if _, err := f.store.EnsureAccount(t.Context(), "a"); err != nil {
				t.Fatal(err)
			}
			lose(t, f.accounts.Store.File)
			f.follow(t)
			waittest.UntilShowing(t, func() bool { return f.logs.has("keeping the 0 running accounts") }, "the file missed", f.logs.String)
			if got := f.stored(t); !slices.Equal(got, []string{"a"}) {
				t.Errorf("the store holds %v", got)
			}
			if name != "gone" {
				return
			}
			f.write(t)
			waittest.Until(t, func() bool { return len(f.stored(t)) == 0 }, "the account of a file without accounts to go")
		})
	}
}

func TestAnAccountThatIsNotUsedForMailIsLeftAlone(t *testing.T) {
	a := imaptest.Start(t)
	f := startFollowing(t, a)
	calendars := testAccount("calendars", a)
	calendars.Services = []accountsapi.Service{accountsapi.ServiceCalendar}
	calendars.CalDAV = accountsapi.DAV{URL: "https://dav.example.org/"}
	f.write(t, testAccount("a", a), calendars)
	f.waitAccounts(t, "a")
	if got := f.stored(t); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("the store holds %v", got)
	}
}

func (f *followed) waitTold(t *testing.T, id accountsapi.ID, state accountsapi.State) accountsapi.Status {
	t.Helper()
	client := f.accounts.Client(t)
	var got accountsapi.Status
	waittest.Until(t, func() bool {
		all, err := client.Status(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		st, ok := accountsapi.StatusOf(all, id, accountsapi.ServiceMail)
		got = st
		return ok && st.State == state
	}, fmt.Sprintf("the accounts to be told that %s is %s", id, state))
	return got
}

func TestTheAccountsHearHowMailDoesAndANewPasswordConnects(t *testing.T) {
	srv := imaptest.Start(t)
	f := startFollowing(t, srv)
	acct := testAccount("a", srv)
	client := f.accounts.Client(t)
	if err := client.Save(context.Background(), acct, nil); err != nil {
		t.Fatal(err)
	}
	if got := f.waitTold(t, "a", accountsapi.StateSignIn); !strings.Contains(got.Error, "no imap password") {
		t.Errorf("without a password: %+v", got)
	}
	if err := client.SetPassword(context.Background(), "a", "", []byte("wrong")); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool {
		return strings.Contains(f.waitTold(t, "a", accountsapi.StateSignIn).Error, "refused the login")
	}, "the wrong password to be refused")
	if err := client.SetPassword(context.Background(), "a", "", []byte(mailtest.Password)); err != nil {
		t.Fatal(err)
	}
	if got := f.waitTold(t, "a", accountsapi.StateConnected); got.Synced != sentAt.Unix() {
		t.Errorf("once connected it was synced at %d, want %d", got.Synced, sentAt.Unix())
	}
	srv.WaitIdling(t, 1)
	appendOne(t, srv)
	if err := client.Sync(context.Background(), "a"); err != nil {
		t.Fatal(err)
	}
	f.waitTold(t, "a", accountsapi.StateConnected)
	waittest.Until(t, func() bool { return len(messageIDs(t, f, "a")) == 1 }, "the new message")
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
	inbox, err := f.store.FolderByName(ctx, accounts[at].ID, mailapi.Inbox)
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
	imaptest.Append(t, admin, mailapi.Inbox, imaptest.RFC822("kept", "k@x", "", "text"))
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

	acct.Mail.IMAP.Host = "localhost"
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
	svc := mailbus.NewService(bus.Conn(t), mailbus.Config{Store: st, Cache: newCache(t), Log: log.New(io.Discard, "", 0), Report: func(accountsapi.Status) error { return nil }, EngineFor: func(ctx context.Context, a accountsapi.Account, _ imapsync.Events) (mailbus.Engine, error) {
		id, err := st.EnsureAccount(ctx, string(a.ID))
		return &engine{id: id}, err
	}})
	t.Cleanup(svc.Close)
	if err := svc.Apply(ctx, []accountsapi.Account{{ID: "work"}}); err != nil {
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

func TestAnAccountSignsInWithItsTokenAndARevocationAsksAgain(t *testing.T) {
	auth := oauthtest.Start(t)
	srv := imaptest.Start(t)
	srv.AcceptTokens(func(user, token string) bool { return user == mailtest.User && auth.Valid(token) })
	accounts := accountstest.New(t, dbustest.Start(t), provider.Table{auth.Provider(provider.XOAuth2)})
	accounts.HTTP = auth.HTTP()
	f := startServiceWith(t, accounts, srv)
	f.follow(t)
	client, ctx := accounts.Client(t), context.Background()
	if err := client.SetOAuthClient(ctx, oauthtest.ProviderName, oauthtest.ClientID, ""); err != nil {
		t.Fatal(err)
	}
	gmail := testAccount("gmail", srv)
	gmail.Provider = oauthtest.ProviderName
	if err := client.Save(ctx, gmail, nil); err != nil {
		t.Fatal(err)
	}
	if got := f.waitState(t, "gmail", mailapi.StateSignIn); !strings.Contains(got.Error, "no test token") {
		t.Fatalf("an account never signed in: %+v", got)
	}
	link, err := client.SignIn(ctx, "gmail")
	if err != nil {
		t.Fatal(err)
	}
	if got := oauthtest.Visit(t, auth.Authorize(t, link)); got != http.StatusOK {
		t.Fatalf("the redirect answered HTTP %d", got)
	}
	f.waitState(t, "gmail", mailapi.StateOnline)
	tok, err := oauth.Load(ctx, accounts.Keyring, oauth.Grant{Provider: accounts.Store.Table[0], Client: auth.Client(), Account: "gmail"})
	if err != nil || !auth.Valid(tok.Access) {
		t.Fatalf("the signed-in token %+v (%v)", tok, err)
	}

	auth.Expire(tok.Access)
	auth.Revoke(tok.Refresh)
	srv.Drop()
	if got := f.waitState(t, "gmail", mailapi.StateSignIn); !strings.Contains(got.Error, "revoked") {
		t.Fatalf("a revoked sign-in: %+v", got)
	}
	if said := waittest.For(t, accounts.Announced, "the user to be told"); said.Account.ID != "gmail" {
		t.Errorf("told of %s", said.Account.ID)
	}
	if _, refreshes := auth.Counts(); refreshes != 1 {
		t.Fatalf("%d refreshes of a revoked token, want 1", refreshes)
	}
}

// formerSetup is a setup of today: the file as Settings wrote it, one account
// with a password for each protocol and one that signed in.
const formerSetup = `oauth-clients:
    test:
        client-id: ` + oauthtest.ClientID + `
accounts:
    - id: work
      name: Work
      identity:
        name: Ada
        address: ada@example.org
        signature: The Countess
      aliases:
        - address: lists@example.org
      imap:
        host: 127.0.0.1
        port: %d
        security: tls
        username: ada@example.org
      smtp:
        host: 127.0.0.1
        port: 465
        security: tls
        username: ada@example.org
      watch:
        - Lists
      sent: Sent Items
      initial-fetch: 200
      poll: 5m0s
    - id: gmail
      name: Gmail
      identity:
        address: ada@example.org
      oauth: test
      imap:
        host: 127.0.0.1
        port: %d
        security: tls
        username: ada@example.org
      smtp:
        host: 127.0.0.1
        port: 465
        security: tls
        username: ada@example.org
      initial-fetch: 500
      poll: 15m0s
`

func TestTodaysSetupRunsOnAfterTheUpdateWithNothingToDo(t *testing.T) {
	ctx := context.Background()
	auth, srv := oauthtest.Start(t), imaptest.Start(t, "Lists", "Sent Items")
	srv.AcceptTokens(func(user, token string) bool { return user == mailtest.User && auth.Valid(token) })
	appendOne(t, srv)
	bus := dbustest.Start(t)
	secretstest.Start(t, bus.Conn(t), "login")
	keyring := client.NewKeychain(bus.Conn(t))
	for _, protocol := range []string{"imap", "smtp"} {
		if err := keyring.Store(ctx, "lys-mail work "+protocol, map[string]string{"xdg:schema": credential.MailSchema, "account": "work", "protocol": protocol}, []byte(mailtest.Password)); err != nil {
			t.Fatal(err)
		}
	}
	issued := auth.Issue(time.Now())
	token := fmt.Sprintf(`{"access_token":%q,"refresh_token":%q,"expiry":%q}`, issued.Access, issued.Refresh, issued.Expiry.Format(time.RFC3339Nano))
	if err := keyring.Store(ctx, "lys-mail gmail test sign-in", map[string]string{"xdg:schema": oauth.Schema, "account": "gmail", "provider": "test"}, []byte(token)); err != nil {
		t.Fatal(err)
	}
	accounts := accountstest.New(t, bus, provider.Table{auth.Provider(provider.XOAuth2)})
	accounts.HTTP, accounts.Keyring = auth.HTTP(), keyring
	file := fmt.Sprintf(formerSetup, srv.Port(), srv.Port())
	accountstest.Write(t, accounts.Store.Former, file)

	f := startServiceWith(t, accounts, srv)
	before, err := f.store.EnsureAccount(ctx, "work")
	if err != nil {
		t.Fatal(err)
	}
	f.follow(t)
	f.waitAccounts(t, "work", "gmail")
	f.waitState(t, "work", mailapi.StateOnline)
	f.waitState(t, "gmail", mailapi.StateOnline)
	if after, err := f.store.EnsureAccount(ctx, "work"); err != nil || after != before {
		t.Errorf("the stored mail of work is account %v, was %v (%v)", after, before, err)
	}
	all, err := accounts.Client(t).Accounts(ctx)
	if err != nil || len(all) != 2 {
		t.Fatalf("accounts %+v, %v", all, err)
	}
	if w := all[0]; w.Identity.Signature != "The Countess" || len(w.Aliases) != 1 || w.Mail.Sent != "Sent Items" || !w.Mail.Watches("Lists") || w.Mail.InitialFetch != 200 || w.Mail.Poll != 5*time.Minute {
		t.Errorf("work after the update %+v", w)
	}
	now := strings.NewReplacer("oauth: test", "provider: test", "poll: 5m0s", "poll-minutes: 5", "poll: 15m0s", "poll-minutes: 15").Replace(file)
	if data, err := os.ReadFile(accounts.Store.File); err != nil || string(data) != now {
		t.Errorf("the moved file %q, %v", data, err)
	}
	if exchanges, refreshes := auth.Counts(); exchanges != 0 || refreshes != 0 {
		t.Errorf("%d sign-ins and %d refreshes for a token that is good", exchanges, refreshes)
	}
	if got, err := f.client.Send(ctx, mailapi.Draft{Account: "work", From: mailtest.User, To: grace, Subject: "x"}); err != nil || len(f.smtp.Delivered()) != 1 {
		t.Errorf("sending with the smtp password: %v, %v", got, err)
	}
}
