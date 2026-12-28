package launcher

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/ui/widget"
)

func (h *chatHarness) attached(n int) {
	h.t.Helper()
	h.until("the pictures attached", func() bool { return len(h.dialog().attached) == n })
	h.paint()
}

func TestAPicturePastedOrDroppedIsAttached(t *testing.T) {
	path := testPicture(t)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	uris := []byte(fileuri.FromPath(path) + "\r\n" + fileuri.FromPath("/tmp/notes.txt") + "\r\n")
	h := openChat(t, fullChat(t)...)
	h.dialog().field.PasteContent(mediatype.PNG, data)
	h.attached(1)
	box := h.dialog().box
	if got := box.DragEnter([]string{mediatype.Text, mediatype.URIList}, widget.Point{}); got != mediatype.URIList {
		t.Errorf("files dragged over the chat are taken as %q", got)
	}
	box.Drop(mediatype.URIList, uris, widget.Point{})
	h.attached(2)
	savePanel(t, h.data, "chat-9-attached")
	if b := h.dialog().thumbs.Bounds(); b.H > 2*chatThumbPx {
		t.Errorf("the pictures attached are %d tall", b.H)
	}
	if h.dialog().thumbs.Bounds().Empty() || h.dialog().attached[0].img == nil {
		t.Error("the pictures attached do not show")
	}
	h.press("BackSpace")
	h.attached(1)
	h.dialog().field.SetText("x")
	if h.key("BackSpace") {
		t.Error("Backspace in a written field lets go of a picture")
	}
	h.press("Control+o")
	h.did("choose picture")
}

func TestWhatIsNoPicturePastesAsText(t *testing.T) {
	h := openChat(t)
	for _, c := range []struct{ kind, data, want string }{
		{mediatype.Text, "hello", "hello"},
		{mediatype.URIList, "file:///tmp/notes%20a.txt\r\n", "/tmp/notes a.txt"},
		{mediatype.URIList, "https://example.com/a.png\r\n", "https://example.com/a.png"},
	} {
		h.dialog().field.SetText("")
		h.dialog().field.PasteContent(c.kind, []byte(c.data))
		if got := h.dialog().field.Text(); got != c.want {
			t.Errorf("%s %q pastes %q, want %q", c.kind, c.data, got, c.want)
		}
	}
	if got := h.dialog().box.DragEnter([]string{mediatype.Text}, widget.Point{}); got != "" {
		t.Errorf("text dragged over the chat is taken as %q", got)
	}
	h.attached(0)
}

func TestAMessageShowsThePicturesSentWithIt(t *testing.T) {
	path := testPicture(t)
	h := openChat(t, item(1, conversation.Asked{Text: "What is this?", Pictures: []string{path}}), item(2, conversation.Answered{Text: "A plot."}))
	savePanel(t, h.data, "chat-10-sent")
	h.press("Tab")
	if got := h.dialog().target(); got.Part != (conversation.Picture{Address: path}) {
		t.Errorf("Tab selects %+v, want the picture sent", got)
	}
}

func TestAPictureIsSentSmallAndBare(t *testing.T) {
	h := openChat(t)
	read := h.chat.pictures
	encoded := func(img image.Image) search.PictureData {
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	noise := image.NewNRGBA(image.Rect(0, 0, 2000, 1000))
	r := rand.New(rand.NewPCG(1, 2))
	for i := range noise.Pix {
		noise.Pix[i] = uint8(r.Uint32())
	}
	flat := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	flat.Set(1, 1, color.White)
	for _, c := range []struct {
		name, kind string
		from       search.PictureSource
		size       image.Point
	}{
		{"a photo", mediatype.JPEG, encoded(noise), image.Pt(1568, 784)},
		{"a small picture", mediatype.PNG, encoded(flat), image.Pt(40, 20)},
		{"a file", mediatype.PNG, search.PictureFile(testPicture(t)), image.Pt(480, 270)},
	} {
		data, err := read.Read(t.Context(), c.from)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || image.Pt(cfg.Width, cfg.Height) != c.size || http.DetectContentType(data) != c.kind {
			t.Errorf("%s is sent as %s of %dx%d, %v; want %s of %v", c.name, http.DetectContentType(data), cfg.Width, cfg.Height, err, c.kind, c.size)
		}
	}
	logtest.Capture(t)
	notes := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(notes, []byte("no picture"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, from := range []search.PictureSource{search.PictureData("no picture"), search.PictureFile(notes), search.PictureFile("/nowhere.png")} {
		if _, err := read.Read(t.Context(), from); !errors.Is(err, preview.ErrNoPicture) {
			t.Errorf("%T %q reads with %v", from, from, err)
		}
	}
	for name, want := range map[string]bool{"a.png": true, "a.JPG": true, "a.svg": true, "a.txt": false, "a.mp4": false} {
		if read.Named(name) != want {
			t.Errorf("%s is a picture: %v", name, !want)
		}
	}
}

func TestAClickedFieldAndTheWholeDialogTakePictures(t *testing.T) {
	h := openChat(t, fullChat(t)...)
	r := &widget.Router{Root: h.p.v.root}
	middle := func(b render.Rect) widget.Point { return widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2} }
	at := middle(h.dialog().field.Bounds())
	r.Move(at)
	r.Press(evdev.BTNLeft, at, 0, 0)
	r.Release(evdev.BTNLeft, at, 0)
	if _, ok := r.Focused().(widget.ContentPaster); !ok {
		t.Errorf("a click in the field focuses a %T, which takes no pictures", r.Focused())
	}
	for name, at := range map[string]render.Rect{
		"the title": h.dialog().title.Bounds(), "the field": h.dialog().field.Bounds(), "the messages": h.dialog().page.Bounds(),
	} {
		if got := r.DragEnter([]string{mediatype.PNG}, middle(at)); got != mediatype.PNG {
			t.Errorf("a picture dragged over %s is taken as %q", name, got)
		}
		r.DragLeave()
	}
}
