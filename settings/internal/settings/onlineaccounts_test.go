package settings

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/useraccount"
	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

type setPassword struct {
	id       accountsapi.ID
	own      accountsapi.Service
	password string
}

type fakeOnlineAccounts struct {
	all       []accountsapi.Account
	status    []accountsapi.Status
	clients   []accountsapi.OAuthClient
	found     accountsapi.Found
	readErr   error
	findErr   error
	saveErr   error
	signInErr error
	passwords []setPassword
	asked     []string
	removed   []accountsapi.ID
	synced    []accountsapi.ID
	signedIn  []accountsapi.ID
	closed    int
	// looking runs while servers are looked for.
	looking func()
}

func (c *fakeOnlineAccounts) Accounts(context.Context) ([]accountsapi.Account, error) {
	return c.all, c.readErr
}

func (c *fakeOnlineAccounts) Status(context.Context) ([]accountsapi.Status, error) {
	return c.status, nil
}

func (c *fakeOnlineAccounts) Changes(context.Context) (<-chan struct{}, func() error, error) {
	return make(chan struct{}), func() error { return nil }, nil
}

func (c *fakeOnlineAccounts) Discover(_ context.Context, address string) (accountsapi.Found, error) {
	c.asked = append(c.asked, address)
	if c.looking != nil {
		c.looking()
	}
	return c.found, c.findErr
}

func (c *fakeOnlineAccounts) Save(_ context.Context, a accountsapi.Account, password []byte) error {
	if c.saveErr != nil {
		return c.saveErr
	}
	if len(password) > 0 {
		c.passwords = append(c.passwords, setPassword{id: a.ID, password: string(password)})
	}
	all := slices.Clone(c.all)
	if at := slices.IndexFunc(all, func(o accountsapi.Account) bool { return o.ID == a.ID }); at >= 0 {
		all[at] = a
	} else {
		all = append(all, a)
	}
	c.all = all
	return nil
}

func (c *fakeOnlineAccounts) Remove(_ context.Context, id accountsapi.ID) error {
	c.removed = append(c.removed, id)
	c.all = slices.DeleteFunc(slices.Clone(c.all), func(a accountsapi.Account) bool { return a.ID == id })
	return nil
}

func (c *fakeOnlineAccounts) SetPassword(_ context.Context, id accountsapi.ID, own accountsapi.Service, password []byte) error {
	c.passwords = append(c.passwords, setPassword{id, own, string(password)})
	return nil
}

func (c *fakeOnlineAccounts) SignIn(_ context.Context, id accountsapi.ID) (string, error) {
	c.signedIn = append(c.signedIn, id)
	return signInPage + string(id), c.signInErr
}

func (c *fakeOnlineAccounts) Sync(_ context.Context, id accountsapi.ID) error {
	c.synced = append(c.synced, id)
	return nil
}

func (c *fakeOnlineAccounts) OAuthClients(context.Context) ([]accountsapi.OAuthClient, error) {
	return c.clients, nil
}

func (c *fakeOnlineAccounts) SetOAuthClient(_ context.Context, name, id, _ string) error {
	c.signInErr = nil
	c.clients = []accountsapi.OAuthClient{{Provider: name, ID: id}}
	return nil
}

func (c *fakeOnlineAccounts) Close() error {
	c.closed++
	return nil
}

const signInPage = "https://accounts.example/authorize?account="

func workAccount() accountsapi.Account {
	const user = "ada@work.example"
	return accountsapi.Account{
		ID: "work", Name: "Work",
		Identity: accountsapi.Identity{Name: "Ada", Address: user, Signature: "The Countess"},
		Aliases:  []accountsapi.Identity{{Name: "Lists", Address: "lists@work.example", Signature: "A."}},
		Services: []accountsapi.Service{accountsapi.ServiceMail, accountsapi.ServiceCalendar},
		CalDAV:   accountsapi.DAV{URL: "https://dav.work.example/", Username: user},
		Mail: accountsapi.MailSettings{
			IMAP:  accountsapi.Server{Host: "imap.work.example", Port: 993, Security: accountsapi.TLS, Username: user},
			SMTP:  accountsapi.Server{Host: "smtp.work.example", Port: 465, Security: accountsapi.TLS, Username: "relay"},
			Watch: []string{accountsapi.Inbox, "Lists"}, Hide: []string{"Calendar"}, Archive: "Old", Trash: "Bin", Sent: "Sent Items", Drafts: "Concepts", InitialFetch: 7, Poll: 5 * time.Minute,
		},
	}
}

