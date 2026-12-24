// Package notewindow is the floating note: one of the launcher's
// Markdown notes edited in place in a small window of its own, which
// lys-wm floats and pins to every workspace of its output
// (wmipc.NoteAppID). Each note has one window: showing a note open
// already brings its window to the front. The text saves through the
// notes store a moment after the last edit and as the window closes;
// a save that fails says so under the text. Escape closes the window.
//
// The Markdown shortcuts: Ctrl+B bold, Ctrl+I italic, Ctrl+Shift+X
// strikethrough and Ctrl+E inline code, each put around the selection
// or taken off it, Ctrl+K a link, and Enter in a list item the next
// item, numbered on and its task unticked, or on an empty item the
// list's end.
package notewindow

import (
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/shell/service/notes"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// SaveDelay is how long after the last edit the text saves.
const SaveDelay = 500 * time.Millisecond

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

// Store keeps the notes (*notes.Store): a note no longer on disk is
// notes.ErrGone.
type Store interface {
	Read(path string) (notes.Note, error)
	Write(path, text string) error
}

// Deps are what the note windows draw on.
type Deps struct {
	// Open maps a window (app.Application.NewWindow).
	Open func(app.WindowConfig) (Window, error)
	// Store reads and saves the notes.
	Store Store
	// After runs fn on the loop once d passed, unless stop ran first.
	After func(d time.Duration, fn func()) (stop func())
	// Font draws the text.
	Font render.Font
}

// Windows are the note windows open, one per note. Their methods run on
// the loop goroutine.
type Windows struct {
	d    Deps
	open map[string]*noteWindow
}

// New opens note windows on d.
func New(d Deps) *Windows { return &Windows{d: d, open: map[string]*noteWindow{}} }

// Showing reports whether the note at path has its window open.
func (w *Windows) Showing(path string) bool {
	_, ok := w.open[path]
	return ok
}

// Show opens the note at path in a window of its own, or asks for the
// window it is open in to come to the front; shown runs once it has,
// with notes.ErrGone for a note no longer on disk.
func (w *Windows) Show(path string, shown func(error)) {
	if n, ok := w.open[path]; ok {
		n.raise(shown)
		return
	}
	note, err := w.d.Store.Read(path)
	if err != nil {
		shown(err)
		return
	}
	n, err := w.newWindow(note)
	if err != nil {
		shown(fmt.Errorf("open a window for the note %s: %w", path, err))
		return
	}
	w.open[path] = n
	shown(nil)
}

// noteWindow is one note's window.
type noteWindow struct {
	windows *Windows
	path    string
	win     Window
	area    *widget.TextArea
	status  *widget.Label
	// saved is the text on disk, as far as the window knows.
	saved string
	// stop disarms the save waiting for the edits to settle; nil while
	// none waits.
	stop func()
}

func (w *Windows) newWindow(note notes.Note) (*noteWindow, error) {
	px := widgets.TextPx(styling.Body, 1)
	n := &noteWindow{windows: w, path: note.Path, saved: note.Text}
	n.area = widget.NewTextArea(widget.TextFace{Font: w.d.Font, Px: px}, 0)
	n.area.SetWrap(true)
	n.area.SetPlaceholder(shelllocale.T("launcher-note-placeholder"))
	n.area.SetText(note.Text)
	n.area.OnChanged = n.changed
	scroll := widget.NewScroll(n.area)
	scroll.VerticalOnly, scroll.FillX = true, true
	n.status = widget.NewLabel(widget.TextFace{Font: w.d.Font, Px: widgets.TextPx(styling.Caption, 1)}, "", 0)
	n.status.AddClass(css.Caption, css.Error)
	n.status.SetVisible(false)
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(scroll, true)
	root.Append(n.status, false)
	win, err := w.d.Open(app.WindowConfig{
		Title: title(note.Text), AppID: wmipc.NoteAppID,
		Width: width, Height: height, MinWidth: minWidth, MinHeight: minHeight,
		Root:       root,
		KeyCapture: n.key,
		OnClosed:   n.closed,
	})
	if err != nil {
		return nil, err
	}
	n.win = win
	if err := win.SetFocus(n.area); err != nil {
		log.Printf("note window: focus the text of %s: %v", n.path, err)
	}
	return n, nil
}

// title is the window's title for a note holding text.
func title(text string) string {
	if t := notes.Title(text); t != "" {
		return t
	}
	return shelllocale.T("launcher-note-untitled")
}

// raise asks for the window to come to the front with a token of its
// own; shown runs once it has asked, or with why it could not.
func (n *noteWindow) raise(shown func(error)) {
	n.win.RequestActivationToken(func(token string, err error) {
		if err != nil {
			shown(fmt.Errorf("bring the window of the note %s to the front: %w", n.path, err))
			return
		}
		n.win.Activate(token)
		shown(nil)
	})
}

// changed waits SaveDelay for the edits to settle before saving.
func (n *noteWindow) changed() {
	if n.stop != nil {
		n.stop()
	}
	n.stop = n.windows.d.After(SaveDelay, n.save)
}

// save writes the text when it changed since the last save, saying
// under it when the write failed.
func (n *noteWindow) save() {
	n.stop = nil
	text := n.area.Text()
	if text == n.saved {
		return
	}
	if err := n.windows.d.Store.Write(n.path, text); err != nil {
		summary := shelllocale.T("note-window-not-saved")
		if errors.Is(err, notes.ErrGone) {
			summary = shelllocale.T("note-window-gone")
		}
		log.Printf("note window: %s: %v", summary, err)
		n.status.SetText(summary)
		n.status.SetVisible(true)
		return
	}
	n.saved = text
	n.status.SetVisible(false)
	n.win.SetTitle(title(text))
}

// closed saves what waits to be saved and forgets the window.
func (n *noteWindow) closed() {
	if n.stop != nil {
		n.stop()
		n.save()
	}
	delete(n.windows.open, n.path)
}

// shortcuts are the Markdown shortcuts by their keys.
var shortcuts = map[app.Accel]shortcut{
	mustAccel("ctrl+b"):       wrapIn(markBold),
	mustAccel("ctrl+i"):       wrapIn(markItalic),
	mustAccel("ctrl+shift+x"): wrapIn(markStrike),
	mustAccel("ctrl+e"):       wrapIn(markCode),
	mustAccel("ctrl+k"):       link,
	mustAccel("Return"):       continueList,
}

var closeKey = mustAccel("Escape")

func mustAccel(s string) app.Accel {
	a, err := app.ParseAccel(s)
	if err != nil {
		panic(fmt.Sprintf("note window: the shortcut %q: %v", s, err))
	}
	return a
}

// key runs the Markdown shortcut a names and closes the window on
// Escape, reporting whether a was one of them.
func (n *noteWindow) key(a app.Accel) bool {
	if a == closeKey {
		n.win.Close()
		return true
	}
	run, ok := shortcuts[a]
	if !ok || n.area.Composing() {
		return false
	}
	st := widget.Describe(n.area)
	start, end := st.Caret, st.Caret
	if st.HasSelection {
		start, end = st.SelStart, st.SelEnd
	}
	e, ok := run([]rune(n.area.Text()), start, end)
	if !ok {
		return false
	}
	n.area.Select(e.from, e.to)
	n.area.Insert(e.insert)
	n.area.Select(e.selStart, e.selEnd)
	return true
}
