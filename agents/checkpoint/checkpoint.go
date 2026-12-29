// Package checkpoint keeps what the files of a project held at one time, to
// put them back. It keeps them itself, by their contents, and neither runs
// git nor touches what git keeps. What git ignores is not kept, nor is a file
// that holds a secret.
package checkpoint

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode/utf8"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/gitignore"
)

const (
	// maxFile is the largest file that is kept. maxFiles and maxBytes are
	// how much a project may hold to be kept at all.
	maxFile  = 8 << 20
	maxFiles = 50_000
	maxBytes = 1 << 30
)

// ErrTooLarge is a project that holds too much to be kept.
var ErrTooLarge = errors.New("the project holds too much to keep its files")

// ID names what was kept, by its contents.
type ID string

// Digest names what a file holds.
func Digest(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// Store keeps the files of one project in a directory only the user reads.
type Store struct{ dir string }

// At is the store in dir.
func At(dir string) Store { return Store{dir} }

// entry is a file, or with a Link a symbolic link.
type entry struct {
	Path string      `json:"path"`
	Mode fs.FileMode `json:"mode,omitempty"`
	Link string      `json:"link,omitempty"`
	Hash string      `json:"hash,omitempty"`
	Size int64       `json:"size,omitempty"`
	// Stamp tells a file that was not written since from one that was,
	// without reading it.
	Stamp string `json:"stamp,omitempty"`
}

func (e entry) same(o entry) bool { return e.Mode == o.Mode && e.Link == o.Link && e.Hash == o.Hash }

// tree is what a project held. Left are the files and directories that were
// there and not kept, so that putting it back touches none of them.
type tree struct {
	Files []entry  `json:"files"`
	Left  []string `json:"left,omitempty"`
}

func (t tree) byPath() map[string]entry {
	out := make(map[string]entry, len(t.Files))
	for _, e := range t.Files {
		out[e.Path] = e
	}
	return out
}

// leaves reports a path that is one of those not kept or below one.
func (t tree) leaves(path string) bool {
	for at := path; at != "."; at = filepath.Dir(at) {
		if _, found := slices.BinarySearch(t.Left, at); found {
			return true
		}
	}
	return false
}

// secretNames are the files that hold keys and passwords whatever is in them.
var secretNames = []string{
	".env", ".env.*", "*.env", ".envrc", "*.pem", "*.key", "*.p12", "*.pfx", "*.jks", "*.kdbx", "id_rsa", "id_dsa", "id_ecdsa", "id_ed25519",
	".netrc", ".npmrc", ".pypirc", ".pgpass", ".git-credentials", "credentials", "credentials.json", "secrets.*",
}

func secretName(name string) bool {
	return slices.ContainsFunc(secretNames, func(pattern string) bool {
		matches, err := filepath.Match(pattern, strings.ToLower(name))
		return err == nil && matches
	})
}

// scan reads a project.
type scan struct {
	root   *os.Root
	at     string
	secret func(content []byte) bool
	known  map[string]entry
	has    func(hash string, size int64) bool
	keep   func(hash string, content []byte) error
	bytes  int64
	tree
}

func (s *scan) dir(ctx context.Context, rules *gitignore.Tree, dir string) error {
	entries, err := fs.ReadDir(s.root.FS(), dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		path := filepath.Join(dir, e.Name())
		whole := filepath.Join(s.at, path)
		switch {
		case e.Name() == gitignore.Dir || rules.Ignored(whole, e.IsDir()):
			s.Left = append(s.Left, path)
		case e.IsDir():
			below, err := rules.Below(whole)
			if err == nil {
				err = s.dir(ctx, below, path)
			}
			if err != nil {
				return err
			}
		default:
			if err := s.file(path, e); err != nil {
				return err
			}
		}
		if len(s.Files)+len(s.Left) > maxFiles || s.bytes > maxBytes {
			return ErrTooLarge
		}
	}
	return nil
}

func (s *scan) file(path string, e fs.DirEntry) error {
	info, err := e.Info()
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode().Type() == fs.ModeSymlink {
		to, err := s.root.Readlink(path)
		if err != nil {
			return err
		}
		if !utf8.ValidString(path) || !utf8.ValidString(to) {
			s.Left = append(s.Left, path)
			return nil
		}
		s.Files = append(s.Files, entry{Path: path, Link: to})
		return nil
	}
	if !info.Mode().IsRegular() || info.Size() > maxFile || !utf8.ValidString(path) || secretName(e.Name()) {
		s.Left = append(s.Left, path)
		return nil
	}
	s.bytes += info.Size()
	stamp := stampOf(info)
	if known, ok := s.known[path]; ok && known.Stamp == stamp && stamp != "" && s.has(known.Hash, info.Size()) {
		s.Files = append(s.Files, known)
		return nil
	}
	content, err := s.root.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrPermission):
		s.Left = append(s.Left, path)
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case s.secret(content):
		s.Left = append(s.Left, path)
		return nil
	}
	found := entry{Path: path, Mode: info.Mode().Perm(), Hash: Digest(content), Size: int64(len(content)), Stamp: stamp}
	if err := s.keep(found.Hash, content); err != nil {
		return err
	}
	s.Files = append(s.Files, found)
	return nil
}

