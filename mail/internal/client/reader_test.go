package client

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/folio/html/mailtest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/mail/mailapi"
)

// shotDir, when set, is where the reader tests save what the frameWindow
// showed, for a person to look at.
const shotDir = "LYS_TEST_SHOTS"

// frameWindow hosts the client in a w x h frameWindow drawn on the CPU.
type frameWindow struct {
	hs *harness
	d  *treetest.Frames
}

func newFrameWindow(t *testing.T, hs *harness, w, h int) *frameWindow {
	t.Helper()
	win := &frameWindow{hs: hs, d: treetest.NewFrames(treetest.DrawRaster)}
	hs.run(func() { win.d.Start(t, hs.c.Root(), w, h, 120, render.Color(0xff000000)) })
	return win
}

// settle draws frames, letting what the client loads land, until cond
// holds.
func (win *frameWindow) settle(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for range 200 {
		var ok bool
		win.hs.run(func() {
			win.d.Frame(t)
			ok = cond()
		})
		if ok {
			return
		}
		win.hs.settle()
	}
	t.Fatalf("%s never came", what)
}

// shot saves what the frameWindow shows as name, when shotDir names a
// directory.
func (win *frameWindow) shot(t *testing.T, name string, r render.Rect) {
	t.Helper()
	dir := os.Getenv(shotDir)
	if dir == "" {
		return
	}
	var img *image.RGBA
	win.hs.run(func() { img = win.d.Shown(t, r) })
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// readingAccounts are twoAccounts whose messages 3 and 5 are real
// messages.
func readingAccounts(t *testing.T) (*fakeMail, *harness) {
	t.Helper()
	f := readingMessages(twoAccounts(t))
	return f, newHarness(t, f)
}

func readingMessages(f *fakeMail) *fakeMail {
	sample := string(mailtest.Sample(pngOf(4, 4)))
	f.shown[3] = shownMail{raw: sample, attachments: []mailapi.Attachment{{Part: "2", Type: "application/pdf", Name: "notes.pdf", Size: 9}}}
	f.shown[5] = shownMail{raw: sample}
	return f
}

func pngOf(w, h int) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
		panic(err)
	}
	return b.Bytes()
}

var red = color.RGBA{R: 0xff, A: 0xff}

