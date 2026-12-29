package notewindow

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/notes/notestest"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/ui/app"
)

func TestANoteWindowOnACompositorSavesWhatIsTypedAsItCloses(t *testing.T) {
	a := apptest.Run(t)
	font, err := render.NewFixtureTypeface()
	if err != nil {
		t.Fatal(err)
	}
	notes := notestest.New(t, time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC), notestest.Silent{})
	notes.Put(note, "- milk\n")
	windows := New(Deps{
		Open:   func(cfg app.WindowConfig) (Window, error) { return a.NewWindow(cfg) },
		Notes:  notes,
		Go:     func(fn func()) { go fn() },
		Invoke: a.Invoke,
		After: func(d time.Duration, fn func()) func() {
			timer := time.AfterFunc(d, func() { a.Invoke(fn) })
			return func() { timer.Stop() }
		},
		Font: font,
	})
	shown := make(chan error, 1)
	a.Invoke(func() { windows.Show(note, func(err error) { shown <- err }) })
	if err := <-shown; err != nil {
		t.Fatal(err)
	}
	apptest.Until(t, a, "the note's text laid out", func() bool { return windows.open[note].text.Bounds().W > 0 })
	apptest.On(a, func() bool {
		n := windows.open[note]
		n.text.SetCaret(len("milk"))
		n.text.Insert(" and bread")
		n.win.Close()
		return true
	})
	apptest.Until(t, a, "the note saved", func() bool {
		text, _ := notes.Text(note)
		return !windows.Showing(note) && text == "- milk and bread\n"
	})
}
