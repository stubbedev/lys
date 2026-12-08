package cfb

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

// file is a stream of a compound file the tests build: its path, one
// storage deep at most, and its bytes.
type file struct {
	path string
	data []byte
}

// build writes a compound file of files in sectors of 1<<shift bytes,
// version 3 for 512 and 4 for 4096: the directory a
// chain of right siblings under each storage, streams under 4096 bytes
// in the mini stream, the rest in sectors of their own, the FAT last.
func build(t testing.TB, files []file, shift int) []byte {
	t.Helper()
	le := binary.LittleEndian
	size := 1 << shift
	type entry struct {
		name              string
		kind              Kind
		size              int64
		start             uint32
		left, right, kids uint32
	}
	entries := []entry{{name: "Root Entry", kind: Root, left: noStream, right: noStream, kids: noStream}}
	storage := map[string]int{"": 0}
	last := map[int]int{}
	add := func(parent int, e entry) int {
		e.left, e.right, e.kids = noStream, noStream, noStream
		entries = append(entries, e)
		id := len(entries) - 1
		if prev, ok := last[parent]; ok {
			entries[prev].right = uint32(id)
		} else {
			entries[parent].kids = uint32(id)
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
		first := uint32(len(sectors))
		for at := 0; at < len(b); at += size {
			s := make([]byte, size)
			copy(s, b[at:])
			sectors = append(sectors, s)
			fat = append(fat, uint32(len(sectors)))
		}
		fat[len(fat)-1] = endOfChain
		return first
	}
	var mini []byte
	var miniFAT []uint32
	ids := make([]int, len(files))
	for i, f := range files {
		dir, name, nested := strings.Cut(f.path, "/")
		parent := 0
		if nested {
			p, ok := storage[dir]
			if !ok {
				p = add(0, entry{name: dir, kind: Storage})
				storage[dir] = p
			}
			parent = p
		} else {
			name = dir
		}
		ids[i] = add(parent, entry{name: name, kind: Stream, size: int64(len(f.data))})
	}
	for i, f := range files {
		e := &entries[ids[i]]
		if len(f.data) < 4096 && len(f.data) > 0 {
			e.start = uint32(len(mini) / miniSize)
			for at := 0; at < len(f.data); at += miniSize {
				s := make([]byte, miniSize)
				copy(s, f.data[at:])
				mini = append(mini, s...)
				miniFAT = append(miniFAT, uint32(len(mini)/miniSize))
			}
			miniFAT[len(miniFAT)-1] = endOfChain
		} else {
			e.start = alloc(f.data)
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
		le.PutUint16(b[64:], uint16(2*len(units)+2))
		b[66], b[67] = byte(e.kind), 1
		le.PutUint32(b[68:], e.left)
		le.PutUint32(b[72:], e.right)
		le.PutUint32(b[76:], e.kids)
		le.PutUint32(b[116:], e.start)
		le.PutUint64(b[120:], uint64(e.size))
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
	le.PutUint16(h[26:], uint16(map[int]int{9: 3, 12: 4}[shift]))
	le.PutUint16(h[28:], 0xFFFE)
	le.PutUint16(h[30:], uint16(shift))
	le.PutUint16(h[32:], 6)
	le.PutUint32(h[44:], uint32(nFAT))
	le.PutUint32(h[48:], dirStart)
	le.PutUint32(h[56:], 4096)
	le.PutUint32(h[60:], miniStart)
	le.PutUint32(h[64:], uint32((len(miniFAT)*4+size-1)/size))
	le.PutUint32(h[68:], endOfChain)
	for i := range difatInHeader {
		v := uint32(freeSector)
		if i < nFAT {
			v = uint32(fatStart + i)
		}
		le.PutUint32(h[76+4*i:], v)
	}
	return append(h, bytes.Join(sectors, nil)...)
}

// sample is a file of 1<<shift byte sectors of a small stream, one of
// several sectors, one in a storage and an empty one.
func sample(t testing.TB, shift int) ([]byte, []file) {
	t.Helper()
	big := bytes.Repeat([]byte("0123456789abcdef"), 700)
	files := []file{
		{"WordDocument", big},
		{"\x05SummaryInformation", []byte("summary of the document")},
		{"ObjectPool/Contents", []byte("an embedded object's bytes, long enough for two mini sectors of sixty-four")},
		{"Empty", nil},
	}
	return build(t, files, shift), files
}

// A compound file of either version reads back the streams it was
// written with, in the mini stream and in sectors, in the root and in a
// storage, by path, each with its kind and size.
func TestAFileReadsBackItsStreams(t *testing.T) {
	for _, shift := range []int{9, 12} {
		readsBack(t, shift)
	}
}

// readsBack checks the sample file of 1<<shift byte sectors reads back.
func readsBack(t *testing.T, shift int) {
	t.Helper()
	b, files := sample(t, shift)
	r, err := NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatalf("sectors of %d: %v", 1<<shift, err)
	}
	for _, f := range files {
		got, err := r.ReadFile(f.path, 1<<20)
		if err != nil {
			t.Fatalf("%s: %v", f.path, err)
		}
		if !bytes.Equal(got, f.data) && (len(got) != 0 || len(f.data) != 0) {
			t.Errorf("%s reads %d bytes, not the %d written", f.path, len(got), len(f.data))
		}
	}
	var paths []string
	for _, e := range r.Entries() {
		paths = append(paths, e.Path)
	}
	want := []string{"\x05SummaryInformation", "Empty", "ObjectPool", "ObjectPool/Contents", "WordDocument"}
	if !slices.Equal(paths, want) {
		t.Errorf("the entries are %q, want %q", paths, want)
	}
	if e, err := r.Stat("ObjectPool"); err != nil || e.Kind != Storage {
		t.Errorf("ObjectPool stats %+v, %v, want a storage", e, err)
	}
	if e, err := r.Stat("WordDocument"); err != nil || e.Kind != Stream || e.Size != 11200 {
		t.Errorf("WordDocument stats %+v, %v, want a stream of 11200 bytes", e, err)
	}
}

// Reading a stream that is not there, a storage, or a stream over the
// limit fails as it should.
func TestReadingFailsWhereItShould(t *testing.T) {
	b, _ := sample(t, 9)
	r, err := NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.ReadFile("Missing", 1<<20); !errors.Is(err, ErrNotFound) {
		t.Errorf("a missing stream reads with %v, want ErrNotFound", err)
	}
	if _, err := r.ReadFile("ObjectPool", 1<<20); !errors.Is(err, ErrNotFound) {
		t.Errorf("a storage reads with %v, want ErrNotFound", err)
	}
	if _, err := r.ReadFile("WordDocument", 100); err == nil || !strings.Contains(err.Error(), "over the limit") {
		t.Errorf("a stream over the limit reads with %v", err)
	}
}

// A damaged file is refused with ErrFormat: no signature, a header cut
// short, a FAT chain that loops, a directory whose entries reach one
// another in a circle, a stream longer than the file.
func TestDamagedFilesAreRefused(t *testing.T) {
	b, _ := sample(t, 9)
	le := binary.LittleEndian
	damage := map[string]func([]byte) []byte{
		"no signature": func(b []byte) []byte { b[0] = 0; return b },
		"cut short":    func(b []byte) []byte { return b[:300] },
		"a looping FAT": func(b []byte) []byte {
			fatAt := headerSize + int(le.Uint32(b[76:]))*512
			le.PutUint32(b[fatAt:], 0)
			return b
		},
		"a directory circle": func(b []byte) []byte {
			dirAt := headerSize + int(le.Uint32(b[48:]))*512
			le.PutUint32(b[dirAt+entrySize+72:], 1)
			return b
		},
		"a stream longer than the file": func(b []byte) []byte {
			dirAt := headerSize + int(le.Uint32(b[48:]))*512
			le.PutUint32(b[dirAt+entrySize+120:], 1<<30)
			return b
		},
	}
	for name, f := range damage {
		d := f(slices.Clone(b))
		r, err := NewReader(bytes.NewReader(d), int64(len(d)))
		if err == nil {
			_, err = r.ReadFile("WordDocument", 1<<31)
		}
		if !errors.Is(err, ErrFormat) {
			t.Errorf("%s: reading gives %v, want ErrFormat", name, err)
		}
	}
}

// A compound file, however damaged, opens or fails, and its streams read
// or fail, within the bound given.
func FuzzReader(f *testing.F) {
	for _, shift := range []int{9, 12} {
		b, _ := sample(f, shift)
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		r, err := NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return
		}
		for _, e := range r.Entries() {
			if e.Kind == Stream {
				if got, err := r.ReadFile(e.Path, 1<<20); err == nil && int64(len(got)) != e.Size {
					t.Fatalf("%s reads %d bytes of %d", e.Path, len(got), e.Size)
				}
			}
		}
	})
}
