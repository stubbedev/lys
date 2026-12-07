// Package archive reads, extracts and creates archives in pure Go: zip,
// tar, 7z and the compressed streams around a tar or a single file,
// each told apart by its content, never by its name alone. Extraction
// streams every entry to disk without holding the archive or an entry
// in memory, and refuses what would write outside its target, link out
// of it or fill its disk.
package archive

import (
	"errors"
	"fmt"
	"io/fs"
	"time"
)

// The errors this package returns unwrap to one of these. An error
// about one entry is an [*EntryError] naming it.
var (
	// ErrUnsupported is a format or a method lys does not read.
	ErrUnsupported = errors.New("archive: unsupported")
	// ErrCorrupt is an archive that is truncated or does not parse,
	// or an entry whose contents fail their checksum.
	ErrCorrupt = errors.New("archive: corrupt")
	// ErrUnsafePath is an entry whose name leads outside the target:
	// absolute, climbing with "..", or through a link.
	ErrUnsafePath = errors.New("archive: an entry outside the target")
	// ErrUnsafeLink is a symbolic or hard link leading outside the
	// target.
	ErrUnsafeLink = errors.New("archive: a link outside the target")
	// ErrNoSpace is an archive unpacking to more than the target's
	// free space.
	ErrNoSpace = errors.New("archive: unpacks past the free space")
	// ErrBomb is an archive unpacking to more than [Limits] allow for
	// its size, or holding more entries than they allow.
	ErrBomb = errors.New("archive: unpacks past its limits")
	// ErrDuplicate is an entry whose name an earlier one took, where
	// the later cannot replace the earlier.
	ErrDuplicate = errors.New("archive: an entry named twice")
	// ErrEncrypted is an encrypted archive or entry read without a
	// password.
	ErrEncrypted = errors.New("archive: encrypted")
	// ErrPassword is a password that does not decrypt the archive.
	ErrPassword = errors.New("archive: wrong password")
	// ErrMissingVolume is a volume of a multi-volume archive not found
	// beside the others.
	ErrMissingVolume = errors.New("archive: a volume is missing")
)

// EntryError is an error about one entry, which Name names.
type EntryError struct {
	Name string
	Err  error
}

func (e *EntryError) Error() string { return fmt.Sprintf("archive: %s: %v", e.Name, e.Err) }

func (e *EntryError) Unwrap() error { return e.Err }

// entryError is err about the entry name, unless err already names one.
func entryError(name string, err error) error {
	if ee, ok := errors.AsType[*EntryError](err); ok && ee != nil {
		return err
	}
	return &EntryError{Name: name, Err: err}
}

// corrupt is err from reading an archive, as ErrCorrupt, unless it
// already is one of this package's errors.
func corrupt(err error) error {
	for _, known := range []error{ErrCorrupt, ErrUnsupported, ErrUnsafePath, ErrUnsafeLink, ErrNoSpace, ErrBomb, ErrDuplicate, ErrEncrypted, ErrPassword, ErrMissingVolume} {
		if errors.Is(err, known) {
			return err
		}
	}
	return fmt.Errorf("%w: %w", ErrCorrupt, err)
}

// EntryKind is what an entry is.
type EntryKind uint8

const (
	// File is a regular file.
	File EntryKind = iota + 1
	// Dir is a folder.
	Dir
	// Symlink is a symbolic link to Entry.Link.
	Symlink
	// Hardlink is another name for the earlier entry Entry.Link.
	Hardlink
)

// Entry is one thing an archive holds: its name, slash-separated, as
// the archive gives it, what it is, its size, its permission bits and
// when it was modified (zero when the archive does not say), and what a
// link leads to.
type Entry struct {
	Name     string
	Kind     EntryKind
	Size     int64
	Mode     fs.FileMode
	Modified time.Time
	Link     string
}
