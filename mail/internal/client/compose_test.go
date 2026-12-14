package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
)

type sentFile struct {
	name, media, data string
}

type sentDraft struct {
	mailapi.Draft
	files []sentFile
}

type composeMail struct {
	identities []mailapi.Identity
	envelopes  map[int64]mailapi.Envelope
	bodies     map[int64]mailapi.Body
	drafts     map[int64]mailapi.Resumed
	sent       []sentDraft
	saved      []sentDraft
	nextDraft  int64
	sendErr    error
}

func (f *fakeMail) compose() *composeMail {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.composing == nil {
		f.composing = &composeMail{envelopes: map[int64]mailapi.Envelope{}, bodies: map[int64]mailapi.Body{}, drafts: map[int64]mailapi.Resumed{}, nextDraft: 900}
	}
	return f.composing
}

func (f *fakeMail) Identities(context.Context) ([]mailapi.Identity, error) {
	if err := f.record("Identities"); err != nil {
		return nil, err
	}
	c := f.compose()
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(c.identities), nil
}

func (f *fakeMail) Body(_ context.Context, id int64) (mailapi.Body, error) {
	if err := f.record("Body %d", id); err != nil {
		return mailapi.Body{}, err
	}
	c := f.compose()
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := c.bodies[id]
	if !ok {
		return mailapi.Body{}, fmt.Errorf("no body %d", id)
	}
	return b, nil
}

