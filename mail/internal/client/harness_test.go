package client

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/contacts/contactstest"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/dochelper/dochelpertest"
	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/apphost"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/shelf"
	"github.com/stubbedev/lys/shell/shell/filebrowser/browsertest"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/fontfiles"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

func TestMain(m *testing.M) {
	dochelpertest.RunIfServing()
	testhome.Run(m)
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

var now = time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)

type shownMail struct {
	raw         string
	pictures    []body.Resource
	attachments []mailapi.Attachment
}

type fakeMail struct {
	t             *testing.T
	mu            sync.Mutex
	accounts      []mailapi.Account
	folders       map[string][]mailapi.Folder
	lists         map[Source][]mailapi.Summary
	threads       map[int64][]mailapi.Summary
	shown         map[int64]shownMail
	parts         map[string]string
	meant         map[string]string
	failing       map[int64]error
	failingRemote error
	err           error
	refused       map[string]error
	hold          chan struct{}
	calls         []string
	composing     *composeMail
	contacts      *contactstest.Book
	desk          contactstest.Desk
}

func newFakeMail(t *testing.T) *fakeMail {
	return &fakeMail{
		t: t, folders: map[string][]mailapi.Folder{}, lists: map[Source][]mailapi.Summary{}, threads: map[int64][]mailapi.Summary{}, shown: map[int64]shownMail{}, parts: map[string]string{},
		contacts: contactstest.NewBook(),
	}
}

func (f *fakeMail) record(format string, args ...any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf(format, args...))
	if err, ok := f.refused[strings.Fields(format)[0]]; ok {
		return err
	}
	return f.err
}

func (f *fakeMail) called(prefixes ...string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, c := range f.calls {
		if slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(c, p) }) {
			out = append(out, c)
		}
	}
	return out
}

func (f *fakeMail) set(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

func (f *fakeMail) Accounts(context.Context) ([]mailapi.Account, error) {
	if err := f.record("Accounts"); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.accounts), nil
}

func (f *fakeMail) Folders(_ context.Context, account string) ([]mailapi.Folder, error) {
	if err := f.record("Folders %s", account); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.folders[account]), nil
}

func newest(a, b mailapi.Summary) int {
	return cmp.Or(cmp.Compare(b.Date, a.Date), cmp.Compare(b.ID, a.ID))
}

func passes(only mailapi.Filter, m mailapi.Summary) bool {
	seen := slices.Contains(m.Flags, mailapi.FlagSeen)
	switch {
	case only.Read == mailapi.ReadUnread && seen, only.Read == mailapi.ReadSeen && !seen:
		return false
	case only.Flagged && !slices.Contains(m.Flags, mailapi.FlagFlagged), only.Attachments && !m.Attachments:
		return false
	case only.Since != 0 && m.Date < only.Since, only.Before != 0 && m.Date >= only.Before:
		return false
	}
	return true
}

func filtered(only mailapi.Filter) string {
	if only == (mailapi.Filter{}) {
		return ""
	}
	return fmt.Sprintf(" %+v", only)
}

func pageOf(list []mailapi.Summary, only mailapi.Filter, after mailapi.Cursor, limit uint32) []mailapi.Summary {
	list = slices.DeleteFunc(slices.SortedFunc(slices.Values(list), newest), func(m mailapi.Summary) bool { return !passes(only, m) })
	start := 0
	if !after.First() {
		start = len(list)
		for i, m := range list {
			if m.Date < after.Date || m.Date == after.Date && m.ID < after.ID {
				start = i
				break
			}
		}
	}
	return slices.Clone(list[start:min(len(list), start+int(limit))])
}

func (f *fakeMail) Page(_ context.Context, account, folder string, only mailapi.Filter, after mailapi.Cursor, limit uint32) ([]mailapi.Summary, error) {
	if err := f.record("Page %s %s %d%s", account, folder, after.ID, filtered(only)); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch own := f.folders[account]; {
	case len(own) == 0:
		return nil, fmt.Errorf("a page of %s %q: %w", account, folder, mailapi.ErrNotSynced)
	case !slices.ContainsFunc(own, func(fo mailapi.Folder) bool { return fo.Name == folder }):
		return nil, fmt.Errorf("a page of %s %q: %w", account, folder, mailapi.ErrNoFolder)
	}
	return f.placed(pageOf(f.lists[FolderOf(account, folder)], only, after, limit)), nil
}

