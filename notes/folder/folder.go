// Package folder keeps notes as Markdown files in a folder that other
// programs may write to as well: what they write is never lost, and a file is
// never changed but by the edit that was made to it.
package folder

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/dirwatch"
	"github.com/stubbedev/lys/lib/filestamp"
	"github.com/stubbedev/lys/lib/nametime"
	"github.com/stubbedev/lys/notes/notesapi"
)

const (
	filePerm = 0o600
	dirPerm  = 0o700
	// maxNote is the largest file that is read.
	maxNote = 16 << 20
)

// Folder is a folder of notes and the folders in it.
type Folder struct{ dir string }

// Open is the folder at dir, which is there.
func Open(dir string) (Folder, error) {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return Folder{}, fmt.Errorf("open the folder of the notes: %w", err)
	}
	info, err := os.Stat(real)
	if err != nil {
		return Folder{}, fmt.Errorf("open the folder of the notes: %w", err)
	}
	if !info.IsDir() {
		return Folder{}, fmt.Errorf("open the folder of the notes: %s is no folder", dir)
	}
	return Folder{dir: real}, nil
}

// Make is Open for a folder that is made where there is none.
func Make(dir string) (Folder, error) {
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return Folder{}, fmt.Errorf("make the folder of the notes: %w", err)
	}
	return Open(dir)
}

func hidden(name string) bool { return strings.HasPrefix(name, ".") }

// isNote reports a file that is a note by its name, one the bus can carry.
func isNote(name string) bool {
	return !hidden(name) && utf8.ValidString(name) && notesapi.HasExtension(name)
}

// local reports a path of names in the folder, none of them hidden.
func local(name string) bool {
	return path.Clean(name) == name && filepath.IsLocal(name) && !slices.ContainsFunc(strings.Split(name, "/"), hidden)
}

// Path is where the file of a note is.
func (f Folder) Path(id notesapi.ID) string { return filepath.Join(f.dir, string(id)) }

// file is Path for a note that may be asked for: one of the folder, which a
// link in it does not lead out of.
func (f Folder) file(id notesapi.ID) (string, error) {
	if !local(string(id)) || !isNote(path.Base(string(id))) {
		return "", fmt.Errorf("%q: %w", id, notesapi.ErrNotANote)
	}
	in, err := f.within(id.Folder())
	if errors.Is(err, notesapi.ErrNoSuchFolder) {
		return "", fmt.Errorf("%s: %w", id, notesapi.ErrNoSuchNote)
	}
	if err != nil {
		return "", err
	}
	return filepath.Join(in, path.Base(string(id))), nil
}

// within is where a folder of the notes is.
func (f Folder) within(folder string) (string, error) {
	if folder == "" {
		return f.dir, nil
	}
	at := filepath.Join(f.dir, folder)
	real, err := filepath.EvalSymlinks(at)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) || err == nil && real != at || !local(folder) {
		return "", fmt.Errorf("%q: %w", folder, notesapi.ErrNoSuchFolder)
	}
	if err != nil {
		return "", fmt.Errorf("the folder %s: %w", folder, err)
	}
	is, err := os.Lstat(at)
	if err != nil {
		return "", fmt.Errorf("the folder %s: %w", folder, err)
	}
	if !is.IsDir() {
		return "", fmt.Errorf("%q: %w", folder, notesapi.ErrNoSuchFolder)
	}
	return at, nil
}

// File is a note's file as Scan finds it.
type File struct {
	Stamp    string
	Modified time.Time
}

// Listing is what is in the folder.
type Listing struct {
	Files map[notesapi.ID]File
	// Folders are the folders in it, sorted.
	Folders []string
	// Unread is why some of it could not be looked at, nil for nothing.
	Unread error
}

// Scan lists the folder. A link to a file is a note, one to a folder is not
// gone into.
func (f Folder) Scan(ctx context.Context) (Listing, error) {
	out := Listing{Files: map[notesapi.ID]File{}}
	err := filepath.WalkDir(f.dir, func(at string, entry fs.DirEntry, err error) error {
		if at == f.dir {
			return err
		}
		if canceled := ctx.Err(); canceled != nil {
			return canceled
		}
		if hidden(entry.Name()) || !utf8.ValidString(entry.Name()) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		name, relErr := filepath.Rel(f.dir, at)
		if relErr != nil {
			return relErr
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			out.Unread = errors.Join(out.Unread, err)
			return nil
		}
		if entry.IsDir() {
			out.Folders = append(out.Folders, name)
			return nil
		}
		if !isNote(entry.Name()) {
			return nil
		}
		info, err := os.Stat(at)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			out.Unread = errors.Join(out.Unread, err)
		case info.Mode().IsRegular():
			out.Files[notesapi.ID(name)] = fileOf(info)
		}
		return nil
	})
	if err != nil {
		return Listing{}, fmt.Errorf("list the notes: %w", err)
	}
	slices.Sort(out.Folders)
	return out, nil
}

