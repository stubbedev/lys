// Package files is the tools that read, search, edit and write files.
package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/xdg"
)

// The rules that the tools claim, which other tools that touch files claim
// too.
const (
	RuleRead  = "read"
	RuleWrite = "write"
)

// Files is the files that the tools of all sessions change, which take turns
// at each.
type Files struct {
	env   xdg.Env
	mu    sync.Mutex
	locks map[string]*lock
}

// New is the files of the user of env. What is private to them is asked
// about.
func New(env xdg.Env) *Files { return &Files{env: env, locks: map[string]*lock{}} }

// Kit makes the tools.
func (k *Files) Kit(_ context.Context, place tool.Place) (tool.Set, error) {
	f := files{Files: k, place: place, bounds: NewBounds(place, k.env)}
	return tool.Set{Tools: []tool.Tool{f.read(), f.search(), f.edit(), f.write()}}, nil
}

type lock struct {
	sync.Mutex
	users int
}

// lock keeps every other change of path waiting until unlock.
func (k *Files) lock(path string) (unlock func()) {
	k.mu.Lock()
	l := k.locks[path]
	if l == nil {
		l = &lock{}
		k.locks[path] = l
	}
	l.users++
	k.mu.Unlock()
	l.Lock()
	return func() {
		l.Unlock()
		k.mu.Lock()
		defer k.mu.Unlock()
		if l.users--; l.users == 0 {
			delete(k.locks, path)
		}
	}
}

type files struct {
	*Files
	place  tool.Place
	bounds Bounds
}

// Resolve is the path a model means by name: from the directory from, and
// with the links on its way followed as far as it exists, so that rules are
// held to the file itself.
func Resolve(from, name string) (string, error) {
	if name == "" {
		return "", errors.New("the path is empty")
	}
	if strings.ContainsRune(name, 0) {
		return "", errors.New("the path holds a zero byte")
	}
	if !filepath.IsAbs(name) {
		name = filepath.Join(from, name)
	}
	name = filepath.Clean(name)
	missing := ""
	for at := name; ; at = filepath.Dir(at) {
		real, err := filepath.EvalSymlinks(at)
		if err == nil {
			return filepath.Join(real, missing), nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("follow the path: %w", err)
		}
		if _, err := os.Lstat(at); err == nil {
			return "", fmt.Errorf("%s is a link to nothing", at)
		}
		missing = filepath.Join(filepath.Base(at), missing)
	}
}

// Within reports a path that is dir or below it.
func Within(dir, path string) bool {
	below, err := filepath.Rel(dir, path)
	return err == nil && below != ".." && !strings.HasPrefix(below, "../")
}

// Shown is a path as the user knows it: from the workspace when it is in it.
func Shown(root, path string) string {
	if !Within(root, path) {
		return path
	}
	return strings.TrimPrefix(path, root+"/")
}

func (f files) resolve(name string) (string, error) { return Resolve(f.place.Root, name) }

func (f files) shown(path string) string { return Shown(f.place.Root, path) }

// version tells one content of a file from another.
func version(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// act says what is done to path, for the user to allow.
func (f files) act(message, path string, more ...i18n.Arg) string {
	return locale.Text(message, append(more, i18n.Str("path", f.shown(path)))...)
}

func count(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}
