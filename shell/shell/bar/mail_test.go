package bar

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/shell/service/mail"
	"github.com/stubbedev/lys/ui/widget"
)

// staticMail is lys-mail's accounts, each inbox holding unread messages,
// or with newest, as many as newest lists for it.
type staticMail struct {
	accounts []mailapi.Account
	unread   uint32
	fails    map[string]error
	err      error
	newest   map[string][]mailapi.Summary
	peekErr  error
	actErr   error
	actHold  <-chan struct{}
	openErr  error
}

func workAndHome(unread uint32) staticMail {
	return staticMail{unread: unread, accounts: []mailapi.Account{{ID: "work", Name: "Work", State: mailapi.StateOnline}, {ID: "home", Name: "Home", State: mailapi.StateOnline}}}
}

// liveMail is the mail service's backend over a staticMail: lys-mail's
// accounts, folders and newest unread as it holds them, the actions it
// was asked for, and the events its watch sends.
type liveMail struct {
	mu     sync.Mutex
	st     staticMail
	events chan<- mail.Event
	acted  chan string
}

func (m *liveMail) Accounts(context.Context) ([]mailapi.Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.st.accounts), m.st.err
}

func (m *liveMail) Folders(_ context.Context, account string) ([]mailapi.Folder, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.st.fails[account]; err != nil {
		return nil, err
	}
	unread := m.st.unread
	if m.st.newest != nil {
		unread = intconv.Clamp[uint32](len(m.st.newest[account+"/"+mailapi.Inbox]))
	}
	return []mailapi.Folder{{Name: mailapi.Inbox, Role: "inbox", Unread: unread}}, nil
}

func (m *liveMail) NewestUnread(_ context.Context, account, folder string, limit uint32) ([]mailapi.Summary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.st.peekErr != nil {
		return nil, m.st.peekErr
	}
	list := m.st.newest[account+"/"+folder]
	return slices.Clone(list[:min(len(list), int(limit))]), nil
}

// Envelope tells of a message among the newest unread.
func (m *liveMail) Envelope(_ context.Context, id int64) (mailapi.Envelope, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, list := range m.st.newest {
		if at := slices.IndexFunc(list, func(s mailapi.Summary) bool { return s.ID == id }); at >= 0 {
			s := list[at]
			return mailapi.Envelope{ID: s.ID, Thread: s.Thread, Date: s.Date, Account: s.Account, Subject: s.Subject, From: mailapi.Address{Name: s.FromName, Addr: s.FromAddr}, Flags: s.Flags}, nil
		}
	}
	return mailapi.Envelope{}, fmt.Errorf("envelope %d: %w", id, mail.ErrMessageGone)
}

