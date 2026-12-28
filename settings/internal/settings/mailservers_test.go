package settings

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/settings/internal/locale"
)

func listedTitles(s *mailServers) []string {
	var out []string
	for _, r := range partsIn[rowPart](s.rows) {
		if r.asRow() != s.state.root {
			out = append(out, r.asRow().Title())
		}
	}
	return out
}

func showsState(s *mailServers) bool {
	return slices.ContainsFunc(partsIn[rowPart](s.rows), func(r rowPart) bool { return r.asRow() == s.state.root })
}

func work() mailAccountInput {
	return mailAccountInput{
		name: "Work Mail", identityName: "Ada", address: "ada@work.example",
		imap:     mailServerInput{host: "imap.work.example", security: accountsapi.TLS},
		smtp:     mailServerInput{host: "smtp.work.example", port: "2525", security: accountsapi.StartTLS},
		password: []byte("hunter2"),
	}
}

func added(t *testing.T, all []accountsapi.Account, in mailAccountInput) accountsapi.Account {
	t.Helper()
	a, problem := in.added(all)
	if problem != "" {
		t.Fatal(problem)
	}
	return a
}

func TestAddingAMailAccountChecksItsFields(t *testing.T) {
	a := added(t, nil, work())
	if a.ID != "work-mail" || a.Name != "Work Mail" || a.Identity != (accountsapi.Identity{Name: "Ada", Address: "ada@work.example"}) || a.Mail.IMAP != (accountsapi.Server{Host: "imap.work.example", Security: accountsapi.TLS}) || a.Mail.SMTP.Port != 2525 || !a.Uses(accountsapi.ServiceMail) {
		t.Errorf("account %+v", a)
	}
	if _, problem := work().added([]accountsapi.Account{a}); problem != mailTaken {
		t.Errorf("a second account of one name: %q, want taken", problem)
	}
	for _, c := range []struct {
		want   formProblem
		change func(*mailAccountInput)
	}{
		{mailNoName, func(in *mailAccountInput) { in.name = " " }},
		{mailNoName, func(in *mailAccountInput) { in.name = "—" }},
		{mailNoPassword, func(in *mailAccountInput) { in.password = nil }},
		{mailNoServer, func(in *mailAccountInput) { in.imap.host = "" }},
		{mailBadPort, func(in *mailAccountInput) { in.smtp.port = "70000" }},
		{mailBadPort, func(in *mailAccountInput) { in.imap.port = "0" }},
	} {
		in := work()
		c.change(&in)
		if _, problem := in.added(nil); problem != c.want {
			t.Errorf("want %s, got %q", c.want, problem)
		}
	}
}

func TestEditingAMailAccountKeepsEverythingTheFormDoesNotShow(t *testing.T) {
	whole := accountsapi.Account{
		ID: "work-mail", Name: "Work Mail", Provider: "fastmail",
		Identity: accountsapi.Identity{Name: "Ada", Address: "ada@work.example", Signature: "The Countess"},
		Aliases:  []accountsapi.Identity{{Name: "Lists", Address: "lists@work.example", Signature: "A."}},
		Services: []accountsapi.Service{accountsapi.ServiceMail, accountsapi.ServiceCalendar},
		CalDAV:   accountsapi.DAV{URL: "https://dav.work.example/", Username: "ada"},
		CardDAV:  accountsapi.DAV{URL: "https://dav.work.example/", Username: "ada"},
		Mail: accountsapi.MailSettings{
			IMAP:  accountsapi.Server{Host: "imap.work.example", Port: 993, Security: accountsapi.TLS, Username: "ada@work.example"},
			SMTP:  accountsapi.Server{Host: "smtp.work.example", Port: 465, Security: accountsapi.TLS, Username: "relay"},
			Watch: []string{mailapi.Inbox, "Lists"}, Hide: []string{"Calendar"}, Archive: "Old", Trash: "Bin", Sent: "Sent Items", Drafts: "Concepts", InitialFetch: 7, Poll: 5 * time.Minute,
		},
	}
	ctl := &fakeKeeper{all: []accountsapi.Account{whole}}
	s := newMailServers(mailKit(t, ctl))
	f := s.newForm(&whole)
	f.name.SetText("Office")
	f.username.SetText("ada")
	closed := 0
	s.submit(f, func() { closed++ })
	want := whole
	want.Name, want.Mail.IMAP.Username = "Office", "ada"
	if closed != 1 || !ctl.all[0].Equal(want) {
		t.Fatalf("message %q, saved\n%+v, want\n%+v", f.messages.Text(), ctl.all[0], want)
	}
	if len(ctl.passwords[0]) != 0 {
		t.Error("an untouched password was sent")
	}
}

