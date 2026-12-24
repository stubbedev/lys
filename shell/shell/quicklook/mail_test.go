package quicklook

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/shelf"
	"github.com/stubbedev/lys/shell/service/mail"
	"github.com/stubbedev/lys/ui/widget"
)

type fakeMail struct {
	t         *testing.T
	mu        sync.Mutex
	reachable bool
	messages  map[int64]string
	calls     []string
	discarded []string
	// shelf keeps what Show and Attachment shelve, as mail.Shelver does.
	shelf *shelf.Shelf
	// attachment is the name and bytes of every message's attachment.
	attachment     string
	attachmentData []byte
}

func (f *fakeMail) note(format string, args ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf(format, args...))
}

func (f *fakeMail) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *fakeMail) ByMessageID(_ context.Context, messageID string) (int64, error) {
	f.note("by message id %s", messageID)
	if messageID != "held@x" {
		return 0, fmt.Errorf("<%s>: %w", messageID, mail.ErrMessageGone)
	}
	return 7, nil
}

func (f *fakeMail) Reachable() bool { return f.reachable }

func (f *fakeMail) Show(_ context.Context, id int64, subject string, p mail.Pictures) (mail.Shown, error) {
	f.note("show %d %d", id, p)
	text, ok := f.messages[id]
	if !ok {
		return mail.Shown{}, fmt.Errorf("message %d: %w", id, mail.ErrMessageGone)
	}
	if p == mail.PicturesShown {
		text += withPictures
	}
	path, err := f.shelf.Message(id, subject, strings.NewReader(text))
	var remote []string
	if id == remotePictured {
		remote = []string{"https://example.org/p.png"}
	}
	return mail.Shown{Path: path, Remote: remote, Attachments: []mailapi.Attachment{{Part: "2", Name: f.attachment, Size: int64(len(f.attachmentData))}}}, err
}

func (f *fakeMail) Attachment(_ context.Context, id int64, a mailapi.Attachment) (string, error) {
	f.note("attachment %d %s", id, a.Part)
	return f.shelf.Attachment(id, a.Part, a.Name, bytes.NewReader(f.attachmentData))
}

func (f *fakeMail) Discard(path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.discarded = append(f.discarded, path)
	return f.shelf.Discard(path)
}

func (f *fakeMail) Answer(_ context.Context, how mailapi.Answer, id int64, token string) error {
	f.note("%s %d %s", how.Method(), id, token)
	return nil
}

func (f *fakeMail) Open(_ context.Context, id int64, token string) error {
	f.note("open %d %s", id, token)
	return fmt.Errorf("activate: %w", mail.ErrNoClient)
}

