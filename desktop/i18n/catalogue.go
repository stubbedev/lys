package i18n

import (
	"bytes"
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync/atomic"
)

// catalogue is one locale's messages and terms, left where they are
// embedded: it knows where each entry lies and parses one when it is
// first asked for, which it keeps. Several goroutines may ask at once.
type catalogue struct {
	files []catalogueFile
	// spans are sorted by hash, an id defined again after its first
	// definition.
	spans []span
	// parsed is, by span, its entry once it was asked for.
	parsed []atomic.Pointer[entry]
}

// catalogueFile is one FTL file, its first byte at start among all the
// catalogue's.
type catalogueFile struct {
	path  string
	text  io.ReaderAt
	start uint32
}

// span is where an entry lies among the catalogue's files, under the
// hash of its key.
type span struct {
	hash, start, end uint32
}

// termPrefix is what a term's id has before it, in the source as in its
// key.
const termPrefix = "-"

// openCatalogue finds the entries of files: each begins on a line that
// begins with its id and ends where the next one, or a comment, begins.
// The files stay open as long as the catalogue lives, which costs
// nothing where they are embedded.
func openCatalogue(files []partial) (*catalogue, error) {
	c := &catalogue{files: make([]catalogueFile, 0, len(files))}
	var buf []byte
	var start uint32
	for _, f := range files {
		text, size, err := f.open()
		if err != nil {
			return nil, err
		}
		buf = slices.Grow(buf[:0], size)[:size]
		if _, err := text.ReadAt(buf, 0); err != nil && err != io.EOF {
			return nil, fmt.Errorf("i18n: read %s: %w", f.path, err)
		}
		c.files = append(c.files, catalogueFile{path: f.path, text: text, start: start})
		c.spans = appendSpans(c.spans, buf, start)
		start += uint32(size) //nolint:gosec // embedded catalogues are kilobytes
	}
	slices.SortFunc(c.spans, func(a, b span) int { return cmp.Or(cmp.Compare(a.hash, b.hash), cmp.Compare(a.start, b.start)) })
	c.spans = slices.Clone(c.spans)
	c.parsed = make([]atomic.Pointer[entry], len(c.spans))
	return c, nil
}

func (p partial) open() (text io.ReaderAt, size int, err error) {
	f, err := p.tree.Open(p.path)
	if err != nil {
		return nil, 0, fmt.Errorf("i18n: open %s: %w", p.path, err)
	}
	info, err := f.Stat()
	if err != nil {
		return nil, 0, fmt.Errorf("i18n: open %s: %w", p.path, err)
	}
	text, ok := f.(io.ReaderAt)
	if !ok {
		return nil, 0, fmt.Errorf("i18n: open %s: %T is no io.ReaderAt", p.path, f)
	}
	return text, int(info.Size()), nil
}

// appendSpans appends the entries of text, a file at start.
func appendSpans(spans []span, text []byte, start uint32) []span {
	open := false
	for at := 0; at < len(text); {
		if begins := isEntryStart(text[at:]); begins || text[at] == '#' {
			here := start + uint32(at)
			if open {
				spans[len(spans)-1].end = here
			}
			if open = begins; open {
				spans = append(spans, span{hash: hashKey(keyAt(text[at:])), start: here})
			}
		}
		next := bytes.IndexByte(text[at:], '\n')
		if next < 0 {
			break
		}
		at += next + 1
	}
	if open {
		spans[len(spans)-1].end = start + uint32(len(text)) //nolint:gosec // see openCatalogue
	}
	return spans
}

func isEntryStart(line []byte) bool { return isAlpha(line[0]) || line[0] == termPrefix[0] }

// keyAt is the key of the entry line begins: its id, a term's behind
// termPrefix.
func keyAt(line []byte) []byte {
	end := 1
	for end < len(line) && isIdentByte(line[end]) {
		end++
	}
	return line[:end]
}

// hashKey is FNV-1a.
func hashKey[T string | []byte](key T) uint32 {
	h := uint32(2166136261)
	for i := range len(key) {
		h = (h ^ uint32(key[i])) * 16777619
	}
	return h
}

// unreadable stands for a span that does not parse.
var unreadable = &entry{}

func (c *catalogue) message(id string) *entry {
	if e := c.entry(id); e != nil && !e.term {
		return e
	}
	return nil
}

func (c *catalogue) term(id string) *entry { return c.entry(termPrefix + id) }

// entry is the first entry of key that parses, nil for none.
func (c *catalogue) entry(key string) *entry {
	hash := hashKey(key)
	at, _ := slices.BinarySearchFunc(c.spans, hash, func(s span, hash uint32) int { return cmp.Compare(s.hash, hash) })
	for ; at < len(c.spans) && c.spans[at].hash == hash; at++ {
		if e := c.at(at); e.key() == key {
			return e
		}
	}
	return nil
}

func (e *entry) key() string {
	if e.term {
		return termPrefix + e.id
	}
	return e.id
}

// at is the entry of a span, parsed the first time.
func (c *catalogue) at(i int) *entry {
	if e := c.parsed[i].Load(); e != nil {
		return e
	}
	e := parseEntry(c.text(c.spans[i]))
	if e == nil {
		e = unreadable
	}
	c.parsed[i].CompareAndSwap(nil, e)
	return c.parsed[i].Load()
}

// text is the source of a span. It was read once already, so failing to
// read it again is a build defect, as a missing catalogue is.
func (c *catalogue) text(s span) string {
	i, found := slices.BinarySearchFunc(c.files, s.start, func(f catalogueFile, at uint32) int { return cmp.Compare(f.start, at) })
	if !found {
		i--
	}
	f := c.files[i]
	text := make([]byte, s.end-s.start)
	if _, err := f.text.ReadAt(text, int64(s.start-f.start)); err != nil && err != io.EOF {
		panic(fmt.Errorf("i18n: read %s again: %w", f.path, err))
	}
	return foldNewlines(string(text))
}

// foldNewlines is source with CRLF as LF, as it is parsed.
func foldNewlines(source string) string { return strings.ReplaceAll(source, "\r\n", "\n") }