func TestAnAccountThatStopsSigningInNeedsAPassword(t *testing.T) {
	a := added(t, nil, gmail())
	in := work()
	in.password = nil
	if _, problem := in.on(a); problem != mailNoPassword {
		t.Errorf("without a password: %q", problem)
	}
	if got, problem := work().on(a); problem != "" || got.Provider != "" {
		t.Errorf("with one: %+v %q", got, problem)
	}
}

type fakeMailFolders struct {
	accounts []mailapi.Account
	folders  map[string][]mailapi.Folder
	err      error
}

func (s *fakeMailFolders) Accounts(context.Context) ([]mailapi.Account, error) {
	return s.accounts, s.err
}

func (s *fakeMailFolders) Folders(_ context.Context, id string) ([]mailapi.Folder, error) {
	return s.folders[id], s.err
}

func TestDroppingAMailAccountLeavesWhatElseItIsUsedFor(t *testing.T) {
	both := added(t, nil, work())
	both.Services = append(both.Services, accountsapi.ServiceCalendar)
	home := work()
	home.name = "Home"
	keeper := &fakeKeeper{all: []accountsapi.Account{both, added(t, nil, home)}}
	m := mailServices{accountKeeper: keeper}
	for _, a := range keeper.all {
		if err := m.drop(t.Context(), a); err != nil {
			t.Fatal(err)
		}
	}
	if len(keeper.all) != 1 || keeper.all[0].ID != both.ID || !slices.Equal(keeper.all[0].Services, []accountsapi.Service{accountsapi.ServiceCalendar}) || !slices.Equal(keeper.removed, []accountsapi.ID{"home"}) {
		t.Errorf("left %+v, removed %v", keeper.all, keeper.removed)
	}
}

func TestMailFoldersListEveryAccountsFoldersInboxFirst(t *testing.T) {
	service := &fakeMailFolders{}
	m := mailServices{mail: service}
	service.accounts = []mailapi.Account{{ID: "a"}, {ID: "b"}}
	service.folders = map[string][]mailapi.Folder{"a": {{Name: "Lists"}, {Name: mailapi.Inbox}}, "b": {{Name: "Archive"}, {Name: "Lists"}}}
	if got, err := m.folders(context.Background()); err != nil || !slices.Equal(got, []string{mailapi.Inbox, "Archive", "Lists"}) {
		t.Errorf("folders %v, %v", got, err)
	}
	service.err = errors.New("lys-mail is not running")
	if _, err := m.folders(context.Background()); !errors.Is(err, service.err) {
		t.Errorf("folders without lys-mail: %v", err)
	}
}

type fakeKeeper struct {
	all       []accountsapi.Account
	found     accountsapi.Found
	readErr   error
	findErr   error
	saveErr   error
	signInErr error
	passwords [][]byte
	asked     []string
	removed   []accountsapi.ID
}

func (c *fakeKeeper) Accounts(context.Context) ([]accountsapi.Account, error) {
	return c.all, c.readErr
}

func (c *fakeKeeper) Discover(_ context.Context, address string) (accountsapi.Found, error) {
	c.asked = append(c.asked, address)
	return c.found, c.findErr
}

func (c *fakeKeeper) Save(_ context.Context, a accountsapi.Account, password []byte) error {
	if c.saveErr != nil {
		return c.saveErr
	}
	c.passwords = append(c.passwords, slices.Clone(password))
	all := slices.Clone(c.all)
	if at := slices.IndexFunc(all, func(o accountsapi.Account) bool { return o.ID == a.ID }); at >= 0 {
		all[at] = a
	} else {
		all = append(all, a)
	}
	c.all = all
	return nil
}

func (c *fakeKeeper) Remove(_ context.Context, id accountsapi.ID) error {
	c.removed = append(c.removed, id)
	c.all = slices.DeleteFunc(slices.Clone(c.all), func(a accountsapi.Account) bool { return a.ID == id })
	return nil
}

