package bar

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/shell/notewindow"
	"github.com/stubbedev/lys/ui/app"
)

// launcherNotes are the launcher's notes, those of lys-notes, and the windows
// they open in until close, which has what was written saved.
type launcherNotes struct {
	store   *lastingNotes
	windows search.NoteWindows
	close   func()
}

// notesFlushTimeout bounds how long the end of the shell waits for its notes to
// be saved.
const notesFlushTimeout = 5 * time.Second

// lastingNotes makes the notes the launcher writes whether or not the session
// that asked is still there.
type lastingNotes struct {
	search.NoteStore

	making sync.WaitGroup
}

// Create implements search.NoteStore.
func (l *lastingNotes) Create(ctx context.Context, folder string, text []byte) (notesapi.Created, error) {
	type made struct {
		note notesapi.Created
		err  error
	}
	done := make(chan made, 1)
	l.making.Go(func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), notesFlushTimeout)
		defer cancel()
		note, err := l.NoteStore.Create(ctx, folder, text)
		done <- made{note, err}
	})
	select {
	case m := <-done:
		return m.note, m.err
	case <-ctx.Done():
		return notesapi.Created{}, ctx.Err()
	}
}

// noteWindowDeps are what the note windows open on: the application,
// the clock their saves wait on (running on the loop), and the font.
type noteWindowDeps struct {
	app   *app.Application
	after func(d time.Duration, fn func()) func()
	font  render.Font
}

// newLauncherNotes are the notes lys-notes serves on session, opened in
// windows on d that follow what changes in them.
func newLauncherNotes(session *dbus.Conn, d noteWindowDeps) *launcherNotes {
	client := notesapi.NewClient(session)
	windows := notewindow.New(notewindow.Deps{
		Open:   func(cfg app.WindowConfig) (notewindow.Window, error) { return d.app.NewWindow(cfg) },
		Notes:  client,
		Go:     func(fn func()) { go fn() },
		Invoke: d.app.Invoke,
		After:  d.after,
		Font:   d.font,
	})
	life, end := context.WithCancel(context.Background())
	go func() {
		_, err := client.Watch(life,
			func(e notesapi.NotesEvent) { d.app.Invoke(func() { windows.Changed(e) }) },
			func() { d.app.Invoke(windows.Reread) })
		if err != nil && life.Err() == nil {
			log.Printf("launcher: the note windows do not follow changes made elsewhere: %v", err)
		}
	}()
	store := &lastingNotes{NoteStore: client}
	return &launcherNotes{store: store, windows: loopNoteWindows{invoke: d.app.Invoke, show: windows.Show}, close: func() {
		end()
		ctx, cancel := context.WithTimeout(context.Background(), notesFlushTimeout)
		defer cancel()
		if err := windows.Flush(ctx); err != nil {
			log.Printf("launcher: %v", err)
		}
		store.making.Wait()
	}}
}

// loopNoteWindows shows notes in their windows from the launcher's
// engine goroutine: show runs on the loop invoke runs it on.
type loopNoteWindows struct {
	invoke func(fn func())
	show   func(id notesapi.ID, shown func(error))
}

// Show implements search.NoteWindows, waiting for the loop to have shown
// the note or for ctx to end.
func (l loopNoteWindows) Show(ctx context.Context, id notesapi.ID) error {
	shown := make(chan error, 1)
	l.invoke(func() { l.show(id, func(err error) { shown <- err }) })
	select {
	case err := <-shown:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
