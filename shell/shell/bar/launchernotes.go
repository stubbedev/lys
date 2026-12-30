package bar

import (
	"context"
	"sync"
	"time"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/shell/notifyui"
	"github.com/stubbedev/lys/ui/app"
)

// launcherNotes are the launcher's notes, those of lys-notes, and the windows
// they open in.
type launcherNotes struct {
	store   *lastingNotes
	windows search.NoteWindows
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

// newLauncherNotes are the notes lys-notes serves on session, which open in the
// windows of lys-notes-client.
func newLauncherNotes(session *dbus.Conn, application *app.Application) *launcherNotes {
	return &launcherNotes{
		store:   &lastingNotes{NoteStore: notesapi.NewClient(session)},
		windows: noteWindows{window: notesapi.NewApp(session), token: tokensOf(application)},
	}
}

// close waits until what was written is saved.
func (n *launcherNotes) close() { n.store.making.Wait() }

// smallWindows shows notes in small windows (notesapi.App).
type smallWindows interface {
	OpenSmall(ctx context.Context, id notesapi.ID, token string) error
}

// tokenMinter is an activation token from the last press, for the window that
// it opens to come to the front.
type tokenMinter func(ctx context.Context) (string, error)

// tokensOf mints the tokens of application, on any goroutine but its loop.
func tokensOf(application *app.Application) tokenMinter {
	return awaitToken(func(then func(string)) {
		application.Invoke(func() { notifyui.WithActivationToken(application, then) })
	})
}

// awaitToken waits for the token that mint hands on.
func awaitToken(mint func(then func(token string))) tokenMinter {
	return func(ctx context.Context) (string, error) {
		minted := make(chan string, 1)
		mint(func(token string) { minted <- token })
		select {
		case token := <-minted:
			return token, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
}

// noteWindows has a note come to the front in a small window, by a token from
// the press that asked for it.
type noteWindows struct {
	window smallWindows
	token  tokenMinter
}

// Show implements search.NoteWindows.
func (n noteWindows) Show(ctx context.Context, id notesapi.ID) error {
	token, err := n.token(ctx)
	if err != nil {
		return err
	}
	return n.window.OpenSmall(ctx, id, token)
}
