package accountsbus_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/accountstest"
	"github.com/stubbedev/lys/accounts/credential"
	"github.com/stubbedev/lys/accounts/credential/credentialtest"
	"github.com/stubbedev/lys/accounts/oauth"
	"github.com/stubbedev/lys/accounts/oauth/oauthtest"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/lib/authcode"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/waittest"
)

var now = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

type fixture struct {
	*accountstest.Service
	auth     *oauthtest.Server
	provider provider.Provider
	keyring  *credentialtest.Keyring
	client   accountsapi.Client
}

const signingIn = `oauth-clients:
  test: {client-id: ` + oauthtest.ClientID + `}
accounts:
  - id: ada
    identity: {address: ada@example.org}
    services: [mail, calendar]
    provider: test
    imap: {host: imap.example.org}
    smtp: {host: smtp.example.org}
  - id: own
    identity: {address: ada@own.example}
    aliases: [{address: lists@own.example}]
    imap: {host: imap.own.example}
    smtp: {host: smtp.own.example}
`

func prepare(t *testing.T) *fixture {
	t.Helper()
	auth := oauthtest.Start(t)
	p := auth.Provider(provider.XOAuth2)
	service := accountstest.New(t, dbustest.Start(t), provider.Table{p})
	service.HTTP, service.Now = auth.HTTP(), func() time.Time { return now }
	keyring := credentialtest.New()
	service.Keyring = keyring
	return &fixture{Service: service, auth: auth, provider: p, keyring: keyring, client: service.Client(t)}
}

func start(t *testing.T, file string) *fixture {
	t.Helper()
	f := prepare(t)
	accountstest.Write(t, f.Store.File, file)
	f.Serve(t)
	return f
}

func (f *fixture) grant(id accountsapi.ID) oauth.Grant {
	return oauth.Grant{Provider: f.provider, Client: f.auth.Client(), Account: id}
}

func (f *fixture) signedIn(t *testing.T, id accountsapi.ID) oauth.Token {
	t.Helper()
	tok := f.auth.Issue(now)
	if err := oauth.Save(t.Context(), f.Keyring, f.grant(id), tok); err != nil {
		t.Fatal(err)
	}
	return tok
}

func (f *fixture) visit(t *testing.T, page string) {
	t.Helper()
	oauthtest.Visit(t, f.auth.Authorize(t, page))
}

func (f *fixture) state(t *testing.T, id accountsapi.ID, s accountsapi.Service) accountsapi.Status {
	t.Helper()
	all, err := f.client.Status(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	st, ok := accountsapi.StatusOf(all, id, s)
	if !ok {
		t.Fatalf("no state of %s of %s in %+v", s, id, all)
	}
	return st
}

func (f *fixture) report(t *testing.T, c accountsapi.Client, st accountsapi.Status) {
	t.Helper()
	if err := c.Report(t.Context(), st); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return f.state(t, st.Account, st.Service) == st }, "the report")
}

type follower struct {
	accounts    chan []accountsapi.Account
	credentials chan accountsapi.ID
	failed      chan error
	sync        chan accountsapi.ID
}

func (f *fixture) follow(t *testing.T) follower {
	t.Helper()
	got := follower{make(chan []accountsapi.Account, 8), make(chan accountsapi.ID, 8), make(chan error, 8), make(chan accountsapi.ID, 8)}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- f.client.Follow(ctx, accountsapi.Follower{
			Accounts:    func(all []accountsapi.Account) { got.accounts <- all },
			Credentials: func(id accountsapi.ID) { got.credentials <- id },
			Sync:        func(id accountsapi.ID) { got.sync <- id },
			Failed:      func(err error) { got.failed <- err },
		})
	}()
	t.Cleanup(func() {
		cancel()
		if err := waittest.For(t, done, "the follower to end"); err != nil {
			t.Error(err)
		}
	})
	return got
}

