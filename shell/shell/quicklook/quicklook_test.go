package quicklook

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/thumbnail"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/shell/shell/filebrowser/browsertest"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

type fakeWindow struct {
	cfg    app.WindowConfig
	router *widget.Router
	title  string
	moves  int
	closed bool
	size   image.Point
	sizes  []image.Point
}

func (w *fakeWindow) Close()            { w.closed = true }
func (w *fakeWindow) SetTitle(t string) { w.title = t }
func (w *fakeWindow) BeginMove()        { w.moves++ }
func (w *fakeWindow) SetSize(width, height int) {
	w.size = image.Pt(width, height)
	w.sizes = append(w.sizes, w.size)
}

// key hands sym with mods to the window's key hook, as the window
// does after routing it through its widgets.
func (w *fakeWindow) key(sym xkb.Keysym, mods app.Mods) {
	w.cfg.OnKey(w.router, treetest.Code(sym), mods)
}

// press routes sym with mods through the window's widgets to the one
// holding the keyboard, then hands it to the key hook, as the window
// does.
func (w *fakeWindow) press(sym xkb.Keysym, mods app.Mods) {
	if a, ok := widget.KeyActionForSym(sym); ok {
		w.router.KeyAction(a, widget.Mods(mods))
	}
	w.key(sym, mods)
}

type harness struct {
	t       *testing.T
	mu      sync.Mutex
	queue   []func()
	work    sync.WaitGroup
	q       *QuickLook
	output  *app.Output
	db      *mime.Database
	windows []*fakeWindow
	waits   []func()
	stopped int
	opened  []string
	uris    []string
	closed  int
	arrows  []xkb.Keysym
	thumbs  *thumbnail.Thumbnailer
	forgot  []render.ImageID
}

type options struct {
	sheet  *widget.Stylesheet
	opener bool
	pages  bool
	load   func(context.Context, preview.Request) preview.Content
	// fonts are Deps.Fonts.
	fonts *htmlview.Fonts
	// mail, toast and marksRead are Deps.Mail's Box, Toast and
	// MarksRead.
	mail      Mail
	toast     func(text string, undo func())
	marksRead func() bool
	// thumbnails gives Quick Look a thumbnailer over a cache of the
	// test's own, its rasters forgotten into the harness's forgot.
	thumbnails bool
}

// heldLoad is a load through db that waits for release, or its own end.
func heldLoad(db *mime.Database, release <-chan struct{}) func(context.Context, preview.Request) preview.Content {
	src := preview.Sources{MIME: db, Pictures: preview.NewPictures(preview.PictureBudget)}
	return func(ctx context.Context, req preview.Request) preview.Content {
		select {
		case <-release:
		case <-ctx.Done():
		}
		return preview.Load(ctx, src, req)
	}
}

func newHarness(t *testing.T, o options) *harness {
	t.Helper()
	h := &harness{t: t, output: &app.Output{Name: "DP-1", LogicalW: 1920, LogicalH: 1080}, db: browsertest.MIME(t)}
	d := Deps{
		Windows: &Windows{
			Open: func(cfg app.WindowConfig) (Window, error) {
				w := &fakeWindow{cfg: cfg, router: &widget.Router{Root: cfg.Root}, title: cfg.Title, size: image.Pt(int(cfg.Width), int(cfg.Height))}
				h.windows = append(h.windows, w)
				return w, nil
			},
			KeySym: treetest.KeySym,
			After: func(time.Duration, func()) func() {
				panic("set by the harness")
			},
			Sheet:   widget.NewStylesheet("", 0),
			Output:  func() *app.Output { return h.output },
			OpenURI: func(uri string) { h.uris = append(h.uris, uri) },
		},
		Invoke: func(fn func()) {
			h.mu.Lock()
			h.queue = append(h.queue, fn)
			h.mu.Unlock()
		},
		Spawn: h.work.Go,
		Font:  treetest.Font(t),
		Scale: func() float64 { return 1 },
		MIME:  h.db,
		Load:  o.load,
		Fonts: o.fonts,
		Pages: o.pages,
		Mail:  MailDeps{Box: o.mail, Toast: o.toast, MarksRead: o.marksRead},
	}
	d.Windows.After = func(_ time.Duration, fn func()) func() {
		h.waits = append(h.waits, fn)
		return func() { h.stopped++ }
	}
	if o.sheet != nil {
		d.Windows.Sheet = o.sheet
	}
	if o.opener {
		d.OpenFile = func(path string) { h.opened = append(h.opened, path) }
	}
	if o.thumbnails {
		t.Setenv(xdg.CacheHomeEnv, t.TempDir())
		h.thumbs = thumbnail.New(thumbnail.Defaults(xdg.OS, h.db))
		d.Thumbnails = h.thumbs
		d.ForgetImage = func(id render.ImageID) { h.forgot = append(h.forgot, id) }
	}
	h.q = New(d)
	t.Cleanup(func() {
		h.q.Close()
		h.pump()
		h.work.Wait()
	})
	return h
}

