package client

import (
	"fmt"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/notes/notesapi"
)

// PlaceKind is what the notes of a Place have in common.
type PlaceKind uint8

const (
	PlaceAll PlaceKind = iota
	// PlaceToday is the notes changed today.
	PlaceToday
	PlacePinned
	PlaceFolder
	PlaceTag
)

var placeNames = []string{PlaceAll: "all", PlaceToday: "today", PlacePinned: "pinned", PlaceFolder: "folder", PlaceTag: "tag"}

func (k PlaceKind) MarshalText() ([]byte, error) {
	return remember.Text(k, placeNames, "the notes that are listed")
}

func (k *PlaceKind) UnmarshalText(text []byte) error {
	return remember.Parse(text, placeNames, "the notes that are listed", k)
}

// Place is what the sidebar has a row for: the notes of a folder or a tag of
// that name, or others by kind alone. The zero Place is all notes.
type Place struct {
	Kind PlaceKind `json:"kind"`
	Name string    `json:"name,omitempty"`
}

// view is the notes of the place at the time of now.
func (p Place) view(now time.Time) notesapi.View {
	switch p.Kind {
	case PlaceToday:
		midnight, _ := i18n.RecentDays(now)
		return notesapi.View{Kind: notesapi.All, Since: midnight.UnixNano()}
	case PlacePinned:
		return notesapi.View{Kind: notesapi.Pinned}
	case PlaceFolder:
		return notesapi.View{Kind: notesapi.Within, Name: p.Name}
	case PlaceTag:
		return notesapi.View{Kind: notesapi.Tagged, Name: p.Name}
	default:
		return notesapi.View{Kind: notesapi.All}
	}
}

// Pane is whether a pane shows beside the others.
type Pane uint8

const (
	PaneShown Pane = iota
	PaneHidden
)

var paneNames = []string{PaneShown: "shown", PaneHidden: "hidden"}

func (p Pane) MarshalText() ([]byte, error) { return remember.Text(p, paneNames, "a pane") }

func (p *Pane) UnmarshalText(text []byte) error {
	return remember.Parse(text, paneNames, "a pane", p)
}

// Remembered is what the window keeps across restarts.
type Remembered struct {
	Place Place `json:"place"`
	// Sidebar shows only beside a List that does.
	Sidebar Pane `json:"sidebar"`
	List    Pane `json:"list"`
	// The widths are in pixels at scale 1, 0 for those the window opens with.
	SidebarWidth int `json:"sidebar_width,omitempty"`
	ListWidth    int `json:"list_width,omitempty"`
}

// Valid implements remember.File's check.
func (r Remembered) Valid() error {
	if r.SidebarWidth < 0 || r.ListWidth < 0 {
		return fmt.Errorf("the panes are %d and %d wide", r.SidebarWidth, r.ListWidth)
	}
	if named := r.Place.Kind == PlaceFolder || r.Place.Kind == PlaceTag; named != (r.Place.Name != "") {
		return fmt.Errorf("the notes of %s are listed by the name %q", placeNames[r.Place.Kind], r.Place.Name)
	}
	return nil
}