func googleAccount() accountsapi.Account {
	return accountsapi.Account{
		ID: "home", Name: "ada@gmail.com", Provider: provider.Google,
		Identity: accountsapi.Identity{Name: "Ada", Address: "ada@gmail.com"},
		Services: accountsapi.Services(),
	}
}

type accountsRig struct {
	ctl     *fakeOnlineAccounts
	k       *kit
	pickers *fakePickers
	opened  []string
}

func newAccountsRig(t *testing.T, ctl *fakeOnlineAccounts) *accountsRig {
	t.Helper()
	return (&accountsRig{k: testKit(t, ""), pickers: &fakePickers{}}).on(ctl)
}

// on has the page of r show the accounts of ctl.
func (r *accountsRig) on(ctl *fakeOnlineAccounts) *accountsRig {
	r.ctl, r.k.pickers = ctl, r.pickers
	r.k.onlineAccounts = func() (accountsControl, error) { return ctl, nil }
	r.k.openURI = func(uri string) error { r.opened = append(r.opened, uri); return nil }
	r.k.currentAccount = func() (useraccount.Account, error) {
		return useraccount.Account{Name: "ada", RealName: "Ada Lovelace"}, nil
	}
	return r
}

func (r *accountsRig) said(service accountsapi.Service, id accountsapi.ID, state accountsapi.State, why string, ago time.Duration) {
	st := accountsapi.Status{Account: id, Service: service, State: state, Error: why}
	if ago != 0 {
		st.Synced = r.k.clock.Now().Add(-ago).Unix()
	}
	r.ctl.status = append(r.ctl.status, st)
}

func (r *accountsRig) dialog(t *testing.T) app.DialogConfig {
	t.Helper()
	if len(r.pickers.dialogs) == 0 {
		t.Fatal("no dialog is open")
	}
	return r.pickers.dialogs[len(r.pickers.dialogs)-1]
}

func fieldNamed(t *testing.T, in widget.Widget, key string) *widget.Entry {
	t.Helper()
	for _, e := range treetest.All[*widget.Entry](in) {
		if widget.Describe(e).Name == locale.T().Get(key) {
			return e
		}
	}
	t.Fatalf("no field %q in %q", locale.T().Get(key), treetest.Labels(in))
	return nil
}

func (r *accountsRig) typeInto(t *testing.T, key, text string) {
	t.Helper()
	fieldNamed(t, r.dialog(t).Content, key).SetText(text)
}

func (r *accountsRig) choose(t *testing.T, title string) {
	t.Helper()
	for _, row := range partsIn[*settingRow](r.dialog(t).Content) {
		if row.Title() == title {
			row.ClickAt(widget.Point{})
			return
		}
	}
	t.Fatalf("%q is not offered", title)
}

func (r *accountsRig) confirm() { r.pickers.respond(responseConfirm) }

func (r *accountsRig) shows(t *testing.T, text string) {
	t.Helper()
	if got := treetest.Labels(r.dialog(t).Content); !slices.Contains(got, text) {
		t.Fatalf("the dialog says %q, want %q among it", got, text)
	}
}

func worded(key string, args ...i18n.Arg) string {
	return i18n.Unisolated(locale.T().Get(key, args...))
}

func problemOf(w *serviceRow) string {
	if !w.problem.kind.shown() {
		return ""
	}
	return i18n.Unisolated(w.problem.Text())
}

