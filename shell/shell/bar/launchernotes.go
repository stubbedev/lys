package bar

import (
	"context"
	"log"
	"path/filepath"
	"time"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/app"

	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/notes"
	"github.com/stubbedev/lys/shell/shell/notewindow"
)

// launcherNotes are the launcher's notes and the windows they open in.
type launcherNotes struct {
	store   *notes.Store
	windows search.NoteWindows
}

// noteWindowDeps are what the note windows open on: the application,
// the clock their saves wait on (running on the loop), and the font.
type noteWindowDeps struct {
	app   *app.Application
	after func(d time.Duration, fn func()) func()
	font  render.Font
}

// newLauncherNotes keeps the launcher's notes in the data directory env
// names, opened in windows on d; nil without one, which is logged.
func newLauncherNotes(env xdg.Env, now func() time.Time, d noteWindowDeps) *launcherNotes {
	dir, ok := env.DataDir(identity.Name)
	if !ok {
		log.Print("launcher: no data directory: notes are unavailable")
		return nil
	}
	store := notes.New(filepath.Join(dir, notes.DirName), now)
	windows := notewindow.New(notewindow.Deps{
		Open:  func(cfg app.WindowConfig) (notewindow.Window, error) { return d.app.NewWindow(cfg) },
		Store: store,
		After: d.after,
		Font:  d.font,
	})
	return &launcherNotes{store: store, windows: loopNoteWindows{invoke: d.app.Invoke, show: windows.Show}}
}

// loopNoteWindows shows notes in their windows from the launcher's
// engine goroutine: show runs on the loop invoke runs it on.
type loopNoteWindows struct {
	invoke func(fn func())
	show   func(path string, shown func(error))
}

// Show implements search.NoteWindows, waiting for the loop to have shown
// the note or for ctx to end.
func (l loopNoteWindows) Show(ctx context.Context, path string) error {
	shown := make(chan error, 1)
	l.invoke(func() { l.show(path, func(err error) { shown <- err }) })
	select {
	case err := <-shown:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
