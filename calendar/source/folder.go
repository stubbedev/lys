package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/mediatype"
)

// extension is what the files of a Folder end in, in any case.
const extension = ".ics"

// Folder is a folder of .ics files (a vdir), one for each event or todo, as
// vdirsyncer, khal and todoman keep them.
type Folder struct{ dir string }

// NewFolder is the calendar in dir.
func NewFolder(dir string) Folder { return Folder{dir: dir} }

// IsFile reports a file that a Folder reads.
func IsFile(name string) bool { return strings.EqualFold(filepath.Ext(name), extension) }

// What a vdir says of itself, each a file with a line: NameFile what it is
// called.
const (
	NameFile  = "displayname"
	colorFile = "color"
)

// Said is what a folder says of its calendar: its name, or else the folder's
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
		return "", "", fmt.Errorf("the calendar folder %s: %w", f.dir, err)
	}
	if name == "" {
		name = filepath.Base(f.dir)
	}
	return name, color, nil
}

// etag is the version of a file: another once it is written or replaced.
func etag(info fs.FileInfo) itemsync.ETag {
	tag := strconv.FormatInt(info.ModTime().UnixNano(), 36) + "-" + strconv.FormatInt(info.Size(), 36)
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		tag += "-" + strconv.FormatUint(stat.Ino, 36)
	}
	return itemsync.ETag(tag)
}

// Changes implements itemsync.Remote: a folder lists all it has.
func (f Folder) Changes(ctx context.Context, _ itemsync.Token) (itemsync.Changes, error) {
	entries, err := os.ReadDir(f.dir)
	if err != nil {
		return itemsync.Changes{}, fmt.Errorf("read the calendar folder: %w", err)
	}
	out := itemsync.Changes{Complete: true}
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return itemsync.Changes{}, err
		}
		if !e.Type().IsRegular() || !IsFile(e.Name()) {
			continue
		}
		info, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return itemsync.Changes{}, fmt.Errorf("read the calendar folder: %w", err)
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
	return itemsync.Item{Ref: ref, ETag: etag(info), Type: mediatype.Calendar, Data: string(data)}, nil
}

// path is where the file of ref is. A ref is a name in the folder, no path.
func (f Folder) path(ref itemsync.Ref) (string, error) {
	name := string(ref)
	if name != filepath.Base(name) || !filepath.IsLocal(name) {
		return "", fmt.Errorf("%q names no file of the calendar folder %s", name, f.dir)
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
			return nil, fmt.Errorf("read a calendar file: %w", err)
		}
		out = append(out, item)
	}
	return out, nil
}

func refOf(name itemsync.Name) itemsync.Ref { return itemsync.Ref(string(name) + extension) }

// Find implements itemsync.Remote.
func (f Folder) Find(ctx context.Context, name itemsync.Name) (*itemsync.Item, error) {
	found, err := f.Fetch(ctx, []itemsync.Ref{refOf(name)})
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

// filePerm is what a file made here may be read by: as the folder allows.
const filePerm = 0o600

// Create implements itemsync.Remote.
func (f Folder) Create(_ context.Context, name itemsync.Name, c itemsync.Content) (itemsync.Item, error) {
	ref := refOf(name)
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
	w, err := fsd.New(fsd.WithBaseDir(f.dir), fsd.WithPaths("*"), fsd.WithKinds(fsd.Create, fsd.Delete, fsd.CloseWrite))
	if err != nil {
		return fmt.Errorf("watch the calendar folder %s: %w", f.dir, err)
	}
	defer func() { _ = w.Close() }()
	changed()
	events, errs := w.Events(), w.Errors()
	for {
		select {
		case <-ctx.Done():
			return nil
		case e, ok := <-events:
			if !ok {
				return fmt.Errorf("watch the calendar folder %s: it ended", f.dir)
			}
			if anyFile(e, events) {
				changed()
			}
		case err, ok := <-errs:
			switch {
			case !ok:
				errs = nil
			case errors.Is(err, fsd.ErrOverflow):
				changed()
			default:
				return fmt.Errorf("watch the calendar folder %s: %w", f.dir, err)
			}
		}
	}
}

// anyFile takes the events that wait after e, and reports one of a file that a
// Folder reads among them.
func anyFile(e fsd.Event, more <-chan fsd.Event) bool {
	is := IsFile(e.Path)
	for {
		select {
		case e, ok := <-more:
			if !ok {
				return is
			}
			is = is || IsFile(e.Path)
		default:
			return is
		}
	}
}
