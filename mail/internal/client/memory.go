package client

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"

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

// Remembered is what the window keeps across restarts: the sidebar,
// the view and the filters as the user last set them, the folder they
// last opened, the accounts they folded and where they left the
// dividers.
type Remembered struct {
	Sidebar Sidebar    `json:"sidebar"`
	View    View       `json:"view"`
	Filter  listFilter `json:"filter"`
	Opened  place      `json:"opened"`
	Folded  []string   `json:"folded,omitempty"`
	Panes   Panes      `json:"panes"`
}

type place struct {
	Account string `json:"account,omitempty"`
	Folder  string `json:"folder,omitempty"`
}

func placeOf(s Source) place { return place{Account: s.Account(), Folder: s.Folder()} }

func (p place) source() Source {
	if p.Account == "" {
		return Unified()
	}
	return FolderOf(p.Account, p.Folder)
}

// Panes are where the user left each layout's dividers, in pixels at
// scale 1 from the window's leading or top edge: the sidebar's width
// and the list's width or height. Zero is where the window opens it.
type Panes struct {
	WideSidebar    int `json:"wide_sidebar,omitempty"`
	WideList       int `json:"wide_list,omitempty"`
	StackedSidebar int `json:"stacked_sidebar,omitempty"`
	StackedList    int `json:"stacked_list,omitempty"`
	NarrowList     int `json:"narrow_list,omitempty"`
}

func (r Remembered) valid() error {
	switch {
	case (r.Opened.Account == "") != (r.Opened.Folder == ""):
		return fmt.Errorf("the folder opened is %+v, an account without a folder or a folder without an account", r.Opened)
	case slices.ContainsFunc([]int{r.Panes.WideSidebar, r.Panes.WideList, r.Panes.StackedSidebar, r.Panes.StackedList, r.Panes.NarrowList}, func(px int) bool { return px < 0 }):
		return fmt.Errorf("the panes are %+v, a size below zero", r.Panes)
	case slices.Contains(r.Folded, ""):
		return fmt.Errorf("the folded accounts %q name an account without an ID", r.Folded)
	}
	return nil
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

// StateFile is a Memory in a JSON file; with no file Recall answers
// nothing remembered and an error wrapping fs.ErrNotExist.
type StateFile struct{ Path string }

// StateIn is the StateFile in the client's state directory dir.
func StateIn(dir string) StateFile { return StateFile{Path: filepath.Join(dir, stateName)} }

func (f StateFile) Recall() (Remembered, error) {
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return Remembered{}, fmt.Errorf("mail: read what the window remembers: %w", err)
	}
	var r Remembered
	if err := json.Unmarshal(data, &r); err != nil {
		return Remembered{}, fmt.Errorf("mail: read what the window remembers from %s: %w", f.Path, err)
	}
	if err := r.valid(); err != nil {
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

const keepDelay = 500 * time.Millisecond

func (c *Client) keep(change func(*Remembered)) {
	was := c.remembered
	change(&c.remembered)
	if c.unkept != nil || reflect.DeepEqual(was, c.remembered) {
		return
	}
	c.unkept = c.cfg.Host.After(keepDelay, c.write)
}

func (c *Client) write() {
	c.unkept = nil
	if err := c.cfg.Memory.Keep(c.remembered); err != nil {
		c.cfg.Log.Printf("mail: %v", err)
	}
}

func (c *Client) flush() {
	if stop := c.unkept; stop != nil {
		stop()
		c.write()
	}
}
