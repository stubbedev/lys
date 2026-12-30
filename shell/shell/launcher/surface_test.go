package launcher

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/colors"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/emoji"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/mime/mimetest"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/launcherview"
	"github.com/stubbedev/lys/desktop/shell/layers"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/fileindex"
	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/launcheripc"
	"github.com/stubbedev/lys/shell/shell/quicklook"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// fakeLoop is the UI loop: Invoke queues, pump runs on the test
// goroutine, as the real loop runs everything on one goroutine.
type fakeLoop struct {
	mu    sync.Mutex
	queue []func()
}

func (l *fakeLoop) invoke(fn func()) {
	l.mu.Lock()
	l.queue = append(l.queue, fn)
	l.mu.Unlock()
}

// queued reports whether work waits for the loop.
func (l *fakeLoop) queued() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.queue) > 0
}

func (l *fakeLoop) pump() {
	for {
		l.mu.Lock()
		q := l.queue
		l.queue = nil
		l.mu.Unlock()
		if len(q) == 0 {
			return
		}
		for _, fn := range q {
			fn()
		}
	}
}

// fakeWindow records what the surface does to its layer. Focus goes
// through a widget.Router over the surface's root, as on the real
// layer, so a request it refuses (a widget outside the shown tree)
// leaves nothing focused here too.
type fakeWindow struct {
	cfg    app.LayerConfig
	closed bool
	router *widget.Router
	// opacity records every fade step.
	opacity []float64
	// opacityErr is a compositor without the alpha modifier.
	opacityErr error
	// refuse fails every SetFocus, as a layer whose surface is gone.
	refuse error
}

func (w *fakeWindow) Close() { w.closed = true }
func (w *fakeWindow) SetFocus(f widget.Widget) error {
	if w.refuse != nil {
		return w.refuse
	}
	return w.router.SetFocus(f)
}
func (w *fakeWindow) focused() widget.Widget { return w.router.Focused() }
func (w *fakeWindow) SetOpacity(alpha float64) error {
	if w.opacityErr != nil {
		return w.opacityErr
	}
	w.opacity = append(w.opacity, alpha)
	return nil
}

type fakeTimer struct {
	d       time.Duration
	fn      func()
	stopped bool
}

type harness struct {
	t       *testing.T
	loop    *fakeLoop
	s       *Surface
	cfg     *config.Config
	windows []*fakeWindow
	timers  []*fakeTimer
	hooks   []string
	// hookInputs are the typed text each hook was told.
	hookInputs []string
	copied     []string
	nextID     uint64
	// styled records the variant faces asked for: "b", "i", "bi".
	styled []string
	// openErr fails every Open, as a compositor refusing the layer.
	openErr error
	// focusErr fails every opened window's SetFocus.
	focusErr error
	owned    []func()
	// looks are Quick Look's windows, in order; lookWaits the patience
	// Quick Look waited out, run by the test.
	looks     []*lookWindow
	lookWaits []func()
	// clock, once runMotion sets it, hosts the tree of every window
	// opened after, as the shell application's clock hosts its windows.
	clock *anim.Clock
}

// runMotion hosts every window the surface opens from now on on a clock
// that runs m.
func (h *harness) runMotion(m anim.Motion) {
	h.clock = anim.NewClock(time.Now)
	h.clock.SetMotion(m)
}

// lookWindow is a Quick Look window the launcher opened.
type lookWindow struct {
	cfg    app.WindowConfig
	title  string
	closed bool
}

func (w *lookWindow) Close()            { w.closed = true }
func (w *lookWindow) SetTitle(t string) { w.title = t }
func (w *lookWindow) BeginMove()        {}

// look is the Quick Look window open, nil for none.
func (h *harness) look() *lookWindow {
	if n := len(h.looks); n > 0 && !h.looks[n-1].closed {
		return h.looks[n-1]
	}
	return nil
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	t.Setenv(xdg.DataHomeEnv, t.TempDir())
	face := treetest.Font(t)
	h := &harness{t: t, loop: &fakeLoop{}, cfg: config.Defaults()}
	h.cfg.Launcher.History.Enable = false
	// Surfaces close at once here; TestSurfacePlaysItsExit animates.
	h.cfg.Animations.Enabled = false
	h.s = New(Deps{
		MIME:      mime.Load([]string{mimetest.Dir(t, nil)}),
		Getenv:    os.Getenv,
		Emoji:     emoji.Table(os.Getenv),
		Now:       time.Now,
		Invoke:    h.loop.invoke,
		FileIcons: widgets.NewFileIcons(h.loop.invoke),
		After: func(d time.Duration, fn func()) func() {
			tm := &fakeTimer{d: d, fn: fn}
			h.timers = append(h.timers, tm)
			return func() { tm.stopped = true }
		},
		Config: func() *config.Config { return h.cfg },
		QuickLook: &quicklook.Windows{
			Open: func(cfg app.WindowConfig) (quicklook.Window, error) {
				w := &lookWindow{cfg: cfg, title: cfg.Title}
				h.looks = append(h.looks, w)
				return w, nil
			},
			KeySym: treetest.KeySym,
			After: func(_ time.Duration, fn func()) func() {
				h.lookWaits = append(h.lookWaits, fn)
				return func() {}
			},
			Sheet:  widget.NewStylesheet("", 0),
			Output: func() *app.Output { return nil },
		},
		Open: func(cfg app.LayerConfig) (Window, error) {
			if h.openErr != nil {
				return nil, h.openErr
			}
			w := &fakeWindow{cfg: cfg, router: &widget.Router{Root: cfg.Root}, refuse: h.focusErr}
			if h.clock != nil {
				h.own(widget.Host(cfg.Root, h.clock))
			}
			h.windows = append(h.windows, w)
			return w, nil
		},
		Font: face,
		Variants: func(bold, italic bool) *render.Typeface {
			key := ""
			if bold {
				key += "b"
			}
			if italic {
				key += "i"
			}
			h.styled = append(h.styled, key)
			return face.(*render.Typeface)
		},
		MonitorWidth: func() int { return 2000 },
		Copy:         func(text string) error { h.copied = append(h.copied, text); return nil },
		FireHook: func(command string, ctx engine.HookContext) {
			if command != "" {
				h.hooks = append(h.hooks, command+":"+ctx.Entry)
				h.hookInputs = append(h.hookInputs, ctx.Input)
			}
		},
		OpenFileIndex: fileindex.Open,
		ShowItem:      engine.ShowItem,
	})
	t.Cleanup(h.stop)
	return h
}

