// Package dictionary reads installed offline dictionaries, dictd's and
// StarDict's, from their files alone: nothing is fetched. A Book holds
// its index in memory and reads a definition's bytes from the data file
// only when it is looked up, dictzip's compressed files by random
// access.
package dictionary

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/xdg"
)

// Format is a dictionary's file format.
type Format uint8

// The formats.
const (
	FormatDictd Format = iota + 1
	FormatStarDict
)

// String is the format's name.
func (f Format) String() string {
	switch f {
	case FormatDictd:
		return "dictd"
	case FormatStarDict:
		return "StarDict"
	}
	return fmt.Sprintf("Format(%d)", uint8(f))
}

// Source is one installed dictionary: its format, its name, and the
// paths of its files. A dictd dictionary is named by its
// 00-database-short entry, else its file name; a StarDict one by the
// bookname of its .ifo, the Info file, which a dictd one has none of.
type Source struct {
	Format Format
	Name   string
	Index  string
	Data   string
	Info   string
}

// Definition is what a dictionary says of a headword, as plain text.
type Definition struct {
	Dictionary string
	Headword   string
	Text       string
}

// ErrGone is a dictionary whose data file left the disk after it was
// opened.
var ErrGone = errors.New("the dictionary's data file is gone")

// The bounds a dictionary's files are held to.
const (
	maxIndexBytes      = 64 << 20
	maxInfoBytes       = 64 << 10
	maxEntries         = 2_000_000
	maxHeadwordBytes   = 256
	maxDefinitionBytes = 1 << 20
)

// The file name endings of the formats' files.
const (
	extDictdIndex = ".index"
	extData       = ".dict"
	extDictzip    = ".dz"
	extInfo       = ".ifo"
	extIdx        = ".idx"
	extGzip       = ".gz"
)

// SearchDirs are the directories dictionaries are installed in, most
// important first: dictd and stardict/dic under each XDG data
// directory, then ~/.stardict/dic under home. Each is absolute and
// listed once.
func SearchDirs(env xdg.Env, home string) []string {
	var dirs []string
	add := func(dir string) {
		if filepath.IsAbs(dir) && !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	for _, d := range env.DataSearchPath() {
		add(filepath.Join(d, "dictd"))
		add(filepath.Join(d, "stardict", "dic"))
	}
	if filepath.IsAbs(home) {
		add(filepath.Join(home, ".stardict", "dic"))
	}
	return dirs
}

// Find lists the dictionaries in dirs and the folders right under
// them, sorted by name, then index path. A directory that does not
// exist holds none; any other failure is returned, joined, with the
// dictionaries found despite it.
func Find(dirs []string) ([]Source, error) {
	var found []Source
	var errs []error
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("list dictionaries in %s: %w", dir, err))
			continue
		}
		subs := []string{dir}
		for _, e := range entries {
			if isDir(filepath.Join(dir, e.Name()), e) {
				subs = append(subs, filepath.Join(dir, e.Name()))
			}
		}
		for i, sub := range subs {
			list := entries
			if i > 0 {
				if list, err = os.ReadDir(sub); err != nil {
					errs = append(errs, fmt.Errorf("list dictionaries in %s: %w", sub, err))
					continue
				}
			}
			s, err := findIn(sub, list)
			found = append(found, s...)
			if err != nil {
				errs = append(errs, err)
			}
		}
	}
	slices.SortFunc(found, func(a, b Source) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.Index, b.Index)
	})
	return found, errors.Join(errs...)
}

// isDir reports whether the entry at path is a folder, a link to one
// followed.
func isDir(path string, e fs.DirEntry) bool {
	if e.IsDir() {
		return true
	}
	if e.Type()&fs.ModeSymlink == 0 {
		return false
	}
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}