// pngIn is a 4 px square PNG of c.
func pngIn(c color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := range 16 {
		img.SetRGBA(i%4, i/4, c)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// A picked message lays out as wide as the reading pane and as tall as
// it runs, and lays out again when the pane narrows.
func TestAPickedMessageLaysOutAsWideAsThePaneAndAgainWhenItNarrows(t *testing.T) {
	_, hs := readingAccounts(t)
	hs.start()
	hs.pickMessage(t, "Re: Compilers")
	win := newFrameWindow(t, hs, 1200, 800)
	r := hs.c.reader
	scale := hs.c.cfg.Scale
	for _, width := range []int{1200, 900} {
		win.d.Resize(width, 800)
		win.settle(t, fmt.Sprintf("the message laid out in a %d px window", width), func() bool {
			doc := r.view.Document()
			return doc != nil && r.view.Bounds().W > 0 && doc.Viewport().Width*scale == float64(r.view.Bounds().W)
		})
		hs.run(func() {
			view, doc := r.view.Bounds(), r.view.Document()
			if want := int(math.Ceil(doc.Height() * scale)); view.H != want {
				t.Errorf("at %d px the view is %d tall, want the document's %d", width, view.H, want)
			}
			if view.W > r.page.Bounds().W {
				t.Errorf("at %d px the view is %d wide in a pane %d wide", width, view.W, r.page.Bounds().W)
			}
		})
		var img *image.RGBA
		hs.run(func() { img = win.d.Shown(t, r.view.Bounds()) })
		if spread(img) < 96 {
			t.Errorf("at %d px the view paints no text", width)
		}
		win.shot(t, fmt.Sprintf("reader-%d.png", width), render.Rect{W: width, H: 800})
	}
}

// spread is the widest difference in brightness between two pixels of
// img.
func spread(img *image.RGBA) int {
	lo, hi := 255*3, 0
	for i := 0; i+3 < len(img.Pix); i += 4 {
		v := int(img.Pix[i]) + int(img.Pix[i+1]) + int(img.Pix[i+2])
		lo, hi = min(lo, v), max(hi, v)
	}
	return (hi - lo) / 3
}

// unshowable is the service's failure to show a message.
var unshowable = dbus.Error{Name: "dev.stubbe.lys.Mail1.Error.Failed", Body: []any{"the message's header does not parse"}}

// A message that cannot be shown replaces the one before it: its view,
// actions and attachments go, and the pane says why with what
// the store holds of it, offering to try again and to open its source.
func TestAMessageThatCannotBeShownSaysSoInPlaceOfThePreviousOne(t *testing.T) {
	f, hs := readingAccounts(t)
	c := f.compose()
	f.set(func() {
		f.failing = map[int64]error{5: fmt.Errorf("show message 5: %w", unshowable)}
		c.envelopes[5] = mailapi.Envelope{ID: 5, Account: "work", Folder: "Lists", Date: now.Unix(), Subject: "Digest", From: mailapi.Address{Name: "List", Addr: "list@example.org"}, To: []mailapi.Address{{Addr: "ada@work.example"}}}
	})
	hs.start()
	hs.pickMessage(t, "Re: Compilers")
	win := newFrameWindow(t, hs, 1200, 800)
	r := hs.c.reader
	win.settle(t, "the first message", func() bool { return r.view.Document() != nil })
	hs.pickSource(t, FolderOf("work", "Lists"))
	hs.pickMessage(t, "Digest")
	win.settle(t, "the failure", func() bool { return r.failure.Visible() })
	hs.run(func() {
		if r.page.Visible() || r.view.Document() != nil {
			t.Errorf("the previous message's view stays: visible %v, showing a document %v", r.page.Visible(), r.view.Document() != nil)
		}
		if r.header.Visible() || r.files.Visible() {
			t.Errorf("actions %v, attachments %v show for a message that could not be shown", r.header.Visible(), r.files.Visible())
		}
		labels := i18n.Unisolated(strings.Join(treetest.Labels(r.failure), "\n"))
		for _, want := range []string{"The message could not be shown", "the message's header does not parse", "From: List", "To: ada@work.example", "Subject: Digest", "about Digest", "Try Again", "Open Raw Message"} {
			if !strings.Contains(labels, want) {
				t.Errorf("the failure reads %q, want %q in it", labels, want)
			}
		}
	})
	win.shot(t, "reader-failed.png", render.Rect{W: 1200, H: 800})
	hs.do(func() { treetest.Button(t, r.failure, "Open Raw Message").OnClick() })
	hs.run(func() {
		if !r.textPane.Visible() || !strings.Contains(r.text.Text(), "Subject:") {
			t.Errorf("the raw message shows %v reading %q, want the message's source", r.textPane.Visible(), r.text.Text())
		}
	})
	f.set(func() { f.failing = nil })
	hs.do(func() { r.failed(fmt.Errorf("show message 5: %w", unshowable)) })
	hs.do(func() { treetest.Button(t, r.failure, "Try Again").OnClick() })
	win.settle(t, "the message shown once it can be", func() bool {
		return r.page.Visible() && r.view.Document() != nil && !r.failure.Visible()
	})
	if got := f.called("Display 5"); len(got) != 2 {
		t.Errorf("Display of message 5 called %d times, want once failing and once on Try Again", len(got))
	}
}

// A plain message reads in the theme's colours, and a drag across it
// selects its text for copying.
func TestAPlainMessageReadsInTheThemesColoursAndItsTextSelects(t *testing.T) {
	f := twoAccounts(t)
	f.shown[5] = shownMail{raw: "Subject: Digest\r\n\r\nthe weekly list of <b>everything</b>"}
	hs := newHarness(t, f)
	hs.start()
	hs.pickSource(t, FolderOf("work", "Lists"))
	hs.pickMessage(t, "Digest")
	win := newFrameWindow(t, hs, 1200, 800)
	r := hs.c.reader
	win.settle(t, "the message", func() bool { return r.view.Document() != nil && r.view.Bounds().W > 0 })
	hs.run(func() {
		tile, err := r.view.Document().Tile(0)
		if err != nil {
			t.Fatal(err)
		}
		bg := widget.Current().Bg
		if got := tile.RGBAAt(1, 1); got != (color.RGBA{R: bg.R(), G: bg.G(), B: bg.B(), A: 0xff}) {
			t.Errorf("the message's paper is %v, want the theme's background %#x", got, uint32(bg))
		}
		b := r.view.Bounds()
		y := b.Y + b.H/2
		r.view.PressAt(widget.Point{X: b.X + 1, Y: y})
		r.view.DragMove(widget.Point{X: b.X + b.W - 1, Y: y})
		r.view.PressEnd()
		if text, ok := r.view.SelectedText(); !ok || !strings.Contains(text, "the weekly list of <b>everything</b>") {
			t.Errorf("a drag across the message selected %q, want its text as written", text)
		}
	})
}

// A click on a web link opens it in the browser, one on a mailto: link
// starts a message to its address, and one on a link within the message
// opens nothing.
func TestALinkOpensTheWebOrANewMessageAndNothingElse(t *testing.T) {
	f := composingMail(t)
	f.shown[5] = shownMail{raw: "Subject: Digest\r\nContent-Type: text/html\r\n\r\n<body style=\"margin:0\">" +
		`<a href="https://example.org/x" style="display:block;height:40px">web</a>` +
		`<a href="mailto:grace@navy.example?subject=Engines" style="display:block;height:40px">mail</a>` +
		`<a href="#notes" style="display:block;height:40px">notes</a>`}
	hs := newHarness(t, f)
	hs.start()
	hs.pickSource(t, FolderOf("work", "Lists"))
	hs.pickMessage(t, "Digest")
	win := newFrameWindow(t, hs, 1200, 800)
	r := hs.c.reader
	win.settle(t, "the message", func() bool { return r.view.Document() != nil && r.view.Bounds().W > 0 })
	click := func(row int) {
		hs.do(func() {
			b := r.view.Bounds()
			p := widget.Point{X: b.X + hs.c.cfg.px(5), Y: b.Y + hs.c.cfg.px(20+40*row)}
			r.view.PressAt(p)
			r.view.PressEnd()
			r.view.ClickAt(p)
		})
	}
	click(0)
	if !slices.Equal(hs.uris, []string{"https://example.org/x"}) {
		t.Fatalf("the web link opened %q", hs.uris)
	}
	click(2)
	if len(hs.uris) != 1 || len(hs.windows) != 0 {
		t.Errorf("a link within the message opened %q and %d windows", hs.uris[1:], len(hs.windows))
	}
	if !strings.Contains(hs.logged.String(), "#notes") {
		t.Errorf("logged %q, want the link that was not followed", hs.logged.String())
	}
	click(1)
	_, c := hs.window(t)
	_, to, _, _, subject, _ := fields(hs, c)
	if to != "grace@navy.example" || subject != "Engines" {
		t.Errorf("the mailto: link starts a message to %q about %q", to, subject)
	}
}
