// Package adopt takes over the folder of contacts that lys-shell read before
// lys-contacts did, once.
package adopt

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/service"
	"github.com/stubbedev/lys/lib/xdg"
)

// Books is what the folders go to; a service.Service is one.
type Books interface {
	Books(ctx context.Context) ([]contactsapi.Book, error)
	AddBook(ctx context.Context, n contactsapi.NewBook) (contactsapi.AddedBook, error)
}

// Marks remember which folders were taken over, so that one the user removes
// stays removed; sqlitedb.Marks do.
type Marks interface {
	Marked(ctx context.Context, folder string) (bool, error)
	Mark(ctx context.Context, folder string) error
}

// Adopter takes over what the shell read.
type Adopter struct {
	To    Books
	Marks Marks
	// Home is what ~ stands for.
	Home string
}

// Folder adds the folder that the shell's configuration still names, and each
// under it that has contacts, as the shell read them, those that were not added
// before.
func (a Adopter) Folder(ctx context.Context, value any) error {
	root, ok := value.(string)
	if !ok {
		return fmt.Errorf("the folder of contacts is no path: %v", value)
	}
	if root == "" {
		return nil
	}
	root = xdg.ExpandHome(root, a.Home)
	folders, err := holding(root)
	errs := []error{err}
	there, err := a.To.Books(ctx)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, f := range folders {
		errs = append(errs, a.add(ctx, f, there))
	}
	return errors.Join(errs...)
}

func (a Adopter) add(ctx context.Context, folder string, there []contactsapi.Book) error {
	done, err := a.Marks.Marked(ctx, folder)
	if err != nil || done {
		return err
	}
	if !slices.ContainsFunc(there, func(b contactsapi.Book) bool { return b.Kind == contactsapi.Folder && b.Place == folder }) {
		if _, err := a.To.AddBook(ctx, contactsapi.NewBook{Kind: contactsapi.Folder, Place: folder}); err != nil {
			return fmt.Errorf("take over the contacts in %s: %w", folder, err)
		}
	}
	return a.Marks.Mark(ctx, folder)
}

// holding is root and the folders under it that have files of contacts.
func holding(root string) ([]string, error) {
	out := []string{root}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		dir := filepath.Dir(path)
		if !d.IsDir() && slices.Contains(service.Extensions(), strings.ToLower(filepath.Ext(path))) && !slices.Contains(out, dir) {
			out = append(out, dir)
		}
		return nil
	})
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("take over the contacts of the launcher: %w", err)
	}
	return out, err
}