func (h *harness) pump() {
	for {
		h.mu.Lock()
		q := h.queue
		h.queue = nil
		h.mu.Unlock()
		if len(q) == 0 {
			return
		}
		for _, fn := range q {
			fn()
		}
	}
}

func (h *harness) write(name string, data []byte) string {
	h.t.Helper()
	path := filepath.Join(h.t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		h.t.Fatal(err)
	}
	return path
}

func (h *harness) text() string { return h.write("notes.txt", []byte("first line\nsecond line\n")) }

func (h *harness) picture(w, ht int) string { return h.pictureNamed("wide.png", w, ht) }

func (h *harness) pictureNamed(name string, w, ht int) string {
	h.t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, ht))
	for i := range img.Pix {
		img.Pix[i] = 0x80
	}
	img.Set(0, 0, color.NRGBA{A: 0xff})
	path := filepath.Join(h.t.TempDir(), name)
	f, err := os.Create(path)
	if err != nil {
		h.t.Fatal(err)
	}
	if err := errors.Join(png.Encode(f, img), f.Close()); err != nil {
		h.t.Fatal(err)
	}
	return path
}

// open opens Quick Look on path and waits for its window.
func (h *harness) open(path string) *fakeWindow {
	h.t.Helper()
	n := len(h.windows)
	h.q.Open(Item{Path: path}, Look{Arrow: func(sym xkb.Keysym) { h.arrows = append(h.arrows, sym) }, Closed: func() { h.closed++ }})
	waittest.UntilShowing(h.t, func() bool {
		h.pump()
		return len(h.windows) > n
	}, "Quick Look's window", func() string { return h.q.view.Renderer().String() })
	return h.windows[len(h.windows)-1]
}

// shown is every widget of type T under root that shows: neither it
// nor a widget above it hidden.
func shown[T widget.Widget](root widget.Widget) []T {
	var out []T
	var walk func(w widget.Widget)
	walk = func(w widget.Widget) {
		if v, ok := w.(interface{ Visible() bool }); ok && !v.Visible() {
			return
		}
		if t, ok := w.(T); ok {
			out = append(out, t)
		}
		if c, ok := w.(interface{ Children() []widget.Widget }); ok {
			for _, k := range c.Children() {
				walk(k)
			}
		}
	}
	walk(root)
	return out
}

// shownWithClass is every widget under root of class that shows.
func shownWithClass(root widget.Widget, class string) []widget.Widget {
	return slices.DeleteFunc(shown[widget.Widget](root), func(w widget.Widget) bool { return !widget.HasClass(w, class) })
}

func size(w *fakeWindow) image.Point { return image.Pt(int(w.cfg.Width), int(w.cfg.Height)) }