// Look is Scan of some notes alone, false where one of them is not a file that
// can be looked at.
func (f Folder) Look(ids []notesapi.ID) (map[notesapi.ID]File, bool) {
	out := make(map[notesapi.ID]File, len(ids))
	for _, id := range ids {
		info, err := os.Stat(f.Path(id))
		if err != nil || !info.Mode().IsRegular() {
			return nil, false
		}
		out[id] = fileOf(info)
	}
	return out, true
}

func fileOf(info fs.FileInfo) File {
	return File{Stamp: filestamp.Of(info), Modified: info.ModTime()}
}

// Watch calls changed once it watches the folder, and after notes or folders
// of it changed, until ctx ends. ids are the notes where only those were
// written, and none where all of the folder is to be looked at.
func (f Folder) Watch(ctx context.Context, changed func(ids []notesapi.ID)) error {
	watched := dirwatch.Folder{
		Dir: f.dir, Patterns: []string{"**"}, Excluded: []string{"**/.*", "**/.*/**"},
		Concerns: func(e fsd.Event) bool { return e.IsDir || isNote(filepath.Base(e.Path)) },
	}
	tell := func(files []string) {
		ids := make([]notesapi.ID, len(files))
		for i, name := range files {
			ids[i] = notesapi.ID(name)
		}
		changed(ids)
	}
	if err := dirwatch.Watch(ctx, watched, tell); err != nil {
		return fmt.Errorf("the notes: %w", err)
	}
	return nil
}

// Read is the text of a note, byte for byte.
func (f Folder) Read(id notesapi.ID) ([]byte, error) {
	at, err := f.file(id)
	if err != nil {
		return nil, fmt.Errorf("read the note: %w", err)
	}
	text, _, err := read(id, at)
	return text, err
}

// read is what the file of a note holds, and since when.
func read(id notesapi.ID, at string) ([]byte, time.Time, error) {
	file, err := os.Open(at) //nolint:gosec // a file of the user's own folder of notes
	if errors.Is(err, fs.ErrNotExist) {
		return nil, time.Time{}, fmt.Errorf("read the note %s: %w", id, notesapi.ErrNoSuchNote)
	}
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("read the note: %w", err)
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("read the note: %w", err)
	}
	text, err := io.ReadAll(io.LimitReader(file, maxNote+1))
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("read the note: %w", err)
	}
	if err := fits(id, text); err != nil {
		return nil, time.Time{}, err
	}
	return text, info.ModTime(), nil
}

func fits(id notesapi.ID, text []byte) error {
	if len(text) > maxNote {
		return fmt.Errorf("the note %s: %w", id, notesapi.ErrTooLarge)
	}
	return nil
}

// Create makes a note of text in a folder of the notes, named by when it is
// made.
func (f Folder) Create(folder string, text []byte, now time.Time) (notesapi.ID, error) {
	return f.create(folder, now.UTC().Format(nametime.Layout), notesapi.Extension, text)
}

// create makes a file in folder called stem, or that and the first number that
// is free.
func (f Folder) create(folder, stem, ext string, text []byte) (notesapi.ID, error) {
	id := notesapi.ID(path.Join(folder, stem+ext))
	if err := fits(id, text); err != nil {
		return "", err
	}
	in, err := f.within(folder)
	if err != nil {
		return "", err
	}
	name, err := vacant(stem, ext, func(name string) error { return atomicfile.CreateFile(filepath.Join(in, name), text, filePerm) })
	if err != nil {
		return "", fmt.Errorf("make the file of a note: %w", err)
	}
	return notesapi.ID(path.Join(folder, name)), nil
}

// vacant is the first name of stem, stem-1 and so on that take does not find
// taken.
func vacant(stem, ext string, take func(name string) error) (string, error) {
	for n := 0; ; n++ {
		name := stem + ext
		if n > 0 {
			name = stem + "-" + strconv.Itoa(n) + ext
		}
		if err := take(name); !errors.Is(err, fs.ErrExist) {
			return name, err
		}
	}
}

// Written is what became of an edit.
type Written struct {
	// ID is the note that has the edit, and Text what it holds now: more than
	// the edit where another was merged.
	ID   notesapi.ID
	Text []byte
	// Was is what ID held before, nil for a file that was made, and Since when it
	// was written.
	Was   []byte
	Since time.Time
	// Beside is the note that keeps the edit of somebody else that could not
	// be merged, "" for none: ID is then a new one.
	Beside notesapi.ID
}