func TestAnAccountSaysHowEachOfItsServicesDoes(t *testing.T) {
	r := newAccountsRig(t, &fakeOnlineAccounts{all: []accountsapi.Account{workAccount(), googleAccount()}})
	r.said(accountsapi.ServiceMail, "work", accountsapi.StateConnected, "", 5*time.Minute)
	r.said(accountsapi.ServiceCalendar, "work", accountsapi.StateOffline, "HTTP 503", 3*time.Hour)
	for _, s := range accountsapi.Services() {
		r.said(s, "home", accountsapi.StateSignIn, "invalid_grant", 0)
	}
	p := newAccountsPanel(r.k)
	work, home := p.cards[0], p.cards[1]
	if work.head.Title() != "Work" || i18n.Unisolated(work.head.Description()) != "ada@work.example · imap.work.example" || home.head.Description() != "Google" {
		t.Errorf("rows %q %q, %q %q", work.head.Title(), work.head.Description(), home.head.Title(), home.head.Description())
	}
	says := make([]string, len(work.services))
	for i, w := range work.services {
		says[i] = i18n.Unisolated(w.row.Description())
	}
	count := func(n int64) i18n.Arg { return i18n.Int("count", n) }
	hours := worded("settings-accounts-synced-hours", count(3))
	want := []string{worded("settings-accounts-synced-minutes", count(5)), hours, worded("settings-accounts-needs-server"), worded("settings-accounts-service-off")}
	if !slices.Equal(says, want) {
		t.Errorf("services say %q, want %q", says, want)
	}
	if got := i18n.Unisolated(work.synced.Text()); got != hours {
		t.Errorf("the account was synced %q, want %q as the service furthest behind", got, hours)
	}
	if !work.warning.Visible() || !strings.Contains(widget.Describe(work.warning).Name, serviceName(accountsapi.ServiceCalendar)) {
		t.Errorf("the closed row warns %v of %q", work.warning.Visible(), widget.Describe(work.warning).Name)
	}
	if work.fold.isOpen() || !home.fold.isOpen() {
		t.Error("only the account to sign in again is to open")
	}
	calendar := work.services[1]
	if problemOf(calendar) != worded("settings-accounts-service-failed") || calendar.problem.detail.Text() != "HTTP 503" || problemOf(work.services[0]) != "" {
		t.Errorf("the calendar says %q and mail %q", problemOf(calendar), problemOf(work.services[0]))
	}
	if !work.access.Visible() || home.access.Visible() {
		t.Error("the way back in is to be offered once: where it is refused, or else on its row")
	}
	for i, w := range home.services {
		if (problemOf(w) != "") != (i == 0) {
			t.Errorf("%s says %q", w.service, problemOf(w))
		}
	}
	home.services[0].problem.runAction()
	if !slices.Equal(r.opened, []string{signInPage + "home"}) {
		t.Errorf("signing in opened %q", r.opened)
	}
}

func TestSayingTheSameFailureAgainLeavesItsReasonOpen(t *testing.T) {
	r := newAccountsRig(t, &fakeOnlineAccounts{all: []accountsapi.Account{workAccount()}})
	r.said(accountsapi.ServiceMail, "work", accountsapi.StateSignIn, "NO [AUTHENTICATIONFAILED]", 0)
	p := newAccountsPanel(r.k)
	mail := p.cards[0].services[0]
	line := mail.problem
	line.reveal.setOpen(true)
	p.load()
	if mail.problem != line || !line.reveal.isOpen() {
		t.Error("a tick closed the reason the user opened")
	}
	r.ctl.status[0].State = accountsapi.StateConnected
	p.load()
	if problemOf(mail) != "" || p.cards[0].warning.Visible() {
		t.Error("an account that is well again still says what was wrong")
	}
}

func TestAccountsThatCannotBeReadOfferNoWayToAddOne(t *testing.T) {
	r := newAccountsRig(t, &fakeOnlineAccounts{readErr: errors.New("accounts.yaml: line 3: unknown key")})
	p := newAccountsPanel(r.k)
	if !p.state.kind.failed() || p.add.root.Visible() {
		t.Error("an unreadable file offers to add an account")
	}
	r.ctl.readErr = nil
	p.state.runAction()
	if p.state.kind.failed() || !p.add.root.Visible() || p.state.root.Title() != worded("settings-accounts-none") {
		t.Errorf("once read, it says %q", p.state.root.Title())
	}
	p.close()
	if r.ctl.closed != 1 {
		t.Errorf("closed the connection %d times", r.ctl.closed)
	}
}