// framed is the size Quick Look gives its window for what it shows now.
func (h *harness) framed() image.Point {
	content, _ := h.q.view.Shape().Fitted(h.q.fit(h.output), h.q.px(PageW))
	size, _ := h.q.size(h.output, content)
	return size
}

// The window lys-wm floats is Quick Look's, sized to a wide picture's
// shape within 70% of the output, its title the file's name, its least
// size Quick Look's.
func TestTheWindowFitsAPictureWithinMostOfTheOutput(t *testing.T) {
	h := newHarness(t, options{})
	path := h.picture(4000, 1000)
	w := h.open(path)
	if w.cfg.AppID != wmipc.QuickLookAppID || w.cfg.Title != "wide.png" || w.cfg.Root != widget.Widget(h.q.root) {
		t.Errorf("the window is %+v", w.cfg)
	}
	if w.cfg.MinWidth != MinW || w.cfg.MinHeight != MinH {
		t.Errorf("the window shrinks to %dx%d, want %dx%d", w.cfg.MinWidth, w.cfg.MinHeight, MinW, MinH)
	}
	box := image.Pt(1920*7/10, 1080*7/10)
	picture := image.Pt(box.X, box.X/4)
	if want := h.q.view.Framed(picture); size(w) != want {
		t.Errorf("the window opens %v, want the picture fitted into %v framed, %v", size(w), box, want)
	}
	if size(w).X > 1920 || size(w).Y > 1080 || size(w).X <= picture.X || size(w).Y <= picture.Y {
		t.Errorf("the window opens %v around a picture of %v on a 1920x1080 output", size(w), picture)
	}
}

// Text opens a page wide and the box tall; a file with nothing of its
// own to size by opens at the plain size; on an output smaller than the
// least size, neither the window nor its least size passes the output.
func TestTheWindowFitsTextAndPlainFilesAndNeverPassesTheOutput(t *testing.T) {
	h := newHarness(t, options{})
	w := h.open(h.text())
	if want := h.q.view.Framed(image.Pt(PageW, 1080*7/10)); size(w) != want {
		t.Errorf("text opens %v, want a page of %dpx framed, %v", size(w), PageW, want)
	}
	h.q.Close()

	w = h.open(h.write("blob.unknownext", []byte{0, 1, 2, 3}))
	if want := h.q.view.Framed(image.Pt(PlainW, PlainH)); size(w) != want {
		t.Errorf("a plain file opens %v, want %v", size(w), want)
	}
	h.q.Close()

	h.output = &app.Output{Name: "tiny", LogicalW: 300, LogicalH: 200}
	w = h.open(h.picture(4000, 1000))
	if size(w).X > 300 || size(w).Y > 200 || w.cfg.MinWidth > 300 || w.cfg.MinHeight > 200 {
		t.Errorf("on a 300x200 output the window opens %v, least %dx%d", size(w), w.cfg.MinWidth, w.cfg.MinHeight)
	}
	h.q.Close()

	h.output = nil
	w = h.open(h.picture(4000, 1000))
	if size(w).X < MinW || size(w).Y < MinH || size(w).X > MinW+100 {
		t.Errorf("with no output known the window opens %v, want about the least size", size(w))
	}
}