func TestMailsAccountsAreServedWithNothingLost(t *testing.T) {
	f := prepare(t)
	accountstest.Write(t, f.Store.Former, signingIn)
	issued := f.signedIn(t, "ada")
	for p, password := range map[accountsapi.Protocol]string{accountsapi.IMAP: "in", accountsapi.SMTP: "out"} {
		if err := f.Keyring.Store(t.Context(), "", credential.OfMail("own", p), []byte(password)); err != nil {
			t.Fatal(err)
		}
	}
	f.Serve(t)
	all, err := f.client.Accounts(t.Context())
	if err != nil || len(all) != 2 || all[0].ID != "ada" || all[0].Provider != oauthtest.ProviderName || len(all[1].Aliases) != 1 {
		t.Fatalf("accounts %+v, %v", all, err)
	}
	if data, err := os.ReadFile(f.Store.File); err != nil || string(data) != signingIn {
		t.Fatalf("the moved file: %q, %v", data, err)
	}
	if !strings.Contains(f.Logs.String(), "moved "+f.Store.Former) {
		t.Errorf("logged %q", f.Logs)
	}
	if tok, err := f.client.Token(t.Context(), "ada", accountsapi.ServiceMail); err != nil || tok.Access != issued.Access || tok.Expiry != issued.Expiry.Unix() {
		t.Errorf("mail's token %+v, %v", tok, err)
	}
	for p, want := range map[accountsapi.Protocol]string{accountsapi.IMAP: "in", accountsapi.SMTP: "out"} {
		if got, err := f.client.Password(t.Context(), "own", p); err != nil || string(got) != want {
			t.Errorf("the %s password %q, %v", p, got, err)
		}
	}
	if exchanges, refreshes := f.auth.Counts(); exchanges != 0 || refreshes != 0 {
		t.Errorf("%d exchanges and %d refreshes", exchanges, refreshes)
	}
}

