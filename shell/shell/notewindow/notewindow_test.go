package notewindow

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/shell/service/notes"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// fakeWindow is a mapped note window: Close runs its OnClosed, as a
// toplevel's does; activation fails with activateErr.
type fakeWindow struct {
	cfg         app.WindowConfig
	titles      []string
	focused     widget.Widget
	tokens      []string
	activateErr error
	closed      bool
}

func (f *fakeWindow) Close() {
	if f.closed {
		return
	}
	f.closed = true
	f.cfg.OnClosed()
}

func (f *fakeWindow) SetTitle(title string) { f.titles = append(f.titles, title) }

func (f *fakeWindow) SetFocus(target widget.Widget) error {
	f.focused = target
	return nil
}

func (f *fakeWindow) RequestActivationToken(done func(string, error)) {
	if f.activateErr != nil {
		done("", f.activateErr)
		return
	}
	done("token", nil)
}

func (f *fakeWindow) Activate(token string) { f.tokens = append(f.tokens, token) }

// fakeTimers holds the timers armed until fire runs them.
type fakeTimers struct {
	armed []*fakeTimer
}

type fakeTimer struct {
	d       time.Duration
	fn      func()
	stopped bool
}

func (f *fakeTimers) After(d time.Duration, fn func()) func() {
	t := &fakeTimer{d: d, fn: fn}
	f.armed = append(f.armed, t)
	return func() { t.stopped = true }
}

// fire runs the timers armed and not stopped, reporting how many ran.
func (f *fakeTimers) fire() int {
	armed := f.armed
	f.armed = nil
	ran := 0
	for _, t := range armed {
		if !t.stopped {
			t.fn()
			ran++
		}
	}
	return ran
}

type harness struct {
	store   *notes.Store
	timers  *fakeTimers
	windows *Windows
	opened  []*fakeWindow
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	font, err := render.NewFixtureTypeface()
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{store: notes.New(filepath.Join(t.TempDir(), "notes"), time.Now), timers: &fakeTimers{}}
	h.windows = New(Deps{
		Open: func(cfg app.WindowConfig) (Window, error) {
			w := &fakeWindow{cfg: cfg}
			h.opened = append(h.opened, w)
			return w, nil
		},
		Store: h.store,
		After: h.timers.After,
		Font:  font,
	})
	return h
}

