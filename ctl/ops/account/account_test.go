package account

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/opstest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t, "accounts/accountsapi", "lib/urischeme")
}

const (
	hidden = "hunter2"
	page   = "https://login.example/authorize"
)

var (
	imapServer = accountsapi.Server{Host: "imap.example.org", Port: 993, Security: accountsapi.TLS}
	smtpServer = accountsapi.Server{Host: "smtp.example.org", Port: 587, Security: accountsapi.StartTLS}
	everything = accountsapi.Found{
		IMAP: imapServer, SMTP: smtpServer,
		CalDAV: accountsapi.DAV{URL: "https://dav.example.org/cal/"}, CardDAV: accountsapi.DAV{URL: "https://dav.example.org/card/"},
	}
)

type fakeKeeper struct {
	all     []accountsapi.Account
	found   accountsapi.Found
	did     []string
	failure error
}

func (f *fakeKeeper) note(format string, args ...any) error {
	f.did = append(f.did, fmt.Sprintf(format, args...))
	return f.failure
}

func (f *fakeKeeper) Accounts(context.Context) ([]accountsapi.Account, error) {
	return slices.Clone(f.all), nil
}

// Changes ticks once, after another account came.
func (f *fakeKeeper) Changes(context.Context) (<-chan struct{}, func() error, error) {
	ticks := make(chan struct{})
	go func() {
		defer close(ticks)
		ticks <- struct{}{}
	}()
	return ticks, func() error { return nil }, nil
}

func (f *fakeKeeper) Status(context.Context) ([]accountsapi.Status, error) {
	var out []accountsapi.Status
	for _, a := range f.all {
		for _, s := range a.Services {
			st := accountsapi.Status{Account: a.ID, Service: s, State: accountsapi.StateConnected}
			if a.Provider == "google" {
				st.State, st.Error = accountsapi.StateSignIn, "no google token"
			}
			out = append(out, st)
		}
	}
	return out, nil
}

func (f *fakeKeeper) Discover(_ context.Context, address string) (accountsapi.Found, error) {
	return f.found, f.note("discover %s", address)
}

func (f *fakeKeeper) Save(_ context.Context, a accountsapi.Account, password []byte) error {
	f.all = append(slices.DeleteFunc(f.all, func(o accountsapi.Account) bool { return o.ID == a.ID }), a)
	return f.note("save %s with %q", a.ID, password)
}

func (f *fakeKeeper) Remove(_ context.Context, id accountsapi.ID) error {
	return f.note("remove %s", id)
}

func (f *fakeKeeper) SetPassword(_ context.Context, id accountsapi.ID, own accountsapi.Service, password []byte) error {
	return f.note("password %s %q %q", id, own, password)
}

func (f *fakeKeeper) SignIn(_ context.Context, id accountsapi.ID) (string, error) {
	return page, f.note("sign in %s", id)
}

func (f *fakeKeeper) Sync(_ context.Context, id accountsapi.ID) error {
	return f.note("sync %s", id)
}

func (f *fakeKeeper) OAuthClients(context.Context) ([]accountsapi.OAuthClient, error) {
	return []accountsapi.OAuthClient{{Provider: "google", Title: "Google", Guide: "https://guide.example/", ID: "1.apps"}}, nil
}

func (f *fakeKeeper) SetOAuthClient(_ context.Context, provider, id, secret string) error {
	return f.note("client %s %s %q", provider, id, secret)
}

func filled() *fakeKeeper {
	return &fakeKeeper{found: everything, all: []accountsapi.Account{
		{
			ID: "work", Name: "Work", Identity: accountsapi.Identity{Name: "Ada", Address: "ada@work.example", Signature: "Ada"},
			Aliases:  []accountsapi.Identity{{Address: "lists@work.example"}},
			Services: []accountsapi.Service{accountsapi.ServiceMail}, Mail: accountsapi.MailSettings{IMAP: imapServer, SMTP: smtpServer, Sent: "Sent Items"},
		},
		{
			ID: "gmail", Name: "Gmail", Provider: "google", Identity: accountsapi.Identity{Address: "ada@gmail.example"},
			Services: []accountsapi.Service{accountsapi.ServiceMail, accountsapi.ServiceCalendar}, Mail: accountsapi.MailSettings{IMAP: imapServer, SMTP: smtpServer},
			CalDAV: everything.CalDAV,
		},
	}}
}