func TestALinkedFileIsServedWhereItIsAndNeverWritten(t *testing.T) {
	f := prepare(t)
	generated := filepath.Join(t.TempDir(), "generated.yaml")
	accountstest.Write(t, generated, signingIn)
	if err := os.MkdirAll(filepath.Dir(f.Store.Former), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(generated, f.Store.Former); err != nil {
		t.Fatal(err)
	}
	f.Serve(t)
	all, err := f.client.Accounts(t.Context())
	if err != nil || len(all) != 2 {
		t.Fatalf("accounts %+v, %v", all, err)
	}
	if !strings.Contains(f.Logs.String(), "is a link") || !strings.Contains(f.Logs.String(), f.Store.File) {
		t.Errorf("logged %q", f.Logs)
	}
	if err := f.client.Save(t.Context(), all[0], nil); !errors.Is(err, accountsapi.ErrLinked) {
		t.Errorf("saving: %v", err)
	}
	if err := f.client.Remove(t.Context(), all[0].ID); !errors.Is(err, accountsapi.ErrLinked) {
		t.Errorf("removing: %v", err)
	}
	if err := f.client.SetPassword(t.Context(), "own", "", []byte("secret")); err != nil {
		t.Errorf("a password is not in the file, and yet: %v", err)
	}
	if data, err := os.ReadFile(generated); err != nil || string(data) != signingIn {
		t.Fatalf("what the link leads to: %q, %v", data, err)
	}
}

func TestTwoServicesThatAskAtOnceRefreshOnce(t *testing.T) {
	f := start(t, signingIn)
	page, err := f.client.SignIn(t.Context(), "ada")
	if err != nil {
		t.Fatal(err)
	}
	followed := f.follow(t)
	waittest.For(t, followed.accounts, "the accounts")
	f.visit(t, page)
	waittest.For(t, followed.credentials, "the sign-in")
	first, err := f.client.Token(t.Context(), "ada", accountsapi.ServiceMail)
	if err != nil {
		t.Fatal(err)
	}
	f.auth.Expire(first.Access)
	got := make(chan accountsapi.Token, 2)
	for _, s := range []accountsapi.Service{accountsapi.ServiceMail, accountsapi.ServiceCalendar} {
		c := f.Client(t)
		go func() {
			tok, err := c.RefreshToken(context.Background(), "ada", s, first.Access)
			if err != nil {
				t.Error(err)
			}
			got <- tok
		}()
	}
	a, b := waittest.For(t, got, "a token"), waittest.For(t, got, "a token")
	if a != b || !f.auth.GoodFor(a.Access, accountsapi.ServiceMail) || !f.auth.GoodFor(a.Access, accountsapi.ServiceCalendar) {
		t.Errorf("tokens %+v and %+v", a, b)
	}
	if _, refreshes := f.auth.Counts(); refreshes != 1 {
		t.Errorf("%d refreshes, want 1", refreshes)
	}
}

func TestARefusedScopeStopsItsServiceAlone(t *testing.T) {
	f := start(t, signingIn)
	f.auth.Deny(oauthtest.Scope(accountsapi.ServiceCalendar))
	followed := f.follow(t)
	waittest.For(t, followed.accounts, "the accounts")
	page, err := f.client.SignIn(t.Context(), "ada")
	if err != nil {
		t.Fatal(err)
	}
	f.visit(t, page)
	waittest.For(t, followed.credentials, "the sign-in")
	if _, err := f.client.Token(t.Context(), "ada", accountsapi.ServiceMail); err != nil {
		t.Errorf("mail: %v", err)
	}
	if _, err := f.client.Token(t.Context(), "ada", accountsapi.ServiceCalendar); !errors.Is(err, accountsapi.ErrNotAllowed) {
		t.Errorf("calendar: %v", err)
	}
	if st := f.state(t, "ada", accountsapi.ServiceCalendar); st.State != accountsapi.StateSignIn || !strings.Contains(st.Error, "calendar") {
		t.Errorf("the calendar is %+v", st)
	}
	if st := f.state(t, "ada", accountsapi.ServiceMail); st.State == accountsapi.StateSignIn {
		t.Errorf("mail is %+v", st)
	}
	if len(f.Announced) != 0 {
		t.Error("a choice the user just made was announced to them")
	}
}

func TestARevokedSignInIsSaidOnceAndTakenBackByANewOne(t *testing.T) {
	f := start(t, signingIn)
	page, err := f.client.SignIn(t.Context(), "ada")
	if err != nil {
		t.Fatal(err)
	}
	followed := f.follow(t)
	waittest.For(t, followed.accounts, "the accounts")
	f.visit(t, page)
	waittest.For(t, followed.credentials, "the sign-in")
	tok, _ := oauth.Load(t.Context(), f.Keyring, f.grant("ada"))
	f.auth.Expire(tok.Access)
	f.auth.Revoke(tok.Refresh)
	for range 2 {
		for _, s := range []accountsapi.Service{accountsapi.ServiceMail, accountsapi.ServiceCalendar} {
			if _, err := f.client.RefreshToken(t.Context(), "ada", s, tok.Access); !errors.Is(err, accountsapi.ErrSignIn) {
				t.Errorf("%s: %v", s, err)
			}
		}
	}
	said := waittest.For(t, f.Announced, "the announcement")
	if said.Account.ID != "ada" || len(f.Announced) != 0 {
		t.Errorf("announced %s, and %d times more", said.Account.ID, len(f.Announced))
	}
	for _, s := range []accountsapi.Service{accountsapi.ServiceMail, accountsapi.ServiceCalendar} {
		if st := f.state(t, "ada", s); st.State != accountsapi.StateSignIn || st.Error == "" {
			t.Errorf("%s is %+v", s, st)
		}
	}
	if page, err = f.client.SignIn(t.Context(), "ada"); err != nil {
		t.Fatal(err)
	}
	f.visit(t, page)
	waittest.For(t, said.Until.Done(), "the announcement to be taken back")
	waittest.For(t, followed.credentials, "the second sign-in")
	if st := f.state(t, "ada", accountsapi.ServiceMail); st.State != accountsapi.StateOffline || st.Error != "" {
		t.Errorf("mail is %+v after signing in", st)
	}
}

func TestASecondSignInTakesThePlaceOfTheFirst(t *testing.T) {
	f := start(t, signingIn)
	first, err := f.client.SignIn(t.Context(), "ada")
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.client.SignIn(t.Context(), "ada")
	if err != nil {
		t.Fatal(err)
	}
	followed := f.follow(t)
	waittest.For(t, followed.accounts, "the accounts")
	f.visit(t, second)
	waittest.For(t, followed.credentials, "the second sign-in")
	back := f.auth.Authorize(t, first)
	hc := http.Client{Timeout: authcode.RequestTimeout}
	waittest.Until(t, func() bool {
		resp, err := hc.Get(back.String())
		if err != nil {
			return true
		}
		_ = resp.Body.Close()
		return false
	}, "the first sign-in to stop waiting")
}

func TestARefusedSignInSaysWhy(t *testing.T) {
	f := start(t, signingIn)
	page, err := f.client.SignIn(t.Context(), "ada")
	if err != nil {
		t.Fatal(err)
	}
	f.auth.Deny(oauthtest.Scope(accountsapi.ServiceMail), oauthtest.Scope(accountsapi.ServiceCalendar))
	f.visit(t, page)
	waittest.Until(t, func() bool {
		st := f.state(t, "ada", accountsapi.ServiceMail)
		return st.State == accountsapi.StateSignIn && strings.Contains(st.Error, "access_denied")
	}, "the refusal")
}

func TestSignInNeedsAClientAndSaysWhereToGetOne(t *testing.T) {
	f := start(t, strings.ReplaceAll(signingIn, "oauth-clients:\n  test: {client-id: "+oauthtest.ClientID+"}\n", ""))
	if _, err := f.client.SignIn(t.Context(), "ada"); !errors.Is(err, accountsapi.ErrNoClient) || !strings.Contains(err.Error(), f.provider.Guide) {
		t.Fatalf("without a client: %v", err)
	}
	for _, bad := range [][2]string{{"nobody", "id"}, {oauthtest.ProviderName, " "}} {
		if err := f.client.SetOAuthClient(t.Context(), bad[0], bad[1], ""); !errors.Is(err, dbusx.ErrInvalidArgs) {
			t.Errorf("a client %q of %q: %v", bad[1], bad[0], err)
		}
	}
	if err := f.client.SetOAuthClient(t.Context(), oauthtest.ProviderName, oauthtest.ClientID+"\n", "hush"); err != nil {
		t.Fatal(err)
	}
	clients, err := f.client.OAuthClients(t.Context())
	if err != nil || len(clients) != 1 || clients[0].ID != oauthtest.ClientID || clients[0].Guide != f.provider.Guide {
		t.Errorf("clients %+v, %v", clients, err)
	}
	page, err := f.client.SignIn(t.Context(), "ada")
	if err != nil {
		t.Fatal(err)
	}
	if u, err := url.Parse(page); err != nil || u.Query().Get("login_hint") != "ada@example.org" {
		t.Errorf("the page %s", page)
	}
	if _, err := f.client.SignIn(t.Context(), "own"); !errors.Is(err, dbusx.ErrInvalidArgs) {
		t.Errorf("an account with a password: %v", err)
	}
}

func own(t *testing.T, f *fixture) accountsapi.Account {
	t.Helper()
	all, err := f.client.Accounts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(all, func(a accountsapi.Account) bool { return a.ID == "own" })
	if at < 0 {
		t.Fatalf("accounts %+v", all)
	}
	return all[at]
}

func TestSyncingReachesTheServicesAndStartsTheirPrograms(t *testing.T) {
	f := prepare(t)
	accountstest.Write(t, f.Store.File, signingIn)
	missing := errors.New("not installed")
	starts := make(chan accountsapi.Service, len(accountsapi.Services()))
	f.Start = func(_ context.Context, s accountsapi.Service) error {
		starts <- s
		if s == accountsapi.ServiceCalendar {
			return missing
		}
		return nil
	}
	f.Serve(t)
	followed := f.follow(t)
	waittest.For(t, followed.accounts, "the accounts")
	mail := accountsapi.Status{Account: "ada", Service: accountsapi.ServiceMail, State: accountsapi.StateConnected, Synced: now.Unix()}
	f.report(t, f.client, mail)
	if err := f.client.Sync(t.Context(), "ada"); err == nil || !strings.Contains(err.Error(), "calendar") || !strings.Contains(err.Error(), missing.Error()) {
		t.Errorf("a program that cannot be started: %v", err)
	}
	if id := waittest.For(t, followed.sync, "the sync"); id != "ada" {
		t.Errorf("synced %s", id)
	}
	for _, want := range []accountsapi.Service{accountsapi.ServiceMail, accountsapi.ServiceCalendar} {
		if got := waittest.For(t, starts, "a start"); got != want {
			t.Errorf("started %s, want %s", got, want)
		}
	}
	if len(starts) != 0 {
		t.Errorf("started %d programs more", len(starts))
	}
	mail.State = accountsapi.StateSyncing
	if st := f.state(t, "ada", accountsapi.ServiceMail); st != mail {
		t.Errorf("mail is %+v, want %+v", st, mail)
	}
	if st := f.state(t, "ada", accountsapi.ServiceCalendar); st.State != accountsapi.StateOffline {
		t.Errorf("the calendar is %+v", st)
	}
	if err := f.client.Sync(t.Context(), "nobody"); !errors.Is(err, accountsapi.ErrNoSuchAccount) {
		t.Errorf("an account there is none of: %v", err)
	}
}

func TestSavingRemovingAndPasswordsReachWhoFollows(t *testing.T) {
	f := start(t, signingIn)
	followed := f.follow(t)
	if all := waittest.For(t, followed.accounts, "the accounts"); len(all) != 2 {
		t.Fatalf("accounts %+v", all)
	}
	a := own(t, f)
	a.ID, a.Name, a.Identity.Address, a.Aliases = "new", "New", "new@own.example", nil
	if err := f.client.Save(t.Context(), a, []byte("secret")); err != nil {
		t.Fatal(err)
	}
	if id := waittest.For(t, followed.credentials, "the password"); id != "new" {
		t.Errorf("credentials of %s", id)
	}
	if all := waittest.For(t, followed.accounts, "the accounts"); len(all) != 3 || all[2].Name != "New" {
		t.Errorf("accounts %+v", all)
	}
	for _, p := range accountsapi.Protocols() {
		if got, err := f.client.Password(t.Context(), "new", p); err != nil || string(got) != "secret" {
			t.Errorf("the %s password %q, %v", p, got, err)
		}
	}
	a.Name = "Renamed"
	if err := f.client.Save(t.Context(), a, nil); err != nil {
		t.Fatal(err)
	}
	if all := waittest.For(t, followed.accounts, "the accounts"); len(all) != 3 || all[2].Name != "Renamed" {
		t.Errorf("accounts %+v", all)
	}
	if err := f.client.Remove(t.Context(), "new"); err != nil {
		t.Fatal(err)
	}
	if all := waittest.For(t, followed.accounts, "the accounts"); len(all) != 2 {
		t.Errorf("accounts %+v", all)
	}
	if f.keyring.Len() != 0 {
		t.Errorf("%d items are left of the removed account", f.keyring.Len())
	}
	if _, err := f.client.Password(t.Context(), "new", accountsapi.IMAP); !errors.Is(err, accountsapi.ErrNoSuchAccount) {
		t.Errorf("the password of a removed account: %v", err)
	}
	if err := f.client.Remove(t.Context(), "new"); !errors.Is(err, accountsapi.ErrNoSuchAccount) {
		t.Errorf("removing it again: %v", err)
	}
}

func TestAnAccountThatIsNoneChangesNothing(t *testing.T) {
	f := start(t, signingIn)
	a := own(t, f)
	a.Mail.IMAP.Host = "not a host"
	if err := f.client.Save(t.Context(), a, []byte("secret")); err == nil || !strings.Contains(err.Error(), "imap host") {
		t.Errorf("saving: %v", err)
	}
	if data, err := os.ReadFile(f.Store.File); err != nil || string(data) != signingIn || f.keyring.Len() != 0 {
		t.Errorf("the file is %q, %v, with %d passwords", data, err, f.keyring.Len())
	}
	for name, err := range map[string]error{
		"an empty password":  f.client.SetPassword(t.Context(), "own", "", nil),
		"an unknown service": f.client.SetPassword(t.Context(), "own", "news", []byte("x")),
		"an unknown state":   f.client.Report(t.Context(), accountsapi.Status{Account: "own", Service: accountsapi.ServiceMail, State: "fine"}),
	} {
		if name != "an unknown state" && !errors.Is(err, dbusx.ErrInvalidArgs) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := f.client.Token(t.Context(), "ada", accountsapi.ServiceTodos); !errors.Is(err, dbusx.ErrInvalidArgs) {
		t.Errorf("a service that is off: %v", err)
	}
	if _, err := f.client.Password(t.Context(), "own", accountsapi.IMAP); !errors.Is(err, accountsapi.ErrNoPassword) {
		t.Errorf("no password: %v", err)
	}
}

func TestAMistakeInTheFileIsSaidAndTheAccountsStand(t *testing.T) {
	f := start(t, signingIn)
	issued := f.signedIn(t, "ada")
	f.FollowFile(t)
	followed := f.follow(t)
	waittest.For(t, followed.accounts, "the accounts")
	accountstest.Write(t, f.Store.File, "accounts: [")
	if err := waittest.For(t, followed.failed, "the mistake"); !errors.Is(err, accountsapi.ErrBadFile) || !strings.Contains(err.Error(), f.Store.File) {
		t.Errorf("the mistake: %v", err)
	}
	if tok, err := f.client.Token(t.Context(), "ada", accountsapi.ServiceMail); err != nil || tok.Access != issued.Access {
		t.Errorf("a token while the file has a mistake: %+v, %v", tok, err)
	}
	if err := f.client.Save(t.Context(), accountsapi.Account{ID: "new"}, nil); !errors.Is(err, accountsapi.ErrBadFile) {
		t.Errorf("saving over the mistake: %v", err)
	}
	accountstest.Write(t, f.Store.File, signingIn)
	waittest.For(t, followed.accounts, "the mended accounts")
}

func TestAFormerKeyIsRenamedInTheFileAndTold(t *testing.T) {
	f := prepare(t)
	accountstest.Write(t, f.Store.File, strings.Replace(signingIn, "    provider: test\n", "    provider: test\n    poll: 5m\n", 1))
	f.Serve(t)
	f.FollowFile(t)
	waittest.Until(t, func() bool { return strings.Contains(f.Logs.String(), "poll-minutes: 5, was poll: 5m") }, "word of the former key")
	if data, err := os.ReadFile(f.Store.File); err != nil || !strings.Contains(string(data), "    poll-minutes: 5\n") {
		t.Errorf("the file holds %v\n%s", err, data)
	}
	if all, err := f.client.Accounts(t.Context()); err != nil || len(all) != 2 || all[0].Mail.Poll != 5*time.Minute {
		t.Errorf("accounts %+v, %v", all, err)
	}
}

func imapAccount(id accountsapi.ID) accountsapi.Account {
	return accountsapi.Account{
		ID: id, Identity: accountsapi.Identity{Address: "ada@example.org"}, Services: []accountsapi.Service{accountsapi.ServiceMail},
		Mail: accountsapi.MailSettings{IMAP: accountsapi.Server{Host: "imap.example.org"}, SMTP: accountsapi.Server{Host: "smtp.example.org"}},
	}
}

func TestTheAccountsStandWhileTheirFileIsGone(t *testing.T) {
	f := start(t, signingIn)
	f.FollowFile(t)
	followed := f.follow(t)
	waittest.For(t, followed.accounts, "the accounts")
	if err := os.Remove(f.Store.File); err != nil {
		t.Fatal(err)
	}
	if all := waittest.For(t, followed.accounts, "the accounts without a file"); len(all) != 2 {
		t.Errorf("a file that went left %+v", all)
	}
	if !strings.Contains(f.Logs.String(), f.Store.File+" is not there") {
		t.Errorf("logged %q", f.Logs)
	}
	if err := f.client.Save(t.Context(), imapAccount("new"), nil); err != nil {
		t.Fatal(err)
	}
	if cfg, err := f.Store.Load(); err != nil || len(cfg.Accounts) != 3 {
		t.Errorf("saving an account wrote %+v, %v", cfg.Accounts, err)
	}
	accountstest.Write(t, f.Store.File, "accounts: []\n")
	waittest.Until(t, func() bool { return len(waittest.For(t, followed.accounts, "a file without accounts")) == 0 }, "no accounts")
}

func TestNoFileIsNoAccountsToAskForAndNoneRemoved(t *testing.T) {
	f := prepare(t)
	f.Serve(t)
	if all, err := f.client.Accounts(t.Context()); err != nil || len(all) != 0 {
		t.Errorf("accounts %+v, %v", all, err)
	}
	followed := f.follow(t)
	if err := waittest.For(t, followed.failed, "that there is no file"); !errors.Is(err, accountsapi.ErrNoFile) {
		t.Errorf("a follower heard %v", err)
	}
	if len(followed.accounts) != 0 {
		t.Errorf("a follower heard of the accounts %+v", <-followed.accounts)
	}
	if err := f.client.Save(t.Context(), imapAccount("new"), nil); err != nil {
		t.Fatal(err)
	}
	if all := waittest.For(t, followed.accounts, "the first account"); len(all) != 1 {
		t.Errorf("accounts %+v", all)
	}
}

func TestAServiceIsOfflineOnceItsProgramLeft(t *testing.T) {
	f := start(t, signingIn)
	if st := f.state(t, "own", accountsapi.ServiceMail); st.State != accountsapi.StateOffline {
		t.Errorf("before anyone said anything: %+v", st)
	}
	conn := f.Bus.Conn(t)
	mail := accountsapi.NewClient(conn)
	f.report(t, mail, accountsapi.Status{Account: "own", Service: accountsapi.ServiceMail, State: accountsapi.StateSyncing})
	f.report(t, mail, accountsapi.Status{Account: "own", Service: accountsapi.ServiceMail, State: accountsapi.StateConnected, Synced: 100})
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return f.state(t, "own", accountsapi.ServiceMail).State == accountsapi.StateOffline }, "the service to be offline")
	if st := f.state(t, "own", accountsapi.ServiceMail); st.Synced != 100 {
		t.Errorf("it forgot when it was synced: %+v", st)
	}
}