func (f *fakeMail) Inboxes(_ context.Context, only mailapi.Filter, after mailapi.Cursor, limit uint32) ([]mailapi.Summary, error) {
	if err := f.record("Inboxes %d%s", after.ID, filtered(only)); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var all []mailapi.Summary
	for s, list := range f.lists {
		if s.Folder() == mailapi.Inbox {
			all = append(all, list...)
		}
	}
	return f.placed(pageOf(all, only, after, limit)), nil
}

func (f *fakeMail) Thread(_ context.Context, thread int64, _ uint32) ([]mailapi.Summary, error) {
	if err := f.record("Thread %d", thread); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.placed(slices.Clone(f.threads[thread])), nil
}

func (f *fakeMail) file(name, data string) (*os.File, error) {
	path := filepath.Join(f.t.TempDir(), name)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		return nil, err
	}
	return os.Open(path)
}

func (f *fakeMail) Display(_ context.Context, id int64) (mailapi.Shown, error) {
	if err := f.record("Display %d", id); err != nil {
		return mailapi.Shown{}, err
	}
	f.mu.Lock()
	s, ok := f.shown[id]
	failure := f.failing[id]
	f.mu.Unlock()
	if failure != nil {
		return mailapi.Shown{}, failure
	}
	if !ok {
		return mailapi.Shown{}, fmt.Errorf("show message %d: %w", id, mailapi.ErrNoSuchMessage)
	}
	d, err := body.Show([]byte(s.raw))
	if err != nil {
		return mailapi.Shown{}, fmt.Errorf("show message %d: %w", id, err)
	}
	file, err := f.file("shown.eml", string(d.Message))
	if err != nil {
		return mailapi.Shown{}, err
	}
	return mailapi.Shown{Message: file, Remote: d.Remote, Attachments: s.attachments}, nil
}

func (f *fakeMail) RemotePictures(_ context.Context, id int64, addresses []string) (*os.File, error) {
	if err := f.record("RemotePictures %d", id); err != nil {
		return nil, err
	}
	f.mu.Lock()
	pictures, failure := f.shown[id].pictures, f.failingRemote
	f.mu.Unlock()
	if failure != nil {
		return nil, failure
	}
	form, err := body.RemotePictures(addresses, pictures)
	if err != nil {
		return nil, err
	}
	return f.file("pictures", string(form))
}

func (f *fakeMail) Attachment(_ context.Context, id int64, part string) (*os.File, error) {
	if err := f.record("Attachment %d %s", id, part); err != nil {
		return nil, err
	}
	f.mu.Lock()
	data, ok := f.parts[fmt.Sprintf("%d/%s", id, part)]
	f.mu.Unlock()
	if !ok {
		return nil, errors.New("no such part")
	}
	return f.file("part", data)
}

func (f *fakeMail) Sync(_ context.Context, account string) error {
	return f.record("Sync %s", account)
}

func summary(id, thread int64, hoursAgo int, from, subj string, flags ...mailapi.Flag) mailapi.Summary {
	if flags == nil {
		flags = []mailapi.Flag{}
	}
	return mailapi.Summary{ID: id, Thread: thread, Date: now.Add(-time.Duration(hoursAgo) * time.Hour).Unix(), FromName: from, FromAddr: strings.ToLower(from) + "@example.org", Subject: subj, Snippet: "about " + subj, Flags: flags}
}

type choice struct {
	title   string
	options []string
	chose   func(int)
}

type shortcutSheet struct {
	title    string
	sections []widget.ShortcutSection
}