func (c *fakeKeeper) SignIn(_ context.Context, id accountsapi.ID) (string, error) {
	return "https://accounts.example/authorize?account=" + string(id), c.signInErr
}

func (c *fakeKeeper) folders(context.Context) ([]string, error) {
	return []string{mailapi.Inbox, "Lists"}, nil
}

func (c *fakeKeeper) drop(ctx context.Context, a accountsapi.Account) error {
	return c.Remove(ctx, a.ID)
}

func mailKit(t *testing.T, ctl *fakeKeeper) *kit {
	t.Helper()
	k := testKit(t, "")
	k.mailAccounts = func() (mailControl, func(), error) { return ctl, func() {}, nil }
	return k
}

func TestTheMailServersRowListsLysMailsAccounts(t *testing.T) {
	elsewhere := added(t, nil, gmail())
	elsewhere.Services = []accountsapi.Service{accountsapi.ServiceCalendar}
	ctl := &fakeKeeper{all: []accountsapi.Account{added(t, nil, work()), elsewhere}}
	s := newMailServers(mailKit(t, ctl))
	if got := listedTitles(s); !slices.Equal(got, []string{"Work Mail"}) || showsState(s) || !s.add.Enabled() {
		t.Fatalf("rows %v, state %v, add enabled %v", got, showsState(s), s.add.Enabled())
	}

	empty := newMailServers(mailKit(t, &fakeKeeper{}))
	if len(listedTitles(empty)) != 0 || !showsState(empty) || !empty.add.Enabled() {
		t.Error("no accounts shows no empty state, or no way to add one")
	}

	broken := &fakeKeeper{readErr: errors.New("accounts.yaml: line 3: unknown key")}
	failed := newMailServers(mailKit(t, broken))
	if failed.add.Enabled() || !showsState(failed) {
		t.Error("an unreadable accounts file offers to add an account, which would overwrite it")
	}
	unopened := newMailServers(testKit(t, ""))
	if unopened.add.Enabled() {
		t.Error("without lys-mail's accounts the row offers to add one")
	}
}

func TestSubmittingTheMailFormSavesThroughLysMailOrSaysWhy(t *testing.T) {
	ctl := &fakeKeeper{}
	s := newMailServers(mailKit(t, ctl))
	f := s.newForm(nil)
	f.name.SetText("Work Mail")
	f.address.SetText("ada@work.example")
	f.imap.host.SetText("imap.work.example")
	f.smtp.host.SetText("smtp.work.example")
	f.smtp.security.SetSelected(1)
	closed := 0
	s.submit(f, func() { closed++ })
	if f.messages.Text() != mailNoPassword.text() || len(ctl.all) != 0 || closed != 0 {
		t.Fatalf("no password: message %q, saved %d, closed %d", f.messages.Text(), len(ctl.all), closed)
	}
	f.password.SetText("hunter2")
	ctl.saveErr = errors.New("write accounts.yaml: permission denied")
	s.submit(f, func() { closed++ })
	if !strings.Contains(f.messages.Text(), locale.T().Get("settings-mail-server-save-failed")) || closed != 0 {
		t.Fatalf("a failed save: message %q, closed %d", f.messages.Text(), closed)
	}
	ctl.saveErr = nil
	s.submit(f, func() { closed++ })
	if closed != 1 || len(ctl.all) != 1 || ctl.all[0].ID != "work-mail" || ctl.all[0].Mail.SMTP.Security != accountsapi.StartTLS || string(ctl.passwords[0]) != "hunter2" || len(ctl.asked) != 0 {
		t.Fatalf("saved %+v, asked %v, closed %d", ctl.all, ctl.asked, closed)
	}
	if f.password.Text() != "" || !slices.Equal(listedTitles(s), []string{"Work Mail"}) {
		t.Errorf("after the save: password kept %v, rows %v", f.password.Text() != "", listedTitles(s))
	}

	edit := s.newForm(&ctl.all[0])
	if edit.name.Text() != "Work Mail" || edit.smtp.security.Value() != accountsapi.StartTLS || edit.password.Text() != "" {
		t.Errorf("the edit form holds %q, %v", edit.name.Text(), edit.smtp.security.Value())
	}
	edit.name.SetText("Office")
	s.submit(edit, func() { closed++ })
	if len(ctl.all) != 1 || ctl.all[0].ID != "work-mail" || ctl.all[0].Name != "Office" {
		t.Errorf("edit saved %+v", ctl.all)
	}

	s.remove(ctl.all[0])
	if !slices.Equal(ctl.removed, []accountsapi.ID{"work-mail"}) || !showsState(s) {
		t.Errorf("removed %v, rows %v", ctl.removed, listedTitles(s))
	}
}

