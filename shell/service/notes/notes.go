// Package notes keeps the launcher's Markdown notes: one plain file each
// in a directory, written atomically, so they can be synced or edited
// elsewhere. A note's name is when it was made, so the newest sort last.
package notes

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/atomicfile"
)

// DirName is the notes' directory in the shell's data directory.
const DirName = "notes"

// Ext is a note file's extension: Markdown.
const Ext = ".md"

// nameLayout names a note by the second it was made, in UTC.
const nameLayout = "20060102-150405"

// filePerm is a note file's mode: the user's own.
const filePerm = 0o600

// dirPerm is the notes directory's mode.
const dirPerm = 0o700

// ErrGone is a note no longer on disk.
var ErrGone = errors.New("the note is no longer there")

// ErrEmpty is a note with no text to save.
var ErrEmpty = errors.New("the note has no text")

// Note is one note: its file, the text it holds, its title (the first
// line with text, without a heading's marks) and when it last changed.
type Note struct {
	Path     string
	Text     string
	Title    string
	Modified time.Time
}

// Store is the notes of one directory, made at the time now gives.
type Store struct {
	dir string
	now func() time.Time
}

// New keeps notes in dir, naming new ones by now.
func New(dir string, now func() time.Time) *Store { return &Store{dir: dir, now: now} }

// Dir is where the notes are.
func (s *Store) Dir() string { return s.dir }

// List reads every note, the one changed last first; a directory not
// made yet holds none.
func (s *Store) List() ([]Note, error) {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list the notes in %s: %w", s.dir, err)
	}
	out := make([]Note, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != Ext {
			continue
		}
		n, err := s.Read(filepath.Join(s.dir, e.Name()))
		if errors.Is(err, ErrGone) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	slices.SortFunc(out, func(a, b Note) int {
		return cmp.Or(b.Modified.Compare(a.Modified), cmp.Compare(b.Path, a.Path))
	})
	return out, nil
}

// ErrNotANote is a path outside the notes' directory or not a Markdown
// file.
var ErrNotANote = errors.New("not a note of this store")

// name is the file name of the note at path, one of the store's own.
func (s *Store) name(path string) (string, error) {
	if filepath.Dir(path) != filepath.Clean(s.dir) || filepath.Ext(path) != Ext {
		return "", fmt.Errorf("%s: %w", path, ErrNotANote)
	}
	return filepath.Base(path), nil
}

// Read reads the note at path; ErrGone when it is no longer there.
func (s *Store) Read(path string) (Note, error) {
	name, err := s.name(path)
	if err != nil {
		return Note{}, fmt.Errorf("read the note: %w", err)
	}
	f, err := os.OpenInRoot(s.dir, name)
	if errors.Is(err, fs.ErrNotExist) {
		return Note{}, fmt.Errorf("read the note %s: %w", path, ErrGone)
	}
	if err != nil {
		return Note{}, fmt.Errorf("read the note %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return Note{}, fmt.Errorf("read the note %s: %w", path, err)
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return Note{}, fmt.Errorf("read the note %s: %w", path, err)
	}
	text := string(data)
	return Note{Path: path, Text: text, Title: Title(text), Modified: info.ModTime()}, nil
}

// Create saves text as a new note, named by the time it was made, the
// directory made as needed; ErrEmpty for text that is only space.
func (s *Store) Create(text string) (Note, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Note{}, ErrEmpty
	}
	if err := os.MkdirAll(s.dir, dirPerm); err != nil {
		return Note{}, fmt.Errorf("make the notes directory %s: %w", s.dir, err)
	}
	now := s.now()
	base := now.UTC().Format(nameLayout)
	data := []byte(text + "\n")
	for i := 0; ; i++ {
		name := base
		if i > 0 {
			name += "-" + strconv.Itoa(i)
		}
		path := filepath.Join(s.dir, name+Ext)
		if _, err := os.Lstat(path); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return Note{}, fmt.Errorf("save the note %s: %w", path, err)
		}
		if err := atomicfile.WriteFile(path, data, filePerm); err != nil {
			return Note{}, fmt.Errorf("save the note %s: %w", path, err)
		}
		return Note{Path: path, Text: string(data), Title: Title(text), Modified: now}, nil
	}
}

// Write replaces the text of the note at path with text, atomically;
// ErrGone when it is no longer there, so a note deleted elsewhere is not
// made again.
func (s *Store) Write(path, text string) error {
	name, err := s.name(path)
	if err != nil {
		return fmt.Errorf("write the note: %w", err)
	}
	root, err := os.OpenRoot(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("write the note %s: %w", path, ErrGone)
	}
	if err != nil {
		return fmt.Errorf("write the note %s: %w", path, err)
	}
	defer func() { _ = root.Close() }()
	if _, err := root.Lstat(name); errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("write the note %s: %w", path, ErrGone)
	} else if err != nil {
		return fmt.Errorf("write the note %s: %w", path, err)
	}
	if err := atomicfile.WriteFile(path, []byte(text), filePerm); err != nil {
		return fmt.Errorf("write the note %s: %w", path, err)
	}
	return nil
}

// Delete removes the note at path; ErrGone when it is no longer there.
func (s *Store) Delete(path string) error {
	name, err := s.name(path)
	if err != nil {
		return fmt.Errorf("delete the note: %w", err)
	}
	root, err := os.OpenRoot(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("delete the note %s: %w", path, ErrGone)
	}
	if err != nil {
		return fmt.Errorf("delete the note %s: %w", path, err)
	}
	defer func() { _ = root.Close() }()
	err = root.Remove(name)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("delete the note %s: %w", path, ErrGone)
	}
	if err != nil {
		return fmt.Errorf("delete the note %s: %w", path, err)
	}
	return nil
}

// Title is a note's title: its first line with text, without the marks
// of a Markdown heading, list item or quote.
func Title(text string) string {
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		line = strings.TrimSpace(strings.TrimLeft(line, "#>-*+ "))
		if line != "" {
			return line
		}
	}
	return ""
}
