package mail

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mail/mailapi"
)

type fakeBackend struct {
	mu          sync.Mutex
	accounts    []mailapi.Account
	folders     map[string][]mailapi.Folder
	accountsErr error
	foldersErr  map[string]error
	newest      map[string][]mailapi.Summary
	newestErr   error
	peeked      []string
	marked      [][]int64
	archived    [][]int64
	opened      []string
	actErr      error
	openErr     error
	watchErr    error
	seeded      int
	events      chan<- Event
	stopped     bool
	envelopes   map[int64]mailapi.Envelope
}

func (f *fakeBackend) Envelope(_ context.Context, id int64) (mailapi.Envelope, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	e, ok := f.envelopes[id]
	if !ok {
		return mailapi.Envelope{}, fmt.Errorf("envelope %d: %w", id, ErrMessageGone)
	}
	return e, nil
}

func (f *fakeBackend) Accounts(context.Context) ([]mailapi.Account, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seeded++
	if f.accountsErr != nil {
		return nil, f.accountsErr
	}
	return slices.Clone(f.accounts), nil
}

func (f *fakeBackend) Folders(_ context.Context, account string) ([]mailapi.Folder, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.foldersErr[account]; err != nil {
		return nil, err
	}
	return slices.Clone(f.folders[account]), nil
}

func (f *fakeBackend) NewestUnread(_ context.Context, account, folder string, limit uint32) ([]mailapi.Summary, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.peeked = append(f.peeked, account+"/"+folder)
	if f.newestErr != nil {
		return nil, f.newestErr
	}
	list := f.newest[account+"/"+folder]
	return slices.Clone(list[:min(len(list), int(limit))]), nil
}

func (f *fakeBackend) MarkRead(_ context.Context, ids []int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.marked = append(f.marked, slices.Clone(ids))
	return f.actErr
}

func (f *fakeBackend) Archive(_ context.Context, ids []int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.archived = append(f.archived, slices.Clone(ids))
	return f.actErr
}

func (f *fakeBackend) Open(_ context.Context, id int64, token string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = append(f.opened, fmt.Sprintf("%d %s", id, token))
	return f.openErr
}

func (f *fakeBackend) peeks() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.peeked)
}

func (f *fakeBackend) Watch(_ context.Context, events chan<- Event) (func() error, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.watchErr != nil {
		return nil, f.watchErr
	}
	f.events = events
	return func() error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.stopped = true
		return nil
	}, nil
}

func (f *fakeBackend) set(change func(*fakeBackend)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}

func (f *fakeBackend) seeds() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.seeded
}

func (f *fakeBackend) send(ev Event) {
	f.mu.Lock()
	events := f.events
	f.mu.Unlock()
	events <- ev
}

type sent struct {
	Note
	offered bool
}

// press is a button pressed on a notification: its key and the token
// minted from it.
type press struct{ key, token string }

// fakeNotifier presses the button presses names for the notification
// with that summary, through the service answerTo gave it.
type fakeNotifier struct {
	mu      sync.Mutex
	sent    []sent
	presses map[string]press
	pressed func(ref, key, token string)
}

func (f *fakeNotifier) answerTo(svc *Service) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pressed = svc.Pressed
}

func (f *fakeNotifier) Tell(_ context.Context, n Note) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, sent{Note: n})
	return nil
}

func (f *fakeNotifier) Offer(_ context.Context, n Note) error {
	f.mu.Lock()
	f.sent = append(f.sent, sent{Note: n, offered: true})
	p, ok := f.presses[n.Summary]
	pressed := f.pressed
	f.mu.Unlock()
	if ok {
		pressed(n.Ref, p.key, p.token)
	}
	return nil
}

func (f *fakeNotifier) all() []sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.SortedFunc(slices.Values(f.sent), func(a, b sent) int { return strings.Compare(a.Summary, b.Summary) })
}

func twoAccounts() *fakeBackend {
	return &fakeBackend{
		accounts: []mailapi.Account{
			{ID: "work", Name: "Work", Address: "ada@work.example", State: mailapi.StateOnline},
			{ID: "home", Name: "Home", Address: "ada@home.example", State: mailapi.StateOnline},
		},
		folders: map[string][]mailapi.Folder{
			"work": {{Name: mailapi.Inbox, Role: "inbox", Unread: 2}, {Name: "Lists", Unread: 7}},
			"home": {{Name: mailapi.Inbox, Role: "inbox", Unread: 1}, {Name: "Archive", Role: "archive", Unread: 40}},
		},
	}
}