// act tells acted of what, then, with an actHold, replies only once
// the test lets it go.
func (m *liveMail) act(ctx context.Context, what string) error {
	m.mu.Lock()
	err, hold := m.st.actErr, m.st.actHold
	m.mu.Unlock()
	m.acted <- what
	if hold == nil {
		return err
	}
	select {
	case <-hold:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *liveMail) Open(_ context.Context, id int64, token string) error {
	m.mu.Lock()
	err := m.st.openErr
	m.mu.Unlock()
	m.acted <- fmt.Sprintf("open %d %q", id, token)
	return err
}

func (m *liveMail) MarkRead(ctx context.Context, ids []int64) error {
	return m.act(ctx, fmt.Sprintf("read %v", ids))
}

func (m *liveMail) Archive(ctx context.Context, ids []int64) error {
	return m.act(ctx, fmt.Sprintf("archive %v", ids))
}

func (m *liveMail) Watch(_ context.Context, events chan<- mail.Event) (func() error, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = events
	return func() error { return nil }, nil
}

func (m *liveMail) set(change func(*staticMail)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	change(&m.st)
}

func (m *liveMail) send(ev mail.Event) {
	m.mu.Lock()
	events := m.events
	m.mu.Unlock()
	events <- ev
}

func seededMail(t *testing.T, cfg config.MailConfig, unread uint32) *mail.Service {
	t.Helper()
	return seededMailWith(t, cfg, staticMail{unread: unread, accounts: []mailapi.Account{{ID: "work", Name: "Work", State: mailapi.StateOnline}}})
}

func seededMailWith(t *testing.T, cfg config.MailConfig, backend staticMail) *mail.Service {
	t.Helper()
	svc, _ := liveMailService(t, cfg, backend)
	return svc
}

// liveMailService runs the mail service over st until the test ends,
// seeded.
func liveMailService(t *testing.T, cfg config.MailConfig, st staticMail) (*mail.Service, *liveMail) {
	t.Helper()
	backend := &liveMail{st: st, acted: make(chan string, 4)}
	svc := mail.New(cfg, backend, nil, nil)
	ticks, stop := svc.Subscribe()
	defer stop()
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
	waittest.For(t, ticks, "the mail service's seed")
	return svc, backend
}

func TestMailModuleShowsTheServiceTotal(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	ctx.Mail = seededMail(t, cfg.Mail, 7)
	m, err := newMail(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mm := m.(*mailModule)
	defer mm.Stop()
	if got := mm.btn.Label().Text(); got != "7" {
		t.Errorf("label = %q, want the service's 7", got)
	}
	// A bar button with the mail icon.
	if _, ok := mm.Root().(*barButton); !ok || mm.icon == nil || mm.icon.Name() != cfg.Mail.IconName {
		t.Errorf("root %T icon %v, want a bar button with %q", mm.Root(), mm.icon, cfg.Mail.IconName)
	}
}

func TestMailHidesWhenZero(t *testing.T) {
	cfg := config.Defaults()
	cfg.Mail.HideWhenZero = true
	ctx := newTestContext(t, cfg)
	ctx.Mail = seededMail(t, cfg.Mail, 0)
	m, err := newMail(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mm := m.(*mailModule)
	defer mm.Stop()
	chrome := widget.NewBox(widget.Row, 0, 0)
	onHeadlessLoop(mm.ctx.loop, func() bool { mm.setChrome(chrome); return true })
	if onHeadlessLoop(ctx.loop, func() bool { return chrome.Visible() }) {
		t.Error("zero unread under hide-when-zero is shown")
	}
	onHeadlessLoop(mm.ctx.loop, func() bool { mm.apply(mail.State{Total: 2}); return true })
	if !onHeadlessLoop(ctx.loop, func() bool { return chrome.Visible() }) || mm.btn.Label().Text() != "2" {
		t.Errorf("two unread: visible %v label %q", chrome.Visible(), mm.btn.Label().Text())
	}
	cfg.Mail.HideWhenZero = false
	onHeadlessLoop(mm.ctx.loop, func() bool { mm.apply(mail.State{}); return true })
	if !onHeadlessLoop(ctx.loop, func() bool { return chrome.Visible() }) || mm.btn.Label().Text() != "0" {
		t.Errorf("zero without hide-when-zero: visible %v label %q", chrome.Visible(), mm.btn.Label().Text())
	}
}

// A module that hides itself stays while its dropdown is open under it, and
// then shows as it last asked to.
func TestAModuleStaysWhileItsDropdownIsOpen(t *testing.T) {
	for _, tc := range []struct {
		name   string
		unread []uint32
		after  bool
	}{
		{"all read", []uint32{0}, false},
		{"read and written again", []uint32{0, 3}, true},
		{"never read", []uint32{4}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Defaults()
			ctx := newTestContext(t, cfg)
			ctx.Mail = seededMail(t, cfg.Mail, 2)
			module, err := newMail(ctx)
			if err != nil {
				t.Fatal(err)
			}
			m := module.(*mailModule)
			defer m.Stop()
			row := widget.NewBox(widget.Row, 0, 0)
			doOnLoopOf(ctx, func() {
				if err := mountModule(row, config.BarItem{Module: config.ModuleMail}, module, ctx); err != nil {
					t.Error(err)
				}
				release := m.btn.HoldOpen(barview.LabelFrozen)
				for _, n := range tc.unread {
					m.apply(mail.State{Total: n})
					if !row.Visible() {
						t.Errorf("at %d unread it went from over its open dropdown", n)
					}
				}
				release()
				if got := row.Visible(); got != tc.after {
					t.Errorf("its dropdown closed: visible %v, want %v", got, tc.after)
				}
				m.apply(mail.State{})
				if row.Visible() {
					t.Error("all read with no dropdown open it still shows")
				}
			})
		})
	}
}

func TestMailModuleWithoutTheServiceErrors(t *testing.T) {
	if _, err := newMail(newTestContext(t, config.Defaults())); !errors.Is(err, errMailNoService) {
		t.Errorf("err = %v, want errMailNoService", err)
	}
}

func TestMailLabel(t *testing.T) {
	cfg := config.DefaultsMail()
	if got := mailLabel(cfg.Format, 3); got != "3" {
		t.Errorf("= %q, want 3", got)
	}
	if got := mailLabel(cfg.Format, 0); got != "0" {
		t.Errorf("zero = %q, want 0", got)
	}
	if got := mailLabel("Unread: {{ count }}", 12); got != "Unread: 12" {
		t.Errorf("format = %q", got)
	}
}

func TestLoadFileAppliesMailAccounts(t *testing.T) {
	path := t.TempDir() + "/config.yaml"
	good := "modules:\n  mail:\n    accounts:\n      - id: work\n        folders: [INBOX, Lists]\n        provider: gmail\n      - id: home\n    format: \"{{ count }} new\"\n    hide-when-zero: false\n"
	if err := osWrite(path, good); err != nil {
		t.Fatal(err)
	}
	c, err := config.LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if len(c.Mail.Accounts) != 2 {
		t.Fatalf("accounts = %+v", c.Mail.Accounts)
	}
	work, home := c.Mail.Accounts[0], c.Mail.Accounts[1]
	if work.ID != "work" || !slices.Equal(work.Folders, []string{"INBOX", "Lists"}) || work.Provider != config.MailProviderGmail {
		t.Errorf("work = %+v", work)
	}
	if home.ID != "home" || !slices.Equal(home.Folders, []string{mailapi.Inbox}) || home.Provider != config.MailProviderGeneric {
		t.Errorf("home = %+v, want its inbox and the generic provider", home)
	}
	if c.Mail.Format != "{{ count }} new" || c.Mail.HideWhenZero {
		t.Errorf("mail = %+v", c.Mail)
	}

	for _, bad := range []string{
		"modules:\n  mail:\n    accounts:\n      - folders: [INBOX]\n",
		"modules:\n  mail:\n    accounts:\n      - id: work\n        query: \"tag:unread\"\n",
	} {
		if err := osWrite(path, bad); err != nil {
			t.Fatal(err)
		}
		if _, err := config.LoadFile(path); err == nil {
			t.Errorf("%q: want a load error", bad)
		}
	}
}

func TestMailDropdownRows(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	if v := openView(t, ctx, mailDropdown).(*mailView); len(mailRows(v)) != 0 || v.pages.Visible() == "error" {
		t.Fatalf("no service: page %q, %d rows; want nothing read and no error", v.pages.Visible(), len(mailRows(v)))
	}
	ctx.Mail = seededMailWith(t, cfg.Mail, workAndHome(0))
	v := openView(t, ctx, mailDropdown).(*mailView)
	rows := mailRows(v)
	if v.pages.Visible() != "accounts" || len(rows) != 2 {
		t.Fatalf("page %q, rows = %d, want one per account", v.pages.Visible(), len(rows))
	}
	if itemText(rows[0], "title") != "Work" || itemText(rows[1], "title") != "Home" {
		t.Errorf("rows read %q, %q, want lys-mail's names in its order", itemText(rows[0], "title"), itemText(rows[1], "title"))
	}
	count := treetest.First[*widget.Badge](t, rows[0])
	if count.Text() != "0" || count.Variant() != widget.BadgeSecondary {
		t.Errorf("zero count = %q variant %v, want the secondary badge", count.Text(), count.Variant())
	}
	ctx.Mail = seededMailWith(t, cfg.Mail, workAndHome(3))
	v = openView(t, ctx, mailDropdown).(*mailView)
	if count := treetest.First[*widget.Badge](t, mailRows(v)[0]); count.Text() != "3" || count.Variant() == widget.BadgeSecondary {
		t.Errorf("unread count = %q variant %v, want the default badge", count.Text(), count.Variant())
	}
}

func TestMailDropdownWithoutAccountsSaysSo(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	ctx.Mail = seededMailWith(t, cfg.Mail, staticMail{})
	v := openView(t, ctx, mailDropdown).(*mailView)
	if v.pages.Visible() != "empty" || len(mailRows(v)) != 0 {
		t.Fatalf("no accounts: page %q, %d rows, want the empty page", v.pages.Visible(), len(mailRows(v)))
	}
	if got := itemText(v.pages, "title"); got != shelllocale.T("dropdown-mail-empty-title") {
		t.Errorf("the empty page title reads %q", got)
	}
}

func TestMailDropdownShowsTheErrorPage(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	broken := errors.New("dev.stubbe.lys.Mail1: list the accounts: The name is not activatable")
	ctx.Mail = seededMailWith(t, cfg.Mail, staticMail{err: broken})
	v := openView(t, ctx, mailDropdown).(*mailView)
	if got := v.pages.Visible(); got != "error" {
		t.Fatalf("an unreachable lys-mail shows page %q, want error", got)
	}
	if !strings.Contains(v.errorText.Text(), broken.Error()) {
		t.Errorf("the error page says %q, want the failure", v.errorText.Text())
	}
	if got := itemText(v.pages, "title"); got != shelllocale.T("dropdown-mail-error-title") {
		t.Errorf("the error page title reads %q", got)
	}
}

func TestMailDropdownMarksOnlyTheFailedAccount(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	broken := errors.New("store locked")
	backend := workAndHome(2)
	backend.fails = map[string]error{"work": broken}
	ctx.Mail = seededMailWith(t, cfg.Mail, backend)
	v := openView(t, ctx, mailDropdown).(*mailView)
	rows := mailRows(v)
	if v.pages.Visible() != "accounts" || len(rows) != 2 {
		t.Fatalf("one failed account: page %q, %d rows, want both accounts", v.pages.Visible(), len(rows))
	}
	if !rows[0].HasClass("failed") || itemText(rows[0], "error-text") != shelllocale.T("dropdown-mail-account-error") || len(treetest.All[*widget.Badge](rows[0])) != 0 {
		t.Error("the failed account is not marked, or still shows a count")
	}
	if alert := treetest.First[*widget.Alert](t, rows[0]); alert.Title() != shelllocale.T("dropdown-mail-error-title") || !strings.Contains(alert.Description(), broken.Error()) {
		t.Errorf("the failed account's section alerts %q over %q, want the summary over the error", alert.Title(), alert.Description())
	}
	if rows[1].HasClass("failed") || treetest.First[*widget.Badge](t, rows[1]).Text() != "2" {
		t.Error("the healthy account is marked or lost its count")
	}
	if got := treetest.All[*widget.Alert](rows[1]); len(got) != 0 {
		t.Error("the healthy account's section shows a failure alert")
	}

	backend.fails = map[string]error{"work": broken, "home": broken}
	ctx.Mail = seededMailWith(t, cfg.Mail, backend)
	if got := openView(t, ctx, mailDropdown).(*mailView).pages.Visible(); got != "error" {
		t.Errorf("every account failed: page %q, want error", got)
	}
}

func TestFailedMailStaysShownUnderHideWhenZero(t *testing.T) {
	cfg := config.Defaults()
	cfg.Mail.HideWhenZero = true
	ctx := newTestContext(t, cfg)
	ctx.Mail = seededMailWith(t, cfg.Mail, staticMail{err: errors.New("lys-mail is not running")})
	m, err := newMail(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mm := m.(*mailModule)
	defer mm.Stop()
	chrome := widget.NewBox(widget.Row, 0, 0)
	onHeadlessLoop(mm.ctx.loop, func() bool { mm.setChrome(chrome); return true })
	if !onHeadlessLoop(ctx.loop, func() bool { return chrome.Visible() && widget.HasClass(chrome, mailFailedClass) }) {
		t.Error("a failed count is hidden by hide-when-zero or unmarked")
	}
	if got := mm.btn.Label().Text(); got != mailUnknownCount {
		t.Errorf("a failed count reads %q, want %q", got, mailUnknownCount)
	}
	if mm.btn.Detail() != shelllocale.T("dropdown-mail-error-title") {
		t.Errorf("detail = %q, want the failure", mm.btn.Detail())
	}

	onHeadlessLoop(mm.ctx.loop, func() bool { mm.apply(mail.State{}); return true })
	if onHeadlessLoop(mm.ctx.loop, func() bool {
		return chrome.Visible() || widget.HasClass(chrome, mailFailedClass) || mm.btn.Detail() != ""
	}) {
		t.Error("a read zero after the failure stays shown or marked")
	}
}

func mailRows(v *mailView) []*widget.AccordionItem {
	if v.accordion == nil {
		return nil
	}
	return v.accordion.Items()
}
