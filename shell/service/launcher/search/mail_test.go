package search

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/mail"
	"github.com/stubbedev/lys/shell/service/undoing/undoingtest"
)

type fakeMail struct {
	mu       sync.Mutex
	down     bool
	accounts []mailapi.Account
	messages map[int64]mailapi.Summary
	searched []string
	calls    []string
	client   error
	dir      string
}

func newFakeMail(t *testing.T) *fakeMail {
	return &fakeMail{
		accounts: []mailapi.Account{{ID: "work"}},
		messages: map[int64]mailapi.Summary{
			7: {ID: 7, Date: 200, Account: "work", FromName: "Grace", FromAddr: "grace@navy.example", Subject: "Compilers", Flags: []mailapi.Flag{}},
			8: {ID: 8, Date: 100, FromAddr: "alan@example.net", Subject: "Engines", Flags: []mailapi.Flag{mailapi.FlagSeen}},
		},
		dir: t.TempDir(),
	}
}

func (f *fakeMail) note(format string, args ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf(format, args...))
}

func (f *fakeMail) noted() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *fakeMail) unavailable() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return fmt.Errorf("%w: org.freedesktop.DBus.Error.ServiceUnknown", mail.ErrNoMail)
	}
	return nil
}

func (f *fakeMail) gone(id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.messages[id]; !ok {
		return fmt.Errorf("message %d: %w", id, mail.ErrMessageGone)
	}
	return nil
}

func (f *fakeMail) Accounts(context.Context) ([]mailapi.Account, error) {
	if err := f.unavailable(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.accounts), nil
}

func (f *fakeMail) newest() []mailapi.Summary {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]mailapi.Summary, 0, len(f.messages))
	for _, m := range f.messages {
		out = append(out, m)
	}
	slices.SortFunc(out, func(a, b mailapi.Summary) int { return int(b.Date - a.Date) })
	return out
}

