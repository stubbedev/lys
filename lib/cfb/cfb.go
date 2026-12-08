// Package cfb reads Compound File Binary files (MS-CFB), the container
// of Word 97–2003, Excel 97–2003 and PowerPoint 97–2003 documents, of
// Outlook messages and of installer packages: a file system of storages
// and streams in one file. It reads versions 3 (512-byte sectors) and 4
// (4096-byte sectors), follows every sector chain with loops and
// out-of-range sectors refused, and never reads a stream longer than
// the file could hold.
package cfb

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/stubbedev/lys/lib/intconv"
)

// The errors this package returns wrap one of these.
var (
	// ErrFormat is a file that is not a compound file, or is damaged.
	ErrFormat = errors.New("cfb: not a valid compound file")
	// ErrNotFound is a stream or storage the file does not hold.
	ErrNotFound = errors.New("cfb: no such entry")
)

// signature starts every compound file.
var signature = [8]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}

// Sector numbers with a meaning of their own.
const (
	maxRegular = 0xFFFFFFFA
	endOfChain = 0xFFFFFFFE
	freeSector = 0xFFFFFFFF
	noStream   = 0xFFFFFFFF
)

// headerSize is the size of the header, and difatInHeader how many
// sectors of the FAT the header lists itself.
const (
	headerSize    = 512
	difatInHeader = 109
	entrySize     = 128
	miniSize      = 64
)

// maxEntries bounds the directory entries a file may have.
const maxEntries = 1 << 20

// Kind is what a directory entry is.
type Kind uint8

// The kinds of entry.
const (
	Storage Kind = 1
	Stream  Kind = 2
	Root    Kind = 5
)

// Entry is one storage or stream of a compound file.
type Entry struct {
	// Name is the entry's own name, and Path its names from the root
	// down, apart by slashes.
	Name, Path string
	Kind       Kind
	// Size is a stream's length in bytes.
	Size int64
	// CLSID is the class a storage says it holds.
	CLSID [16]byte

	start             uint32
	left, right, kids uint32
}

// Reader reads a compound file.
type Reader struct {
	r          io.ReaderAt
	size       int64
	sector     int64
	cutoff     int64
	fat        []uint32
	miniFAT    []uint32
	entries    []Entry
	byPath     map[string]int
	miniStream []byte
}

// NewReader reads the header, the allocation tables and the directory
// of the compound file r, size bytes long.
func NewReader(r io.ReaderAt, size int64) (*Reader, error) {
	var h [headerSize]byte
	if size < headerSize {
		return nil, fmt.Errorf("%w: %d bytes is shorter than a header", ErrFormat, size)
	}
	if _, err := r.ReadAt(h[:], 0); err != nil {
		return nil, fmt.Errorf("cfb: reading the header: %w", err)
	}
	if [8]byte(h[:8]) != signature {
		return nil, fmt.Errorf("%w: no signature", ErrFormat)
	}
	le := binary.LittleEndian
	if le.Uint16(h[28:]) != 0xFFFE {
		return nil, fmt.Errorf("%w: byte order %#x", ErrFormat, le.Uint16(h[28:]))
	}
	shift := le.Uint16(h[30:])
	switch v := le.Uint16(h[26:]); {
	case v == 3 && shift == 9, v == 4 && shift == 12:
	default:
		return nil, fmt.Errorf("%w: version %d with %d-byte sectors", ErrFormat, v, 1<<min(shift, 31))
	}
	if le.Uint16(h[32:]) != 6 {
		return nil, fmt.Errorf("%w: mini sectors of 2^%d bytes", ErrFormat, le.Uint16(h[32:]))
	}
	c := &Reader{r: r, size: size, sector: 1 << shift, cutoff: int64(le.Uint32(h[56:]))}
	if c.cutoff != 4096 {
		return nil, fmt.Errorf("%w: mini stream cutoff %d", ErrFormat, c.cutoff)
	}
	if err := c.readFAT(h[:]); err != nil {
		return nil, err
	}
	dir, err := c.chain(le.Uint32(h[48:]), -1)
	if err != nil {
		return nil, fmt.Errorf("cfb: reading the directory: %w", err)
	}
	if err := c.readDirectory(dir); err != nil {
		return nil, err
	}
	if first, n := le.Uint32(h[60:]), le.Uint32(h[64:]); n > 0 {
		mini, err := c.chain(first, -1)
		if err != nil {
			return nil, fmt.Errorf("cfb: reading the mini FAT: %w", err)
		}
		c.miniFAT = sectorNumbers(mini)
	}
	root := c.entries[0]
	if root.Size > 0 {
		if c.miniStream, err = c.chain(root.start, root.Size); err != nil {
			return nil, fmt.Errorf("cfb: reading the mini stream: %w", err)
		}
	}
	return c, nil
}