// stampOf changes with every write, as the kernel sets the time of a change
// and no program can.
func stampOf(info fs.FileInfo) string {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%d %d %d %d.%09d", stat.Dev, stat.Ino, info.Size(), stat.Ctim.Sec, stat.Ctim.Nsec)
}

func read(ctx context.Context, root *os.Root, at string, secret func([]byte) bool, known map[string]entry, has func(string, int64) bool, keep func(string, []byte) error) (tree, error) {
	rules, err := gitignore.Open(at)
	if err != nil {
		return tree{}, err
	}
	s := scan{root: root, at: at, secret: secret, known: known, has: has, keep: keep}
	if err := s.dir(ctx, rules, "."); err != nil {
		return tree{}, err
	}
	slices.SortFunc(s.Files, func(a, b entry) int { return cmp.Compare(a.Path, b.Path) })
	slices.Sort(s.Left)
	return s.tree, nil
}

func (s Store) path(hash string) string { return filepath.Join(s.dir, hash[:2], hash[2:]) }

// has reports what was kept whole: a machine that stopped may have left a
// part of it.
func (s Store) has(hash string, size int64) bool {
	info, err := os.Stat(s.path(hash))
	return err == nil && info.Size() == size
}

// put is how many bytes it stored, none when they were kept already.
func (s Store) put(hash string, content []byte) (int64, error) {
	size := int64(len(content))
	if s.has(hash, size) {
		return 0, nil
	}
	path := s.path(hash)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return 0, err
	}
	return size, atomicfile.WriteFile(path, content, 0o600)
}

func (s Store) get(hash string) ([]byte, error) {
	if sum, err := hex.DecodeString(hash); err != nil || len(sum) != sha256.Size {
		return nil, fmt.Errorf("%q names nothing that was kept", hash)
	}
	content, err := os.ReadFile(s.path(hash))
	if err != nil {
		return nil, err
	}
	if Digest(content) != hash {
		return nil, fmt.Errorf("what was kept as %s is damaged", hash)
	}
	return content, nil
}

func (s Store) tree(id ID) (tree, error) {
	var t tree
	data, err := s.get(string(id))
	if err == nil {
		err = json.Unmarshal(data, &t)
	}
	if err != nil {
		return tree{}, fmt.Errorf("read what was kept: %w", err)
	}
	return t, nil
}

// Taken is what was kept, and how many bytes the store grew by.
type Taken struct {
	ID     ID
	Stored int64
}

// Take keeps the files of the project at root but those that secret reports.
// Files that did not change since last, "" for none, are not read again.
func (s Store) Take(ctx context.Context, at string, last ID, secret func(content []byte) bool) (Taken, error) {
	taken, err := s.take(ctx, at, last, secret)
	if err != nil {
		return Taken{}, fmt.Errorf("keep the files of %s: %w", at, err)
	}
	return taken, nil
}

func (s Store) take(ctx context.Context, at string, last ID, secret func([]byte) bool) (Taken, error) {
	root, err := os.OpenRoot(at)
	if err != nil {
		return Taken{}, err
	}
	defer func() { _ = root.Close() }()
	var known map[string]entry
	if last != "" {
		// Without it every file is read, which is as good.
		if before, err := s.tree(last); err == nil {
			known = before.byPath()
		}
	}
	var taken Taken
	put := func(hash string, content []byte) error {
		stored, err := s.put(hash, content)
		taken.Stored += stored
		return err
	}
	held, err := read(ctx, root, at, secret, known, s.has, put)
	if err != nil {
		return Taken{}, err
	}
	data, err := json.Marshal(held)
	if err != nil {
		return Taken{}, err
	}
	taken.ID = ID(Digest(data))
	return taken, put(string(taken.ID), data)
}

// Sync has what was kept outlive a power cut.
func (s Store) Sync() error {
	dir, err := os.Open(s.dir)
	if err != nil {
		return err
	}
	return errors.Join(os.NewSyscallError("syncfs", unix.Syncfs(int(dir.Fd()))), dir.Close())
}

