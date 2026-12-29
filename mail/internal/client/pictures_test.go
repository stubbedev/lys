package client

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/mail"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/compose"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// pngFile is a w x h picture of a gradient saved as name, and its
// bytes.
func pngFile(t *testing.T, name string, w, h int) (string, []byte) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{R: uint8(255 * x / w), G: uint8(255 * y / h), B: 160, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, buf.Bytes()
}

// dropOnText drops the files at paths on the message's text.
func (hs *harness) dropOnText(paths ...string) {
	uris := make([]string, len(paths))
	for i, p := range paths {
		uris[i] = transfer.FileURI(p)
	}
	hs.do(func() {
		pane := hs.c.composer.textPane
		b := pane.Bounds()
		pane.Drop(mediatype.URIList, []byte(strings.Join(uris, "\r\n")+"\r\n"), widget.Point{X: b.X + 4, Y: b.Y + 4})
	})
}

// pictures are the pictures of the message's text.
func (hs *harness) pictures(v composeView) []richtext.Picture {
	var out []richtext.Picture
	hs.run(func() { out = v.text.Document().Pictures() })
	return out
}

// writingPictures is a new message to Grace laid out in a window.
func writingPictures(t *testing.T) (*harness, composeView) {
	t.Helper()
	hs := newHarness(t, composingMail(t))
	m := writeTo(t, hs, "Look:\n")
	hs.resize(1200, 900)
	return hs, m
}

// built is the message the service builds of d, as it places what d
// carries: under a Content-ID inline, else attached.
func built(t *testing.T, d mailapi.Draft, files []sentFile) []byte {
	t.Helper()
	m := compose.Message{
		From: mail.Address{Address: d.From}, To: []mail.Address{{Address: "grace@navy.example"}}, Subject: d.Subject,
		Text: d.Text, HTML: d.HTML, Date: time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC), MessageID: "1@work.example",
	}
	for i, f := range files {
		media, err := compose.ParseMediaType(f.media)
		if err != nil {
			t.Fatal(err)
		}
		a := compose.Attachment{Name: f.name, Type: media, Data: []byte(f.data)}
		if cid := d.Files[i].ContentID; cid != "" {
			m.Pictures = append(m.Pictures, compose.Picture{ContentID: cid, Attachment: a})
			continue
		}
		m.Attachments = append(m.Attachments, a)
	}
	raw, err := compose.Build(m, compose.Submission)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestAPictureDroppedOnTheTextGoesInItAndShowsDrawnNotListed(t *testing.T) {
	hs, m := writingPictures(t)
	path, data := pngFile(t, "cat.png", 40, 30)
	hs.dropOnText(path)
	pics := hs.pictures(m)
	if len(pics) != 1 || pics[0].Name() != "cat.png" || !body.ValidContentID(pics[0].ID()) {
		t.Fatalf("a picture dropped on the text shows %+v", pics)
	}
	if got := hs.attachedNames(m); len(got) != 0 {
		t.Errorf("a picture in the text is listed among the attachments %q", got)
	}
	hs.run(func() {
		hs.layOut()
		if len(treetest.All[*widget.Image](m.text)) != 1 {
			t.Error("the picture in the text shows no pixels")
		}
	})
	hs.composeKey(m, xkb.KeyReturn, app.ModCtrl)
	sent := hs.mail.compose().sent
	if len(sent) != 1 {
		t.Fatalf("sent %d; toasts %q", len(sent), hs.toasts)
	}
	d := sent[0]
	if len(d.Files) != 1 || d.Files[0].ContentID != pics[0].ID() || d.files[0].data != string(data) || d.files[0].media != mediatype.PNG {
		t.Fatalf("the picture went as %+v", d.Files)
	}
	if !strings.Contains(d.HTML, `src="cid:`+pics[0].ID()+`"`) || !strings.Contains(d.Text, "[picture: cat.png]") {
		t.Fatalf("the HTML %q and the text %q do not show the picture", d.HTML, d.Text)
	}
	shown, err := body.Show(built(t, d.Draft, d.files))
	if err != nil {
		t.Fatal(err)
	}
	if len(shown.Attachments) != 0 {
		t.Errorf("the message sent lists %+v", shown.Attachments)
	}
	display, err := body.ReadDisplay(shown.Message)
	if err != nil {
		t.Fatal(err)
	}
	if markup, ok := display.(body.Markup); !ok || !bytes.Equal(markup.Pictures[body.ContentURL(pics[0].ID())], data) {
		t.Errorf("the message sent shows %T without the picture drawn", display)
	}
}

