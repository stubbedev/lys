// Package notesapi is dev.stubbe.lys.Notes1, the notes of the session as
// lys-notes serves them, and the client every program that shows or changes
// one asks through.
package notesapi

import (
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/lib/shellbus"
)

const (
	Program = "lys-notes"

	Interface = "dev.stubbe.lys.Notes1"
)

var ServiceAddress = dbusx.Address{Name: Interface, Path: shellbus.NotesPath, Interface: Interface, Activatable: true}

const errorPrefix = Interface + ".Error."

var (
	ErrNoSuchNote = dbusx.NewNamedError(errorPrefix+"NoSuchNote", "no such note")
	// ErrNotANote is a name that no note can have.
	ErrNotANote = dbusx.NewNamedError(errorPrefix+"NotANote", "not the name of a note")
	// ErrNoSuchFolder is a folder that is not there, or out of reach.
	ErrNoSuchFolder = dbusx.NewNamedError(errorPrefix+"NoSuchFolder", "no such folder")
	// ErrNotAFolder is a name that no folder of notes can have.
	ErrNotAFolder = dbusx.NewNamedError(errorPrefix+"NotAFolder", "not a name for a folder")
	// ErrHiddenFolder is a name that starts with a dot, whose notes would not be
	// seen.
	ErrHiddenFolder = dbusx.NewNamedError(errorPrefix+"HiddenFolder", "a name that starts with a dot is of a hidden folder")
	ErrNameTooLong  = dbusx.NewNamedError(errorPrefix+"NameTooLong", "the name is too long")
	ErrFolderExists = dbusx.NewNamedError(errorPrefix+"FolderExists", "there is one of that name already")
	// ErrFolderInItself is a folder that was to go into one that is in it, or that
	// it is in.
	ErrFolderInItself = dbusx.NewNamedError(errorPrefix+"FolderInItself", "a folder cannot be in itself")
	// ErrPictureThere is a picture of a note that was to go where another one of
	// that name is.
	ErrPictureThere = dbusx.NewNamedError(errorPrefix+"PictureThere", "there is another picture of that name")
	// ErrFilesThere is a folder that was to take the notes, and has a file that is
	// called as one of them is.
	ErrFilesThere = dbusx.NewNamedError(errorPrefix+"FilesThere", "there is a file of that name in the folder")
	// ErrNotWritable is a folder whose files the user cannot change.
	ErrNotWritable = dbusx.NewNamedError(errorPrefix+"NotWritable", "the folder cannot be written")
	ErrNoRoom      = dbusx.NewNamedError(errorPrefix+"NoRoom", "there is too little room")
	// ErrNotKept is a choice of a folder that the settings do not take.
	ErrNotKept = dbusx.NewNamedError(errorPrefix+"NotKept", "the settings cannot be written")
	// ErrFolderGiven is another folder chosen for notes that are kept in the one
	// lys-notes was started with.
	ErrFolderGiven = dbusx.NewNamedError(errorPrefix+"FolderGiven", "the folder of the notes was given as lys-notes was started")
	ErrTooLarge    = dbusx.NewNamedError(errorPrefix+"TooLarge", "too large for a note")
	// ErrNoSuchVersion is a version that is not kept any more.
	ErrNoSuchVersion = dbusx.NewNamedError(errorPrefix+"NoSuchVersion", "no such version")
	// ErrNoUndo is a Token that undoes nothing any more.
	ErrNoUndo = dbusx.NewNamedError(errorPrefix+"NoUndo", "nothing to undo")
)

// Token undoes one change, once. The change it undoes by has one of its own,
// which is how it is done again.
type Token string

// ID names a note: the path of its file in the folder of the notes, its parts
// parted by a slash.
type ID string

// Extension is what a new note's file ends in; another program's may end in any
// of extensions, in any case.
const Extension = ".md"

var extensions = []string{Extension, ".markdown"}

// HasExtension reports the name of a file that ends as those of notes do.
func HasExtension(name string) bool {
	return slices.Contains(extensions, strings.ToLower(path.Ext(name)))
}

// Folder is the folder the note is in, "" for that of all notes.
func (id ID) Folder() string {
	if dir := path.Dir(string(id)); dir != "." {
		return dir
	}
	return ""
}