// stop ends the session the test left open, as its client going away
// does, and waits for everything the surface ran off the loop: the next
// test starts with nothing of this one still running.
func (h *harness) stop() {
	h.loop.pump()
	s := h.s
	switch {
	case s.cur != nil:
		s.ClientGone(s.cur.sess.ID)
	case s.panel != nil:
		s.ClientGone(s.panel.sess.ID)
	case s.picker != nil:
		s.ClientGone(s.picker.sess.ID)
	case s.emojiGrid != nil:
		s.ClientGone(s.emojiGrid.sess.ID)
	}
	h.loop.pump()
	done := make(chan struct{})
	go func() {
		s.work.Wait()
		close(done)
	}()
	defer func() {
		select {
		case <-done:
		default:
			stacks := make([]byte, 1<<20)
			h.t.Logf("the surface's work outlives its sessions:\n%s", stacks[:runtime.Stack(stacks, true)])
		}
	}()
	waittest.For(h.t, done, "the surface's work to end with its sessions")
	s.files.close()
	for _, release := range h.owned {
		release()
	}
}

func (h *harness) own(release func()) { h.owned = append(h.owned, release) }

// open starts a session and returns its reply channel.
func (h *harness) open(opts launcheripc.SessionOptions, replace bool, rows ...string) (*launcheripc.Session, <-chan launcheripc.ServerFrame) {
	h.t.Helper()
	ch := make(chan []string, 1)
	if len(rows) > 0 {
		ch <- rows
	}
	close(ch)
	h.nextID++
	sess, reply := launcheripc.NewSession(h.nextID, opts, replace, ch)
	h.s.Open(sess)
	return sess, reply
}

// until pumps the loop until cond holds.
func (h *harness) until(what string, cond func() bool) {
	h.t.Helper()
	waittest.UntilShowing(h.t, func() bool {
		h.loop.pump()
		return cond()
	}, what, h.state)
}

// untilSlow is until for a wait that follows another goroutine's slow
// work, the file index's walk and watch the case here. The ordinary
// limit stops a hang; a machine running a whole gate at once takes
// longer than that without hanging.
func (h *harness) untilSlow(what string, cond func() bool) {
	h.t.Helper()
	waittest.UntilShowingSlow(h.t, func() bool {
		h.loop.pump()
		return cond()
	}, what, h.state)
}

func (h *harness) state() string {
	var b strings.Builder
	h.loop.mu.Lock()
	fmt.Fprintf(&b, "loop: %d queued\n", len(h.loop.queue))
	h.loop.mu.Unlock()
	p := h.s.panel
	if p == nil {
		b.WriteString("panel: none\n")
		return b.String()
	}
	fmt.Fprintf(&b, "panel: field %q, sent edit %d, depth %d, selected %d, moved %v, accept armed %v, closing %v, notice %q\n",
		p.v.Entry.Text(), p.querySeq, p.depth, p.sel, p.moved, p.acceptArmed, p.closing, p.notice)
	if ix := h.s.files.index; ix != nil {
		snap := ix.Snapshot()
		fmt.Fprintf(&b, "index: ready %v, %d folders\n", snap.Ready, len(snap.Folders))
		for f := range snap.Files() {
			fmt.Fprintf(&b, "  %s\n", f.Path())
		}
	}
	f := p.frame
	fmt.Fprintf(&b, "frame: query %q, edit %d, depth %d, late %v, %d rows\n", f.Query, f.QuerySeq, f.Depth, f.Late, len(f.Rows))
	for i, r := range f.Rows {
		if r.Header != "" {
			fmt.Fprintf(&b, "  %d header %q\n", i, r.Header)
			continue
		}
		fmt.Fprintf(&b, "  %d %q %q\n", i, r.Entry.ID, r.Entry.Title)
	}
	return b.String()
}

func (h *harness) key(spec string) bool {
	h.t.Helper()
	accel, err := app.ParseAccel(spec)
	if err != nil {
		h.t.Fatal(err)
	}
	return h.s.keyCaptured(accel)
}

// pointAt lays the open surface out and returns a Router with the
// pointer resting on list row pos, which only exists once laid out.
func (h *harness) pointAt(pos int) (*widget.Router, widget.Point) {
	h.t.Helper()
	v := h.s.cur.views
	treetest.Pointer(v.box, v.List, 800, 600)
	return treetest.Pointer(v.box, listRow(h.t, v, pos), 800, 600)
}

// listRow is the session's row at pos, which must be laid out.
func listRow(t *testing.T, v *views, pos int) *launcherview.RowView {
	t.Helper()
	w, ok := v.List.Row(pos)
	row, isRow := w.(*launcherview.RowView)
	if !ok || !isRow {
		t.Fatalf("row %d is not laid out", pos)
	}
	return row
}

// frame pumps the loop until the session's terminal frame arrives.
func (h *harness) frame(reply <-chan launcheripc.ServerFrame) launcheripc.ServerFrame {
	h.t.Helper()
	var f launcheripc.ServerFrame
	h.until("the session's terminal frame", func() bool {
		select {
		case f = <-reply:
			return true
		default:
			return false
		}
	})
	h.loop.pump()
	return f
}

func dmenu() launcheripc.SessionOptions { return launcheripc.SessionOptions{Dmenu: true} }

func TestDmenuSessionFiltersAndAccepts(t *testing.T) {
	h := newHarness(t)
	_, reply := h.open(dmenu(), false, "alpha", "beta", "gamma")
	h.until("the rows", func() bool { return h.s.cur != nil && h.s.model.len() == 3 })
	if len(h.windows) != 1 {
		t.Fatalf("windows = %d", len(h.windows))
	}
	w := h.windows[0]
	if w.cfg.Namespace != string(layers.Launcher) || w.cfg.Keyboard != app.KeyboardExclusive || w.cfg.Anchor != app.AnchorTop|app.AnchorBottom|app.AnchorLeft|app.AnchorRight || w.cfg.Layer != app.LayerOverlay {
		t.Errorf("layer = %+v", w.cfg)
	}
	if w.focused() != widget.Widget(h.s.cur.views.Entry) || h.s.sel != 0 {
		t.Error("the entry is not focused or the first row not selected")
	}
	h.s.cur.views.Entry.SetText("ga")
	h.until("the filter", func() bool { return h.s.model.len() == 1 })
	if h.s.model.textAt(0) != "gamma" {
		t.Errorf("filtered = %q", h.s.model.textAt(0))
	}
	if !h.key("Return") {
		t.Fatal("Return is bound to accept")
	}
	h.loop.pump()
	f := h.frame(reply)
	if f.Type != launcheripc.FrameResult || f.Code != 0 || len(f.Selected) != 1 || f.Selected[0].Text != "gamma" || f.Filter != "ga" {
		t.Errorf("result = %+v", f)
	}
	h.until("the session to end", func() bool { return h.s.cur == nil })
	if !w.closed {
		t.Error("the surface stayed mapped")
	}
	if h.key("Return") {
		t.Error("a key reached a closed session")
	}
}