type harness struct {
	*windowtest.Opening
	t            *testing.T
	c            *Client
	logged       *logtest.Log
	mail         *fakeMail
	shelf        *shelf.Shelf
	focus        widget.Widget
	title        string
	toasts       []string
	undo         func()
	asked        []apphost.Confirmation
	choice       *choice
	sheets       []shortcutSheet
	opened       []string
	settings     []settingspage.Setting
	events       []calendarapi.Draft
	todos        []calendarapi.TodoDraft
	looked       []string
	uris         []string
	mime         *mime.Database
	queue        chan func()
	qmu          sync.Mutex
	stopped      bool
	drained      chan struct{}
	running      atomic.Int64
	started      atomic.Int64
	work         sync.WaitGroup
	chose        func(paths []string)
	popovers     []*shownPopover
	windowClosed bool
	copied       []transfer.Content
	copyFails    error
	// autosaves are the autosaves due once elapse lets the time pass.
	autosaves []func()
}

func newHarness(t *testing.T, mail *fakeMail) *harness {
	t.Helper()
	return newHarnessStyled(t, mail, func(*config.StylingConfig) {})
}

func newHarnessStyled(t *testing.T, mail *fakeMail, style func(*config.StylingConfig)) *harness {
	t.Helper()
	return newHarnessRemembering(t, mail, style, remembering(t, Remembered{}))
}

// newHarnessIn is a harness in the default style whose window
// remembers in memory.
func newHarnessIn(t *testing.T, mail *fakeMail, memory remember.Memory[Remembered]) *harness {
	t.Helper()
	return newHarnessRemembering(t, mail, func(*config.StylingConfig) {}, memory)
}

// remembering is a state file remembering r.
func remembering(t *testing.T, r Remembered) remember.File[Remembered] {
	t.Helper()
	m := remember.In[Remembered](t.TempDir())
	if err := m.Keep(r); err != nil {
		t.Fatal(err)
	}
	return m
}

// newHarnessRemembering is a harness whose window remembers in memory.
func newHarnessRemembering(t *testing.T, mail *fakeMail, style func(*config.StylingConfig), memory remember.Memory[Remembered]) *harness {
	t.Helper()
	shelved, err := shelf.Open(filepath.Join(t.TempDir(), "run"))
	if err != nil {
		t.Fatal(err)
	}
	hs := &harness{Opening: windowtest.NotOpen(t), t: t, logged: &logtest.Log{}, mail: mail, shelf: shelved, mime: browsertest.MIME(t), queue: make(chan func(), 1024), drained: make(chan struct{})}
	go func() {
		defer close(hs.drained)
		for fn := range hs.queue {
			hs.run(fn)
		}
	}()
	t.Cleanup(hs.end)
	conf := config.Defaults()
	conf.Animations.Enabled = false
	style(&conf.Styling)
	theme := apptheme.New(conf)
	hs.run(func() {
		hs.c = New(Config{
			Host: hs, Mail: mail, Contacts: mail.contacts, ContactsWindow: &mail.desk, Shelf: shelved, Files: OSFiles{MIME: hs.mime}, Font: treetest.Font(t), Scale: float64(conf.Styling.Scale), Sheet: theme.Sheet, KeySym: treetest.KeySym,
			MIME: hs.mime, Fonts: htmlview.NewFonts(fontfiles.Installed{}, func() htmlview.Families { return htmlview.FamiliesOf(conf.General) }, log.New(hs.logged, "", 0)), OpenURI: hs.openURI, Zone: time.UTC, Now: func() time.Time { return now }, Log: log.New(hs.logged, "", 0), Memory: memory,
			Random: rand.NewChaCha8([32]byte{}),
		})
	})
	return hs
}

func (hs *harness) end() {
	hs.qmu.Lock()
	if !hs.stopped {
		hs.stopped = true
		close(hs.queue)
	}
	hs.qmu.Unlock()
	<-hs.drained
	hs.c.Close()
	hs.work.Wait()
	if err := hs.shelf.Close(); err != nil {
		hs.t.Error(err)
	}
}

func (hs *harness) Invoke(fn func()) {
	hs.started.Add(1)
	hs.enqueue(fn)
}

func (hs *harness) enqueue(fn func()) {
	hs.qmu.Lock()
	defer hs.qmu.Unlock()
	if !hs.stopped {
		hs.queue <- fn
	}
}

