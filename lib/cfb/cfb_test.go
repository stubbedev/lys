package cfb

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/cfb/cfbtest"
)

// sample is a file of 1<<shift byte sectors of a small stream, one of
// several sectors, one in a storage and an empty one.
func sample(t testing.TB, shift int) ([]byte, []cfbtest.File) {
	t.Helper()
	big := bytes.Repeat([]byte("0123456789abcdef"), 700)
	files := []cfbtest.File{
		{Path: "WordDocument", Data: big},
		{Path: "\x05SummaryInformation", Data: []byte("summary of the document")},
		{Path: "ObjectPool/Contents", Data: []byte("an embedded object's bytes, long enough for two mini sectors of sixty-four")},
		{Path: "Empty"},
	}
	return cfbtest.Build(files, shift), files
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
		got, err := r.ReadFile(f.Path, 1<<20)
		if err != nil {
			t.Fatalf("%s: %v", f.Path, err)
		}
		if !bytes.Equal(got, f.Data) && (len(got) != 0 || len(f.Data) != 0) {
			t.Errorf("%s reads %d bytes, not the %d written", f.Path, len(got), len(f.Data))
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
