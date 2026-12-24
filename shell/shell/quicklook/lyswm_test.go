package quicklook

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/layers"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/vinput"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/shell/filebrowser/browsertest"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// The evdev codes the test's virtual keyboard and pointer send.
const (
	evSpace, evRight = 57, 106
	evButtonLeft     = 0x110
)

// liveLook is Quick Look on a real headless lys-wm: the application it
// runs in, the window configs it asked for, and what its host heard.
type liveLook struct {
	wm      *wmclient.Client
	t       *testing.T
	a       *app.Application
	q       *QuickLook
	mu      sync.Mutex
	asked   []app.WindowConfig
	sizes   []image.Point
	arrows  []xkb.Keysym
	closed  int
	shots   string
	pointer *vinput.Device
	// shown is the window Quick Look opened last.
	shown *app.Window
}

// sizedWindow records the size Quick Look asks its window for.
type sizedWindow struct {
	Window
	l *liveLook
}

func (w sizedWindow) SetSize(width, height int) {
	w.l.mu.Lock()
	w.l.sizes = append(w.l.sizes, image.Pt(width, height))
	w.l.mu.Unlock()
	if r, ok := w.Window.(Resizer); ok {
		r.SetSize(width, height)
	}
}

// startLiveLook starts Quick Look on a headless lys-wm, loading what it
// shows through load, or the way it does by itself when load is nil.
func startLiveLook(t *testing.T, load func(context.Context, preview.Request) preview.Content) *liveLook {
	t.Helper()
	wm := lyswmtest.Headless(t)
	sess, err := app.Connect()
	if err != nil {
		t.Fatalf("connect to lys-wm: %v", err)
	}
	cfg := config.Defaults()
	cfg.Animations.Enabled = false
	widget.SetFaceResolver(apptheme.FontResolver)
	t.Cleanup(func() { widget.SetFaceResolver(nil) })
	a := app.NewApplication(sess)
	l := &liveLook{t: t, a: a, wm: wm, shots: os.Getenv("LYS_SHELL_QUICKLOOK_SHOTS")}
	font, err := app.Font("sans", 14)
	if err != nil {
		t.Fatal(err)
	}
	windows := Of(a, apptheme.New(cfg).Sheet, func() *app.Output { return FirstOutput(a.Session().Outputs()) })
	open := windows.Open
	windows.Open = func(c app.WindowConfig) (Window, error) {
		l.mu.Lock()
		l.asked = append(l.asked, c)
		l.mu.Unlock()
		w, err := open(c)
		if err != nil {
			return nil, err
		}
		l.mu.Lock()
		l.shown = w.(*app.Window)
		l.mu.Unlock()
		return sizedWindow{Window: w, l: l}, nil
	}
	l.q = New(Deps{Windows: windows, Invoke: a.Invoke, Spawn: func(fn func()) { go fn() }, Font: font, Scale: func() float64 { return 1 }, MIME: browsertest.MIME(t), Load: load})
	release := a.Hold()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = a.Run()
	}()
	t.Cleanup(func() {
		defer sess.Close()
		a.Invoke(func() {
			l.q.Close()
			release()
			a.Quit()
		})
		waittest.For(t, done, "the application to quit")
	})
	if l.pointer, err = vinput.Dial("", vinput.Options{Keyboard: true}); err != nil {
		t.Fatalf("the virtual pointer and keyboard: %v", err)
	}
	t.Cleanup(l.pointer.Close)
	return l
}

func (l *liveLook) open(path string) {
	l.a.Invoke(func() {
		l.q.Open(Item{Path: path}, Look{
			Arrow:  func(sym xkb.Keysym) { l.mu.Lock(); l.arrows = append(l.arrows, sym); l.mu.Unlock() },
			Closed: func() { l.mu.Lock(); l.closed++; l.mu.Unlock() },
		})
	})
}

// window waits for lys-wm to list Quick Look's window as cond wants it.
func (l *liveLook) window(what string, cond func(wmipc.Window) bool) wmipc.Window {
	l.t.Helper()
	var got wmipc.Window
	waittest.UntilShowing(l.t, func() bool {
		windows, err := l.wm.Windows(l.t.Context())
		if err != nil {
			return false
		}
		i := slices.IndexFunc(windows, func(w wmipc.Window) bool { return w.AppID == wmipc.QuickLookAppID })
		if i < 0 {
			got = wmipc.Window{}
			return false
		}
		got = windows[i]
		return cond(got)
	}, what, func() string { return fmt.Sprintf("%+v", got) })
	return got
}

func (l *liveLook) gone(what string) {
	l.t.Helper()
	waittest.Until(l.t, func() bool {
		windows, err := l.wm.Windows(l.t.Context())
		return err == nil && !slices.ContainsFunc(windows, func(w wmipc.Window) bool { return w.AppID == wmipc.QuickLookAppID })
	}, what)
}