func (hs *harness) Spawn(fn func()) {
	hs.started.Add(1)
	hs.running.Add(1)
	hs.work.Go(func() {
		defer hs.running.Add(-1)
		fn()
	})
}

// After runs fn at once, as if the time passed, except an autosave,
// which waits for elapse, so a test sees a draft saved only where it
// lets the time for one pass.
func (hs *harness) After(d time.Duration, fn func()) func() {
	stopped := false
	run := func() {
		if !stopped {
			fn()
		}
	}
	if d == autosaveDelay {
		hs.autosaves = append(hs.autosaves, run)
	} else {
		hs.Invoke(run)
	}
	return func() { stopped = true }
}

// elapse lets the autosave delay pass.
func (hs *harness) elapse() {
	hs.do(func() {
		due := hs.autosaves
		hs.autosaves = nil
		for _, run := range due {
			run()
		}
	})
}

func (hs *harness) Focus(w widget.Widget) error {
	hs.Needs("Focus")
	hs.focus = w
	return nil
}

func (hs *harness) SetTitle(title string) {
	hs.Needs("SetTitle")
	hs.title = title
}

func (hs *harness) Toast(text string, undo func()) {
	hs.Needs("Toast")
	hs.toasts = append(hs.toasts, text)
	hs.undo = undo
}

func (hs *harness) Confirm(q apphost.Confirmation) {
	hs.Needs("Confirm")
	hs.asked = append(hs.asked, q)
}

func (hs *harness) Choose(title string, options []string, chose func(int)) {
	hs.Needs("Choose")
	hs.choice = &choice{title: title, options: options, chose: chose}
}

func (hs *harness) Shortcuts(title string, sections []widget.ShortcutSection) {
	hs.Needs("Shortcuts")
	hs.sheets = append(hs.sheets, shortcutSheet{title: title, sections: sections})
}

func (hs *harness) OpenFile(path string) {
	hs.Needs("OpenFile")
	hs.opened = append(hs.opened, path)
}

func (hs *harness) OpenSetting(s settingspage.Setting) {
	hs.Needs("OpenSetting")
	hs.settings = append(hs.settings, s)
}

func (hs *harness) BeginEvent(d calendarapi.Draft) {
	hs.Needs("BeginEvent")
	hs.events = append(hs.events, d)
}

func (hs *harness) BeginTodo(d calendarapi.TodoDraft) {
	hs.Needs("BeginTodo")
	hs.todos = append(hs.todos, d)
}

func (hs *harness) openURI(uri string) { hs.uris = append(hs.uris, uri) }

func (hs *harness) QuickLook(path string) {
	hs.Needs("QuickLook")
	hs.looked = append(hs.looked, path)
}

func (hs *harness) run(fn func()) {
	treetest.Loop.Lock()
	defer treetest.Loop.Unlock()
	fn()
}

func (hs *harness) flush() {
	done := make(chan struct{})
	hs.enqueue(func() { close(done) })
	<-done
}

func (hs *harness) settle() {
	hs.t.Helper()
	waittest.UntilSlow(hs.t, func() bool {
		started, idle := hs.started.Load(), hs.running.Load() == 0
		hs.flush()
		return idle && hs.started.Load() == started
	}, "the mail client to settle")
}

func (hs *harness) do(fn func()) {
	hs.run(fn)
	hs.settle()
}

func (hs *harness) start() {
	hs.Open()
	hs.do(hs.c.Start)
}

func (hs *harness) messageSubjects() []string {
	var out []string
	hs.run(func() {
		for _, r := range hs.c.messages.rows.All() {
			out = append(out, r.Subject)
		}
	})
	return out
}

// sideLabels are the rows of the sidebar as they read, a heading before the row
// it stands over.
func (hs *harness) sideLabels() []string {
	var out []string
	hs.run(func() {
		for _, r := range hs.c.side.List.Children() {
			out = append(out, strings.Join(treetest.Labels(r), " "))
		}
	})
	return out
}

// sideReads is what a screen reader hears of the sidebar; call it on the loop.
func (hs *harness) sideReads() []string {
	var out []string
	treetest.Walk(hs.c.side.List, func(w widget.Widget) {
		if n, ok := w.(interface{ AccessibleName() string }); ok && n.AccessibleName() != "" {
			out = append(out, n.AccessibleName())
		}
	})
	return out
}