// Space and Escape close the window once; other keys and Space with a
// modifier do not; the arrows go to the host, and without one to step
// they do nothing.
func TestSpaceAndEscapeCloseAndTheArrowsStep(t *testing.T) {
	h := newHarness(t, options{})
	path := h.text()
	w := h.open(path)
	w.key('a', 0)
	w.key(xkb.KeySpace, app.ModCtrl)
	if w.closed || h.closed != 0 || !h.q.Shown() {
		t.Fatal("a key that is not Quick Look's closed it")
	}
	for _, sym := range []xkb.Keysym{xkb.KeyLeft, xkb.KeyDown} {
		w.key(sym, 0)
	}
	w.key(xkb.KeyRight, app.ModCtrl)
	if !slices.Equal(h.arrows, []xkb.Keysym{xkb.KeyLeft, xkb.KeyDown}) {
		t.Errorf("the host stepped %v, want Left and Down", h.arrows)
	}
	w.key(xkb.KeySpace, 0)
	if !w.closed || h.closed != 1 || h.q.Shown() {
		t.Fatalf("Space: window closed %v, closed ran %d times, shown %v", w.closed, h.closed, h.q.Shown())
	}
	w.key(xkb.KeySpace, 0)
	if h.closed != 1 {
		t.Error("closed ran again for a window already gone")
	}
	w = h.open(path)
	w.key(xkb.KeyEscape, app.ModShift)
	if !w.closed || h.closed != 2 {
		t.Fatal("Escape did not close Quick Look")
	}

	h.q.Open(Item{Path: path}, Look{})
	waittest.Until(t, func() bool { h.pump(); return len(h.windows) == 3 }, "the window of a Look without Arrow")
	h.windows[2].key(xkb.KeyUp, 0)
	if len(h.arrows) != 2 || !h.q.Shown() {
		t.Errorf("an arrow without a host to step stepped %v or closed Quick Look", h.arrows)
	}
}

// A press on the title strip or the name in it drags the window, as
// lys-wm's own move does; a press on the Open button or the content
// does not.
func TestTheTitleStripDragsTheWindow(t *testing.T) {
	h := newHarness(t, options{opener: true})
	w := h.open(h.text())
	strip := shownWithClass(w.cfg.Root, "preview-title")
	name := treetest.LabelReading(t, w.cfg.Root, "notes.txt")
	open := shown[*widget.Button](w.cfg.Root)
	if len(strip) != 1 || len(open) != 1 {
		t.Fatalf("the window has %d title strips and %d buttons", len(strip), len(open))
	}
	w.cfg.OnPress(evdev.BTNLeft, strip[0])
	w.cfg.OnPress(evdev.BTNLeft, name)
	if w.moves != 2 {
		t.Errorf("presses on the strip and the name began %d moves, want 2", w.moves)
	}
	w.cfg.OnPress(evdev.BTNLeft, open[0])
	w.cfg.OnPress(evdev.BTNLeft, h.q.view.Root())
	if w.moves != 2 {
		t.Errorf("presses on the Open button and the content began moves, %d in all", w.moves)
	}
}

// A picture still loading when Patience passes opens its window at the
// size its tree lays out at, the theme's title strip in it, so the
// window's first layout and the picture landing after it leave the
// window at that size instead of resizing it under the user.
func TestAPictureLandingAfterTheWindowsFirstLayoutKeepsItsSize(t *testing.T) {
	release := make(chan struct{})
	h := newHarness(t, options{load: heldLoad(browsertest.MIME(t), release), sheet: apptheme.New(config.Defaults()).Sheet})
	h.q.Open(Item{Path: h.picture(4000, 1000)}, Look{})
	h.waits[0]()
	waittest.Until(t, func() bool { h.pump(); return len(h.windows) == 1 }, "the window at the header's size")
	w := h.windows[0]
	opened := size(w)
	h.q.root.Arrange(render.Rect{W: opened.X, H: opened.Y})
	close(release)
	waittest.Until(t, func() bool { h.pump(); return h.q.view.Renderer() == preview.Image }, "the picture to land")
	if len(w.sizes) != 0 {
		t.Errorf("the window opened at %v and was resized to %v once laid out and the picture landed", opened, w.sizes)
	}
}

