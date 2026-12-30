package notesapi

import (
	"context"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logutil"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Client asks lys-notes, which the first call starts. The text of a note goes
// both ways byte for byte, UTF-8 or not.
type Client struct {
	conn   *dbus.Conn
	remote dbusx.Remote
}

func NewClient(conn *dbus.Conn) Client {
	return Client{conn: conn, remote: dbusx.NewRemote(conn, ServiceAddress)}
}

func ask[T any](ctx context.Context, c Client, what, method string, args ...any) (T, error) {
	out, err := dbusx.Ask[T](ctx, c.remote, method, args...)
	if err != nil {
		return out, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
}

// Home is the folder of the notes on this computer.
func (c Client) Home(ctx context.Context) (string, error) {
	return ask[string](ctx, c, "find the folder of the notes", "Home")
}

// MoveTimeout is how long the notes may take to move to another disk.
const MoveTimeout = 10 * time.Minute

// MoveHome moves the notes, and all else that is in their folder, to another
// folder that has nothing else of the same names, "" for the usual one. They are
// kept there from then on. It gives where that is. Where it fails all of them are
// where they were.
func (c Client) MoveHome(ctx context.Context, to string) (string, error) {
	return ask[string](ctx, c, "move the notes to another folder", "MoveHome", to)
}

// List is the notes of a view after a place in it, limit of them at most and
// never more than MaxEntries.
func (c Client) List(ctx context.Context, v View, after Place, limit uint32) ([]Entry, error) {
	return ask[[]Entry](ctx, c, "list the notes", "List", v, after, limit)
}

// Search finds notes by the beginnings of the words in them, the ones that are
// more about them first.
func (c Client) Search(ctx context.Context, words string, limit uint32) ([]Entry, error) {
	return ask[[]Entry](ctx, c, "search the notes", "Search", words, limit)
}

// Found is what Find found.
type Found struct {
	Entries []Entry
	// Instead is what was searched for instead of what was typed, "" for
	// nothing else.
	Instead string
}

// Find is Search for what a person types: where that finds too little it takes
// a word that no note has for a mistyped one, and then for a part of others.
func (c Client) Find(ctx context.Context, words string, limit uint32) (Found, error) {
	return ask[Found](ctx, c, "find notes", "Find", words, limit)
}

// Folders are the folders in the folder of the notes, by their paths.
func (c Client) Folders(ctx context.Context) ([]Folder, error) {
	return ask[[]Folder](ctx, c, "read the folders of the notes", "Folders")
}

// Tags are the tags of the notes, by their names.
func (c Client) Tags(ctx context.Context) ([]Tag, error) {
	return ask[[]Tag](ctx, c, "read the tags of the notes", "Tags")
}

// Entry is one note as a list shows it.
func (c Client) Entry(ctx context.Context, id ID) (Entry, error) {
	return ask[Entry](ctx, c, "look a note up", "Entry", id)
}

// Linked are the notes a link may mean, the last changed first: the one that
// has its ID, or else all it knows by its name.
func (c Client) Linked(ctx context.Context, to Link) ([]Entry, error) {
	return ask[[]Entry](ctx, c, "find what a link leads to", "Linked", to)
}

// LinksTo are the notes with a link to one, the last changed first, limit of
// them at most and never more than MaxEntries.
func (c Client) LinksTo(ctx context.Context, id ID, limit uint32) ([]Entry, error) {
	return ask[[]Entry](ctx, c, "find what links to a note", "LinksTo", id, limit)
}

// Read is the text of a note.
func (c Client) Read(ctx context.Context, id ID) ([]byte, error) {
	return ask[[]byte](ctx, c, "read a note", "Read", id)
}

// Created is a note that was made.
type Created struct {
	ID   ID    `dbus:"id"`
	Undo Token `dbus:"undo"`
}

// Create makes a note of text in a folder, "" for that of all notes.
func (c Client) Create(ctx context.Context, folder string, text []byte) (Created, error) {
	return ask[Created](ctx, c, "make a note", "Create", folder, text)
}

// Written is what became of an edit.
type Written struct {
	// ID is the note that has the edit, and Text all it holds now: whoever
	// edits goes on from these.
	ID   ID     `dbus:"id"`
	Text []byte `dbus:"text"`
	// Beside is the note that was to be written, where somebody else had
	// changed the same lines: it keeps theirs, and ID is a new one with ours.
	// It is "" where nothing stood in the way.
	Beside ID `dbus:"beside"`
}

// Write makes the edit from one text to another in a note. What changed there
// since from was read is merged with it, and kept beside it where that cannot
// be. A note that is gone is made again.
func (c Client) Write(ctx context.Context, id ID, from, to []byte) (Written, error) {
	return ask[Written](ctx, c, "write a note", "Write", id, from, to)
}

// Attach keeps a picture beside a note, under the name of a file or that with
// the first number that is free, and gives its address for the note to show it
// by.
func (c Client) Attach(ctx context.Context, id ID, name string, data []byte) (string, error) {
	return ask[string](ctx, c, "keep a picture beside a note", "Attach", id, name, data)
}

// Delete puts notes in the trash.
func (c Client) Delete(ctx context.Context, ids []ID) (Token, error) {
	return ask[Token](ctx, c, "delete notes", "Delete", ids)
}

// Renamed is a note that has another ID.
type Renamed struct {
	From ID `dbus:"from"`
	To   ID `dbus:"to"`
}

// Moved is what notes are called in the folder they were moved to.
type Moved struct {
	Notes []Renamed `dbus:"notes"`
	Undo  Token     `dbus:"undo"`
}

// Move moves notes to a folder, "" for that of all notes, with the pictures
// beside them.
func (c Client) Move(ctx context.Context, ids []ID, folder string) (Moved, error) {
	return ask[Moved](ctx, c, "move notes", "Move", ids, folder)
}

// CreateFolder makes a folder at a path, in one that is there.
func (c Client) CreateFolder(ctx context.Context, folder string) (Token, error) {
	return ask[Token](ctx, c, "make a folder", "CreateFolder", folder)
}

// RenameFolder gives a folder, and the notes in it, another path in a folder
// that is there.
func (c Client) RenameFolder(ctx context.Context, from, to string) (Token, error) {
	return ask[Token](ctx, c, "rename a folder", "RenameFolder", from, to)
}

// DeleteFolder puts a folder in the trash with all that is in it.
func (c Client) DeleteFolder(ctx context.Context, folder string) (Token, error) {
	return ask[Token](ctx, c, "delete a folder", "DeleteFolder", folder)
}

// Pin pins notes, or lets go of them.
func (c Client) Pin(ctx context.Context, ids []ID, pinned bool) (Token, error) {
	return ask[Token](ctx, c, "pin notes", "Pin", ids, pinned)
}

// SetIcon gives a note an icon, an emoji or the name of a symbolic one, or none
// for "".
func (c Client) SetIcon(ctx context.Context, id ID, icon string) (Token, error) {
	return ask[Token](ctx, c, "give a note an icon", "SetIcon", id, icon)
}

// Versions are what a note once held, the last first.
func (c Client) Versions(ctx context.Context, id ID) ([]Version, error) {
	return ask[[]Version](ctx, c, "read the versions of a note", "Versions", id)
}

// VersionText is the text of a version of a note.
func (c Client) VersionText(ctx context.Context, id ID, version int64) ([]byte, error) {
	return ask[[]byte](ctx, c, "read a version of a note", "VersionText", id, version)
}

// Restore has a note hold again what it did in a version. What it holds now is
// kept as one.
func (c Client) Restore(ctx context.Context, id ID, version int64) (Token, error) {
	return ask[Token](ctx, c, "restore a version of a note", "Restore", id, version)
}

// Undo undoes the change of t.
func (c Client) Undo(ctx context.Context, t Token) (Token, error) {
	return ask[Token](ctx, c, "undo a change", "Undo", t)
}

// NotesEvent names the notes that changed, came or went, and those that are
// called otherwise now. It names none where only folders changed, or that which all
// of them are in.
type NotesEvent struct {
	Notes []ID      `dbus:"notes"`
	Moved []Renamed `dbus:"moved"`
}

var NotesChanged = dbusx.NewSignal[NotesEvent](Interface, "NotesChanged")

// Signals are what lys-notes emits.
func Signals() []dbusx.SignalDecl { return []dbusx.SignalDecl{NotesChanged} }

// Changes ticks after every change of the notes, and once lys-notes was started
// again, until ctx or stop ends it.
func (c Client) Changes(ctx context.Context) (<-chan struct{}, func() error, error) {
	return dbusx.Ticks(ctx, c.conn, dbusx.FromOwner(ServiceAddress.Name), watched, func(tick func()) []dbusx.Route {
		return routes(func(NotesEvent) { tick() }, tick)
	})
}

const watched = "the notes"

func routes(changed func(NotesEvent), restarted func()) []dbusx.Route {
	return []dbusx.Route{
		dbusx.On(NotesChanged, ServiceAddress.Path, func(e NotesEvent, _ dbus.Sequence) error { changed(e); return nil }),
		dbusx.OnOwnerChange(ServiceAddress.Name, func(_, owner string, _ dbus.Sequence) error {
			if owner != "" {
				restarted()
			}
			return nil
		}),
	}
}

// Watch calls changed after every change of the notes, and restarted once
// lys-notes was started again and may have missed some, until ctx or stop ends
// it.
func (c Client) Watch(ctx context.Context, changed func(NotesEvent), restarted func()) (stop func() error, err error) {
	watch, err := dbusx.WatchSignals(ctx, c.conn, dbusx.FromOwner(ServiceAddress.Name), logutil.Logged(watched), routes(changed, restarted)...)
	if err != nil {
		return nil, fmt.Errorf("follow the notes: %w", err)
	}
	return watch.Stop, nil
}