func TestEntryTakesFocusOnEveryOpen(t *testing.T) {
	for _, animated := range []bool{false, true} {
		h := newHarness(t)
		h.cfg.Animations.Enabled = animated
		entryFocused := func(what string, w *fakeWindow) *active {
			t.Helper()
			h.until(what, func() bool { return h.s.cur != nil && h.s.cur.win == Window(w) })
			if got := w.focused(); got != widget.Widget(h.s.cur.views.Entry) {
				t.Errorf("animated %v, %s: focus = %v, want the entry", animated, what, got)
			}
			return h.s.cur
		}
		_, first := h.open(dmenu(), false, "a")
		h.until("the first surface", func() bool { return len(h.windows) == 1 })
		was := entryFocused("the first open", h.windows[0])
		h.key("Escape")
		h.frame(first)
		_, _ = h.open(dmenu(), false, "b")
		h.until("the reopened surface", func() bool { return len(h.windows) == 2 })
		reopened := entryFocused("the reopen after a hide", h.windows[1])
		if h.windows[1].focused() == widget.Widget(was.views.Entry) {
			t.Errorf("animated %v: the reopened surface focuses the ended session's entry", animated)
		}
		_, _ = h.open(dmenu(), true, "c")
		h.until("the replacing surface", func() bool { return len(h.windows) == 3 })
		entryFocused("a -replace", h.windows[2])
		if h.windows[2].focused() == widget.Widget(reopened.views.Entry) {
			t.Errorf("animated %v: the replacing surface focuses the displaced session's entry", animated)
		}
	}
}

func TestUnmappableSurfaceCancelsWithoutFocus(t *testing.T) {
	h := newHarness(t)
	h.openErr = errors.New("no layer shell")
	_, reply := h.open(dmenu(), false, "a")
	if f := h.frame(reply); f.Type != launcheripc.FrameCancelled || f.Code != 1 {
		t.Errorf("an unmappable surface = %+v, want cancelled with code 1", f)
	}
	if len(h.windows) != 0 || h.s.cur != nil {
		t.Errorf("windows = %d, session live %v; want nothing mapped or focused", len(h.windows), h.s.cur != nil)
	}
}

// A surface whose entry cannot take focus could not be typed into: the
// session ends cancelled with code 1 and the surface closes.
func TestUnfocusableEntryCancelsAndCloses(t *testing.T) {
	h := newHarness(t)
	h.focusErr = app.ErrClosed
	_, reply := h.open(dmenu(), false, "a")
	if f := h.frame(reply); f.Type != launcheripc.FrameCancelled || f.Code != 1 {
		t.Errorf("an unfocusable entry = %+v, want cancelled with code 1", f)
	}
	if len(h.windows) != 1 || !h.windows[0].closed || h.s.cur != nil {
		t.Errorf("windows = %d, session live %v; want the one surface closed", len(h.windows), h.s.cur != nil)
	}
}

func TestUnboundKeysReachTheEntryAndCancelCloses(t *testing.T) {
	h := newHarness(t)
	_, reply := h.open(dmenu(), false, "one")
	h.until("the rows", func() bool { return h.s.model.len() == 1 })
	if h.key("a") {
		t.Error("a plain letter was captured instead of typed")
	}
	h.key("Escape")
	if f := h.frame(reply); f.Type != launcheripc.FrameCancelled || f.Code != 1 {
		t.Errorf("cancel = %+v", f)
	}
}

func TestBusyReplaceAndClientGone(t *testing.T) {
	h := newHarness(t)
	_, first := h.open(dmenu(), false, "a")
	h.until("the first session", func() bool { return h.s.cur != nil })
	_, busy := h.open(dmenu(), false, "b")
	h.loop.pump()
	if f := h.frame(busy); f.Type != launcheripc.FrameBusy {
		t.Errorf("a second session without -replace = %+v", f)
	}
	second, _ := h.open(dmenu(), true, "c")
	h.loop.pump()
	if f := h.frame(first); f.Type != launcheripc.FrameCancelled || f.Code != 1 {
		t.Errorf("the displaced session = %+v", f)
	}
	if h.s.cur == nil || h.s.cur.sess != second || !h.windows[0].closed {
		t.Fatal("-replace did not take over")
	}
	// A stale ClientGone leaves the live session alone; its own ends it.
	h.s.ClientGone(1)
	h.loop.pump()
	if h.s.cur == nil {
		t.Fatal("another connection's ClientGone closed the session")
	}
	h.s.ClientGone(second.ID)
	h.loop.pump()
	if h.s.cur != nil || !h.windows[1].closed {
		t.Error("ClientGone did not close its session")
	}
}

func TestDumpRepliesWithTheFilteredListUnmapped(t *testing.T) {
	h := newHarness(t)
	opts := dmenu()
	opts.Dump = true
	filter := "e"
	opts.Filter = &filter
	_, reply := h.open(opts, false, "one", "two", "three")
	h.until("the matches", func() bool { return len(h.timers) > 0 })
	if len(h.windows) != 0 {
		t.Error("-dump mapped the surface")
	}
	// Each match list restarts the debounce; the last one replies.
	last := h.timers[len(h.timers)-1]
	if last.d != dumpDebounce {
		t.Errorf("debounce = %v", last.d)
	}
	h.until("the filtered matches", func() bool { return h.s.model.len() == 2 })
	last = h.timers[len(h.timers)-1]
	last.fn()
	f := h.frame(reply)
	if f.Type != launcheripc.FrameDump || len(f.Items) != 2 || f.Items[0] != "one" || f.Items[1] != "three" {
		t.Errorf("dump = %+v", f)
	}
}

