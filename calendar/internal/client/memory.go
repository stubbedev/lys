package client

import (
	"errors"
	"fmt"

	"github.com/stubbedev/lys/desktop/shell/remember"
)

// Sidebar is whether the calendars show beside the views.
type Sidebar uint8

const (
	SidebarShown Sidebar = iota
	SidebarHidden
)

var sidebarNames = []string{SidebarShown: "shown", SidebarHidden: "hidden"}

func (s Sidebar) MarshalText() ([]byte, error) {
	return remember.Text(s, sidebarNames, "the sidebar state")
}

func (s *Sidebar) UnmarshalText(text []byte) error {
	return remember.Parse(text, sidebarNames, "the sidebar", s)
}

// Declined is whether events the user stays away from show, struck out.
type Declined uint8

const (
	DeclinedShown Declined = iota
	DeclinedHidden
)

var declinedNames = []string{DeclinedShown: "shown", DeclinedHidden: "hidden"}

func (d Declined) MarshalText() ([]byte, error) {
	return remember.Text(d, declinedNames, "what shows of declined events")
}

func (d *Declined) UnmarshalText(text []byte) error {
	return remember.Parse(text, declinedNames, "what shows of declined events", d)
}

// Remembered is what the window keeps across restarts.
type Remembered struct {
	View     viewKind `json:"view"`
	Sidebar  Sidebar  `json:"sidebar"`
	Declined Declined `json:"declined"`
	// SidebarWidth is in pixels at scale 1, 0 for where the window opens it,
	// and Hour is an hour's height, 0 for the grid's own.
	SidebarWidth int     `json:"sidebar_width,omitempty"`
	Hour         float64 `json:"hour,omitempty"`
	// Groups is what the todos of a scope stand together by, where the user
	// chose.
	Groups map[todoScope]grouping `json:"todo_groups,omitempty"`
	// Layouts is how the todos of a scope are laid out, where the user chose.
	Layouts map[todoScope]todoLayout `json:"todo_layouts,omitempty"`
	// Sorts is their order, and Sieves which of them show.
	Sorts  map[todoScope]sorting `json:"todo_sorts,omitempty"`
	Sieves map[todoScope]sieve   `json:"todo_filters,omitempty"`
}

// Valid implements remember.File's check.
func (r Remembered) Valid() error {
	if r.SidebarWidth < 0 {
		return fmt.Errorf("the sidebar is %d wide", r.SidebarWidth)
	}
	if !(r.Hour >= 0) {
		return errors.New("an hour has no height")
	}
	return nil
}
