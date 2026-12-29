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
	"slices"
	"strings"
	"sync"

	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/gitignore"
	"github.com/stubbedev/lys/lib/kernfs"
)

// The rules that the tools claim, which other tools that touch files claim
// too.
const (
	RuleRead  = "read"
	RuleWrite = "write"
)

// Kit makes the tools. The sessions it makes them for take turns at each
// file.
func Kit() tool.Kit {
	k := &kit{locks: map[string]*lock{}}
	return func(_ context.Context, place tool.Place) (tool.Set, error) {
		f := files{kit: k, place: place}
		return tool.Set{Tools: []tool.Tool{f.read(), f.search(), f.edit(), f.write()}}, nil
	}
}

type lock struct {
	sync.Mutex
	users int
}

type kit struct {
	mu    sync.Mutex
	locks map[string]*lock
}

// lock keeps every other change of path waiting until unlock.
func (k *kit) lock(path string) (unlock func()) {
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
	*kit
	place tool.Place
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

// processes is where the kernel shows the environment and the memory of every
// program of the user, secrets among them.
const processes = kernfs.Proc

// ReadEffect is what reading paths, with what is below them, is taken for: it
// is asked about where the secrets of other programs are.
func ReadEffect(paths ...string) op.Effect {
	for _, path := range paths {
		if Within(processes, path) || Within(path, processes) {
			return op.Destructive
		}
	}
	return op.Read
}

// ReadClaim is that the paths are read.
func ReadClaim(paths ...string) tool.Claim {
	return tool.Claim{Rule: RuleRead, Effect: ReadEffect(paths...), Files: op.Files{Reads: paths}}
}

// WriteClaim is that a file is written, which is asked about outside the
// workspace, and each time in what git keeps of one: the configuration and
// the hooks there name programs that the next git command runs.
func WriteClaim(root, path string) tool.Claim {
	kept := slices.Contains(strings.Split(path, string(filepath.Separator)), gitignore.Dir)
	effect := op.Write
	if kept || !Within(root, path) {
		effect = op.Destructive
	}
	return tool.Claim{Rule: RuleWrite, Effect: effect, EachTime: kept, Files: op.Files{Changes: []string{path}}}
}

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