// findIn are the dictionaries whose files entries, dir's, hold.
func findIn(dir string, entries []fs.DirEntry) ([]Source, error) {
	names := make(map[string]bool, len(entries))
	for _, e := range entries {
		names[e.Name()] = true
	}
	var found []Source
	var errs []error
	for _, e := range entries {
		name := e.Name()
		var s Source
		var err error
		switch {
		case strings.HasSuffix(name, extDictdIndex):
			s, err = findDictd(dir, strings.TrimSuffix(name, extDictdIndex), names)
		case strings.HasSuffix(name, extInfo):
			s, err = findStarDict(dir, strings.TrimSuffix(name, extInfo), names)
		default:
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		found = append(found, s)
	}
	return found, errors.Join(errs...)
}

// companion is the first of the names, each stem with an ending, dir
// holds.
func companion(dir, stem string, names map[string]bool, endings ...string) (string, error) {
	for _, end := range endings {
		if names[stem+end] {
			return filepath.Join(dir, stem+end), nil
		}
	}
	return "", fmt.Errorf("%s has no %s beside it", filepath.Join(dir, stem), strings.Join(prefixed(stem, endings), " or "))
}

func prefixed(stem string, endings []string) []string {
	out := make([]string, len(endings))
	for i, end := range endings {
		out[i] = stem + end
	}
	return out
}

func findDictd(dir, stem string, names map[string]bool) (Source, error) {
	data, err := companion(dir, stem, names, extData+extDictzip, extData)
	if err != nil {
		return Source{}, err
	}
	s := Source{Format: FormatDictd, Name: stem, Index: filepath.Join(dir, stem+extDictdIndex), Data: data}
	short, ok, err := dictdShortName(s)
	if err != nil {
		return Source{}, err
	}
	if ok {
		s.Name = short
	}
	return s, nil
}

func findStarDict(dir, stem string, names map[string]bool) (Source, error) {
	idx, err := companion(dir, stem, names, extIdx, extIdx+extGzip)
	if err != nil {
		return Source{}, err
	}
	data, err := companion(dir, stem, names, extData+extDictzip, extData)
	if err != nil {
		return Source{}, err
	}
	info := filepath.Join(dir, stem+extInfo)
	ifo, err := readInfo(info)
	if err != nil {
		return Source{}, err
	}
	return Source{Format: FormatStarDict, Name: ifo.bookname, Index: idx, Data: data, Info: info}, nil
}

// entry is one headword of an index and where its definition is.
type entry struct {
	headword string
	offset   uint64
	size     uint32
}

// key is a folded headword and the entry it finds.
type key struct {
	folded string
	at     int32
}

// stamp is what a data file was as a Book opened it.
type stamp struct {
	size int64
	mod  time.Time
}

// Book is an opened dictionary: its index in memory, its data read on
// lookup.
type Book struct {
	name    string
	format  Format
	data    string
	stamp   stamp
	zip     *dictzip
	types   string
	entries []entry
	keys    []key
}

// Open reads and validates s's index, and what its data file is.
func Open(s Source) (*Book, error) {
	b := &Book{name: s.Name, format: s.Format, data: s.Data}
	var err error
	switch s.Format {
	case FormatDictd:
		err = b.openDictd(s)
	case FormatStarDict:
		err = b.openStarDict(s)
	default:
		err = fmt.Errorf("unknown format %v", s.Format)
	}
	if err != nil {
		return nil, fmt.Errorf("open the %s dictionary %q: %w", s.Format, s.Name, err)
	}
	return b, nil
}

// Name is the dictionary's name.
func (b *Book) Name() string { return b.name }

// openData learns what the data file is, its dictzip table if it is
// compressed, and checks every entry lies inside it.
func (b *Book) openData() error {
	f, err := os.Open(b.data)
	if err != nil {
		return fmt.Errorf("open %s: %w", b.data, err)
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return fmt.Errorf("stat %s: %w", b.data, err)
	}
	b.stamp = stamp{size: fi.Size(), mod: fi.ModTime()}
	limit := uint64(fi.Size()) //nolint:gosec // a file's size is never negative
	if strings.HasSuffix(b.data, extDictzip) {
		if b.zip, err = readDictzip(f, fi.Size()); err != nil {
			return fmt.Errorf("read %s: %w", b.data, err)
		}
		limit = b.zip.total
	}
	for _, e := range b.entries {
		if e.offset > limit || uint64(e.size) > limit-e.offset {
			return fmt.Errorf("%s: the definition of %q at %d, %d bytes, lies past the data's %d bytes", b.data, e.headword, e.offset, e.size, limit)
		}
	}
	return nil
}

// index sorts the folded headwords for lookup, each entry found by its
// headword and by alternate, its other spelling ("" for none).
func (b *Book) index(alternates []string) {
	b.keys = make([]key, 0, len(b.entries))
	for i, e := range b.entries {
		f := fold(e.headword)
		b.keys = append(b.keys, key{folded: f, at: int32(i)})
		if alternates != nil && alternates[i] != "" {
			if a := fold(alternates[i]); a != f {
				b.keys = append(b.keys, key{folded: a, at: int32(i)})
			}
		}
	}
	slices.SortFunc(b.keys, func(x, y key) int {
		if c := strings.Compare(x.folded, y.folded); c != 0 {
			return c
		}
		return int(x.at - y.at)
	})
}

// Lookup is the definitions whose headword is word, case aside, in
// index order, at most limit of them. It reads only their bytes. A data
// file that left the disk since Open is ErrGone.
func (b *Book) Lookup(word string, limit int) ([]Definition, error) {
	if limit < 1 {
		return nil, fmt.Errorf("look up %q in %s: limit %d is not positive", word, b.name, limit)
	}
	folded := fold(word)
	i, _ := slices.BinarySearchFunc(b.keys, folded, func(k key, f string) int { return strings.Compare(k.folded, f) })
	var hits []int32
	for ; i < len(b.keys) && b.keys[i].folded == folded; i++ {
		hits = append(hits, b.keys[i].at)
	}
	if len(hits) == 0 {
		return nil, nil
	}
	slices.Sort(hits)
	hits = slices.Compact(hits)
	f, err := b.openCurrent()
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var out []Definition
	for _, at := range hits {
		if len(out) == limit {
			break
		}
		e := b.entries[at]
		raw, err := b.read(f, e)
		if err != nil {
			return nil, fmt.Errorf("look up %q in %s: %w", e.headword, b.name, err)
		}
		text, err := b.text(raw)
		if err != nil {
			return nil, fmt.Errorf("look up %q in %s: %w", e.headword, b.name, err)
		}
		if text == "" {
			continue
		}
		out = append(out, Definition{Dictionary: b.name, Headword: e.headword, Text: text})
	}
	return out, nil
}

// openCurrent opens the data file, refusing one gone or changed since
// Open.
func (b *Book) openCurrent() (*os.File, error) {
	f, err := os.Open(b.data)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s", ErrGone, b.data)
	}
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", b.data, err)
	}
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("stat %s: %w", b.data, err)
	}
	if (stamp{size: fi.Size(), mod: fi.ModTime()}) != b.stamp {
		_ = f.Close()
		return nil, fmt.Errorf("%s changed since the dictionary was opened", b.data)
	}
	return f, nil
}