func TestARefusedPasswordIsSaidOnlyWhenItUsedToWork(t *testing.T) {
	f := start(t, signingIn)
	mail := f.Client(t)
	refused := accountsapi.Status{Account: "own", Service: accountsapi.ServiceMail, State: accountsapi.StateSignIn, Error: "the server refused the password"}
	connected := accountsapi.Status{Account: "own", Service: accountsapi.ServiceMail, State: accountsapi.StateConnected}
	login := func() {
		t.Helper()
		if _, err := f.client.Password(t.Context(), "own", accountsapi.IMAP); err != nil {
			t.Fatal(err)
		}
	}
	f.report(t, mail, refused)
	if err := f.client.SetPassword(t.Context(), "own", "", []byte("mistyped")); err != nil {
		t.Fatal(err)
	}
	login()
	f.report(t, mail, refused)
	if err := f.client.SetPassword(t.Context(), "own", "", []byte("right")); err != nil {
		t.Fatal(err)
	}
	if len(f.Announced) != 0 {
		t.Fatal("a password that never worked was announced")
	}
	login()
	f.report(t, mail, connected)
	f.report(t, mail, refused)
	said := waittest.For(t, f.Announced, "the announcement")
	f.report(t, mail, connected)
	waittest.For(t, said.Until.Done(), "the announcement to be taken back")
}

