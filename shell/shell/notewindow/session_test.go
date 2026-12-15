package notewindow

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/app"

	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/service/notes"
)

func TestANoteWindowOnACompositorSavesWhatIsTypedAsItCloses(t *testing.T) {
	a := apptest.Run(t)
	font, err := render.NewFixtureTypeface()
	if err != nil {
		t.Fatal(err)
	}
	store := notes.New(filepath.Join(t.TempDir(), "notes"), time.Now)
	saved, err := store.Create("- milk")
	if err != nil {
		t.Fatal(err)
	}
	windows := New(Deps{
		Open:  func(cfg app.WindowConfig) (Window, error) { return a.NewWindow(cfg) },
		Store: store,
		After: func(d time.Duration, fn func()) func() {
			timer := time.AfterFunc(d, func() { a.Invoke(fn) })
			return func() { timer.Stop() }
		},
		Font: font,
	})
	shown := make(chan error, 1)
	a.Invoke(func() { windows.Show(saved.Path, func(err error) { shown <- err }) })
	if err := <-shown; err != nil {
		t.Fatal(err)
	}
	apptest.Until(t, a, "the note's text laid out", func() bool { return windows.open[saved.Path].area.Bounds().W > 0 })
	apptest.On(a, func() bool {
		n := windows.open[saved.Path]
		n.area.SetCaret(len("- milk"))
		n.key(mustAccel("Return"))
		n.area.Insert("bread")
		n.win.Close()
		return true
	})
	apptest.Until(t, a, "the window gone", func() bool { return !windows.Showing(saved.Path) })
	got, err := store.Read(saved.Path)
	if err != nil || got.Text != "- milk\n- bread\n" {
		t.Errorf("after closing the note holds %q, %v", got.Text, err)
	}
}