func TestAServiceIsTurnedOnWithTheServerThatIsFoundOrAskedFor(t *testing.T) {
	dav := accountsapi.DAV{URL: "https://contacts.work.example/", Username: "ada@work.example"}
	for name, c := range map[string]struct {
		found accountsapi.Found
		typed string
		want  string
		says  string
	}{
		"found":     {found: accountsapi.Found{CardDAV: dav}, want: dav.URL},
		"asked for": {typed: "cloud.work.example", want: "https://cloud.work.example"},
		"no server": {typed: "http://cloud.work.example", says: accountNoServer.text()},
	} {
		t.Run(name, func(t *testing.T) {
			r := newAccountsRig(t, &fakeOnlineAccounts{all: []accountsapi.Account{workAccount()}, found: c.found})
			p := newAccountsPanel(r.k)
			p.cards[0].services[2].on.Toggle()
			if !slices.Equal(r.ctl.asked, []string{"ada@work.example"}) {
				t.Fatalf("looked for %q", r.ctl.asked)
			}
			if c.typed != "" {
				r.typeInto(t, "settings-accounts-server-carddav", c.typed)
				r.confirm()
			}
			if c.says != "" {
				r.shows(t, c.says)
				if r.ctl.all[0].Uses(accountsapi.ServiceContacts) {
					t.Error("saved without a server")
				}
				return
			}
			want := workAccount().Turned(accountsapi.ServiceContacts, true)
			want.CardDAV = accountsapi.DAV{URL: c.want, Username: dav.Username}
			if !r.ctl.all[0].Equal(want) {
				t.Errorf("saved %+v, want %+v", r.ctl.all[0], want)
			}
		})
	}
}

func TestAServiceIsTurnedOffWithoutLosingItsServer(t *testing.T) {
	r := newAccountsRig(t, &fakeOnlineAccounts{all: []accountsapi.Account{workAccount()}})
	p := newAccountsPanel(r.k)
	p.cards[0].services[1].on.Toggle()
	if want := workAccount().Turned(accountsapi.ServiceCalendar, false); !r.ctl.all[0].Equal(want) || len(r.ctl.asked) != 0 {
		t.Errorf("saved %+v, asked %q", r.ctl.all[0], r.ctl.asked)
	}
	r.ctl.saveErr = errors.New("accounts.yaml: permission denied")
	p.cards[0].services[1].on.Toggle()
	if p.cards[0].services[1].on.On() || p.outcome.Text() != worded("settings-accounts-save-failed") {
		t.Errorf("a refused change leaves the switch %v and says %q", p.cards[0].services[1].on.On(), p.outcome.Text())
	}
}

func TestEditingAnAccountKeepsEverythingTheFormDoesNotShow(t *testing.T) {
	r := newAccountsRig(t, &fakeOnlineAccounts{all: []accountsapi.Account{workAccount()}})
	p := newAccountsPanel(r.k)
	p.editDetails(workAccount())
	r.typeInto(t, "settings-accounts-name", "Office")
	r.typeInto(t, "settings-accounts-username", "ada")
	r.typeInto(t, "settings-accounts-server-smtp-port", "2525")
	r.confirm()
	want := workAccount()
	want.Name, want.Mail.IMAP.Username, want.CalDAV.Username, want.Mail.SMTP.Port = "Office", "ada", "ada", 2525
	if !r.ctl.all[0].Equal(want) || len(r.ctl.passwords) != 0 {
		t.Fatalf("saved\n%+v, want\n%+v", r.ctl.all[0], want)
	}
	for _, c := range []struct {
		field, typed string
		want         formProblem
	}{
		{"settings-accounts-name", " ", accountNoName},
		{"settings-accounts-address", "", accountNoAddress},
		{"settings-accounts-server-imap", "", accountNoServer},
		{"settings-accounts-server-imap-port", "70000", accountBadPort},
		{"settings-accounts-server-caldav", "ftp://dav.work.example", accountNoServer},
	} {
		p.editDetails(workAccount())
		r.typeInto(t, c.field, c.typed)
		r.confirm()
		r.shows(t, c.want.text())
	}
	if !r.ctl.all[0].Equal(want) {
		t.Errorf("a refused form was saved: %+v", r.ctl.all[0])
	}
}