func TestAFilterNarrowsAnInteractiveSessionFromItsFirstMatches(t *testing.T) {
	h := newHarness(t)
	opts := dmenu()
	filter := "ga"
	opts.Filter = &filter
	_, reply := h.open(opts, false, "alpha", "beta", "gamma")
	h.until("the first matches", func() bool { return h.s.cur != nil && len(h.s.model.items) > 0 })
	if len(h.windows) != 1 {
		t.Fatalf("windows = %d, want the session shown", len(h.windows))
	}
	if got := h.s.cur.views.Entry.Text(); got != filter {
		t.Errorf("field = %q, want %q", got, filter)
	}
	if n := h.s.model.len(); n != 1 || h.s.model.textAt(0) != "gamma" {
		t.Fatalf("first matches = %d rows, top %q; want only gamma", n, h.s.model.textAt(0))
	}
	h.s.cur.views.Entry.SetText("a")
	h.until("the edit's matches", func() bool { return h.s.model.len() == 3 })
	h.s.cur.views.Entry.SetText(filter)
	h.until("the filter again", func() bool { return h.s.model.len() == 1 })
	h.key("Return")
	if f := h.frame(reply); f.Type != launcheripc.FrameResult || len(f.Selected) != 1 || f.Selected[0].Text != "gamma" || f.Filter != filter {
		t.Errorf("result = %+v, want gamma under the filter", f)
	}
}

func TestAnUnmatchedFilterShowsNoRowsAndAcceptsTheText(t *testing.T) {
	h := newHarness(t)
	opts := dmenu()
	filter := "zz"
	opts.Filter = &filter
	_, reply := h.open(opts, false, "alpha", "beta")
	h.until("the first matches", func() bool { return h.s.cur != nil && len(h.s.model.items) > 0 })
	if n := h.s.model.len(); n != 0 {
		t.Fatalf("rows = %d, want none for a filter matching nothing", n)
	}
	h.key("Return")
	if f := h.frame(reply); f.Type != launcheripc.FrameResult || len(f.Selected) != 1 || f.Selected[0].Text != filter {
		t.Errorf("result = %+v, want the typed filter accepted", f)
	}
}

func TestADialogWiresNoQueryAndRefusesEngineCommands(t *testing.T) {
	h := newHarness(t)
	msg := "no network"
	filter := "x"
	h.open(launcheripc.SessionOptions{ErrorMessage: &msg, Filter: &filter}, false)
	h.loop.pump()
	h.s.cur.views.Entry.SetText("y")
	defer func() {
		r := recover()
		if r == nil || !strings.Contains(fmt.Sprint(r), "launcher.cmdModeNext") {
			t.Errorf("sending to a dialog's engine: recovered %v, want a panic naming the command", r)
		}
	}()
	h.s.send(cmdModeNext{})
}

func TestErrorDialogClosesOnAnyBinding(t *testing.T) {
	h := newHarness(t)
	msg := "<b>no network</b>"
	_, reply := h.open(launcheripc.SessionOptions{ErrorMessage: &msg}, false)
	h.loop.pump()
	v := h.s.cur.views
	if v.Input.Visible() || v.Frame.Visible() || !v.Message.Visible() || v.Message.Text() != "no network" {
		t.Errorf("dialog: input %v list %v message %q", v.Input.Visible(), v.Frame.Visible(), v.Message.Text())
	}
	// The line renders the markup (its weight kept), not its text.
	if !strings.Contains(v.Message.Markup(), "<b>") {
		t.Errorf("message markup = %q, want the bold kept", v.Message.Markup())
	}
	if h.s.cur.act != nil {
		t.Error("a dialog started an engine")
	}
	h.key("Escape")
	if f := h.frame(reply); f.Type != launcheripc.FrameResult || f.Code != 0 {
		t.Errorf("dialog close = %+v", f)
	}
}

func TestNoUsableModesIsAMenuError(t *testing.T) {
	h := newHarness(t)
	hook := "notify"
	_, reply := h.open(launcheripc.SessionOptions{Modes: []string{"no-such-mode"}, OnMenuError: &hook}, false)
	h.loop.pump()
	if f := h.frame(reply); f.Type != launcheripc.FrameCancelled || f.Code != 1 {
		t.Errorf("no modes = %+v", f)
	}
	if len(h.windows) != 0 || h.s.cur != nil || len(h.hooks) != 1 {
		t.Errorf("windows %d hooks %v", len(h.windows), h.hooks)
	}
}

func TestRowClickAcceptsTheClickedRow(t *testing.T) {
	h := newHarness(t)
	_, reply := h.open(dmenu(), false, "alpha", "beta", "gamma")
	h.until("the rows", func() bool { return h.s.model.len() == 3 })
	// A middle click is bound to nothing.
	r, p := h.pointAt(2)
	r.Press(evdev.BTNMiddle, p, 0, widget.NoInputTime)
	if h.s.sel != 0 {
		t.Error("an unbound button moved the selection")
	}
	r, p = h.pointAt(1)
	r.Press(evdev.BTNLeft, p, 0, widget.NoInputTime)
	if f := h.frame(reply); len(f.Selected) != 1 || f.Selected[0].Text != "beta" {
		t.Errorf("click result = %+v", f)
	}
}

func TestWheelMovesTheSelection(t *testing.T) {
	h := newHarness(t)
	h.open(dmenu(), false, "a", "b", "c")
	h.until("the rows", func() bool { return h.s.model.len() == 3 })
	r, _ := h.pointAt(0)
	r.Axis(0, 1, 0)
	if h.s.sel != 1 {
		t.Errorf("wheel down: sel %d", h.s.sel)
	}
	r.Axis(0, -1, 0)
	if h.s.sel != 0 {
		t.Errorf("wheel up: sel %d", h.s.sel)
	}
	r.Axis(0, 1, widget.ModAlt)
	if h.s.sel != 0 {
		t.Errorf("Alt+wheel moved the selection to %d; it is not a bound scroll", h.s.sel)
	}
}