func (hs *harness) pickMessage(t *testing.T, subject string) {
	t.Helper()
	hs.do(func() {
		at := slices.IndexFunc(hs.c.messages.rows.All(), func(r msgRow) bool { return r.Subject == subject })
		if at < 0 {
			t.Fatalf("no message %q among %d rows", subject, len(hs.c.messages.rows.All()))
		}
		hs.c.messages.choose(at)
	})
}

// showSidebar shows the folders sidebar as its key does.
func (hs *harness) showSidebar(t *testing.T) {
	t.Helper()
	hs.key(nil, xkb.KeyF9, 0)
	hs.run(func() {
		if !hs.c.panes.sidebarShows(hs.c.panes.showing()) {
			t.Fatal("F9 left the sidebar hidden")
		}
	})
}

func (hs *harness) pickSource(t *testing.T, s Source) {
	t.Helper()
	hs.do(func() {
		at := rowOf(hs.c.side.rows, s)
		if at < 0 {
			t.Fatalf("no sidebar row for %+v", s)
		}
		hs.c.side.List.Select(at)
	})
}

// layOut lays the window out as the frame after a change does; call it on the
// loop.
func (hs *harness) layOut() {
	size := hs.c.root.Bounds()
	if size.Empty() {
		size = render.Rect{W: windowWidth, H: windowHeight}
	}
	widget.ArrangeOwn(hs.c.Root(), render.Rect{W: size.W, H: size.H})
}

func (hs *harness) key(focus widget.Widget, sym xkb.Keysym, mods app.Mods) {
	hs.t.Helper()
	hs.do(func() {
		hs.layOut()
		r := &widget.Router{Root: hs.c.Root()}
		if focus != nil {
			if err := r.SetFocus(focus); err != nil {
				hs.t.Fatalf("focus %T: %v", focus, err)
			}
		}
		if a, ok := widget.KeyActionForSym(sym); ok {
			r.KeyAction(a, widget.Mods(mods))
		}
		hs.c.OnKey()(r, treetest.Code(sym), mods)
	})
}

// Linked finds the messages of the envelopes a test wrote.
func (f *fakeMail) Linked(_ context.Context, l mailapi.Link) (int64, error) {
	if err := f.record("Linked %s", l); err != nil {
		return 0, err
	}
	c := f.compose()
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.ContainsFunc(f.accounts, func(a mailapi.Account) bool { return a.ID == l.Account }) {
		return 0, mailapi.ErrNoSuchAccount
	}
	for id, env := range c.envelopes {
		if has, ok := env.Link(); ok && has == l {
			return id, nil
		}
	}
	return 0, mailapi.ErrNoSuchMessage
}

func (f *fakeMail) locate(id int64) (Source, int, bool) {
	for src, list := range f.lists {
		if at := slices.IndexFunc(list, func(m mailapi.Summary) bool { return m.ID == id }); at >= 0 {
			return src, at, true
		}
	}
	return Source{}, 0, false
}

// placed is list with the account and the folder of each message, as the service
// has them.
func (f *fakeMail) placed(list []mailapi.Summary) []mailapi.Summary {
	for i, m := range list {
		if src, _, ok := f.locate(m.ID); ok {
			list[i].Account, list[i].Folder = src.Account(), src.Folder()
		}
	}
	return list
}

func (f *fakeMail) eachID(ids []int64, fn func(src Source, at int)) error {
	for _, id := range ids {
		src, at, ok := f.locate(id)
		if !ok {
			return fmt.Errorf("message %d: %w", id, mailapi.ErrNoSuchMessage)
		}
		fn(src, at)
	}
	return nil
}