// sectors is how many sectors the file holds past its header, which
// takes the first sector's room (version 4 pads it to 4096 bytes).
func (c *Reader) sectors() int64 { return (c.size+c.sector-1)/c.sector - 1 }

// readFAT reads the sectors of the FAT the header and the DIFAT chain
// list, and the FAT they hold.
func (c *Reader) readFAT(h []byte) error {
	le := binary.LittleEndian
	n := int64(le.Uint32(h[44:]))
	if n > c.sectors() {
		return fmt.Errorf("%w: %d FAT sectors in a file of %d", ErrFormat, n, c.sectors())
	}
	list := make([]uint32, 0, n)
	for i := range difatInHeader {
		if int64(len(list)) == n {
			break
		}
		list = append(list, le.Uint32(h[76+4*i:]))
	}
	next, seen := le.Uint32(h[68:]), map[uint32]bool{}
	per := int(c.sector/4) - 1
	for int64(len(list)) < n && next <= maxRegular {
		if seen[next] {
			return fmt.Errorf("%w: the DIFAT chain loops at sector %d", ErrFormat, next)
		}
		seen[next] = true
		b, err := c.readSector(next)
		if err != nil {
			return fmt.Errorf("cfb: reading the DIFAT: %w", err)
		}
		for i := 0; i < per && int64(len(list)) < n; i++ {
			list = append(list, le.Uint32(b[4*i:]))
		}
		next = le.Uint32(b[4*per:])
	}
	if int64(len(list)) < n {
		return fmt.Errorf("%w: the DIFAT lists %d of %d FAT sectors", ErrFormat, len(list), n)
	}
	c.fat = make([]uint32, 0, n*c.sector/4)
	for _, s := range list {
		b, err := c.readSector(s)
		if err != nil {
			return fmt.Errorf("cfb: reading the FAT: %w", err)
		}
		c.fat = append(c.fat, sectorNumbers(b)...)
	}
	return nil
}

// readSector reads sector s.
func (c *Reader) readSector(s uint32) ([]byte, error) {
	if int64(s) >= c.sectors() {
		return nil, fmt.Errorf("%w: sector %d past the end", ErrFormat, s)
	}
	b := make([]byte, c.sector)
	n, err := c.r.ReadAt(b, (int64(s)+1)*c.sector)
	if err != nil && (!errors.Is(err, io.EOF) || n == 0) {
		return nil, fmt.Errorf("cfb: reading sector %d: %w", s, err)
	}
	return b, nil
}

// chain reads the sectors of the FAT chain from start, want bytes of
// them, or all for a negative want.
func (c *Reader) chain(start uint32, want int64) ([]byte, error) {
	if want > c.size {
		return nil, fmt.Errorf("%w: a stream of %d bytes in a file of %d", ErrFormat, want, c.size)
	}
	var out []byte
	if want >= 0 {
		out = make([]byte, 0, want)
	}
	seen := newBits(len(c.fat))
	for s := start; s != endOfChain; s = c.fat[s] {
		if want >= 0 && int64(len(out)) >= want {
			break
		}
		if s > maxRegular || int(s) >= len(c.fat) {
			return nil, fmt.Errorf("%w: chain reaches sector %#x", ErrFormat, s)
		}
		if seen.set(s) {
			return nil, fmt.Errorf("%w: the chain from sector %d loops at %d", ErrFormat, start, s)
		}
		b, err := c.readSector(s)
		if err != nil {
			return nil, err
		}
		out = append(out, b...)
	}
	if want >= 0 {
		if int64(len(out)) < want {
			return nil, fmt.Errorf("%w: a chain of %d bytes for a stream of %d", ErrFormat, len(out), want)
		}
		out = out[:want]
	}
	return out, nil
}

// miniChain reads want bytes of the mini stream's chain from start.
func (c *Reader) miniChain(start uint32, want int64) ([]byte, error) {
	out := make([]byte, 0, want)
	seen := newBits(len(c.miniFAT))
	for s := start; int64(len(out)) < want; s = c.miniFAT[s] {
		if int(s) >= len(c.miniFAT) {
			return nil, fmt.Errorf("%w: mini chain reaches sector %#x", ErrFormat, s)
		}
		if seen.set(s) {
			return nil, fmt.Errorf("%w: the mini chain from sector %d loops at %d", ErrFormat, start, s)
		}
		at := int64(s) * miniSize
		if at+miniSize > int64(len(c.miniStream)) {
			return nil, fmt.Errorf("%w: mini sector %d past the mini stream", ErrFormat, s)
		}
		out = append(out, c.miniStream[at:at+miniSize]...)
	}
	return out[:want], nil
}

