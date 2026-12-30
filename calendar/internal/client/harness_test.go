package client

import (
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/quickadd"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

type offer struct {
	text, label string
	do          func()
}

type choice struct {
	title   string
	options []string
	chose   func(i int)
}

// disk is Files in memory.
type disk struct {
	mu   sync.Mutex
	held map[string][]byte
}

func (d *disk) Read(path string) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	data, ok := d.held[path]
	if !ok {
		return nil, &os.PathError{Op: "open", Path: path, Err: os.ErrNotExist}
	}
	return data, nil
}

func (d *disk) Write(path string, data []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.held == nil {
		return errDown
	}
	d.held[path] = data
	return nil
}

// harness is the window's host: a loop of its own, and what the client asked
// of the window.
type harness struct {
	*windowtest.Opening
	t      *testing.T
	c      *Client
	fake   *fakeCalendar
	logged *logtest.Log
	memory remember.File[Remembered]
	disk   *disk

	focused  widget.Widget
	title    string
	offers   []offer
	sheets   [][]widget.ShortcutSection
	settings []settingspage.Setting
	popovers []*app.PopoverConfig
	opened   []string
	choices  []choice
	// files are those the user picks, and printed what was put on paper unless
	// unprinted says why not.
	files     []string
	printed   []app.PrintJob
	unprinted error
	// held has the timers that wait for elapse, nil where time goes by at once.
	held []func()
	// after is the clock the timers wait by, if they do.
	after func(time.Duration, func()) func()

	queue   chan func()
	mu      sync.Mutex
	stopped bool
	drained chan struct{}
	started atomic.Int64
	running atomic.Int64
	work    sync.WaitGroup
}

type setup struct {
	style func(*config.StylingConfig)
	// faces are what text is drawn in, those of treetest for none.
	faces  widget.VariantFunc
	region Region
	// options are those of the settings, their defaults for nil.
	options func(*config.CalendarConfig)
	memory  remember.File[Remembered]
	// service is what the window asks, the fake for none.
	service Service
}

func newHarness(t *testing.T, fake *fakeCalendar) *harness {
	t.Helper()
	return newHarnessWith(t, fake, setup{})
}

func remembering(t *testing.T, r Remembered) remember.File[Remembered] {
	t.Helper()
	m := remember.In[Remembered](t.TempDir())
	if err := m.Keep(r); err != nil {
		t.Fatal(err)
	}
	return m
}

func newHarnessWith(t *testing.T, fake *fakeCalendar, s setup) *harness {
	t.Helper()
	if s.memory.Path == "" {
		s.memory = remembering(t, Remembered{})
	}
	if s.region == (Region{}) {
		s.region = Region{WeekStart: time.Monday}
	}
	if s.faces == nil {
		s.faces = treetest.Variants(t)
	}
	if s.service == nil {
		s.service = fake
	}
	hs := &harness{Opening: windowtest.NotOpen(t), t: t, fake: fake, logged: &logtest.Log{}, memory: s.memory, disk: &disk{held: map[string][]byte{}}, queue: make(chan func(), 1024), drained: make(chan struct{})}
	go func() {
		defer close(hs.drained)
		for fn := range hs.queue {
			hs.run(fn)
		}
	}()
	t.Cleanup(hs.end)
	conf := config.Defaults()
	conf.Animations.Enabled = false
	if s.style != nil {
		s.style(&conf.Styling)
	}
	if s.options != nil {
		s.options(&conf.Calendar)
	}
	theme := apptheme.New(conf)
	clock := barview.ClockNames(shelllocale.Desktop())
	hs.run(func() {
		widget.SetMessageCatalog(Words{Clock: clock})
		hs.c = New(Config{
			Font: s.faces(false, false), Scale: float64(conf.Styling.Scale),
			Variants: s.faces, Host: hs, Service: s.service, Accounts: fake, Contacts: fake.contacts, ContactsWindow: &fake.desk, MailWindow: fake, Sheet: theme.Sheet, KeySym: treetest.KeySym,
			Zone: zone, Now: func() time.Time { return now }, Clock: clock, Region: s.region, Options: conf.Calendar,
			Reader: quickadd.For("en-US"),
			Log:    log.New(hs.logged, "", 0), Memory: s.memory,
			Files: hs.disk, Paper: app.PaperA4, OnPaper: theme.OnPaper,
		})
	})
	return hs
}

