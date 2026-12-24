package preview

import (
	"bytes"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/dochelper/dochelpertest"
	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/mail/body/bodytest"
	"github.com/stubbedev/lys/ui/fontfiles"
	"github.com/stubbedev/lys/ui/widget"
)

const emlMessage = "From: a@example.com\r\nSubject: Digest\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" +
	`<p style="height:150px">Hello</p><a href="https://example.com/x">x</a>`

func messageFonts(t *testing.T) *htmlview.Fonts {
	return htmlview.NewFonts(fontfiles.Installed{}, func() htmlview.Families { return htmlview.FamiliesOf(config.DefaultsGeneral()) }, log.New(&logtest.Log{}, "", 0))
}

func TestAMessageFileShowsLaidOutAsLysMailShowsMail(t *testing.T) {
	h := newHarness(t)
	h.src.Fonts = messageFonts(t)
	v := h.view(nil)
	h.show(v, writeFile(t, filepath.Join(t.TempDir(), "digest.eml"), []byte(emlMessage)))
	if got := v.Renderer(); got != Message {
		t.Fatalf("a message file shows as %v, want %v", got, Message)
	}
	doc := v.mail.doc.Document()
	if doc == nil || doc.Height() < 150 {
		t.Fatalf("the message shows %v, want its 150 px paragraph laid out", doc)
	}
	if got := doc.Viewport().Width; got != 320 {
		t.Errorf("the message is laid out %v px wide, want the 320 px Text box", got)
	}
}

// A message file in a host without fonts, or in a view at no scale,
// shows its thumbnail, which lys-docthumb draws as lys-mail shows it,
// else its icon; never pages from the helper, nor a failure.
func TestAMessageFileShowsItsThumbnailWithoutFontsOrAScale(t *testing.T) {
	for name, c := range map[string]struct {
		fonts bool
		edit  func(*Config)
	}{
		"no fonts": {false, func(c *Config) { c.Pages = true }},
		"no scale": {true, func(c *Config) { c.Scale, c.Pages = nil, true }},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.src.Documents = dochelper.Opener(dochelpertest.Installed(t))
			if c.fonts {
				h.src.Fonts = messageFonts(t)
			}
			v := h.view(c.edit)
			h.show(v, writeFile(t, filepath.Join(t.TempDir(), "digest.eml"), []byte(emlMessage)))
			if got := v.Renderer(); got != Icon {
				t.Errorf("the message file shows as %v, want its thumbnail, else its icon", got)
			}
			if got := v.Opened(); got != (dochelper.Opening{}) {
				t.Errorf("the message file opened %+v in the helper, want none", got)
			}
		})
	}
}

func attachmentButtons(v *View) []*widget.Button {
	return treetest.All[*widget.Button](v.mail.files)
}

// A message file lists each attachment it carries under it, by name and
// size; one opens in its place, and Escape goes back to the message,
// removing its file.
func TestAMessageFilesAttachmentsListUnderItAndOpenInItsPlace(t *testing.T) {
	h := newHarness(t)
	h.src.Fonts = messageFonts(t)
	v := h.view(nil)
	eml := writeFile(t, filepath.Join(t.TempDir(), "notes.eml"), bodytest.Attaching("notes.txt", mediatype.Text, []byte("Attached notes")))
	h.show(v, eml)
	if got := v.Renderer(); got != Message {
		t.Fatalf("the message file shows as %v, want %v", got, Message)
	}
	buttons := attachmentButtons(v)
	want := shelllocale.T("preview-attachment-show", i18n.Str("name", "notes.txt ("+shelllocale.Desktop().ByteSize(14)+")"))
	if !v.mail.files.Visible() || len(buttons) != 1 || buttons[0].AccessibleName() != want {
		t.Fatalf("the attachments row shows %v with %d buttons, want one saying %q", v.mail.files.Visible(), len(buttons), want)
	}
	buttons[0].OnClick()
	h.until("the attachment", func() bool { return v.Path() != eml && v.Renderer() != Loading })
	if v.Renderer() != Text || v.Name() != "notes.txt" || filepath.Base(v.Path()) != "notes.txt" {
		t.Fatalf("the attachment shows as %v named %q at %s, want notes.txt's text", v.Renderer(), v.Name(), v.Path())
	}
	if data, err := os.ReadFile(v.Path()); err != nil || string(data) != "Attached notes" {
		t.Errorf("the attachment's file holds %q, %v", data, err)
	}
	at := filepath.Dir(v.Path())
	if !v.Key(xkb.KeyEscape) {
		t.Fatal("Escape did nothing on the attachment")
	}
	h.until("the message again", func() bool { return v.Path() == eml && v.Renderer() != Loading })
	if v.Renderer() != Message || len(attachmentButtons(v)) != 1 {
		t.Errorf("after Escape the view shows %v with %d attachments, want the message with its one", v.Renderer(), len(attachmentButtons(v)))
	}
	h.until("the attachment's directory gone", func() bool {
		_, err := os.Stat(at)
		return errors.Is(err, fs.ErrNotExist)
	})
}