func TestAPasswordIsForTheAccountOrForOneService(t *testing.T) {
	r := newAccountsRig(t, &fakeOnlineAccounts{all: []accountsapi.Account{workAccount()}})
	p := newAccountsPanel(r.k)
	p.askPassword(workAccount())
	r.confirm()
	r.shows(t, accountNoPassword.text())
	r.typeInto(t, "settings-accounts-password", "hunter2")
	r.confirm()
	p.askPassword(workAccount())
	treetest.All[*widget.DropdownOf[accountsapi.Service]](r.dialog(t).Content)[0].SetSelected(2)
	r.typeInto(t, "settings-accounts-password", "app")
	r.confirm()
	if want := []setPassword{{"work", "", "hunter2"}, {"work", accountsapi.ServiceCalendar, "app"}}; !slices.Equal(r.ctl.passwords, want) {
		t.Errorf("set %v, want %v", r.ctl.passwords, want)
	}
}

func TestRemovingAnAccountSaysWhatGoesAndWhatStays(t *testing.T) {
	r := newAccountsRig(t, &fakeOnlineAccounts{all: []accountsapi.Account{workAccount()}})
	p := newAccountsPanel(r.k)
	p.cards[0].askRemove()
	d := r.dialog(t)
	for _, part := range []string{servicesSaid(workAccount().Services), "imap.work.example"} {
		if !strings.Contains(i18n.Unisolated(d.Description), part) {
			t.Errorf("the question %q does not name %q", d.Description, part)
		}
	}
	r.pickers.respond(app.ResponseCancel)
	if len(r.ctl.removed) != 0 {
		t.Fatal("removed without a yes")
	}
	r.confirm()
	if !slices.Equal(r.ctl.removed, []accountsapi.ID{"work"}) || len(p.cards) != 0 {
		t.Errorf("removed %v, %d rows left", r.ctl.removed, len(p.cards))
	}
}

func TestSyncNowAsksForTheAccount(t *testing.T) {
	r := newAccountsRig(t, &fakeOnlineAccounts{all: []accountsapi.Account{workAccount()}})
	r.said(accountsapi.ServiceMail, "work", accountsapi.StateSyncing, "", 0)
	c := newAccountsPanel(r.k).cards[0]
	if c.refresh.Enabled() || c.synced.Text() != worded("settings-accounts-syncing") {
		t.Errorf("an account that syncs says %q and is to be synced again", c.synced.Text())
	}
	r.ctl.status = nil
	c.p.load()
	c.refresh.OnClick()
	if !slices.Equal(r.ctl.synced, []accountsapi.ID{"work"}) {
		t.Errorf("synced %v", r.ctl.synced)
	}
}

func TestAddingAnAccountByItsAddressAlone(t *testing.T) {
	const address = "ada@work.example"
	imap := accountsapi.Server{Host: "imap.work.example", Port: 993, Security: accountsapi.TLS, Username: address}
	smtp := accountsapi.Server{Host: "smtp.work.example", Port: 587, Security: accountsapi.StartTLS, Username: address}
	dav := accountsapi.DAV{URL: "https://dav.work.example/", Username: address}
	r := newAccountsRig(t, &fakeOnlineAccounts{found: accountsapi.Found{IMAP: imap, SMTP: smtp, CalDAV: dav, Missing: []accountsapi.Protocol{accountsapi.CardDAV}}})
	p := newAccountsPanel(r.k)
	p.beginAdding()
	r.choose(t, worded("settings-accounts-kind-mail"))
	r.confirm()
	r.shows(t, accountNoAddress.text())
	r.typeInto(t, "settings-accounts-address", address)
	r.typeInto(t, "settings-accounts-password", "hunter2")
	r.confirm()
	d := r.dialog(t)
	if d.Title != address {
		t.Fatalf("after the address comes %q", d.Title)
	}
	on := map[string]bool{}
	for _, s := range treetest.All[*widget.Switch](d.Content) {
		on[widget.Describe(s).Name] = s.On()
	}
	if !on["Mail"] || !on["Calendar"] || on["Contacts"] || !on["Todos"] {
		t.Errorf("switched on %v", on)
	}
	r.confirm()
	want := accountsapi.Account{
		ID: "ada-work-example", Name: address, Identity: accountsapi.Identity{Name: "Ada Lovelace", Address: address},
		Services: []accountsapi.Service{accountsapi.ServiceMail, accountsapi.ServiceCalendar, accountsapi.ServiceTodos},
		Mail:     accountsapi.MailSettings{IMAP: imap, SMTP: smtp}, CalDAV: dav,
	}
	if len(r.ctl.all) != 1 || !r.ctl.all[0].Equal(want) || !slices.Equal(r.ctl.passwords, []setPassword{{id: want.ID, password: "hunter2"}}) {
		t.Fatalf("saved %+v with %v", r.ctl.all, r.ctl.passwords)
	}
	if len(p.cards) != 1 || !p.cards[0].fold.isOpen() || len(r.opened) != 0 {
		t.Error("the new account does not show open")
	}

	p.beginAdding()
	r.choose(t, worded("settings-accounts-kind-mail"))
	r.typeInto(t, "settings-accounts-address", address)
	r.typeInto(t, "settings-accounts-password", "hunter2")
	r.confirm()
	r.shows(t, accountTaken.text())
}