func (f *fakeMail) SetRead(_ context.Context, ids []int64, read bool) error {
	f.note("read %v %t", ids, read)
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

func (f *fakeMail) Compose(_ context.Context, m mail.NewMessage, token string) error {
	f.note("compose %v %v %s", m.To, m.Paths, token)
	return nil
}

// withPictures ends the text of a message shown with its remote
// pictures.
const withPictures = " with its pictures"

// shownSubject is the subject of the message Quick Look shows.
func shownSubject(m *mailHarness) string {
	return strings.TrimSuffix(filepath.Base(m.q.view.Path()), ".eml")
}

// shownText is what the file Quick Look shows holds, "" for a file gone.
func shownText(m *mailHarness) string {
	data, err := os.ReadFile(m.q.view.Path())
	if err != nil {
		return ""
	}
	return string(data)
}

// remotePictured is the message of the fake's that names remote
// pictures.
const remotePictured = 7

type toasted struct {
	text string
	undo func()
}

type mailHarness struct {
	*harness
	mail    *fakeMail
	toasts  []toasted
	marking bool
}

func newMailHarness(t *testing.T, reachable bool) *mailHarness {
	t.Helper()
	shelved, err := shelf.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := &mailHarness{mail: &fakeMail{t: t, shelf: shelved, reachable: reachable, messages: map[int64]string{7: "Lunch at noon", 8: "Build is green"}, attachment: "data.bin", attachmentData: []byte("\x00\x01\x02\x03")}}
	m.harness = newHarness(t, options{opener: true, mail: m.mail, toast: func(text string, undo func()) {
		m.toasts = append(m.toasts, toasted{text: text, undo: undo})
	}, marksRead: func() bool { return m.marking }})
	return m
}

func (m *mailHarness) openMessage(msg Message) *fakeWindow {
	m.t.Helper()
	n := len(m.windows)
	m.q.Open(Item{Message: &msg}, Look{Arrow: func(sym xkb.Keysym) { m.arrows = append(m.arrows, sym) }, Closed: func() { m.closed++ }})
	waittest.Until(m.t, func() bool {
		m.pump()
		landed := m.q.mail.shown.Path != "" && m.q.view.Path() == m.q.mail.shown.Path || m.q.mail.gone.Visible()
		return len(m.windows) > n && landed && m.q.view.Renderer() != preview.Loading
	}, "Quick Look's window on the message")
	return m.windows[len(m.windows)-1]
}

func (m *mailHarness) settle(what string, done func() bool) {
	m.t.Helper()
	waittest.Until(m.t, func() bool {
		m.pump()
		return done()
	}, what)
}

func names(box *widget.Box) []string {
	var out []string
	for _, w := range box.Children() {
		if b, ok := w.(*widget.Button); ok {
			out = append(out, b.AccessibleName())
		}
	}
	return out
}

func press(t *testing.T, box *widget.Box, name string) {
	t.Helper()
	for _, w := range box.Children() {
		if b, ok := w.(*widget.Button); ok && b.AccessibleName() == name {
			b.OnClick()
			return
		}
	}
	t.Fatalf("no %q among %q", name, names(box))
}

func TestAMessageShowsAsLysMailMadeItWithItsAttachmentsAndActionsAndStaysUnread(t *testing.T) {
	m := newMailHarness(t, true)
	m.openMessage(Message{ID: 7, Subject: "Lunch"})
	if shownSubject(m) != "Lunch" || !m.q.view.Root().Visible() || m.q.mail.gone.Visible() {
		t.Fatalf("showing %q, view shown %t", m.q.view.Path(), m.q.view.Root().Visible())
	}
	if got := names(m.q.mail.files); len(got) != 2 {
		t.Fatalf("attachments offer %q, want the attachment and its Open", got)
	}
	want := []string{
		shelllocale.T("quick-look-mail-reply"), shelllocale.T("quick-look-mail-reply-all"), shelllocale.T("quick-look-mail-forward"), shelllocale.T("mail-archive"),
		shelllocale.T("quick-look-mail-trash"), shelllocale.T("quick-look-mail-mark-read"), shelllocale.T("mail-open"),
	}
	if got := names(m.q.mail.bar); !slices.Equal(got, want) {
		t.Fatalf("actions %q, want %q", got, want)
	}
	m.settle("the message with its remote pictures, unasked", func() bool { return shownText(m) == "Lunch at noon"+withPictures })
	if names(m.q.mail.files) == nil || names(m.q.mail.bar) == nil {
		t.Fatal("the message with its pictures lost its attachments or actions")
	}
	m.work.Wait()
	m.pump()
	if got := shownText(m); got != "Lunch at noon"+withPictures {
		t.Fatalf("once the first copy was discarded the message shown holds %q, want it with its pictures", got)
	}
	if slices.ContainsFunc(m.mail.called(), func(c string) bool { return c == "read [7] true" }) {
		t.Fatalf("peeking marked the message read: %q", m.mail.called())
	}
}

func TestAMessageMarkedReadOnlyWhenTheUserOptedIn(t *testing.T) {
	m := newMailHarness(t, true)
	m.marking = true
	m.openMessage(Message{ID: 7, Subject: "Lunch"})
	m.settle("the message marked read", func() bool { return slices.Contains(m.mail.called(), "read [7] true") })
	m.settle("the action offering unread", func() bool {
		return slices.Contains(names(m.q.mail.bar), shelllocale.T("quick-look-mail-mark-unread"))
	})
}

func TestAMessageGoneSaysItNoLongerExistsAndOffersNothing(t *testing.T) {
	m := newMailHarness(t, true)
	w := m.openMessage(Message{ID: 9, Subject: "Gone"})
	m.settle("the message said gone", func() bool { return m.q.mail.gone.Visible() })
	if m.q.view.Root().Visible() || m.q.mail.bar.Visible() || m.q.mail.files.Visible() {
		t.Fatal("a message gone shows a view, actions or attachments")
	}
	w.key(xkb.KeyEscape, 0)
	if m.q.Shown() || !w.closed {
		t.Fatal("Escape left a message gone open")
	}
}

func TestWithoutLysMailTheActionsAreLeftOut(t *testing.T) {
	m := newMailHarness(t, false)
	m.openMessage(Message{ID: 7, Subject: "Lunch"})
	if m.q.mail.bar.Visible() || len(names(m.q.mail.bar)) != 0 {
		t.Fatalf("lys-mail away, the actions %q show", names(m.q.mail.bar))
	}
	m.q.Close()
	m.open(m.text())
	if m.q.mail.bar.Visible() {
		t.Fatal("lys-mail away, a file offers Send by Mail")
	}
}

func TestAFileIsSentByMailAsItsPath(t *testing.T) {
	m := newMailHarness(t, true)
	path := m.text()
	m.open(path)
	press(t, m.q.mail.bar, shelllocale.T("quick-look-mail-send"))
	m.settle("the file composed", func() bool { return slices.Contains(m.mail.called(), fmt.Sprintf("compose [] [%s] ", path)) })
}

func TestAnAttachmentShowsInPlaceAndEscapeGoesBackToTheMessage(t *testing.T) {
	m := newMailHarness(t, true)
	w := m.openMessage(Message{ID: 7, Subject: "Lunch"})
	message := m.q.view.Path()
	press(t, m.q.mail.files, shelllocale.T("preview-attachment-show", i18n.Str("name", "data.bin ("+shelllocale.Desktop().ByteSize(4)+")")))
	m.settle("the attachment shown", func() bool {
		return filepath.Base(m.q.view.Path()) == "data.bin" && m.q.view.Renderer() != preview.Loading
	})
	if r := m.q.view.Renderer(); r != preview.Icon {
		t.Fatalf("an attachment that does not decode shows as %v, want its icon, name and size", r)
	}
	attachment := m.q.view.Path()
	w.key(xkb.KeyEscape, 0)
	if !m.q.Shown() || m.q.view.Path() != message {
		t.Fatalf("Escape from the attachment shows %q, open %t; want the message", m.q.view.Path(), m.q.Shown())
	}
	m.settle("the attachment discarded", func() bool {
		m.mail.mu.Lock()
		defer m.mail.mu.Unlock()
		return slices.Contains(m.mail.discarded, attachment)
	})
	w.key(xkb.KeyEscape, 0)
	if m.q.Shown() {
		t.Fatal("Escape over the message left Quick Look open")
	}
}

func TestArchivingStepsOnAndTheToastUndoesIt(t *testing.T) {
	m := newMailHarness(t, true)
	m.openMessage(Message{ID: 7, Subject: "Lunch"})
	press(t, m.q.mail.bar, shelllocale.T("mail-archive"))
	m.settle("the archive's toast", func() bool { return len(m.toasts) == 1 })
	if !slices.Contains(m.mail.called(), "move [7] archive") || m.toasts[0].text != shelllocale.T("quick-look-mail-archived") || m.toasts[0].undo == nil {
		t.Fatalf("archived: calls %q, toasts %+v", m.mail.called(), m.toasts)
	}
	if !slices.Equal(m.arrows, []xkb.Keysym{xkb.KeyDown}) {
		t.Fatalf("archiving stepped %v, want on to the next item", m.arrows)
	}
	m.toasts[0].undo()
	m.settle("the undo", func() bool { return slices.Contains(m.mail.called(), "restore [{7 INBOX}]") })
}

func TestRepliesGoToTheClientWithTheTokenAndAClientMissingIsToasted(t *testing.T) {
	m := newMailHarness(t, true)
	m.q.d.Mail.Token = func(then func(string)) { then("tok") }
	m.openMessage(Message{ID: 7, Subject: "Lunch"})
	press(t, m.q.mail.bar, shelllocale.T("quick-look-mail-reply-all"))
	m.settle("the reply", func() bool { return slices.Contains(m.mail.called(), "ReplyAll 7 tok") })
	press(t, m.q.mail.bar, shelllocale.T("mail-open"))
	m.settle("the client missing toasted", func() bool {
		return len(m.toasts) == 1 && m.toasts[0].text == shelllocale.T("dropdown-mail-client-missing") && m.toasts[0].undo == nil
	})
}

func TestSteppingToTheNextMessageShowsIt(t *testing.T) {
	m := newMailHarness(t, true)
	m.openMessage(Message{ID: 7, Subject: "Lunch"})
	m.q.Show(Item{Message: &Message{ID: 8, Subject: "Build"}})
	m.settle("the next message", func() bool { return shownSubject(m) == "Build" })
}

func TestLookingAtABurstStepsThroughItInItsOrder(t *testing.T) {
	m := newMailHarness(t, true)
	m.mail.messages[9] = "Third"
	m.q.LookMessages([]Message{{ID: 8, Subject: "Build"}, {ID: 7, Subject: "Lunch"}, {ID: 9, Subject: "Third"}}, 1)
	m.settle("the message looked at", func() bool { return shownSubject(m) == "Lunch" && len(m.windows) == 1 })
	w := m.windows[0]
	for _, step := range []struct {
		sym  xkb.Keysym
		want string
	}{{xkb.KeyDown, "Third"}, {xkb.KeyDown, "Third"}, {xkb.KeyUp, "Lunch"}, {xkb.KeyLeft, "Build"}, {xkb.KeyUp, "Build"}} {
		w.key(step.sym, 0)
		m.settle("the step to "+step.want, func() bool { return shownSubject(m) == step.want })
	}
	m.q.Close()
	m.q.LookMessages(nil, 0)
	if m.q.Shown() {
		t.Fatal("an empty list opened Quick Look")
	}
}

func TestAnAttachmentIsSavedWhereTheUserChoseAndSaid(t *testing.T) {
	m := newMailHarness(t, true)
	var asked []string
	dest := filepath.Join(t.TempDir(), "kept.bin")
	m.q.d.Mail.SaveAs = func(title, name string, chosen func(string)) {
		asked = append(asked, title+"|"+name)
		chosen(dest)
	}
	m.openMessage(Message{ID: 7, Subject: "Lunch"})
	save := shelllocale.T("quick-look-mail-attachment-save", i18n.Str("name", "data.bin"))
	press(t, m.q.mail.files, save)
	m.settle("the saved toast", func() bool { return len(m.toasts) == 1 })
	if !slices.Equal(asked, []string{save + "|data.bin"}) {
		t.Fatalf("asked %q, want the attachment's name", asked)
	}
	if want := shelllocale.T("quick-look-mail-attachment-saved", i18n.Str("name", "kept.bin")); m.toasts[0].text != want {
		t.Fatalf("toasted %q, want %q", m.toasts[0].text, want)
	}
	got, err := os.ReadFile(dest)
	if err != nil || string(got) != "\x00\x01\x02\x03" {
		t.Fatalf("saved %q, %v; want the attachment's bytes", got, err)
	}
	m.settle("the shelved copy discarded", func() bool {
		m.mail.mu.Lock()
		defer m.mail.mu.Unlock()
		return len(m.mail.discarded) > 0 && filepath.Base(m.mail.discarded[len(m.mail.discarded)-1]) == "data.bin"
	})
}

func TestAnAttachmentNotSavedIsToastedAndACancelFetchesNothing(t *testing.T) {
	m := newMailHarness(t, true)
	dest := filepath.Join(t.TempDir(), "missing", "kept.bin")
	cancel := true
	m.q.d.Mail.SaveAs = func(_, _ string, chosen func(string)) {
		if !cancel {
			chosen(dest)
		}
	}
	m.openMessage(Message{ID: 7, Subject: "Lunch"})
	save := shelllocale.T("quick-look-mail-attachment-save", i18n.Str("name", "data.bin"))
	press(t, m.q.mail.files, save)
	m.work.Wait()
	m.pump()
	if slices.Contains(m.mail.called(), "attachment 7 2") || len(m.toasts) != 0 {
		t.Fatalf("a cancelled save fetched or toasted: %q, %+v", m.mail.called(), m.toasts)
	}
	cancel = false
	press(t, m.q.mail.files, save)
	m.settle("the failure toasted", func() bool { return len(m.toasts) == 1 })
	if m.toasts[0].text != shelllocale.T("quick-look-mail-attachment-not-saved") {
		t.Fatalf("toasted %q", m.toasts[0].text)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("a failed save left %s: %v", dest, err)
	}
}

func TestWithoutAHostSaveNoAttachmentOffersSave(t *testing.T) {
	m := newMailHarness(t, true)
	m.openMessage(Message{ID: 7, Subject: "Lunch"})
	if slices.Contains(names(m.q.mail.files), shelllocale.T("quick-look-mail-attachment-save", i18n.Str("name", "data.bin"))) {
		t.Fatalf("attachments offer %q without SaveAs", names(m.q.mail.files))
	}
}

func TestTheWindowMakesRoomForTheMailRowsSoAPictureShowsAtItsSize(t *testing.T) {
	m := newMailHarness(t, true)
	data, err := os.ReadFile(m.pictureNamed("photo.png", 600, 400))
	if err != nil {
		t.Fatal(err)
	}
	m.mail.attachment, m.mail.attachmentData = "photo.png", data
	w := m.openMessage(Message{ID: 7, Subject: "Lunch"})
	press(t, m.q.mail.files, shelllocale.T("preview-attachment-show", i18n.Str("name", "photo.png ("+shelllocale.Desktop().ByteSize(uint64(len(data)))+")")))
	m.settle("the picture shown in the message's place", func() bool {
		return filepath.Base(m.q.view.Path()) == "photo.png" && m.q.view.Renderer() == preview.Image
	})
	rows := m.q.rows(m.q.box(m.output).X)
	if rows.Y <= 0 || !m.q.mail.bar.Visible() || !m.q.mail.files.Visible() {
		t.Fatalf("the actions and attachments take %v", rows)
	}
	content, _ := m.q.view.Shape().Fitted(m.q.fit(m.output), m.q.px(PageW))
	if content != image.Pt(600, 400) {
		t.Fatalf("the picture fits as %v, want its own 600x400", content)
	}
	framed := m.q.view.Framed(content)
	want := image.Pt(max(framed.X, rows.X), framed.Y+rows.Y)
	if w.size != want || m.framed() != want {
		t.Fatalf("the window is %v (computed %v), want %v: the picture framed %v and the rows %v", w.size, m.framed(), want, framed, rows)
	}
}

func TestATallPictureUnderTheMailRowsKeepsTheWindowWithinTheOutputsShare(t *testing.T) {
	m := newMailHarness(t, true)
	m.open(m.pictureNamed("tall.png", 400, 3000))
	box, rows := m.q.box(m.output), m.q.rows(m.q.box(m.output).X)
	if rows.Y <= 0 {
		t.Fatal("a file in Quick Look shows no Send by Mail row")
	}
	content, _ := m.q.view.Shape().Fitted(m.q.fit(m.output), m.q.px(PageW))
	if content.Y != box.Y-rows.Y {
		t.Fatalf("a tall picture fits %d high, want the share %d less the rows %d", content.Y, box.Y, rows.Y)
	}
	h := newHarness(t, options{})
	h.open(h.pictureNamed("tall.png", 400, 3000))
	if h.q.rows(box.X) != (image.Point{}) {
		t.Fatalf("without Mail the rows take %v", h.q.rows(box.X))
	}
	if plain, _ := h.q.view.Shape().Fitted(h.q.fit(h.output), h.q.px(PageW)); plain.Y != box.Y {
		t.Fatalf("without Mail a tall picture fits %d high, want the whole share %d", plain.Y, box.Y)
	}
}

func TestAMessageFileLysMailHoldsOffersReplyAndForward(t *testing.T) {
	m := newMailHarness(t, true)
	m.q.d.Mail.Token = func(then func(string)) { then("tok") }
	held := m.write("held.eml", []byte("From: grace@navy.example\r\nMessage-ID:\r\n <held@x>\r\nSubject: Hi\r\n\r\nMessage-ID: <body@x>\r\n"))
	m.open(held)
	m.settle("the answers offered", func() bool { return len(names(m.q.mail.bar)) == 3 })
	if got, want := names(m.q.mail.bar), []string{shelllocale.T("quick-look-mail-send"), shelllocale.T("quick-look-mail-reply"), shelllocale.T("quick-look-mail-forward")}; !slices.Equal(got, want) {
		t.Fatalf("actions %q, want %q", got, want)
	}
	press(t, m.q.mail.bar, shelllocale.T("quick-look-mail-forward"))
	m.settle("the forward", func() bool { return slices.Contains(m.mail.called(), "Forward 7 tok") })
	m.q.Close()
	for _, f := range []struct{ name, data, lookup string }{
		{"other.eml", "Message-ID: <other@x>\r\n\r\n", "by message id other@x"},
		{"none.eml", "Subject: no id\r\n\r\n", ""},
	} {
		path := m.write(f.name, []byte(f.data))
		m.open(path)
		if f.lookup != "" {
			m.settle("the lookup", func() bool { return slices.Contains(m.mail.called(), f.lookup) })
		}
		if got := names(m.q.mail.bar); !slices.Equal(got, []string{shelllocale.T("quick-look-mail-send")}) {
			t.Fatalf("%s: actions %q", f.name, got)
		}
		m.q.Close()
	}
	if slices.Contains(m.mail.called(), "by message id body@x") {
		t.Fatal("a Message-ID in the body was looked up")
	}
}

func TestAMessageWithoutRemotePicturesIsShownOnce(t *testing.T) {
	m := newMailHarness(t, true)
	m.openMessage(Message{ID: 8, Subject: "Build"})
	m.work.Wait()
	m.pump()
	if got := m.mail.called(); slices.Contains(got, "show 8 1") || !slices.Contains(got, "show 8 0") {
		t.Errorf("a message without remote pictures was shown by %q, want once, blocked", got)
	}
}