func (f *fakeMail) Find(ctx context.Context, terms string, only mailapi.Filter, at mailapi.Place, limit uint32) (mailapi.Found, error) {
	if err := ctx.Err(); err != nil {
		return mailapi.Found{}, err
	}
	if err := f.record("Find %s %d%s", terms, at.Before, filtered(only)); err != nil {
		return mailapi.Found{}, err
	}
	f.held()
	f.mu.Lock()
	defer f.mu.Unlock()
	next := mailapi.Place{Instead: f.meant[terms]}
	var all []mailapi.Summary
	for _, list := range f.lists {
		for _, m := range list {
			if strings.Contains(strings.ToLower(m.Subject), strings.ToLower(cmp.Or(next.Instead, terms))) && (at.Before == 0 || m.ID < at.Before) && passes(only, m) {
				all = append(all, m)
			}
		}
	}
	slices.SortFunc(all, func(a, b mailapi.Summary) int { return cmp.Compare(b.ID, a.ID) })
	all = f.placed(all[:min(len(all), int(limit))])
	if len(all) > 0 {
		next.Before = all[len(all)-1].ID
	}
	return mailapi.Found{Messages: all, Next: next}, nil
}

func (f *fakeMail) setFlag(ids []int64, flag mailapi.Flag, set bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.eachID(ids, func(src Source, at int) {
		m := &f.lists[src][at]
		m.Flags = withFlag(m.Flags, flag, set)
	})
}

func (f *fakeMail) held() {
	f.mu.Lock()
	hold := f.hold
	f.mu.Unlock()
	if hold != nil {
		<-hold
	}
}

func (f *fakeMail) MarkRead(_ context.Context, ids []int64, read bool) error {
	f.held()
	if err := f.record("MarkRead %v %t", ids, read); err != nil {
		return err
	}
	return f.setFlag(ids, mailapi.FlagSeen, read)
}

func (f *fakeMail) Flag(_ context.Context, ids []int64, flagged bool) error {
	if err := f.record("Flag %v %t", ids, flagged); err != nil {
		return err
	}
	return f.setFlag(ids, mailapi.FlagFlagged, flagged)
}

func (f *fakeMail) move(ids []int64, dest func(account string) (string, bool)) ([]mailapi.Moved, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []mailapi.Moved
	for _, id := range ids {
		src, at, ok := f.locate(id)
		if !ok {
			return nil, fmt.Errorf("message %d: %w", id, mailapi.ErrNoSuchMessage)
		}
		to, ok := dest(src.Account())
		if !ok {
			return nil, fmt.Errorf("account %s has no such folder", src.Account())
		}
		if to == src.Folder() {
			continue
		}
		m := f.lists[src][at]
		f.lists[src] = slices.Delete(f.lists[src], at, at+1)
		m.ID += 1000
		f.lists[FolderOf(src.Account(), to)] = append(f.lists[FolderOf(src.Account(), to)], m)
		out = append(out, mailapi.Moved{ID: m.ID, From: src.Folder()})
	}
	return out, nil
}

func (f *fakeMail) Move(_ context.Context, ids []int64, folder string) ([]mailapi.Moved, error) {
	if err := f.record("Move %v %s", ids, folder); err != nil {
		return nil, err
	}
	return f.move(ids, func(string) (string, bool) { return folder, true })
}

func (f *fakeMail) MoveTo(_ context.Context, ids []int64, role mailapi.Role) ([]mailapi.Moved, error) {
	f.held()
	if err := f.record("MoveTo %v %s", ids, role); err != nil {
		return nil, err
	}
	return f.move(ids, func(account string) (string, bool) {
		at := slices.IndexFunc(f.folders[account], func(fo mailapi.Folder) bool { return fo.Role == role })
		if at < 0 {
			return "", false
		}
		return f.folders[account][at].Name, true
	})
}

func (f *fakeMail) Delete(_ context.Context, ids []int64) error {
	f.held()
	if err := f.record("Delete %v", ids); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, id := range ids {
		if src, at, ok := f.locate(id); ok {
			f.lists[src] = slices.Delete(f.lists[src], at, at+1)
		}
	}
	return nil
}

func (f *fakeMail) Source(_ context.Context, id int64) (*os.File, error) {
	if err := f.record("Source %d", id); err != nil {
		return nil, err
	}
	f.mu.Lock()
	s, ok := f.shown[id]
	f.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("source of message %d: %w", id, mailapi.ErrNoSuchMessage)
	}
	return f.file("source.eml", s.raw)
}
