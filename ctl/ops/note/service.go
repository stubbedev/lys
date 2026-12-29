package note

import (
	"context"
	"errors"
	"iter"
	"path/filepath"
	"slices"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/distinct"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/notes/notesapi"
)

// keeper is what the operations need of the notes.
type keeper interface {
	Home(ctx context.Context) (string, error)
	List(ctx context.Context, v notesapi.View, after notesapi.Place, limit uint32) ([]notesapi.Entry, error)
	Search(ctx context.Context, words string, limit uint32) ([]notesapi.Entry, error)
	Entry(ctx context.Context, id notesapi.ID) (notesapi.Entry, error)
	Read(ctx context.Context, id notesapi.ID) ([]byte, error)
	Create(ctx context.Context, folder string, text []byte) (notesapi.Created, error)
	Write(ctx context.Context, id notesapi.ID, from, to []byte) (notesapi.Written, error)
	Delete(ctx context.Context, ids []notesapi.ID) (notesapi.Token, error)
	Move(ctx context.Context, ids []notesapi.ID, folder string) (notesapi.Moved, error)
	Folders(ctx context.Context) ([]notesapi.Folder, error)
	CreateFolder(ctx context.Context, folder string) (notesapi.Token, error)
	RenameFolder(ctx context.Context, from, to string) (notesapi.Token, error)
	DeleteFolder(ctx context.Context, folder string) (notesapi.Token, error)
	Pin(ctx context.Context, ids []notesapi.ID, pinned bool) (notesapi.Token, error)
	Versions(ctx context.Context, id notesapi.ID) ([]notesapi.Version, error)
	VersionText(ctx context.Context, id notesapi.ID, version int64) ([]byte, error)
	Restore(ctx context.Context, id notesapi.ID, version int64) (notesapi.Token, error)
	Changes(ctx context.Context) (<-chan struct{}, func() error, error)
}

func onNotes1(c *dial.Connections) op.Service[keeper] {
	return dial.Session(c, dial.Identity{Name: locale.Key("note-service"), Provider: notesapi.Program}, func(conn *dbus.Conn) keeper { return notesapi.NewClient(conn) })
}

// follow is the notes, now and whenever they are others, until ctx ends.
func follow(ctx context.Context, k keeper) iter.Seq2[[]Note, error] {
	return distinct.Of(lists(ctx, k), func(notes []Note) []Note { return notes })
}

func lists(ctx context.Context, k keeper) iter.Seq2[[]Note, error] {
	return func(yield func([]Note, error) bool) {
		changes, stop, err := k.Changes(ctx)
		if err != nil {
			yield(nil, err)
			return
		}
		defer func() { _ = stop() }()
		for {
			notes, err := describeAll(k.List(ctx, notesapi.View{Kind: notesapi.All}, notesapi.Place{}, notesapi.MaxEntries))
			if ctx.Err() != nil || !yield(notes, err) || err != nil {
				return
			}
			if _, more := <-changes; !more {
				return
			}
		}
	}
}

// limited is the notes whose files are within the limits. What changes a note
// is only given what was found here.
type limited struct {
	keeper

	limits op.Limits
}

func (l limited) within(entries []notesapi.Entry, err error) ([]notesapi.Entry, error) {
	return slices.DeleteFunc(entries, func(e notesapi.Entry) bool { return !l.limits(op.Path, e.Path) }), err
}

func (l limited) List(ctx context.Context, v notesapi.View, after notesapi.Place, limit uint32) ([]notesapi.Entry, error) {
	return l.within(l.keeper.List(ctx, v, after, limit))
}

func (l limited) Search(ctx context.Context, words string, limit uint32) ([]notesapi.Entry, error) {
	return l.within(l.keeper.Search(ctx, words, limit))
}

func (l limited) Entry(ctx context.Context, id notesapi.ID) (notesapi.Entry, error) {
	e, err := l.keeper.Entry(ctx, id)
	if err == nil && !l.limits(op.Path, e.Path) {
		return notesapi.Entry{}, notesapi.ErrNoSuchNote
	}
	return e, err
}

// into fails for a folder of notes past the limits.
func (l limited) into(ctx context.Context, folder string) error {
	home, err := l.Home(ctx)
	if err != nil {
		return err
	}
	return l.limits.Require(op.Path, filepath.Join(home, folder))
}

func (l limited) Folders(ctx context.Context) ([]notesapi.Folder, error) {
	home, err := l.Home(ctx)
	if err != nil {
		return nil, err
	}
	all, err := l.keeper.Folders(ctx)
	return slices.DeleteFunc(all, func(f notesapi.Folder) bool { return !l.limits(op.Path, filepath.Join(home, f.Path)) }), err
}

func (l limited) CreateFolder(ctx context.Context, folder string) (notesapi.Token, error) {
	if err := l.into(ctx, folder); err != nil {
		return "", err
	}
	return l.keeper.CreateFolder(ctx, folder)
}

func (l limited) RenameFolder(ctx context.Context, from, to string) (notesapi.Token, error) {
	if err := errors.Join(l.into(ctx, from), l.into(ctx, to)); err != nil {
		return "", err
	}
	return l.keeper.RenameFolder(ctx, from, to)
}

func (l limited) DeleteFolder(ctx context.Context, folder string) (notesapi.Token, error) {
	if err := l.into(ctx, folder); err != nil {
		return "", err
	}
	return l.keeper.DeleteFolder(ctx, folder)
}

func (l limited) Create(ctx context.Context, folder string, text []byte) (notesapi.Created, error) {
	if err := l.into(ctx, folder); err != nil {
		return notesapi.Created{}, err
	}
	return l.keeper.Create(ctx, folder, text)
}

func (l limited) Move(ctx context.Context, ids []notesapi.ID, folder string) (notesapi.Moved, error) {
	if err := l.into(ctx, folder); err != nil {
		return notesapi.Moved{}, err
	}
	return l.keeper.Move(ctx, ids, folder)
}
