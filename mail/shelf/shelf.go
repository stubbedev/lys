package shelf

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/mediatype"
)

const (
	MaxFileName = 200
	// MailExtension is the extension of a message file.
	MailExtension = ".eml"
)

type Shelf struct {
	dir string
}

func Open(root string) (*Shelf, error) {
	if !filepath.IsAbs(root) {
		return nil, fmt.Errorf("the shelf %q is not an absolute path", root)
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("create the shelf %s: %w", root, err)
	}
	dir, err := os.MkdirTemp(root, "shelf-")
	if err != nil {
		return nil, fmt.Errorf("create a shelf in %s: %w", root, err)
	}
	return &Shelf{dir: dir}, nil
}

func (s *Shelf) Dir() string { return s.dir }

func (s *Shelf) Close() error {
	if err := os.RemoveAll(s.dir); err != nil {
		return fmt.Errorf("remove the shelf %s: %w", s.dir, err)
	}
	return nil
}

// extensions are those of the types mail carries without a file name.
var extensions = map[string]string{
	mediatype.Calendar: ".ics", mediatype.GIF: ".gif", mediatype.HTML: ".html", mediatype.JPEG: ".jpg",
	mediatype.Mail: MailExtension, mediatype.PDF: ".pdf", mediatype.PNG: ".png", mediatype.SVG: ".svg",
	mediatype.Text: ".txt", mediatype.VCard: ".vcf", mediatype.WebP: ".webp", mediatype.Zip: ".zip",
}

// FileName is the name the attachment at part of a message is shown and
// saved under: its own, made safe for a file, or one after its part number
// and its type, media, when it has none.
func FileName(name, part, media string) string {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f || r == '/' || r == '\\' || r == utf8.RuneError {
			return -1
		}
		return r
	}, name)
	name = strings.TrimLeft(strings.TrimSpace(name), ".")
	if name == "" {
		return "attachment-" + strings.ReplaceAll(part, ".", "-") + extensions[media]
	}
	if len(name) <= MaxFileName {
		return name
	}
	ext := filepath.Ext(name)
	if len(ext) > MaxFileName/4 {
		ext = ""
	}
	stem := name[:MaxFileName-len(ext)]
	for !utf8.ValidString(stem) {
		stem = stem[:len(stem)-1]
	}
	return stem + ext
}

func (s *Shelf) put(path string, src io.Reader) (string, error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".shelving-")
	if err != nil {
		return "", fmt.Errorf("shelve %s: %w", path, err)
	}
	_, err = io.Copy(tmp, src)
	err = errors.Join(err, tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return "", errors.Join(fmt.Errorf("shelve %s: %w", path, err), os.Remove(tmp.Name()))
	}
	return path, nil
}

// Discard takes a shelved copy off the shelf, with the folder of its own
// it was shelved in.
func (s *Shelf) Discard(path string) error {
	rel, err := filepath.Rel(s.dir, path)
	if err != nil || !filepath.IsLocal(rel) || strings.Count(filepath.ToSlash(rel), "/") != 1 {
		return fmt.Errorf("discard %s: it is not on the shelf %s", path, s.dir)
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("discard %s: %w", path, err)
	}
	if err := os.Remove(filepath.Dir(path)); err != nil {
		return fmt.Errorf("discard %s: %w", path, err)
	}
	return nil
}

// Message shelves message id, named for subject.
func (s *Shelf) Message(id int64, subject string, src io.Reader) (string, error) {
	key := strconv.FormatInt(id, 10)
	return s.shelve(key, FileName(subject, key, "")+MailExtension, src)
}

// Attachment shelves part of message id, named name.
func (s *Shelf) Attachment(id int64, part, name string, src io.Reader) (string, error) {
	return s.shelve(strconv.FormatInt(id, 10)+"-"+strings.ReplaceAll(part, ".", "-"), FileName(name, part, ""), src)
}

// File shelves a file named name.
func (s *Shelf) File(name string, src io.Reader) (string, error) {
	return s.shelve("file", FileName(name, "file", ""), src)
}

// shelve keeps src as name in a folder of its own, kind its prefix, so
// every copy has a path of its own: a copy shelved again, as a message
// shown again with its remote pictures, never replaces one still shown,
// and discarding the older one leaves the newer.
func (s *Shelf) shelve(kind, name string, src io.Reader) (string, error) {
	dir, err := os.MkdirTemp(s.dir, kind+"-")
	if err != nil {
		return "", fmt.Errorf("shelve %q: %w", name, err)
	}
	path, err := s.put(filepath.Join(dir, name), src)
	if err != nil {
		return "", errors.Join(err, os.Remove(dir))
	}
	return path, nil
}
