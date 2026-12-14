package client

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/dochelper/dochelpertest"
	"github.com/stubbedev/lys/desktop/shell/preview"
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
// messages, read through the test lys-docthumb.
func readingAccounts(t *testing.T) (*fakeMail, *harness) {
	t.Helper()
	f := readingMessages(twoAccounts(t))
	hs := newHarness(t, f)
	hs.docs = dochelper.Opener(dochelpertest.Installed(t))
	return f, hs
}

func readingMessages(f *fakeMail) *fakeMail {
	sample := string(mailtest.Sample(pngOf(4, 4)))
	f.shown[3] = shownMail{text: sample, remote: []string{"https://pics.example/a.png"}, attachments: []mailapi.Attachment{{Part: "2", Type: "application/pdf", Name: "notes.pdf", Size: 9}}}
	f.shown[5] = shownMail{text: sample}
	return f
}

func pngOf(w, h int) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func (r *reader) pageSlots() []widget.Boundser {
	var out []widget.Boundser
	for _, w := range treetest.WithClass(r.view.Root(), "preview-page") {
		out = append(out, w.(widget.Boundser))
	}
	return out
}

// Picking a message lays it out as one column as wide as the reading
// pane, its first stretch drawn, with no name strip and no page
// counter; narrowing the frameWindow lays it out again at the pane's new
// width.
func TestAPickedMessageShowsAsOneColumnAsWideAsThePane(t *testing.T) {
	_, hs := readingAccounts(t)
	hs.start()
	hs.pickMessage(t, "Re: Compilers")
	win := newFrameWindow(t, hs, 1200, 800)
	r := hs.c.reader
	for _, width := range []int{1200, 900} {
		win.d.Resize(width, 800)
		win.settle(t, fmt.Sprintf("the message drawn in a %d px frameWindow", width), func() bool {
			slots := r.pageSlots()
			pane := r.view.Root().Bounds().W
			return r.view.Renderer() == preview.Document && r.view.PageDrawn(0) && len(slots) > 0 && slots[0].Bounds().W >= pane-32
		})
		hs.run(func() {
			pane := r.view.Root().Bounds()
			for i, s := range r.pageSlots() {
				if b := s.Bounds(); b.W > pane.W || b.W < pane.W-32 || b.X < pane.X {
					t.Errorf("at %d px, stretch %d lies at %+v in a pane at %+v, want it as wide as the pane", width, i+1, b, pane)
				}
			}
			for _, l := range treetest.Labels(r.view.Root()) {
				if strings.Contains(l, ".eml") || strings.Contains(l, " of ") {
					t.Errorf("at %d px the pane shows %q, want neither a file name nor a page counter", width, l)
				}
			}
		})
		win.shot(t, fmt.Sprintf("reader-%d.png", width), render.Rect{W: width, H: 800})
	}
}

// The remote pictures banner reads its text and Show Pictures on its
// own surface in light and dark themes: both labels paint ink that
// stands off the banner's background.
func TestTheRemotePicturesBannerReadsInLightAndDark(t *testing.T) {
	for name, style := range map[string]func(*config.StylingConfig){
		"dark": func(s *config.StylingConfig) { s.Appearance = config.AppearanceDark },
		"light": func(s *config.StylingConfig) {
			s.Appearance, s.PaletteBaseTheme = config.AppearanceLight, "gruvbox-dark"
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := readingMessages(twoAccounts(t))
			hs := newHarnessStyled(t, f, style)
			hs.docs = dochelper.Opener(dochelpertest.Installed(t))
			hs.start()
			hs.pickMessage(t, "Re: Compilers")
			win := newFrameWindow(t, hs, 1200, 800)
			r := hs.c.reader
			win.settle(t, "the banner", func() bool { return r.banner.Revealed() && r.banner.Bounds().H > 0 })
			for range 30 {
				hs.run(func() { win.d.Frame(t) })
			}
			win.shot(t, "banner-"+name+".png", render.Rect{W: 1200, H: 800})
			for _, text := range []string{"Pictures from the internet are hidden.", "Show Pictures"} {
				var label *widget.Label
				hs.run(func() { label = treetest.LabelReading(t, r.banner, text) })
				var img *image.RGBA
				hs.run(func() { img = win.d.Shown(t, label.Bounds()) })
				if contrast := spread(img); contrast < 96 {
					t.Errorf("%q paints a spread of %d in its box, want text standing off its background", text, contrast)
				}
			}
		})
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
// actions, attachments and banner go, and the pane says why with what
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
	win.settle(t, "the first message", func() bool { return r.view.Renderer() == preview.Document })
	hs.pickSource(t, FolderOf("work", "Lists"))
	hs.pickMessage(t, "Digest")
	win.settle(t, "the failure", func() bool { return r.failure.Visible() })
	hs.run(func() {
		if r.view.Root().Visible() || r.view.Path() != "" || r.path != "" {
			t.Errorf("the previous message's view stays: visible %v, showing %q, shelf file %q", r.view.Root().Visible(), r.view.Path(), r.path)
		}
		if r.actions.Visible() || r.files.Visible() || r.banner.Revealed() {
			t.Errorf("actions %v, attachments %v, banner %v show for a message that could not be shown", r.actions.Visible(), r.files.Visible(), r.banner.Revealed())
		}
		labels := strings.NewReplacer("\u2068", "", "\u2069", "").Replace(strings.Join(treetest.Labels(r.failure), "\n"))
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
		return r.view.Root().Visible() && r.view.Renderer() == preview.Document && !r.failure.Visible()
	})
	if got := f.called("Display 5"); len(got) != 2 {
		t.Errorf("Display of message 5 called %d times, want once failing and once on Try Again", len(got))
	}
}

// A message lys-docthumb does not lay out, shown as anything but its
// pages, shows its text instead, and the failure is logged.
func TestAMessageTheHelperCannotLayOutShowsItsText(t *testing.T) {
	f, hs := readingAccounts(t)
	hs.docs = nil
	c := f.compose()
	f.set(func() { c.bodies[3] = mailapi.Body{Text: "hello in the text form"} })
	hs.start()
	hs.pickMessage(t, "Re: Compilers")
	win := newFrameWindow(t, hs, 1200, 800)
	r := hs.c.reader
	win.settle(t, "the text form", func() bool { return r.textPane.Visible() })
	hs.run(func() {
		if r.text.Text() != "hello in the text form" || r.view.Root().Visible() {
			t.Errorf("the pane shows %q, the view visible %v, want the message's text alone", r.text.Text(), r.view.Root().Visible())
		}
		if !strings.Contains(hs.logged.String(), "did not lay it out") {
			t.Errorf("logged %q, want the helper's failure", hs.logged.String())
		}
	})
}