func TestMailAccountCards(t *testing.T) {
	k := testKit(t, "")
	path := "modules.mail.accounts"
	c := cardListFor(t, k, k.store, field(path, mailAccountList))
	c.local = append(c.local, c.spec.blank())
	c.commit()
	c.rebuild()
	layOutCards(c)
	if got, _ := k.store.value(path).([]any); len(got) != 0 {
		t.Fatalf("an account without an id was stored: %v", got)
	}
	mustPartAt[*liveText](c.cards[0].identity.widget()).root.Insert("work")
	got, _ := k.store.value(path).([]any)
	if len(got) != 1 {
		t.Fatalf("an account with an id stored %v", got)
	}
	m := got[0].(map[string]any)
	if folders, _ := m["folders"].([]any); m["id"] != "work" || len(folders) != 1 || folders[0] != mailapi.Inbox || m["provider"] != "generic" {
		t.Errorf("account %v, want the id with its inbox and the default provider", m)
	}
	if _, has := m["icon"]; has {
		t.Errorf("an empty icon was stored: %v", m)
	}
	provider := mustPartAt[*choiceControl](c.cards[0].controls[1].widget())
	pickChoice(provider.pick, slices.Index(shownValues(provider), "fastmail"))
	folders := mustPartAt[*nameChips](c.cards[0].controls[0].widget())
	folders.entry.SetText("Lists")
	folders.add()
	folders.entry.SetText("Lists")
	folders.add()
	if !folders.problem.Visible() {
		t.Error("a folder counted twice was taken")
	}
	_ = c.fieldSlot(0, "icon").set(symbolic.Mail)
	_ = c.fieldSlot(0, "icon").set("")
	got, _ = k.store.value(path).([]any)
	if _, has := got[0].(map[string]any)["icon"]; has {
		t.Errorf("a cleared icon was stored: %v", got[0])
	}
	cfg := k.store.svc.Config()
	if len(cfg.Mail.Accounts) != 1 || cfg.Mail.Accounts[0].Provider != config.MailProviderFastmail || cfg.Mail.Accounts[0].Icon != nil || !slices.Equal(cfg.Mail.Accounts[0].Folders, []string{mailapi.Inbox, "Lists"}) {
		t.Errorf("config accounts %+v", cfg.Mail.Accounts)
	}
}

func gmail() mailAccountInput {
	return mailAccountInput{name: "Gmail", address: "ada@gmail.example", provider: "google"}
}

func TestASignInAccountNeedsNoPasswordAndTakesItsProvidersServers(t *testing.T) {
	a := added(t, nil, gmail())
	google, _ := provider.Known.Lookup("google")
	if a.Provider != google.Name || a.Mail.IMAP != google.IMAP || a.Mail.SMTP != google.SMTP {
		t.Fatalf("the sign-in account %+v", a)
	}
}

func TestSigningInAMailAccountOpensTheProvidersPage(t *testing.T) {
	ctl := &fakeKeeper{all: []accountsapi.Account{added(t, nil, gmail())}}
	k := mailKit(t, ctl)
	var opened []string
	k.openURI = func(uri string) error { opened = append(opened, uri); return nil }
	s := newMailServers(k)
	s.signIn("gmail")
	if !slices.Equal(opened, []string{"https://accounts.example/authorize?account=gmail"}) || s.outcome.Text() != "" {
		t.Fatalf("opened %v, outcome %q", opened, s.outcome.Text())
	}

	ctl.signInErr = accountsapi.ErrNoClient
	s.signIn("gmail")
	if len(opened) != 1 || s.outcome.Text() != locale.T().Get("settings-mail-server-sign-in-failed") {
		t.Fatalf("a refused sign-in opened %v, outcome %q", opened, s.outcome.Text())
	}
	ctl.signInErr = nil
	k.openURI = func(string) error { return errors.New("no browser") }
	s.signIn("gmail")
	if s.outcome.Text() != locale.T().Get("settings-mail-server-sign-in-failed") {
		t.Fatalf("no browser: outcome %q", s.outcome.Text())
	}
}