// Change is a file that is not as it was kept.
type Change struct {
	Path string
	// Gone is a file that was kept and is not there, and New one that is
	// there and was not then: putting the project back deletes it.
	Gone, New bool
	// Holds is the Digest of what a file holds that is New or holds something
	// else than it did, "" for any other change.
	Holds string
}

// Changes are the files of the project at root that Restore would change.
func (s Store) Changes(ctx context.Context, at string, id ID, secret func(content []byte) bool) ([]Change, error) {
	root, err := os.OpenRoot(at)
	if err != nil {
		return nil, fmt.Errorf("compare the files of %s: %w", at, err)
	}
	defer func() { _ = root.Close() }()
	then, err := s.tree(id)
	if err != nil {
		return nil, fmt.Errorf("compare the files of %s: %w", at, err)
	}
	now, err := read(ctx, root, at, secret, then.byPath(), func(string, int64) bool { return true }, func(string, []byte) error { return nil })
	if err != nil {
		return nil, fmt.Errorf("compare the files of %s: %w", at, err)
	}
	return compare(then, now), nil
}

// compare is what of now is not as it was then, in the order of the paths.
func compare(then, now tree) []Change {
	kept, there := then.byPath(), now.byPath()
	var out []Change
	for _, e := range then.Files {
		held, ok := there[e.Path]
		switch {
		case !ok && now.leaves(e.Path):
		case !ok:
			out = append(out, Change{Path: e.Path, Gone: true})
		case held.same(e):
		case held.Hash == e.Hash:
			out = append(out, Change{Path: e.Path})
		default:
			out = append(out, Change{Path: e.Path, Holds: held.Hash})
		}
	}
	for _, e := range now.Files {
		if _, ok := kept[e.Path]; !ok && !then.leaves(e.Path) {
			out = append(out, Change{Path: e.Path, New: true, Holds: e.Hash})
		}
	}
	slices.SortFunc(out, func(a, b Change) int { return cmp.Compare(a.Path, b.Path) })
	return out
}

// Restored is what a restore did.
type Restored struct {
	Changed []Change
	// Left are the files that were no longer as they had just been kept,
	// which it did not touch.
	Left []string
}

// Restore puts the project at root back as id kept it. The caller has just
// kept it as it is, as now: a file that is no longer so is left, and nothing
// changes unless what is there can be put back in turn. A file that was left
// out then or is now stays too, and nothing outside of root is written,
// whatever the links in it lead to. When it fails, it is what it did until
// then.
func (s Store) Restore(ctx context.Context, at string, id, now ID) (Restored, error) {
	then, err := s.tree(id)
	if err != nil {
		return Restored{}, err
	}
	present, err := s.tree(now)
	if err != nil {
		return Restored{}, err
	}
	kept, held, changes := then.byPath(), present.byPath(), compare(then, present)
	if err := s.whole(changes, kept, held); err != nil {
		return Restored{}, err
	}
	root, err := os.OpenRoot(at)
	if err != nil {
		return Restored{}, fmt.Errorf("put back the files of %s: %w", at, err)
	}
	defer func() { _ = root.Close() }()
	// What is new goes first, as a file may stand where a directory was.
	slices.SortStableFunc(changes, func(a, b Change) int {
		switch {
		case a.New == b.New:
			return 0
		case a.New:
			return -1
		}
		return 1
	})
	var done Restored
	for _, c := range changes {
		if ctx.Err() != nil {
			return done, stopped(at, done, changes, context.Cause(ctx))
		}
		var did bool
		if c.New {
			did, err = remove(root, held[c.Path])
		} else {
			did, err = s.write(root, kept[c.Path], held[c.Path])
		}
		switch {
		case err != nil:
			return done, stopped(at, done, changes, fmt.Errorf("%s: %w", c.Path, err))
		case did:
			done.Changed = append(done.Changed, c)
		default:
			done.Left = append(done.Left, c.Path)
		}
	}
	return done, nil
}

func stopped(at string, done Restored, changes []Change, err error) error {
	return fmt.Errorf("put back the files of %s: %d of %d were changed: %w", at, len(done.Changed), len(changes), err)
}

// whole reports whether every content that the changes need or replace can be
// read.
func (s Store) whole(changes []Change, kept, held map[string]entry) error {
	read := map[string]bool{"": true}
	for _, c := range changes {
		for _, hash := range []string{kept[c.Path].Hash, held[c.Path].Hash} {
			if read[hash] {
				continue
			}
			if _, err := s.get(hash); err != nil {
				return fmt.Errorf("read what was kept of %s: %w", c.Path, err)
			}
			read[hash] = true
		}
	}
	return nil
}