// sectorNumbers reads a sector as the sector numbers it holds.
func sectorNumbers(b []byte) []uint32 {
	out := make([]uint32, len(b)/4)
	for i := range out {
		out[i] = binary.LittleEndian.Uint32(b[4*i:])
	}
	return out
}

// readDirectory reads the directory entries and names each by its path
// from the root, walking the red-black trees of each storage's children.
func (c *Reader) readDirectory(dir []byte) error {
	le := binary.LittleEndian
	n := min(len(dir)/entrySize, maxEntries)
	c.entries = make([]Entry, 0, n)
	for i := range n {
		e := dir[i*entrySize : (i+1)*entrySize]
		nameLen := int(le.Uint16(e[64:]))
		if nameLen > 64 || nameLen%2 != 0 {
			nameLen = 0
		}
		units := make([]uint16, 0, nameLen/2)
		for j := 0; j+1 < nameLen; j += 2 {
			if u := le.Uint16(e[j:]); u != 0 {
				units = append(units, u)
			}
		}
		size := intconv.Clamp[int64](le.Uint64(e[120:]))
		if c.sector == 512 {
			size = int64(le.Uint32(e[120:]))
		}
		c.entries = append(c.entries, Entry{
			Name: string(utf16.Decode(units)), Kind: Kind(e[66]), Size: size, CLSID: [16]byte(e[80:96]),
			start: le.Uint32(e[116:]), left: le.Uint32(e[68:]), right: le.Uint32(e[72:]), kids: le.Uint32(e[76:]),
		})
	}
	if len(c.entries) == 0 || c.entries[0].Kind != Root {
		return fmt.Errorf("%w: no root entry", ErrFormat)
	}
	c.byPath = map[string]int{}
	seen := make([]bool, len(c.entries))
	var walk func(id uint32, parent string, depth int) error
	walk = func(id uint32, parent string, depth int) error {
		for id != noStream {
			if int(id) >= len(c.entries) || seen[id] || depth > maxEntries {
				return fmt.Errorf("%w: directory entry %d is reached twice or does not exist", ErrFormat, id)
			}
			seen[id] = true
			e := &c.entries[id]
			e.Path = strings.TrimPrefix(parent+"/"+e.Name, "/")
			if _, dup := c.byPath[e.Path]; !dup && (e.Kind == Stream || e.Kind == Storage) {
				c.byPath[e.Path] = int(id)
			}
			if err := walk(e.left, parent, depth+1); err != nil {
				return err
			}
			if e.Kind == Storage {
				if err := walk(e.kids, e.Path, depth+1); err != nil {
					return err
				}
			}
			id = e.right
		}
		return nil
	}
	seen[0] = true
	return walk(c.entries[0].kids, "", 0)
}

// Entries are the file's storages and streams, by path.
func (c *Reader) Entries() []Entry {
	out := make([]Entry, 0, len(c.byPath))
	for _, i := range c.byPath {
		out = append(out, c.entries[i])
	}
	slices.SortFunc(out, func(a, b Entry) int { return strings.Compare(a.Path, b.Path) })
	return out
}

// Stat is the entry at path, its names from the root apart by slashes.
func (c *Reader) Stat(path string) (Entry, error) {
	i, ok := c.byPath[path]
	if !ok {
		return Entry{}, fmt.Errorf("%w: %s", ErrNotFound, path)
	}
	return c.entries[i], nil
}

// ReadFile reads the stream at path whole, refusing one over limit
// bytes.
func (c *Reader) ReadFile(path string, limit int64) ([]byte, error) {
	e, err := c.Stat(path)
	if err != nil {
		return nil, err
	}
	if e.Kind != Stream {
		return nil, fmt.Errorf("%w: %s is a storage, not a stream", ErrNotFound, path)
	}
	if e.Size > limit {
		return nil, fmt.Errorf("cfb: stream %s of %d bytes is over the limit of %d", path, e.Size, limit)
	}
	if e.Size == 0 {
		return []byte{}, nil
	}
	var b []byte
	if e.Size < c.cutoff {
		b, err = c.miniChain(e.start, e.Size)
	} else {
		b, err = c.chain(e.start, e.Size)
	}
	if err != nil {
		return nil, fmt.Errorf("cfb: reading %s: %w", path, err)
	}
	return b, nil
}

// bits is a set of sector numbers.
type bits []uint64

func newBits(n int) bits { return make(bits, (n+63)/64) }

// set adds s, reporting whether it was there already.
func (b bits) set(s uint32) bool {
	w, m := s/64, uint64(1)<<(s%64)
	was := b[w]&m != 0
	b[w] |= m
	return was
}
