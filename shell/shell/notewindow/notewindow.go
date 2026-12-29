// Package notewindow is the floating note: a note of lys-notes edited in
// place in a small window of its own, which lys-wm floats and pins to every
// workspace of its output (wmipc.NoteAppID). Each note has one window:
// showing a note open already brings its window to the front. An edit is
// saved a moment after the last key and as the window closes, and again until
// it is; what is changed elsewhere meanwhile shows in the window. Escape
// closes it.
package notewindow

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/backoff"
	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/notes/digest"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/highlight"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

const (
	// SaveDelay is how long after the last edit the text saves.
	SaveDelay = 500 * time.Millisecond
	// askTimeout is how long one question to lys-notes may take.
	askTimeout = 20 * time.Second
)

// retry is when a save that failed is tried again.
func retry() backoff.Exponential {
	return backoff.Exponential{Initial: time.Second, Max: time.Minute}
}

// The window's size and the least it resizes to, in logical pixels.
const (
	width     = 380
	height    = 320
	minWidth  = 220
	minHeight = 140
)

// Window is a note's mapped toplevel (*app.Window).
type Window interface {
	Close()
	SetTitle(title string)
	SetFocus(target widget.Widget) error
	RequestActivationToken(done func(token string, err error))
	Activate(token string)
}

// Notes reads and changes the notes (notesapi.Client).
type Notes interface {
	Read(ctx context.Context, id notesapi.ID) ([]byte, error)
	Write(ctx context.Context, id notesapi.ID, from, to []byte) (notesapi.Written, error)
}

// Deps are what the note windows draw on.
type Deps struct {
	// Open maps a window (app.Application.NewWindow).
	Open func(app.WindowConfig) (Window, error)
	// Notes is asked on goroutines of its own.
	Notes Notes
	// Go runs fn on one of those, and Invoke on the loop.
	Go, Invoke func(fn func())
	// After runs fn on the loop once d passed, unless stop ran first.
	After func(d time.Duration, fn func()) (stop func())
	// Font draws the text.
	Font render.Font
}

// Windows are the note windows open, one per note. Their methods run on
// the loop goroutine.
type Windows struct {
	d    Deps
	open map[notesapi.ID]*noteWindow
}

// New opens note windows on d.
func New(d Deps) *Windows { return &Windows{d: d, open: map[notesapi.ID]*noteWindow{}} }

// Showing reports whether a note has its window open.
func (w *Windows) Showing(id notesapi.ID) bool {
	_, ok := w.open[id]
	return ok
}

// ask runs question on a goroutine and then answered with what it gave on the
// loop.
func ask[T any](d Deps, question func(context.Context) (T, error), answered func(T, error)) {
	d.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), askTimeout)
		defer cancel()
		out, err := question(ctx)
		d.Invoke(func() { answered(out, err) })
	})
}

func (w *Windows) read(id notesapi.ID, answered func([]byte, error)) {
	ask(w.d, func(ctx context.Context) ([]byte, error) { return w.d.Notes.Read(ctx, id) }, answered)
}

// Show opens a note in a window of its own, or asks for the window it is
// open in to come to the front; shown runs once it has, with
// notesapi.ErrNoSuchNote for a note that is gone.
func (w *Windows) Show(id notesapi.ID, shown func(error)) {
	if n, ok := w.open[id]; ok {
		n.raise(shown)
		return
	}
	w.read(id, func(text []byte, err error) {
		if n, ok := w.open[id]; ok {
			n.raise(shown)
			return
		}
		if err != nil {
			shown(err)
			return
		}
		n, err := w.newWindow(id, text)
		if err != nil {
			shown(fmt.Errorf("open a window for the note %s: %w", id, err))
			return
		}
		w.open[id] = n
		shown(nil)
	})
}

// Changed has the windows follow the notes that changed.
func (w *Windows) Changed(e notesapi.NotesEvent) {
	for _, m := range e.Moved {
		if n, ok := w.open[m.From]; ok {
			n.follow(m.To)
		}
	}
	for id, n := range w.open {
		if slices.Contains(e.Notes, id) {
			n.reread()
		}
	}
}

// Reread has every window look at its note again, after changes may have been
// missed.
func (w *Windows) Reread() {
	for _, n := range w.open {
		n.reread()
	}
}

// noteWindow is one note's window.
type noteWindow struct {
	windows *Windows
	id      notesapi.ID
	win     Window
	text    *widget.BlockEditor
	status  *widget.Label
	// saved is what the note holds, as far as the window knows.
	saved []byte
	// stop disarms the save waiting for the edits to settle; nil while
	// none waits.
	stop func()
	// saving is set while a save is on its way, and stale once the note
	// changed meanwhile.
	saving, stale bool
	// failures is how many saves have failed since the last that did not.
	failures int
	closed   bool
}