func (h *harness) note(t *testing.T, text string) notes.Note {
	t.Helper()
	n, err := h.store.Create(text)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func (h *harness) show(path string) error {
	var got error
	called := false
	h.windows.Show(path, func(err error) { got, called = err, true })
	if !called {
		return errors.New("shown never ran")
	}
	return got
}

func (h *harness) shown(t *testing.T, path string) (*fakeWindow, *noteWindow) {
	t.Helper()
	if err := h.show(path); err != nil {
		t.Fatal(err)
	}
	return h.opened[len(h.opened)-1], h.windows.open[path]
}

func (h *harness) onDisk(t *testing.T, path string) string {
	t.Helper()
	n, err := h.store.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	return n.Text
}

func mustParse(t *testing.T, s string) app.Accel {
	t.Helper()
	a, err := app.ParseAccel(s)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestANoteOpensInAFloatingWindowHoldingItsText(t *testing.T) {
	h := newHarness(t)
	saved := h.note(t, "# Groceries\n- milk")
	win, n := h.shown(t, saved.Path)
	if win.cfg.AppID != wmipc.NoteAppID || win.cfg.Title != "Groceries" {
		t.Errorf("the window is %q titled %q, want lys-wm's note app id and the note's title", win.cfg.AppID, win.cfg.Title)
	}
	if n.area.Text() != saved.Text || win.focused != n.area {
		t.Errorf("the window holds %q, focused %v; want the note's text, focused", n.area.Text(), win.focused)
	}
	if !h.windows.Showing(saved.Path) {
		t.Error("the note's window is not known as open")
	}
	if ran := h.timers.fire(); ran != 0 {
		t.Errorf("opening the note armed %d saves", ran)
	}
}

func TestShowingAnOpenNoteBringsItsWindowToTheFront(t *testing.T) {
	h := newHarness(t)
	saved := h.note(t, "once")
	win, _ := h.shown(t, saved.Path)
	if err := h.show(saved.Path); err != nil {
		t.Fatal(err)
	}
	if len(h.opened) != 1 || !slices.Equal(win.tokens, []string{"token"}) {
		t.Errorf("showing it again opened %d windows and activated with %q, want the one window activated", len(h.opened), win.tokens)
	}
	win.activateErr = app.ErrActivationUnavailable
	if err := h.show(saved.Path); !errors.Is(err, app.ErrActivationUnavailable) {
		t.Errorf("a window that cannot come to the front showed with %v", err)
	}
	other := h.note(t, "twice")
	h.shown(t, other.Path)
	if len(h.opened) != 2 {
		t.Errorf("another note opened %d windows in all, want a window of its own", len(h.opened))
	}
}

func TestANoteGoneOpensNoWindow(t *testing.T) {
	h := newHarness(t)
	saved := h.note(t, "gone")
	if err := os.Remove(saved.Path); err != nil {
		t.Fatal(err)
	}
	if err := h.show(saved.Path); !errors.Is(err, notes.ErrGone) {
		t.Errorf("showing a note gone: %v, want ErrGone", err)
	}
	if len(h.opened) != 0 || h.windows.Showing(saved.Path) {
		t.Error("a note gone opened a window")
	}
}

func TestEditsSaveOnceTheySettleAndAsTheWindowCloses(t *testing.T) {
	h := newHarness(t)
	saved := h.note(t, "draft")
	win, n := h.shown(t, saved.Path)
	n.area.SetCaret(len("draft\n"))
	n.area.Insert("more")
	n.area.Insert(" text")
	if got := h.onDisk(t, saved.Path); got != saved.Text {
		t.Fatalf("saved %q before the edits settled", got)
	}
	if ran := h.timers.fire(); ran != 1 {
		t.Fatalf("%d saves ran, want one for both edits", ran)
	}
	if got := h.onDisk(t, saved.Path); got != "draft\nmore text" {
		t.Errorf("saved %q", got)
	}
	n.area.SetText("# Renamed")
	if got := h.onDisk(t, saved.Path); got != "draft\nmore text" {
		t.Fatalf("saved %q before the edit settled", got)
	}
	if !n.key(mustParse(t, "Escape")) || !win.closed {
		t.Fatal("Escape did not close the window")
	}
	if got := h.onDisk(t, saved.Path); got != "# Renamed" {
		t.Errorf("closing saved %q, want the last edit", got)
	}
	if !slices.Equal(win.titles, []string{"draft", "Renamed"}) {
		t.Errorf("the window was retitled %q", win.titles)
	}
	if h.windows.Showing(saved.Path) {
		t.Error("a closed window is still known as open")
	}
	if ran := h.timers.fire(); ran != 0 {
		t.Errorf("%d saves ran after the window closed", ran)
	}
}

func TestASaveThatFailsSaysSoAndMakesNoNoteAgain(t *testing.T) {
	h := newHarness(t)
	saved := h.note(t, "short-lived")
	_, n := h.shown(t, saved.Path)
	if err := h.store.Delete(saved.Path); err != nil {
		t.Fatal(err)
	}
	n.area.SetText("typed on")
	h.timers.fire()
	if !n.status.Visible() || n.status.Text() != shelllocale.T("note-window-gone") {
		t.Errorf("the status says %q, shown %t; want that the note is gone", n.status.Text(), n.status.Visible())
	}
	if _, err := os.Stat(saved.Path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the failed save made the note again: %v", err)
	}
}

func TestTheShortcutsEditTheTextAndOtherKeysPassThrough(t *testing.T) {
	h := newHarness(t)
	saved := h.note(t, "buy milk")
	_, n := h.shown(t, saved.Path)
	n.area.Select(4, 8)
	if !n.key(mustParse(t, "ctrl+b")) || n.area.Text() != "buy **milk**\n" {
		t.Fatalf("Ctrl+B gave %q", n.area.Text())
	}
	if text, _ := n.area.SelectedText(); text != "milk" {
		t.Errorf("after Ctrl+B %q is selected, want the word", text)
	}
	if !n.area.Undo() || n.area.Text() != "buy milk\n" {
		t.Errorf("one undo left %q, want the bold taken back whole", n.area.Text())
	}
	n.area.SetCaret(8)
	if n.key(mustParse(t, "Return")) || n.key(mustParse(t, "ctrl+q")) {
		t.Error("Enter outside a list or a key of no shortcut was taken")
	}
	n.area.SetText("- milk")
	n.area.SetCaret(6)
	if !n.key(mustParse(t, "Return")) || n.area.Text() != "- milk\n- " {
		t.Errorf("Enter in a list gave %q", n.area.Text())
	}
}
