package settings

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/oauth"
	"github.com/stubbedev/lys/mail/security"
	"github.com/stubbedev/lys/settings/internal/locale"
)

func listedTitles(s *mailServers) []string {
	var out []string
	for _, r := range treetest.All[rowWidget](s.rows) {
		if r.asRow() != s.state.settingRow {
			out = append(out, r.asRow().Title())
		}
	}
	return out
}

func showsState(s *mailServers) bool {
	return slices.ContainsFunc(treetest.All[rowWidget](s.rows), func(r rowWidget) bool { return r.asRow() == s.state.settingRow })
}

func work() mailAccountInput {
	return mailAccountInput{
		name: "Work Mail", identityName: "Ada", address: "ada@work.example",
		imap:     mailServerInput{host: "imap.work.example", security: security.TLS},
		smtp:     mailServerInput{host: "smtp.work.example", port: "2525", security: security.StartTLS},
		password: []byte("hunter2"),
	}
}

func TestAMailAccountIDIsItsNameInLowerCaseWords(t *testing.T) {
	for name, want := range map[string]account.ID{"Work Mail": "work-mail", "  Ünï 2 ": "n-2", "a--b": "a-b", strings.Repeat("x", 80): account.ID(strings.Repeat("x", 63))} {
		if got, problem := mailAccountID(name); got != want || problem != "" {
			t.Errorf("%q: id %q (%s), want %q", name, got, problem, want)
		}
	}
	for _, name := range []string{"", "  ", "—"} {
		if id, problem := mailAccountID(name); problem != mailNoName {
			t.Errorf("%q: id %q, want the no-name problem", name, id)
		}
	}
}

func TestAddingAMailAccountChecksItsFields(t *testing.T) {
	cfg, id, problem := addMailAccount(account.Config{}, work())
	if problem != "" || id != "work-mail" || len(cfg.Accounts) != 1 {
		t.Fatalf("add: %+v %q %s", cfg, id, problem)
	}
	a := cfg.Accounts[0]
	if a.Name != "Work Mail" || a.Identity != (account.Identity{Name: "Ada", Address: "ada@work.example"}) || a.IMAP != (account.Server{Host: "imap.work.example", Security: security.TLS}) || a.SMTP.Port != 2525 {
		t.Errorf("account %+v", a)
	}
	if _, _, problem := addMailAccount(cfg, work()); problem != mailTaken {
		t.Errorf("a second account of one name: %q, want taken", problem)
	}
	for want, change := range map[formProblem]func(*mailAccountInput){
		mailNoName:     func(in *mailAccountInput) { in.name = " " },
		mailNoPassword: func(in *mailAccountInput) { in.password = nil },
		mailNoServer:   func(in *mailAccountInput) { in.imap.host = "" },
		mailBadPort:    func(in *mailAccountInput) { in.smtp.port = "70000" },
	} {
		in := work()
		change(&in)
		if got, _, problem := addMailAccount(account.Config{}, in); problem != want || len(got.Accounts) != 0 {
			t.Errorf("want %s, got %q and %+v", want, problem, got)
		}
	}
	in := work()
	in.imap.port = "0"
	if _, _, problem := addMailAccount(account.Config{}, in); problem != mailBadPort {
		t.Errorf("port 0: %q", problem)
	}
}

func TestEditingAMailAccountKeepsItsIDAndWhatTheFormDoesNotShow(t *testing.T) {
	cfg, id, _ := addMailAccount(account.Config{}, work())
	cfg.Accounts[0].Watch, cfg.Accounts[0].Hide, cfg.Accounts[0].Archive, cfg.Accounts[0].Poll = []string{account.Inbox, "Lists"}, []string{"Calendar"}, "Old", 5*time.Minute
	in := work()
	in.name, in.password, in.username = "Office", nil, "ada"
	next, problem := editMailAccount(cfg, id, in)
	if problem != "" {
		t.Fatal(problem)
	}
	a := next.Accounts[0]
	if a.ID != id || a.Name != "Office" || a.IMAP.Username != "ada" || !slices.Equal(a.Watch, []string{account.Inbox, "Lists"}) || !slices.Equal(a.Hide, []string{"Calendar"}) || a.Archive != "Old" || a.Poll != 5*time.Minute {
		t.Errorf("edited %+v", a)
	}
	if cfg.Accounts[0].Name != "Work Mail" {
		t.Error("the edit changed the config it was given")
	}
	if _, problem := editMailAccount(cfg, "gone", in); problem == "" {
		t.Error("edited an account that is not there")
	}
}