func TestTheCommands(t *testing.T) {
	const (
		work  = "Work\tada@work.example\t\tmail: connected\twork\t\n"
		gmail = "Gmail\tada@gmail.example\tgoogle\tmail: sign-in, calendar: sign-in\tgmail\tno google token\n"
	)
	fails := func(status int, err string) clitest.Outcome { return clitest.Outcome{Status: status, Err: err + "\n"} }
	for _, c := range []struct {
		args  []string
		input string
		want  clitest.Outcome
		did   []string
	}{
		{args: []string{"list"}, want: clitest.Outcome{Out: work + gmail}},
		{args: []string{"remove", "Gmail", "--yes"}, want: clitest.Outcome{Out: "gmail\tforgotten\n"}, did: []string{"remove gmail"}},
		{args: []string{"remove", "play", "--yes"}, want: fails(1, `lysctl account remove: the fake service: no account is called "play"`)},
		{args: []string{"password", "work", "-"}, input: hidden + "\n", want: clitest.Outcome{Out: "work\tpassword kept\n"}, did: []string{`password work "" "hunter2"`}},
		{args: []string{"password", "ADA@work.example", "-", "--service", "calendar"}, input: hidden, want: clitest.Outcome{Out: "work\tpassword kept\n"}, did: []string{`password work "calendar" "hunter2"`}},
		{args: []string{"sign-in", "gmail"}, want: clitest.Outcome{Out: page + "\n"}, did: []string{"sign in gmail"}},
		{args: []string{"sign-in", "gmail", "--json"}, want: clitest.Outcome{Out: `{"account":"gmail","address":"` + page + `"}` + "\n"}, did: []string{"sign in gmail"}},
		{args: []string{"sync", "Gmail"}, want: clitest.Outcome{Out: "gmail\tlooking for what changed\n"}, did: []string{"sync gmail"}},
		{args: []string{"sync", "play"}, want: fails(1, `lysctl account sync: the fake service: no account is called "play"`)},
		{args: []string{"clients"}, want: clitest.Outcome{Out: "google\t1.apps\thttps://guide.example/\n"}},
		{args: []string{"set-client", "google", "2.apps", "--secret", "-"}, input: "s", want: clitest.Outcome{Out: "google\t2.apps\n"}, did: []string{`client google 2.apps "s"`}},
		{args: []string{"use", "work", "mail", "on"}, want: clitest.Outcome{Out: "Account\tWork\nAddress\tada@work.example\nProvider\t\nUsed for\tmail: connected\nID\twork\nError\t\n"}},
	} {
		f := filled()
		if got := (clitest.Console{Input: c.input}).Run(noun(clitest.Service[keeper](f)), append([]string{"account"}, c.args...)...); got != c.want {
			t.Errorf("%v: %+v, want %+v", c.args, got, c.want)
		}
		if !slices.Equal(f.did, c.did) {
			t.Errorf("%v did %q, want %q", c.args, f.did, c.did)
		}
	}
}

