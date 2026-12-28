package contacts

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
)

// vcardExts are the extensions of the files a Folder reads.
var vcardExts = []string{".vcf", ".vcard"}

// Folder is the vCard files of a directory and those under it, as
// vdirsyncer keeps an address book.
type Folder struct {
	FS  fs.FS
	Dir string
}

// Contacts implements Source: every card of every vCard file. A file
// that cannot be read leaves its cards out and says why.
func (f *Folder) Contacts(ctx context.Context) ([]Contact, error) {
	var out []Contact
	var errs []error
	err := fs.WalkDir(f.FS, ".", func(p string, d fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		if d.IsDir() || !slices.Contains(vcardExts, strings.ToLower(filepath.Ext(p))) {
			return nil
		}
		cards, err := f.read(p)
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		out = append(out, cards...)
		return nil
	})
	if err != nil {
		errs = append(errs, err)
	}
	if err := errors.Join(errs...); err != nil {
		return out, fmt.Errorf("the vCards in %s: %w", f.Dir, err)
	}
	return out, nil
}

func (f *Folder) read(p string) ([]Contact, error) {
	file, err := f.FS.Open(p)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	data, err := readBounded(file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	cards, err := ParseVCards(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	path := filepath.Join(f.Dir, filepath.FromSlash(p))
	for i := range cards {
		cards[i].File = path
	}
	return cards, nil
}

// holds reports c still among the cards of its file.
func (f *Folder) holds(c Contact) (bool, error) {
	rel, err := filepath.Rel(f.Dir, c.File)
	if err != nil {
		return false, fmt.Errorf("contact %s: %w", c.Name, err)
	}
	cards, err := f.read(filepath.ToSlash(rel))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("contact %s: %w", c.Name, err)
	}
	return slices.ContainsFunc(cards, func(k Contact) bool {
		return k.Name == c.Name && slices.Equal(k.Emails, c.Emails) && slices.Equal(k.Phones, c.Phones)
	}), nil
}