func TestServersThatAreNotFoundAreAskedForWithWhatWasTried(t *testing.T) {
	tried := []accountsapi.Attempt{{Where: "https://autoconfig.work.example"}}
	r := newAccountsRig(t, &fakeOnlineAccounts{found: accountsapi.Found{Missing: accountsapi.Protocols(), Tried: tried}})
	p := newAccountsPanel(r.k)
	p.beginAdding()
	r.choose(t, worded("settings-accounts-kind-mail"))
	r.typeInto(t, "settings-accounts-address", "ada@work.example")
	r.typeInto(t, "settings-accounts-password", "hunter2")
	r.confirm()
	content := r.dialog(t).Content
	asked := func() []string {
		var out []string
		for _, row := range partsIn[*settingRow](content) {
			if row.Visible() && len(treetest.All[*widget.Entry](row)) > 0 {
				out = append(out, row.Title())
			} else if row.Visible() {
				out = append(out, "")
			}
		}
		return out
	}
	person := worded("settings-accounts-person")
	if got := asked(); !slices.Equal(got, []string{person, "", "", "", ""}) {
		t.Errorf("before a service is on it asks for %q", got)
	}
	r.confirm()
	r.shows(t, accountNoService.text())
	switches := treetest.All[*widget.Switch](content)
	switches[3].Toggle()
	if got, want := asked(), []string{person, "", "", "", "", worded("settings-accounts-server-caldav")}; !slices.Equal(got, want) {
		t.Errorf("for todos it asks for %q, want %q", got, want)
	}
	r.shows(t, tried[0].String())
	r.shows(t, locale.T().Get("settings-accounts-not-found", i18n.Str("services", serviceName(accountsapi.ServiceTodos))))
	switches[1].Toggle()
	if got, want := asked(), []string{person, "", "", worded("settings-accounts-server-caldav"), "", ""}; !slices.Equal(got, want) {
		t.Errorf("for calendars and todos it asks for %q, want %q", got, want)
	}
	switches[1].Toggle()
	switches[3].Toggle()
	switches[0].Toggle()
	r.confirm()
	r.shows(t, accountNoServer.text())
	r.typeInto(t, "settings-accounts-server-imap", "mail.work.example")
	r.typeInto(t, "settings-accounts-server-smtp", "mail.work.example:587")
	r.confirm()
	if len(r.ctl.all) != 1 || r.ctl.all[0].Mail.IMAP.Host != "mail.work.example" || r.ctl.all[0].Mail.SMTP.Security != accountsapi.StartTLS {
		t.Errorf("saved %+v", r.ctl.all)
	}
}

func TestAddingAGoogleAccountAsksForTheClientOnceAndSignsInInTheBrowser(t *testing.T) {
	r := newAccountsRig(t, &fakeOnlineAccounts{clients: []accountsapi.OAuthClient{{Provider: provider.Google}}})
	p := newAccountsPanel(r.k)
	add := func(address string) {
		p.beginAdding()
		r.choose(t, "Google")
		r.typeInto(t, "settings-accounts-address", address)
	}
	add("ada@gmail.com")
	r.confirm()
	r.shows(t, accountNoClient.text())
	r.typeInto(t, "settings-accounts-client-id", "id.apps.example")
	r.confirm()
	for _, s := range treetest.All[*widget.Switch](r.dialog(t).Content) {
		if widget.Describe(s).Name == serviceName(accountsapi.ServiceContacts) {
			s.Toggle()
		}
	}
	r.confirm()
	if want := googleAccount().Turned(accountsapi.ServiceContacts, false).Services; len(r.ctl.all) != 1 || r.ctl.all[0].Provider != provider.Google || !slices.Equal(r.ctl.all[0].Services, want) || len(r.ctl.passwords) != 0 {
		t.Fatalf("saved %+v", r.ctl.all)
	}
	if !slices.Equal(r.opened, []string{signInPage + "ada-gmail-com"}) {
		t.Errorf("opened %q", r.opened)
	}
	add("eve@gmail.com")
	if len(treetest.All[*widget.Entry](r.dialog(t).Content)) != 1 {
		t.Error("the client is asked for again")
	}
}