func TestAnAccountIsAddedByItsAddress(t *testing.T) {
	google := everything
	google.Provider = "google"
	for name, c := range map[string]struct {
		args     string
		found    accountsapi.Found
		services []accountsapi.Service
		says     string
		want     accountsapi.Account
	}{
		"mail": {
			args: "--password -", found: everything, says: "added",
			want: accountsapi.Account{Mail: accountsapi.MailSettings{IMAP: imapServer, SMTP: smtpServer}},
		},
		"calendars alone": {
			args: "--service todos --service calendar --username ada --password -", found: everything, services: []accountsapi.Service{accountsapi.ServiceTodos, accountsapi.ServiceCalendar}, says: "added",
			want: accountsapi.Account{CalDAV: accountsapi.DAV{URL: everything.CalDAV.URL, Username: "ada"}},
		},
		"signed in to": {
			found: google, says: "added; sign-in signs in to it",
			want: accountsapi.Account{Provider: "google", Mail: accountsapi.MailSettings{IMAP: imapServer, SMTP: smtpServer}},
		},
		"with an app password": {
			args: "--password -", found: google, says: "added",
			want: accountsapi.Account{Mail: accountsapi.MailSettings{IMAP: imapServer, SMTP: smtpServer}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeKeeper{found: c.found}
			got := (clitest.Console{Input: hidden}).Run(noun(clitest.Service[keeper](f)), append(strings.Fields("account add ada@example.org --name Home --person Ada"), strings.Fields(c.args)...)...)
			if got.Out != "home\t"+c.says+"\n" || len(f.all) != 1 {
				t.Fatalf("%+v, saved %+v", got, f.all)
			}
			want := c.want
			want.ID, want.Name, want.Identity, want.Services = "home", "Home", accountsapi.Identity{Name: "Ada", Address: "ada@example.org"}, c.services
			if want.Services == nil {
				want.Services = []accountsapi.Service{accountsapi.ServiceMail}
			}
			if !f.all[0].Equal(want) {
				t.Errorf("saved\n%+v, want\n%+v", f.all[0], want)
			}
		})
	}
}

func TestServersThatAreGivenAreNotLookedFor(t *testing.T) {
	f := &fakeKeeper{}
	got := (clitest.Console{Input: hidden}).Run(noun(clitest.Service[keeper](f)), strings.Fields("account add ada@example.org --imap imap.example.org --smtp smtp.example.org:587 --password -")...)
	if got.Status != 0 || !slices.Equal(f.did, []string{`save ada-example-org with "hunter2"`}) {
		t.Fatalf("%+v, did %q", got, f.did)
	}
	if m := f.all[0].Mail; m.IMAP != (accountsapi.Server{Host: "imap.example.org", Security: accountsapi.TLS}) || m.SMTP != smtpServer {
		t.Errorf("servers %+v", m)
	}
}

func TestAnAccountThatCannotBeAddedSaysWhatIsMissing(t *testing.T) {
	nothing := accountsapi.Found{Missing: accountsapi.Protocols(), Tried: []accountsapi.Attempt{{Where: "https://autoconfig.example.org", Error: "no such host"}}}
	for args, c := range map[string]struct {
		found  accountsapi.Found
		status int
		says   string
	}{
		"":                                 {found: nothing, status: 1, says: "no IMAP server was found for ada@example.org; give it with --imap: https://autoconfig.example.org: no such host"},
		"--imap imap.example.org":          {found: nothing, status: 1, says: "no SMTP server was found for ada@example.org; give it with --smtp"},
		"--service contacts":               {found: nothing, status: 1, says: "no CARDDAV server was found for ada@example.org; give it with --carddav"},
		"--name Work":                      {found: everything, status: 1, says: `there is an account with the id "work" already`},
		"--name -- —":                      {status: 2},
		"--imap imap.example.org:99999999": {status: 2, says: `"imap.example.org:99999999" is neither HOST nor HOST:PORT`},
		"--imap a:b:c":                     {status: 2, says: `"a:b:c" is neither HOST nor HOST:PORT`},
		"--name Home":                      {found: everything, status: 2, says: "this account needs its password: --password"},
	} {
		f := filled()
		f.found = c.found
		got := (clitest.Console{}).Run(noun(clitest.Service[keeper](f)), append([]string{"account", "add", "ada@example.org"}, strings.Fields(args)...)...)
		if got.Status != c.status || !strings.Contains(got.Err, c.says) || len(f.all) != 2 {
			t.Errorf("%s: %+v, want %d %q; %d accounts", args, got, c.status, c.says, len(f.all))
		}
	}
}