func TestAMessageFileOfNoAttachmentsListsNone(t *testing.T) {
	h := newHarness(t)
	h.src.Fonts = messageFonts(t)
	v := h.view(nil)
	h.show(v, writeFile(t, filepath.Join(t.TempDir(), "notes.eml"), bodytest.Attaching("notes.txt", mediatype.Text, []byte("x"))))
	h.show(v, writeFile(t, filepath.Join(t.TempDir(), "digest.eml"), []byte(emlMessage)))
	if v.Renderer() != Message || v.mail.files.Visible() || len(attachmentButtons(v)) != 0 {
		t.Errorf("a message of no attachments shows %v, its row %v with %d buttons, want none", v.Renderer(), v.mail.files.Visible(), len(attachmentButtons(v)))
	}
}

// An attachment that cannot be handed over (here as the file changed
// under the view and holds it no more) is said over the message, in the
// user's language, naming it; the message stays, and the notice goes
// when the next message shows.
func TestAMessageFilesAttachmentThatDoesNotOpenIsSaid(t *testing.T) {
	h := newHarness(t)
	h.src.Fonts = messageFonts(t)
	v := h.view(nil)
	dir := t.TempDir()
	eml := writeFile(t, filepath.Join(dir, "notes.eml"), bodytest.Attaching("notes.txt", mediatype.Text, []byte("Attached notes")))
	h.show(v, eml)
	buttons := attachmentButtons(v)
	if len(buttons) != 1 {
		t.Fatalf("the message lists %d attachments, want 1", len(buttons))
	}
	writeFile(t, eml, []byte(emlMessage))
	buttons[0].OnClick()
	want := shelllocale.T("preview-attachment-failed", i18n.Str("name", "notes.txt"))
	h.until("the failure said", func() bool { return v.mail.notice.Visible() })
	if v.mail.notice.Text() != want || v.Renderer() != Message || v.Path() != eml {
		t.Fatalf("the notice reads %q over %v of %s, want %q over the message", v.mail.notice.Text(), v.Renderer(), v.Path(), want)
	}
	h.show(v, writeFile(t, filepath.Join(dir, "other.eml"), bodytest.Attaching("other.txt", mediatype.Text, []byte("x"))))
	if v.mail.notice.Visible() {
		t.Error("the notice outlived its message")
	}
}

func TestAMessageFilesInlinePictureIsNoAttachment(t *testing.T) {
	h := newHarness(t)
	h.src.Fonts = messageFonts(t)
	v := h.view(nil)
	eml := "From: a@example.org\r\nContent-Type: multipart/related; boundary=r\r\n\r\n" +
		"--r\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<img src=\"cid:pic@x\">\r\n" +
		"--r\r\nContent-Type: image/png\r\nContent-ID: <pic@x>\r\nContent-Transfer-Encoding: base64\r\n\r\niVBORw0KGgo=\r\n--r--\r\n"
	h.show(v, writeFile(t, filepath.Join(t.TempDir(), "inline.eml"), []byte(eml)))
	if v.Renderer() != Message || v.mail.files.Visible() || len(attachmentButtons(v)) != 0 {
		t.Errorf("a message drawing its one picture inline shows %v, its row %v with %d buttons, want none", v.Renderer(), v.mail.files.Visible(), len(attachmentButtons(v)))
	}
}

// The box shows 320 px of the message, laid out once for them: the first
// frame does not lay it out again.
func TestAMessageFileWiderThanTheBoxIsScrolledToSideways(t *testing.T) {
	h := newHarness(t)
	h.src.Fonts = messageFonts(t)
	v := h.view(nil)
	h.show(v, writeFile(t, filepath.Join(t.TempDir(), "wide.eml"), []byte("Content-Type: text/html\r\n\r\n<body style=\"margin:0\"><table width=\"1000\"><tr><td>x</td></tr></table>")))
	doc := v.mail.doc.Document()
	at := doc.Viewport()
	v.mail.page.Arrange(render.Rect{W: 320, H: 200})
	if got := doc.Viewport(); got != at {
		t.Errorf("loaded for %+v, the message is laid out again for %+v", at, got)
	}
	if got := v.mail.page.AxisRange(widget.Row); got.Total != 700 || got.Page != 320 {
		t.Errorf("across, the message scrolls %+v, want 700 px in 320", got)
	}
	h.show(v, writeFile(t, filepath.Join(t.TempDir(), "digest.eml"), []byte(emlMessage)))
	v.mail.page.Arrange(render.Rect{W: 320, H: 200})
	if got := v.mail.page.AxisRange(widget.Row); got.Overflows() {
		t.Errorf("across, a message that fits scrolls %+v", got)
	}
}

func TestAMessagesPictureComesToTheViewThatShowsIt(t *testing.T) {
	h := newHarness(t)
	h.src.Fonts = messageFonts(t)
	v := h.view(nil)
	h.show(v, writeFile(t, filepath.Join(t.TempDir(), "menu.eml"), bodytest.Sample(pngData(t, gradient(400, 400)))))
	v.mail.doc.Arrange(render.Rect{W: 320, H: 200})
	paint := func() []byte {
		buf := make([]byte, render.Stride(320)*200)
		v.mail.doc.Paint(render.New(buf, render.Stride(320), 320, 200))
		return buf
	}
	empty := paint()
	h.until("the message's picture", func() bool { return !bytes.Equal(paint(), empty) })
}