type keyringCall struct {
	op    string
	attrs map[string]string
	value string
}

type fakeMailKeyring struct {
	calls []keyringCall
	err   error
}

func (k *fakeMailKeyring) Store(_ context.Context, _ string, attrs map[string]string, value []byte) error {
	k.calls = append(k.calls, keyringCall{"store", attrs, string(value)})
	return k.err
}

func (k *fakeMailKeyring) Delete(_ context.Context, attrs map[string]string) error {
	k.calls = append(k.calls, keyringCall{"delete", attrs, ""})
	return k.err
}

type fakeMailService struct {
	accounts []mailapi.Account
	folders  map[string][]mailapi.Folder
	err      error
	synced   []string
	signedIn []string
}

func (s *fakeMailService) Accounts(context.Context) ([]mailapi.Account, error) {
	return s.accounts, s.err
}

func (s *fakeMailService) Folders(_ context.Context, id string) ([]mailapi.Folder, error) {
	return s.folders[id], s.err
}

func (s *fakeMailService) Sync(_ context.Context, id string) error {
	s.synced = append(s.synced, id)
	return s.err
}

func (s *fakeMailService) SignIn(_ context.Context, id string) (string, error) {
	s.signedIn = append(s.signedIn, id)
	return "https://accounts.example/authorize?account=" + id, s.err
}

func newMailFiles(t *testing.T) (mailFiles, *fakeMailKeyring, *fakeMailService) {
	t.Helper()
	keyring, service := &fakeMailKeyring{}, &fakeMailService{}
	return mailFiles{path: filepath.Join(t.TempDir(), mailapi.Program, account.FileName), keyring: keyring, service: service}, keyring, service
}

func TestSavingAMailAccountStoresItsPasswordsAndWritesTheFileLysMailFollows(t *testing.T) {
	m, keyring, service := newMailFiles(t)
	cfg, id, _ := addMailAccount(account.Config{}, work())
	if err := m.save(context.Background(), cfg, id, []byte("hunter2")); err != nil {
		t.Fatal(err)
	}
	want := []keyringCall{{"store", account.Attributes(id, account.IMAP), "hunter2"}, {"store", account.Attributes(id, account.SMTP), "hunter2"}}
	if !slices.EqualFunc(keyring.calls, want, func(a, b keyringCall) bool { return a.op == b.op && a.value == b.value && maps.Equal(a.attrs, b.attrs) }) {
		t.Errorf("keyring %+v, want %+v", keyring.calls, want)
	}
	read, err := m.read()
	if err != nil || len(read.Accounts) != 1 || read.Accounts[0].ID != id || read.Accounts[0].SMTP.Port != 2525 {
		t.Fatalf("read back %+v, %v", read, err)
	}
	if len(service.synced) != 0 {
		t.Errorf("synced %v: a changed file is followed by lys-mail itself", service.synced)
	}

	keyring.calls = nil
	if err := m.save(context.Background(), read, id, []byte("new secret")); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(service.synced, []string{string(id)}) || len(keyring.calls) != 2 {
		t.Errorf("synced %v, keyring %v: a new password alone syncs the account", service.synced, keyring.calls)
	}
	keyring.calls = nil
	if err := m.save(context.Background(), read, id, nil); err != nil || len(keyring.calls) != 0 {
		t.Errorf("no password typed: %v, keyring %v, want the stored one kept", err, keyring.calls)
	}
}

func TestASaveThatCannotCompleteChangesNothingAfterTheFailure(t *testing.T) {
	m, keyring, service := newMailFiles(t)
	in := work()
	in.address = "not an address"
	cfg, id, _ := addMailAccount(account.Config{}, in)
	if err := m.save(context.Background(), cfg, id, []byte("pw")); err == nil || !strings.Contains(err.Error(), "identity address") {
		t.Fatalf("an invalid address saved: %v", err)
	}
	if len(keyring.calls) != 0 || len(service.synced) != 0 {
		t.Errorf("keyring %v, synced %v: an invalid account touched nothing", keyring.calls, service.synced)
	}
	if _, err := os.Stat(m.path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the file was written: %v", err)
	}

	keyring.err = errors.New("the collection is locked")
	cfg, id, _ = addMailAccount(account.Config{}, work())
	if err := m.save(context.Background(), cfg, id, []byte("pw")); !errors.Is(err, keyring.err) || !strings.Contains(err.Error(), "account work-mail") {
		t.Fatalf("a refused password: %v, want the keyring's error naming the account", err)
	}
	if _, err := os.Stat(m.path); !errors.Is(err, os.ErrNotExist) || len(service.synced) != 0 {
		t.Errorf("a refused password still wrote the file (%v) or synced (%v)", err, service.synced)
	}
}