// asKept reports whether path still is what held says, nothing for the zero
// entry.
func asKept(root *os.Root, path string, held entry) (bool, error) {
	none := held == entry{}
	for i, c := range path {
		if c != filepath.Separator {
			continue
		}
		info, err := root.Lstat(path[:i])
		if errors.Is(err, fs.ErrNotExist) {
			return none, nil
		}
		if err != nil || !info.IsDir() {
			return false, err
		}
	}
	info, err := root.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return none, nil
	case err != nil || none:
		return false, err
	case held.Link != "":
		if info.Mode().Type() != fs.ModeSymlink {
			return false, nil
		}
		to, err := root.Readlink(path)
		return to == held.Link, err
	case !info.Mode().IsRegular() || info.Mode().Perm() != held.Mode || info.Size() != held.Size:
		return false, nil
	case held.Stamp != "" && stampOf(info) == held.Stamp:
		return true, nil
	}
	content, err := root.ReadFile(path)
	return err == nil && Digest(content) == held.Hash, err
}

// remove deletes a file and the directories it leaves empty, false when it is
// not as held says.
func remove(root *os.Root, held entry) (bool, error) {
	if ok, err := asKept(root, held.Path, held); err != nil || !ok {
		return false, err
	}
	if err := root.Remove(held.Path); err != nil {
		return false, err
	}
	prune(root, filepath.Dir(held.Path))
	return true, nil
}

// prune deletes dir and those above it that are empty.
func prune(root *os.Root, dir string) {
	for ; dir != "."; dir = filepath.Dir(dir) {
		if root.Remove(dir) != nil {
			return
		}
	}
}

// temporary is what the name of a file begins with until it is whole.
const temporary = ".lys-restored-"

// write puts e in place of what held says is there, the zero entry for
// nothing. It is false when something else is.
func (s Store) write(root *os.Root, e, held entry) (bool, error) {
	if ok, err := asKept(root, e.Path, held); err != nil || !ok {
		return false, err
	}
	dir := filepath.Dir(e.Path)
	if err := root.MkdirAll(dir, 0o755); err != nil {
		return false, err
	}
	at := filepath.Join(dir, temporary+rand.Text())
	var err error
	if e.Link != "" {
		err = root.Symlink(e.Link, at)
	} else {
		err = s.writeFile(root, at, e)
	}
	var ok bool
	if err == nil {
		ok, err = asKept(root, e.Path, held)
	}
	if ok && err == nil {
		if err = root.Rename(at, e.Path); err == nil {
			return true, nil
		}
	}
	err = errors.Join(err, root.RemoveAll(at))
	if held == (entry{}) {
		prune(root, dir)
	}
	return false, err
}

func (s Store) writeFile(root *os.Root, at string, e entry) error {
	content, err := s.get(e.Hash)
	if err != nil {
		return err
	}
	file, err := root.OpenFile(at, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, bytes.NewReader(content))
	return errors.Join(err, file.Chmod(e.Mode), file.Close())
}

// Sweep deletes what is in none of ids, and is how many bytes stay.
func (s Store) Sweep(ids []ID) (int64, error) {
	held := map[string]bool{}
	for _, id := range ids {
		t, err := s.tree(id)
		if err != nil {
			return 0, err
		}
		held[string(id)] = true
		for _, e := range t.Files {
			held[e.Hash] = true
		}
	}
	var stays int64
	err := filepath.WalkDir(s.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !held[filepath.Base(filepath.Dir(path))+d.Name()] {
			return os.Remove(path) //nolint:gosec // Only the user writes in the directory of the store.
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		stays += info.Size()
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, fmt.Errorf("delete the files that are no longer kept: %w", err)
	}
	return stays, nil
}

// Frees is how many bytes go with each of ids when they are dropped in their
// order: what none of those after it holds.
func (s Store) Frees(ids []ID) ([]int64, error) {
	frees := make([]int64, len(ids))
	counted := map[string]bool{}
	for i, id := range slices.Backward(ids) {
		if counted[string(id)] {
			continue
		}
		t, err := s.tree(id)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(s.path(string(id)))
		if err != nil {
			return nil, err
		}
		counted[string(id)], frees[i] = true, info.Size()
		for _, e := range t.Files {
			if e.Link == "" && !counted[e.Hash] {
				counted[e.Hash] = true
				frees[i] += e.Size
			}
		}
	}
	return frees, nil
}