// A press reaches the bindings with its click count and modifiers: a
// double-press binding waits for the second press, and a modified one
// fires only with its modifier held.
func TestRowPressesCarryClicksAndModifiers(t *testing.T) {
	h := newHarness(t)
	_, reply := h.open(dmenu(), false, "alpha", "beta", "gamma")
	h.until("the rows", func() bool { return h.s.model.len() == 3 })
	h.s.cur.mouse = compileMouse([]config.LauncherBinding{
		{Action: "me-select-entry", Keys: "Control+MouseMiddle"},
		{Action: "me-accept-entry", Keys: "MouseDPrimary"},
	})
	r, p := h.pointAt(2)
	r.Press(evdev.BTNMiddle, p, 0, widget.NoInputTime)
	if h.s.sel != 0 {
		t.Errorf("a bare middle press selected row %d", h.s.sel)
	}
	r.Press(evdev.BTNMiddle, p, widget.ModCtrl, widget.NoInputTime)
	if h.s.sel != 2 {
		t.Errorf("Control+middle selected row %d, want 2", h.s.sel)
	}
	r, p = h.pointAt(1)
	first := widget.InputTime(time.Second)
	r.Press(evdev.BTNLeft, p, 0, first)
	r.Release(evdev.BTNLeft, p, first)
	h.loop.pump()
	select {
	case f := <-reply:
		t.Fatalf("a single press accepted the double-press binding: %+v", f)
	default:
	}
	r.Press(evdev.BTNLeft, p, 0, first+widget.InputTime(100*time.Millisecond))
	if f := h.frame(reply); len(f.Selected) != 1 || f.Selected[0].Text != "beta" {
		t.Errorf("double press = %+v", f)
	}
}

func TestMultiSelectTogglesAndAcceptsThePicked(t *testing.T) {
	h := newHarness(t)
	opts := dmenu()
	opts.MultiSelect = true
	_, reply := h.open(opts, false, "a", "b", "c")
	h.until("the rows", func() bool { return h.s.model.len() == 3 && h.s.multi.enabled })
	h.key("Shift+Return") // picks a, moves to b
	h.key("Down")         // c
	h.key("Shift+Return") // picks c
	if len(h.s.multi.picked) != 2 {
		t.Fatalf("picked = %v", h.s.multi.picked)
	}
	h.key("Return")
	f := h.frame(reply)
	if len(f.Selected) != 2 || f.Selected[0].Text != "a" || f.Selected[1].Text != "c" {
		t.Errorf("multi result = %+v", f)
	}
}

func TestDecisionHooks(t *testing.T) {
	h := newHarness(t)
	accepted, canceled := "acc", "can"
	opts := dmenu()
	opts.OnEntryAccepted, opts.OnMenuCanceled = &accepted, &canceled
	_, reply := h.open(opts, false, "alpha")
	h.until("the rows", func() bool { return h.s.model.len() == 1 })
	h.key("Return")
	if len(h.hooks) != 1 || h.hooks[0] != "acc:alpha" {
		t.Errorf("hooks = %v", h.hooks)
	}
	h.frame(reply)
	h.hooks = nil
	h.open(opts, false, "beta")
	h.until("the second session", func() bool { return h.s.cur != nil && h.s.model.len() == 1 })
	h.key("Escape")
	if len(h.hooks) != 1 || h.hooks[0] != "can:beta" {
		t.Errorf("cancel hooks = %v", h.hooks)
	}
}

func TestMoveSelectionCyclesOnlyUnderCycle(t *testing.T) {
	h := newHarness(t)
	h.open(dmenu(), false, "a", "b", "c")
	h.until("the rows", func() bool { return h.s.model.len() == 3 })
	h.s.cur.ui.cycle = false
	h.s.moveSelection(-1)
	if h.s.sel != 0 {
		t.Errorf("clamped up = %d", h.s.sel)
	}
	h.s.cur.ui.cycle = true
	h.s.moveSelection(-1)
	if h.s.sel != 2 {
		t.Errorf("cycled up = %d", h.s.sel)
	}
	h.s.moveSelection(5)
	if h.s.sel != 2 {
		t.Errorf("a page step clamps even under cycle: %d", h.s.sel)
	}
}

func TestResolveWidth(t *testing.T) {
	h := newHarness(t)
	ui := uiSettings{look: launcherview.Look{Width: 600}}
	if h.s.resolveWidth(ui) != ui.look.Width {
		t.Error("no -width keeps the configured width")
	}
	ui.widthOverride = &launcheripc.Width{Unit: launcheripc.WidthPercent, Value: 50}
	if got := h.s.resolveWidth(ui); got != 1000 {
		t.Errorf("50%% of 2000 = %d", got)
	}
	ui.widthOverride = &launcheripc.Width{Unit: launcheripc.WidthPixels, Value: 0}
	if h.s.resolveWidth(ui) != 1 {
		t.Error("a zero width floors at 1")
	}
	ui.widthOverride = &launcheripc.Width{Unit: launcheripc.WidthChars, Value: 10}
	if got := h.s.resolveWidth(ui); got < 10 || got%10 != 0 {
		t.Errorf("10 chars = %d", got)
	}
}

func TestMatchModel(t *testing.T) {
	var m matchModel
	items := []engine.Item{engine.NewItem("Firefox"), {Display: "<b>Term</b>", MatchText: "Term", Flags: engine.FlagMarkup}}
	items[0].MatchText = "Firefox"
	m.update(items, []uint32{1, 0})
	if m.textAt(0) != "Term" || m.textAt(1) != "Firefox" || m.textAt(5) != "" {
		t.Errorf("texts %q %q", m.textAt(0), m.textAt(1))
	}
	if pos, ok := m.findPosition("FIRE"); !ok || pos != 1 {
		t.Errorf("find = %d %v", pos, ok)
	}
	if got := m.texts(); len(got) != 2 || got[0] != "<b>Term</b>" {
		t.Errorf("dump texts keep the display: %v", got)
	}
}

// TestAcceptBindingAcceptsTheRowItLandedOn pins clicks: an accept
// bound alone (no select binding beside it) still accepts the clicked
// row, not the one selected when the press came.
func TestAcceptBindingAcceptsTheRowItLandedOn(t *testing.T) {
	h := newHarness(t)
	_, reply := h.open(dmenu(), false, "alpha", "beta", "gamma")
	h.until("the rows", func() bool { return h.s.model.len() == 3 })
	h.s.cur.mouse = compileMouse([]config.LauncherBinding{{Action: "me-accept-entry", Keys: "MousePrimary"}})
	r, p := h.pointAt(2)
	r.Press(evdev.BTNLeft, p, 0, widget.NoInputTime)
	if f := h.frame(reply); len(f.Selected) != 1 || f.Selected[0].Text != "gamma" {
		t.Errorf("accept-only click = %+v", f)
	}
}

