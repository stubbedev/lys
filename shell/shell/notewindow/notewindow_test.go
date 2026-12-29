package notewindow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/notes/notestest"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/richtext"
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

// harness is a service of notes and the windows on it. Its goroutines run
// at once, or, while held, once run runs them.
type harness struct {
	*notestest.Notes
	timers  *fakeTimers
	windows *Windows
	opened  []*fakeWindow
	held    bool
	waiting []func()
	// ended is that the loop is no more, which runs nothing it is given.
	ended bool
	// refused fails every write.
	refused error
}

func (h *harness) Write(ctx context.Context, id notesapi.ID, from, to []byte) (notesapi.Written, error) {
	if h.refused != nil {
		return notesapi.Written{}, h.refused
	}
	return h.Notes.Write(ctx, id, from, to)
}

func (h *harness) run(fn func()) {
	if h.held {
		h.waiting = append(h.waiting, fn)
		return
	}
	fn()
}

func (h *harness) letGo() {
	h.held = false
	for _, fn := range h.waiting {
		fn()
	}
	h.waiting = nil
}

// later has the windows follow the notes as lys-notes' signals do.
type later struct{ h *harness }

func (s later) Notes(e notesapi.NotesEvent) {
	if s.h.windows != nil {
		s.h.windows.Changed(e)
	}
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	font, err := render.NewFixtureTypeface()
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{timers: &fakeTimers{}}
	h.Notes = notestest.New(t, time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC), later{h})
	h.windows = New(Deps{
		Open: func(cfg app.WindowConfig) (Window, error) {
			w := &fakeWindow{cfg: cfg}
			h.opened = append(h.opened, w)
			return w, nil
		},
		Notes: h,
		Go:    h.run,
		Invoke: func(fn func()) {
			if !h.ended {
				fn()
			}
		},
		After: h.timers.After,
		Font:  font,
	})
	return h
}

func (h *harness) show(id notesapi.ID) error {
	got := errors.New("shown never ran")
	h.windows.Show(id, func(err error) { got = err })
	return got
}

const note notesapi.ID = "note.md"

// shown is the window of a note of text.
func (h *harness) shown(t *testing.T, text string) (*fakeWindow, *noteWindow) {
	t.Helper()
	h.Put(note, text)
	if err := h.show(note); err != nil {
		t.Fatal(err)
	}
	return h.opened[len(h.opened)-1], h.windows.open[note]
}

func (h *harness) holds(t *testing.T, id notesapi.ID, want string) {
	t.Helper()
	if got, _ := h.Text(id); got != want {
		t.Errorf("%s holds %q, want %q", id, got, want)
	}
}

// typed replaces what the window shows.
func (n *noteWindow) typed(text string) {
	n.text.Revise(richtext.ReadMarkdown(text))
	n.changed()
}

func (n *noteWindow) says(t *testing.T, key string) {
	t.Helper()
	if n.status.Visible() != (key != "") || key != "" && n.status.Text() != shelllocale.T(key) {
		t.Errorf("the status says %q, shown %t, want %q", n.status.Text(), n.status.Visible(), key)
	}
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
	win, n := h.shown(t, "# Groceries\n- milk")
	if win.cfg.AppID != wmipc.NoteAppID || win.cfg.Title != "Groceries" {
		t.Errorf("the window is %q titled %q, want lys-wm's note app id and the note's title", win.cfg.AppID, win.cfg.Title)
	}
	if n.text.Text() != "Groceries\nmilk" || win.focused != n.text {
		t.Errorf("the window shows %q, focused %v; want the note, focused", n.text.Text(), win.focused)
	}
	if !h.windows.Showing(note) {
		t.Error("the note's window is not known as open")
	}
	if ran := h.timers.fire(); ran != 0 {
		t.Errorf("opening the note armed %d saves", ran)
	}
}

func TestShowingAnOpenNoteBringsItsWindowToTheFront(t *testing.T) {
	h := newHarness(t)
	win, _ := h.shown(t, "once")
	if err := h.show(note); err != nil {
		t.Fatal(err)
	}
	if len(h.opened) != 1 || !slices.Equal(win.tokens, []string{"token"}) {
		t.Errorf("showing it again opened %d windows and activated with %q, want the one window activated", len(h.opened), win.tokens)
	}
	win.activateErr = app.ErrActivationUnavailable
	if err := h.show(note); !errors.Is(err, app.ErrActivationUnavailable) {
		t.Errorf("a window that cannot come to the front showed with %v", err)
	}
	h.Put("other.md", "twice")
	if err := h.show("other.md"); err != nil || len(h.opened) != 2 {
		t.Errorf("another note opened %d windows in all, %v, want a window of its own", len(h.opened), err)
	}
}

