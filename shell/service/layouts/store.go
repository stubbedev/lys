package layouts

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/xdg"
)

// FileName is the saved layout's file in the shell's state directory.
const FileName = "layout.json"

// ErrNoLayout is a restore with no layout saved.
var ErrNoLayout = errors.New("no layout is saved")

// FileStore keeps the layout in a JSON file, replaced atomically.
type FileStore struct{ path string }

// NewFileStore keeps the layout at path.
func NewFileStore(path string) FileStore { return FileStore{path: path} }

// StatePath is FileName in the shell's state directory under env,
// $XDG_STATE_HOME/lys-shell.
func StatePath(env xdg.Env) (string, error) {
	dir, ok := env.StateDir(identity.Name)
	if !ok {
		return "", errors.New("find the shell's state directory: neither XDG_STATE_HOME nor HOME holds an absolute path")
	}
	return filepath.Join(dir, FileName), nil
}

// Load implements Store.
func (f FileStore) Load() (Layout, error) {
	data, err := os.ReadFile(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return Layout{}, fmt.Errorf("%w: %s does not exist", ErrNoLayout, f.path)
	}
	if err != nil {
		return Layout{}, fmt.Errorf("read the saved layout %s: %w", f.path, err)
	}
	l, err := Parse(data)
	if err != nil {
		return Layout{}, fmt.Errorf("read the saved layout %s: %w", f.path, err)
	}
	return l, nil
}

// Save implements Store, making the directory as needed.
func (f FileStore) Save(l Layout) error {
	data, err := l.Encode()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		return fmt.Errorf("save the layout %s: %w", f.path, err)
	}
	if err := atomicfile.WriteFile(f.path, data, 0o600); err != nil {
		return fmt.Errorf("save the layout %s: %w", f.path, err)
	}
	return nil
}