func (w *Windows) newWindow(id notesapi.ID, text []byte) (*noteWindow, error) {
	n := &noteWindow{windows: w, id: id, saved: text}
	n.text = widget.NewBlockEditor(widget.TextFace{Font: w.d.Font, Px: widgets.TextPx(styling.Body, 1)}, 0)
	n.text.SetVariants(app.FontVariantsOf(w.d.Font))
	n.text.SetMarkdown(true)
	n.text.SetWords(widgets.BlockWord)
	n.text.SetCompletions(widget.BlockCompletion{Trigger: "/", Find: n.text.SlashCommands})
	n.text.SetCode(widget.CodeLook{Lookup: highlight.Lookup, Scheme: highlight.SchemeFor, Languages: highlight.Languages()})
	n.text.SetAccessibleName(shelllocale.T("launcher-note-placeholder"))
	n.text.SetDocument(richtext.ReadMarkdown(string(text)))
	n.text.OnChanged = n.changed
	scroll := widget.NewScroll(n.text)
	scroll.VerticalOnly, scroll.FillX = true, true
	n.status = widget.NewLabel(widget.TextFace{Font: w.d.Font, Px: widgets.TextPx(styling.Caption, 1)}, "", 0)
	n.status.AddClass(css.Caption, css.Error)
	n.status.SetWrap(true)
	n.status.SetVisible(false)
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(scroll, true)
	root.Append(n.status, false)
	win, err := w.d.Open(app.WindowConfig{
		Title: title(text), AppID: wmipc.NoteAppID,
		Width: width, Height: height, MinWidth: minWidth, MinHeight: minHeight,
		Root:       root,
		KeyCapture: n.key,
		OnClosed:   n.gone,
	})
	if err != nil {
		return nil, err
	}
	n.win = win
	if err := win.SetFocus(n.text); err != nil {
		log.Printf("note window: focus the text of %s: %v", id, err)
	}
	return n, nil
}

// title is the window's title for a note holding text.
func title(text []byte) string {
	if t := digest.Of(text).Title; t != "" {
		return t
	}
	return shelllocale.T("launcher-note-untitled")
}

// raise asks for the window to come to the front with a token of its
// own; shown runs once it has asked, or with why it could not.
func (n *noteWindow) raise(shown func(error)) {
	n.win.RequestActivationToken(func(token string, err error) {
		if err != nil {
			shown(fmt.Errorf("bring the window of the note %s to the front: %w", n.id, err))
			return
		}
		n.win.Activate(token)
		shown(nil)
	})
}

// follow has the window go on with the note under another name.
func (n *noteWindow) follow(id notesapi.ID) {
	if n.windows.open[n.id] == n {
		delete(n.windows.open, n.id)
		n.windows.open[id] = n
	}
	n.id = id
}

func (n *noteWindow) changed() { n.saveAfter(SaveDelay) }

// saveAfter saves once d passed without another edit.
func (n *noteWindow) saveAfter(d time.Duration) {
	n.disarm()
	n.stop = n.windows.d.After(d, n.save)
}

func (n *noteWindow) disarm() {
	if n.stop != nil {
		n.stop()
		n.stop = nil
	}
}

// save has lys-notes make the edits since the last save. One at a time is on
// its way.
func (n *noteWindow) save() {
	n.disarm()
	from, to := n.saved, []byte(n.text.Document().Markdown())
	if n.saving || string(from) == string(to) {
		return
	}
	n.saving = true
	id, d := n.id, n.windows.d
	ask(d, func(ctx context.Context) (notesapi.Written, error) { return d.Notes.Write(ctx, id, from, to) }, func(w notesapi.Written, err error) {
		n.saving = false
		if err != nil {
			if n.failures++; n.failures == 1 {
				log.Printf("note window: save the note %s: %v", id, err)
			}
			n.say("note-window-not-saved")
			n.saveAfter(retry().Delay(n.failures))
			return
		}
		n.failures = 0
		n.written(to, w)
	})
}

// written goes on from what became of the edit to text.
func (n *noteWindow) written(text []byte, w notesapi.Written) {
	n.say("")
	if w.Beside != "" {
		n.follow(w.ID)
		n.say("note-window-both-kept")
	}
	n.saved = text
	n.adopt(w.Text)
	if !n.closed {
		n.win.SetTitle(title(w.Text))
	}
	if n.stale {
		n.stale = false
		n.reread()
	}
	if n.stop == nil {
		n.save()
	}
}

// adopt takes in what the note holds, beside the edits that are not saved yet.
// Where they are of the same lines the window keeps its own, and saving them
// keeps both.
func (n *noteWindow) adopt(holds []byte) {
	if string(holds) == string(n.saved) {
		return
	}
	ours := n.text.Document().Markdown()
	merged, ok := diff.Merge(string(n.saved), ours, string(holds))
	if !ok {
		return
	}
	n.saved = holds
	if merged != ours {
		n.text.Revise(richtext.ReadMarkdown(merged))
	}
}

// reread takes in what another program or window did to the note.
func (n *noteWindow) reread() {
	if n.saving {
		n.stale = true
		return
	}
	id := n.id
	n.windows.read(id, func(text []byte, err error) {
		switch {
		case n.closed || n.id != id:
		case n.saving:
			n.stale = true
		case errors.Is(err, notesapi.ErrNoSuchNote):
			n.say("note-window-gone")
		case err != nil:
			log.Printf("note window: read the note %s: %v", id, err)
		default:
			n.adopt(text)
			n.win.SetTitle(title(text))
		}
	})
}

// say says something under the text, nothing for "".
func (n *noteWindow) say(key string) {
	if key != "" {
		n.status.SetText(shelllocale.T(key))
	}
	n.status.SetVisible(key != "")
}

// gone saves what waits to be saved and forgets the window.
func (n *noteWindow) gone() {
	n.closed = true
	delete(n.windows.open, n.id)
	n.save()
}

var closeKey = mustAccel("Escape")

func mustAccel(s string) app.Accel {
	a, err := app.ParseAccel(s)
	if err != nil {
		panic(fmt.Sprintf("note window: the shortcut %q: %v", s, err))
	}
	return a
}

// key closes the window on an Escape the text has no use for.
func (n *noteWindow) key(a app.Accel) bool {
	if a != closeKey {
		return false
	}
	if !n.text.TakeKey(xkb.KeyEscape, 0) {
		n.win.Close()
	}
	return true
}
