// Package windowtest is the window of an app for the tests of what it shows: a
// loop of its own, what the app asked of the window, and its frames.
package windowtest

import (
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

// Offer is a toast and what its button does, nil for one without.
type Offer struct {
	Text, Label string
	Do          func()
}

// Saving is a question where to save a file.
type Saving struct {
	Title, Name string
	Chose       func(path string)
}

// Host is a window. What it was asked is read in Run or after Settle.
type Host struct {
	*Opening
	Focused  widget.Widget
	Title    string
	Offers   []Offer
	Sheets   [][]widget.ShortcutSection
	Popovers []*app.PopoverConfig
	// Savings are the questions where to save a file.
	Savings []Saving
	// Opened are the addresses that were.
	Opened []string
	// Copied is what is on the clipboard.
	Copied transfer.Content

	t     *testing.T
	sheet *widget.Stylesheet
	// held has the timers that wait for Elapse, nil where time goes by at once.
	held []func()

	queue   chan func()
	mu      sync.Mutex
	stopped bool
	drained chan struct{}
	started atomic.Int64
	running atomic.Int64
	// spawned is how much was to run beside the loop so far.
	spawned atomic.Int64
	work    sync.WaitGroup
}

// New is a window styled by sheet, which is not there until Open. As the test ends its loop does, then closed
// runs, and then what was spawned is waited for.
func New(t *testing.T, sheet *widget.Stylesheet, closed func()) *Host {
	t.Helper()
	h := &Host{Opening: NotOpen(t), t: t, sheet: sheet, queue: make(chan func(), 1024), drained: make(chan struct{})}
	go func() {
		defer close(h.drained)
		for fn := range h.queue {
			h.Run(fn)
		}
	}()
	t.Cleanup(func() {
		h.mu.Lock()
		h.stopped = true
		close(h.queue)
		h.mu.Unlock()
		<-h.drained
		closed()
		h.work.Wait()
	})
	return h
}

// Invoke implements offloop.Loop.
func (h *Host) Invoke(fn func()) {
	h.started.Add(1)
	h.enqueue(fn)
}

func (h *Host) enqueue(fn func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.stopped {
		h.queue <- fn
	}
}

// Spawn implements offloop.Loop.
func (h *Host) Spawn(fn func()) {
	h.started.Add(1)
	h.running.Add(1)
	h.spawned.Add(1)
	h.work.Go(func() {
		defer h.running.Add(-1)
		fn()
	})
}

// After runs fn at once, as if the time went by, or holds it for Elapse.
func (h *Host) After(_ time.Duration, fn func()) func() {
	var stopped atomic.Bool
	fire := func() {
		if !stopped.Load() {
			fn()
		}
	}
	if h.held != nil {
		h.held = append(h.held, fire)
	} else {
		h.Invoke(fire)
	}
	return func() { stopped.Store(true) }
}

// Hold has the timers wait for Elapse from now on.
func (h *Host) Hold() { h.Run(func() { h.held = []func(){} }) }

// Elapse has the time that is waited for go by.
func (h *Host) Elapse() {
	h.t.Helper()
	h.Do(func() {
		fires := h.held
		h.held = []func(){}
		for _, fire := range fires {
			fire()
		}
	})
}

// Focus puts the keyboard on w.
func (h *Host) Focus(w widget.Widget) error {
	h.Needs("Focus")
	h.Focused = w
	return nil
}

// SetTitle titles the window.
func (h *Host) SetTitle(title string) {
	h.Needs("SetTitle")
	h.Title = title
}

// Toast shows what can be undone.
func (h *Host) Toast(text string, undo func()) { h.Offer(text, "undo", undo) }

// Offer shows a toast with a button.
func (h *Host) Offer(text, label string, do func()) {
	h.Needs("Offer")
	h.Offers = append(h.Offers, Offer{Text: text, Label: label, Do: do})
}

// Shortcuts shows the sheet of the keys.
func (h *Host) Shortcuts(_ string, sections []widget.ShortcutSection) {
	h.Needs("Shortcuts")
	h.Sheets = append(h.Sheets, sections)
}

// Popover opens a popover, which dismiss closes.
func (h *Host) Popover(cfg app.PopoverConfig) (dismiss func(), err error) {
	h.Needs("Popover")
	if cfg.Dismissal == app.PopoverGrabs {
		if err := h.Grab(); err != nil {
			return nil, err
		}
	}
	p := &cfg
	h.Popovers = append(h.Popovers, p)
	h.style(cfg.Content)
	return func() {
		h.Popovers = slices.DeleteFunc(h.Popovers, func(o *app.PopoverConfig) bool { return o == p })
		if closed := p.OnClosed; closed != nil {
			p.OnClosed = nil
			closed()
		}
	}, nil
}

func (h *Host) style(content widget.Widget) {
	h.t.Helper()
	styled, ok := content.(interface{ AttachStylesheet(*widget.Stylesheet) })
	if !ok {
		h.t.Fatalf("%T takes no stylesheet", content)
	}
	styled.AttachStylesheet(h.sheet)
}

// OpenURI opens an address.
func (h *Host) OpenURI(uri string) {
	h.Needs("OpenURI")
	h.Opened = append(h.Opened, uri)
}

// SaveFile asks where to save a file.
func (h *Host) SaveFile(title, name string, chose func(path string)) {
	h.Needs("SaveFile")
	h.Savings = append(h.Savings, Saving{Title: title, Name: name, Chose: chose})
}

// Copy keeps content as Copied.
func (h *Host) Copy(content transfer.Content) error {
	h.Needs("Copy")
	h.Copied = content
	return nil
}

// Run runs fn as the loop does.
func (*Host) Run(fn func()) {
	treetest.Loop.Lock()
	defer treetest.Loop.Unlock()
	fn()
}

// Settle waits until nothing is on its way.
func (h *Host) Settle() {
	h.t.Helper()
	waittest.UntilSlow(h.t, func() bool {
		started, idle := h.started.Load(), h.running.Load() == 0
		done := make(chan struct{})
		h.enqueue(func() { close(done) })
		<-done
		return idle && h.started.Load() == started
	}, "the window to settle")
}

// Do is Run and then Settle.
func (h *Host) Do(fn func()) {
	h.t.Helper()
	h.Run(fn)
	h.Settle()
}

// Said is the last toast.
func (h *Host) Said() (o Offer) {
	h.Run(func() {
		if len(h.Offers) > 0 {
			o = h.Offers[len(h.Offers)-1]
		}
	})
	return o
}

// Asked is the popover that is open.
func (h *Host) Asked() (p *app.PopoverConfig) {
	h.t.Helper()
	h.Run(func() {
		if len(h.Popovers) > 0 {
			p = h.Popovers[len(h.Popovers)-1]
		}
	})
	if p == nil {
		h.t.Fatal("no popover is open")
	}
	return p
}

// Surface is what widgets open by themselves over Host's window.
type Surface struct {
	// Menu has the items of the menu that is open, nil for none.
	Menu []widget.MenuItem
	// Shown is what is in the popovers that are open.
	Shown []widget.Widget
	// Anchors are what each of Shown hangs from.
	Anchors []widget.Boundser
	h       *Host
}

// Surface has the widgets under root open what they do on it.
func (h *Host) Surface(root widget.Widget) *Surface {
	s := &Surface{h: h}
	h.Run(func() { widget.SetSurfaceHost(root, s) })
	return s
}

// OpenMenu implements widget.SurfaceHost.
func (s *Surface) OpenMenu(_ widget.Boundser, _ widget.TextFace, items []widget.MenuItem, _ widget.MenuOptions) {
	if err := s.h.Grab(); err != nil {
		s.h.t.Errorf("open a menu: %v", err)
		return
	}
	s.Menu = items
}

// OpenPopover implements widget.SurfaceHost.
func (s *Surface) OpenPopover(anchor widget.Boundser, content widget.Widget, opts widget.PopoverOptions) func() {
	if !opts.NoGrab {
		if err := s.h.Grab(); err != nil {
			s.h.t.Errorf("open a popover: %v", err)
			return func() {}
		}
	}
	s.h.style(content)
	s.Shown, s.Anchors = append(s.Shown, content), append(s.Anchors, anchor)
	return func() {
		if at := slices.Index(s.Shown, content); at >= 0 {
			s.Shown, s.Anchors = slices.Delete(s.Shown, at, at+1), slices.Delete(s.Anchors, at, at+1)
			if opts.OnClosed != nil {
				opts.OnClosed()
			}
		}
	}
}

// Focus implements widget.SurfaceHost.
func (s *Surface) Focus(w widget.Widget) error { return s.h.Focus(w) }

// Choose picks the row of the menu that is open that is called label, which
// closes it, or of one of the menus under it.
func (s *Surface) Choose(label string) {
	s.h.t.Helper()
	s.h.Do(func() {
		items := slices.Clone(s.Menu)
		for _, i := range s.Menu {
			items = append(items, i.Items...)
		}
		at := slices.IndexFunc(items, func(i widget.MenuItem) bool { return i.Label == label })
		if at < 0 {
			s.h.t.Fatalf("no menu has %q", label)
		}
		if !items[at].Enabled() {
			s.h.t.Fatalf("%q is off", label)
		}
		s.Menu = nil
		items[at].Run()()
	})
}

// grabbed is what is in the popover that has the keys, nil for the window having
// them.
func (h *Host) grabbed() widget.Widget {
	for _, p := range slices.Backward(h.Popovers) {
		if p.Dismissal == app.PopoverGrabs {
			return p.Content
		}
	}
	return nil
}

// Key presses sym in the window of root with the keyboard on focus, nil for
// nowhere, and then has onKey hear it as a window does.
func (h *Host) Key(root, focus widget.Widget, onKey func(r *widget.Router, code uint32, mods app.Mods), sym xkb.Keysym, mods app.Mods) {
	h.t.Helper()
	h.Use()
	h.Do(func() {
		if at := h.grabbed(); at != nil && !widget.DescendsFrom(root, at) {
			h.Opening.t.Errorf("a key goes to %T, but the popover with %T has the keys", root, at)
		}
		r := &widget.Router{Root: root}
		if focus != nil {
			if err := r.SetFocus(focus); err != nil {
				h.t.Fatalf("focus %T: %v", focus, err)
			}
		}
		if a, ok := widget.KeyActionForSym(sym); ok {
			r.KeyAction(a, widget.Mods(mods))
		}
		onKey(r, treetest.Code(sym), mods)
	})
}

// ShotDir names the variable with the directory windows are saved in for a
// person to look at.
const ShotDir = "LYS_TEST_SHOTS"

// ManualScale is that of the output on which the manual shows a window.
const ManualScale = 2 * render.FractionalDenom

// ForTheManual has do draw a window for the manual, dark and light. name is what
// the picture in this theme of what the manual calls so is saved as.
func ForTheManual(t *testing.T, do func(t *testing.T, name func(string) string, style func(*config.StylingConfig))) {
	for _, theme := range []struct {
		appearance config.Appearance
		suffix     string
	}{{config.AppearanceDark, ""}, {config.AppearanceLight, "-light"}} {
		t.Run(string(theme.appearance), func(t *testing.T) {
			do(t, func(name string) string { return name + theme.suffix }, func(s *config.StylingConfig) {
				s.Appearance, s.PaletteBaseTheme = theme.appearance, "catppuccin-mocha"
			})
		})
	}
}

// Goldens are the shots that are held to what they were, by their names.
type Goldens map[string]bool

// Frames draws a tree in a window. A test under the race detector, which makes
// drawing many times as slow and has nothing to find in it, lays the tree out
// alone.
type Frames struct {
	h    *Host
	root widget.Widget
	d    *treetest.Frames
	size render.Rect
	over []layer
}

// layer is a popover drawn over a window.
type layer struct {
	*Frames
	at image.Point
}

// Over draws popover, a window as large as what is in it, in every picture of f
// from now on: under what anchor tells it hangs from, or over that where there
// is no room for it.
func (f *Frames) Over(popover *Frames, anchor widget.Boundser) {
	f.h.Run(func() {
		b := anchor.Bounds()
		at := image.Pt(b.X, b.Y+b.H+widget.PopoverGap())
		if at.Y+popover.size.H > f.size.H {
			at.Y = b.Y - widget.PopoverGap() - popover.size.H
		}
		f.over = append(f.over, layer{Frames: popover, at: at})
	})
}

// Frames draws root in a window of w by h.
func (h *Host) Frames(root widget.Widget, width, height int) *Frames {
	h.t.Helper()
	return h.frames(root, width, height, anim.MotionFull, render.Color(0xff000000))
}

// StillFrames is Frames without animations, and with nothing behind the window,
// for a shot of what is at rest.
func (h *Host) StillFrames(root widget.Widget, width, height int) *Frames {
	h.t.Helper()
	return h.frames(root, width, height, anim.MotionNone, render.Color(0))
}

func (h *Host) frames(root widget.Widget, width, height int, motion anim.Motion, behind render.Color) *Frames {
	h.t.Helper()
	f := &Frames{h: h, root: root, size: render.Rect{W: width, H: height}}
	if !testbuild.Race {
		f.d = treetest.NewFrames(treetest.DrawRaster)
		f.d.SetMotion(motion)
		h.Run(func() { f.d.Start(h.t, root, width, height, render.FractionalDenom, behind) })
	}
	f.Draw()
	return f
}

// Draw draws until nothing the window waits for is still to come.
func (f *Frames) Draw() {
	f.h.t.Helper()
	for range 8 {
		f.h.Run(f.frame)
		f.h.Settle()
	}
}

func (f *Frames) frame() {
	if f.d == nil {
		widget.ArrangeOwn(f.root, f.size)
		return
	}
	f.d.Frame(f.h.t)
}

// SetScale moves the window to an output of device scale num/120.
func (f *Frames) SetScale(num int) {
	f.h.t.Helper()
	if f.d != nil {
		f.h.Run(func() { f.d.SetScale(num) })
	}
	f.Draw()
}

// Pixels is what is drawn. A test of them skips where nothing is.
func (f *Frames) Pixels() *image.NRGBA {
	f.h.t.Helper()
	if f.d == nil {
		f.h.t.Skip("the race detector draws nothing")
	}
	var img *image.NRGBA
	f.h.Run(func() { img = Shown(f.h.t, f.d, f.size) })
	for _, l := range f.over {
		draw.Draw(img, image.Rectangle{Min: l.at, Max: l.at.Add(image.Pt(l.size.W, l.size.H))}, l.Pixels(), image.Point{}, draw.Over)
	}
	return img
}

// Shown is what d draws in r.
func Shown(t testing.TB, d *treetest.Frames, r render.Rect) *image.NRGBA {
	t.Helper()
	shown := d.Shown(t, r)
	img := image.NewNRGBA(shown.Bounds())
	draw.Draw(img, img.Bounds(), shown, shown.Bounds().Min, draw.Src)
	return img
}

// Shot holds what is drawn to its golden where goldens names it, and saves it
// to be looked at.
func (f *Frames) Shot(goldens Goldens, name string) {
	f.h.t.Helper()
	if f.d != nil {
		goldens.Keep(f.h.t, f.Pixels(), name)
	}
}

// Keep holds img to its golden where g names it, and saves it to be looked at.
func (g Goldens) Keep(t testing.TB, img *image.NRGBA, name string) {
	t.Helper()
	if g[name] {
		defer golden.Check(t, filepath.Join("testdata", "golden"), name, img, golden.Tolerance{})
	}
	dir := os.Getenv(ShotDir)
	if dir == "" {
		return
	}
	file, err := os.Create(filepath.Join(dir, name+".png")) //nolint:gosec // where the person at the tests asked for them
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
}

// Within holds every word on show under root to lie inside the window.
func (f *Frames) Within(where string, root widget.Widget) {
	f.h.t.Helper()
	f.h.Run(func() {
		read(root, func(w widget.Widget) {
			label, ok := w.(*widget.Label)
			if !ok {
				return
			}
			if b := label.Bounds(); !b.Empty() && (b.X < 0 || b.X+b.W > f.size.W) {
				f.h.t.Errorf("%s: %q lies at %+v outside of the %d there are", where, label.Text(), b, f.size.W)
			}
		})
	})
}

// controls are the roles a screen reader stops at, which need a name.
var controls = []widget.Role{
	widget.RoleButton, widget.RoleToggleButton, widget.RoleEntry, widget.RoleTextArea, widget.RoleCheckBox, widget.RoleSwitch,
	widget.RoleSlider, widget.RoleComboBox, widget.RoleRadio, widget.RoleCalendar, widget.RoleList, widget.RoleTabList, widget.RoleSplitter,
}

// documentText are the roles of what a document holds to be read, which say
// what they are by their words.
var documentText = []widget.Role{widget.RoleTextArea, widget.RoleList}

// read visits what is on show below w as a screen reader does.
func read(w widget.Widget, visit func(widget.Widget)) {
	if !widget.IsVisible(w) {
		return
	}
	visit(w)
	for _, k := range widget.AppendAccessibleChildren(w, nil) {
		read(k, visit)
	}
}

// unlisted reports the lists of the toolkit and what they put around a line,
// which have no role in any app yet; the lines themselves are held to theirs.
func unlisted(w widget.Widget) bool {
	return strings.HasPrefix(strings.ToLower(fmt.Sprintf("%T", w)), "*widget.list")
}

// Named holds every control on show under root to have a name, and what the
// keyboard goes to a role.
func (h *Host) Named(where string, root widget.Widget) {
	h.t.Helper()
	seen := 0
	h.Run(func() {
		inDocument := map[widget.Widget]bool{}
		read(root, func(w widget.Widget) {
			if widget.RoleOf(w) == widget.RoleDocument {
				read(w, func(in widget.Widget) { inDocument[in] = true })
			}
		})
		read(root, func(w widget.Widget) {
			d := widget.Describe(w)
			if inDocument[w] && slices.Contains(documentText, d.Role) {
				return
			}
			if slices.Contains(controls, d.Role) {
				seen++
				if d.Name == "" {
					h.t.Errorf("%s: %T, a %s, has no name", where, w, d.Role)
				}
			}
			if widget.FirstFocusable(w) == w && !unlisted(w) && d.Role == widget.RoleNone {
				h.t.Errorf("%s: the keyboard goes to %T, which has no role", where, w)
			}
		})
	})
	if seen == 0 {
		h.t.Errorf("%s: nothing to name", where)
	}
}