// TestALateEventFromAnEndedSessionIsDropped pins the sink guard: an
// engine event that arrives after its session ended never reaches the
// next session's list.
func TestALateEventFromAnEndedSessionIsDropped(t *testing.T) {
	h := newHarness(t)
	_, first := h.open(dmenu(), false, "a")
	h.until("the first session", func() bool { return h.s.model.len() == 1 })
	stale := &sessionSink{s: h.s, a: h.s.cur}
	h.key("Escape")
	h.frame(first)
	h.open(dmenu(), false, "b", "c")
	h.until("the second session", func() bool { return h.s.model.len() == 2 })
	stale.onMatches(engineMatches{items: []engine.Item{engine.NewItem("x")}, matched: []uint32{0}})
	stale.onAction(engine.ActionClose{})
	if h.s.model.len() != 2 || h.s.cur == nil {
		t.Errorf("a stale event reached the new session: %d rows, live %v", h.s.model.len(), h.s.cur != nil)
	}
}

// TestSurfacePlaysItsExit pins the enter and exit transitions: a session
// opens its surface entering with the launcher transition; when it
// ends the surface stays mapped through its exit and closes when that
// lands, while a replacing session already has its own.
func TestSurfacePlaysItsExit(t *testing.T) {
	h := newHarness(t)
	h.cfg.Animations.Enabled = true
	zoom := config.AnimationZoom
	h.cfg.Animations.Launcher.Exit = &zoom
	_, _ = h.open(dmenu(), false, "a")
	h.until("the first session", func() bool { return h.s.cur != nil && h.s.cur.win != nil })
	first := h.s.cur
	_, _ = h.open(dmenu(), true, "b")
	h.loop.pump()
	if h.windows[0].closed {
		t.Fatal("the replaced surface closed before its exit played")
	}
	if len(h.windows) != 2 {
		t.Fatalf("windows = %d, want the replacement mapped meanwhile", len(h.windows))
	}
	done := first.views.motion.done
	if done == nil {
		t.Fatal("the replaced session is not playing its exit")
	}
	first.views.motion.done = nil
	done()
	if !h.windows[0].closed || h.windows[1].closed {
		t.Errorf("after the exit: first closed %v, second closed %v", h.windows[0].closed, h.windows[1].closed)
	}
}

func TestSuperKeyBindingsParse(t *testing.T) {
	table := compileKeys([]config.LauncherBinding{{Action: "accept-entry", Keys: "Super+Return, Control+j"}})
	if len(table) != 2 {
		t.Fatalf("%d bindings, want the Super one too", len(table))
	}
	press, err := app.ParseAccel("Super+Return")
	if err != nil {
		t.Fatal(err)
	}
	if b, ok := lookupKey(table, press); !ok || b.action != table[0].action {
		t.Error("Super+Return finds no binding")
	}
	plain, _ := app.ParseAccel("Return")
	if _, ok := lookupKey(table, plain); ok {
		t.Error("plain Return matched the Super binding")
	}
}

func TestShiftTabStepsBackwardsAndTabForwards(t *testing.T) {
	h := newHarness(t)
	h.open(dmenu(), false, "a", "b", "c")
	h.until("the rows", func() bool { return h.s.model.len() == 3 })
	for _, step := range []struct {
		key  string
		want int
	}{{"Tab", 1}, {"Tab", 2}, {"Shift+Tab", 1}, {"ISO_Left_Tab", 0}, {"Tab", 1}} {
		if !h.key(step.key) {
			t.Fatalf("%s is unbound", step.key)
		}
		if h.s.sel != step.want {
			t.Fatalf("after %s selected %d, want %d", step.key, h.s.sel, step.want)
		}
	}
}

func TestControlShiftTabSwitchesModeBackwardsAndControlTabForwards(t *testing.T) {
	h := newHarness(t)
	h.open(launcheripc.SessionOptions{Modes: []string{"one:true", "two:true", "three:true"}}, false)
	h.until("the first mode", func() bool { return h.s.cur != nil && h.s.cur.modeName == "one" })
	for _, step := range []struct{ key, want string }{
		{"Control+Shift+Tab", "three"},
		{"Control+Shift+Tab", "two"},
		{"Control+Tab", "three"},
		{"Control+Tab", "one"},
	} {
		if !h.key(step.key) {
			t.Fatalf("%s is unbound", step.key)
		}
		h.until(step.key+" to reach mode "+step.want, func() bool { return h.s.cur.modeName == step.want })
	}
}

func TestDefaultKeybindingsBindEveryChordOnce(t *testing.T) {
	seen := map[app.Accel]string{}
	for _, b := range config.LauncherDefaultKeybindings {
		for spec := range strings.SplitSeq(b.Keys, ",") {
			accel, err := app.ParseAccel(spec)
			if err != nil {
				t.Fatalf("%s default %q: %v", b.Action, spec, err)
			}
			if other, dup := seen[accel]; dup {
				t.Errorf("%s default %q is %s, already bound to %s", b.Action, spec, accel, other)
			}
			seen[accel] = b.Action
		}
	}
	table := compileKeys(config.LauncherDefaultKeybindings)
	for spec, want := range map[string]keyAction{
		"Tab": keyRowDown, "Shift+Tab": keyRowUp,
		"Control+Tab": keyModeNext, "Control+Shift+Tab": keyModePrevious,
	} {
		press, err := app.ParseAccel(spec)
		if err != nil {
			t.Fatal(err)
		}
		if b, ok := lookupKey(table, press); !ok || b.action != want {
			t.Errorf("%s finds %v (bound %v), want %v", spec, b.action, ok, want)
		}
	}
}

// Markup that does not parse shows literally, not as an empty line.
// The message line and markup rows shape their styled runs with the
// font's variants; a plain row asks for none.
func TestMarkupShapesWithTheVariants(t *testing.T) {
	h := newHarness(t)
	mesg := "a <b>bold</b> note"
	opts := dmenu()
	opts.Mesg = &mesg
	h.open(opts, false, "<i>slanted</i>")
	h.until("the rows", func() bool { return h.s.cur != nil && h.s.model.len() == 1 })
	h.loop.pump()
	layout(h.s.cur.views.root, 600, 400)
	if !slices.Contains(h.styled, "b") || slices.Contains(h.styled, "i") {
		t.Errorf("styled faces %v, want the message's bold and no italic for a plain row", h.styled)
	}
	h = newHarness(t)
	opts = dmenu()
	opts.MarkupRows = true
	h.open(opts, false, "<i>slanted</i>")
	h.until("the rows", func() bool { return h.s.cur != nil && h.s.model.len() == 1 })
	h.loop.pump()
	layout(h.s.cur.views.root, 600, 400)
	if !slices.Contains(h.styled, "i") {
		t.Errorf("styled faces %v, want the markup row's italic", h.styled)
	}
}

