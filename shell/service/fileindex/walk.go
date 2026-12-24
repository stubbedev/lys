// Package fileindex finds files by name under a set of roots: the rules
// that keep caches, build outputs and hidden names out, the breadth-first
// walk the launcher's indexes share, the desktop's recently used files,
// and Index, which lys-shell keeps for its lifetime and follows through
// inotify so a search reads memory instead of the disk.
package fileindex

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/dirent"
)

// MaxDepth is how far below a root a walk descends.
const MaxDepth = 8

// hiddenList is the file naming what a directory hides, of which
// hiddenFileBytes are read.
const (
	hiddenList      = ".hidden"
	hiddenFileBytes = 64 << 10
)

// skippedDirs are trees full of files nobody searches for by name:
// dependencies, caches and build outputs.
var skippedDirs = map[string]bool{
	"node_modules": true, "vendor": true, "target": true, "__pycache__": true,
	"venv": true, "dist": true, "build": true, "result": true,
}

// Rules say what a walk leaves out besides symlinks and skippedDirs:
// hidden names, those starting with a dot and those a directory's
// .hidden file lists, unless ShowHidden keeps them.
type Rules struct {
	// Exclude are directory names to skip.
	Exclude []string
	// ShowHidden keeps hidden names.
	ShowHidden bool
}

func (r Rules) skipsDir(name []byte) bool {
	return skippedDirs[string(name)] || slices.ContainsFunc(r.Exclude, func(e string) bool { return e == string(name) })
}

// repositoryMarker is what a directory holding a git repository has in
// it: git's own directory, or the file a worktree or submodule has in its
// place.
const repositoryMarker = ".git"

// Listing is one directory's kept children, its modification time when
// it was read and the filesystem it is on.
type Listing struct {
	Names
	Mtime int64
	Dev   uint64
	// repository reports a git repository in it, whatever the rules keep.
	repository bool
	// inos are the children's inodes: a directory whose name stayed and
	// whose inode did not is another directory.
	inos []uint64
}

// lister is what List works in: the children as read, and as sorted.
type lister struct {
	buf          []byte
	kept, sorted packer
	inos, moved  []uint64
	order        []int
}

// sortByName puts the children kept in byte order of their names, the
// order a listing has whatever the filesystem's own.
func (s *lister) sortByName() {
	s.order = s.order[:0]
	for i := range s.kept.ends {
		s.order = append(s.order, i)
	}
	slices.SortFunc(s.order, func(a, b int) int { return bytes.Compare(s.kept.name(a), s.kept.name(b)) })
	s.sorted.reset()
	s.moved = s.moved[:0]
	for _, i := range s.order {
		s.sorted.text = append(s.sorted.text, s.kept.name(i)...)
		s.sorted.end(s.kept.ends[i]&isDir != 0)
		s.moved = append(s.moved, s.inos[i])
	}
	s.kept, s.sorted = s.sorted, s.kept
	s.inos, s.moved = s.moved, s.inos
}

var listers = sync.Pool{New: func() any { return &lister{buf: make([]byte, dirent.BufSize)} }}

// List reads dir once and keeps what r does not leave out, in byte order
// of the names.
func (r Rules) List(dir string) (Listing, error) {
	fd, err := dirent.Open(dir)
	if err != nil {
		return Listing{}, err
	}
	defer func() { _ = unix.Close(fd) }()
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return Listing{}, fmt.Errorf("stat %s: %w", dir, err)
	}
	s := listers.Get().(*lister) //nolint:forcetypeassert,errcheck // the pool holds nothing else
	defer listers.Put(s)
	s.kept.reset()
	s.inos = s.inos[:0]
	hides, repository := false, false
	_, err = dirent.Each(fd, s.buf, func(e dirent.Entry) bool {
		repository = repository || string(e.Name) == repositoryMarker
		if !r.ShowHidden && e.Name[0] == '.' {
			hides = hides || e.Type == unix.DT_REG && string(e.Name) == hiddenList
			return true
		}
		dir := e.Type == unix.DT_DIR
		if e.Type == unix.DT_LNK || e.Type == unix.DT_UNKNOWN || dir && r.skipsDir(e.Name) {
			return true
		}
		s.kept.text = append(s.kept.text, e.Name...)
		s.kept.end(dir)
		s.inos = append(s.inos, e.Ino)
		return true
	})
	if err != nil {
		return Listing{}, fmt.Errorf("list %s: %w", dir, err)
	}
	s.sortByName()
	l := Listing{Names: s.kept.names(), Mtime: st.Mtim.Nano(), Dev: uint64(st.Dev), repository: repository, inos: slices.Clone(s.inos)} //nolint:unconvert // Dev is uint32 on some architectures
	if hides {
		return l.without(readHidden(join(dir, hiddenList))), nil
	}
	return l, nil
}