func TestTheMailFormSignsInWithAProviderInsteadOfAPassword(t *testing.T) {
	ctl := &fakeKeeper{}
	s := newMailServers(mailKit(t, ctl))
	f := s.newForm(nil)
	f.name.SetText("Gmail")
	f.address.SetText("ada@gmail.example")
	f.password.SetText("typed before choosing")
	f.selectProvider("google")
	closed := 0
	s.submit(f, func() { closed++ })
	if closed != 1 || len(ctl.all) != 1 || len(ctl.passwords[0]) != 0 || ctl.all[0].Provider != "google" {
		t.Fatalf("message %q, saved %+v with password %q, closed %d", f.messages.Text(), ctl.all, ctl.passwords, closed)
	}
	if edit := s.newForm(&ctl.all[0]); edit.auth.Value() != "google" {
		t.Fatalf("the edit form signs in with %q", edit.auth.Value())
	}
}

func TestTheServersOfAnAddressAreFoundOrAskedFor(t *testing.T) {
	imap := accountsapi.Server{Host: "imap.work.example", Port: 993, Security: accountsapi.TLS}
	smtp := accountsapi.Server{Host: "smtp.work.example", Port: 587, Security: accountsapi.StartTLS}
	named := imap
	named.Username = "ada"
	google, _ := provider.Known.Lookup("google")
	notFound := func(label string) string {
		return locale.T().Get("settings-mail-server-not-found", i18n.Str("server", locale.T().Get(label)), i18n.Str("address", "ada@work.example"))
	}
	for name, c := range map[string]struct {
		found    accountsapi.Found
		err      error
		password string
		says     string
		provider string
		imap     accountsapi.Server
	}{
		"found":                       {found: accountsapi.Found{IMAP: imap, SMTP: smtp}, password: "pw", imap: imap},
		"of a known provider":         {found: accountsapi.Found{Provider: "fastmail", IMAP: imap, SMTP: smtp}, password: "pw", provider: "fastmail", imap: imap},
		"with a name of its own":      {found: accountsapi.Found{IMAP: named, SMTP: smtp}, password: "pw", imap: named},
		"signed in to":                {found: accountsapi.Found{Provider: google.Name, IMAP: google.IMAP, SMTP: google.SMTP}, provider: google.Name, imap: google.IMAP},
		"an app password":             {found: accountsapi.Found{Provider: google.Name, IMAP: google.IMAP, SMTP: google.SMTP}, password: "pw", imap: google.IMAP},
		"found, and no password":      {found: accountsapi.Found{IMAP: imap, SMTP: smtp}, says: mailNoPassword.text()},
		"nothing found":               {password: "pw", says: notFound("settings-mail-server-imap-host")},
		"only the incoming one":       {found: accountsapi.Found{IMAP: imap}, password: "pw", says: notFound("settings-mail-server-smtp-host")},
		"the service refuses to look": {err: accountsapi.ErrBadAddress, password: "pw", says: locale.T().Get("settings-mail-server-not-looked")},
	} {
		t.Run(name, func(t *testing.T) {
			ctl := &fakeKeeper{found: c.found, findErr: c.err}
			s := newMailServers(mailKit(t, ctl))
			f := s.newForm(nil)
			f.name.SetText("Work")
			f.address.SetText("ada@work.example")
			f.password.SetText(c.password)
			closed := 0
			s.submit(f, func() { closed++ })
			if !slices.Equal(ctl.asked, []string{"ada@work.example"}) || f.messages.Text() != c.says {
				t.Fatalf("asked %v, says %q, want %q", ctl.asked, f.messages.Text(), c.says)
			}
			if c.says != "" {
				if closed != 0 || len(ctl.all) != 0 || f.imap.host.Text() != c.found.IMAP.Host {
					t.Errorf("closed %d, saved %+v, the form holds %q", closed, ctl.all, f.imap.host.Text())
				}
				return
			}
			if closed != 1 || len(ctl.all) != 1 || ctl.all[0].Provider != c.provider || ctl.all[0].Mail.IMAP != c.imap || string(ctl.passwords[0]) != c.password {
				t.Errorf("closed %d, saved %+v with %q", closed, ctl.all, ctl.passwords)
			}
		})
	}
}