// The window opens at its final size, never at a guess while the file
// loads. Text opens at once when Patience passes, its size its kind's.
// A picture still loading when Patience passes opens at the size its
// header gave, once the header was read, not before. A picture whose
// header says nothing waits for its load. Each opens one window, and
// what lands later changes nothing.
func TestTheWindowOpensAtItsFinalSizeOnceThatIsKnown(t *testing.T) {
	text := func(t *testing.T) {
		release := make(chan struct{})
		h := newHarness(t, options{load: heldLoad(browsertest.MIME(t), release)})
		h.q.Open(Item{Path: h.text()}, Look{})
		waittest.Until(t, func() bool { h.pump(); return h.q.cur.probed != nil }, "the text's shape")
		if len(h.windows) != 0 {
			t.Fatalf("the shape known before Patience passed opened %d windows", len(h.windows))
		}
		h.waits[0]()
		if len(h.windows) != 1 || h.q.view.Renderer() != preview.Loading {
			t.Fatalf("Patience passed: %d windows showing %v", len(h.windows), h.q.view.Renderer())
		}
		if want := h.q.view.Framed(image.Pt(PageW, 1080*7/10)); size(h.windows[0]) != want {
			t.Errorf("text still loading opens %v, want a page %v", size(h.windows[0]), want)
		}
		close(release)
		waittest.Until(t, func() bool { h.pump(); return h.q.view.Renderer() == preview.Text }, "the text to land")
		if len(h.windows) != 1 {
			t.Errorf("the text landing opened another window: %d", len(h.windows))
		}
	}
	picture := func(t *testing.T) {
		release := make(chan struct{})
		h := newHarness(t, options{load: heldLoad(browsertest.MIME(t), release)})
		h.q.Open(Item{Path: h.picture(4000, 1000)}, Look{})
		h.waits[0]()
		if len(h.windows) != 0 {
			t.Fatalf("Patience passing before the header was read opened %d windows", len(h.windows))
		}
		waittest.Until(t, func() bool { h.pump(); return len(h.windows) == 1 }, "the window at the header's size")
		want := h.q.view.Framed(image.Pt(1344, 336))
		if got := size(h.windows[0]); got != want || h.q.view.Renderer() != preview.Loading {
			t.Errorf("a picture still loading opens %v showing %v, want its header's 4:1 fitted, %v", got, h.q.view.Renderer(), want)
		}
		close(release)
		waittest.Until(t, func() bool { h.pump(); return h.q.view.Renderer() == preview.Image }, "the picture to land")
		if len(h.windows) != 1 || size(h.windows[0]) != want {
			t.Errorf("the picture landing: %d windows, %v", len(h.windows), size(h.windows[0]))
		}
	}
	unknown := func(t *testing.T) {
		release := make(chan struct{})
		h := newHarness(t, options{load: heldLoad(browsertest.MIME(t), release)})
		h.q.Open(Item{Path: h.write("broken.png", []byte("not a picture"))}, Look{})
		waittest.Until(t, func() bool { h.pump(); return h.q.cur.probed != nil }, "the broken picture's shape")
		h.waits[0]()
		h.pump()
		if len(h.windows) != 0 {
			t.Fatalf("a picture of unknown size opened %d windows before it loaded", len(h.windows))
		}
		close(release)
		waittest.Until(t, func() bool { h.pump(); return len(h.windows) == 1 }, "the window once the picture failed")
		if want := h.q.view.Framed(image.Pt(PlainW, PlainH)); size(h.windows[0]) != want || h.q.view.Renderer() != preview.Failed {
			t.Errorf("the broken picture opens %v showing %v, want the message's %v", size(h.windows[0]), h.q.view.Renderer(), want)
		}
	}
	fast := func(t *testing.T) {
		h := newHarness(t, options{})
		h.open(h.text())
		if len(h.waits) != 1 || h.stopped != 1 {
			t.Errorf("a load landing in time left %d waits, %d stopped", len(h.waits), h.stopped)
		}
		h.waits[0]()
		if len(h.windows) != 1 {
			t.Errorf("patience passing after the window opened opened %d windows", len(h.windows))
		}
	}
	for name, run := range map[string]func(*testing.T){"text": text, "picture": picture, "unknown": unknown, "fast": fast} {
		t.Run(name, run)
	}
}

