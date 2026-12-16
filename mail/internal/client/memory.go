package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/stubbedev/lys/lib/atomicfile"
)

// Sidebar is whether the folders sidebar shows beside the messages,
// as the user last chose; hidden until they choose.
type Sidebar uint8

const (
	SidebarHidden Sidebar = iota
	SidebarShown
)

var sidebarNames = [...]string{SidebarHidden: "hidden", SidebarShown: "shown"}

func (s Sidebar) MarshalText() ([]byte, error) {
	return enumText(s, sidebarNames[:], "the sidebar state")
}

func (s *Sidebar) UnmarshalText(text []byte) error {
	return parseEnum(text, sidebarNames[:], "the sidebar", s)
}

func (s Sidebar) flipped() Sidebar {
	if s == SidebarShown {
		return SidebarHidden
	}
	return SidebarShown
}

// View is whether the messages show grouped into threads, as the user
// last chose; threaded until they choose.
type View uint8

const (
	Threaded View = iota
	Flat
)

var viewNames = [...]string{Threaded: "threaded", Flat: "flat"}

func (v View) MarshalText() ([]byte, error) {
	return enumText(v, viewNames[:], "the view")
}

func (v *View) UnmarshalText(text []byte) error {
	return parseEnum(text, viewNames[:], "the view", v)
}

func (v View) flipped() View {
	if v == Flat {
		return Threaded
	}
	return Flat
}

func enumText[T ~uint8](v T, names []string, what string) ([]byte, error) {
	if int(v) >= len(names) {
		return nil, fmt.Errorf("mail: no name for %s %d", what, v)
	}
	return []byte(names[v]), nil
}

func parseEnum[T ~uint8](text []byte, names []string, what string, into *T) error {
	for v := range T(len(names)) {
		if names[v] == string(text) {
			*into = v
			return nil
		}
	}
	return fmt.Errorf("mail: %s is %q, not one of %v", what, text, names)
}

// Remembered is what the window keeps across restarts.
type Remembered struct {
	Sidebar Sidebar `json:"sidebar"`
	View    View    `json:"view"`
}

// Memory keeps what the window remembers.
type Memory interface {
	Recall() (Remembered, error)
	Keep(r Remembered) error
}

const (
	stateName     = "window.json"
	stateDirMode  = 0o700
	stateFileMode = 0o600
)

// StateFile is a Memory in a JSON file; no file is nothing remembered
// yet.
type StateFile struct{ Path string }

// StateIn is the StateFile in the client's state directory dir.
func StateIn(dir string) StateFile { return StateFile{Path: filepath.Join(dir, stateName)} }

func (f StateFile) Recall() (Remembered, error) {
	data, err := os.ReadFile(f.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return Remembered{}, nil
	}
	if err != nil {
		return Remembered{}, fmt.Errorf("mail: read what the window remembers: %w", err)
	}
	var r Remembered
	if err := json.Unmarshal(data, &r); err != nil {
		return Remembered{}, fmt.Errorf("mail: read what the window remembers from %s: %w", f.Path, err)
	}
	return r, nil
}

func (f StateFile) Keep(r Remembered) error {
	data, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("mail: remember %+v: %w", r, err)
	}
	if err := os.MkdirAll(filepath.Dir(f.Path), stateDirMode); err != nil {
		return fmt.Errorf("mail: remember the window in %s: %w", f.Path, err)
	}
	if err := atomicfile.WriteFile(f.Path, data, stateFileMode); err != nil {
		return fmt.Errorf("mail: remember the window in %s: %w", f.Path, err)
	}
	return nil
}
