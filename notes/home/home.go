// Package home finds the folder that the user has the notes in, and moves them to
// another.
package home

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/notes/folder"
	"github.com/stubbedev/lys/notes/notesapi"
)

// Usual is the name of the folder that notes are in unless another was chosen.
const Usual = ""

// Home is a folder that notes are in.
type Home struct {
	folder.Folder
	// Name tells it from others: Usual, or else its path.
	Name string
}

// Given is a folder that was named to the program, and is never another.
type Given struct{ Dir string }

// Open is the folder that was given, and none that is chosen.
func (g Given) Open(choice string) (Home, error) {
	if choice != Usual {
		return Home{}, notesapi.ErrFolderGiven
	}
	f, err := folder.Open(g.Dir)
	return Home{Folder: f, Name: Usual}, err
}

// Keep refuses to choose another folder.
func (Given) Keep(string) error { return notesapi.ErrFolderGiven }

// Chosen is the folder that the user chooses.
type Chosen struct {
	// Usual is where notes are unless another folder is chosen.
	Usual string
	// User is the home directory of the user, which a choice may call "~".
	User string
	// Save keeps a choice for the next start.
	Save func(choice string) error
}

// Open is the folder of a choice, which is there, or the usual one, which is made
// where there is none yet.
func (c Chosen) Open(choice string) (Home, error) {
	if choice == Usual {
		f, err := folder.Make(c.Usual)
		return Home{Folder: f, Name: Usual}, err
	}
	at := xdg.ExpandHome(choice, c.User)
	if !filepath.IsAbs(at) {
		return Home{}, fmt.Errorf("open the folder of the notes: %q is not a whole path", choice)
	}
	f, err := folder.Open(at)
	if err != nil {
		return Home{}, err
	}
	name := f.Path("")
	usual, err := filepath.EvalSymlinks(c.Usual)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return Home{}, fmt.Errorf("find the usual folder of the notes: %w", err)
	case usual == name:
		name = Usual
	}
	return Home{Folder: f, Name: name}, nil
}

// Keep keeps a choice for the next start.
func (c Chosen) Keep(choice string) error {
	if err := c.Save(choice); err != nil {
		return fmt.Errorf("%w: %w", notesapi.ErrNotKept, err)
	}
	return nil
}
