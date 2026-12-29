package folder

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/notes/notesapi"
)

// FolderPath is where a folder of the notes is, one that is there and is not
// that of all notes.
func (f Folder) FolderPath(folder string) (string, error) {
	if folder == "" {
		return "", fmt.Errorf("%q: %w", folder, notesapi.ErrNoSuchFolder)
	}
	return f.within(folder)
}

// CreateFolder makes a folder in one that is there.
func (f Folder) CreateFolder(folder string) error {
	at, err := f.vacantFolder(folder)
	if err == nil {
		err = refused(os.Mkdir(at, dirPerm))
	}
	if err != nil {
		return fmt.Errorf("make the folder %q: %w", folder, err)
	}
	return nil
}

// RenameFolder gives a folder, and all that is in it, another path in a folder
// that is there.
func (f Folder) RenameFolder(from, to string) error {
	at, err := f.FolderPath(from)
	if err != nil {
		return fmt.Errorf("rename the folder: %w", err)
	}
	if to == from {
		return nil
	}
	there, err := f.vacantFolder(to)
	switch {
	case err != nil:
	case strings.HasPrefix(to, from+"/"):
		err = notesapi.ErrFolderInItself
	default:
		err = refused(atomicfile.RenameNew(at, there))
	}
	if err != nil {
		return fmt.Errorf("rename the folder %q to %q: %w", from, to, err)
	}
	return nil
}

// vacantFolder is where a folder would be that can be named so.
func (f Folder) vacantFolder(folder string) (string, error) {
	switch {
	case !utf8.ValidString(folder), strings.ContainsRune(folder, 0), folder == ".", path.Clean(folder) != folder, !filepath.IsLocal(folder):
		return "", notesapi.ErrNotAFolder
	case slices.ContainsFunc(strings.Split(folder, "/"), hidden):
		return "", notesapi.ErrHiddenFolder
	}
	parent, name := path.Split(folder)
	in, err := f.within(strings.TrimSuffix(parent, "/"))
	return filepath.Join(in, name), err
}

// refused is why the file system would not have a folder of a name, as the
// notes tell it.
func refused(err error) error {
	for _, r := range []struct{ why, is error }{
		{fs.ErrExist, notesapi.ErrFolderExists},
		{syscall.ENAMETOOLONG, notesapi.ErrNameTooLong},
		{syscall.EINVAL, notesapi.ErrNotAFolder},
		{syscall.EILSEQ, notesapi.ErrNotAFolder},
		{fs.ErrNotExist, notesapi.ErrNoSuchFolder},
	} {
		if errors.Is(err, r.why) {
			return r.is
		}
	}
	return err
}