func TestANoteShownTwiceBeforeItIsReadHasOneWindow(t *testing.T) {
	h := newHarness(t)
	h.Put(note, "once")
	h.held = true
	shown := 0
	for range 2 {
		h.windows.Show(note, func(err error) {
			if err == nil {
				shown++
			}
		})
	}
	h.letGo()
	if len(h.opened) != 1 || shown != 2 {
		t.Errorf("%d windows opened and %d were answered, want one window and both", len(h.opened), shown)
	}
}

func TestANoteGoneOpensNoWindow(t *testing.T) {
	h := newHarness(t)
	if err := h.show("gone.md"); !errors.Is(err, notesapi.ErrNoSuchNote) {
		t.Errorf("showing a note gone: %v, want ErrNoSuchNote", err)
	}
	if len(h.opened) != 0 || h.windows.Showing("gone.md") {
		t.Error("a note gone opened a window")
	}
}

func TestANoteLookedAtIsNotWritten(t *testing.T) {
	const odd = "---\r\na: [b\r\n---\r\n*  x\r\n\r\n\r\n\xff <b>"
	h := newHarness(t)
	win, _ := h.shown(t, odd)
	h.refused = errors.New("nothing is to be written")
	win.Close()
	if len(h.timers.armed) != 0 {
		t.Error("closing a note that was only looked at saved it")
	}
	h.holds(t, note, odd)
}

func TestEditsSaveOnceTheySettleAndAsTheWindowCloses(t *testing.T) {
	h := newHarness(t)
	win, n := h.shown(t, "draft\n")
	n.text.SetCaret(len("draft"))
	n.text.Insert(" more")
	n.text.Insert(" text")
	h.holds(t, note, "draft\n")
	if ran := h.timers.fire(); ran != 1 {
		t.Fatalf("%d saves ran, want one for both edits", ran)
	}
	h.holds(t, note, "draft more text\n")
	n.typed("# Renamed")
	h.holds(t, note, "draft more text\n")
	if !n.key(mustParse(t, "Escape")) || !win.closed {
		t.Fatal("Escape did not close the window")
	}
	h.holds(t, note, "# Renamed")
	if !slices.Contains(win.titles, "draft more text") {
		t.Errorf("the window was retitled %q", win.titles)
	}
	if h.windows.Showing(note) {
		t.Error("a closed window is still known as open")
	}
	if ran := h.timers.fire(); ran != 0 {
		t.Errorf("%d saves ran after the window closed", ran)
	}
}

func TestAnEditIsSavedAsTheKeyboardLeavesTheWindow(t *testing.T) {
	h := newHarness(t)
	win, n := h.shown(t, "one\n")
	win.cfg.OnKeyboardLeft()
	h.holds(t, note, "one\n")
	n.typed("two\n")
	win.cfg.OnKeyboardLeft()
	h.holds(t, note, "two\n")
	if h.timers.fire() != 0 {
		t.Error("it is saved once more")
	}
}

func TestFlushSavesWhatWasTypedLast(t *testing.T) {
	const other notesapi.ID = "other.md"
	for name, c := range map[string]func(t *testing.T, h *harness, win *fakeWindow, n *noteWindow){
		"an edit just made": func(*testing.T, *harness, *fakeWindow, *noteWindow) {},
		"while a save is on its way": func(_ *testing.T, h *harness, _ *fakeWindow, n *noteWindow) {
			h.held = true
			n.typed("half\n")
			n.save()
			n.typed("last\n")
		},
		"of a window that closed": func(_ *testing.T, h *harness, win *fakeWindow, _ *noteWindow) {
			h.held = true
			win.Close()
		},
		"that could not be saved before": func(_ *testing.T, h *harness, win *fakeWindow, _ *noteWindow) {
			h.refused = errors.New("away")
			win.Close()
			h.refused = nil
		},
		"beside another window's": func(t *testing.T, h *harness, _ *fakeWindow, _ *noteWindow) {
			h.Put(other, "b\n")
			if err := h.show(other); err != nil {
				t.Fatal(err)
			}
			h.windows.open[other].typed("bb\n")
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			win, n := h.shown(t, "one\n")
			n.typed("last\n")
			c(t, h, win, n)
			h.ended = true
			h.letGo()
			if err := h.windows.Flush(t.Context()); err != nil {
				t.Fatal(err)
			}
			h.holds(t, note, "last\n")
			if text, there := h.Text(other); there && text != "bb\n" {
				t.Errorf("the other note holds %q", text)
			}
		})
	}
}

func TestFlushSaysWhatItCouldNotSave(t *testing.T) {
	h := newHarness(t)
	_, n := h.shown(t, "one\n")
	n.typed("two\n")
	h.ended, h.refused = true, errors.New("away")
	if err := h.windows.Flush(t.Context()); !errors.Is(err, h.refused) {
		t.Errorf("flushed: %v", err)
	}
	h = newHarness(t)
	_, n = h.shown(t, "one\n")
	n.typed("two\n")
	h.ended, h.held = true, true
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := h.windows.Flush(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("a service that does not answer: %v", err)
	}
}

