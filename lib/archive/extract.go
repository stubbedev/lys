package archive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Limits bound what an extraction writes: at most Entries entries,
// and at most Ratio bytes for each byte of the archive, though always
// Floor bytes, an archive's own room to be small.
type Limits struct {
	Entries int64
	Ratio   int64
	Floor   int64
}

// DefaultLimits are the limits lys extracts within.
var DefaultLimits = Limits{Entries: 1 << 20, Ratio: 1000, Floor: 1 << 30}

// Progress is how far an extraction or a creation is: the entries
// done, the bytes done of the total (the archive's own bytes read for
// an extraction, the files' bytes archived for a creation), and the
// entry being done.
type Progress struct {
	Entries     int64
	Done, Total int64
	Current     string
}

// Options are how Extract works: within Limits, writing at most Free
// bytes, the space free where it writes, and telling Progress how far
// it is, when set.
type Options struct {
	Limits   Limits
	Free     int64
	Progress func(Progress)
}

// FreeSpace is how many bytes an unprivileged user may still write on
// the filesystem of dir.
func FreeSpace(dir string) (int64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, fmt.Errorf("archive: the free space of %s: %w", dir, err)
	}
	return int64(min(st.Bavail*uint64(st.Bsize), math.MaxInt64)), nil //nolint:gosec // bounded above
}

// chunk is how much is written between two progress reports and
// cancellation checks.
const chunk = 1 << 20

// maxLinkHops is how many links a link's target is followed through
// before it counts as a loop, as the kernel counts them.
const maxLinkHops = 40

// Extract writes every entry of a into the folder dir, which it is the
// only writer of: folders, files, and links leading inside dir. An
// entry named outside dir, or through a link the archive made, fails
// with ErrUnsafePath; a link leading outside it with ErrUnsafeLink. A
// file's permission bits and every modification time are applied, never
// an owner or a setuid, setgid or sticky bit. Extract stops with
// ErrNoSpace before writing past o.Free, with ErrBomb before writing
// past o.Limits, and once ctx is done; whatever it stops on, dir holds
// what it wrote so far, for the caller to remove.
func Extract(ctx context.Context, a *Archive, dir string, o Options) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("archive: opening the target %s: %w", dir, err)
	}
	defer func() { _ = root.Close() }()
	x := &extractor{ctx: ctx, a: a, root: root, o: o, kinds: map[string]EntryKind{}, links: map[string]string{}, buf: make([]byte, chunk)}
	x.budget, x.overBudget = o.Free, ErrNoSpace
	if cap := max(o.Limits.Floor, satMul(o.Limits.Ratio, a.Size())); cap < x.budget {
		x.budget, x.overBudget = cap, ErrBomb
	}
	if err := a.Walk(ctx, x.entry); err != nil {
		return err
	}
	if err := x.makeLinks(); err != nil {
		return err
	}
	return x.finishDirs()
}

// satMul is a*b, at most math.MaxInt64.
func satMul(a, b int64) int64 {
	if a != 0 && b > math.MaxInt64/a {
		return math.MaxInt64
	}
	return a * b
}

// extractor is an extraction under way: what it may still write, what
// it wrote, and what it does last.
type extractor struct {
	ctx        context.Context
	a          *Archive
	root       *os.Root
	o          Options
	budget     int64
	overBudget error
	written    int64
	entries    int64
	// kinds are the entries written, by their clean names; links are
	// the symbolic links to make once every other entry is written.
	kinds    map[string]EntryKind
	links    map[string]string
	linkTime map[string]time.Time
	dirs     []dirMeta
	buf      []byte
}

// dirMeta is a folder's permissions and modification time, applied
// once everything in it is written.
type dirMeta struct {
	name     string
	mode     fs.FileMode
	modified time.Time
}

func (x *extractor) entry(e Entry, body io.Reader) error {
	x.entries++
	if x.entries > x.o.Limits.Entries {
		return entryError(e.Name, fmt.Errorf("%w: more than %d entries", ErrBomb, x.o.Limits.Entries))
	}
	name, err := x.safeName(e.Name)
	if err != nil {
		return entryError(e.Name, err)
	}
	if name == "" {
		return nil
	}
	if _, ok := x.links[name]; ok && e.Kind != Symlink {
		return entryError(e.Name, ErrDuplicate)
	}
	switch e.Kind {
	case Dir:
		err = x.dir(name, e)
	case File:
		err = x.file(name, e, body)
	case Symlink:
		err = x.symlink(name, e)
	case Hardlink:
		err = x.hardlink(name, e)
	}
	if err != nil {
		return entryError(e.Name, err)
	}
	x.report(e.Name)
	return nil
}