// Every item Show steps to gives the open window its own size, as the
// wide picture it opened on, the tall one and the text each take the
// one size gives for them, without another window.
func TestEveryItemFramesTheWindowForItself(t *testing.T) {
	h := newHarness(t, options{})
	w := h.open(h.pictureNamed("wide.png", 4000, 1000))
	steps := []string{h.pictureNamed("tall.png", 1000, 4000), h.text()}
	seen := map[image.Point]bool{size(w): true}
	for _, path := range steps {
		n := len(w.sizes)
		h.q.Show(Item{Path: path})
		waittest.Until(t, func() bool { h.pump(); return len(w.sizes) > n }, "the window to take the item's size")
		want := h.framed()
		if got := w.sizes[n]; got != want {
			t.Errorf("showing %s sized the window %v, want %v", filepath.Base(path), got, want)
		}
		if seen[want] {
			t.Errorf("%s got a size another item had, %v", filepath.Base(path), want)
		}
		seen[want] = true
		if len(h.windows) != 1 || w.title != filepath.Base(path) || w.closed {
			t.Errorf("showing %s: %d windows, titled %q, closed %v", filepath.Base(path), len(h.windows), w.title, w.closed)
		}
	}
}

// A size the user dragged the window to applies to the item shown: the
// next item sizes the window for itself.
func TestAHandResizeIsDroppedAtTheNextItem(t *testing.T) {
	h := newHarness(t, options{})
	w := h.open(h.pictureNamed("wide.png", 4000, 1000))
	dragged := image.Pt(999, 777)
	w.size = dragged
	n := len(w.sizes)
	h.q.Show(Item{Path: h.text()})
	waittest.Until(t, func() bool { h.pump(); return len(w.sizes) > n }, "the next item's size")
	if got, want := w.sizes[n], h.framed(); got != want {
		t.Errorf("after a hand resize the next item sized the window %v, want %v", got, want)
	}
	if w.sizes[n] == dragged {
		t.Errorf("the next item kept the dragged size %v", dragged)
	}
}

// Stepping to an item whose shape is not known yet keeps the window's
// size until it is; an item that fails to load takes the plain size.
func TestAnUnknownShapeKeepsTheSizeAndAFailureTakesThePlainSize(t *testing.T) {
	broken := filepath.Join(t.TempDir(), "broken.png")
	if err := os.WriteFile(broken, []byte("not a picture"), 0o600); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	db := browsertest.MIME(t)
	src := preview.Sources{MIME: db, Pictures: preview.NewPictures(preview.PictureBudget)}
	h := newHarness(t, options{load: func(ctx context.Context, req preview.Request) preview.Content {
		if req.Path == broken {
			select {
			case <-release:
			case <-ctx.Done():
			}
		}
		return preview.Load(ctx, src, req)
	}})
	w := h.open(h.text())
	before := w.size
	n := len(w.sizes)
	h.q.Show(Item{Path: broken})
	waittest.Until(t, func() bool { h.pump(); return h.q.cur.probed != nil }, "the broken picture's shape")
	h.waits[len(h.waits)-1]()
	h.pump()
	if len(w.sizes) != n || w.size != before {
		t.Errorf("a picture of unknown size resized the window %v, want %v kept", w.sizes[n:], before)
	}
	close(release)
	waittest.Until(t, func() bool {
		h.pump()
		return h.q.view.Renderer() == preview.Failed && len(w.sizes) > n
	}, "the plain size once the picture failed")
	want, _ := h.q.size(h.output, image.Point{})
	if got := w.sizes[n]; got != want {
		t.Errorf("a picture that failed to load sized the window %v, want the plain %v", got, want)
	}
}

