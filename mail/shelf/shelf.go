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
)

const MaxFileName = 200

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

func FileName(name, part string) string {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f || r == '/' || r == '\\' || r == utf8.RuneError {
			return -1
		}
		return r
	}, name)
	name = strings.TrimLeft(strings.TrimSpace(name), ".")
	if name == "" {
		return "attachment-" + strings.ReplaceAll(part, ".", "-")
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
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", fmt.Errorf("shelve %s: %w", path, err)
	}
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

func (s *Shelf) Discard(path string) error {
	if rel, err := filepath.Rel(s.dir, path); err != nil || rel == "." || !filepath.IsLocal(rel) {
		return fmt.Errorf("discard %s: it is not on the shelf %s", path, s.dir)
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("discard %s: %w", path, err)
	}
	return nil
}

func (s *Shelf) Message(id int64, subject string, src io.Reader) (string, error) {
	return s.put(filepath.Join(s.dir, strconv.FormatInt(id, 10), FileName(subject, strconv.FormatInt(id, 10))+".eml"), src)
}

func (s *Shelf) Attachment(id int64, part, name string, src io.Reader) (string, error) {
	dir := strconv.FormatInt(id, 10) + "-" + strings.ReplaceAll(part, ".", "-")
	return s.put(filepath.Join(s.dir, dir, FileName(name, part)), src)
}

func (s *Shelf) File(name string, src io.Reader) (string, error) {
	dir, err := os.MkdirTemp(s.dir, "file-")
	if err != nil {
		return "", fmt.Errorf("shelve %q: %w", name, err)
	}
	path, err := s.put(filepath.Join(dir, FileName(name, "file")), src)
	if err != nil {
		return "", errors.Join(err, os.Remove(dir))
	}
	return path, nil
}