// safeName is name cleaned, "" for the target itself: an absolute
// name, one climbing out with "..", and one through a link the archive
// made are ErrUnsafePath.
func (x *extractor) safeName(name string) (string, error) {
	if strings.HasPrefix(name, "/") || strings.ContainsRune(name, 0) {
		return "", ErrUnsafePath
	}
	clean := path.Clean(name)
	switch {
	case clean == ".":
		return "", nil
	case clean == ".." || strings.HasPrefix(clean, "../"):
		return "", ErrUnsafePath
	}
	for dir := path.Dir(clean); dir != "."; dir = path.Dir(dir) {
		if _, ok := x.links[dir]; ok {
			return "", fmt.Errorf("%w: through the link %s", ErrUnsafePath, dir)
		}
	}
	return clean, nil
}

func (x *extractor) report(current string) {
	if x.o.Progress != nil {
		x.o.Progress(Progress{Entries: x.entries, Done: x.a.Read(), Total: x.a.Size(), Current: current})
	}
}

// parent makes the folders name is in.
func (x *extractor) parent(name string) error {
	dir := path.Dir(name)
	if dir == "." {
		return nil
	}
	if k, ok := x.kinds[dir]; ok && k != Dir {
		return fmt.Errorf("%w: %s is no folder", ErrDuplicate, dir)
	}
	return x.root.MkdirAll(dir, 0o700)
}

func (x *extractor) dir(name string, e Entry) error {
	if k, ok := x.kinds[name]; ok && k != Dir {
		return ErrDuplicate
	}
	if err := x.root.MkdirAll(name, 0o700); err != nil {
		return err
	}
	x.kinds[name] = Dir
	x.dirs = append(x.dirs, dirMeta{name: name, mode: e.Mode.Perm(), modified: e.Modified})
	return nil
}

// file writes a file's contents: a later file of an earlier one's
// name takes its place, as tar does.
func (x *extractor) file(name string, e Entry, body io.Reader) (err error) {
	if e.Size > x.budget-x.written {
		return x.over()
	}
	if err := x.parent(name); err != nil {
		return err
	}
	switch k, ok := x.kinds[name]; {
	case ok && k != File:
		return ErrDuplicate
	case ok:
		if err := x.root.Remove(name); err != nil {
			return err
		}
	}
	if body == nil {
		body = strings.NewReader("")
	}
	f, err := x.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	x.kinds[name] = File
	defer func() { err = errors.Join(err, f.Close()) }()
	for {
		if err := x.ctx.Err(); err != nil {
			return err
		}
		want := len(x.buf)
		if room := x.budget - x.written; room < int64(want) {
			want = int(room) + 1
		}
		n, rerr := fill(body, x.buf[:want])
		if int64(n) > x.budget-x.written {
			return x.over()
		}
		if _, err := f.Write(x.buf[:n]); err != nil {
			return err
		}
		x.written += int64(n)
		if rerr == io.EOF { //nolint:errorlint // a reader ends with io.EOF itself; a wrapped one is a failure
			break
		}
		if rerr != nil {
			return rerr
		}
		x.report(e.Name)
	}
	if err := f.Chmod(e.Mode.Perm()); err != nil {
		return err
	}
	if e.Modified.IsZero() {
		return nil
	}
	return x.root.Chtimes(name, e.Modified, e.Modified)
}

