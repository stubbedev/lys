package notesapi

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	ClientProgram = "lys-notes-client"
	// AppID is the Notes window's, as its desktop file is named.
	AppID        = "dev.stubbe.lys.notes"
	AppInterface = "dev.stubbe.lys.NotesClient1"
)

var AppAddress = dbusx.Address{Name: AppInterface, Path: "/dev/stubbe/lys/NotesClient", Interface: AppInterface, Activatable: true}

// App asks the Notes window, which the first call starts. A token is an
// activation token, "" for none, which has the window come to the front. A note
// that is gone is refused with ErrNoSuchNote.
type App struct{ remote dbusx.Remote }

func NewApp(conn *dbus.Conn) App { return App{remote: dbusx.NewRemote(conn, AppAddress)} }

func (a App) tell(ctx context.Context, what, method string, args ...any) error {
	if err := a.remote.Call(ctx, method, nil, args...); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

// Open shows a note in the window.
func (a App) Open(ctx context.Context, id ID, token string) error {
	return a.tell(ctx, "open a note", "Open", id, token)
}

// OpenSmall shows a note in a small window of its own, which floats over the
// others.
func (a App) OpenSmall(ctx context.Context, id ID, token string) error {
	return a.tell(ctx, "open a note in a small window", "OpenSmall", id, token)
}

// Search lists the notes that have words.
func (a App) Search(ctx context.Context, words, token string) error {
	return a.tell(ctx, "search the notes in their window", "Search", words, token)
}

// Write begins a note in the window.
func (a App) Write(ctx context.Context, token string) error {
	return a.tell(ctx, "begin a note", "Write", token)
}

// WriteSmall begins a note in a small window of its own.
func (a App) WriteSmall(ctx context.Context, token string) error {
	return a.tell(ctx, "begin a note in a small window", "WriteSmall", token)
}