func startService(t *testing.T, cfg config.MailConfig, b *fakeBackend, notifier Notifier) (*Service, <-chan struct{}) {
	t.Helper()
	svc := New(cfg, b, notifier, nil)
	if f, ok := notifier.(*fakeNotifier); ok {
		f.answerTo(svc)
	}
	return svc, run(t, svc)
}

// run runs svc until the test ends, its seed published, and is its
// ticks.
func run(t *testing.T, svc *Service) <-chan struct{} {
	t.Helper()
	t.Setenv(xdg.DataHomeEnv, t.TempDir())
	ticks, stop := svc.Subscribe()
	t.Cleanup(stop)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		svc.Run(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	waittest.For(t, ticks, "the seed publish")
	return ticks
}

func notifyConfig() config.MailConfig {
	cfg := config.DefaultsMail()
	cfg.Notify = true
	return cfg
}

func counted(svc *Service) map[string]uint32 {
	out := map[string]uint32{}
	for _, a := range svc.State().Accounts {
		out[a.ID] = a.Count
	}
	return out
}

func TestWithoutAccountsEveryAccountsInboxIsCountedUnderTheModuleIcon(t *testing.T) {
	notifier := &fakeNotifier{}
	svc, _ := startService(t, notifyConfig(), twoAccounts(), notifier)
	icon := config.DefaultsMail().IconName
	want := State{Accounts: []AccountUnread{{ID: "work", Name: "Work", Icon: icon, Count: 2}, {ID: "home", Name: "Home", Icon: icon, Count: 1}}, Total: 3}
	if got := svc.State(); !reflect.DeepEqual(got, want) {
		t.Errorf("state = %+v, want %+v", got, want)
	}
	if n := notifier.all(); len(n) != 0 {
		t.Errorf("seeding notified %v; unread mail at startup is not new", n)
	}
}

func TestConfiguredAccountsCountTheirFoldersInConfigOrder(t *testing.T) {
	cfg := config.DefaultsMail()
	cfg.Accounts = []config.MailAccount{
		{ID: "home", Folders: []string{mailapi.Inbox, "Archive"}, Provider: config.MailProviderGmail},
		{ID: "work", Folders: []string{"Lists"}, Icon: new("briefcase")},
	}
	svc, _ := startService(t, cfg, twoAccounts(), nil)
	want := State{Accounts: []AccountUnread{{ID: "home", Name: "Home", Icon: symbolic.LogoGmail, Count: 41}, {ID: "work", Name: "Work", Icon: "briefcase", Count: 7}}, Total: 48}
	if got := svc.State(); !reflect.DeepEqual(got, want) {
		t.Errorf("state = %+v, want %+v", got, want)
	}
}

func TestAnAccountLysMailDoesNotServeIsAnErrorAndTheOthersStillCount(t *testing.T) {
	cfg := config.DefaultsMail()
	cfg.Accounts = []config.MailAccount{{ID: "gone", Folders: []string{mailapi.Inbox}}, {ID: "home", Folders: []string{mailapi.Inbox}}}
	b := twoAccounts()
	broken := errors.New("no such folder list")
	b.foldersErr = map[string]error{"work": broken}
	svc, _ := startService(t, cfg, b, nil)
	st := svc.State()
	gone, home := st.Accounts[0], st.Accounts[1]
	if !errors.Is(gone.Err, errNoAccount) || !strings.Contains(gone.Err.Error(), "gone") || gone.Count != 0 {
		t.Errorf("gone = %+v, want errNoAccount naming it", gone)
	}
	if home.Err != nil || home.Count != 1 || st.Total != 1 || !errors.Is(st.Err, errNoAccount) {
		t.Errorf("state = %+v, want home counted and the missing account's error", st)
	}

	all, _ := startService(t, config.DefaultsMail(), b, nil)
	work := all.State().Accounts[0]
	if !errors.Is(work.Err, broken) || !errors.Is(all.State().Err, broken) || all.State().Total != 1 {
		t.Errorf("state = %+v, want the folders' error on work alone", all.State())
	}
}

func TestAnUnreachableServiceIsAnErrorNotAnEmptyInbox(t *testing.T) {
	unknown := errors.New(dbusx.NameServiceUnknown)
	svc, _ := startService(t, config.DefaultsMail(), &fakeBackend{accountsErr: unknown}, nil)
	if st := svc.State(); !errors.Is(st.Err, unknown) || st.Total != 0 || len(st.Accounts) != 0 {
		t.Errorf("state = %+v, want the call's error", st)
	}
	empty, _ := startService(t, config.DefaultsMail(), &fakeBackend{}, nil)
	if st := empty.State(); st.Err != nil || st.Total != 0 || len(st.Accounts) != 0 {
		t.Errorf("no accounts = %+v, want nothing and no error", st)
	}
}

func TestAWatchThatCannotStartIsTheStatesError(t *testing.T) {
	refused := errors.New("match rule refused")
	b := twoAccounts()
	b.watchErr = refused
	svc, _ := startService(t, config.DefaultsMail(), b, nil)
	if st := svc.State(); !errors.Is(st.Err, refused) || len(st.Accounts) != 0 {
		t.Errorf("state = %+v, want the watch's error", st)
	}
	if n := b.seeds(); n != 0 {
		t.Errorf("seeded %d times without a watch to keep the counts current", n)
	}
}

func TestCountsChangedUpdatesOnlyCountedFolders(t *testing.T) {
	b := twoAccounts()
	svc, ticks := startService(t, config.DefaultsMail(), b, nil)
	b.send(CountsChanged{Account: "work", Folder: "Lists", Unread: 99})
	b.send(CountsChanged{Account: "nobody", Folder: mailapi.Inbox, Unread: 99})
	b.send(CountsChanged{Account: "work", Folder: mailapi.Inbox, Unread: 5})
	waittest.Until(t, func() bool { return counted(svc)["work"] == 5 }, "the inbox count")
	if got := counted(svc); got["work"] != 5 || got["home"] != 1 || svc.State().Total != 6 {
		t.Errorf("counts = %v, want work's inbox alone changed", got)
	}
	if len(svc.State().Accounts) != 2 {
		t.Errorf("an unknown account's count added it: %+v", svc.State())
	}
	select {
	case <-ticks:
	default:
		t.Error("a count change published no tick")
	}
}

func TestAFailedAccountIsMarkedUntilItRecovers(t *testing.T) {
	b := twoAccounts()
	b.accounts[1].State, b.accounts[1].Error = mailapi.StateFailed, "log in: refused"
	svc, _ := startService(t, config.DefaultsMail(), b, nil)
	home := svc.State().Accounts[1]
	if home.Err == nil || !strings.Contains(home.Err.Error(), "account home: log in: refused") {
		t.Fatalf("home = %+v, want its sync error", home)
	}
	b.send(AccountChanged{Account: "home", State: mailapi.StateOffline, Error: "connect: refused"})
	waittest.Until(t, func() bool { return svc.State().Err == nil }, "the recovered account")
	if st := svc.State(); st.Total != 3 {
		t.Errorf("state = %+v: an account retrying offline still counts", st)
	}
	b.send(AccountChanged{Account: "work", State: mailapi.StateFailed, Error: "certificate expired"})
	waittest.Until(t, func() bool { return svc.State().Err != nil }, "the failed account")
	if st := svc.State(); st.Total != 1 || !strings.Contains(st.Err.Error(), "account work: certificate expired") {
		t.Errorf("state = %+v, want work failed and home counted", st)
	}
}

func TestANewAccountIsReadWhenEveryAccountIsCounted(t *testing.T) {
	b := twoAccounts()
	svc, _ := startService(t, config.DefaultsMail(), b, nil)
	b.set(func(f *fakeBackend) {
		f.accounts = append(f.accounts, mailapi.Account{ID: "club", Name: "Club", State: mailapi.StateSyncing})
		f.folders["club"] = []mailapi.Folder{{Name: mailapi.Inbox, Unread: 4}}
	})
	b.send(AccountChanged{Account: "club", State: mailapi.StateSyncing})
	waittest.Until(t, func() bool { return counted(svc)["club"] == 4 }, "the new account")

	cfg := config.DefaultsMail()
	cfg.Accounts = []config.MailAccount{{ID: "work", Folders: []string{mailapi.Inbox}}}
	pinned := twoAccounts()
	only, _ := startService(t, cfg, pinned, nil)
	pinned.send(AccountChanged{Account: "home", State: mailapi.StateOnline})
	pinned.send(CountsChanged{Account: "work", Folder: mailapi.Inbox, Unread: 9})
	waittest.Until(t, func() bool { return counted(only)["work"] == 9 }, "the marker count")
	if n := pinned.seeds(); n != 1 || len(only.State().Accounts) != 1 {
		t.Errorf("an account outside the configured ones was read: seeded %d, state %+v", n, only.State())
	}
}

func TestLysMailLeavingIsAnErrorAndItsReturnIsReadAgain(t *testing.T) {
	b := twoAccounts()
	svc, _ := startService(t, config.DefaultsMail(), b, nil)
	b.send(Stopped{})
	waittest.Until(t, func() bool { return errors.Is(svc.State().Err, errStopped) }, "the stopped state")
	if st := svc.State(); len(st.Accounts) != 0 || st.Total != 0 {
		t.Errorf("state = %+v, want no stale counts", st)
	}
	b.set(func(f *fakeBackend) { f.folders["work"][0].Unread = 6 })
	b.send(Started{})
	waittest.Until(t, func() bool { return svc.State().Err == nil && counted(svc)["work"] == 6 }, "the counts read again")
}

func message(id int64, date int64, from, subject string) mailapi.Summary {
	return mailapi.Summary{ID: id, Thread: id * 10, Date: date, FromName: from, Subject: subject}
}

func TestNewMailInACountedFolderNotifiesEachMessage(t *testing.T) {
	b := twoAccounts()
	notifier := &fakeNotifier{}
	cfg := notifyConfig()
	cfg.NotifySummary = "{{ new }} from {{ sender }}"
	cfg.NotifyBody = "{{ subject }} ({{ count }})"
	cfg.Accounts = []config.MailAccount{{ID: "work", Folders: []string{mailapi.Inbox}, Provider: config.MailProviderGmail}}
	svc, _ := startService(t, cfg, b, notifier)

	b.send(Arrived{Account: "work", Folder: "Lists", Messages: []mailapi.Summary{message(1, 1, "Eve", "uncounted")}})
	b.send(Arrived{Account: "home", Folder: mailapi.Inbox, Messages: []mailapi.Summary{message(2, 1, "Eve", "untracked")}})
	b.send(CountsChanged{Account: "work", Folder: mailapi.Inbox, Unread: 4})
	b.send(Arrived{Account: "work", Folder: mailapi.Inbox, Messages: []mailapi.Summary{
		message(3, 100, "Alice", "Lunch"),
		{ID: 4, Thread: 40, Date: 200, FromAddr: "bob@example.org", Subject: "Build"},
	}})
	waittest.Until(t, func() bool { return len(notifier.all()) == 2 }, "two notifications")
	want := []sent{
		{Note{Summary: "2 from Alice", Body: "Lunch (4)", Icon: symbolic.LogoGmail, Ref: "lys-mail:message:3"}, true},
		{Note{Summary: "2 from bob@example.org", Body: "Build (4)", Icon: symbolic.LogoGmail, Ref: "lys-mail:message:4"}, true},
	}
	if got := notifier.all(); !reflect.DeepEqual(got, want) {
		t.Errorf("notifications = %+v, want %+v", got, want)
	}
	if svc.State().Total != 4 {
		t.Errorf("total = %d", svc.State().Total)
	}
}

// fakeContacts names the addresses it holds, case ignored, and fails
// with err.
type fakeContacts struct {
	names map[string]string
	err   error
}

func (c fakeContacts) ByAddress(_ context.Context, addresses []string) ([]contactsapi.Known, error) {
	var out []contactsapi.Known
	for _, a := range addresses {
		if name, ok := c.names[strings.ToLower(a)]; ok {
			out = append(out, contactsapi.Known{Address: a, Summary: contactsapi.Summary{Name: name}})
		}
	}
	return out, c.err
}

// A sender the contacts hold is named as they call them; one they do
// not, or contacts that cannot be read, keep the name the message gives.
func TestNewMailNamesTheSenderAsTheContactsCallThem(t *testing.T) {
	for _, c := range []struct {
		name     string
		contacts fakeContacts
		want     []string
	}{
		{"held", fakeContacts{names: map[string]string{"bob@example.org": "Robert Builder"}}, []string{"Alice", "Robert Builder"}},
		{"not held", fakeContacts{names: map[string]string{}}, []string{"Alice", "Bob@Example.org"}},
		{"unreadable", fakeContacts{err: errors.New("address book down")}, []string{"Alice", "Bob@Example.org"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := twoAccounts()
			notifier := &fakeNotifier{}
			cfg := notifyConfig()
			cfg.NotifySummary = "{{ sender }}"
			svc := New(cfg, b, notifier, c.contacts)
			notifier.answerTo(svc)
			run(t, svc)
			b.send(Arrived{Account: "work", Folder: mailapi.Inbox, Messages: []mailapi.Summary{
				{ID: 3, Date: 200, FromName: "Alice", FromAddr: "alice@example.org", Subject: "Lunch"},
				{ID: 4, Date: 100, FromAddr: "Bob@Example.org", Subject: "Build"},
			}})
			waittest.Until(t, func() bool { return len(notifier.all()) == 2 }, "two notifications")
			got := make([]string, 0, 2)
			for _, n := range notifier.all() {
				got = append(got, n.Summary)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("senders %q, want %q", got, c.want)
			}
		})
	}
}

func TestNotifyOffStaysQuiet(t *testing.T) {
	b := twoAccounts()
	notifier := &fakeNotifier{}
	svc, _ := startService(t, config.DefaultsMail(), b, notifier)
	b.send(Arrived{Account: "work", Folder: mailapi.Inbox, Messages: []mailapi.Summary{message(1, 1, "Eve", "hi")}})
	b.send(CountsChanged{Account: "work", Folder: mailapi.Inbox, Unread: 3})
	waittest.Until(t, func() bool { return counted(svc)["work"] == 3 }, "the marker count")
	if got := notifier.all(); len(got) != 0 {
		t.Errorf("notify=false still notified: %+v", got)
	}
}

func TestABurstPastNotifyMaxEndsInOneCountOnlyNotification(t *testing.T) {
	b := twoAccounts()
	notifier := &fakeNotifier{}
	_, _ = startService(t, notifyConfig(), b, notifier)
	var many []mailapi.Summary
	for i := range int64(9) {
		many = append(many, message(i+1, i, "s", "x"))
	}
	b.send(Arrived{Account: "work", Folder: mailapi.Inbox, Messages: many})
	waittest.Until(t, func() bool { return len(notifier.all()) == notifyMax }, "the capped burst")
	var told []sent
	for _, n := range notifier.all() {
		if !n.offered {
			told = append(told, n)
		} else if n.Summary != "s" {
			t.Errorf("a message's notification = %+v, want its sender", n)
		}
	}
	if len(told) != 1 {
		t.Fatalf("told %+v, want the one count-only notification without actions", told)
	}
	if rest := told[0]; rest.Summary != "Work" || rest.Body != shelllocale.T("mail-notification-arrived", i18n.Int("new", 9-(notifyMax-1)), i18n.Int("count", 2)) {
		t.Errorf("count-only = %+v, want the account and how many more arrived", rest)
	}
}

func TestBatchOrdersNewestFirst(t *testing.T) {
	svc := New(notifyConfig(), &fakeBackend{}, nil, nil)
	got := svc.batch(tracked{name: "Work", icon: "i"}, []mailapi.Summary{message(1, 5, "old", "a"), message(2, 9, "new", "b"), message(3, 7, "mid", "c")}, 3)
	var order []string
	for _, m := range got {
		order = append(order, m.sender)
	}
	if !slices.Equal(order, []string{"new", "mid", "old"}) {
		t.Errorf("order = %v", order)
	}
}

func TestNotifyIconArgPrefersTheRegistrySVG(t *testing.T) {
	data := t.TempDir()
	t.Setenv(xdg.DataHomeEnv, data)
	dir := filepath.Join(data, identity.Name, "icons", "hicolor", "scalable", "actions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "si-gmail-symbolic.svg"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := notifyIconArg(symbolic.LogoGmail); got != filepath.Join(dir, "si-gmail-symbolic.svg") {
		t.Errorf("installed icon = %q, want its path", got)
	}
	if got := notifyIconArg("mail-unread"); got != "mail-unread" {
		t.Errorf("themed icon = %q, want the bare name", got)
	}
}

func TestNotificationsRenderExactlyTheirDeclaredPlaceholders(t *testing.T) {
	rendered := slices.Sorted(maps.Keys(notificationVars(arrival{})))
	for _, path := range []string{"modules.mail.notify-summary", "modules.mail.notify-body"} {
		var declared []string
		for _, p := range config.Placeholders(path) {
			declared = append(declared, p.Name)
		}
		slices.Sort(declared)
		if len(declared) == 0 || !slices.Equal(rendered, declared) {
			t.Errorf("%s: the notification renders %v, declares %v", path, rendered, declared)
		}
	}
	m := arrival{sender: "Ada", subject: "{{ count }}", count: 3, new: 1}
	if got := renderNotification("{{ sender }}: {{ subject }} ({{ new }}/{{ count }}) {{ pending }}", m); got != "Ada: {{ count }} (1/3) {{ pending }}" {
		t.Errorf("rendered %q: a value is substituted once and an undeclared placeholder stays literal", got)
	}
}

func TestACountOnlyNotificationIsTranslatedWithItsPluralCategories(t *testing.T) {
	cases := []struct {
		lang  string
		more  int
		total uint32
		body  string
	}{
		{"en-US", 2, 5, "2 new messages (5 unread)"},
		{"en-US", 3, 1_000_000, "3 new messages (1000000 unread)"},
		{"fr", 2, 3, "2 nouveaux messages (3 non lus)"},
		{"fr", 2, 1_000_000, "2 nouveaux messages (1000000 non lus)"},
		{"pt", 2, 2, "2 mensagens novas (2 por ler)"},
		{"it", 2, 1_000_000, "2 nuovi messaggi (1000000 non letti)"},
		{"de", 4, 4, "4 neue Nachrichten (4 ungelesen)"},
		{"nl", 2, 2, "2 nieuwe berichten (2 ongelezen)"},
		{"es", 2, 1_000_000, "2 mensajes nuevos (1000000 sin leer)"},
	}
	for _, c := range cases {
		messages, err := i18n.Select(shelllocale.Assets(), []i18n.LangID{i18n.MustLangID(c.lang)})
		if err != nil {
			t.Fatal(err)
		}
		svc := New(notifyConfig(), &fakeBackend{}, nil, nil)
		svc.messages = messages
		burst := make([]mailapi.Summary, notifyMax-1+c.more)
		got := svc.batch(tracked{name: "Work"}, burst, c.total)
		if len(got) != notifyMax {
			t.Errorf("%s: %d notifications, want %d", c.lang, len(got), notifyMax)
			continue
		}
		last := got[len(got)-1]
		if body := i18n.Unisolated(last.subject); body != c.body || last.sender != "Work" {
			t.Errorf("%s %d/%d: notified %q from %q, want %q from Work", c.lang, c.more, c.total, body, last.sender, c.body)
		}
	}
	svc := New(notifyConfig(), &fakeBackend{}, nil, nil)
	if got := svc.batch(tracked{name: "Work"}, make([]mailapi.Summary, notifyMax), 9); len(got) != notifyMax || got[notifyMax-1].sender == "Work" {
		t.Errorf("a burst of exactly notifyMax = %+v, want every message shown", got)
	}
}

func TestTheServiceIsReachableOnlyWhileItReadsLysMail(t *testing.T) {
	b := twoAccounts()
	unstarted := New(config.DefaultsMail(), b, nil, nil)
	if unstarted.Reachable() {
		t.Fatal("a service that read nothing is reachable")
	}
	svc, ticks := startService(t, config.DefaultsMail(), b, nil)
	if !svc.Reachable() {
		t.Fatal("a service reading lys-mail is not reachable")
	}
	b.send(Stopped{})
	waittest.For(t, ticks, "lys-mail leaving")
	if svc.Reachable() {
		t.Fatal("lys-mail gone, the service is reachable")
	}
}