func readFiles(d mailapi.Draft) ([]sentFile, error) {
	out := make([]sentFile, len(d.Files))
	for i, file := range d.Files {
		f := os.NewFile(uintptr(file.Data), file.Name)
		data, err := io.ReadAll(f)
		if err != nil {
			return nil, err
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		out[i] = sentFile{name: file.Name, media: file.Type, data: string(data)}
	}
	return out, nil
}

func (f *fakeMail) Send(_ context.Context, d mailapi.Draft) ([]string, error) {
	if err := f.record("Send %s", d.Subject); err != nil {
		return nil, err
	}
	files, err := readFiles(d)
	if err != nil {
		return nil, err
	}
	c := f.compose()
	f.mu.Lock()
	defer f.mu.Unlock()
	if c.sendErr != nil {
		return nil, c.sendErr
	}
	c.sent = append(c.sent, sentDraft{Draft: d, files: files})
	return []string{}, nil
}

func (f *fakeMail) SaveDraft(_ context.Context, d mailapi.Draft) (mailapi.Saved, error) {
	if err := f.record("SaveDraft %s %d", d.Subject, d.Replaces); err != nil {
		return mailapi.Saved{}, err
	}
	files, err := readFiles(d)
	if err != nil {
		return mailapi.Saved{}, err
	}
	c := f.compose()
	f.mu.Lock()
	defer f.mu.Unlock()
	c.saved = append(c.saved, sentDraft{Draft: d, files: files})
	c.nextDraft++
	saved := mailapi.Saved{ID: c.nextDraft, Problems: []string{}}
	for i := range len(d.Parts) + len(d.Files) {
		saved.Parts = append(saved.Parts, mailapi.Part{Message: c.nextDraft, Part: strconv.Itoa(i + 2)})
	}
	return saved, nil
}

func (f *fakeMail) Draft(_ context.Context, id int64) (mailapi.Resumed, error) {
	if err := f.record("Draft %d", id); err != nil {
		return mailapi.Resumed{}, err
	}
	c := f.compose()
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := c.drafts[id]
	if !ok {
		return mailapi.Resumed{}, fmt.Errorf("no draft %d", id)
	}
	return r, nil
}

type fakeWindow struct {
	spec   WindowSpec
	focus  widget.Widget
	title  string
	toasts []string
	asked  []Confirmation
	choose func(paths []string)
	closed bool
}

func (w *fakeWindow) Focus(target widget.Widget) error {
	w.focus = target
	return nil
}

func (w *fakeWindow) SetTitle(title string) { w.title = title }

func (w *fakeWindow) Toast(text string) { w.toasts = append(w.toasts, text) }

func (w *fakeWindow) Confirm(q Confirmation) { w.asked = append(w.asked, q) }

func (w *fakeWindow) ChooseFiles(_ string, chose func(paths []string)) { w.choose = chose }

func (w *fakeWindow) Close() {
	w.closed = true
	w.spec.Closed()
}

func (hs *harness) OpenWindow(spec WindowSpec) (ChildWindow, error) {
	w := &fakeWindow{spec: spec, title: spec.Title}
	hs.windows = append(hs.windows, w)
	return w, nil
}

type composeView struct {
	root    widget.Widget
	from    *widget.Dropdown
	to, cc  *widget.Entry
	bcc     *widget.Entry
	subject *widget.Entry
	text    *widget.TextArea
}

func (hs *harness) window(t *testing.T) (*fakeWindow, composeView) {
	t.Helper()
	if len(hs.windows) == 0 {
		t.Fatalf("no compose window opened; toasts %q", hs.toasts)
	}
	w := hs.windows[len(hs.windows)-1]
	var v composeView
	hs.run(func() {
		entries := treetest.All[*widget.Entry](w.spec.Root)
		if len(entries) != 4 {
			t.Fatalf("%d entries in the compose window", len(entries))
		}
		v = composeView{root: w.spec.Root, from: treetest.First[*widget.Dropdown](t, w.spec.Root), to: entries[0], cc: entries[1], bcc: entries[2], subject: entries[3], text: treetest.First[*widget.TextArea](t, w.spec.Root)}
	})
	return w, v
}

func (v composeView) choose(i int) {
	v.from.SetSelected(i)
	v.from.OnSelect(i)
}

func (hs *harness) attachedNames(v composeView) []string {
	var out []string
	hs.run(func() {
		for _, b := range treetest.WithClass(v.root, "mail-compose-attachments") {
			out = append(out, treetest.Labels(b)...)
		}
	})
	return out
}

func (hs *harness) composeKey(w *fakeWindow, sym xkb.Keysym, mods app.Mods) {
	hs.t.Helper()
	hs.do(func() { w.spec.OnKey(&widget.Router{Root: w.spec.Root}, treetest.Code(sym), mods) })
}

var (
	work  = mailapi.Identity{Account: "work", Name: "Ada", Address: "ada@work.example", Signature: "Ada\nAnalyst"}
	lists = mailapi.Identity{Account: "work", Name: "Ada (Lists)", Address: "lists@work.example", Signature: "The list"}
	home  = mailapi.Identity{Account: "home", Name: "Ada", Address: "ada@home.example"}
)

func composingMail(t *testing.T) *fakeMail {
	f := twoAccounts(t)
	c := f.compose()
	c.identities = []mailapi.Identity{work, lists, home}
	c.envelopes[3] = mailapi.Envelope{
		ID: 3, Account: "work", Folder: mailapi.Inbox, Date: now.Unix(), Subject: "Re: Compilers",
		From:    mailapi.Address{Name: "Grace", Addr: "grace@navy.example"},
		To:      []mailapi.Address{{Name: "Ada", Addr: "lists@work.example"}, {Addr: "alan@example.net"}},
		Cc:      []mailapi.Address{{Addr: "ada@work.example"}, {Addr: "linus@kernel.example"}},
		ReplyTo: []mailapi.Address{},
	}
	c.bodies[3] = mailapi.Body{Text: "Will it run?\r\n> earlier\r\n\r\nGrace\r\n", Attachments: []mailapi.Attachment{{Part: "2", Type: "application/pdf", Name: "notes.pdf", Size: 9}}}
	return f
}

func (f *fakeMail) Envelope(_ context.Context, id int64) (mailapi.Envelope, error) {
	if err := f.record("Envelope %d", id); err != nil {
		return mailapi.Envelope{}, err
	}
	c := f.compose()
	f.mu.Lock()
	defer f.mu.Unlock()
	if env, ok := c.envelopes[id]; ok {
		return env, nil
	}
	src, at, ok := f.locate(id)
	if !ok {
		return mailapi.Envelope{}, dbus.Error{Name: mailapi.ErrNoSuchMessage, Body: []any{"gone"}}
	}
	m := f.lists[src][at]
	return mailapi.Envelope{ID: id, Account: src.Account(), Folder: src.Folder(), Subject: m.Subject}, nil
}

func (hs *harness) showMessage(t *testing.T, subject string) {
	t.Helper()
	hs.pickMessage(t, subject)
	var current int64
	hs.run(func() { current = hs.c.reader.current })
	if current == 0 {
		t.Fatalf("no message shown after picking %q", subject)
	}
}

func fields(hs *harness, m composeView) (from, to, cc, bcc, subject, text string) {
	hs.run(func() {
		from = m.from.Selection()
		to, cc, bcc, subject, text = m.to.Text(), m.cc.Text(), m.bcc.Text(), m.subject.Text(), m.text.Text()
	})
	return
}

func TestANewMessageStartsFromTheFirstIdentityWithItsSignatureAndIsSent(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	w, m := hs.window(t)
	from, to, _, _, subject, text := fields(hs, m)
	if from != identityLabel(work) || to != "" || subject != "" || text != "\n-- \nAda\nAnalyst\n" {
		t.Fatalf("a new message: from %q to %q subject %q text %q", from, to, subject, text)
	}
	if w.focus != widget.Widget(m.to) || w.title != locale.T().Get("mail-compose-title") {
		t.Fatalf("focus %T, title %q", w.focus, w.title)
	}
	hs.do(func() {
		m.to.SetText("Grace <grace@navy.example>, alan@example.net")
		m.subject.SetText("Engines")
		m.text.SetText("They run.\n" + m.text.Text())
	})
	if w.title != "Engines" {
		t.Errorf("the window's title %q follows not the subject", w.title)
	}
	hs.composeKey(w, xkb.KeyReturn, app.ModCtrl)
	sent := hs.mail.compose().sent
	if len(sent) != 1 {
		t.Fatalf("sent %d messages; window toasts %q", len(sent), w.toasts)
	}
	d := sent[0].Draft
	if d.Account != "work" || d.From != work.Address || !slices.Equal(d.To, []mailapi.Address{{Name: "Grace", Addr: "grace@navy.example"}, {Addr: "alan@example.net"}}) ||
		d.Subject != "Engines" || d.Text != "They run.\n\n-- \nAda\nAnalyst\n" || d.Reply != 0 || d.Replaces != 0 {
		t.Fatalf("sent %+v", d)
	}
	if !w.closed || hs.toasts[len(hs.toasts)-1] != locale.T().Get("mail-compose-sent") {
		t.Fatalf("closed %t, toasts %q", w.closed, hs.toasts)
	}
}

func TestWhatCannotBeSentStaysOpenWithWhy(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	w, m := hs.window(t)
	hs.composeKey(w, xkb.KeyReturn, app.ModCtrl)
	if got := w.toasts; len(got) != 1 || got[0] != locale.T().Get("mail-compose-no-recipient") || w.focus != widget.Widget(m.to) {
		t.Fatalf("sending to nobody: toasts %q, focus %T", got, w.focus)
	}
	hs.do(func() { m.cc.SetText("grace@navy.example, not an address") })
	hs.composeKey(w, xkb.KeyReturn, app.ModCtrl)
	want := locale.T().Get("mail-compose-bad-address", i18n.Str("field", locale.T().Get("mail-field-cc")))
	if got := w.toasts[len(w.toasts)-1]; got != want || w.focus != widget.Widget(m.cc) {
		t.Fatalf("a bad Cc: toast %q, want %q, focus %T", got, want, w.focus)
	}
	hs.do(func() { m.cc.SetText("grace@navy.example") })
	hs.mail.set(func() { hs.mail.composing.sendErr = errors.New("the server refused the login") })
	hs.composeKey(w, xkb.KeyReturn, app.ModCtrl)
	if got := w.toasts[len(w.toasts)-1]; got != locale.T().Get("mail-compose-send-failed") || w.closed {
		t.Fatalf("a refused send: toast %q, closed %t", got, w.closed)
	}
	if len(hs.mail.called("Send")) != 1 {
		t.Fatalf("send calls %v", hs.mail.called("Send"))
	}
}

func TestAReplyGoesToTheSenderQuotedFromTheIdentityItWasAddressedTo(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.showMessage(t, "Re: Compilers")
	hs.key(nil, 'r', app.ModCtrl)
	w, m := hs.window(t)
	from, to, cc, _, subject, text := fields(hs, m)
	wantText := "\n\n" + attribution(hs.mail.composing.envelopes[3], hs.c.cfg.Zone) + "\n> Will it run?\n>> earlier\n>\n> Grace\n\n-- \nThe list\n"
	if from != identityLabel(lists) || to != "Grace <grace@navy.example>" || cc != "" || subject != "Re: Compilers" || text != wantText {
		t.Fatalf("reply: from %q to %q cc %q subject %q text %q, want text %q", from, to, cc, subject, text, wantText)
	}
	if w.focus != widget.Widget(m.text) {
		t.Fatalf("a reply's focus %T, want the text", w.focus)
	}
	hs.composeKey(w, xkb.KeyReturn, app.ModCtrl)
	if sent := hs.mail.compose().sent; len(sent) != 1 || sent[0].Reply != 3 || sent[0].From != lists.Address {
		t.Fatalf("sent %+v", sent)
	}
}

func TestReplyAllAddsEveryoneButMe(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.showMessage(t, "Re: Compilers")
	hs.key(nil, 'r', app.ModCtrl|app.ModShift)
	_, m := hs.window(t)
	_, to, cc, _, _, _ := fields(hs, m)
	if to != "Grace <grace@navy.example>" || cc != "alan@example.net, linus@kernel.example" {
		t.Fatalf("reply all: to %q cc %q", to, cc)
	}
}

func TestAForwardCarriesTheTextAndTheAttachments(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.showMessage(t, "Re: Compilers")
	hs.key(nil, 'l', app.ModCtrl)
	w, m := hs.window(t)
	_, to, _, _, subject, text := fields(hs, m)
	if to != "" || subject != "Fwd: Re: Compilers" || !strings.Contains(text, locale.T().Get("mail-forward-header")) || !strings.Contains(text, "Will it run?\n> earlier") {
		t.Fatalf("forward: to %q subject %q text %q", to, subject, text)
	}
	if got := hs.attachedNames(m); len(got) != 1 || !strings.HasPrefix(got[0], "notes.pdf (") {
		t.Fatalf("forwarded attachments %q", got)
	}
	hs.do(func() { m.to.SetText("alan@example.net") })
	hs.composeKey(w, xkb.KeyReturn, app.ModCtrl)
	if sent := hs.mail.compose().sent; len(sent) != 1 || !slices.Equal(sent[0].Parts, []mailapi.Part{{Message: 3, Part: "2"}}) || sent[0].Reply != 0 {
		t.Fatalf("sent %+v", sent)
	}
}

func TestChangingTheIdentitySwapsTheSignature(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	_, m := hs.window(t)
	hs.do(func() {
		m.text.SetText("Hello\n" + m.text.Text())
		m.choose(1)
	})
	if _, _, _, _, _, text := fields(hs, m); text != "Hello\n\n-- \nThe list\n" {
		t.Fatalf("after choosing the list identity: %q", text)
	}
	hs.do(func() { m.choose(2) })
	if from, _, _, _, _, text := fields(hs, m); from != identityLabel(home) || text != "Hello\n" {
		t.Fatalf("after choosing an identity without a signature: from %q text %q", from, text)
	}
}

func TestAttachedFilesGoOutWithTheirNamesTypesAndBytes(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	w, m := hs.window(t)
	hs.composeKey(w, 'a', app.ModCtrl|app.ModShift)
	if w.choose == nil {
		t.Fatal("Ctrl+Shift+A chose no file")
	}
	path := filepath.Join(t.TempDir(), "plan.txt")
	if err := os.WriteFile(path, []byte("the plan\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	hs.do(func() { w.choose([]string{path}) })
	if got := hs.attachedNames(m); len(got) != 1 || !strings.HasPrefix(got[0], "plan.txt (") {
		t.Fatalf("attached %q", got)
	}
	hs.do(func() { w.choose([]string{filepath.Join(t.TempDir(), "gone")}) })
	if got := hs.attachedNames(m); len(got) != 1 || w.toasts[len(w.toasts)-1] != locale.T().Get("mail-compose-attach-failed") {
		t.Fatalf("attaching a missing file: %q, toasts %q", got, w.toasts)
	}
	hs.do(func() { m.to.SetText("grace@navy.example") })
	hs.composeKey(w, xkb.KeyReturn, app.ModCtrl)
	sent := hs.mail.compose().sent
	if len(sent) != 1 || len(sent[0].files) != 1 || sent[0].files[0] != (sentFile{name: "plan.txt", media: "text/plain", data: "the plan\n"}) {
		t.Fatalf("sent %+v", sent)
	}
}

type unopenable struct{}

func (unopenable) Inspect(string) (LocalFile, error) {
	return LocalFile{Size: 3, Media: "text/plain"}, nil
}

func (unopenable) Open(path string) (*os.File, error) {
	return nil, fmt.Errorf("open %s: %w", path, os.ErrNotExist)
}

func TestAFileThatCannotBeOpenedIsNotSentAndTheMessageStaysOpen(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.do(func() { hs.c.cfg.Files = unopenable{} })
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	w, m := hs.window(t)
	hs.composeKey(w, 'a', app.ModCtrl|app.ModShift)
	hs.do(func() { w.choose([]string{"/picked/plan.txt"}) })
	if got := hs.attachedNames(m); len(got) != 1 || !strings.HasPrefix(got[0], "plan.txt (") {
		t.Fatalf("attached %q", got)
	}
	hs.do(func() { m.to.SetText("grace@navy.example") })
	hs.composeKey(w, xkb.KeyReturn, app.ModCtrl)
	if sent := hs.mail.compose().sent; len(sent) != 0 || w.closed || w.toasts[len(w.toasts)-1] != locale.T().Get("mail-compose-send-failed") {
		t.Fatalf("sent %+v, closed %t, toasts %q", sent, w.closed, w.toasts)
	}
}

func TestADraftIsSavedResumedAndReplacedEachTime(t *testing.T) {
	f := composingMail(t)
	f.folders["work"] = append(f.folders["work"], mailapi.Folder{Name: "Drafts", Role: "drafts"})
	f.lists[FolderOf("work", "Drafts")] = []mailapi.Summary{summary(7, 70, 1, "Ada", "Half a thought", "seen", "draft")}
	f.compose().drafts[7] = mailapi.Resumed{
		Draft: mailapi.Draft{
			Account: "work", From: "Lists@work.example", To: []mailapi.Address{{Addr: "grace@navy.example"}}, Bcc: []mailapi.Address{{Addr: "alan@example.net"}},
			Subject: "Half a thought", Text: "So far\r\n", Replaces: 7, Parts: []mailapi.Part{{Message: 7, Part: "2"}},
		},
		Attachments: []mailapi.Attachment{{Part: "2", Name: "notes.txt", Size: 4}},
	}
	hs := newHarness(t, f)
	hs.start()
	hs.pickSource(t, FolderOf("work", "Drafts"))
	hs.do(func() { hs.c.messages.activated(0) })
	w, m := hs.window(t)
	from, to, _, bcc, subject, text := fields(hs, m)
	if from != identityLabel(lists) || to != "grace@navy.example" || bcc != "alan@example.net" || subject != "Half a thought" || text != "So far\n" {
		t.Fatalf("resumed: from %q to %q bcc %q subject %q text %q", from, to, bcc, subject, text)
	}
	if got := hs.attachedNames(m); len(got) != 1 || !strings.HasPrefix(got[0], "notes.txt (") {
		t.Fatalf("resumed attachments %q", got)
	}
	path := filepath.Join(t.TempDir(), "more.txt")
	if err := os.WriteFile(path, []byte("more"), 0o600); err != nil {
		t.Fatal(err)
	}
	hs.composeKey(w, 'a', app.ModCtrl|app.ModShift)
	hs.do(func() { w.choose([]string{path}) })
	hs.composeKey(w, 's', app.ModCtrl)
	hs.composeKey(w, 's', app.ModCtrl)
	if got := hs.mail.called("SaveDraft"); !slices.Equal(got, []string{"SaveDraft Half a thought 7", "SaveDraft Half a thought 901"}) {
		t.Fatalf("saves %v", got)
	}
	saved := hs.mail.compose().saved
	if len(saved[0].files) != 1 || !slices.Equal(saved[0].Parts, []mailapi.Part{{Message: 7, Part: "2"}}) {
		t.Fatalf("the first save %+v", saved[0])
	}
	if len(saved[1].files) != 0 || !slices.Equal(saved[1].Parts, []mailapi.Part{{Message: 901, Part: "2"}, {Message: 901, Part: "3"}}) {
		t.Fatalf("the second save carries %d files and the parts %+v", len(saved[1].files), saved[1].Parts)
	}
	if w.closed || w.toasts[len(w.toasts)-1] != locale.T().Get("mail-compose-saved") {
		t.Fatalf("closed %t toasts %q", w.closed, w.toasts)
	}
	hs.composeKey(w, xkb.KeyEscape, 0)
	if !w.closed || len(w.asked) != 0 {
		t.Fatalf("closing a saved draft: closed %t, asked %d", w.closed, len(w.asked))
	}
}

func (hs *harness) status(v composeView) string {
	var out []string
	hs.run(func() {
		for _, l := range treetest.WithClass(v.root, "mail-compose-status") {
			out = append(out, treetest.Labels(l)...)
		}
	})
	return strings.Join(out, "")
}

func TestAMessageSavesItselfAfterAnEditAndOnlyThen(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	_, m := hs.window(t)
	hs.elapse()
	if got := hs.mail.called("SaveDraft"); len(got) != 0 {
		t.Fatalf("an untouched message saved %v", got)
	}
	hs.do(func() { m.subject.SetText("Engines") })
	if got := hs.mail.called("SaveDraft"); len(got) != 0 {
		t.Fatalf("an edit saved %v before the autosave delay passed", got)
	}
	hs.elapse()
	hs.elapse()
	hs.do(func() { m.text.SetText("They run.") })
	hs.elapse()
	if got := hs.mail.called("SaveDraft"); !slices.Equal(got, []string{"SaveDraft Engines 0", "SaveDraft Engines 901"}) {
		t.Fatalf("saves %v, want one per edit, the second replacing the first's draft", got)
	}
	if got := hs.status(m); got != locale.T().Get("mail-compose-saved") {
		t.Errorf("the status says %q, want the draft saved", got)
	}
}

func TestClosingAChangedMessageSavesItFirst(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	w, m := hs.window(t)
	hs.do(func() { m.subject.SetText("x") })
	hs.composeKey(w, 'w', app.ModCtrl)
	if !w.closed || len(w.asked) != 0 {
		t.Fatalf("Ctrl+W on a changed message: closed %t, asked %d", w.closed, len(w.asked))
	}
	if got := hs.mail.called("SaveDraft"); !slices.Equal(got, []string{"SaveDraft x 0"}) {
		t.Fatalf("closing saved %v, want the draft", got)
	}
}

func TestAMessageWithAnUnreadableAddressIsNotSavedAndClosingItAsks(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	w, m := hs.window(t)
	hs.do(func() { m.to.SetText("grace@navy.example, not an address") })
	hs.elapse()
	if got := hs.mail.called("SaveDraft"); len(got) != 0 || len(w.toasts) != 0 {
		t.Fatalf("a half-typed address saved %v and toasted %q", got, w.toasts)
	}
	var allowed bool
	hs.run(func() { allowed = w.spec.Closing() })
	if allowed || len(w.asked) != 1 {
		t.Fatalf("closing it: allowed %t, asked %d", allowed, len(w.asked))
	}
	hs.do(w.asked[0].Yes)
	if !w.closed || len(hs.mail.called("SaveDraft"))+len(hs.mail.called("Delete")) != 0 {
		t.Fatalf("discarding it: closed %t, calls %v", w.closed, hs.mail.calls)
	}
}

func TestDiscardingAMessageDeletesItsDraft(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	w, m := hs.window(t)
	hs.do(func() { m.subject.SetText("Never mind") })
	hs.elapse()
	hs.do(func() { treetest.Button(t, m.root, locale.T().Get("mail-compose-discard")).OnClick() })
	if len(w.asked) != 1 || w.closed {
		t.Fatalf("discard: asked %d, closed %t", len(w.asked), w.closed)
	}
	hs.do(w.asked[0].Yes)
	if !w.closed || !slices.Equal(hs.mail.called("Delete"), []string{"Delete [901]"}) {
		t.Fatalf("discarding: closed %t, deleted %v", w.closed, hs.mail.called("Delete"))
	}
}

func TestWithoutAnAccountNoMessageCanBeWritten(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	if len(hs.windows) != 0 || hs.toasts[len(hs.toasts)-1] != locale.T().Get("mail-compose-no-account") {
		t.Fatalf("windows %d, toasts %q", len(hs.windows), hs.toasts)
	}
	if got := hs.logged.String(); got != "mail: compose: "+errNoIdentity.Error()+"\n" {
		t.Fatalf("logged %q, want why no message can be written", got)
	}
	hs.key(nil, 'r', app.ModCtrl)
	if len(hs.mail.called("Envelope")) != 0 {
		t.Fatalf("a reply with no message shown fetched %v", hs.mail.called("Envelope"))
	}
}

func TestAMailtoSeedsTheMessage(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	m, err := mailto.Parse("mailto:grace@navy.example?cc=alan@example.net&subject=Engines&body=Hi%0A")
	if err != nil {
		t.Fatal(err)
	}
	hs.do(func() { Compose(hs.c.cfg, NewMessage(m), func(string) {}) })
	w, c := hs.window(t)
	if w.focus != widget.Widget(c.text) {
		t.Fatalf("a message with its recipient starts in %T, not the text", w.focus)
	}
	_, to, cc, _, subject, text := fields(hs, c)
	if to != "grace@navy.example" || cc != "alan@example.net" || subject != "Engines" || text != "Hi\n\n-- \nAda\nAnalyst\n" {
		t.Fatalf("from a mailto: to %q cc %q subject %q text %q", to, cc, subject, text)
	}
}

func (f *fakeMail) Addresses(_ context.Context, terms string, limit uint32) ([]mailapi.Address, error) {
	if err := f.record("Addresses %s", terms); err != nil {
		return nil, err
	}
	var out []mailapi.Address
	for _, a := range []mailapi.Address{{Name: "Grace Hopper", Addr: "grace@navy.example"}, {Name: "Greta", Addr: "greta@example.org"}} {
		if strings.HasPrefix(strings.ToLower(a.Name), strings.ToLower(terms)) && len(out) < int(limit) {
			out = append(out, a)
		}
	}
	return out, nil
}

func TestARecipientCompletesFromTheStoresAddresses(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	_, m := hs.window(t)
	hs.do(func() { m.to.SetText("alan@example.net, gr") })
	var got []string
	hs.do(func() { got = m.to.Completion(m.to.Text()) })
	if want := []string{"alan@example.net, Grace Hopper <grace@navy.example>", "alan@example.net, Greta <greta@example.org>"}; !slices.Equal(got, want) {
		t.Fatalf("completions %q, want %q", got, want)
	}
	hs.do(func() { m.cc.SetText("zed") })
	hs.do(func() { got = m.cc.Completion(m.cc.Text()) })
	if len(got) != 0 {
		t.Fatalf("an address the store lacks completed to %q", got)
	}
	if got := m.bcc.Completion(" , "); got != nil {
		t.Fatalf("no term completed to %q", got)
	}
}