func TestDiscoverAnswersOverTheBus(t *testing.T) {
	f := start(t, "accounts: []\n")
	found, err := f.client.Discover(t.Context(), "ada@fastmail.com")
	if err != nil || found.Provider != "fastmail" || found.IMAP.Host == "" {
		t.Errorf("found %+v, %v", found, err)
	}
	found, err = f.client.Discover(t.Context(), "ada@example.org")
	if err != nil || len(found.Missing) != 4 || len(found.Tried) == 0 {
		t.Errorf("found %+v, %v", found, err)
	}
	if _, err := f.client.Discover(t.Context(), "ada"); !errors.Is(err, accountsapi.ErrBadAddress) {
		t.Errorf("no address: %v", err)
	}
}

func TestFollowHearsAServiceThatStartsAgain(t *testing.T) {
	f := prepare(t)
	accountstest.Write(t, f.Store.File, signingIn)
	followed := f.follow(t)
	if err := waittest.For(t, followed.failed, "the missing service"); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("without the service: %v", err)
	}
	f.Serve(t)
	if all := waittest.For(t, followed.accounts, "the accounts"); len(all) != 2 {
		t.Errorf("accounts %+v", all)
	}
}

func TestReportsAreTakenInTheOrderTheyWereMade(t *testing.T) {
	f := start(t, signingIn)
	mail := f.Client(t)
	last := accountsapi.Status{Account: "own", Service: accountsapi.ServiceMail, State: accountsapi.StateConnected, Error: "last"}
	for range 200 {
		if err := mail.Report(t.Context(), accountsapi.Status{Account: "own", Service: accountsapi.ServiceMail, State: accountsapi.StateSyncing}); err != nil {
			t.Fatal(err)
		}
	}
	f.report(t, mail, last)
	if st := f.state(t, "own", accountsapi.ServiceMail); st != last {
		t.Fatalf("%+v after the last report", st)
	}
}