func (hs *harness) end() {
	hs.mu.Lock()
	hs.stopped = true
	close(hs.queue)
	hs.mu.Unlock()
	<-hs.drained
	hs.c.Close()
	hs.work.Wait()
}

func (hs *harness) Invoke(fn func()) {
	hs.started.Add(1)
	hs.enqueue(fn)
}

func (hs *harness) enqueue(fn func()) {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	if !hs.stopped {
		hs.queue <- fn
	}
}

func (hs *harness) Spawn(fn func()) {
	hs.started.Add(1)
	hs.running.Add(1)
	hs.work.Go(func() {
		defer hs.running.Add(-1)
		fn()
	})
}

// After runs fn at once, as if the time went by, or holds it for elapse.
func (hs *harness) After(d time.Duration, fn func()) func() {
	if hs.after != nil {
		return hs.after(d, fn)
	}
	var stopped atomic.Bool
	fire := func() {
		if !stopped.Load() {
			fn()
		}
	}
	if hs.held != nil {
		hs.held = append(hs.held, fire)
	} else {
		hs.Invoke(fire)
	}
	return func() { stopped.Store(true) }
}

// elapse has the time that is waited for go by.
func (hs *harness) elapse() {
	fires := hs.held
	hs.held = hs.held[:0:0]
	for _, fire := range fires {
		fire()
	}
}

func (hs *harness) Focus(w widget.Widget) error {
	hs.Needs("Focus")
	hs.focused = w
	return nil
}

func (hs *harness) Focused() widget.Widget { return hs.focused }

func (hs *harness) SetTitle(title string) {
	hs.Needs("SetTitle")
	hs.title = title
}

func (hs *harness) Toast(text string, undo func()) { hs.Offer(text, "undo", undo) }

func (hs *harness) Offer(text, label string, do func()) {
	hs.Needs("Offer")
	hs.offers = append(hs.offers, offer{text: text, label: label, do: do})
}

func (hs *harness) OpenSetting(s settingspage.Setting) {
	hs.Needs("OpenSetting")
	hs.settings = append(hs.settings, s)
}

func (hs *harness) Shortcuts(_ string, sections []widget.ShortcutSection) {
	hs.Needs("Shortcuts")
	hs.sheets = append(hs.sheets, sections)
}

func (hs *harness) Popover(cfg app.PopoverConfig) (func(), error) {
	hs.Needs("Popover")
	if err := hs.Grab(); err != nil {
		return nil, err
	}
	p := &cfg
	hs.popovers = append(hs.popovers, p)
	cfg.Content.(interface{ AttachStylesheet(*widget.Stylesheet) }).AttachStylesheet(hs.c.cfg.Sheet)
	return func() {
		if closed := p.OnClosed; closed != nil {
			p.OnClosed = nil
			closed()
		}
	}, nil
}

func (hs *harness) Choose(title string, options []string, chose func(i int)) {
	hs.Needs("Choose")
	hs.choices = append(hs.choices, choice{title: title, options: options, chose: chose})
}

func (hs *harness) ChooseFiles(_ string, chose func(paths []string)) {
	hs.Needs("ChooseFiles")
	chose(hs.files)
}

func (hs *harness) SaveFile(_, name string, chose func(path string)) {
	hs.Needs("SaveFile")
	chose("/home/" + name)
}

func (hs *harness) Print(job app.PrintJob, done func(error)) {
	hs.Needs("Print")
	hs.printed = append(hs.printed, job)
	done(hs.unprinted)
}

func (hs *harness) OpenURI(uri string) {
	hs.Needs("OpenURI")
	hs.opened = append(hs.opened, uri)
}

func (hs *harness) run(fn func()) {
	treetest.Loop.Lock()
	defer treetest.Loop.Unlock()
	fn()
}

func (hs *harness) settle() {
	hs.t.Helper()
	waittest.UntilSlow(hs.t, func() bool {
		started, idle := hs.started.Load(), hs.running.Load() == 0
		done := make(chan struct{})
		hs.enqueue(func() { close(done) })
		<-done
		return idle && hs.started.Load() == started
	}, "the calendar to settle")
}

func (hs *harness) do(fn func()) {
	hs.t.Helper()
	hs.run(fn)
	hs.settle()
}

// start opens the window and has the user be in it.
func (hs *harness) start() *harness {
	hs.t.Helper()
	hs.Use()
	return hs.startUnused()
}

