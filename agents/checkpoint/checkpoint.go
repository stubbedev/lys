// Package checkpoint keeps what the files of a project held at one time, to
// put them back. It keeps them itself, by their contents, and neither runs
// git nor touches what git keeps. What git ignores is not kept, nor is a file
// that holds a secret.
package checkpoint

import (
	"bytes"
	"cmp"
	"context"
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
	sum := sha256.Sum256(content)
	found := entry{Path: path, Mode: info.Mode().Perm(), Hash: hex.EncodeToString(sum[:]), Stamp: stamp}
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

func (s Store) put(hash string, content []byte) error {
	if s.has(hash, int64(len(content))) {
		return nil
	}
	path := s.path(hash)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return atomicfile.WriteFile(path, content, 0o600)
}

func (s Store) get(hash string) ([]byte, error) {
	if sum, err := hex.DecodeString(hash); err != nil || len(sum) != sha256.Size {
		return nil, fmt.Errorf("%q names nothing that was kept", hash)
	}
	content, err := os.ReadFile(s.path(hash))
	if err != nil {
		return nil, err
	}
	if sum := sha256.Sum256(content); hex.EncodeToString(sum[:]) != hash {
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

// Take keeps the files of the project at root but those that secret reports.
// Files that did not change since last, "" for none, are not read again.
func (s Store) Take(ctx context.Context, at string, last ID, secret func(content []byte) bool) (ID, error) {
	id, err := s.take(ctx, at, last, secret)
	if err != nil {
		return "", fmt.Errorf("keep the files of %s: %w", at, err)
	}
	return id, nil
}

func (s Store) take(ctx context.Context, at string, last ID, secret func([]byte) bool) (ID, error) {
	root, err := os.OpenRoot(at)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	var known map[string]entry
	if last != "" {
		// Without it every file is read, which is as good.
		if before, err := s.tree(last); err == nil {
			known = before.byPath()
		}
	}
	held, err := read(ctx, root, at, secret, known, s.has, s.put)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(held)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	id := hex.EncodeToString(sum[:])
	return ID(id), s.put(id, data)
}

// Change is a file that is not as it was kept.
type Change struct {
	Path string
	// Gone is a file that was kept and is not there, and New one that is
	// there and was not then: putting the project back deletes it.
	Gone, New bool
}

// Changes are the files of the project at root that Restore would change.
func (s Store) Changes(ctx context.Context, at string, id ID, secret func(content []byte) bool) ([]Change, error) {
	root, err := os.OpenRoot(at)
	if err != nil {
		return nil, fmt.Errorf("compare the files of %s: %w", at, err)
	}
	defer func() { _ = root.Close() }()
	changes, _, err := s.changes(ctx, root, at, id, secret)
	if err != nil {
		return nil, fmt.Errorf("compare the files of %s: %w", at, err)
	}
	return changes, nil
}

func (s Store) changes(ctx context.Context, root *os.Root, at string, id ID, secret func([]byte) bool) ([]Change, map[string]entry, error) {
	then, err := s.tree(id)
	if err != nil {
		return nil, nil, err
	}
	kept := then.byPath()
	now, err := read(ctx, root, at, secret, kept, func(string, int64) bool { return true }, func(string, []byte) error { return nil })
	if err != nil {
		return nil, nil, err
	}
	there := now.byPath()
	var out []Change
	for _, e := range then.Files {
		held, ok := there[e.Path]
		switch {
		case !ok && now.leaves(e.Path):
		case !ok:
			out = append(out, Change{Path: e.Path, Gone: true})
		case !held.same(e):
			out = append(out, Change{Path: e.Path})
		}
	}
	for _, e := range now.Files {
		if _, ok := kept[e.Path]; !ok && !then.leaves(e.Path) {
			out = append(out, Change{Path: e.Path, New: true})
		}
	}
	slices.SortFunc(out, func(a, b Change) int { return cmp.Compare(a.Path, b.Path) })
	return out, kept, nil
}

// Restore puts the project at root back as id kept it, and is what it
// changed. A file that was left out then or is now stays as it is, and
// nothing outside of root is written, whatever the links in it lead to.
func (s Store) Restore(ctx context.Context, at string, id ID, secret func(content []byte) bool) ([]Change, error) {
	done, err := s.restore(ctx, at, id, secret)
	if err != nil {
		return done, fmt.Errorf("put back the files of %s: %w", at, err)
	}
	return done, nil
}

func (s Store) restore(ctx context.Context, at string, id ID, secret func([]byte) bool) ([]Change, error) {
	root, err := os.OpenRoot(at)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	changes, kept, err := s.changes(ctx, root, at, id, secret)
	if err != nil {
		return nil, err
	}
	contents := map[string]bool{}
	for _, c := range changes {
		if e := kept[c.Path]; !c.New && e.Link == "" && !contents[e.Hash] {
			if _, err := s.get(e.Hash); err != nil {
				return nil, err
			}
			contents[e.Hash] = true
		}
	}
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
	for i, c := range changes {
		if ctx.Err() != nil {
			return changes[:i], context.Cause(ctx)
		}
		if c.New {
			err = remove(root, c.Path)
		} else {
			err = s.write(root, kept[c.Path])
		}
		if err != nil {
			return changes[:i], fmt.Errorf("%s: %w", c.Path, err)
		}
	}
	return changes, nil
}

// remove deletes a file and the directories it leaves empty.
func remove(root *os.Root, path string) error {
	if err := root.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for dir := filepath.Dir(path); dir != "."; dir = filepath.Dir(dir) {
		if root.Remove(dir) != nil {
			return nil
		}
	}
	return nil
}

// temporary is what a file is called until it is whole.
const temporary = ".lys-restored"

func (s Store) write(root *os.Root, e entry) error {
	if err := root.MkdirAll(filepath.Dir(e.Path), 0o755); err != nil {
		return err
	}
	at := e.Path + temporary
	if err := root.Remove(at); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var err error
	if e.Link != "" {
		err = root.Symlink(e.Link, at)
	} else {
		err = s.writeFile(root, at, e)
	}
	if err == nil {
		err = root.Rename(at, e.Path)
	}
	if err != nil {
		return errors.Join(err, root.RemoveAll(at))
	}
	return nil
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

// Sweep deletes what is in none of ids.
func (s Store) Sweep(ids []ID) error {
	held := map[string]bool{}
	for _, id := range ids {
		t, err := s.tree(id)
		if err != nil {
			return err
		}
		held[string(id)] = true
		for _, e := range t.Files {
			held[e.Hash] = true
		}
	}
	err := filepath.WalkDir(s.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if held[filepath.Base(filepath.Dir(path))+d.Name()] {
			return nil
		}
		return os.Remove(path) //nolint:gosec // Only the user writes in the directory of the store.
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("delete the files that are no longer kept: %w", err)
	}
	return nil
}