func TestAnAddressAtAProviderThatSignsInNeedsNoPassword(t *testing.T) {
	for _, password := range []string{"", "an app password"} {
		google, _ := provider.Known.Lookup(provider.Google)
		r := newAccountsRig(t, &fakeOnlineAccounts{found: accountsapi.Found{Provider: google.Name, IMAP: google.IMAP, SMTP: google.SMTP}})
		newAccountsPanel(r.k).beginAdding()
		r.choose(t, worded("settings-accounts-kind-mail"))
		r.typeInto(t, "settings-accounts-address", "ada@hosted.example")
		r.typeInto(t, "settings-accounts-password", password)
		r.confirm()
		r.confirm()
		signsIn := password == ""
		if len(r.ctl.all) != 1 || (r.ctl.all[0].Provider == google.Name) != signsIn || (len(r.opened) == 1) != signsIn {
			t.Errorf("with the password %q: saved %+v, opened %q", password, r.ctl.all, r.opened)
		}
	}
}

func TestAddingACalendarServer(t *testing.T) {
	r := newAccountsRig(t, &fakeOnlineAccounts{})
	newAccountsPanel(r.k).beginAdding()
	r.choose(t, "Nextcloud")
	r.typeInto(t, "settings-accounts-server-dav", "cloud.example.org")
	r.typeInto(t, "settings-accounts-username", "ada")
	r.typeInto(t, "settings-accounts-password", "hunter2")
	r.typeInto(t, "settings-accounts-address", "ada@example.org")
	r.confirm()
	r.confirm()
	dav := accountsapi.DAV{URL: "https://cloud.example.org/remote.php/dav/", Username: "ada"}
	if len(r.ctl.all) != 1 || r.ctl.all[0].CalDAV != dav || r.ctl.all[0].CardDAV != dav || r.ctl.all[0].Uses(accountsapi.ServiceMail) || r.ctl.all[0].Provider != "nextcloud" {
		t.Errorf("saved %+v", r.ctl.all)
	}
}

func TestBackGoesToTheStepBeforeWithWhatWasTyped(t *testing.T) {
	r := newAccountsRig(t, &fakeOnlineAccounts{})
	newAccountsPanel(r.k).beginAdding()
	r.choose(t, "Fastmail")
	r.typeInto(t, "settings-accounts-address", "ada@fastmail.com")
	r.typeInto(t, "settings-accounts-password", "hunter2")
	r.confirm()
	r.pickers.respond(responseBack)
	d := r.dialog(t)
	if d.Title != "Fastmail" || fieldNamed(t, d.Content, "settings-accounts-address").Text() != "ada@fastmail.com" || fieldNamed(t, d.Content, "settings-accounts-password").Text() != "hunter2" {
		t.Fatalf("back shows %q", d.Title)
	}
	r.pickers.respond(responseBack)
	r.choose(t, "Posteo")
	if r.dialog(t).Title != "Posteo" || len(r.ctl.all) != 0 {
		t.Errorf("a second choice shows %q", r.dialog(t).Title)
	}
}

func TestEverythingAboutAccountsIsFoundOnTheirPage(t *testing.T) {
	r := newAccountsRig(t, &fakeOnlineAccounts{all: []accountsapi.Account{workAccount()}})
	win := laidOutPageOf(r.k, "overview", windowWidth)
	for _, s := range append(onlineAccountsPage(nil).panel, panelSetting{path: settingspage.AccountsPath}) {
		win.show("overview")
		win.request(launch{setting: s.path})
		if win.pageID != onlineAccountsID {
			t.Errorf("%s opens on %q", s.path, win.pageID)
		}
	}
}