// layout measures and arranges root at w x h, building the visible rows.
func layout(root widget.Widget, w, h int) {
	widget.SizeWithin(root, widget.Size{W: w, H: h})
	root.Arrange(render.Rect{W: w, H: h})
}

// Every label takes its ink from the stylesheet, so a selected row
// reads --fg-on-accent and urgent and active rows their colors
// (launcher.css): nothing in the open surface pins one.
func TestLabelsTakeTheStylesheetInk(t *testing.T) {
	h := newHarness(t)
	h.open(dmenu(), false, "alpha", "beta")
	h.until("the rows", func() bool { return h.s.cur != nil && h.s.model.len() == 2 })
	h.loop.pump()
	root := h.windows[0].cfg.Root
	labels := treetest.All[*widget.Label](root)
	if len(labels) == 0 {
		t.Fatal("no labels in the surface")
	}
	for _, l := range labels {
		if l.Color() != 0 {
			t.Errorf("label %q pins ink %#08x", l.Text(), uint32(l.Color()))
		}
	}
	if c := h.s.cur.views.Entry.Color(); c != 0 {
		t.Errorf("the entry pins ink %#08x", uint32(c))
	}
	win := h.s.cur.views.root
	if root != widget.Widget(win) || win.Element() != "window" || !widget.HasClass(win, "launcher-window") {
		t.Fatalf("root %T, want window.launcher-window", root)
	}
	if box := h.s.cur.views.box; win.Children()[0] != widget.Widget(box) || !widget.HasClass(box, "launcher-panel") {
		t.Errorf("window child %T, want .launcher-panel", win.Children()[0])
	}
	if !h.s.cur.views.Tabs.Homogeneous() {
		t.Error("the mode tabs are not homogeneous")
	}
	lists := treetest.WithClass(root, "launcher-listview")
	if len(lists) != 1 || lists[0].(*launcherview.List).Element() != "listview" {
		t.Errorf("%d .launcher-listview nodes, want the one listview", len(lists))
	}
}

// The message line sits inside its CSS padding, aligned with the prompt
// and the rows instead of flush with the surface (a RichLabel once
// ignored its padding).
func TestMessageLineKeepsItsPadding(t *testing.T) {
	h := newHarness(t)
	mesg := "A <b>script</b> mode"
	opts := dmenu()
	opts.Mesg = &mesg
	h.open(opts, false, "alpha")
	h.until("the rows", func() bool { return h.s.cur != nil && h.s.model.len() == 1 })
	h.loop.pump()
	v := h.s.cur.views
	cfg := config.Defaults()
	v.root.AttachStylesheet(widget.NewStylesheet(styling.BundleCSS(cfg, cfg.Styling.ActivePalette(), colors.Default()), 200))
	layout(v.root, 600, 400)
	bare := widget.NewRichLabel(widget.TextFace{Font: h.s.d.Font, Px: launcherview.FontPx()}, v.Message.Markup(), 0)
	natural := widget.SizeWithinAsChild(bare, widget.Size{W: 600, H: 400})
	got := widget.SizeWithinAsChild(v.Message, widget.Size{W: 600, H: 400})
	if got.W <= natural.W || got.H <= natural.H {
		t.Errorf("the message measures %v around %v of text, want its padding added", got, natural)
	}
}

// maskedMode asks for a secret until it is given one, then lists a row.
type maskedMode struct{ secrets []string }

func (*maskedMode) Name() string       { return config.LauncherModeVault }
func (*maskedMode) AllowsCustom() bool { return true }

func (m *maskedMode) Load(context.Context) engine.ModeState {
	if len(m.secrets) > 0 {
		return engine.ModeState{Items: []engine.Item{engine.NewItem("item")}, Prompt: config.LauncherModeVault}
	}
	return engine.ModeState{Prompt: "secret", Password: true}
}

func (m *maskedMode) Activate(ctx context.Context, _ engine.Target, _ engine.ActivateKind, input string) engine.Action {
	m.secrets = append(m.secrets, input)
	return engine.ActionReload{State: m.Load(ctx)}
}

// A mode asking for a secret dots the input and tells no hook what was
// typed; once it lists rows again the input shows and is cleared.
func TestMaskedModeKeepsTheSecretFromHooks(t *testing.T) {
	h := newHarness(t)
	mode := &maskedMode{}
	h.s.d.Vault = func() engine.Mode { return mode }
	accepted := "acc"
	opts := launcheripc.SessionOptions{Modes: []string{config.LauncherModeVault}, OnEntryAccepted: &accepted}
	h.open(opts, false)
	h.until("the masked prompt", func() bool { return h.s.cur != nil && h.s.cur.views.Entry.Echo() == widget.EchoPassword })
	h.s.cur.views.Entry.SetText("hunter2")
	h.loop.pump()
	h.key("Return")
	h.until("the rows", func() bool { return h.s.model.len() == 1 })
	if !slices.Equal(mode.secrets, []string{"hunter2"}) {
		t.Fatalf("the mode got %q", mode.secrets)
	}
	for i, hook := range h.hooks {
		if strings.Contains(hook, "hunter2") || strings.Contains(h.hookInputs[i], "hunter2") {
			t.Errorf("hook %q (input %q) was told the secret", hook, h.hookInputs[i])
		}
	}
	if len(h.hooks) == 0 {
		t.Error("the accept fired no hook")
	}
	if e := h.s.cur.views.Entry; e.Echo() != widget.EchoNormal || e.Text() != "" {
		t.Errorf("after the secret: echo %v, text %q", e.Echo(), e.Text())
	}
}