// read is e's bytes of the data file f.
func (b *Book) read(f io.ReaderAt, e entry) ([]byte, error) {
	if b.zip != nil {
		return b.zip.read(f, e.offset, e.size)
	}
	buf := make([]byte, e.size)
	if _, err := f.ReadAt(buf, int64(e.offset)); err != nil { //nolint:gosec // checked against the file's size at Open
		return nil, fmt.Errorf("read %d bytes at %d of %s: %w", e.size, e.offset, b.data, err)
	}
	return buf, nil
}

// text is the definition raw holds as plain text.
func (b *Book) text(raw []byte) (string, error) {
	if b.format == FormatStarDict {
		return starDictText(raw, b.types)
	}
	return strings.TrimRight(strings.ToValidUTF8(string(raw), "�"), " \t\r\n"), nil
}

// fold is s under Unicode simple case folding: each rune is the lower
// case of the least rune its folding orbit holds, the same for every
// rune of the orbit.
func fold(s string) string {
	plain := true
	for i := range len(s) {
		if c := s[i]; c >= utf8.RuneSelf || ('A' <= c && c <= 'Z') {
			plain = false
			break
		}
	}
	if plain {
		return s
	}
	var out strings.Builder
	out.Grow(len(s))
	for _, r := range s {
		least := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			least = min(least, f)
		}
		out.WriteRune(unicode.ToLower(least))
	}
	return out.String()
}

// readCapped is the whole of r, refused past limit bytes.
func readCapped(r io.Reader, limit int64, what string) ([]byte, error) {
	buf, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", what, err)
	}
	if int64(len(buf)) > limit {
		return nil, fmt.Errorf("%s is larger than %d bytes", what, limit)
	}
	return buf, nil
}

// readFileCapped is the file at path, refused past limit bytes.
func readFileCapped(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // an installed dictionary's file, as Find lists it
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	return readCapped(f, limit, path)
}
