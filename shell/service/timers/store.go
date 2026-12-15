package timers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/stubbedev/lys/lib/atomicfile"
)

// SavedReminder is a reminder as it outlives the shell: its label, when
// it was set and when it fires.
type SavedReminder struct {
	Label   string    `json:"label"`
	Started time.Time `json:"started"`
	At      time.Time `json:"at"`
}

// ReminderStore keeps the reminders running across restarts: Save
// replaces what Load reads.
type ReminderStore interface {
	Load() ([]SavedReminder, error)
	Save(reminders []SavedReminder) error
}

// RemindersFileName is the reminders' file in the shell's data
// directory.
const RemindersFileName = "reminders.json"

// remindersVersion is the reminders file's format.
const remindersVersion = 1

// FileStore keeps the reminders in a JSON file, replaced atomically, so
// it can be synced or edited elsewhere.
type FileStore struct{ path string }

// NewFileStore keeps the reminders at path.
func NewFileStore(path string) FileStore { return FileStore{path: path} }

type remindersFile struct {
	Version   int             `json:"version"`
	Reminders []SavedReminder `json:"reminders"`
}

// Load implements ReminderStore: none while the file does not exist.
func (f FileStore) Load() ([]SavedReminder, error) {
	data, err := os.ReadFile(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the reminders %s: %w", f.path, err)
	}
	var file remindersFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("parse the reminders %s: %w", f.path, err)
	}
	if file.Version != remindersVersion {
		return nil, fmt.Errorf("the reminders %s are version %d, this shell reads %d", f.path, file.Version, remindersVersion)
	}
	return file.Reminders, nil
}

// Save implements ReminderStore, making the directory as needed.
func (f FileStore) Save(reminders []SavedReminder) error {
	if reminders == nil {
		reminders = []SavedReminder{}
	}
	data, err := json.MarshalIndent(remindersFile{Version: remindersVersion, Reminders: reminders}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode the reminders: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		return fmt.Errorf("save the reminders %s: %w", f.path, err)
	}
	if err := atomicfile.WriteFile(f.path, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("save the reminders %s: %w", f.path, err)
	}
	return nil
}