func paintDialog(t *testing.T, r *accountsRig, name string) {
	t.Helper()
	cfg := r.dialog(t)
	box := widget.NewBox(widget.Column, 0, 0)
	box.AddClass(css.Card)
	box.Append(app.DialogBody(r.k.face, cfg, func(string) {}), false)
	conf := r.k.store.svc.Config()
	apptheme.New(conf).Attach(box)
	width := int(cfg.Width)
	height := box.Measure(widget.Column, width).Nat
	box.Arrange(render.Rect{W: width, H: height})
	stride := render.Stride(width)
	data := make([]byte, stride*height)
	c := render.New(data, stride, width, height)
	c.Clear(render.Rect{W: width, H: height}, widget.Current().Bg)
	box.Paint(c)
	golden.Check(t, filepath.Join("testdata", "golden"), name, render.NRGBA(data, stride, width, height), golden.Tolerance{})
}

// homeAndWork are two accounts as they do at the time of k: all is well with
// one, and little with the other.
func homeAndWork(k *kit) *fakeOnlineAccounts {
	r := accountsRig{k: k, ctl: &fakeOnlineAccounts{all: []accountsapi.Account{googleAccount(), workAccount()}}}
	for i, s := range accountsapi.Services() {
		r.said(s, "home", accountsapi.StateConnected, "", time.Duration(i*5)*time.Minute+time.Second)
	}
	r.said(accountsapi.ServiceMail, "work", accountsapi.StateSignIn, "NO [AUTHENTICATIONFAILED] Invalid credentials", 26*time.Hour)
	r.said(accountsapi.ServiceCalendar, "work", accountsapi.StateOffline, "https://dav.work.example/: HTTP 503", 26*time.Hour)
	return r.ctl
}

var appearances = []config.Appearance{config.AppearanceDark, config.AppearanceLight}

func goldenRig(t *testing.T, look config.Appearance) *accountsRig {
	t.Helper()
	treetest.BundledIcons(t)
	k := testKit(t, "styling:\n  appearance: "+string(look)+"\n  palette_base_theme: gruvbox-dark\n")
	return (&accountsRig{k: k, pickers: &fakePickers{}}).on(homeAndWork(k))
}

func TestTheAccountsPageMatchesItsGolden(t *testing.T) {
	for _, look := range appearances {
		for _, width := range []int{windowWidth, narrowWindowWidth} {
			r := goldenRig(t, look)
			win := laidOutPageOf(r.k, onlineAccountsID, width)
			checkCardGolden(t, win, firstPart[*accountsPanel](t, win.page).rows, width, fmt.Sprintf("accounts-card-%s-%d", look, width))
		}
	}
}

func TestTheStepsOfAddingAnAccountMatchTheirGoldens(t *testing.T) {
	for _, look := range appearances {
		step := func(name string) string { return fmt.Sprintf("accounts-add-%s-%s", name, look) }
		r := goldenRig(t, look)
		r.ctl.found = accountsapi.Found{
			IMAP: accountsapi.Server{Host: "imap.example.org"}, SMTP: accountsapi.Server{Host: "smtp.example.org"},
			Tried: []accountsapi.Attempt{{Where: "https://example.org/.well-known/caldav"}},
		}
		r.ctl.looking = func() { paintDialog(t, r, step("looking")) }
		newAccountsPanel(r.k).beginAdding()
		paintDialog(t, r, step("provider"))
		r.choose(t, worded("settings-accounts-kind-mail"))
		r.typeInto(t, "settings-accounts-address", "ada@example.org")
		r.typeInto(t, "settings-accounts-password", "hunter2")
		paintDialog(t, r, step("address"))
		r.confirm()
		treetest.All[*widget.Switch](r.dialog(t).Content)[1].Toggle()
		paintDialog(t, r, step("found"))
	}
}

func TestAccountsLeadToThePagesOfWhatTheyHold(t *testing.T) {
	var pages []string
	for _, l := range partsIn[*pageLinkRow](laidOutPageOf(testKit(t, ""), onlineAccountsID, windowWidth).page) {
		pages = append(pages, l.page)
	}
	if want := []string{calendarPageID, contactsPageID}; !slices.Equal(pages, want) {
		t.Errorf("the page leads to %q, want %q", pages, want)
	}
}
