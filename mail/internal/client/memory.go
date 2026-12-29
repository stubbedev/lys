package client

import (
	"fmt"
	"slices"

	"github.com/stubbedev/lys/desktop/shell/remember"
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
	return remember.Text(s, sidebarNames[:], "the sidebar state")
}

func (s *Sidebar) UnmarshalText(text []byte) error {
	return remember.Parse(text, sidebarNames[:], "the sidebar", s)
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
	return remember.Text(v, viewNames[:], "the view")
}

func (v *View) UnmarshalText(text []byte) error {
	return remember.Parse(text, viewNames[:], "the view", v)
}

func (v View) flipped() View {
	if v == Flat {
		return Threaded
	}
	return Flat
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

func (r Remembered) Valid() error {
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
