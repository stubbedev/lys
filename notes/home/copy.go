package home

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/notes/notesapi"
)

// staging is the folder, in the one the notes go to, that they are gathered in.
// It is hidden, so that nothing in it is a note.
const staging = ".lys-notes-moving"

// Disk is what a copy asks of the file system.
type Disk struct {
	// One reports whether two folders are on the same file system.
	One func(a, b string) (bool, error)
	// Room is how many bytes the user can write in a folder.
	Room func(dir string) (uint64, error)
	// Link gives a file a second name.
	Link func(old, name string) error
	// Place renames a file or a folder where nothing is.
	Place func(old, name string) error
}

// SystemDisk is the file system.
func SystemDisk() Disk { return Disk{One: one, Room: room, Link: os.Link, Place: atomicfile.RenameNew} }

func one(a, b string) (bool, error) {
	var at, other unix.Stat_t
	if err := errors.Join(unix.Stat(a, &at), unix.Stat(b, &other)); err != nil {
		return false, fmt.Errorf("find the disks of %s and %s: %w", a, b, err)
	}
	return at.Dev == other.Dev, nil
}

func room(dir string) (uint64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, &os.PathError{Op: "statfs", Path: dir, Err: err}
	}
	return st.Bavail * uint64(st.Bsize), nil //nolint:gosec // a block has a size
}

// Copied is a folder of notes that is in another one too.
type Copied struct {
	from, to string
	// placed are what was not in the other one before.
	placed []string
}

// Copy has all that is in one folder be in another too, checked and on the disk,
// or none of it. Files of one disk are not doubled. What the other folder has is
// left alone: anything else of the same name is refused.
func Copy(ctx context.Context, disk Disk, from, to Home) (*Copied, error) {
	c := &Copied{from: from.Path(""), to: to.Path("")}
	if err := c.copy(ctx, disk); err != nil {
		return nil, fmt.Errorf("take the notes from %s to %s: %w", c.from, c.to, err)
	}
	return c, nil
}

func (c *Copied) copy(ctx context.Context, disk Disk) error {
	for _, pair := range [][2]string{{c.from, c.to}, {c.to, c.from}} {
		if in, err := inside(pair[0], pair[1]); err != nil {
			return err
		} else if in {
			return notesapi.ErrFolderInItself
		}
	}
	for _, dir := range []string{c.from, c.to} {
		if err := unix.Access(dir, unix.W_OK|unix.X_OK); err != nil {
			return fmt.Errorf("%s: %w: %w", dir, notesapi.ErrNotWritable, err)
		}
	}
	names, err := c.missing(ctx)
	if err != nil {
		return err
	}
	if err := c.fits(disk, names); err != nil {
		return err
	}
	stage := filepath.Join(c.to, staging)
	err = os.RemoveAll(stage)
	if err == nil {
		err = os.Mkdir(stage, 0o700)
	}
	if err == nil {
		err = c.gather(ctx, disk, stage, names)
	}
	if err == nil {
		err = c.place(disk, stage, names)
	}
	if err != nil {
		err = errors.Join(err, c.Undo())
	}
	return errors.Join(err, os.RemoveAll(stage))
}

// inside reports whether dir is outer or in it, by what the folders are rather
// than by what they are called: one folder may be mounted in two places.
func inside(outer, dir string) (bool, error) {
	root, err := os.Stat(outer)
	if err != nil {
		return false, err
	}
	for {
		at, err := os.Stat(dir)
		if err != nil {
			return false, err
		}
		if os.SameFile(root, at) {
			return true, nil
		}
		up := filepath.Dir(dir)
		if up == dir {
			return false, nil
		}
		dir = up
	}
}

func within(outer, inner string) bool {
	in, err := filepath.Rel(outer, inner)
	return err == nil && filepath.IsLocal(in)
}

// missing are the files and folders that the other folder does not have. It may
// have them of a move that was cut off.
func (c *Copied) missing(ctx context.Context) ([]string, error) {
	files, err := os.ReadDir(c.from)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range files {
		_, err := os.Lstat(filepath.Join(c.to, f.Name()))
		if errors.Is(err, fs.ErrNotExist) {
			if f.Name() != staging {
				out = append(out, f.Name())
			}
			continue
		}
		same := false
		if err == nil {
			same, err = c.same(ctx, f.Name(), c.to)
		}
		if err != nil {
			return nil, err
		}
		if !same {
			return nil, fmt.Errorf("%s: %w", f.Name(), notesapi.ErrFilesThere)
		}
	}
	return out, nil
}