// fill reads into buf until it is full or r fails or ends, which it
// returns.
func fill(r io.Reader, buf []byte) (int, error) {
	n := 0
	for n < len(buf) {
		m, err := r.Read(buf[n:])
		n += m
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

// over is the error of writing past the budget: past the free space,
// or past the limits when they are the lower.
func (x *extractor) over() error {
	return fmt.Errorf("%w: more than %d bytes", x.overBudget, x.budget)
}

// symlink keeps a link to make once every other entry is written, so
// no entry is written through it; one leading out of the target by
// its name alone is refused here.
func (x *extractor) symlink(name string, e Entry) error {
	if _, ok := x.kinds[name]; ok {
		return ErrDuplicate
	}
	target := e.Link
	if target == "" || path.IsAbs(target) || strings.ContainsRune(target, 0) {
		return fmt.Errorf("%w: to %q", ErrUnsafeLink, target)
	}
	if t := path.Join(path.Dir(name), target); t == ".." || strings.HasPrefix(t, "../") {
		return fmt.Errorf("%w: to %q", ErrUnsafeLink, target)
	}
	x.links[name] = target
	if x.linkTime == nil {
		x.linkTime = map[string]time.Time{}
	}
	x.linkTime[name] = e.Modified
	return nil
}

// hardlink links name to the file an earlier entry wrote.
func (x *extractor) hardlink(name string, e Entry) error {
	target, err := x.safeName(e.Link)
	if err != nil || target == "" {
		return fmt.Errorf("%w: to %q", ErrUnsafeLink, e.Link)
	}
	if x.kinds[target] != File {
		return fmt.Errorf("%w: to %q, no file written before it", ErrUnsafeLink, e.Link)
	}
	if err := x.parent(name); err != nil {
		return err
	}
	if k, ok := x.kinds[name]; ok {
		if k != File {
			return ErrDuplicate
		}
		if err := x.root.Remove(name); err != nil {
			return err
		}
	}
	if err := x.root.Link(target, name); err != nil {
		return err
	}
	x.kinds[name] = File
	return nil
}

// makeLinks makes the symbolic links, then refuses the extraction if
// any leads outside the target through the others.
func (x *extractor) makeLinks() error {
	names := make([]string, 0, len(x.links))
	for name := range x.links {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if err := x.ctx.Err(); err != nil {
			return err
		}
		if err := x.parent(name); err != nil {
			return entryError(name, err)
		}
		if err := x.root.Symlink(x.links[name], name); err != nil {
			return entryError(name, err)
		}
	}
	for _, name := range names {
		out, err := x.escapes(name)
		if err != nil {
			return entryError(name, err)
		}
		if out {
			return entryError(name, fmt.Errorf("%w: to %q", ErrUnsafeLink, x.links[name]))
		}
		if err := x.linkTimes(name, x.linkTime[name]); err != nil {
			return entryError(name, err)
		}
	}
	return nil
}

// escapes reports whether following the link name leads outside the
// target, through every link on its way as the tree now stands; a
// part not there is taken as a folder.
func (x *extractor) escapes(name string) (bool, error) {
	var cur []string
	pending := strings.Split(name, "/")
	hops := 0
	for len(pending) > 0 {
		c := pending[0]
		pending = pending[1:]
		switch c {
		case "", ".":
			continue
		case "..":
			if len(cur) == 0 {
				return true, nil
			}
			cur = cur[:len(cur)-1]
			continue
		}
		p := path.Join(path.Join(cur...), c)
		fi, err := x.root.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) || err == nil && fi.Mode()&fs.ModeSymlink == 0 {
			cur = append(cur, c)
			continue
		}
		if err != nil {
			return false, err
		}
		if hops++; hops > maxLinkHops {
			return false, nil
		}
		target, err := x.root.Readlink(p)
		if err != nil {
			return false, err
		}
		if path.IsAbs(target) {
			return true, nil
		}
		pending = append(strings.Split(target, "/"), pending...)
	}
	return false, nil
}

// linkTimes sets the modification time of the link name itself.
func (x *extractor) linkTimes(name string, modified time.Time) error {
	if modified.IsZero() {
		return nil
	}
	dir, err := x.root.Open(path.Dir(name))
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	ts := []unix.Timespec{unix.NsecToTimespec(modified.UnixNano()), unix.NsecToTimespec(modified.UnixNano())}
	if err := unix.UtimesNanoAt(int(dir.Fd()), path.Base(name), ts, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return &os.PathError{Op: "set the modification time of", Path: name, Err: err}
	}
	return nil
}

// finishDirs applies the folders' permissions and times, the deepest
// first, so none is changed by what is written into it after.
func (x *extractor) finishDirs() error {
	slices.SortStableFunc(x.dirs, func(a, b dirMeta) int { return strings.Count(b.name, "/") - strings.Count(a.name, "/") })
	for _, d := range x.dirs {
		if err := x.root.Chmod(d.name, d.mode); err != nil {
			return entryError(d.name, err)
		}
		if !d.modified.IsZero() {
			if err := x.root.Chtimes(d.name, d.modified, d.modified); err != nil {
				return entryError(d.name, err)
			}
		}
	}
	return nil
}