func (f *fakeMail) Search(_ context.Context, terms string, _ uint32) ([]mailapi.Summary, error) {
	if err := f.unavailable(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	f.searched = append(f.searched, terms)
	f.mu.Unlock()
	var out []mailapi.Summary
	for _, m := range f.newest() {
		if strings.Contains(strings.ToLower(m.Subject+" "+m.FromAddr), strings.ToLower(terms)) {
			out = append(out, m)
		}
	}
	return out, nil
}

func (f *fakeMail) From(_ context.Context, addr string, limit uint32) ([]mailapi.Summary, error) {
	if err := f.unavailable(); err != nil {
		return nil, err
	}
	f.note("from %s %d", addr, limit)
	var out []mailapi.Summary
	for _, m := range f.newest() {
		if strings.EqualFold(m.FromAddr, addr) && len(out) < int(limit) {
			out = append(out, m)
		}
	}
	return out, nil
}

func (f *fakeMail) Unread(context.Context, uint32) ([]mailapi.Summary, error) {
	if err := f.unavailable(); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(f.newest(), func(m mailapi.Summary) bool { return slices.Contains(m.Flags, mailapi.FlagSeen) }), nil
}

func (f *fakeMail) Envelope(_ context.Context, id int64) (mailapi.Envelope, error) {
	if err := f.gone(id); err != nil {
		return mailapi.Envelope{}, err
	}
	return mailapi.Envelope{ID: id}, nil
}

func (f *fakeMail) Attachments(_ context.Context, id int64) ([]mailapi.Attachment, error) {
	if err := f.gone(id); err != nil {
		return nil, err
	}
	return []mailapi.Attachment{{Part: "2", Name: "notes.pdf", Size: 2048}}, nil
}

func (f *fakeMail) SetRead(_ context.Context, ids []int64, read bool) error {
	f.note("read %v %t", ids, read)
	return nil
}

func (f *fakeMail) Flag(_ context.Context, ids []int64, flagged bool) error {
	f.note("flag %v %t", ids, flagged)
	return nil
}

func (f *fakeMail) MoveTo(_ context.Context, ids []int64, role mailapi.Role) ([]mailapi.Moved, error) {
	f.note("move %v %s", ids, role)
	return []mailapi.Moved{{ID: ids[0], From: mailapi.Inbox}}, nil
}

func (f *fakeMail) Restore(_ context.Context, moved []mailapi.Moved) error {
	f.note("restore %v", moved)
	return nil
}

func (f *fakeMail) Open(_ context.Context, id int64, token string) error {
	if f.client != nil {
		return f.client
	}
	f.note("open %d %s", id, token)
	return nil
}

func (f *fakeMail) Answer(_ context.Context, how mailapi.Answer, id int64, token string) error {
	f.note("%s %d %s", how.Method(), id, token)
	return nil
}

func (f *fakeMail) Compose(_ context.Context, m mail.NewMessage, token string) error {
	if f.client != nil {
		return f.client
	}
	if m.Body != "" {
		f.note("compose %q %q %q %s", m.To, m.Body, m.Paths, token)
		return nil
	}
	f.note("compose %q %q %s", m.To, m.Paths, token)
	return nil
}

func (f *fakeMail) Show(_ context.Context, id int64, subject string, p mail.Pictures) (mail.Shown, error) {
	if err := f.gone(id); err != nil {
		return mail.Shown{}, err
	}
	path := filepath.Join(f.dir, fmt.Sprintf("%d.eml", id))
	if err := os.WriteFile(path, []byte(subject), 0o600); err != nil {
		return mail.Shown{}, err
	}
	f.note("show %d %d", id, p)
	return mail.Shown{Path: path}, nil
}

func (f *fakeMail) Attachment(_ context.Context, id int64, a mailapi.Attachment) (string, error) {
	path := filepath.Join(f.dir, a.Name)
	return path, os.WriteFile(path, []byte("pdf"), 0o600)
}

func (f *fakeMail) Discard(path string) error {
	f.note("discard %s", filepath.Base(path))
	return os.Remove(path)
}

func mailOf(f *fakeMail, toasts *[]string) Mail {
	var mu sync.Mutex
	return Mail{
		Store: f, Client: f, Shelf: f, People: newFakeBook(), Zone: time.UTC, After: Wait,
		Raise: func(call func(context.Context, string) error) {
			if err := call(context.Background(), "tok"); err != nil {
				mu.Lock()
				*toasts = append(*toasts, MailFailure(err))
				mu.Unlock()
			}
		},
	}
}

func runEnding(t *testing.T, o Outcome) {
	t.Helper()
	then, ok := o.(CloseThen)
	if !ok {
		t.Fatalf("outcome %#v, want the panel closed then the call", o)
	}
	then.Run()
}

func TestTheMailSectionListsWhatLysMailFindsForTheQueryOnceItHasThreeLetters(t *testing.T) {
	f := newFakeMail(t)
	s := &sink{}
	e := start(t, s, nil, NewMailSearch(mailOf(f, new([]string)), Env{}))
	e.SetQuery("co", 1)
	e.SetQuery("comp", 2)
	until(t, s, "#"+SectionMail.Title(), "Compilers")
	row := s.last().Rows[1].Entry
	if row.Hint != shelllocale.T("launcher-mail-unread") || !strings.HasPrefix(row.Subtitle, "Grace · ") || !strings.HasSuffix(row.Subtitle, " · work") || row.Preview.File == nil ||
		!slices.Contains(row.Preview.Facts, launcher.PreviewFact{Label: shelllocale.T("launcher-mail-account"), Value: "work"}) {
		t.Fatalf("the row %+v", row)
	}
	f.mu.Lock()
	searched := slices.Clone(f.searched)
	f.mu.Unlock()
	if !slices.Equal(searched, []string{"comp"}) {
		t.Fatalf("searched %q, want the query of three letters and more alone", searched)
	}
	e.SetQuery("co", 3)
	until(t, s)
}

func TestNoLysMailOrNoAccountShowsNoMailRowsAndNoError(t *testing.T) {
	f := newFakeMail(t)
	f.down = true
	s := &sink{}
	m := mailOf(f, new([]string))
	commands := NewMailCommands(m, Env{})
	e := start(t, s, nil, NewMailSearch(m, Env{}), commands)
	e.SetQuery("compose", 1)
	waittest.Until(t, func() bool { return s.last().Query == "compose" }, "the query answered")
	e.SetQuery("compilers", 2)
	waittest.Until(t, func() bool { return s.last().Query == "compilers" }, "the query answered")
	if rows := titles(s.last()); len(rows) != 0 {
		t.Fatalf("rows %q without lys-mail", rows)
	}
	if got := commands.Answer("ada@example.org"); got != nil {
		t.Fatalf("writing to an address without lys-mail: %+v", got)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.notices) != 0 {
		t.Fatalf("said %q", s.notices)
	}
	f.mu.Lock()
	f.down, f.accounts = false, nil
	f.mu.Unlock()
	var published []Entry
	commands.Load(context.Background(), func(e []Entry) { published = e })
	if published != nil {
		t.Fatalf("rows with no account: %+v", published)
	}
}

func TestEnterOpensTheMessageInTheClientAndAMessageGoneSaysSo(t *testing.T) {
	f := newFakeMail(t)
	var toasts []string
	p := NewMailSearch(mailOf(f, &toasts), Env{})
	row := p.entry(f.messages[7])
	open := p.Actions(row)[0]
	runEnding(t, open.Run(context.Background()))
	if got := f.noted(); !slices.Equal(got, []string{"open 7 tok"}) {
		t.Fatalf("calls %q", got)
	}
	f.mu.Lock()
	delete(f.messages, 7)
	f.mu.Unlock()
	failed, ok := open.Run(context.Background()).(Failed)
	if !ok || failed.Summary != shelllocale.T("launcher-mail-gone") {
		t.Fatalf("opening a message gone: %#v", failed)
	}
}

func TestAnUnreachableClientSaysSoInAToast(t *testing.T) {
	f := newFakeMail(t)
	f.client = fmt.Errorf("%w: no such name", mail.ErrNoClient)
	var toasts []string
	p := NewMailSearch(mailOf(f, &toasts), Env{})
	runEnding(t, p.Actions(p.entry(f.messages[7]))[0].Run(context.Background()))
	if !slices.Equal(toasts, []string{shelllocale.T("launcher-mail-client-missing")}) {
		t.Fatalf("toasts %q", toasts)
	}
}

func TestEachAnswerStartsInTheClientRaisedWithTheToken(t *testing.T) {
	f := newFakeMail(t)
	p := NewMailSearch(mailOf(f, new([]string)), Env{})
	actions := p.Actions(p.entry(f.messages[7]))
	for _, how := range mailapi.Answers {
		runEnding(t, actionTitled(t, actions, shelllocale.T(mailAnswerKeys[how])).Run(context.Background()))
	}
	if got, want := f.noted(), []string{"Reply 7 tok", "ReplyAll 7 tok", "Forward 7 tok"}; !slices.Equal(got, want) {
		t.Fatalf("calls %q, want %q", got, want)
	}
}

func TestArchiveTrashMarkAndFlagReloadAndOfferUndo(t *testing.T) {
	f := newFakeMail(t)
	var offers undoingtest.Offers
	p := NewMailSearch(mailOf(f, new([]string)), Env{Undo: offers.Offer})
	unread, read := p.Actions(p.entry(f.messages[7])), p.Actions(p.entry(f.messages[8]))
	for _, a := range []Action{
		actionTitled(t, unread, shelllocale.T("launcher-action-archive")),
		actionTitled(t, unread, shelllocale.T("launcher-action-trash")),
		actionTitled(t, unread, shelllocale.T("launcher-action-mark-read")),
		actionTitled(t, read, shelllocale.T("launcher-action-mark-unread")),
		actionTitled(t, unread, shelllocale.T("launcher-action-flag")),
	} {
		if _, ok := a.Run(context.Background()).(Reload); !ok {
			t.Fatalf("%s did not reload", a.Title)
		}
		if err := offers.Undo(t); err != nil {
			t.Fatalf("undo %s: %v", a.Title, err)
		}
	}
	want := []string{
		"move [7] archive", "restore [{7 INBOX}]", "move [7] trash", "restore [{7 INBOX}]",
		"read [7] true", "read [7] false", "read [8] false", "read [8] true", "flag [7] true", "flag [7] false",
	}
	if got := f.noted(); !slices.Equal(got, want) {
		t.Fatalf("calls %q, want %q", got, want)
	}
	said := []string{
		shelllocale.T("launcher-mail-archived"), shelllocale.T("launcher-mail-trashed"), shelllocale.T("launcher-mail-marked-read"),
		shelllocale.T("launcher-mail-marked-unread"), shelllocale.T("launcher-mail-flagged"),
	}
	if got := offers.Said(); !slices.Equal(got, said) {
		t.Fatalf("it says %q, want %q", got, said)
	}
}

func TestTheAttachmentsLevelListsEachShelvedForThePane(t *testing.T) {
	f := newFakeMail(t)
	p := NewMailSearch(mailOf(f, new([]string)), Env{})
	push, ok := actionTitled(t, p.Actions(p.entry(f.messages[7])), shelllocale.T("launcher-action-attachments")).Run(context.Background()).(Push)
	if !ok {
		t.Fatal("the attachments action entered no level")
	}
	var rows []Entry
	push.Level.Providers[0].(Loader).Load(context.Background(), func(e []Entry) { rows = e })
	if len(rows) != 1 || rows[0].Title != "notes.pdf" || filepath.Base(rows[0].Preview.Path) != "notes.pdf" {
		t.Fatalf("attachment rows %+v", rows)
	}
}

func TestThePaneShowsTheMessageAsLysMailShowsItAndLetsItGo(t *testing.T) {
	f := newFakeMail(t)
	p := NewMailSearch(mailOf(f, new([]string)), Env{})
	path, release, err := p.entry(f.messages[7]).Preview.File(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "Compilers" {
		t.Fatalf("the pane's file holds %q: %v", data, err)
	}
	release()
	if got := f.noted(); !slices.Equal(got, []string{fmt.Sprintf("show 7 %d", mail.PicturesBlocked), "discard 7.eml"}) {
		t.Fatalf("calls %q, want the message shown with its pictures blocked, nothing marked read, then let go", got)
	}
	f.mu.Lock()
	delete(f.messages, 7)
	f.mu.Unlock()
	if _, _, err := p.entry(mailapi.Summary{ID: 7}).Preview.File(context.Background()); !errors.Is(err, mail.ErrMessageGone) {
		t.Fatalf("the pane of a message gone: %v", err)
	}
}

func TestUnreadMailAndComposeMailAndWritingToAnAddress(t *testing.T) {
	f := newFakeMail(t)
	m := mailOf(f, new([]string))
	c := NewMailCommands(m, Env{})
	var rows []Entry
	c.Load(context.Background(), func(e []Entry) { rows = e })
	if len(rows) != 2 || rows[0].Title != shelllocale.T("launcher-picker-unread-mail") || rows[1].Title != shelllocale.T("launcher-mail-compose") {
		t.Fatalf("rows %+v", rows)
	}
	push, ok := c.Actions(rows[0])[0].Run(context.Background()).(Push)
	if !ok {
		t.Fatal("Unread Mail entered no level")
	}
	var unread []Entry
	push.Level.Providers[0].(Loader).Load(context.Background(), func(e []Entry) { unread = e })
	if len(unread) != 1 || unread[0].Title != "Compilers" {
		t.Fatalf("unread %+v", unread)
	}
	compose, ok := c.Actions(rows[1])[0].Run(context.Background()).(Push)
	if !ok {
		t.Fatal("Compose Mail entered no level")
	}
	var blank []Entry
	compose.Level.Providers[0].(Loader).Load(context.Background(), func(e []Entry) { blank = e })
	runEnding(t, compose.Level.Providers[0].Actions(blank[0])[0].Run(context.Background()))
	for _, q := range []string{"Ada <ada@example.org>", "mailto:grace@navy.example?subject=Hi"} {
		got := c.Answer(q)
		if len(got) != 1 {
			t.Fatalf("%q offers %+v", q, got)
		}
		runEnding(t, c.Actions(got[0])[0].Run(context.Background()))
	}
	for _, q := range []string{"ada", "ada@example.org bob@example.org", urischeme.Mailto} {
		if got := c.Answer(q); got != nil {
			t.Errorf("%q offers %+v", q, got)
		}
	}
	want := []string{`compose [] [] tok`, `compose ["Ada <ada@example.org>"] [] tok`, `compose ["grace@navy.example"] [] tok`}
	if got := f.noted(); !slices.Equal(got, want) {
		t.Fatalf("calls %q, want %q", got, want)
	}
}

func TestSendByMailHandsTheFilesToTheClientAndAFileRowOffersIt(t *testing.T) {
	f := newFakeMail(t)
	send := NewSendByMail(mailOf(f, new([]string)))
	files := NewFiles(Env{}, FilesConfig{Send: send})
	file := files.Actions(Entry{Data: &fileData{path: "/home/x/plan.txt"}})
	runEnding(t, actionTitled(t, file, shelllocale.T("launcher-action-send-by-mail")).Run(context.Background()))
	if dir := NewFiles(Env{}, FilesConfig{Send: send}).Actions(Entry{Data: &fileData{path: "/home/x", dir: true}}); slices.ContainsFunc(dir, func(a Action) bool { return a.Title == shelllocale.T("launcher-action-send-by-mail") }) {
		t.Fatal("a folder offers Send by Mail")
	}
	if plain := NewFiles(Env{}, FilesConfig{}).Actions(Entry{Data: &fileData{path: "/home/x/plan.txt"}}); slices.ContainsFunc(plain, func(a Action) bool { return a.Title == shelllocale.T("launcher-action-send-by-mail") }) {
		t.Fatal("a file offers Send by Mail without mail")
	}
	if got := f.noted(); !slices.Equal(got, []string{`compose [] ["/home/x/plan.txt"] tok`}) {
		t.Fatalf("calls %q", got)
	}
}

func TestTheMailSourceAsksNothingAndAllocatesNothingWhileTheQueryIsShort(t *testing.T) {
	f := newFakeMail(t)
	e, st := benchEngine(500)
	c := newCorpus(NewMailSearch(mailOf(f, new([]string)), Env{}))
	st.corpora = append(st.corpora, c)
	var loads sync.WaitGroup
	rows := make([]Row, 0, 64)
	typed := func() {
		for _, q := range []string{"", "f", "fi"} {
			st.query = q
			e.ask(st, &loads)
			rows = e.compute(st, false, rows[:0])
		}
	}
	typed()
	if got := testbuild.AllocsPerRun(20, typed); got != 0 {
		t.Errorf("%v allocations per short word with the mail source, want none", got)
	}
	loads.Wait()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.searched) != 0 {
		t.Fatalf("short queries searched %q", f.searched)
	}
}

func TestACopiedSetOfFilesGoesByMailAsOneMessageAndCopiedTextDoesNot(t *testing.T) {
	f := newFakeMail(t)
	h := newFakeHistory(t, [2]string{mediatype.URIList, "file:///home/x/a.txt\r\nfile:///home/x/b.txt\r\n"}, [2]string{mediatype.Text, "words"})
	c := NewClipboard(h, false)
	c.send = NewSendByMail(mailOf(f, new([]string)))
	rows := loaded(t, c)
	var files, text Entry
	for _, r := range rows {
		if r.Data.(clipboardData).paths != nil {
			files = r
		} else {
			text = r
		}
	}
	runEnding(t, actionTitled(t, c.Actions(files), shelllocale.T("launcher-action-send-by-mail")).Run(context.Background()))
	if slices.ContainsFunc(c.Actions(text), func(a Action) bool { return a.Title == shelllocale.T("launcher-action-send-by-mail") }) {
		t.Fatal("copied text offers Send by Mail")
	}
	if got := f.noted(); !slices.Equal(got, []string{`compose [] ["/home/x/a.txt" "/home/x/b.txt"] tok`}) {
		t.Fatalf("calls %q", got)
	}
}

func TestComposeMailCompletesTheRecipientFromTheContacts(t *testing.T) {
	f := newFakeMail(t)
	s := &sink{}
	b := newFakeBook()
	b.others = []contactsapi.Recipient{greta, {Name: "Grammar", Group: "group/1", To: []contactsapi.Mailbox{{Name: "Ada", Address: "ada@example.net"}, {Address: "bob@example.org"}}}}
	m := mailOf(f, new([]string))
	m.People = b
	c := NewMailCommands(m, Env{})
	push, ok := c.recipients().Run(context.Background()).(Push)
	if !ok {
		t.Fatal("Compose Mail entered no level")
	}
	e := start(t, s, nil, push.Level.Providers...)
	e.SetQuery("gr", 1)
	until(t, s, "Grace Hopper", "greta@example.org", "Grammar")
	row := s.last().Rows[0].Entry
	if row.Subtitle != "grace@navy.example" {
		t.Fatalf("the row %+v", row)
	}
	runEnding(t, push.Level.Providers[1].Actions(*row)[0].Run(context.Background()))
	group := s.last().Rows[2].Entry
	if group.Subtitle != "Ada, bob@example.org" {
		t.Fatalf("the group %+v", group)
	}
	runEnding(t, push.Level.Providers[1].Actions(*group)[0].Run(context.Background()))
	e.SetQuery("zed", 2)
	until(t, s)
	runEnding(t, push.Level.Submit(context.Background(), " ada@example.org "))
	runEnding(t, push.Level.Submit(context.Background(), "ada"))
	want := []string{`compose ["Grace Hopper <grace@navy.example>"] [] tok`, `compose ["Ada <ada@example.net>" "bob@example.org"] [] tok`, `compose ["ada@example.org"] [] tok`, `compose [] [] tok`}
	if got := f.noted(); !slices.Equal(got, want) {
		t.Fatalf("calls %q, want %q", got, want)
	}
	waittest.Until(t, func() bool {
		b.mu.Lock()
		defer b.mu.Unlock()
		return slices.Equal(b.asked, []string{`"gr" 8`, `"zed" 8`})
	}, "the contacts asked once for each query")
	b.mu.Lock()
	b.err = errors.New("address book down")
	b.mu.Unlock()
	e.SetQuery("gra", 3)
	until(t, s)
}
