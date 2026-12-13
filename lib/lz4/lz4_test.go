package lz4

import (
	"bytes"
	"errors"
	"testing"
)

// A block of literals alone decodes to them, and one whose match
// overlaps what it copies repeats it; a long run of literals counts its
// length on in further bytes.
func TestABlockDecodes(t *testing.T) {
	long := bytes.Repeat([]byte("x"), 300)
	for name, c := range map[string]struct {
		src  []byte
		want string
	}{
		"literals": {append([]byte{0x50}, "hello"...), "hello"},
		"overlap":  {append(append([]byte{0x36}, "abc"...), 3, 0, 0x00), "abcabcabcabca"},
		"long":     {append([]byte{0xf0, 255, 30}, long...), string(long)},
	} {
		got, err := Block([]byte("pre"), c.src, 1<<10)
		if err != nil || string(got) != "pre"+c.want {
			t.Errorf("%s: %q, %v, want %q", name, got, err, "pre"+c.want)
		}
	}
}

// A block that does not hold what it says is corrupt: literals past its
// end, a match of offset 0 or before the output, a length or offset cut
// short, or more output than allowed.
func TestACorruptBlockFails(t *testing.T) {
	for name, c := range map[string]struct {
		src   []byte
		limit int
	}{
		"literals": {[]byte{0x50, 'a'}, 100},
		"zero":     {[]byte{0x10, 'a', 0, 0}, 100},
		"before":   {[]byte{0x10, 'a', 9, 0}, 100},
		"offset":   {[]byte{0x10, 'a', 1}, 100},
		"length":   {[]byte{0xf0, 255}, 100},
		"limit":    {append([]byte{0x50}, "hello"...), 4},
		"match":    {[]byte{0x1f, 'a', 1, 0, 200}, 100},
	} {
		if _, err := Block(nil, c.src, c.limit); !errors.Is(err, ErrCorrupt) {
			t.Errorf("%s: %v, want corrupt", name, err)
		}
	}
}

func FuzzBlock(f *testing.F) {
	f.Add(append(append([]byte{0x36}, "abc"...), 3, 0, 0x00))
	f.Fuzz(func(t *testing.T, src []byte) {
		out, err := Block(nil, src, 1<<16)
		if err == nil && len(out) > 1<<16 {
			t.Fatalf("%d bytes out of a limit of %d", len(out), 1<<16)
		}
	})
}
