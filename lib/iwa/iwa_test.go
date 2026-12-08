package iwa_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/iwa"
	"github.com/stubbedev/lys/lib/iwa/iwatest"
)

// sample is an archive of two objects: a document of one message, of a
// title and a nested message, and a storage of two messages, its text
// a long run of one letter and a fixed width field.
func sample() ([]byte, []byte) {
	stream := iwatest.Stream(
		iwatest.Object{ID: 1, Messages: []iwatest.Message{{Type: 10000, Data: slices.Concat(iwatest.Bytes(1, []byte("Title")),
			iwatest.Bytes(2, iwatest.Varint(1, 300)))}}},
		iwatest.Object{ID: 7, Messages: []iwatest.Message{
			{Type: 2001, Data: iwatest.Bytes(3, []byte("Text "+strings.Repeat("a", 200)))},
			{Type: 2002, Data: []byte{0x0d, 1, 2, 3, 4}},
		}},
	)
	return stream, iwatest.Archive(stream, 64)
}

// An archive decompresses chunk by chunk, literals and copies alike, to
// the data it holds, which reads as its objects, each its identifier
// and its messages' types and fields.
func TestAnArchiveReadsAsItsObjects(t *testing.T) {
	stream, archive := sample()
	data, err := iwa.Decompress(archive, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, stream) {
		t.Fatalf("the archive decompresses to %d bytes unlike the %d it holds", len(data), len(stream))
	}
	objects, err := iwa.Objects(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(objects) != 2 || objects[0].ID != 1 || objects[1].ID != 7 || len(objects[1].Messages) != 2 || objects[1].Messages[1].Type != 2002 {
		t.Fatalf("the archive holds %+v, want objects 1 and 7 of one and two messages", objects)
	}
	var title string
	var nested uint64
	err = iwa.Walk(objects[0].Messages[0].Data, func(f iwa.Field) error {
		switch f.Number {
		case 1:
			title = string(f.Data)
		case 2:
			return iwa.Walk(f.Data, func(g iwa.Field) error {
				nested = g.Value
				return nil
			})
		}
		return nil
	})
	if err != nil || title != "Title" || nested != 300 {
		t.Errorf("the document reads %q and %d (%v), want Title and 300", title, nested, err)
	}
	var fixed uint64
	if err := iwa.Walk(objects[1].Messages[1].Data, func(f iwa.Field) error {
		if f.Wire == iwa.Fixed32 {
			fixed = f.Value
		}
		return nil
	}); err != nil || fixed != 0x04030201 {
		t.Errorf("the fixed field reads %#x (%v), want 0x04030201", fixed, err)
	}
}

// An archive cut short, of a chunk without its header, of a copy before
// its block's start, or decompressing past its limit fails as it should;
// a message cut short does too.
func TestADamagedArchiveFails(t *testing.T) {
	_, archive := sample()
	for name, c := range map[string]struct {
		b     []byte
		limit int
		want  error
	}{
		"cut short":      {archive[:len(archive)-3], 1 << 20, iwa.ErrInvalid},
		"no header":      {append([]byte{1}, archive[1:]...), 1 << 20, iwa.ErrInvalid},
		"copy too early": {[]byte{0, 4, 0, 0, 3, 0x0a, 1, 0}, 1 << 20, iwa.ErrInvalid},
		"past its limit": {archive, 100, iwa.ErrTooLarge},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := iwa.Decompress(c.b, c.limit); !errors.Is(err, c.want) {
				t.Errorf("it decompresses with %v, want %v", err, c.want)
			}
		})
	}
	if err := iwa.Walk([]byte{0x0a, 10, 'a'}, func(iwa.Field) error { return nil }); !errors.Is(err, iwa.ErrInvalid) {
		t.Errorf("a field past its message's end walks with %v, want invalid", err)
	}
	if _, err := iwa.Objects([]byte{40, 8, 1}); !errors.Is(err, iwa.ErrInvalid) {
		t.Errorf("an ArchiveInfo past the data's end reads with %v, want invalid", err)
	}
}

// An archive, however damaged, decompresses within its limit or fails,
// and its objects read or fail.
func FuzzArchive(f *testing.F) {
	_, archive := sample()
	f.Add(archive)
	f.Fuzz(func(t *testing.T, b []byte) {
		data, err := iwa.Decompress(b, 1<<20)
		if err != nil {
			return
		}
		if len(data) > 1<<20 {
			t.Fatalf("decompressed %d bytes past the limit", len(data))
		}
		objects, err := iwa.Objects(data)
		if err != nil {
			return
		}
		for _, o := range objects {
			for _, m := range o.Messages {
				_ = iwa.Walk(m.Data, func(iwa.Field) error { return nil })
			}
		}
	})
}
