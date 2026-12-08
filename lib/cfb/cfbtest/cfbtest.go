// Package cfbtest builds Compound File Binary files for tests: the
// containers of Word, Excel and PowerPoint 97–2003 documents.
package cfbtest

import (
	"bytes"
	"encoding/binary"
	"strings"
	"unicode/utf16"

	"github.com/stubbedev/lys/lib/intconv"
)

// Values of the format the builder writes.
const (
	headerSize    = 512
	difatInHeader = 109
	entrySize     = 128
	miniSize      = 64
	endOfChain    = 0xFFFFFFFE
	freeSector    = 0xFFFFFFFF
	noStream      = 0xFFFFFFFF
)

// kind is what a directory entry is.
type kind uint8

const (
	storageKind kind = 1
	streamKind  kind = 2
	rootKind    kind = 5
)

// signature starts every compound file.
var signature = [8]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}

// File is a stream of a compound file to build: its path, one storage
// deep at most, and its bytes.
type File struct {
	Path string
	Data []byte
}

// Build writes a compound file of files in sectors of 1<<shift bytes,
// version 3 for 512 and 4 for 4096: the directory a
// chain of right siblings under each storage, streams under 4096 bytes
// in the mini stream, the rest in sectors of their own, the FAT last.
func Build(files []File, shift int) []byte {
	le := binary.LittleEndian
	size := 1 << shift
	type entry struct {
		name              string
		kind              kind
		size              int64
		start             uint32
		left, right, kids uint32
	}
	entries := []entry{{name: "Root Entry", kind: rootKind, left: noStream, right: noStream, kids: noStream}}
	storage := map[string]int{"": 0}
	last := map[int]int{}
	add := func(parent int, e entry) int {
		e.left, e.right, e.kids = noStream, noStream, noStream
		entries = append(entries, e)
		id := len(entries) - 1
		if prev, ok := last[parent]; ok {
			entries[prev].right = u32(id)
		} else {
			entries[parent].kids = u32(id)
		}
		last[parent] = id
		return id
	}
	var sectors [][]byte
	fat := []uint32{}
	alloc := func(b []byte) uint32 {
		if len(b) == 0 {
			return endOfChain
		}
		first := u32(len(sectors))
		for at := 0; at < len(b); at += size {
			s := make([]byte, size)
			copy(s, b[at:])
			sectors = append(sectors, s)
			fat = append(fat, u32(len(sectors)))
		}
		fat[len(fat)-1] = endOfChain
		return first
	}
	var mini []byte
	var miniFAT []uint32
	ids := make([]int, len(files))
	for i, f := range files {
		dir, name, nested := strings.Cut(f.Path, "/")
		parent := 0
		if nested {
			p, ok := storage[dir]
			if !ok {
				p = add(0, entry{name: dir, kind: storageKind})
				storage[dir] = p
			}
			parent = p
		} else {
			name = dir
		}
		ids[i] = add(parent, entry{name: name, kind: streamKind, size: int64(len(f.Data))})
	}
	for i, f := range files {
		e := &entries[ids[i]]
		if len(f.Data) < 4096 && len(f.Data) > 0 {
			e.start = u32(len(mini) / miniSize)
			for at := 0; at < len(f.Data); at += miniSize {
				s := make([]byte, miniSize)
				copy(s, f.Data[at:])
				mini = append(mini, s...)
				miniFAT = append(miniFAT, u32(len(mini)/miniSize))
			}
			miniFAT[len(miniFAT)-1] = endOfChain
		} else {
			e.start = alloc(f.Data)
		}
	}
	entries[0].start, entries[0].size = alloc(mini), int64(len(mini))
	var mf []byte
	for _, v := range miniFAT {
		mf = le.AppendUint32(mf, v)
	}
	miniStart := alloc(mf)
	var dir []byte
	for _, e := range entries {
		b := make([]byte, entrySize)
		units := utf16.Encode([]rune(e.name))
		for i, u := range units {
			le.PutUint16(b[2*i:], u)
		}
		le.PutUint16(b[64:], u16(2*len(units)+2))
		b[66], b[67] = byte(e.kind), 1
		le.PutUint32(b[68:], e.left)
		le.PutUint32(b[72:], e.right)
		le.PutUint32(b[76:], e.kids)
		le.PutUint32(b[116:], e.start)
		le.PutUint64(b[120:], intconv.Must[uint64](e.size))
		dir = append(dir, b...)
	}
	dirStart := alloc(dir)
	nFAT := 0
	for (len(sectors)+nFAT)*4 > nFAT*size {
		nFAT++
	}
	fatStart := len(sectors)
	for range nFAT {
		fat = append(fat, 0xFFFFFFFD)
	}
	per := size / 4
	for len(fat)%per != 0 {
		fat = append(fat, freeSector)
	}
	for i := range nFAT {
		s := make([]byte, size)
		for j := range per {
			le.PutUint32(s[4*j:], fat[i*per+j])
		}
		sectors = append(sectors, s)
	}
	h := make([]byte, size)
	copy(h, signature[:])
	le.PutUint16(h[24:], 0x3E)
	le.PutUint16(h[26:], u16(map[int]int{9: 3, 12: 4}[shift]))
	le.PutUint16(h[28:], 0xFFFE)
	le.PutUint16(h[30:], u16(shift))
	le.PutUint16(h[32:], 6)
	le.PutUint32(h[44:], u32(nFAT))
	le.PutUint32(h[48:], dirStart)
	le.PutUint32(h[56:], 4096)
	le.PutUint32(h[60:], miniStart)
	le.PutUint32(h[64:], u32((len(miniFAT)*4+size-1)/size))
	le.PutUint32(h[68:], endOfChain)
	for i := range difatInHeader {
		v := uint32(freeSector)
		if i < nFAT {
			v = u32(fatStart + i)
		}
		le.PutUint32(h[76+4*i:], v)
	}
	return append(h, bytes.Join(sectors, nil)...)
}

// u16 and u32 are a count or an index the format holds in 16 or 32 bits.
func u16(v int) uint16 { return intconv.Must[uint16](v) }
func u32(v int) uint32 { return intconv.Must[uint32](v) }

// Summary is a summary information property set (the stream
// "\x05SummaryInformation") of a title in Windows-1252.
func Summary(title string) []byte {
	le := binary.LittleEndian
	add := func(b []byte, v int) []byte { return le.AppendUint32(b, intconv.Must[uint32](v)) }
	head := make([]byte, 48)
	le.PutUint16(head, 0xFFFE)
	le.PutUint32(head[24:], 1)
	le.PutUint32(head[44:], 48)
	value := []byte(title + "\x00")
	for len(value)%4 != 0 {
		value = append(value, 0)
	}
	props := add(add(nil, 2), 1252)
	str := add(add(nil, 0x1E), len(title)+1)
	str = append(str, value...)
	set := add(add(nil, 0), 2)
	set = add(add(set, 1), 8+16)
	set = add(add(set, 2), 8+16+len(props))
	set = append(append(set, props...), str...)
	le.PutUint32(set, intconv.Must[uint32](len(set)))
	return append(head, set...)
}