// While open, Show and Open show another file in the same window,
// titled for it; Look replaces whatever shows, its window and its
// closed; the compositor taking the window away closes Quick Look once.
func TestShowFollowsTheHostAndLookReplaces(t *testing.T) {
	h := newHarness(t, options{})
	first, second := h.text(), h.write("other.txt", []byte("other\n"))
	w := h.open(first)
	h.q.Show(Item{Path: second})
	h.q.Open(Item{Path: second}, Look{})
	h.pump()
	if len(h.windows) != 1 || w.title != "other.txt" || h.q.view.Path() != second {
		t.Fatalf("showing another file: %d windows, titled %q, showing %q", len(h.windows), w.title, h.q.view.Path())
	}
	looks := 0
	if err := h.q.Look(first, func() { looks++ }); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { h.pump(); return len(h.windows) == 2 }, "Look's window")
	if !w.closed || h.closed != 1 {
		t.Fatalf("Look left the first window closed %v, its closed ran %d", w.closed, h.closed)
	}
	h.windows[1].cfg.OnClosed()
	if looks != 1 || h.q.Shown() {
		t.Fatalf("the compositor closing the window: closed ran %d, shown %v", looks, h.q.Shown())
	}
	h.q.Close()
	if looks != 1 || h.windows[1].closed {
		t.Error("Close after the compositor closed the window closed it again")
	}
	h.q.Show(Item{Path: first})
	if len(h.windows) != 2 {
		t.Error("Show with Quick Look closed opened a window")
	}
}

// Open opens the file through the opener and closes Quick Look; without
// an opener there is no Open.
func TestOpenOpensThroughTheOpener(t *testing.T) {
	h := newHarness(t, options{opener: true})
	path := h.text()
	w := h.open(path)
	buttons := shown[*widget.Button](w.cfg.Root)
	if len(buttons) != 1 {
		t.Fatalf("Quick Look offers %d buttons, want Open", len(buttons))
	}
	buttons[0].OnClick()
	if !slices.Equal(h.opened, []string{path}) || !w.closed || h.closed != 1 {
		t.Fatalf("opened %q, closed %v %d", h.opened, w.closed, h.closed)
	}

	none := newHarness(t, options{})
	w = none.open(none.text())
	if n := len(shown[*widget.Button](w.cfg.Root)); n != 0 {
		t.Errorf("without an opener Quick Look offers %d buttons", n)
	}
}

// None offers no Quick Look, and Open does nothing; Windows left unset,
// or missing a field, are refused with what is missing.
func TestNoneOffersNothingAndUnsetWindowsAreRefused(t *testing.T) {
	q := New(Deps{Windows: None, Invoke: func(func()) {}, Spawn: func(func()) {}, Font: treetest.Font(t), Scale: func() float64 { return 1 }, MIME: browsertest.MIME(t)})
	q.Open(Item{Path: "/nowhere"}, Look{})
	if q.Offered() || q.Shown() {
		t.Errorf("None: offered %v, shown %v", q.Offered(), q.Shown())
	}
	if err := None.Check(); err != nil {
		t.Errorf("None is refused: %v", err)
	}
	var unset *Windows
	if err := unset.Check(); err == nil || !strings.Contains(err.Error(), "quicklook.None") {
		t.Errorf("nil Windows: %v", err)
	}
	if err := (&Windows{Open: func(app.WindowConfig) (Window, error) { return nil, nil }}).Check(); err == nil || !strings.Contains(err.Error(), "Output") {
		t.Errorf("Windows missing fields: %v", err)
	}
	defer func() {
		if recover() == nil {
			t.Error("New took nil Windows")
		}
	}()
	New(Deps{})
}

// On fits the windows to another output; None stays None.
func TestOnFitsToAnotherOutput(t *testing.T) {
	out := &app.Output{Name: "HDMI-A-1"}
	w := Of(nil, widget.NewStylesheet("", 0), func() *app.Output { return nil }).On(func() *app.Output { return out })
	if w.Output() != out || w.Check() != nil {
		t.Errorf("On: output %v, check %v", w.Output(), w.Check())
	}
	if None.On(func() *app.Output { return out }) != None {
		t.Error("None.On is not None")
	}
}
