package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/contactstest"
	"github.com/stubbedev/lys/contacts/personcard"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/mail/answer"
	"github.com/stubbedev/lys/mail/compose"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/mail/recipients"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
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
		data, err := readBorrowed(file)
		if err != nil {
			return nil, err
		}
		out[i] = sentFile{name: file.Name, media: file.Type, data: string(data)}
	}
	return out, nil
}

func readBorrowed(file mailapi.DraftFile) ([]byte, error) {
	fd, err := unix.Dup(int(file.Data))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", file.Name, err)
	}
	f := os.NewFile(uintptr(fd), file.Name)
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.NewSectionReader(f, 0, math.MaxInt64))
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
	for i, p := range d.Parts {
		saved.Parts[i].ContentID = p.ContentID
	}
	for i, f := range d.Files {
		saved.Parts[len(d.Parts)+i].ContentID = f.ContentID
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

func (hs *harness) ChooseFiles(_ string, chose func(paths []string)) {
	hs.Needs("ChooseFiles")
	hs.chose = chose
}

func (hs *harness) CloseWindow() {
	hs.Needs("CloseWindow")
	hs.windowClosed = true
}

func (hs *harness) Copy(content transfer.Content) error {
	hs.Needs("Copy")
	if hs.copyFails != nil {
		return hs.copyFails
	}
	hs.copied = append(hs.copied, content)
	return nil
}

// shownPopover is a popover the client opened.
type shownPopover struct {
	anchor  widget.Boundser
	content widget.Widget
	closed  bool
}

func (hs *harness) Popover(anchor widget.Boundser, content widget.Widget, closed func()) (func(), error) {
	hs.Needs("Popover")
	p := &shownPopover{anchor: anchor, content: content}
	hs.popovers = append(hs.popovers, p)
	return func() {
		if !p.closed {
			p.closed = true
			closed()
		}
	}, nil
}

// popover is the popover open, nil for none.
func (hs *harness) popover() *shownPopover {
	for _, p := range slices.Backward(hs.popovers) {
		if !p.closed {
			return p
		}
	}
	return nil
}

type composeView struct {
	root    widget.Widget
	from    *widget.Dropdown
	to, cc  *recipients.Field
	bcc     *recipients.Field
	subject *widget.Entry
	text    *widget.BlockEditor
	pane    *widget.Scroll
	heading *widget.Label
}

// composing is the message being written, in its pane beside the
// reader.
func (hs *harness) composing(t *testing.T) composeView {
	t.Helper()
	var v composeView
	hs.run(func() {
		m := hs.c.composer
		if m == nil {
			t.Fatalf("no message is being written; toasts %q", hs.toasts)
		}
		if !treetest.Contains(hs.c.Root(), m.root) {
			t.Fatal("the message being written is not in the window")
		}
		v = composeView{root: m.root, from: m.from, to: m.to, cc: m.cc.field, bcc: m.bcc.field, subject: m.subject, text: m.text, pane: m.textPane.Scroll, heading: m.heading}
	})
	return v
}

// closed reports the pane of v gone from the window.
func (hs *harness) closed(v composeView) bool {
	var gone bool
	hs.run(func() { gone = !treetest.Contains(hs.c.Root(), v.root) })
	return gone
}

func (hs *harness) heading(v composeView) string {
	var text string
	hs.run(func() { text = v.heading.Text() })
	return text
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

func (hs *harness) composeKey(v composeView, sym xkb.Keysym, mods app.Mods) {
	hs.t.Helper()
	hs.key(v.text, sym, mods)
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
		ID: 3, Account: "work", Folder: mailapi.Inbox, MessageID: "compilers@navy.example", Date: now.Unix(), Subject: "Re: Compilers",
		From:    mailapi.Address{Name: "Grace", Addr: "grace@navy.example"},
		To:      []mailapi.Address{{Name: "Ada", Addr: "lists@work.example"}, {Addr: "alan@example.net"}},
		Cc:      []mailapi.Address{{Addr: "ada@work.example"}, {Addr: "linus@kernel.example"}},
		ReplyTo: []mailapi.Address{},
	}
	c.bodies[3] = mailapi.Body{Text: "Will it run?\r\n> earlier\r\n\r\nGrace\r\n", Attachments: []mailapi.Attachment{{Part: "2", Type: mediatype.PDF, Name: "notes.pdf", Size: 9}}}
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
		return mailapi.Envelope{}, mailapi.ErrNoSuchMessage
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
	m := hs.composing(t)
	from, to, _, _, subject, text := fields(hs, m)
	if from != identityLabel(work) || to != "" || subject != "" || text != "\n-- \nAda\nAnalyst\n" {
		t.Fatalf("a new message: from %q to %q subject %q text %q", from, to, subject, text)
	}
	if hs.focus != widget.Widget(m.to.Input) || hs.heading(m) != locale.T().Get("mail-compose-title") {
		t.Fatalf("focus %T, title %q", hs.focus, hs.heading(m))
	}
	hs.do(func() {
		m.to.Input.SetText("Grace <grace@navy.example>, alan@example.net")
		m.subject.SetText("Engines")
		m.text.SetText("They run.\n" + m.text.Text())
	})
	if hs.heading(m) != "Engines" {
		t.Errorf("the window's title %q follows not the subject", hs.heading(m))
	}
	hs.composeKey(m, xkb.KeyReturn, app.ModCtrl)
	sent := hs.mail.compose().sent
	if len(sent) != 1 {
		t.Fatalf("sent %d messages; window toasts %q", len(sent), hs.toasts)
	}
	d := sent[0].Draft
	if d.Account != "work" || d.From != work.Address || !slices.Equal(d.To, []mailapi.Address{{Name: "Grace", Addr: "grace@navy.example"}, {Addr: "alan@example.net"}}) ||
		d.Subject != "Engines" || d.Text != "They run.\n\n-- \nAda\nAnalyst\n" || d.Reply != 0 || d.Replaces != 0 {
		t.Fatalf("sent %+v", d)
	}
	if !hs.closed(m) || hs.toasts[len(hs.toasts)-1] != locale.T().Get("mail-compose-sent") {
		t.Fatalf("closed %t, toasts %q", hs.closed(m), hs.toasts)
	}
}

func TestWhatCannotBeSentStaysOpenWithWhy(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	m := hs.composing(t)
	hs.composeKey(m, xkb.KeyReturn, app.ModCtrl)
	if got := hs.toasts; len(got) != 1 || got[0] != locale.T().Get("mail-compose-no-recipient") || hs.focus != widget.Widget(m.to.Input) {
		t.Fatalf("sending to nobody: toasts %q, focus %T", got, hs.focus)
	}
	hs.do(func() { m.cc.Input.SetText("grace@navy.example, not an address") })
	hs.composeKey(m, xkb.KeyReturn, app.ModCtrl)
	want := locale.T().Get("mail-compose-bad-address", i18n.Str("field", locale.T().Get("mail-field-cc")))
	if got := hs.toasts[len(hs.toasts)-1]; got != want || hs.focus != widget.Widget(m.cc.Input) {
		t.Fatalf("a bad Cc: toast %q, want %q, focus %T", got, want, hs.focus)
	}
	hs.do(func() { m.cc.Input.SetText("grace@navy.example") })
	hs.mail.set(func() { hs.mail.composing.sendErr = errors.New("the server refused the login") })
	hs.composeKey(m, xkb.KeyReturn, app.ModCtrl)
	if got := hs.toasts[len(hs.toasts)-1]; got != locale.T().Get("mail-compose-send-failed") || hs.closed(m) {
		t.Fatalf("a refused send: toast %q, closed %t", got, hs.closed(m))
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
	m := hs.composing(t)
	from, to, cc, _, subject, text := fields(hs, m)
	wantText := "\n\n" + answerWords(hs.c.cfg.Zone).Wrote(sentAt(hs.mail.composing.envelopes[3], hs.c.cfg.Zone), "Grace") + "\n> Will it run?\n>> earlier\n>\n> Grace\n\n-- \nThe list\n"
	if from != identityLabel(lists) || to != "Grace <grace@navy.example>" || cc != "" || subject != "Re: Compilers" || text != wantText {
		t.Fatalf("reply: from %q to %q cc %q subject %q text %q, want text %q", from, to, cc, subject, text, wantText)
	}
	if hs.focus != widget.Widget(m.text) {
		t.Fatalf("a reply's focus %T, want the text", hs.focus)
	}
	hs.composeKey(m, xkb.KeyReturn, app.ModCtrl)
	if sent := hs.mail.compose().sent; len(sent) != 1 || sent[0].Reply != 3 || sent[0].From != lists.Address {
		t.Fatalf("sent %+v", sent)
	}
}

const formattedOriginal = `<html><head><title>T</title></head><body>
  <div style="display:none">Preview</div>
  <p>Hello <b>Ro</b>bin, see <a href="https://example.org">the plan</a></p>
  <ul><li>one</li></ul>
  <img src="cid:cat@x" alt="cat.png"><img src="https://track.example/pixel.gif">
  <blockquote>earlier</blockquote>
</body></html>`

func answeringFormatted(t *testing.T, key xkb.Keysym) (*harness, composeView) {
	t.Helper()
	f := composingMail(t)
	f.parts["3/2"] = string(pngIn(red))
	f.composing.bodies[3] = mailapi.Body{Text: "Hello Robin\r\n\r\n\r\n\r\nmangled\r\n", HTML: formattedOriginal, Attachments: []mailapi.Attachment{
		{Part: "2", Type: mediatype.PNG, Name: "cat.png", Size: 4, ContentID: "cat@x"},
		{Part: "3", Type: mediatype.PDF, Name: "notes.pdf", Size: 9},
	}}
	hs := newHarness(t, f)
	hs.start()
	hs.showMessage(t, "Re: Compilers")
	hs.key(nil, key, app.ModCtrl)
	return hs, hs.composing(t)
}

func TestAReplyKeepsTheFormattingOfWhatItQuotes(t *testing.T) {
	hs, m := answeringFormatted(t, 'r')
	if got := hs.attachedNames(m); len(got) != 0 {
		t.Errorf("a reply attaches %q", got)
	}
	d := sendNow(t, hs, m)
	for _, want := range []string{
		`Hello <b>Ro</b>bin, see <a href="https://example.org">the plan</a>`, `<ul><li>one</li></ul>`, `src="cid:cat@x"`,
	} {
		if !strings.Contains(d.HTML, want) {
			t.Errorf("the reply's HTML has no %s:\n%s", want, d.HTML)
		}
	}
	if strings.Count(d.HTML, "<blockquote") != 2 || strings.Contains(d.HTML, "Preview") || strings.Contains(d.HTML, "track.example") {
		t.Errorf("the reply's HTML quotes %d deep, or what the message hid or fetched:\n%s", strings.Count(d.HTML, "<blockquote"), d.HTML)
	}
	want := " wrote:\n> Hello Robin, see the plan <https://example.org>\n>\n> - one\n> [picture: cat.png]\n>> earlier\n\n-- \nThe list\n"
	if got := strings.ReplaceAll(d.Text, "\r\n", "\n"); !strings.HasSuffix(got, want) {
		t.Errorf("the reply's text is\n%s\nwant it to end in\n%s", got, want)
	}
	if !slices.Equal(d.Parts, []mailapi.Part{{Message: 3, Part: "2", ContentID: "cat@x"}}) {
		t.Errorf("the reply carries the parts %+v, want the picture it quotes alone", d.Parts)
	}
}

func TestAForwardKeepsTheFormattingAndEveryPart(t *testing.T) {
	hs, m := answeringFormatted(t, 'l')
	if got := hs.attachedNames(m); len(got) != 1 || !strings.HasPrefix(got[0], "notes.pdf (") {
		t.Errorf("a forward attaches %q, want the file and not the picture its text shows", got)
	}
	hs.do(func() { m.to.Input.SetText("grace@navy.example") })
	d := sendNow(t, hs, m)
	if !strings.Contains(d.HTML, `<ul><li>one</li></ul>`) || strings.Count(d.HTML, "<blockquote") != 1 {
		t.Errorf("the forward's HTML is\n%s", d.HTML)
	}
	if want := []mailapi.Part{{Message: 3, Part: "2", ContentID: "cat@x"}, {Message: 3, Part: "3"}}; !slices.Equal(d.Parts, want) {
		t.Errorf("the forward carries the parts %+v, want %+v", d.Parts, want)
	}
}

func TestReplyAllAddsEveryoneButMe(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.showMessage(t, "Re: Compilers")
	hs.key(nil, 'r', app.ModCtrl|app.ModShift)
	m := hs.composing(t)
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
	m := hs.composing(t)
	_, to, _, _, subject, text := fields(hs, m)
	if to != "" || subject != "Fwd: Re: Compilers" || !strings.Contains(text, locale.T().Get("mail-forward-header")) || !strings.Contains(text, "Will it run?\n> earlier") {
		t.Fatalf("forward: to %q subject %q text %q", to, subject, text)
	}
	if got := hs.attachedNames(m); len(got) != 1 || !strings.HasPrefix(got[0], "notes.pdf (") {
		t.Fatalf("forwarded attachments %q", got)
	}
	hs.do(func() { m.to.Input.SetText("alan@example.net") })
	hs.composeKey(m, xkb.KeyReturn, app.ModCtrl)
	if sent := hs.mail.compose().sent; len(sent) != 1 || !slices.Equal(sent[0].Parts, []mailapi.Part{{Message: 3, Part: "2"}}) || sent[0].Reply != 0 {
		t.Fatalf("sent %+v", sent)
	}
}

func TestChangingTheIdentitySwapsTheSignature(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	m := hs.composing(t)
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
	m := hs.composing(t)
	hs.composeKey(m, 'a', app.ModCtrl|app.ModShift)
	if hs.chose == nil {
		t.Fatal("Ctrl+Shift+A chose no file")
	}
	path := filepath.Join(t.TempDir(), "plan.txt")
	if err := os.WriteFile(path, []byte("the plan\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	hs.do(func() { hs.chose([]string{path}) })
	if got := hs.attachedNames(m); len(got) != 1 || !strings.HasPrefix(got[0], "plan.txt (") {
		t.Fatalf("attached %q", got)
	}
	hs.do(func() { hs.chose([]string{filepath.Join(t.TempDir(), "gone")}) })
	if got := hs.attachedNames(m); len(got) != 1 || hs.toasts[len(hs.toasts)-1] != locale.T().Get("mail-compose-attach-failed") {
		t.Fatalf("attaching a missing file: %q, toasts %q", got, hs.toasts)
	}
	hs.do(func() { m.to.Input.SetText("grace@navy.example") })
	hs.composeKey(m, xkb.KeyReturn, app.ModCtrl)
	sent := hs.mail.compose().sent
	if len(sent) != 1 || len(sent[0].files) != 1 || sent[0].files[0] != (sentFile{name: "plan.txt", media: mediatype.Text, data: "the plan\n"}) {
		t.Fatalf("sent %+v", sent)
	}
}

type unopenable struct{}

func (unopenable) Inspect(string) (LocalFile, error) {
	return LocalFile{Size: 3, Media: mediatype.Text}, nil
}

func (unopenable) Open(path string) (*os.File, error) {
	return nil, fmt.Errorf("open %s: %w", path, os.ErrNotExist)
}

func TestAFileThatCannotBeOpenedIsNotSentAndTheMessageStaysOpen(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.do(func() { hs.c.cfg.Files = unopenable{} })
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	m := hs.composing(t)
	hs.composeKey(m, 'a', app.ModCtrl|app.ModShift)
	hs.do(func() { hs.chose([]string{"/picked/plan.txt"}) })
	if got := hs.attachedNames(m); len(got) != 1 || !strings.HasPrefix(got[0], "plan.txt (") {
		t.Fatalf("attached %q", got)
	}
	hs.do(func() { m.to.Input.SetText("grace@navy.example") })
	hs.composeKey(m, xkb.KeyReturn, app.ModCtrl)
	if sent := hs.mail.compose().sent; len(sent) != 0 || hs.closed(m) || hs.toasts[len(hs.toasts)-1] != locale.T().Get("mail-compose-send-failed") {
		t.Fatalf("sent %+v, closed %t, toasts %q", sent, hs.closed(m), hs.toasts)
	}
}

// sizedFiles are files of the sizes given, by path.
type sizedFiles map[string]int64

func (f sizedFiles) Inspect(path string) (LocalFile, error) {
	size, ok := f[path]
	if !ok {
		return LocalFile{}, fmt.Errorf("inspect %s: %w", path, os.ErrNotExist)
	}
	return LocalFile{Size: size, Media: mediatype.Bytes}, nil
}

func (sizedFiles) Open(path string) (*os.File, error) {
	return nil, fmt.Errorf("open %s: %w", path, os.ErrNotExist)
}

func TestAttachmentsUpToWhatAMessageCarriesAreTakenAndNoMore(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	half := int64(compose.MaxAttached / 2)
	hs.do(func() { hs.c.cfg.Files = sizedFiles{"/a.bin": half, "/b.bin": compose.MaxAttached - half, "/c.bin": 1} })
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	m := hs.composing(t)
	hs.composeKey(m, 'a', app.ModCtrl|app.ModShift)
	hs.do(func() { hs.chose([]string{"/a.bin", "/b.bin"}) })
	if got := hs.attachedNames(m); len(got) != 2 {
		t.Fatalf("attachments of %d bytes in all: attached %q, toasts %q", compose.MaxAttached, got, hs.toasts)
	}
	hs.do(func() { hs.chose([]string{"/c.bin"}) })
	tooLarge := locale.T().Get("mail-compose-too-large", i18n.Str("size", shelllocale.Desktop().ByteSize(compose.MaxAttached)))
	if got := hs.attachedNames(m); len(got) != 2 || hs.toasts[len(hs.toasts)-1] != tooLarge {
		t.Fatalf("one byte past what a message carries: attached %q, toasts %q", got, hs.toasts)
	}
}

func TestAMessageTheServiceFindsTooLargeSaysSo(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.mail.set(func() { hs.mail.composing.sendErr = mailapi.ErrTooLarge })
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	m := hs.composing(t)
	hs.do(func() { m.to.Input.SetText("grace@navy.example") })
	hs.composeKey(m, xkb.KeyReturn, app.ModCtrl)
	tooLarge := locale.T().Get("mail-compose-too-large", i18n.Str("size", shelllocale.Desktop().ByteSize(compose.MaxAttached)))
	if hs.closed(m) || hs.toasts[len(hs.toasts)-1] != tooLarge {
		t.Fatalf("closed %t, toasts %q", hs.closed(m), hs.toasts)
	}
}

func TestFilesDroppedOnTheMessageAreAttached(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	m := hs.composing(t)
	path := filepath.Join(t.TempDir(), "plan.txt")
	if err := os.WriteFile(path, []byte("the plan\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pane := m.root.(*composePane)
	hs.run(func() {
		if got := pane.DragEnter([]string{mediatype.UTF8Text}, widget.Point{}); got != "" {
			t.Errorf("text over the message is taken as %q", got)
		}
		if got := pane.DragEnter([]string{mediatype.UTF8Text, mediatype.URIList}, widget.Point{}); got != mediatype.URIList || !pane.HasClass(recipients.Dropping) {
			t.Errorf("files over the message: taken as %q, shown %t", got, pane.HasClass(recipients.Dropping))
		}
	})
	hs.do(func() { pane.Drop(mediatype.URIList, []byte("https://example.org/plan.txt\r\n"), widget.Point{}) })
	if got := hs.attachedNames(m); len(got) != 0 {
		t.Fatalf("a dropped web address attached %q", got)
	}
	hs.do(func() { pane.Drop(mediatype.URIList, []byte(transfer.FileURI(path)+"\r\n"), widget.Point{}) })
	if got := hs.attachedNames(m); len(got) != 1 || !strings.HasPrefix(got[0], "plan.txt (") || pane.HasClass(recipients.Dropping) {
		t.Fatalf("dropped a file: attached %q, still shown taking %t", got, pane.HasClass(recipients.Dropping))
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
	m := hs.composing(t)
	from, to, _, bcc, subject, text := fields(hs, m)
	if from != identityLabel(lists) || to != "grace@navy.example" || bcc != "alan@example.net" || subject != "Half a thought" || text != "So far\n" {
		t.Fatalf("resumed: from %q to %q bcc %q subject %q text %q", from, to, bcc, subject, text)
	}
	hs.run(func() {
		cc, bcc := hs.c.composer.cc.row.Visible(), hs.c.composer.bcc.row.Visible()
		if cc || !bcc {
			t.Errorf("resumed with a Bcc and no Cc: Cc shown %t, Bcc shown %t", cc, bcc)
		}
	})
	if got := hs.attachedNames(m); len(got) != 1 || !strings.HasPrefix(got[0], "notes.txt (") {
		t.Fatalf("resumed attachments %q", got)
	}
	path := filepath.Join(t.TempDir(), "more.txt")
	if err := os.WriteFile(path, []byte("more"), 0o600); err != nil {
		t.Fatal(err)
	}
	hs.composeKey(m, 'a', app.ModCtrl|app.ModShift)
	hs.do(func() { hs.chose([]string{path}) })
	hs.composeKey(m, 's', app.ModCtrl)
	hs.composeKey(m, 's', app.ModCtrl)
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
	if hs.closed(m) || hs.toasts[len(hs.toasts)-1] != locale.T().Get("mail-compose-saved") {
		t.Fatalf("closed %t toasts %q", hs.closed(m), hs.toasts)
	}
	hs.composeKey(m, xkb.KeyEscape, 0)
	if !hs.closed(m) || len(hs.asked) != 0 {
		t.Fatalf("closing a saved draft: closed %t, asked %d", hs.closed(m), len(hs.asked))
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
	m := hs.composing(t)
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
	m := hs.composing(t)
	hs.do(func() { m.subject.SetText("x") })
	hs.composeKey(m, 'w', app.ModCtrl)
	if !hs.closed(m) || len(hs.asked) != 0 {
		t.Fatalf("Ctrl+W on a changed message: closed %t, asked %d", hs.closed(m), len(hs.asked))
	}
	if got := hs.mail.called("SaveDraft"); !slices.Equal(got, []string{"SaveDraft x 0"}) {
		t.Fatalf("closing saved %v, want the draft", got)
	}
}

func TestAMessageWithAnUnreadableAddressIsNotSavedAndClosingItAsks(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	m := hs.composing(t)
	hs.do(func() { m.to.Input.SetText("grace@navy.example, not an address") })
	hs.elapse()
	if got := hs.mail.called("SaveDraft"); len(got) != 0 || len(hs.toasts) != 0 {
		t.Fatalf("a half-typed address saved %v and toasted %q", got, hs.toasts)
	}
	var allowed bool
	hs.run(func() { allowed = hs.c.Closing() })
	if allowed || len(hs.asked) != 1 {
		t.Fatalf("closing it: allowed %t, asked %d", allowed, len(hs.asked))
	}
	hs.do(hs.asked[0].Yes)
	if !hs.closed(m) || len(hs.mail.called("SaveDraft"))+len(hs.mail.called("Delete")) != 0 {
		t.Fatalf("discarding it: closed %t, calls %v", hs.closed(m), hs.mail.calls)
	}
}

func TestDiscardingAMessageDeletesItsDraft(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	m := hs.composing(t)
	hs.do(func() { m.subject.SetText("Never mind") })
	hs.elapse()
	hs.do(func() { treetest.Button(t, m.root, locale.T().Get("mail-compose-discard")).OnClick() })
	if len(hs.asked) != 1 || hs.closed(m) {
		t.Fatalf("discard: asked %d, closed %t", len(hs.asked), hs.closed(m))
	}
	hs.do(hs.asked[0].Yes)
	if !hs.closed(m) || !slices.Equal(hs.mail.called("Delete"), []string{"Delete [901]"}) {
		t.Fatalf("discarding: closed %t, deleted %v", hs.closed(m), hs.mail.called("Delete"))
	}
}

func TestWithoutAnAccountNoMessageCanBeWritten(t *testing.T) {
	f := twoAccounts(t)
	f.lists = map[Source][]mailapi.Summary{}
	hs := newHarness(t, f)
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	if hs.c.composer != nil || hs.toasts[len(hs.toasts)-1] != locale.T().Get("mail-compose-no-account") {
		t.Fatalf("writing %t, toasts %q", hs.c.composer != nil, hs.toasts)
	}
	if got := hs.logged.String(); got != "mail: compose: "+answer.ErrNoIdentity.Error()+"\n" {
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
	hs.do(func() { hs.c.compose(NewMessage(m)) })
	c := hs.composing(t)
	if hs.focus != widget.Widget(c.text) {
		t.Fatalf("a message with its recipient starts in %T, not the text", hs.focus)
	}
	_, to, cc, _, subject, text := fields(hs, c)
	if to != "grace@navy.example" || cc != "alan@example.net" || subject != "Engines" || text != "Hi\n\n-- \nAda\nAnalyst\n" {
		t.Fatalf("from a mailto: to %q cc %q subject %q text %q", to, cc, subject, text)
	}
}

// suggested is what the open popover suggests, one row per address.
func (hs *harness) suggested() []string {
	var out []string
	hs.run(func() {
		p := hs.popover()
		if p == nil {
			return
		}
		for _, row := range p.content.(*widget.ListBox).Rows() {
			out = append(out, strings.Join(treetest.Labels(row), " "))
		}
	})
	return out
}

func (hs *harness) chips(f *recipients.Field) []string {
	var out []string
	hs.run(func() {
		for _, c := range treetest.All[*widget.Chip](f.Root) {
			out = append(out, c.Text())
		}
	})
	return out
}

func known() *contactstest.Book {
	return contactstest.NewBook(contactsapi.Mailbox{Name: "Grace Hopper", Address: "grace@navy.example"}, contactsapi.Mailbox{Name: "Greta", Address: "greta@example.org"})
}

// amongContacts is composingMail of a user with contacts.
func amongContacts(t *testing.T) *fakeMail {
	f := composingMail(t)
	f.contacts = known()
	return f
}

func TestAGroupIsOfferedWithWhomItHasAndWrittenToAsEachOfThem(t *testing.T) {
	mail := composingMail(t)
	grace, ada := contactsapi.Mailbox{Name: "Grace Hopper", Address: "grace@navy.example"}, contactsapi.Mailbox{Address: "ada@example.org"}
	mail.contacts.Hold([]contactsapi.Recipient{{Name: "Engineers", Group: "group/1", ID: "1", To: []contactsapi.Mailbox{grace, ada}}}, nil)
	hs := newHarness(t, mail)
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	m := hs.composing(t)
	hs.do(func() { m.to.Input.SetText("eng") })
	if got, want := hs.suggested(), []string{"Engineers Grace Hopper, ada@example.org"}; !slices.Equal(got, want) {
		t.Fatalf("suggested %q, want %q", got, want)
	}
	hs.key(m.to.Input, xkb.KeyReturn, 0)
	if got, want := hs.chips(m.to), []string{"Grace Hopper", "ada@example.org"}; !slices.Equal(got, want) {
		t.Fatalf("chips %q, want %q", got, want)
	}
	hs.key(m.to.Input, xkb.KeyBackSpace, 0)
	hs.do(func() { m.to.Input.SetText("eng") })
	if got, want := hs.suggested(), []string{"Engineers ada@example.org"}; !slices.Equal(got, want) {
		t.Fatalf("suggested %q, want those of it not chosen yet, %q", got, want)
	}
}

func TestPeopleDraggedToAFieldAreWrittenTo(t *testing.T) {
	mail := amongContacts(t)
	hs := newHarness(t, mail)
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	m := hs.composing(t)
	contact := func(name, id string) transfer.Link {
		return transfer.Link{Title: name, Address: link.Address{Kind: link.Contact, ID: id}.String()}
	}
	hs.do(func() { m.to.Input.SetText("gr") })
	drop := func(links ...transfer.Link) {
		t.Helper()
		hs.do(func() {
			if got := m.to.Root.DragEnter([]string{mediatype.TitledLink, mediatype.URIList, mediatype.VCard, mediatype.Text}, widget.Point{}); got != mediatype.TitledLink || !m.to.Root.HasClass(recipients.Dropping) {
				t.Errorf("people over the field: taken as %q, shown %t", got, m.to.Root.HasClass(recipients.Dropping))
			}
			m.to.Root.Drop(mediatype.TitledLink, transfer.EncodeLinks(links), widget.Point{})
		})
	}
	drop(contact("Grace Hopper", "grace@navy.example"), transfer.Link{Title: "Ada", Address: "mailto:ada@example.org"})
	want := []string{"ada@example.org", "Grace Hopper"}
	if got := hs.chips(m.to); !slices.Equal(got, want) || m.to.Input.Text() != "gr" {
		t.Errorf("chips %q with %q typed, want %q and what was typed", got, m.to.Input.Text(), want)
	}
	drop(contact("Grace Hopper", "grace@navy.example"), contact("Gone", "gone"), transfer.Link{Title: "A page", Address: "https://example.org"})
	if got := hs.chips(m.to); !slices.Equal(got, want) || m.to.Root.HasClass(recipients.Dropping) {
		t.Errorf("chips %q, want nobody twice and nobody of what leads to none: %q", got, want)
	}
	if want := []string{personcard.NoAddress()}; !slices.Equal(hs.toasts, want) {
		t.Errorf("of somebody without an address it says %q, want %q", hs.toasts, want)
	}
	mail.contacts.Hold(nil, errors.New("no answer"))
	drop(contact("Greta", "greta@example.org"))
	if got := hs.chips(m.to); !slices.Equal(got, want) || hs.toasts[len(hs.toasts)-1] != personcard.Unanswered() {
		t.Errorf("without an answer the chips are %q and it says %q", got, hs.toasts)
	}
	path := filepath.Join(t.TempDir(), "plan.txt")
	if err := os.WriteFile(path, []byte("the plan\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	hs.run(func() {
		if got := m.to.Root.DragEnter([]string{mediatype.TitledLink, mediatype.URIList}, widget.Point{}); got != mediatype.URIList {
			t.Errorf("a message over the field is taken as %q, want the file it is", got)
		}
	})
	hs.do(func() { m.to.Root.Drop(mediatype.URIList, []byte(transfer.FileURI(path)+"\r\n"), widget.Point{}) })
	if got := hs.attachedNames(m); len(got) != 1 {
		t.Errorf("a file dropped on the field attached %q", got)
	}
}

func TestPeopleAreCalledAsTheContactsDo(t *testing.T) {
	mail := composingMail(t)
	hs := newHarness(t, mail)
	hs.start()
	hs.showMessage(t, "Re: Compilers")
	named := func(who string) bool {
		var in bool
		hs.run(func() {
			in = slices.ContainsFunc(treetest.Labels(hs.c.reader.header), func(l string) bool { return strings.Contains(l, who) }) &&
				slices.ContainsFunc(hs.c.messages.rows.All(), func(r msgRow) bool { return r.FromName == who })
		})
		return in
	}
	var from string
	hs.run(func() { from = hs.c.messages.rows.All()[hs.c.messages.list.Selected()].FromAddr })
	if named("The Admiral") {
		t.Fatal("a name nobody gave")
	}
	admiral := func(address string) contactsapi.Recipient {
		return contactsapi.Recipient{Name: "The Admiral", To: []contactsapi.Mailbox{{Address: address}}}
	}
	mail.contacts.Hold([]contactsapi.Recipient{admiral(from), admiral("grace@navy.example")}, nil)
	hs.do(hs.c.ContactsChanged)
	if !named("The Admiral") {
		t.Errorf("%s is not named as the contacts do", from)
	}
}

func TestTypingSuggestsTheContactsByNameAndAddress(t *testing.T) {
	hs := newHarness(t, amongContacts(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	m := hs.composing(t)
	hs.do(func() { m.to.Input.SetText("gr") })
	if got, want := hs.suggested(), []string{"Grace Hopper grace@navy.example", "Greta greta@example.org"}; !slices.Equal(got, want) {
		t.Fatalf("suggested %q, want %q", got, want)
	}
	if p := hs.popover(); p.anchor != widget.Boundser(m.to.Root) {
		t.Errorf("the suggestions hang off %T, not the To field", p.anchor)
	}
	hs.key(m.to.Input, xkb.KeyDown, 0)
	hs.key(m.to.Input, xkb.KeyReturn, 0)
	if got := hs.chips(m.to); !slices.Equal(got, []string{"Greta"}) || m.to.Input.Text() != "" || hs.popover() != nil {
		t.Fatalf("picking the second: chips %q, typed %q, open %t", got, m.to.Input.Text(), hs.popover() != nil)
	}
	hs.do(func() { m.to.Input.SetText("gr") })
	if got := hs.suggested(); !slices.Equal(got, []string{"Grace Hopper grace@navy.example"}) {
		t.Fatalf("suggested %q, want the address not chosen yet", got)
	}
	hs.do(func() { m.cc.Input.SetText("zed") })
	if hs.popover() == nil || len(hs.suggested()) != 1 {
		t.Fatalf("a term the store lacks left the To field's suggestions %q", hs.suggested())
	}
	hs.do(func() { m.to.Input.SetText("zed") })
	if hs.popover() != nil {
		t.Fatalf("a term the store lacks suggests %q", hs.suggested())
	}
}

func TestSuggestionsThatStayAreLeftAsTheyAre(t *testing.T) {
	hs := newHarness(t, amongContacts(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	m := hs.composing(t)
	hs.do(func() { m.to.Input.SetText("gr") })
	list := hs.popover().content.(*widget.ListBox)
	was := slices.Clone(list.Rows())
	hs.key(m.to.Input, xkb.KeyDown, 0)
	hs.do(func() { m.to.Input.SetText("gre") })
	hs.do(func() { m.to.Input.SetText("gr") })
	if hs.popover().content != widget.Widget(list) || len(was) != 2 || list.RowAt(list.Len()-1) != was[1] {
		t.Errorf("typing on makes the suggestions anew, now %q", hs.suggested())
	}
	hs.key(m.to.Input, xkb.KeyDown, 0)
	at, rows := list.Selected(), slices.Clone(list.Rows())
	hs.do(func() { m.to.Input.SetText("GR") })
	if !slices.Equal(list.Rows(), rows) || list.Selected() != at {
		t.Errorf("the same suggestions are made anew, with row %d chosen after it, want %d", list.Selected(), at)
	}
}

func TestEscClosesTheSuggestionsAndNotTheMessage(t *testing.T) {
	hs := newHarness(t, amongContacts(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	m := hs.composing(t)
	hs.do(func() { m.to.Input.SetText("gr") })
	hs.key(m.to.Input, xkb.KeyEscape, 0)
	if hs.popover() != nil || hs.closed(m) {
		t.Fatalf("Esc over the suggestions: open %t, message gone %t", hs.popover() != nil, hs.closed(m))
	}
	hs.key(m.to.Input, xkb.KeyEscape, 0)
	if len(hs.asked) != 1 {
		t.Fatalf("Esc with no suggestions, over a half-typed address: asked %d, want whether to discard it", len(hs.asked))
	}
}

func TestAddressesTypedToASeparatorBecomeChipsAndBackspaceTakesThemBack(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	m := hs.composing(t)
	hs.do(func() { m.to.Input.SetText("Grace <grace@navy.example>; alan@example.net, ") })
	if got := hs.chips(m.to); !slices.Equal(got, []string{"Grace", "alan@example.net"}) || m.to.Input.Text() != "" {
		t.Fatalf("chips %q, typed %q", got, m.to.Input.Text())
	}
	hs.do(func() { m.to.Input.SetText("not an address, ") })
	if got := hs.chips(m.to); len(got) != 2 || m.to.Input.Text() != "not an address, " {
		t.Fatalf("an unreadable address: chips %q, typed %q", got, m.to.Input.Text())
	}
	hs.do(func() { m.to.Input.SetText("") })
	hs.key(m.to.Input, xkb.KeyBackSpace, 0)
	if got := hs.chips(m.to); !slices.Equal(got, []string{"Grace"}) {
		t.Fatalf("Backspace in an empty field left %q", got)
	}
	hs.do(func() { m.to.Input.SetText("ada@work.example") })
	hs.key(m.to.Input, xkb.KeyBackSpace, 0)
	if got := hs.chips(m.to); !slices.Equal(got, []string{"Grace"}) || m.to.Input.Text() != "ada@work.exampl" {
		t.Fatalf("Backspace in a typed address: chips %q, typed %q", got, m.to.Input.Text())
	}
	hs.do(func() { m.to.Input.SetText("ada@work.example") })
	hs.key(m.to.Input, xkb.KeyReturn, 0)
	if got := hs.chips(m.to); !slices.Equal(got, []string{"Grace", "ada@work.example"}) {
		t.Fatalf("Enter after an address: chips %q", got)
	}
}

func TestCcAndBccShowOnlyOnceWanted(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	m := hs.composing(t)
	shown := func(f *recipients.Field) bool {
		var on bool
		hs.run(func() {
			for _, o := range []optional{hs.c.composer.cc, hs.c.composer.bcc} {
				if o.field == f {
					on = o.row.Visible()
				}
			}
		})
		return on
	}
	if shown(m.cc) || shown(m.bcc) {
		t.Fatalf("a new message shows Cc %t, Bcc %t", shown(m.cc), shown(m.bcc))
	}
	hs.do(func() { treetest.Button(t, m.root, ccKeys.tooltip()).OnClick() })
	if !shown(m.cc) || shown(m.bcc) || hs.focus != widget.Widget(m.cc.Input) {
		t.Fatalf("the Cc button: Cc %t, Bcc %t, focus %T", shown(m.cc), shown(m.bcc), hs.focus)
	}
	hs.composeKey(m, 'b', app.ModCtrl|app.ModShift)
	if !shown(m.bcc) || hs.focus != widget.Widget(m.bcc.Input) {
		t.Fatalf("Ctrl+Shift+B: Bcc %t, focus %T", shown(m.bcc), hs.focus)
	}
}

func TestANewMessageOpensBelowTheReaderAndLeavesItWhenClosed(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.showMessage(t, "Re: Compilers")
	hs.key(nil, 'n', app.ModCtrl)
	m := hs.composing(t)
	reading := func() bool {
		var in bool
		hs.run(func() { in = treetest.Contains(hs.c.Root(), hs.c.reader.root) })
		return in
	}
	if !reading() {
		t.Fatal("writing a message took the reader away")
	}
	hs.run(func() {
		widget.ArrangeOwn(hs.c.Root(), render.Rect{W: windowWidth, H: windowHeight})
		r, w := hs.c.reader.root.Bounds(), hs.c.composer.root.Bounds()
		if w.Y < r.Y+r.H || w.X != r.X || w.W != r.W {
			t.Errorf("the message at %+v is not below the reader at %+v, as wide", w, r)
		}
	})
	hs.composeKey(m, xkb.KeyEscape, 0)
	if !hs.closed(m) || !reading() || hs.focus != widget.Widget(hs.c.messages.list) {
		t.Fatalf("closing it: gone %t, reading %t, focus %T", hs.closed(m), reading(), hs.focus)
	}
	if hs.windowClosed {
		t.Fatal("closing the message closed the window")
	}
}

func TestKeysInTheMessageListLeaveTheMessageBeingWrittenOpen(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	m := hs.composing(t)
	hs.key(hs.c.messages.list, xkb.KeyEscape, 0)
	hs.key(hs.c.messages.list, 'w', app.ModCtrl)
	if hs.closed(m) {
		t.Fatal("a key in the message list closed the message being written")
	}
}

func TestAnotherMessageSavesTheOneBeingWrittenAndTakesItsPlace(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	first := hs.composing(t)
	hs.do(func() { first.subject.SetText("First") })
	hs.key(nil, 'n', app.ModCtrl)
	second := hs.composing(t)
	if second.root == first.root || !hs.closed(first) {
		t.Fatal("the second message did not take the first's place")
	}
	if got := hs.mail.called("SaveDraft"); !slices.Equal(got, []string{"SaveDraft First 0"}) {
		t.Fatalf("saves %v, want the first message saved", got)
	}
	if hs.focus != widget.Widget(second.to.Input) {
		t.Fatalf("focus %T, want the second message's To", hs.focus)
	}
}

func TestAnotherMessageWaitsWhileTheOneBeingWrittenCannotBeSaved(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	first := hs.composing(t)
	hs.do(func() { first.to.Input.SetText("not an address") })
	hs.key(nil, 'n', app.ModCtrl)
	if hs.closed(first) || len(hs.asked) != 1 {
		t.Fatalf("a message no draft can hold: gone %t, asked %d", hs.closed(first), len(hs.asked))
	}
	hs.do(hs.asked[0].Yes)
	second := hs.composing(t)
	if second.root == first.root || !hs.closed(first) || len(hs.mail.called("SaveDraft")) != 0 {
		t.Fatalf("after discarding the first: replaced %t, saves %v", second.root != first.root, hs.mail.called("SaveDraft"))
	}
}

func TestClosingTheWindowSavesTheMessageBeingWrittenFirst(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	var allowed bool
	hs.run(func() { allowed = hs.c.Closing() })
	if !allowed {
		t.Fatal("a window writing nothing did not close")
	}
	hs.key(nil, 'n', app.ModCtrl)
	m := hs.composing(t)
	hs.run(func() { allowed = hs.c.Closing() })
	if !allowed {
		t.Fatal("a window writing an untouched message did not close")
	}
	hs.do(func() { m.subject.SetText("Later") })
	hs.do(func() { allowed = hs.c.Closing() })
	if allowed || !hs.windowClosed || len(hs.asked) != 0 {
		t.Fatalf("closing with a changed message: allowed at once %t, closed after %t, asked %d", allowed, hs.windowClosed, len(hs.asked))
	}
	if got := hs.mail.called("SaveDraft"); !slices.Equal(got, []string{"SaveDraft Later 0"}) {
		t.Fatalf("saves %v, want the message saved before the window closed", got)
	}
}
