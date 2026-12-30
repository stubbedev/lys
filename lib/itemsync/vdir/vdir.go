// Package vdir is a folder of files as an itemsync.Remote: one file for each
// item, as vdirsyncer and what reads its folders keep calendars and address
// books.
package vdir

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/dirwatch"
	"github.com/stubbedev/lys/lib/filestamp"
	"github.com/stubbedev/lys/lib/itemsync"
)

// Files are the files of a folder that are its items.
type Files struct {
	// Type is the media type of what is in one.
	Type string
	// Extensions are what their names end in, the first that of a new one.
	Extensions []string
}

// Are reports a file by its name.
func (f Files) Are(name string) bool {
	ext := filepath.Ext(name)
	return slices.ContainsFunc(f.Extensions, func(e string) bool { return strings.EqualFold(ext, e) })
}

// Folder is a folder of items, one a file.
type Folder struct {
	dir   string
	files Files
}

// New is the folder dir of files.
func New(dir string, files Files) Folder { return Folder{dir: dir, files: files} }

// What a vdir says of itself, each a file with a line: NameFile what it is
// called.
const (
	NameFile  = "displayname"
	colorFile = "color"
)

// Said is what a folder says of itself: its name, or else the folder's
// own, and its colour, "" for none.
func (f Folder) Said() (name, color string, err error) {
	line := func(file string) (string, error) {
		data, err := os.ReadFile(filepath.Join(f.dir, file)) //nolint:gosec // a file of the folder the user chose
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return strings.TrimSpace(string(data)), err
	}
	name, nameErr := line(NameFile)
	color, colorErr := line(colorFile)
	if err := errors.Join(nameErr, colorErr); err != nil {
		return "", "", fmt.Errorf("the folder %s: %w", f.dir, err)
	}
	if name == "" {
		name = filepath.Base(f.dir)
	}
	return name, color, nil
}

// etag is the version of a file: another once it is written or replaced.
func etag(info fs.FileInfo) itemsync.ETag { return itemsync.ETag(filestamp.Of(info)) }

// Changes implements itemsync.Remote: a folder lists all it has.
func (f Folder) Changes(ctx context.Context, _ itemsync.Token) (itemsync.Changes, error) {
	entries, err := os.ReadDir(f.dir)
	if err != nil {
		return itemsync.Changes{}, fmt.Errorf("read the folder: %w", err)
	}
	out := itemsync.Changes{Complete: true}
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return itemsync.Changes{}, err
		}
		if !e.Type().IsRegular() || !f.files.Are(e.Name()) {
			continue
		}
		info, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return itemsync.Changes{}, fmt.Errorf("read the folder: %w", err)
		}
		out.Changed = append(out.Changed, itemsync.Change{Ref: itemsync.Ref(e.Name()), ETag: etag(info)})
	}
	return out, nil
}

// maxItem is the largest file that is read.
const maxItem = 16 << 20

func (f Folder) read(ref itemsync.Ref) (itemsync.Item, error) {
	path, err := f.path(ref)
	if err != nil {
		return itemsync.Item{}, err
	}
	file, err := os.Open(path) //nolint:gosec // a file of the folder the user chose
	if err != nil {
		return itemsync.Item{}, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return itemsync.Item{}, err
	}
	data, err := io.ReadAll(io.LimitReader(file, maxItem+1))
	if err != nil {
		return itemsync.Item{}, err
	}
	if len(data) > maxItem {
		return itemsync.Item{}, fmt.Errorf("%s: larger than %d MiB", path, maxItem>>20)
	}
	return itemsync.Item{Ref: ref, ETag: etag(info), Type: f.files.Type, Data: string(data)}, nil
}

// path is where the file of ref is. A ref is a name in the folder, no path.
func (f Folder) path(ref itemsync.Ref) (string, error) {
	name := string(ref)
	if name != filepath.Base(name) || !filepath.IsLocal(name) {
		return "", fmt.Errorf("%q names no file of the folder %s", name, f.dir)
	}
	return filepath.Join(f.dir, name), nil
}

// Fetch implements itemsync.Remote.
func (f Folder) Fetch(ctx context.Context, refs []itemsync.Ref) ([]itemsync.Item, error) {
	out := make([]itemsync.Item, 0, len(refs))
	for _, ref := range refs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		item, err := f.read(ref)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read a file: %w", err)
		}
		out = append(out, item)
	}
	return out, nil
}

func (f Folder) refOf(name itemsync.Name) itemsync.Ref {
	return itemsync.Ref(string(name) + f.files.Extensions[0])
}

// Find implements itemsync.Remote.
func (f Folder) Find(ctx context.Context, name itemsync.Name) (*itemsync.Item, error) {
	found, err := f.Fetch(ctx, []itemsync.Ref{f.refOf(name)})
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

// filePerm is what a file made here may be read by: as the folder allows.
const filePerm = 0o600

// Create implements itemsync.Remote.
func (f Folder) Create(_ context.Context, name itemsync.Name, c itemsync.Content) (itemsync.Item, error) {
	ref := f.refOf(name)
	path, err := f.path(ref)
	if err != nil {
		return itemsync.Item{}, err
	}
	switch _, err := os.Lstat(path); {
	case err == nil:
		return itemsync.Item{}, fmt.Errorf("%w: %s exists", itemsync.ErrConflict, path)
	case !errors.Is(err, fs.ErrNotExist):
		return itemsync.Item{}, denied(err)
	}
	return f.write(ref, path, filePerm, c)
}

// denied is err, a refusal where the user may not write.
func denied(err error) error {
	if errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS) {
		return fmt.Errorf("%w: %w", itemsync.ErrRefused, err)
	}
	return err
}

func (f Folder) write(ref itemsync.Ref, path string, perm fs.FileMode, c itemsync.Content) (itemsync.Item, error) {
	if err := atomicfile.WriteFileDurable(path, []byte(c.Data), perm); err != nil {
		return itemsync.Item{}, denied(err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		return itemsync.Item{}, err
	}
	return itemsync.Item{Ref: ref, ETag: etag(info), Content: c}, nil
}

// at is the file of a stamp, which is at its version.
func (f Folder) at(s itemsync.Stamp) (string, fs.FileInfo, error) {
	path, err := f.path(s.Ref)
	if err != nil {
		return "", nil, err
	}
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", nil, fmt.Errorf("%w: %s", itemsync.ErrGone, path)
	case err != nil:
		return "", nil, denied(err)
	case etag(info) != s.ETag:
		return "", nil, fmt.Errorf("%w: %s", itemsync.ErrConflict, path)
	}
	return path, info, nil
}

// Replace implements itemsync.Remote.
func (f Folder) Replace(_ context.Context, at itemsync.Stamp, c itemsync.Content) (itemsync.Item, error) {
	path, info, err := f.at(at)
	if err != nil {
		return itemsync.Item{}, err
	}
	return f.write(at.Ref, path, info.Mode().Perm(), c)
}

// Delete implements itemsync.Remote.
func (f Folder) Delete(_ context.Context, at itemsync.Stamp) error {
	path, _, err := f.at(at)
	if err != nil {
		return err
	}
	return denied(os.Remove(path))
}

// Watch calls changed once it watches the folder, and after files of it
// changed, once for those that did together, until ctx ends.
func (f Folder) Watch(ctx context.Context, changed func()) error {
	watched := dirwatch.Folder{Dir: f.dir, Patterns: []string{"*"}, Concerns: func(e fsd.Event) bool { return f.files.Are(e.Path) }}
	return dirwatch.Watch(ctx, watched, func([]string) { changed() })
}