func TestAFileNotAPictureDroppedOnTheTextIsAttached(t *testing.T) {
	hs, m := writingPictures(t)
	path := filepath.Join(t.TempDir(), "plan.txt")
	if err := os.WriteFile(path, []byte("the plan\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	hs.dropOnText(path)
	if got := hs.pictures(m); len(got) != 0 {
		t.Fatalf("a text file dropped on the text shows as %+v", got)
	}
	if got := hs.attachedNames(m); len(got) != 1 || !strings.HasPrefix(got[0], "plan.txt (") {
		t.Fatalf("a text file dropped on the text attached %q", got)
	}
	d := sendNow(t, hs, m)
	if len(d.Files) != 1 || d.Files[0].ContentID != "" || d.HTML != "" {
		t.Errorf("the file went as %+v with the HTML %q", d.Files, d.HTML)
	}
}

func TestAPictureDroppedBesideTheTextIsAttached(t *testing.T) {
	hs, m := writingPictures(t)
	path, _ := pngFile(t, "cat.png", 4, 4)
	hs.do(func() {
		m.root.(*composePane).Drop(mediatype.URIList, []byte(transfer.FileURI(path)+"\r\n"), widget.Point{})
	})
	if got := hs.pictures(m); len(got) != 0 {
		t.Fatalf("a picture dropped beside the text shows in it as %+v", got)
	}
	if got := hs.attachedNames(m); len(got) != 1 || !strings.HasPrefix(got[0], "cat.png (") {
		t.Fatalf("a picture dropped beside the text attached %q", got)
	}
}

func TestAPictureTakenOutOfTheTextIsNotSentAndUndoBringsItBack(t *testing.T) {
	hs, m := writingPictures(t)
	path, _ := pngFile(t, "cat.png", 4, 4)
	hs.dropOnText(path)
	hs.do(func() {
		m.text.Select(0, len([]rune(m.text.Text())))
		m.text.KeyAction(widget.KeyDelete, 0)
	})
	if got := hs.attachedNames(m); len(got) != 0 {
		t.Errorf("a picture deleted from the text is listed %q", got)
	}
	hs.do(func() { m.text.SetText("No picture") })
	d := sendNow(t, hs, m)
	if len(d.Files) != 0 || len(d.Parts) != 0 || strings.Contains(d.HTML, urischeme.CID) {
		t.Fatalf("a picture deleted from the text went as %+v %+v in %q", d.Files, d.Parts, d.HTML)
	}

	hs, m = writingPictures(t)
	hs.dropOnText(path)
	hs.do(func() {
		m.text.RemovePictures(func(richtext.Picture) bool { return true })
		m.text.Undo()
	})
	if d := sendNow(t, hs, m); len(d.Files) != 1 || d.Files[0].ContentID == "" {
		t.Fatalf("a picture deleted and undone went as %+v", d.Files)
	}
}

func TestAPictureUndoneAfterItsDraftIsReplacedIsSentFromACopy(t *testing.T) {
	hs, m := writingPictures(t)
	path, _ := pngFile(t, "cat.png", 4, 4)
	hs.dropOnText(path)
	hs.composeKey(m, 's', app.ModCtrl)
	draft := hs.mail.compose().nextDraft
	hs.mail.set(func() { hs.mail.parts[fmt.Sprintf("%d/2", draft)] = string(pngIn(red)) })
	hs.do(func() { m.text.RemovePictures(func(richtext.Picture) bool { return true }) })
	hs.composeKey(m, 's', app.ModCtrl)
	hs.mail.set(func() { delete(hs.mail.parts, fmt.Sprintf("%d/2", draft)) })
	hs.do(func() { m.text.Undo() })
	d := sendNow(t, hs, m)
	files := hs.mail.compose().sent[0].files
	if len(d.Parts) != 0 || len(files) != 1 || files[0].data != string(pngIn(red)) || d.Files[0].ContentID == "" {
		t.Errorf("the picture undone goes as %+v and the parts %+v", files, d.Parts)
	}
}

func TestADraftIsSavedWithoutAPictureThatCannotBeKept(t *testing.T) {
	hs, m := writingPictures(t)
	path, _ := pngFile(t, "cat.png", 4, 4)
	hs.dropOnText(path)
	hs.composeKey(m, 's', app.ModCtrl)
	hs.do(func() { m.text.RemovePictures(func(richtext.Picture) bool { return true }) })
	hs.composeKey(m, 's', app.ModCtrl)
	if saved := hs.mail.compose().saved; len(saved) != 2 || len(saved[1].Parts)+len(saved[1].files) != 0 {
		t.Errorf("saved %+v", saved)
	}
	if !strings.Contains(hs.logged.String(), "keep cat.png of the draft") {
		t.Errorf("logs %q", hs.logged)
	}
}

func TestAPictureInTheTextIsAttachedInsteadAndShownInTheTextAgain(t *testing.T) {
	hs, m := writingPictures(t)
	path, _ := pngFile(t, "cat.png", 4, 4)
	hs.dropOnText(path)
	var attach *widget.Button
	hs.run(func() { attach = hs.c.composer.format.attach })
	if hs.visible(attach) {
		t.Error("attaching the picture is offered with no picture selected")
	}
	hs.do(func() {
		doc := m.text.Document()
		for i := range doc.Len() {
			if _, ok := doc.Block(i).Picture(); ok {
				at := doc.Offset(richtext.Pos{Block: i})
				m.text.Select(at, at+1)
			}
		}
	})
	if !hs.visible(attach) {
		t.Fatal("attaching the picture is not offered with it selected")
	}
	hs.do(func() { attach.OnClick() })
	if got := hs.pictures(m); len(got) != 0 {
		t.Fatalf("the picture attached instead still shows in the text: %+v", got)
	}
	if got := hs.attachedNames(m); len(got) != 1 || !strings.HasPrefix(got[0], "cat.png (") {
		t.Fatalf("the picture attached instead is listed %q", got)
	}
	show := locale.T().Get("mail-compose-show-inline", i18n.Str("name", "cat.png"))
	hs.do(func() { treetest.Button(t, m.root, show).OnClick() })
	if got := hs.pictures(m); len(got) != 1 || got[0].Name() != "cat.png" {
		t.Fatalf("the attachment shown in the text again is %+v", got)
	}
	if got := hs.attachedNames(m); len(got) != 0 {
		t.Errorf("the picture shown in the text again is still listed %q", got)
	}
	d := sendNow(t, hs, m)
	if len(d.Files) != 1 || d.Files[0].ContentID != hs.pictures(m)[0].ID() {
		t.Fatalf("the picture went as %+v", d.Files)
	}
}

// pictureFiles are pictures of the sizes given, by path.
type pictureFiles map[string]int64

func (f pictureFiles) Inspect(path string) (LocalFile, error) {
	return LocalFile{Size: f[path], Media: mediatype.PNG}, nil
}

func (pictureFiles) Open(path string) (*os.File, error) { return nil, os.ErrNotExist }

func TestAPicturePastWhatAMessageCarriesIsRefused(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.do(func() { hs.c.cfg.Files = pictureFiles{"/a.png": compose.MaxAttached, "/b.png": 1} })
	m := writeTo(t, hs, "Look:\n")
	hs.resize(1200, 900)
	hs.dropOnText("/a.png")
	if got := hs.pictures(m); len(got) != 1 {
		t.Fatalf("a picture of what a message carries shows %+v; toasts %q", got, hs.toasts)
	}
	hs.dropOnText("/b.png")
	tooLarge := locale.T().Get("mail-compose-too-large", i18n.Str("size", shelllocale.Desktop().ByteSize(compose.MaxAttached)))
	if got := hs.pictures(m); len(got) != 1 || hs.toasts[len(hs.toasts)-1] != tooLarge {
		t.Fatalf("a picture one byte past what a message carries: shows %+v, toasts %q", got, hs.toasts)
	}
}

func TestAPictureNamingNoPartIsNeverSent(t *testing.T) {
	hs, m := writingPictures(t)
	hs.do(func() {
		doc, err := richtext.ParseHTML(`<div>Look:</div><div><img src="cid:ghost@elsewhere.example" alt="ghost.png"></div>`)
		if err != nil {
			t.Fatal(err)
		}
		m.text.SetDocument(doc)
	})
	d := sendNow(t, hs, m)
	if strings.Contains(d.HTML, "ghost") || strings.Contains(d.Text, "ghost") || len(d.Files)+len(d.Parts) != 0 {
		t.Fatalf("a picture of no part went as the HTML %q, the text %q, %+v %+v", d.HTML, d.Text, d.Files, d.Parts)
	}
}

func TestAPictureInADraftStaysInTheTextAcrossSavesAndAResume(t *testing.T) {
	hs, m := writingPictures(t)
	path, data := pngFile(t, "cat.png", 4, 4)
	hs.dropOnText(path)
	id := hs.pictures(m)[0].ID()
	hs.composeKey(m, 's', app.ModCtrl)
	hs.composeKey(m, 's', app.ModCtrl)
	saved := hs.mail.compose().saved
	if len(saved) != 2 || len(saved[0].Files) != 1 || saved[0].Files[0].ContentID != id {
		t.Fatalf("the first save carries %+v", saved[0].Files)
	}
	if len(saved[1].Files) != 0 || !slices.Equal(saved[1].Parts, []mailapi.Part{{Message: 901, Part: "2", ContentID: id}}) || !strings.Contains(saved[1].HTML, urischeme.CID+id) {
		t.Fatalf("the second save carries %+v and the HTML %q", saved[1].Parts, saved[1].HTML)
	}

	f := composingMail(t)
	f.folders["work"] = append(f.folders["work"], mailapi.Folder{Name: "Drafts", Role: "drafts"})
	f.lists[FolderOf("work", "Drafts")] = []mailapi.Summary{summary(7, 70, 1, "Ada", "A cat", "seen", "draft")}
	f.parts["7/2"] = string(data)
	f.compose().drafts[7] = mailapi.Resumed{
		Draft: mailapi.Draft{
			Account: "work", From: "ada@work.example", To: []mailapi.Address{{Addr: "grace@navy.example"}}, Subject: "A cat",
			Text: "Look:\r\n[picture: cat.png]\r\n", HTML: saved[1].HTML, Replaces: 7,
			Parts: []mailapi.Part{{Message: 7, Part: "2", ContentID: id}, {Message: 7, Part: "3"}},
		},
		Attachments: []mailapi.Attachment{{Part: "2", Type: mediatype.PNG, Name: "cat.png", Size: 4}, {Part: "3", Type: mediatype.Text, Name: "notes.txt", Size: 5}},
	}
	hs = newHarness(t, f)
	hs.start()
	hs.pickSource(t, FolderOf("work", "Drafts"))
	hs.do(func() { hs.c.messages.activated(0) })
	r := hs.composing(t)
	if got := hs.pictures(r); len(got) != 1 || got[0].ID() != id {
		t.Fatalf("the draft resumed shows %+v", got)
	}
	if got := hs.attachedNames(r); len(got) != 1 || !strings.HasPrefix(got[0], "notes.txt (") {
		t.Errorf("the draft resumed lists %q, want the notes only", got)
	}
	if got := hs.mail.called("Attachment"); !slices.Contains(got, "Attachment 7 2") {
		t.Errorf("the picture's pixels were never fetched: %q", got)
	}
	d := sendNow(t, hs, r)
	if !slices.Equal(d.Parts, []mailapi.Part{{Message: 7, Part: "2", ContentID: id}, {Message: 7, Part: "3"}}) {
		t.Fatalf("the draft resumed sent the parts %+v", d.Parts)
	}
}

func TestADraftShowsOnlyPicturesItHoldsInItsText(t *testing.T) {
	f := composingMail(t)
	f.folders["work"] = append(f.folders["work"], mailapi.Folder{Name: "Drafts", Role: "drafts"})
	f.lists[FolderOf("work", "Drafts")] = []mailapi.Summary{summary(7, 70, 1, "Ada", "Odd", "seen", "draft")}
	f.compose().drafts[7] = mailapi.Resumed{
		Draft: mailapi.Draft{
			Account: "work", From: "ada@work.example", To: []mailapi.Address{{Addr: "grace@navy.example"}}, Subject: "Odd", Replaces: 7,
			HTML:  `<div>See:</div><div><img src="cid:plan@x" alt="plan.pdf"></div><div><img src="cid:gone@x" alt="gone.png"></div>`,
			Parts: []mailapi.Part{{Message: 7, Part: "2", ContentID: "plan@x"}},
		},
		Attachments: []mailapi.Attachment{{Part: "2", Type: mediatype.PDF, Name: "plan.pdf", Size: 4}},
	}
	hs := newHarness(t, f)
	hs.start()
	hs.pickSource(t, FolderOf("work", "Drafts"))
	hs.do(func() { hs.c.messages.activated(0) })
	m := hs.composing(t)
	if got := hs.pictures(m); len(got) != 0 {
		t.Fatalf("a draft naming a document and a part it lacks as pictures shows %+v", got)
	}
	if got := hs.attachedNames(m); len(got) != 1 || !strings.HasPrefix(got[0], "plan.pdf (") {
		t.Fatalf("the document named as a picture is listed %q, want it attached", got)
	}
	d := sendNow(t, hs, m)
	if !slices.Equal(d.Parts, []mailapi.Part{{Message: 7, Part: "2"}}) || strings.Contains(d.HTML, urischeme.CID) {
		t.Fatalf("sent the parts %+v and the HTML %q", d.Parts, d.HTML)
	}
}
