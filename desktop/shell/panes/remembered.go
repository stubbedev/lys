package panes

import (
	"fmt"

	"github.com/stubbedev/lys/desktop/shell/remember"
)

// Pane is whether a pane shows beside the others.
type Pane uint8

// A pane shows, or it is hidden.
const (
	PaneShown Pane = iota
	PaneHidden
)

var paneNames = []string{PaneShown: "shown", PaneHidden: "hidden"}

// MarshalText implements encoding.TextMarshaler.
func (p Pane) MarshalText() ([]byte, error) { return remember.Text(p, paneNames, "a pane") }

// UnmarshalText implements encoding.TextUnmarshaler.
func (p *Pane) UnmarshalText(text []byte) error {
	return remember.Parse(text, paneNames, "a pane", p)
}

// Remembered is how the panes were left, for a window to keep across restarts
// with what else it does.
type Remembered struct {
	// Sidebar shows only beside a List that does.
	Sidebar Pane `json:"sidebar"`
	List    Pane `json:"list"`
	// The widths are in pixels at scale 1, 0 for those the window opens with.
	SidebarWidth int `json:"sidebar_width,omitempty"`
	ListWidth    int `json:"list_width,omitempty"`
}

// Valid refuses widths that are none.
func (r Remembered) Valid() error {
	if r.SidebarWidth < 0 || r.ListWidth < 0 {
		return fmt.Errorf("the panes are %d and %d wide", r.SidebarWidth, r.ListWidth)
	}
	return nil
}