func TestTurningAServiceOnFindsItsServerAndKeepsTheRest(t *testing.T) {
	f := filled()
	before := f.all[0]
	if got := (clitest.Console{}).Run(noun(clitest.Service[keeper](f)), "account", "use", "work", "contacts", "on"); got.Status != 0 {
		t.Fatalf("%+v", got)
	}
	want := before
	want.Services, want.CardDAV.URL = []accountsapi.Service{accountsapi.ServiceMail, accountsapi.ServiceContacts}, everything.CardDAV.URL
	if got := f.all[len(f.all)-1]; !got.Equal(want) {
		t.Errorf("saved\n%+v, want\n%+v", got, want)
	}
	f = filled()
	if got := (clitest.Console{}).Run(noun(clitest.Service[keeper](f)), "account", "use", "gmail", "calendar", "toggle"); got.Status != 0 {
		t.Fatalf("%+v", got)
	}
	if got := f.all[len(f.all)-1]; !slices.Equal(got.Services, []accountsapi.Service{accountsapi.ServiceMail}) || len(f.did) != 1 {
		t.Errorf("saved %+v, did %q", got, f.did)
	}
}

func TestAnAccountPastTheLimitsIsNotThere(t *testing.T) {
	denied := opstest.Denied{op.Account: {"work"}}
	for verb, args := range map[string]string{
		"show": `{"account":"work"}`, "remove": `{"account":"work"}`, "use": `{"account":"work","service":"mail","state":"off"}`,
		"password": `{"account":"work","password":"x"}`, "sign-in": `{"account":"work"}`, "sync": `{"account":"work"}`,
	} {
		f := filled()
		opstest.Case{Denied: denied, Verb: verb, Args: args, Fails: `the fake service: no account is called "work"`}.Run(t, noun(clitest.Service[keeper](f)))
		if len(f.did) != 0 {
			t.Errorf("%s did %q", verb, f.did)
		}
	}
	f := filled()
	opstest.Case{Denied: denied, Verb: "add", Args: `{"address":"ada@example.org","name":"Work","password":"x"}`, Fails: "the fake service: unknown account: work"}.Run(t, noun(clitest.Service[keeper](f)))
	l := limited{keeper: filled(), limits: func(_ op.Scope, name string) bool { return name != "work" }}
	for what, do := range map[string]func() error{
		"remove":   func() error { return l.Remove(t.Context(), "work") },
		"password": func() error { return l.SetPassword(t.Context(), "work", "", nil) },
		"sync":     func() error { return l.Sync(t.Context(), "work") },
		"sign in":  func() error { _, err := l.SignIn(t.Context(), "work"); return err },
	} {
		if do() == nil {
			t.Errorf("%s went through", what)
		}
	}
	if st, err := l.Status(t.Context()); err != nil || len(st) != 2 {
		t.Errorf("status %+v, %v", st, err)
	}
}

func TestTheAccountsAreFollowed(t *testing.T) {
	f := filled()
	before, told := len(f.all), []int{}
	for all, err := range follow(t.Context(), f) {
		if err != nil {
			t.Fatal(err)
		}
		told = append(told, len(all))
		if len(told) == 1 {
			f.all = append(f.all, accountsapi.Account{ID: "new"})
		}
	}
	if !slices.Equal(told, []int{before, before + 1}) {
		t.Errorf("followed %v accounts, want %d and one more", told, before)
	}
}

func TestAFailureIsTold(t *testing.T) {
	f := filled()
	f.failure = errors.New("the keyring is locked")
	got := (clitest.Console{Input: hidden}).Run(noun(clitest.Service[keeper](f)), "account", "password", "work", "-")
	if got.Status != 1 || got.Out != "" || !strings.Contains(got.Err, "the keyring is locked") || strings.Contains(got.Err, hidden) {
		t.Errorf("%+v", got)
	}
}
