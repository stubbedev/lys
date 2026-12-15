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
	Version int     `json:"version"`
	Session Session `json:"session"`
}

// Load implements Store: none while the file does not exist.
func (f FileStore) Load() (Session, bool, error) {
	data, err := os.ReadFile(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, fmt.Errorf("read the Focus session %s: %w", f.path, err)
	}
	var file sessionFile
	if err := json.Unmarshal(data, &file); err != nil {
		return Session{}, false, fmt.Errorf("parse the Focus session %s: %w", f.path, err)
	}
	if file.Version != sessionVersion {
		return Session{}, false, fmt.Errorf("the Focus session %s is version %d, this shell reads %d", f.path, file.Version, sessionVersion)
	}
	return file.Session, true, nil
}

// Save implements Store, making the directory as needed.
func (f FileStore) Save(s Session) error {
	data, err := json.MarshalIndent(sessionFile{Version: sessionVersion, Session: s}, "", "  ")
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

// Clear implements Store: no file is none to clear.
func (f FileStore) Clear() error {
	if err := os.Remove(f.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("clear the Focus session %s: %w", f.path, err)
	}
	return nil
}