// fits refuses to copy to another disk what it has no room for.
func (c *Copied) fits(disk Disk, names []string) error {
	if one, err := disk.One(c.from, c.to); err != nil || one {
		return err
	}
	var need uint64
	for _, name := range names {
		err := filepath.WalkDir(filepath.Join(c.from, name), func(_ string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			info, err := d.Info()
			if err == nil {
				need += uint64(info.Size()) //nolint:gosec // a file is no less than empty
			}
			return err
		})
		if err != nil {
			return err
		}
	}
	free, err := disk.Room(c.to)
	if err == nil && free < need {
		err = fmt.Errorf("%d of %d bytes: %w", free, need, notesapi.ErrNoRoom)
	}
	return err
}

// gather has the staging folder hold all that is missing, checked and on the
// disk.
func (c *Copied) gather(ctx context.Context, disk Disk, stage string, names []string) error {
	for _, name := range names {
		if err := c.add(ctx, disk, name, stage); err != nil {
			return err
		}
	}
	for _, name := range names {
		if same, err := c.same(ctx, name, stage); err != nil {
			return err
		} else if !same {
			return fmt.Errorf("%s changed as it was copied", name)
		}
	}
	return Synced(stage)
}

// add adds the file or folder called name, from the folder of the notes on, to
// the same place in root.
func (c *Copied) add(ctx context.Context, disk Disk, name, root string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	from, to := filepath.Join(c.from, name), filepath.Join(root, name)
	info, err := os.Lstat(from)
	if err != nil {
		return err
	}
	switch mode := info.Mode(); {
	case mode.IsDir():
		if err := os.Mkdir(to, 0o700); err != nil {
			return lacking(err)
		}
		files, err := os.ReadDir(from)
		if err != nil {
			return err
		}
		for _, f := range files {
			if err := c.add(ctx, disk, filepath.Join(name, f.Name()), root); err != nil {
				return err
			}
		}
		return errors.Join(os.Chmod(to, mode.Perm()), os.Chtimes(to, info.ModTime(), info.ModTime()))
	case mode.IsRegular():
		if disk.Link(from, to) == nil {
			return nil
		}
		return lacking(copyFile(ctx, from, to, info))
	case mode.Type() == fs.ModeSymlink:
		text, err := c.link(name)
		if err != nil {
			return err
		}
		return lacking(os.Symlink(text, to))
	default:
		return fmt.Errorf("%s is neither a file nor a folder", from)
	}
}

// lacking is err, or notesapi.ErrNoRoom where the disk is full.
func lacking(err error) error {
	if errors.Is(err, unix.ENOSPC) || errors.Is(err, unix.EDQUOT) {
		return fmt.Errorf("%w: %w", notesapi.ErrNoRoom, err)
	}
	return err
}

func copyFile(ctx context.Context, from, to string, info fs.FileInfo) error {
	in, err := os.Open(from) //nolint:gosec // in a folder of the notes
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // in a folder of the notes
	if err != nil {
		return err
	}
	_, err = io.Copy(out, whileGoing{ctx, in})
	if err == nil {
		err = out.Chmod(info.Mode().Perm())
	}
	return errors.Join(err, out.Close(), os.Chtimes(to, info.ModTime(), info.ModTime()))
}

// whileGoing reads until its context ends.
type whileGoing struct {
	ctx context.Context
	io.Reader
}

func (r whileGoing) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

// link is what a link of the notes says in the other folder: one that leads out
// of the folder leads to the same file from there.
func (c *Copied) link(name string) (string, error) {
	at := filepath.Join(c.from, name)
	text, err := os.Readlink(at)
	if err != nil || filepath.IsAbs(text) {
		return text, err
	}
	if to := filepath.Join(filepath.Dir(at), text); !within(c.from, to) {
		return to, nil
	}
	return text, nil
}

