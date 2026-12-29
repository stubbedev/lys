package client

import (
	"fmt"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/shell/panes"
	"github.com/stubbedev/lys/desktop/shell/remember"
)

// PlaceKind is what is listed of a Place.
type PlaceKind uint8

const (
	PlaceAll PlaceKind = iota
	// PlaceDays is the birthdays and anniversaries to come.
	PlaceDays
	// PlaceDuplicates is the people who may be the same.
	PlaceDuplicates
	PlaceGroup
	PlaceBook
)

var placeNames = []string{PlaceAll: "all", PlaceDays: "days", PlaceDuplicates: "duplicates", PlaceGroup: "group", PlaceBook: "book"}

// MarshalText implements encoding.TextMarshaler.
func (k PlaceKind) MarshalText() ([]byte, error) {
	return remember.Text(k, placeNames, "what is listed")
}

// UnmarshalText implements encoding.TextUnmarshaler.
func (k *PlaceKind) UnmarshalText(text []byte) error {
	return remember.Parse(text, placeNames, "what is listed", k)
}

// Place is what the sidebar has a row for: the people of the group or of the
// address book of that ID, or others by kind alone. The zero Place is everyone.
type Place struct {
	Kind PlaceKind `json:"kind"`
	ID   string    `json:"id,omitempty"`
}

func groupPlace(id contactsapi.GroupID) Place { return Place{Kind: PlaceGroup, ID: string(id)} }

func bookPlace(id contactsapi.BookID) Place { return Place{Kind: PlaceBook, ID: string(id)} }

// filter is which people the place has.
func (p Place) filter() contactsapi.Filter {
	switch p.Kind {
	case PlaceGroup:
		return contactsapi.Filter{Group: contactsapi.GroupID(p.ID)}
	case PlaceBook:
		return contactsapi.Filter{Book: contactsapi.BookID(p.ID)}
	default:
		return contactsapi.Filter{}
	}
}

// Remembered is what the window keeps across restarts.
type Remembered struct {
	Place Place `json:"place"`
	panes.Remembered
}

// Valid implements remember.File's check.
func (r Remembered) Valid() error {
	if named := r.Place.Kind >= PlaceGroup; named != (r.Place.ID != "") {
		return fmt.Errorf("the people of %s are listed by the id %q", placeNames[r.Place.Kind], r.Place.ID)
	}
	return r.Remembered.Valid()
}