func TestRemovingAMailAccountForgetsItsPasswords(t *testing.T) {
	m, keyring, service := newMailFiles(t)
	cfg, id, _ := addMailAccount(account.Config{}, work())
	home := work()
	home.name = "Home"
	cfg, _, _ = addMailAccount(cfg, home)
	if err := account.Save(m.path, cfg); err != nil {
		t.Fatal(err)
	}
	if err := m.remove(context.Background(), cfg, id); err != nil {
		t.Fatal(err)
	}
	read, _ := m.read()
	if len(read.Accounts) != 1 || read.Accounts[0].ID != "home" {
		t.Errorf("left %+v, want home alone", read.Accounts)
	}
	if len(keyring.calls) != 2 || keyring.calls[0].op != "delete" || keyring.calls[0].attrs["account"] != string(id) || len(service.synced) != 0 {
		t.Errorf("keyring %v synced %v", keyring.calls, service.synced)
	}
}

func TestMailFoldersListEveryAccountsFoldersInboxFirst(t *testing.T) {
	m, _, service := newMailFiles(t)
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

type fakeMailControl struct {
	cfg       account.Config
	readErr   error
	saveErr   error
	signInErr error
	saved     []account.Config
	passwords [][]byte
	ids       []account.ID
	removed   []account.ID
	signedIn  []account.ID
}

func (c *fakeMailControl) signIn(_ context.Context, id account.ID) (string, error) {
	if c.signInErr != nil {
		return "", c.signInErr
	}
	c.signedIn = append(c.signedIn, id)
	return "https://accounts.example/authorize?account=" + string(id), nil
}

func (c *fakeMailControl) read() (account.Config, error) { return c.cfg, c.readErr }

func (c *fakeMailControl) save(_ context.Context, cfg account.Config, id account.ID, password []byte) error {
	if c.saveErr != nil {
		return c.saveErr
	}
	c.saved, c.ids, c.cfg, c.passwords = append(c.saved, cfg), append(c.ids, id), cfg, append(c.passwords, slices.Clone(password))
	return nil
}

func (c *fakeMailControl) remove(_ context.Context, cfg account.Config, id account.ID) error {
	c.removed, c.cfg = append(c.removed, id), dropMailAccount(cfg, id)
	return nil
}

func (c *fakeMailControl) folders(context.Context) ([]string, error) {
	return []string{mailapi.Inbox, "Lists"}, nil
}

func mailKit(t *testing.T, ctl *fakeMailControl) *kit {
	t.Helper()
	k := testKit(t, "")
	k.mailAccounts = func() (mailControl, func(), error) { return ctl, func() {}, nil }
	return k
}

func TestTheMailServersRowListsLysMailsAccounts(t *testing.T) {
	cfg, _, _ := addMailAccount(account.Config{}, work())
	ctl := &fakeMailControl{cfg: cfg}
	s := newMailServers(mailKit(t, ctl))
	if got := listedTitles(s); !slices.Equal(got, []string{"Work Mail"}) || showsState(s) || !s.add.Enabled() {
		t.Fatalf("rows %v, state %v, add enabled %v", got, showsState(s), s.add.Enabled())
	}

	empty := newMailServers(mailKit(t, &fakeMailControl{}))
	if len(listedTitles(empty)) != 0 || !showsState(empty) || !empty.add.Enabled() {
		t.Error("no accounts shows no empty state, or no way to add one")
	}

	broken := &fakeMailControl{readErr: errors.New("accounts.yaml: line 3: unknown key")}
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
	ctl := &fakeMailControl{}
	s := newMailServers(mailKit(t, ctl))
	f := s.newForm(nil)
	f.name.SetText("Work Mail")
	f.address.SetText("ada@work.example")
	f.imap.host.SetText("imap.work.example")
	f.smtp.host.SetText("smtp.work.example")
	f.smtp.security.SetSelected(1)
	closed := 0
	s.submit(f, func() { closed++ })
	if f.messages.Text() != mailNoPassword.text() || len(ctl.saved) != 0 || closed != 0 {
		t.Fatalf("no password: message %q, saved %d, closed %d", f.messages.Text(), len(ctl.saved), closed)
	}
	f.password.SetText("hunter2")
	ctl.saveErr = errors.New("write accounts.yaml: permission denied")
	s.submit(f, func() { closed++ })
	if !strings.Contains(f.messages.Text(), locale.T().Get("settings-mail-server-save-failed")) || closed != 0 {
		t.Fatalf("a failed save: message %q, closed %d", f.messages.Text(), closed)
	}
	ctl.saveErr = nil
	s.submit(f, func() { closed++ })
	if closed != 1 || len(ctl.saved) != 1 || ctl.ids[0] != "work-mail" || ctl.saved[0].Accounts[0].SMTP.Security != security.StartTLS {
		t.Fatalf("saved %+v as %v, closed %d", ctl.saved, ctl.ids, closed)
	}
	if f.password.Text() != "" || !slices.Equal(listedTitles(s), []string{"Work Mail"}) {
		t.Errorf("after the save: password kept %v, rows %v", f.password.Text() != "", listedTitles(s))
	}

	edit := s.newForm(&ctl.cfg.Accounts[0])
	if edit.name.Text() != "Work Mail" || edit.smtp.security.Value() != security.StartTLS || edit.password.Text() != "" {
		t.Errorf("the edit form holds %q, %v", edit.name.Text(), edit.smtp.security.Value())
	}
	edit.name.SetText("Office")
	s.submit(edit, func() { closed++ })
	if len(ctl.saved) != 2 || ctl.ids[1] != "work-mail" || ctl.cfg.Accounts[0].Name != "Office" {
		t.Errorf("edit saved %+v as %v", ctl.saved, ctl.ids)
	}

	s.remove("work-mail")
	if !slices.Equal(ctl.removed, []account.ID{"work-mail"}) || !showsState(s) {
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
	c.cards[0].identity.(*liveText).Insert("work")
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
	provider := c.cards[0].controls[1].(*choiceControl)
	pickChoice(provider.pick, slices.Index(shownValues(provider), "fastmail"))
	folders := c.cards[0].controls[0].(*nameChips)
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

var googleClients = map[string]oauth.Client{"google": {ID: "123.apps.googleusercontent.com"}}

func gmail() mailAccountInput {
	return mailAccountInput{name: "Gmail", address: "ada@gmail.example", provider: "google"}
}

func TestASignInAccountNeedsNoPasswordAndTakesItsProvidersServers(t *testing.T) {
	cfg, id, problem := addMailAccount(account.Config{OAuthClients: googleClients}, gmail())
	if problem != "" {
		t.Fatalf("a sign-in account without a password or servers: %s", problem.text())
	}
	a := cfg.Accounts[0]
	if a.OAuth == nil || a.OAuth.Provider.Name != "google" || a.OAuth.Client != googleClients["google"] || a.IMAP.Host != "imap.gmail.com" || a.SMTP.Host != "smtp.gmail.com" || !maps.Equal(cfg.OAuthClients, googleClients) {
		t.Fatalf("the sign-in account %+v %+v", a, a.OAuth)
	}
	if _, _, problem := addMailAccount(account.Config{}, mailAccountInput{name: "Plain", address: "a@b.example"}); problem != mailNoPassword {
		t.Fatalf("a password account without a password: %q", problem)
	}

	m, keyring, _ := newMailFiles(t)
	if err := m.save(context.Background(), cfg, id, nil); err != nil {
		t.Fatal(err)
	}
	read, err := m.read()
	if err != nil || len(read.Accounts) != 1 || read.Accounts[0].OAuth == nil || !maps.Equal(read.OAuthClients, googleClients) || len(keyring.calls) != 0 {
		t.Fatalf("read back %+v (%v), keyring %v", read, err, keyring.calls)
	}

	noClient, otherID, _ := addMailAccount(account.Config{}, gmail())
	other, _, _ := newMailFiles(t)
	if err := other.save(context.Background(), noClient, otherID, nil); !errors.Is(err, account.ErrNoClient) {
		t.Fatalf("a sign-in account without its client: %v", err)
	}
	if _, err := os.Stat(other.path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a sign-in account without its client was written: %v", err)
	}
}

func TestRemovingASignInAccountForgetsItsToken(t *testing.T) {
	m, keyring, _ := newMailFiles(t)
	cfg, id, _ := addMailAccount(account.Config{OAuthClients: googleClients}, gmail())
	if err := account.Save(m.path, cfg); err != nil {
		t.Fatal(err)
	}
	if err := m.remove(context.Background(), cfg, id); err != nil {
		t.Fatal(err)
	}
	p, _ := oauth.Lookup("google")
	if len(keyring.calls) != 3 || !maps.Equal(keyring.calls[2].attrs, oauth.Attributes(string(id), p)) {
		t.Fatalf("keyring %v, want both passwords and the sign-in forgotten", keyring.calls)
	}
	if read, _ := m.read(); len(read.Accounts) != 0 || !maps.Equal(read.OAuthClients, googleClients) {
		t.Fatalf("after removing the account %+v, want no accounts and the clients kept", read)
	}
}

func TestSigningInAMailAccountAsksLysMailAndOpensTheProvidersPage(t *testing.T) {
	m, _, service := newMailFiles(t)
	if link, err := m.signIn(context.Background(), "gmail"); err != nil || link != "https://accounts.example/authorize?account=gmail" || !slices.Equal(service.signedIn, []string{"gmail"}) {
		t.Fatalf("sign in: %q %v, asked %v", link, err, service.signedIn)
	}

	cfg, id, _ := addMailAccount(account.Config{OAuthClients: googleClients}, gmail())
	ctl := &fakeMailControl{cfg: cfg}
	k := mailKit(t, ctl)
	var opened []string
	k.openURI = func(uri string) error { opened = append(opened, uri); return nil }
	s := newMailServers(k)
	s.signIn(id)
	if !slices.Equal(opened, []string{"https://accounts.example/authorize?account=gmail"}) || s.outcome.Text() != "" {
		t.Fatalf("opened %v, outcome %q", opened, s.outcome.Text())
	}

	ctl.signInErr = errors.New("dev.stubbe.lys.Mail1: no account gmail")
	s.signIn(id)
	if len(opened) != 1 || s.outcome.Text() != locale.T().Get("settings-mail-server-sign-in-failed") {
		t.Fatalf("a refused sign-in opened %v, outcome %q", opened, s.outcome.Text())
	}
	ctl.signInErr = nil
	k.openURI = func(string) error { return errors.New("no browser") }
	s.signIn(id)
	if s.outcome.Text() != locale.T().Get("settings-mail-server-sign-in-failed") {
		t.Fatalf("no browser: outcome %q", s.outcome.Text())
	}
}

func TestTheMailFormSignsInWithAProviderInsteadOfAPassword(t *testing.T) {
	ctl := &fakeMailControl{cfg: account.Config{OAuthClients: googleClients}}
	s := newMailServers(mailKit(t, ctl))
	f := s.newForm(nil)
	f.name.SetText("Gmail")
	f.address.SetText("ada@gmail.example")
	f.password.SetText("typed before choosing")
	f.auth.SetSelected(1 + slices.IndexFunc(oauth.All(), func(p oauth.Provider) bool { return p.Name == "google" }))
	closed := 0
	s.submit(f, func() { closed++ })
	if closed != 1 || len(ctl.saved) != 1 || len(ctl.passwords[0]) != 0 {
		t.Fatalf("message %q, saved %+v with password %q, closed %d", f.messages.Text(), ctl.saved, ctl.passwords, closed)
	}
	a := ctl.saved[0].Accounts[0]
	if a.OAuth == nil || a.OAuth.Provider.Name != "google" || a.IMAP.Host != "imap.gmail.com" {
		t.Fatalf("saved %+v", a)
	}
	edit := s.newForm(&ctl.cfg.Accounts[0])
	if edit.auth.Value() != "google" {
		t.Fatalf("the edit form signs in with %q", edit.auth.Value())
	}
}

func TestABlankHostTakesTheProvidersServerOrNone(t *testing.T) {
	google, ok := oauth.Lookup("google")
	if !ok {
		t.Fatal("no google provider")
	}
	s, problem := mailServerInput{}.server("ada", &account.OAuth{Provider: google}, account.IMAP)
	if problem != "" || s != (account.Server{Host: "imap.gmail.com", Port: 993, Security: security.TLS, Username: "ada"}) {
		t.Errorf("google's IMAP server: %+v %q", s, problem)
	}
	if s, problem := (mailServerInput{}).server("ada", &account.OAuth{Provider: oauth.Provider{Name: "nobody"}}, account.IMAP); problem != mailNoServer {
		t.Errorf("a provider with no server: %+v %q, want %q", s, problem, mailNoServer)
	}
}
