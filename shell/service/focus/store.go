package focus

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/stubbedev/lys/lib/atomicfile"
)

// SessionFileName is the session's file in the shell's state directory.
const SessionFileName = "focus-session.json"

// sessionVersion is the session file's format.
const sessionVersion = 1

// FileStore keeps the session in a JSON file, replaced atomically.
type FileStore struct{ path string }

// NewFileStore keeps the session at path.
func NewFileStore(path string) FileStore { return FileStore{path: path} }

type sessionFile struct {
	Version int `json:"version"`
	Kept
}

// Load implements Store: nothing while the file does not exist.
func (f FileStore) Load() (Kept, error) {
	data, err := os.ReadFile(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return Kept{}, nil
	}
	if err != nil {
		return Kept{}, fmt.Errorf("read the Focus session %s: %w", f.path, err)
	}
	var file sessionFile
	if err := json.Unmarshal(data, &file); err != nil {
		return Kept{}, fmt.Errorf("parse the Focus session %s: %w", f.path, err)
	}
	if file.Version != sessionVersion {
		return Kept{}, fmt.Errorf("the Focus session %s is version %d, this shell reads %d", f.path, file.Version, sessionVersion)
	}
	return file.Kept, nil
}

// Save implements Store, making the directory as needed; the file goes when
// there is nothing to keep.
func (f FileStore) Save(k Kept) error {
	if k.Session == nil && len(k.Left) == 0 {
		return f.clear()
	}
	data, err := json.MarshalIndent(sessionFile{Version: sessionVersion, Kept: k}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode the Focus session: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		return fmt.Errorf("save the Focus session %s: %w", f.path, err)
	}
	if err := atomicfile.WriteFile(f.path, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("save the Focus session %s: %w", f.path, err)
	}
	return nil
}

func (f FileStore) clear() error {
	if err := os.Remove(f.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("clear the Focus session %s: %w", f.path, err)
	}
	return nil
}
