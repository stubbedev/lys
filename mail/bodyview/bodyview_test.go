package bodyview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/body/bodytest"
	"github.com/stubbedev/lys/ui/fontfiles"
)

var look = htmlview.Look{Paper: htmlview.RGB{R: 1}, TextPx: 14}

func TestAnHTMLMessageIsItsMarkupAndPictures(t *testing.T) {
	pics := map[string][]byte{"cid:a": {1}}
	src, err := Source(body.Markup{HTML: []byte("<p>hi</p>"), Pictures: pics}, look, time.UTC)
	if err != nil || string(src.HTML) != "<p>hi</p>" || len(src.Resources) != 1 || src.Look != look {
		t.Errorf("the markup became %+v, %v", src, err)
	}
}

func TestAPlainMessageIsItsEscapedTextAndColoursNothing(t *testing.T) {
	src, err := Source(body.Text{Text: []byte("a <b> & c")}, look, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	page := string(src.HTML)
	if !strings.Contains(page, "a &lt;b&gt; &amp; c") || strings.Contains(page, "<b>") {
		t.Errorf("the text is not escaped in %q", page)
	}
	if strings.Contains(page, "color") || strings.Contains(page, "background") {
		t.Errorf("the page colours itself: %q", page)
	}
	if src.Look != look {
		t.Errorf("the look %+v, want %+v", src.Look, look)
	}
}

func TestAPlainMessagesControlCharactersAreLeftOut(t *testing.T) {
	src, err := Source(body.Text{Text: []byte("a\tb\r\nc\fd\x01\x1b[1me\u0085\x7f")}, look, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if page := string(src.HTML); !strings.Contains(page, ">a\tb\nc\nd[1me</div>") {
		t.Errorf("the page is %q, want the text with its tab and breaks and no other control character", page)
	}
}

func TestALongLogIsLaidOutInParts(t *testing.T) {
	const most = 200 << 20
	log := strings.Repeat("Mar 02 10:00:00 host unit[17]: a line of a log as long as they are\r\n", 300<<10/70)
	src, err := Source(body.Text{Text: []byte(log)}, look, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	l := layout(t)
	prepare := func(src htmlview.Source) {
		if _, err := htmlview.Prepare(context.Background(), src, l.Host, l.At); err != nil {
			t.Fatal(err)
		}
	}
	short := src
	short.HTML = []byte("the fonts are read")
	got := testbuild.AllocatedAfter(func() { prepare(short) }, func() { prepare(src) }).Bytes
	if got > most {
		t.Errorf("laying out %d bytes of text allocated %d MiB, want at most %d", len(log), got>>20, most>>20)
	}
}

func TestAnythingElseIsRefused(t *testing.T) {
	if _, err := Source(nil, look, time.UTC); err == nil {
		t.Error("no message was shown")
	}
}

func layout(t *testing.T) Layout {
	t.Helper()
	fonts := htmlview.NewFonts(fontfiles.Installed{}, func() htmlview.Families { return htmlview.FamiliesOf(config.DefaultsGeneral()) }, log.New(io.Discard, "", 0))
	mem := new(memory.Shared)
	t.Cleanup(func() {
		if err := mem.Close(); err != nil {
			t.Error(err)
		}
	})
	return Layout{Look: look, Host: htmlview.Host{Fonts: fonts, Memory: mem}, At: htmlview.Viewport{Width: 400, DPR: 1}, Zone: time.UTC}
}

const htmlMessage = "From: a@example.com\r\nSubject: Hi\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<p style=\"height:120px\">Hello</p>"

func TestAMessageFileIsMadeSafeAndLaidOut(t *testing.T) {
	m, err := File(context.Background(), strings.NewReader(htmlMessage), layout(t))
	if err != nil {
		t.Fatal(err)
	}
	if m.Document.Height() < 120 {
		t.Errorf("the message is %v tall, want its 120 px paragraph", m.Document.Height())
	}
	if len(m.Attachments) != 0 {
		t.Errorf("a message of no attachments lists %+v", m.Attachments)
	}
}

func TestABlockedRemotePictureKeepsItsSizedBox(t *testing.T) {
	const raw = "From: a@example.com\r\nSubject: Logo\r\nMIME-Version: 1.0\r\nContent-Type: text/html\r\n\r\n" + `<body style="margin:0"><img src="https://example.com/logo.png" alt="Logo" width=100 height=40></body>`
	m, err := File(context.Background(), strings.NewReader(raw), layout(t))
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Document.Height(); got != 40 {
		t.Errorf("a blocked 100x40 picture leaves the message %v tall, want 40", got)
	}
}

func TestAMessageFileListsItsAttachmentsAndHandsEachOver(t *testing.T) {
	eml := bodytest.Attaching("notes.txt", mediatype.Text, []byte("Attached notes"))
	m, err := File(context.Background(), bytes.NewReader(eml), layout(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Attachments) != 1 || m.Attachments[0].Name != "notes.txt" || m.Attachments[0].Size != int64(len("Attached notes")) {
		t.Fatalf("the message lists %+v, want notes.txt of 14 bytes", m.Attachments)
	}
	data, err := Attachment(context.Background(), bytes.NewReader(eml), m.Attachments[0].Part)
	if err != nil || string(data) != "Attached notes" {
		t.Errorf("the attachment is %q, %v", data, err)
	}
}

func TestAnAttachmentTheMessageDoesNotHoldIsRefused(t *testing.T) {
	eml := bodytest.Attaching("notes.txt", mediatype.Text, []byte("Attached notes"))
	if _, err := Attachment(context.Background(), bytes.NewReader(eml), "9"); !errors.Is(err, body.ErrNoPart) {
		t.Errorf("a part the message does not hold: %v, want ErrNoPart", err)
	}
	if _, err := Attachment(context.Background(), bytes.NewReader(eml), "../1"); err == nil {
		t.Error("a malformed part was handed over")
	}
	zeros := io.LimitReader(zeroReader{}, body.MaxMessage+1)
	if _, err := Attachment(context.Background(), zeros, "1"); !errors.Is(err, body.ErrTooLarge) {
		t.Errorf("an attachment of a message past the limit: %v, want ErrTooLarge", err)
	}
}

func readAndLaidOut(r io.Reader, l Layout) (Message, error) {
	f, err := Read(r, nil)
	if err != nil {
		return Message{}, err
	}
	return f.LayOut(context.Background(), l)
}

func TestAFormTakesItsRemotePicturesAndIsThenWhole(t *testing.T) {
	remote := []string{"https://pics.example/a.png", "https://pics.example/b.png"}
	d, err := body.Show([]byte("Content-Type: text/html\r\n\r\n<img src=\"" + remote[0] + "\"><img src=\"" + remote[1] + "\">"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := Read(bytes.NewReader(d.Message), d.Remote)
	if err != nil || !slices.Equal(f.Remote(), remote) || f.Size() != len(d.Message) {
		t.Fatalf("the form awaits %q in %d bytes, %v, want %q in %d", f.Remote(), f.Size(), err, remote, len(d.Message))
	}
	picture := []byte("a picture")
	whole := f.With(map[string][]byte{body.RemotePicture(1): picture})
	if len(whole.Remote()) != 0 || whole.Size() != f.Size()+len(picture) {
		t.Errorf("with its pictures the form awaits %q in %d bytes", whole.Remote(), whole.Size())
	}
	if shown := whole.shown.(body.Markup).Pictures; len(shown) != 1 || string(shown[body.RemotePicture(1)]) != string(picture) {
		t.Errorf("the form's pictures are %q", shown)
	}
	if len(f.Remote()) != len(remote) || len(f.shown.(body.Markup).Pictures) != 0 {
		t.Error("the form it was made of changed")
	}
}

func TestADisplayMessageIsLaidOutAndAnythingElseIsRefused(t *testing.T) {
	d, err := body.Show([]byte(htmlMessage))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readAndLaidOut(bytes.NewReader(d.Message), layout(t)); err != nil {
		t.Errorf("the display form: %v", err)
	}
	if _, err := readAndLaidOut(strings.NewReader(htmlMessage), layout(t)); !errors.Is(err, body.ErrNoDisplay) {
		t.Errorf("a message not in display form: %v, want ErrNoDisplay", err)
	}
}

func TestAMessagePastItsLimitIsRefusedUnparsed(t *testing.T) {
	zeros := io.LimitReader(zeroReader{}, body.MaxMessage+1)
	if _, err := File(context.Background(), zeros, layout(t)); !errors.Is(err, body.ErrTooLarge) {
		t.Errorf("a message past the limit: %v, want ErrTooLarge", err)
	}
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

func TestShowingIsBoundedByTheDeadlineAndAPanicIsTheMessagesError(t *testing.T) {
	var deadline time.Time
	_, err := guarded(context.Background(), func(ctx context.Context) (*htmlview.Document, error) {
		deadline, _ = ctx.Deadline()
		panic("bad table")
	})
	if !errors.Is(err, ErrPanicked) || !strings.Contains(err.Error(), "bad table") {
		t.Errorf("a panic became %v", err)
	}
	if deadline.IsZero() || time.Until(deadline) > Deadline {
		t.Errorf("the showing's deadline is %v, want within %v", deadline, Deadline)
	}
	if doc, err := guarded(context.Background(), func(context.Context) (*htmlview.Document, error) { return &htmlview.Document{}, nil }); err != nil || doc == nil {
		t.Errorf("a showing that does not panic gave %v, %v", doc, err)
	}
}

func TestAMessageThatIsNotLaidOutShowsTheBeginningOfItsText(t *testing.T) {
	long := strings.Repeat("word ", beginningBytes)
	whole := body.Markup{HTML: []byte("<h1>Title</h1><p>" + long + "</p>"), Notices: []body.Notice{body.NoticeSigned}}
	doc := &htmlview.Document{}
	for name, first := range map[string]func() error{
		"out of time": func() error { return fmt.Errorf("laying out: %w", context.DeadlineExceeded) },
		"a panic":     func() error { panic("bad table") },
	} {
		var laid []body.Shown
		m, err := laidOut(context.Background(), whole, func(_ context.Context, shown body.Shown) (*htmlview.Document, error) {
			laid = append(laid, shown)
			if len(laid) == 1 {
				return nil, first()
			}
			return doc, nil
		})
		if err != nil || m.Document != doc || m.LayoutErr == nil || len(laid) != 2 {
			t.Fatalf("%s: %+v, %v after %d layouts", name, m, err, len(laid))
		}
		text, ok := laid[1].(body.Text)
		if !ok || !strings.HasPrefix(string(text.Text), "Title\n\nword word") || len(text.Text) > beginningBytes || !slices.Equal(text.Notices, []body.Notice{body.NoticeSigned, body.NoticeTextOnly}) {
			t.Errorf("%s: then laid out %.60q of %d bytes with %q", name, text.Text, len(text.Text), text.Notices)
		}
	}
}

func TestAMessageItsReaderLeftOrThatDoesNotReadIsNotLaidOutAgain(t *testing.T) {
	left, leave := context.WithCancel(context.Background())
	leave()
	for name, c := range map[string]struct {
		ctx context.Context
		err error
	}{"left": {left, context.Canceled}, "damaged": {context.Background(), body.ErrDamaged}} {
		n := 0
		_, err := laidOut(c.ctx, body.Text{}, func(context.Context, body.Shown) (*htmlview.Document, error) { n++; return nil, c.err })
		if !errors.Is(err, c.err) || n != 1 {
			t.Errorf("%s: %v after %d layouts", name, err, n)
		}
	}
}

func TestEveryNoticeHasItsWords(t *testing.T) {
	for _, n := range body.Notices {
		src, err := Source(body.Text{Text: []byte("hello"), Notices: []body.Notice{n}}, look, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		if noticeMessages[n] == "" || !strings.Contains(string(src.HTML), shelllocale.T(noticeMessages[n])) || strings.Contains(string(src.HTML), noticeMessages[n]) {
			t.Errorf("%s says %q", n, src.HTML)
		}
	}
}

func TestAMessageFileIsReadIntoOneBuffer(t *testing.T) {
	const size = 4 << 20
	path := filepath.Join(t.TempDir(), "message.eml")
	if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var raw []byte
	if got := testbuild.Allocated(func() { raw, err = readCapped(f, size) }).Bytes; err != nil || len(raw) != size || got > size+size/8 {
		t.Errorf("reading %d bytes allocates %d and gives %d, %v", size, got, len(raw), err)
	}
}
