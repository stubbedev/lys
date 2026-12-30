// Package notesbus serves the notes on the session bus as
// dev.stubbe.lys.Notes1.
package notesbus

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/notes/service"
)

// Serve answers for s until release, or fails with dbusx.ErrNameTaken where
// another does.
func Serve(conn *dbus.Conn, s *service.Service) (release func(), err error) {
	at := notesapi.ServiceAddress
	release, err = dbusx.Serve(conn, dbusx.Service{Name: at.Name, Path: at.Path, Interface: at.Interface, Methods: methods{s}, Signals: notesapi.Signals()})
	if err != nil {
		return nil, fmt.Errorf("serve %s: %w", at.Name, err)
	}
	return release, nil
}

// Signals tells the bus of what changes. One that could not be sent is told to
// Failed.
type Signals struct {
	Conn   *dbus.Conn
	Failed func(error)
}

// Notes implements service.Signals.
func (s Signals) Notes(e notesapi.NotesEvent) {
	if err := notesapi.NotesChanged.Emit(s.Conn, notesapi.ServiceAddress.Path, e); err != nil {
		s.Failed(err)
	}
}

func answer[T any](do func(context.Context) (T, error)) (T, *dbus.Error) {
	ctx, cancel := dbusx.Answering()
	defer cancel()
	out, err := do(ctx)
	return out, dbusx.Refuse(err)
}

type methods struct{ s *service.Service }

func (m methods) Home() (string, *dbus.Error) { return m.s.Home(), nil }

func (m methods) MoveHome(to string) (string, *dbus.Error) {
	ctx, cancel := context.WithTimeout(context.Background(), notesapi.MoveTimeout)
	defer cancel()
	at, err := m.s.MoveHome(ctx, to)
	return at, dbusx.Refuse(err)
}

func (m methods) List(v notesapi.View, after notesapi.Place, limit uint32) ([]notesapi.Entry, *dbus.Error) {
	return answer(func(ctx context.Context) ([]notesapi.Entry, error) { return m.s.List(ctx, v, after, limit) })
}

func (m methods) Search(words string, limit uint32) ([]notesapi.Entry, *dbus.Error) {
	return answer(func(ctx context.Context) ([]notesapi.Entry, error) { return m.s.Search(ctx, words, limit) })
}

func (m methods) Find(words string, limit uint32) (notesapi.Found, *dbus.Error) {
	return answer(func(ctx context.Context) (notesapi.Found, error) { return m.s.Find(ctx, words, limit) })
}

func (m methods) Folders() ([]notesapi.Folder, *dbus.Error) { return answer(m.s.Folders) }

func (m methods) Tags() ([]notesapi.Tag, *dbus.Error) { return answer(m.s.Tags) }

func (m methods) Entry(id notesapi.ID) (notesapi.Entry, *dbus.Error) {
	return answer(func(ctx context.Context) (notesapi.Entry, error) { return m.s.Entry(ctx, id) })
}

func (m methods) Linked(to notesapi.Link) ([]notesapi.Entry, *dbus.Error) {
	return answer(func(ctx context.Context) ([]notesapi.Entry, error) { return m.s.Linked(ctx, to) })
}

func (m methods) LinksTo(id notesapi.ID, limit uint32) ([]notesapi.Entry, *dbus.Error) {
	return answer(func(ctx context.Context) ([]notesapi.Entry, error) { return m.s.LinksTo(ctx, id, limit) })
}

func (m methods) Read(id notesapi.ID) ([]byte, *dbus.Error) {
	return answer(func(ctx context.Context) ([]byte, error) { return m.s.Read(ctx, id) })
}

func (m methods) Create(folder string, text []byte) (notesapi.Created, *dbus.Error) {
	return answer(func(ctx context.Context) (notesapi.Created, error) { return m.s.Create(ctx, folder, text) })
}

func (m methods) Write(id notesapi.ID, from, to []byte) (notesapi.Written, *dbus.Error) {
	return answer(func(ctx context.Context) (notesapi.Written, error) { return m.s.Write(ctx, id, from, to) })
}

func (m methods) Attach(id notesapi.ID, name string, data []byte) (string, *dbus.Error) {
	return answer(func(ctx context.Context) (string, error) { return m.s.Attach(ctx, id, name, data) })
}

func (m methods) Delete(ids []notesapi.ID) (notesapi.Token, *dbus.Error) {
	return answer(func(ctx context.Context) (notesapi.Token, error) { return m.s.Delete(ctx, ids) })
}

func (m methods) Move(ids []notesapi.ID, folder string) (notesapi.Moved, *dbus.Error) {
	return answer(func(ctx context.Context) (notesapi.Moved, error) { return m.s.Move(ctx, ids, folder) })
}

func (m methods) CreateFolder(folder string) (notesapi.Token, *dbus.Error) {
	return answer(func(ctx context.Context) (notesapi.Token, error) { return m.s.CreateFolder(ctx, folder) })
}

func (m methods) RenameFolder(from, to string) (notesapi.Token, *dbus.Error) {
	return answer(func(ctx context.Context) (notesapi.Token, error) { return m.s.RenameFolder(ctx, from, to) })
}

func (m methods) DeleteFolder(folder string) (notesapi.Token, *dbus.Error) {
	return answer(func(ctx context.Context) (notesapi.Token, error) { return m.s.DeleteFolder(ctx, folder) })
}

func (m methods) Pin(ids []notesapi.ID, pinned bool) (notesapi.Token, *dbus.Error) {
	return answer(func(ctx context.Context) (notesapi.Token, error) { return m.s.Pin(ctx, ids, pinned) })
}

func (m methods) SetIcon(id notesapi.ID, icon string) (notesapi.Token, *dbus.Error) {
	return answer(func(ctx context.Context) (notesapi.Token, error) { return m.s.SetIcon(ctx, id, icon) })
}

func (m methods) Versions(id notesapi.ID) ([]notesapi.Version, *dbus.Error) {
	return answer(func(ctx context.Context) ([]notesapi.Version, error) { return m.s.Versions(ctx, id) })
}

func (m methods) VersionText(id notesapi.ID, version int64) ([]byte, *dbus.Error) {
	return answer(func(ctx context.Context) ([]byte, error) { return m.s.VersionText(ctx, id, version) })
}

func (m methods) Restore(id notesapi.ID, version int64) (notesapi.Token, *dbus.Error) {
	return answer(func(ctx context.Context) (notesapi.Token, error) { return m.s.Restore(ctx, id, version) })
}

func (m methods) Undo(t notesapi.Token) (notesapi.Token, *dbus.Error) {
	return answer(func(ctx context.Context) (notesapi.Token, error) { return m.s.Undo(ctx, t) })
}