// startUnused opens the window for what others ask of it, with the user elsewhere.
func (hs *harness) startUnused() *harness {
	hs.t.Helper()
	hs.Open()
	hs.do(hs.c.Start)
	return hs
}

// key presses sym in the window with the keyboard on focus.
func (hs *harness) key(focus widget.Widget, sym xkb.Keysym, mods app.Mods) {
	hs.t.Helper()
	hs.do(func() {
		size := hs.c.root.Bounds()
		if size.Empty() {
			size = render.Rect{W: windowWidth, H: windowHeight}
		}
		widget.ArrangeOwn(hs.c.Root(), size)
		r := &widget.Router{Root: hs.c.Root()}
		if focus != nil {
			if err := r.SetFocus(focus); err != nil {
				hs.t.Fatalf("focus %T: %v", focus, err)
			}
		}
		if a, ok := widget.KeyActionForSym(sym); ok {
			r.KeyAction(a, widget.Mods(mods))
		}
		hs.c.OnKey()(r, treetest.Code(sym), mods)
	})
}

// said is what the last toast says.
func (hs *harness) said() (o offer) {
	hs.run(func() {
		if len(hs.offers) > 0 {
			o = hs.offers[len(hs.offers)-1]
		}
	})
	return o
}

// titles are those of the events the days have on show.
func (hs *harness) titles(first, last widget.Date) (out []string) {
	hs.run(func() {
		for _, e := range hs.c.book.Events(first, last) {
			out = append(out, e.Title)
		}
	})
	hs.settle()
	return out
}

func october(day int) widget.Date { return widget.Date{Year: 2026, Month: time.October, Day: day} }

// goldens are the shots that are held to what they were.
var goldens = map[string]bool{
	"week-dark-1240": true, "week-light-1240": true, "week-dark-620": true, "month-light-1240": true,
	"todos-dark-1240": true, "todos-page-dark": true, "todos-board-day-dark": true, "agenda-light-620": true, "year-light-1240": true, "page-week": true, "page-month": true, "popover-event-dark": true, "popover-new-light": true, "popover-todo-light": true, "sheet-event-dark": true, "sheet-todo-new-light": true,
	"problems-week-light-1240": true, "popover-problems-dark": true,
	"question-originals-dark": true, "question-originals-light": true, "question-originals-contrast": true, "question-guests-light": true,
	"options-week-dark-1240": true, "options-month-light-1240": true,
}

// frames draws the client in a window.
type frames struct {
	hs   *harness
	d    *treetest.Frames
	size render.Rect
}

func newFrames(t *testing.T, hs *harness, w, h int) *frames {
	t.Helper()
	return newFramesOf(t, hs, hs.c.Root(), w, h)
}

func newFramesOf(t *testing.T, hs *harness, root widget.Widget, w, h int) *frames {
	t.Helper()
	f := &frames{hs: hs, d: treetest.NewFrames(treetest.DrawRaster), size: render.Rect{W: w, H: h}}
	hs.run(func() { f.d.Start(t, root, w, h, render.FractionalDenom, render.Color(0xff000000)) })
	f.draw(t)
	return f
}

// scale moves the window to an output of device scale num/120.
func (f *frames) scale(t *testing.T, num int) {
	t.Helper()
	f.hs.run(func() { f.d.SetScale(num) })
	f.draw(t)
}

// draw draws until nothing the client reads is still to come.
func (f *frames) draw(t *testing.T) {
	t.Helper()
	for range 8 {
		f.frame(t)
	}
}

func (f *frames) frame(t *testing.T) {
	t.Helper()
	f.hs.run(func() { f.d.Frame(t) })
	f.hs.settle()
}

func (f *frames) shot(t *testing.T, name string) {
	t.Helper()
	saveShot(t, f.picture(t), name)
}

func (f *frames) picture(t *testing.T) (img *image.NRGBA) {
	t.Helper()
	f.hs.run(func() { img = windowtest.Shown(t, f.d, f.size) })
	return img
}

// saveShot holds img to its golden where it has one, and saves it to be
// looked at.
func saveShot(t *testing.T, img *image.NRGBA, name string) {
	t.Helper()
	if goldens[name] {
		golden.Check(t, filepath.Join("testdata", "golden"), name, img, golden.Tolerance{})
	}
	dir := os.Getenv(windowtest.ShotDir)
	if dir == "" {
		return
	}
	file, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
}