// Address is the address by which a note in folder links to this one, for Beside
// to read.
func (id ID) Address(folder string) string {
	up, down := strings.Split(folder, "/"), strings.Split(string(id), "/")
	if folder == "" {
		up = nil
	}
	for len(up) > 0 && len(down) > 1 && up[0] == down[0] {
		up, down = up[1:], down[1:]
	}
	return strings.Repeat("../", len(up)) + link.Escape(strings.Join(down, "/"))
}

// Link is what a note is linked to by: the ID it had then, and what it is known
// by where no note has that, its file's name or a title.
type Link struct {
	ID   ID     `dbus:"id"`
	Name string `dbus:"name"`
}

// LinkTo is a link to the note at id.
func LinkTo(id ID) Link { return Link{ID: id, Name: known(id.Stem())} }

// LinkNamed is a link to the note called name.
func LinkNamed(name string) Link {
	id := name
	if !HasExtension(id) {
		id += Extension
	}
	return Link{ID: ID(id), Name: known(name)}
}

// Names are those links may know a note by.
func (e Entry) Names() []string {
	names := []string{known(e.ID.Stem())}
	if title := known(e.Title); title != "" && title != names[0] {
		names = append(names, title)
	}
	return names
}

// Stem is what the note's file is called without its ending, "" for no note.
func (id ID) Stem() string {
	if id == "" {
		return ""
	}
	base := path.Base(string(id))
	return strings.TrimSuffix(base, path.Ext(base))
}

// known is name as notes are told apart by it: in small letters, one space
// between its words.
func known(name string) string { return strings.ToLower(strings.Join(strings.Fields(name), " ")) }

// Beside is the file a note means by the address of a picture, from the folder
// of the notes on; false for one that is not in it, such as one on the web.
func (id ID) Beside(address string) (string, bool) {
	name, err := url.PathUnescape(address)
	at := path.Join(id.Folder(), name)
	return at, err == nil && name != "" && !path.IsAbs(name) && !strings.Contains(address, ":") && filepath.IsLocal(at)
}

// Entry is a note as a list shows it.
type Entry struct {
	ID ID `dbus:"id"`
	// Path is where its file is.
	Path string `dbus:"path"`
	// Title is its first line with text, or what its front matter calls it, ""
	// for a note without any.
	Title string `dbus:"title"`
	// Excerpt is the beginning of what follows the title, line by
	// line.
	Excerpt string `dbus:"excerpt"`
	// Picture is its first picture as the note names it, "" for none.
	Picture string `dbus:"picture"`
	// Tags are in small letters and sorted.
	Tags   []string `dbus:"tags"`
	Pinned bool     `dbus:"pinned"`
	// Icon is an emoji or the name of a symbolic icon, "" for none.
	Icon string `dbus:"icon"`
	// Modified is when its file last changed, in nanoseconds since 1970.
	Modified int64 `dbus:"modified"`
}

// Place is where the note is in a list.
func (e Entry) Place() Place { return Place{Modified: e.Modified, ID: e.ID} }

// Place is a place in a list of notes, right after a note. The zero Place is
// its beginning.
type Place struct {
	Modified int64 `dbus:"modified"`
	ID       ID    `dbus:"id"`
}

// Kind is which notes a View has.
type Kind string

const (
	All    Kind = "all"
	Pinned Kind = "pinned"
	// Within is the notes right in the folder a View names.
	Within Kind = "within"
	Tagged Kind = "tagged"
)

// View is a list of notes, the last changed first.
type View struct {
	Kind Kind `dbus:"kind"`
	// Name is a folder or a tag.
	Name string `dbus:"name"`
	// Since leaves out what last changed before it, in nanoseconds since 1970.
	Since int64 `dbus:"since"`
}

// MaxEntries is how many notes one list holds at most.
const MaxEntries = 1000

// Folder is a folder of notes and how many are right in it.
type Folder struct {
	Path  string `dbus:"path"`
	Notes int64  `dbus:"notes"`
}

// Tag is a tag and how many notes have it.
type Tag struct {
	Name  string `dbus:"name"`
	Notes int64  `dbus:"notes"`
}

// Version is a note as it once was.
type Version struct {
	ID int64 `dbus:"id"`
	// Written is when it became so, and At when it stopped being so, in
	// nanoseconds since 1970.
	Written int64  `dbus:"written"`
	At      int64  `dbus:"at"`
	Bytes   uint64 `dbus:"bytes"`
	// Changed is how many words came, went or became others since the version
	// before, none for the first.
	Changed int64 `dbus:"changed"`
}
