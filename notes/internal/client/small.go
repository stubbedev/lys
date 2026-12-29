package client

import (
	"fmt"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/notes/internal/client/editing"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/shell/shell/keys"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// Window is a small window that is open (*app.Window).
type Window interface {
	Close()
	SetTitle(title string)
	SetFocus(target widget.Widget) error
	RequestActivationToken(done func(token string, err error))
	Activate(token string)
}

// SmallConfig is what the small windows are made of.
type SmallConfig struct {
	Desk *editing.Desk
	// Open maps a window (app.Application.NewWindow).
	Open   func(app.WindowConfig) (Window, error)
	Sheet  *widget.Stylesheet
	KeySym keys.Translator
	// Follow opens what a link goes to.
	Follow func(l richtext.Link, from notesapi.ID)
	// Toast tells of something on the window that has the keyboard.
	Toast func(text string, undo func())
}

// SmallWindows are the notes that have a small window of their own, which
// lys-wm floats and pins to every workspace of its output (wmipc.NoteAppID).
// Showing a note that has one brings that to the front. Escape closes it. Their
// methods run on the loop goroutine.
type SmallWindows struct {
	cfg  SmallConfig
	open []*small
}

// NewSmallWindows has none open.
func NewSmallWindows(cfg SmallConfig) *SmallWindows { return &SmallWindows{cfg: cfg} }

// small is the window of a note: an editing.Place.
type small struct {
	windows *SmallWindows
	win     Window
	note    *editing.Note
}

// Show opens a note, or brings its window to the front by token, or by one of
// its own for "". shown runs once it has, with notesapi.ErrNoSuchNote for a note
// that is gone.
func (w *SmallWindows) Show(id notesapi.ID, token string, shown func(error)) {
	if s := w.of(id); s != nil {
		s.raise(token, shown)
		return
	}
	s := &small{windows: w}
	w.cfg.Desk.Open(id, s, func(n *editing.Note, err error) {
		switch open := w.of(id); {
		case err != nil:
			shown(err)
		case open != nil:
			n.Close()
			open.raise(token, shown)
		default:
			shown(s.show(n, token))
		}
	})
}

// Write opens a window for a new note.
func (w *SmallWindows) Write(token string) error {
	s := &small{windows: w}
	return s.show(w.cfg.Desk.Begin("", "", s), token)
}

func (w *SmallWindows) of(id notesapi.ID) *small {
	for _, s := range w.open {
		if s.note.ID() == id {
			return s
		}
	}
	return nil
}

func (s *small) show(n *editing.Note, token string) error {
	s.note = n
	n.Small()
	root := widget.NewBox(widget.Column, 0, 0)
	root.SetElement("window")
	root.AddClass("notes-small")
	if sheet := s.windows.cfg.Sheet; sheet != nil {
		root.AttachStylesheet(sheet)
	}
	root.Append(n.Root, true)
	win, err := s.windows.cfg.Open(app.WindowConfig{
		Title: n.Title(), AppID: wmipc.NoteAppID,
		Width: smallWidth, Height: smallHeight, MinWidth: leastSmallWidth, MinHeight: leastSmallHeight,
		Root:       root,
		KeyCapture: s.key,
		OnKey: keys.OnKey(s.windows.cfg.KeySym, func(r *widget.Router, sym xkb.Keysym, mods app.Mods) {
			smallKeys.Press(n, r.Focused(), sym, mods)
		}),
		OnKeyboardLeft: n.Save,
		OnClosed:       s.gone,
	})
	if err != nil {
		n.Close()
		return fmt.Errorf("open a window for the note %q: %w", n.ID(), err)
	}
	s.win = win
	s.windows.open = append(s.windows.open, s)
	if token != "" {
		win.Activate(token)
	}
	return s.Focus(n.Text)
}

func (s *small) raise(token string, shown func(error)) {
	if token != "" {
		s.win.Activate(token)
		shown(nil)
		return
	}
	s.win.RequestActivationToken(func(token string, err error) {
		if err != nil {
			shown(fmt.Errorf("bring the window of the note %s to the front: %w", s.note.ID(), err))
			return
		}
		s.win.Activate(token)
		shown(nil)
	})
}

// gone saves what waits to be saved and forgets the window.
func (s *small) gone() {
	w := s.windows
	for i, o := range w.open {
		if o == s {
			w.open = append(w.open[:i:i], w.open[i+1:]...)
			break
		}
	}
	s.note.Close()
}

// key closes the window on an Escape that nothing in it has a use for.
func (s *small) key(a app.Accel) bool {
	if a.Sym != xkb.KeyEscape || a.Mods != 0 {
		return false
	}
	if !s.note.Dismiss() && !s.note.Text.TakeKey(xkb.KeyEscape, 0) {
		s.win.Close()
	}
	return true
}

// Focus implements editing.Place.
func (s *small) Focus(w widget.Widget) error { return s.win.SetFocus(w) }

// Renamed implements editing.Place.
func (s *small) Renamed() { s.win.SetTitle(s.note.Title()) }

// ChooseIcon implements editing.Place: there is nothing here to choose it at.
func (s *small) ChooseIcon(widget.Boundser) {}

// CopyBlockLink implements editing.Place.
func (s *small) CopyBlockLink(string) {}

// Follow implements editing.Place.
func (s *small) Follow(l richtext.Link, from notesapi.ID) { s.windows.cfg.Follow(l, from) }

// Toast implements editing.Place.
func (s *small) Toast(text string, undo func()) { s.windows.cfg.Toast(text, undo) }