// without is l less the names hidden.
func (l Listing) without(hidden map[string]bool) Listing {
	var kept packer
	var inos []uint64
	for i, c := range l.All() {
		if !hidden[c.Name] {
			kept.add(c.Name, c.Dir)
			inos = append(inos, l.inos[i])
		}
	}
	l.Names, l.inos = kept.names(), inos
	return l
}

// readHidden is the names a .hidden file lists, one per line, as file
// managers read it. An unreadable one hides nothing.
func readHidden(path string) map[string]bool {
	f, err := os.Open(path) //nolint:gosec // a .hidden file in a listed directory
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	names := map[string]bool{}
	sc := bufio.NewScanner(io.LimitReader(f, hiddenFileBytes))
	for sc.Scan() {
		if name := strings.TrimSpace(sc.Text()); name != "" {
			names[name] = true
		}
	}
	return names
}

// End is why a walk stopped.
type End uint8

const (
	// Done listed everything under its roots.
	Done End = iota
	// Full reached its limit of entries.
	Full
	// Cut saw its context end.
	Cut
)

// Dir is one directory a walk listed: its path, depth below its root and
// the children it kept, at most the walk's limit in all.
type Dir struct {
	Path  string
	Depth int
	Listing
	ino uint64
}

// start is where a walk begins: a root at depth 0, or a directory found
// later at its own depth, on the filesystem dev (0 for a root's own),
// with the inode its parent lists (0 for a root).
type start struct {
	path  string
	depth int
	dev   uint64
	ino   uint64
}

// Bound is what a walk lists: what its rules show, up to Limit children
// in all.
type Bound struct {
	Rules Rules
	Limit int
}

// Walk lists roots breadth first within b, handing each directory to
// visit. It follows no symlink and stays on each root's filesystem, so a
// network mount cannot hang it.
func Walk(ctx context.Context, roots []string, b Bound, visit func(Dir)) End {
	starts := make([]start, len(roots))
	for i, r := range roots {
		starts[i] = start{path: r}
	}
	return walker{list: b.Rules.List, limit: b.Limit, visit: visit, passed: func(start) {}}.walk(ctx, starts)
}

// walker lists directories through list, up to limit children in all,
// handing each to visit, and to passed those it found but did not list:
// unreadable, on another filesystem, too deep or past the limit.
type walker struct {
	list   func(string) (Listing, error)
	limit  int
	visit  func(Dir)
	passed func(start)
}

func (w walker) walk(ctx context.Context, queue []start) End {
	left := w.limit
	for len(queue) > 0 {
		if ctx.Err() != nil {
			return Cut
		}
		s := queue[0]
		queue = queue[1:]
		if s.depth >= MaxDepth {
			w.passed(s)
			continue
		}
		l, err := w.list(s.path)
		if err != nil || (s.dev != 0 && l.Dev != s.dev) {
			w.passed(s)
			continue
		}
		full := l.Len() > left
		if full {
			l.Names = l.first(left)
		}
		left -= l.Len()
		w.visit(Dir{Path: s.path, Depth: s.depth, Listing: l, ino: s.ino})
		for i, c := range l.All() {
			if c.Dir {
				queue = append(queue, start{path: join(s.path, c.Name), depth: s.depth + 1, dev: l.Dev, ino: l.inos[i]})
			}
		}
		if full || left == 0 {
			for _, s := range queue {
				w.passed(s)
			}
			return Full
		}
	}
	return Done
}

// join is dir/name without filepath.Join's cleaning, which a listed
// directory's path never needs.
func join(dir, name string) string {
	if strings.HasSuffix(dir, "/") {
		return dir + name
	}
	return dir + "/" + name
}

// appendJoin appends join(dir, name) to dst.
func appendJoin(dst []byte, dir, name string) []byte {
	dst = append(dst, dir...)
	if !strings.HasSuffix(dir, "/") {
		dst = append(dst, '/')
	}
	return append(dst, name...)
}