// A rofi session is the search panel: the same surface, the same place,
// width and measures, and the blur behind the panel alone.
func TestASessionIsTheSamePanelAsTheSearchPanel(t *testing.T) {
	useBundledIcons(t)
	out := render.Rect{W: 1600, H: 1000}
	ph := newPanelHarness(t)
	ph.s.d.Sheet = apptheme.New(ph.cfg).Sheet
	ph.cfg.Launcher.Width = config.Defaults().Launcher.Width
	p, _ := ph.openPanel()
	ph.typed(p, "alpha")
	ph.waitTitles(p, "Alpha Docs", "Alpha Issues", webRow("alpha"))
	data := make([]byte, render.Stride(renderW)*renderH)
	paintPanel(p, data)
	panelCfg := ph.harness.windows[0].cfg
	wantBox := p.v.box.Bounds()
	wantInput, wantFooter := p.v.Input.Bounds(), p.v.Footer.Bounds()
	var wantRow render.Rect
	for _, r := range p.v.list.pool {
		if r.title.Visible() {
			wantRow = r.Bounds()
			break
		}
	}
	p.finish(search.Cancel{})
	ph.loop.pump()

	h := newHarness(t)
	h.s.d.Sheet = apptheme.New(h.cfg).Sheet
	h.cfg.Launcher.Width = config.Defaults().Launcher.Width
	h.open(dmenu(), false, "alpha", "beta", "gamma")
	h.until("the rows", func() bool { return h.s.cur != nil && h.s.cur.win != nil && h.s.model.len() == 3 })
	v := h.s.cur.views
	cfg := h.windows[0].cfg
	if cfg.Anchor != panelCfg.Anchor || cfg.Width != panelCfg.Width || cfg.Height != panelCfg.Height || cfg.Margin != panelCfg.Margin ||
		cfg.Layer != panelCfg.Layer || cfg.OwnMotion != panelCfg.OwnMotion || !cfg.BackgroundBlur {
		t.Errorf("session surface %+v, want the panel's %+v", cfg, panelCfg)
	}
	v.motion.snapSize(v.target(out))
	v.root.Arrange(out)
	v.root.Arrange(out)
	v.root.Paint(render.NewScaled(data, render.Stride(renderW), renderW, renderH, render.DeviceScale{Num: 1, Denom: 1}))
	got := v.box.Bounds()
	if got.X != wantBox.X || got.Y != wantBox.Y || got.W != wantBox.W {
		t.Errorf("panel at %v, want the search panel's place and width %v", got, wantBox)
	}
	if b := v.Input.Bounds(); b.H != wantInput.H || b.Y != wantInput.Y {
		t.Errorf("field %v, want %v", b, wantInput)
	}
	if b := v.Footer.Bounds(); b.H != wantFooter.H || !widget.IsVisible(v.Footer) {
		t.Errorf("footer %v visible %v, want %v", b, widget.IsVisible(v.Footer), wantFooter)
	}
	if b := listRow(t, v, 0).Bounds(); b.H != wantRow.H {
		t.Errorf("row %dpx tall, want the search panel's %d", b.H, wantRow.H)
	}
	for _, r := range widget.BackdropRegion(v.root) {
		if r.X < got.X || r.Y < got.Y || r.X+r.W > got.X+got.W || r.Y+r.H > got.Y+got.H {
			t.Errorf("blur region %v reaches past the panel %v", r, got)
		}
	}
}

// A press outside the panel leaves, as it does the search panel; one on it
// does not.
func TestAPressOutsideASessionCancelsIt(t *testing.T) {
	h := newHarness(t)
	_, reply := h.open(dmenu(), false, "a")
	h.until("the surface", func() bool { return h.s.cur != nil && h.s.cur.win != nil })
	v := h.s.cur.views
	press := h.windows[0].cfg.OnPress
	press(1, v.box)
	if h.s.cur == nil {
		t.Fatal("a press on the panel ended the session")
	}
	press(1, v.root)
	if f := h.frame(reply); f.Type != launcheripc.FrameCancelled {
		t.Errorf("frame %+v, want a cancel", f)
	}
}

// Rows carry their hints only while there are rows to act on.
func TestASessionsFooterFollowsItsRows(t *testing.T) {
	h := newHarness(t)
	h.open(dmenu(), false, "alpha")
	h.until("the row", func() bool { return h.s.cur != nil && h.s.model.len() == 1 })
	v := h.s.cur.views
	if !v.Footer.Visible() || !strings.Contains(v.Hints.Markup(), "Esc") {
		t.Errorf("with a row: footer %v, hints %q", v.Footer.Visible(), v.Hints.Markup())
	}
	v.Entry.SetText("nothing matches this")
	h.until("no rows", func() bool { return h.s.model.len() == 0 })
	if v.Footer.Visible() {
		t.Error("the footer stayed with no rows to act on")
	}
}

func TestWhatRunsOnceClosedWaitsForThePanelToLeave(t *testing.T) {
	ph := newPanelHarness(t)
	p, _ := ph.openPanel()
	ran := false
	before := len(ph.timers)
	p.finish(search.CloseThen{Run: func() { ran = true }})
	if !ph.harness.windows[0].closed {
		t.Fatal("the surface did not close")
	}
	if ran {
		t.Fatal("it ran before the compositor could take the surface away")
	}
	if len(ph.timers) != before+1 || ph.timers[before].d != typeSettle {
		t.Fatalf("timers %d, was %d", len(ph.timers), before)
	}
	ph.timers[before].fn()
	if !ran {
		t.Error("the settle did not run it")
	}
}

func TestClosingWithoutAnEffectRunsNothingLater(t *testing.T) {
	ph := newPanelHarness(t)
	p, _ := ph.openPanel()
	before := len(ph.timers)
	p.finish(search.Close{})
	if len(ph.timers) != before {
		t.Error("a plain close left something to run")
	}
}

func TestASessionOpensWhileItsHistoryHolds(t *testing.T) {
	h := newHarness(t)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	asked := make(chan struct{}, 1)
	h.cfg.Launcher.History.Enable = true
	h.s.d.OpenHistory = func() (*engine.History, error) {
		asked <- struct{}{}
		<-release
		return nil, errors.New("held")
	}
	mode := "run"
	opts := launcheripc.SessionOptions{Mode: &mode, Modes: []string{"run"}}
	h.open(opts, false)
	h.until("the surface, with the history held", func() bool { return len(h.windows) == 1 })
	h.until("the actor asking for the history, off the loop", func() bool { return len(asked) == 1 })
}

func (w *fakeWindow) Scale() render.DeviceScale { return render.FractionalScale(120) }

func (w *fakeWindow) OnScaleChanged(func(render.DeviceScale)) (cancel func()) { return func() {} }