// same reports whether what is called name in the folder of the notes is in the
// same place in root, down to the bytes.
func (c *Copied) same(ctx context.Context, name, root string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	from, to := filepath.Join(c.from, name), filepath.Join(root, name)
	was, err := os.Lstat(from)
	if err != nil {
		return false, err
	}
	is, err := os.Lstat(to)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil || was.Mode().Type() != is.Mode().Type() {
		return false, err
	}
	switch mode := was.Mode(); {
	case mode.IsDir():
		files, err := os.ReadDir(from)
		if err != nil {
			return false, err
		}
		for _, f := range files {
			if same, err := c.same(ctx, filepath.Join(name, f.Name()), root); err != nil || !same {
				return false, err
			}
		}
		return true, nil
	case mode.Type() == fs.ModeSymlink:
		want, err := c.link(name)
		if err != nil {
			return false, err
		}
		got, err := os.Readlink(to)
		return got == want, err
	case !mode.IsRegular():
		return false, nil
	case os.SameFile(was, is):
		return true, nil
	default:
		return sameBytes(ctx, from, to)
	}
}

func sameBytes(ctx context.Context, one, other string) (bool, error) {
	a, err := os.Open(one) //nolint:gosec // in a folder of the notes
	if err != nil {
		return false, err
	}
	defer func() { _ = a.Close() }()
	b, err := os.Open(other) //nolint:gosec // in a folder of the notes
	if err != nil {
		return false, err
	}
	defer func() { _ = b.Close() }()
	const chunk = 64 << 10
	left, right := make([]byte, chunk), make([]byte, chunk)
	for {
		n, errA := io.ReadFull(whileGoing{ctx, a}, left)
		m, errB := io.ReadFull(b, right)
		if !bytes.Equal(left[:n], right[:m]) {
			return false, nil
		}
		endA, endB := ended(errA), ended(errB)
		switch {
		case errA != nil && !endA:
			return false, errA
		case errB != nil && !endB:
			return false, errB
		case endA || endB:
			return endA && endB, nil
		}
	}
}

func ended(err error) bool { return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) }

// place gives what was gathered its place in the other folder.
func (c *Copied) place(disk Disk, stage string, names []string) error {
	for _, name := range names {
		to := filepath.Join(c.to, name)
		if err := disk.Place(filepath.Join(stage, name), to); errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%s: %w", name, notesapi.ErrFilesThere)
		} else if err != nil {
			return lacking(err)
		}
		c.placed = append(c.placed, to)
	}
	return Synced(c.to)
}

// Synced has all that was written to the disk of dir be on it.
func Synced(dir string) error {
	f, err := os.Open(dir) //nolint:gosec // in a folder of the notes
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return os.NewSyscallError("syncfs", unix.Syncfs(int(f.Fd())))
}

// Undo leaves the other folder as it was.
func (c *Copied) Undo() error {
	var failed error
	for _, at := range c.placed {
		failed = errors.Join(failed, os.RemoveAll(at))
	}
	c.placed = nil
	return failed
}

// Leave removes from the folder that was left what the one the notes are in has,
// down to the bytes. A file that is another there stays, which is an error.
func Leave(ctx context.Context, left, now string) error {
	c := &Copied{from: left, to: now}
	files, err := os.ReadDir(left)
	if err != nil {
		return fmt.Errorf("leave %s: %w", left, err)
	}
	var failed error
	for _, f := range files {
		failed = errors.Join(failed, c.leave(ctx, f.Name()))
	}
	if failed != nil {
		return fmt.Errorf("leave %s: %w", left, failed)
	}
	return nil
}

func (c *Copied) leave(ctx context.Context, name string) error {
	at := filepath.Join(c.from, name)
	if info, err := os.Lstat(at); err != nil {
		return err
	} else if info.IsDir() {
		files, err := os.ReadDir(at)
		for _, f := range files {
			err = errors.Join(err, c.leave(ctx, filepath.Join(name, f.Name())))
		}
		if err != nil {
			return err
		}
		return os.Remove(at)
	}
	same, err := c.same(ctx, name, c.to)
	if err != nil {
		return err
	}
	if !same {
		return fmt.Errorf("%s is another one in %s and stays", at, c.to)
	}
	return os.Remove(at)
}