// maxTries is how often a file that is written all the time is tried.
const maxTries = 16

// Write makes the edit from one text to another in a note. One that was
// changed elsewhere since it read from has both edits, and where they are of
// the same lines the note keeps the other's, and ours becomes a note beside
// it. One that is gone is made again: an edit is never lost.
func (f Folder) Write(id notesapi.ID, from, to []byte) (Written, error) {
	if err := fits(id, to); err != nil {
		return Written{}, err
	}
	at, err := f.file(id)
	if errors.Is(err, notesapi.ErrNoSuchNote) && string(from) != string(to) {
		if err := f.haveFolder(id.Folder()); err != nil {
			return Written{}, fmt.Errorf("write the note %s: %w", id, err)
		}
		at, err = f.file(id)
	}
	if err != nil {
		return Written{}, fmt.Errorf("write the note: %w", err)
	}
	if real, err := filepath.EvalSymlinks(at); err == nil {
		at = real
	}
	for range maxTries {
		is, since, err := read(id, at)
		if errors.Is(err, notesapi.ErrNoSuchNote) && string(from) != string(to) {
			err := atomicfile.CreateFile(at, to, filePerm)
			if errors.Is(err, fs.ErrExist) {
				continue
			}
			if err != nil {
				return Written{}, fmt.Errorf("write the note %s: %w", id, err)
			}
			return Written{ID: id, Text: to}, nil
		}
		if err != nil {
			return Written{}, err
		}
		merged, ok := diff.Merge(string(from), string(is), string(to))
		if !ok {
			stem, ext := parts(id)
			beside, err := f.create(id.Folder(), stem, ext, to)
			return Written{ID: beside, Text: to, Beside: id}, err
		}
		if merged == string(is) {
			return Written{ID: id, Text: is, Was: is, Since: since}, nil
		}
		if err := fits(id, []byte(merged)); err != nil {
			return Written{}, err
		}
		replaced, err := atomicfile.ReplaceFile(at, is, []byte(merged))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return Written{}, fmt.Errorf("write the note %s: %w", id, err)
		}
		if replaced {
			return Written{ID: id, Text: []byte(merged), Was: is, Since: since}, nil
		}
	}
	return Written{}, fmt.Errorf("write the note %s: another program keeps writing it", id)
}

// haveFolder makes a folder of the notes, and those it is in, where they are
// not there. It never makes the one of all notes, whose disk may be away.
func (f Folder) haveFolder(folder string) error {
	at := f.dir
	for part := range strings.SplitSeq(folder, "/") {
		at = filepath.Join(at, part)
		if err := os.Mkdir(at, dirPerm); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	return nil
}

// Move gives a note another name, in this or another folder, or that and the
// first number that is free where another has it. The pictures it shows go to
// the other folder with it, and what it took is for Leave.
func (f Folder) Move(id, to notesapi.ID) (notesapi.ID, Taken, error) {
	at, err := f.file(id)
	if err != nil {
		return "", nil, fmt.Errorf("move the note: %w", err)
	}
	if id == to {
		_, err := os.Lstat(at)
		if errors.Is(err, fs.ErrNotExist) {
			err = notesapi.ErrNoSuchNote
		}
		return id, nil, err
	}
	stem, ext := parts(to)
	if !isNote(stem + ext) {
		return "", nil, fmt.Errorf("move the note %s to %q: %w", id, to, notesapi.ErrNotANote)
	}
	in, err := f.within(to.Folder())
	if err != nil {
		return "", nil, fmt.Errorf("move the note %s: %w", id, err)
	}
	taken, err := f.takeAlong(id, to)
	if err != nil {
		return "", nil, fmt.Errorf("move the note %s: %w", id, err)
	}
	name, err := vacant(stem, ext, func(name string) error { return atomicfile.RenameNew(at, filepath.Join(in, name)) })
	if errors.Is(err, fs.ErrNotExist) {
		err = notesapi.ErrNoSuchNote
	}
	if err != nil {
		return "", nil, errors.Join(fmt.Errorf("move the note %s: %w", id, err), taken.back())
	}
	now := notesapi.ID(path.Join(to.Folder(), name))
	for i := range taken {
		taken[i].by = now
	}
	return now, taken, nil
}

// parts are the name of a note's file and what it ends in.
func parts(id notesapi.ID) (stem, ext string) {
	base := path.Base(string(id))
	ext = path.Ext(base)
	return strings.TrimSuffix(base, ext), ext
}