func TestWhatIsTypedWhileASaveIsOnItsWayIsSavedAfterIt(t *testing.T) {
	h := newHarness(t)
	win, n := h.shown(t, "one")
	h.held = true
	n.typed("one two")
	h.timers.fire()
	n.typed("one two three")
	win.Close()
	h.letGo()
	h.holds(t, note, "one two three")
}

func TestASaveThatFailsSaysSoAndIsTriedAgain(t *testing.T) {
	h := newHarness(t)
	win, n := h.shown(t, "one")
	h.refused = errors.New("no such service")
	n.typed("two")
	h.timers.fire()
	n.says(t, "note-window-not-saved")
	win.Close()
	h.refused = nil
	h.timers.fire()
	h.holds(t, note, "two")
	n.says(t, "")
}

func TestAnEditMadeElsewhereShowsInTheWindowBesideOnesNotSaved(t *testing.T) {
	h := newHarness(t)
	_, n := h.shown(t, "one\n\ntwo\n\nthree\n")
	n.typed("one\n\ntwo\n\nthree here\n")
	h.Put(note, "one there\n\ntwo\n\nthree\n")
	if got := n.text.Document().Markdown(); got != "one there\n\ntwo\n\nthree here\n" {
		t.Errorf("the window shows %q, want both edits", got)
	}
	h.timers.fire()
	h.holds(t, note, "one there\n\ntwo\n\nthree here\n")
	n.says(t, "")
}

func TestEditsOfTheSameLineAreBothKept(t *testing.T) {
	h := newHarness(t)
	_, n := h.shown(t, "one\n")
	n.typed("one here\n")
	h.Put(note, "one there\n")
	h.timers.fire()
	n.says(t, "note-window-both-kept")
	h.holds(t, note, "one there\n")
	if n.id == note || !h.windows.Showing(n.id) || h.windows.Showing(note) {
		t.Fatalf("the window goes on with %s, want a note of its own", n.id)
	}
	h.holds(t, n.id, "one here\n")
	n.typed("one here still\n")
	h.timers.fire()
	h.holds(t, note, "one there\n")
	h.holds(t, n.id, "one here still\n")
}

func TestTheWindowFollowsItsNoteToAnotherFolder(t *testing.T) {
	h := newHarness(t)
	_, n := h.shown(t, "one\n")
	h.Put("work/other.md", "other")
	if err := os.Rename(filepath.Join(h.Dir, string(note)), filepath.Join(h.Dir, "work", string(note))); err != nil {
		t.Fatal(err)
	}
	if err := h.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	n.typed("two\n")
	h.timers.fire()
	h.holds(t, "work/note.md", "two\n")
	if _, there := h.Text(note); there {
		t.Error("the note was made again where it was before")
	}
}

func TestANoteDeletedUnderItsWindowIsSaidSoAndAnEditBringsItBack(t *testing.T) {
	h := newHarness(t)
	win, n := h.shown(t, "short-lived")
	if _, err := h.Delete(t.Context(), []notesapi.ID{note}); err != nil {
		t.Fatal(err)
	}
	n.says(t, "note-window-gone")
	if _, there := h.Text(note); there || win.closed {
		t.Fatal("the note was made again, or its window closed, with no edit")
	}
	n.typed("typed on")
	h.timers.fire()
	h.holds(t, note, "typed on")
	n.says(t, "")
}

// popoverHost opens popovers that nobody sees.
type popoverHost struct{ widget.SurfaceHost }

func (popoverHost) OpenPopover(_ widget.Boundser, _ widget.Widget, opts widget.PopoverOptions) func() {
	return opts.OnClosed
}

func TestEscapeClosesAMenuOfTheTextBeforeTheWindow(t *testing.T) {
	h := newHarness(t)
	win, n := h.shown(t, "")
	widget.SetSurfaceHost(win.cfg.Root, popoverHost{})
	win.cfg.Root.Arrange(render.Rect{W: width, H: height})
	r := &widget.Router{Root: win.cfg.Root}
	if err := r.SetFocus(n.text); err != nil {
		t.Fatal(err)
	}
	r.Type('/')
	if !n.key(mustParse(t, "Escape")) || win.closed {
		t.Fatal("Escape closed the window under a menu")
	}
	if !n.key(mustParse(t, "Escape")) || !win.closed {
		t.Error("Escape did not close the window")
	}
}

func TestOtherKeysPassThrough(t *testing.T) {
	h := newHarness(t)
	_, n := h.shown(t, "buy milk")
	for _, k := range []string{"Return", "ctrl+b", "ctrl+q"} {
		if n.key(mustParse(t, k)) {
			t.Errorf("the window took %s from its text", k)
		}
	}
}