// key presses and releases an evdev key on the virtual keyboard.
func (l *liveLook) key(code uint32) {
	l.t.Helper()
	if err := errors.Join(l.pointer.Key(code, true), l.pointer.Key(code, false), l.pointer.Roundtrip()); err != nil {
		l.t.Fatal(err)
	}
}

// grab is lys-wm's output once it shows a frame Quick Look's window
// drew after the call.
func (l *liveLook) grab() image.Image {
	l.t.Helper()
	l.mu.Lock()
	shown := l.shown
	l.mu.Unlock()
	apptest.Drawn(l.t, l.a, apptest.On(l.a, shown.HostSurface), l.q.root.Invalidate)
	c, err := capture.Connect()
	if err != nil {
		l.t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	outs := c.Outputs()
	if len(outs) == 0 {
		l.t.Fatal("lys-wm has no output")
	}
	frame, err := c.CaptureOutput(outs[0], capture.Options{})
	if err != nil {
		l.t.Fatal(err)
	}
	img, err := frame.Image()
	if err != nil {
		l.t.Fatal(err)
	}
	return img
}

// shoot writes lys-wm's output as name.png where
// LYS_SHELL_QUICKLOOK_SHOTS names a directory.
func (l *liveLook) shoot(name string) {
	l.t.Helper()
	if l.shots == "" {
		return
	}
	img := l.grab()
	f, err := os.Create(filepath.Join(l.shots, name+".png"))
	if err != nil {
		l.t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, img); err != nil {
		l.t.Fatal(err)
	}
}

func rectOf(r wmipc.Rect) image.Rectangle { return image.Rect(r.X, r.Y, r.X+r.Width, r.Y+r.Height) }

func centre(r image.Rectangle) image.Point { return r.Min.Add(r.Max).Div(2) }

func near(a, b image.Point, slack int) bool {
	d := a.Sub(b)
	return max(d.X, -d.X) <= slack && max(d.Y, -d.Y) <= slack
}

// On a real lys-wm Quick Look is a floating window of its own, centred
// on the output at the size it asked for, most of the output across for
// a wide picture, opened at the size the picture's header gave while it
// loads and kept once it lands; its title strip drags it through
// lys-wm's interactive move, lys-wm resizes it, its keys step the host
// and close it, and the next Quick Look frames the item for itself where
// the last was left.
func TestQuickLookOnLysWM(t *testing.T) {
	release := make(chan struct{})
	l := startLiveLook(t, heldLoad(browsertest.MIME(t), release))
	outs, err := l.wm.Outputs(l.t.Context())
	if err != nil || len(outs) == 0 {
		t.Fatalf("lys-wm's outputs %v: %v", outs, err)
	}
	output := rectOf(outs[0].Rect)
	path := filepath.Join(t.TempDir(), "wide.png")
	img := image.NewGray(image.Rect(0, 0, 4000, 1000))
	for i := range img.Pix {
		img.Pix[i] = uint8(i % 251)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(png.Encode(f, img), f.Close()); err != nil {
		t.Fatal(err)
	}

	l.open(path)
	w := l.window("Quick Look floating", func(w wmipc.Window) bool { return w.Floating && w.Rect.Width > 0 })
	l.mu.Lock()
	asked := l.asked[0]
	l.mu.Unlock()
	opened := rectOf(w.Rect)
	if !near(centre(opened), centre(output), 2) {
		t.Errorf("Quick Look opened at %v, not centred on the output %v", opened, output)
	}
	if d := opened.Size().Sub(image.Pt(int(asked.Width), int(asked.Height))); d.X < 0 || d.Y < 0 || d.X > 16 || d.Y > 16 {
		t.Errorf("Quick Look opened %v, want the %dx%d it asked for and lys-wm's border", opened.Size(), asked.Width, asked.Height)
	}
	if share := float64(asked.Width) / float64(output.Dx()); share < Share-0.05 || share > Share+0.05 {
		t.Errorf("a wide picture opened %d wide on a %d-wide output, want about %.0f%%", asked.Width, output.Dx(), Share*100)
	}
	if !w.Focused {
		t.Errorf("Quick Look opened without the keyboard: %+v", w)
	}
	l.shoot("1-open")
	close(release)
	waittest.Until(t, func() bool {
		shown := make(chan preview.Renderer, 1)
		l.a.Invoke(func() { shown <- l.q.view.Renderer() })
		return waittest.For(t, shown, "what Quick Look shows") == preview.Image
	}, "the picture to land")

	strips := make(chan image.Point, 1)
	// The strip's bounds say where the pointer must press to drag, and a
	// tree answers them only once it has been arranged: before the first
	// arrange they are all zero and the press lands outside the window.
	waittest.Until(t, func() bool {
		l.a.Invoke(func() {
			titles := treetest.WithClass(l.q.view.Root(), "preview-title")
			if len(titles) == 0 {
				return
			}
			b := titles[0].(widget.Boundser).Bounds()
			if b.W == 0 || b.H == 0 {
				return
			}
			select {
			case strips <- image.Pt(b.X+b.W/4, b.Y+b.H/2):
			default:
			}
		})
		return len(strips) > 0
	}, "the title strip to be laid out")
	strip := waittest.For(t, strips, "the title strip's place")
	content := opened.Min.Add(opened.Size().Sub(image.Pt(int(asked.Width), int(asked.Height))).Div(2))
	at := content.Add(strip)
	move := func(p image.Point) error {
		return l.pointer.MotionAbsolute(uint32(p.X-output.Min.X), uint32(p.Y-output.Min.Y), uint32(output.Dx()), uint32(output.Dy()))
	}
	by := image.Pt(-120, -60)
	if err := errors.Join(move(at), l.pointer.Button(evButtonLeft, true), l.pointer.Roundtrip()); err != nil {
		t.Fatal(err)
	}
	nudge := 0
	l.window("lys-wm's move grab to follow the pointer", func(w wmipc.Window) bool {
		nudge ^= 1
		if err := errors.Join(move(at.Add(image.Pt(nudge, 0))), l.pointer.Roundtrip()); err != nil {
			t.Fatal(err)
		}
		return rectOf(w.Rect).Min != opened.Min
	})
	for i := 1; i <= 4; i++ {
		if err := errors.Join(move(at.Add(by.Mul(i).Div(4))), l.pointer.Roundtrip()); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(l.pointer.Button(evButtonLeft, false), l.pointer.Roundtrip()); err != nil {
		t.Fatal(err)
	}
	moved := opened.Add(by)
	l.window("Quick Look moved by its title strip at the size it opened at", func(w wmipc.Window) bool {
		return near(rectOf(w.Rect).Min, moved.Min, 2) && rectOf(w.Rect).Size() == opened.Size()
	})
	if err := l.wm.Dispatch(l.t.Context(), "resizeactive 160 90"); err != nil {
		t.Fatal(err)
	}
	left := image.Rectangle{Min: moved.Min, Max: moved.Max.Add(image.Pt(160, 90))}
	l.window("Quick Look resized by lys-wm", func(w wmipc.Window) bool {
		return near(rectOf(w.Rect).Min, left.Min, 2) && near(rectOf(w.Rect).Max, left.Max, 2)
	})
	l.shoot("2-moved-and-resized")

	l.key(evRight)
	waittest.Until(t, func() bool {
		l.mu.Lock()
		defer l.mu.Unlock()
		return slices.Equal(l.arrows, []xkb.Keysym{xkb.KeyRight})
	}, "Right to step the host")
	l.key(evSpace)
	l.gone("Space to close Quick Look")
	l.mu.Lock()
	closed := l.closed
	l.mu.Unlock()
	if closed != 1 {
		t.Errorf("Space closing Quick Look ran closed %d times", closed)
	}

	l.open(path)
	askedSize := image.Pt(int(asked.Width), int(asked.Height))
	fitted := func(w wmipc.Window) bool {
		d := rectOf(w.Rect).Size().Sub(askedSize)
		return d.X >= 0 && d.Y >= 0 && d.X <= 16 && d.Y <= 16
	}
	again := l.window("the next Quick Look", func(w wmipc.Window) bool { return w.Floating && fitted(w) })
	if got := rectOf(again.Rect); !near(centre(got), centre(left), 2) {
		t.Errorf("the next Quick Look sits centred at %v, want %v where the last was left", centre(got), centre(left))
	}
	l.shoot("3-reopened")
	l.key(1)
	l.gone("Escape to close Quick Look")
}

// Over a layer surface spanning the output that holds the keyboard, as
// the launcher's does, Quick Look shows on top and the keys stay with
// the layer: Space there does not close Quick Look, as the launcher
// closes it itself.
func TestQuickLookShowsOverTheLauncherOnLysWM(t *testing.T) {
	l := startLiveLook(t, nil)
	outs, err := l.wm.Outputs(l.t.Context())
	if err != nil || len(outs) == 0 {
		t.Fatalf("lys-wm's outputs %v: %v", outs, err)
	}
	output := rectOf(outs[0].Rect)
	scrim := render.RGBA(0x20, 0xa0, 0x40, 0xff)
	keys := make(chan struct{}, 8)
	mapped := make(chan error, 1)
	launcherRoot := widget.NewBox(widget.Column, 0, 0)
	var launcher *app.LayerWindow
	l.a.Invoke(func() {
		var err error
		launcher, err = l.a.NewLayer(app.LayerConfig{
			Layer: app.LayerOverlay, Anchor: app.AnchorTop | app.AnchorBottom | app.AnchorLeft | app.AnchorRight,
			ExclusiveZone: -1, Keyboard: app.KeyboardExclusive, Namespace: string(layers.Launcher),
			Root: launcherRoot, Background: scrim,
			OnKey: func(*widget.Router, uint32, app.Mods) { keys <- struct{}{} },
		})
		mapped <- err
	})
	if err := waittest.For(t, mapped, "the launcher's layer"); err != nil {
		t.Fatal(err)
	}
	apptest.Drawn(t, l.a, apptest.On(l.a, launcher.HostSurface), launcherRoot.Invalidate)
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("first line\nsecond line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	l.open(path)
	w := l.window("Quick Look floating over the launcher", func(w wmipc.Window) bool { return w.Floating && w.Rect.Width > 0 })
	img := l.grab()
	if l.shots != "" {
		l.shoot("4-over-the-launcher")
	}
	at := func(p image.Point) render.Color {
		r, g, b, _ := img.At(p.X-output.Min.X, p.Y-output.Min.Y).RGBA()
		return render.RGBA(uint8(r>>8), uint8(g>>8), uint8(b>>8), 0xff)
	}
	inside := centre(rectOf(w.Rect))
	if got := at(inside); got == scrim {
		t.Errorf("the launcher's layer covers Quick Look at %v", inside)
	}
	if got := at(output.Min.Add(image.Pt(5, 5))); got != scrim {
		t.Errorf("the launcher's corner shows %v, want its own %v", got, scrim)
	}
	l.key(evSpace)
	waittest.For(t, keys, "Space at the launcher")
	if windows, err := l.wm.Windows(l.t.Context()); err != nil || !slices.ContainsFunc(windows, func(w wmipc.Window) bool { return w.AppID == wmipc.QuickLookAppID }) {
		t.Errorf("Space with the launcher holding the keyboard closed Quick Look: %v %v", windows, err)
	}
}

// Every item Quick Look steps to on a real lys-wm takes a window of the
// size Quick Look gives it around the centre the window already had, on
// its output.
func TestQuickLookFramesEachItemItStepsToOnLysWM(t *testing.T) {
	l := startLiveLook(t, nil)
	outs, err := l.wm.Outputs(l.t.Context())
	if err != nil || len(outs) == 0 {
		t.Fatalf("lys-wm's outputs %v: %v", outs, err)
	}
	output := rectOf(outs[0].Rect)
	picture := func(name string, w, h int) string {
		img := image.NewGray(image.Rect(0, 0, w, h))
		for i := range img.Pix {
			img.Pix[i] = uint8(i % 251)
		}
		path := filepath.Join(t.TempDir(), name)
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(png.Encode(f, img), f.Close()); err != nil {
			t.Fatal(err)
		}
		return path
	}
	text := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(text, []byte("first line\nsecond line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	items := []Item{{Path: picture("wide.png", 4000, 1000)}, {Path: picture("tall.png", 1000, 4000)}, {Path: text}}
	next := 0
	l.a.Invoke(func() {
		l.q.Open(items[0], Look{Arrow: func(sym xkb.Keysym) {
			if sym != xkb.KeyRight || next+1 >= len(items) {
				return
			}
			next++
			l.q.Show(items[next])
		}})
	})
	w := l.window("Quick Look floating", func(w wmipc.Window) bool { return w.Floating && w.Rect.Width > 0 })
	opened := rectOf(w.Rect)
	l.mu.Lock()
	asked := l.asked[0]
	l.mu.Unlock()
	frame := opened.Size().Sub(image.Pt(int(asked.Width), int(asked.Height)))
	for i := 1; i < len(items); i++ {
		l.mu.Lock()
		before := len(l.sizes)
		l.mu.Unlock()
		l.key(evRight)
		var want image.Point
		waittest.Until(t, func() bool {
			l.mu.Lock()
			defer l.mu.Unlock()
			if len(l.sizes) == before {
				return false
			}
			want = l.sizes[len(l.sizes)-1]
			return true
		}, "the next item's size")
		w = l.window("Quick Look framed for the next item", func(w wmipc.Window) bool {
			return rectOf(w.Rect).Size() == want.Add(frame)
		})
		got := rectOf(w.Rect)
		if !near(centre(got), centre(opened), 1) {
			t.Errorf("item %d moved Quick Look's centre to %v from %v", i, centre(got), centre(opened))
		}
		if !got.In(output) {
			t.Errorf("item %d left Quick Look at %v, past its output %v", i, got, output)
		}
		if got.Size() == opened.Size() {
			t.Errorf("item %d kept the first item's size %v", i, opened.Size())
		}
	}
}
