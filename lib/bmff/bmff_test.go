package bmff_test

import (
	"encoding/binary"
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/bmff"
)

func box(typ string, body ...byte) []byte {
	return slices.Concat(binary.BigEndian.AppendUint32(nil, uint32(8+len(body))), []byte(typ), body)
}

// Boxes reads boxes of 32-bit and 64-bit sizes and one running to the
// end, and Child finds the first of a type.
func TestBoxesReadEverySize(t *testing.T) {
	wide := slices.Concat([]byte{0, 0, 0, 1}, []byte("wide"), binary.BigEndian.AppendUint64(nil, 18), []byte{7, 8})
	toEnd := slices.Concat([]byte{0, 0, 0, 0}, []byte("rest"), []byte{9})
	bs, err := bmff.Boxes(slices.Concat(box("ftyp", 1, 2), box("meta"), wide, box("meta", 3), toEnd))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, b := range bs {
		got = append(got, b.Type+string(rune('0'+len(b.Body))))
	}
	if want := []string{"ftyp2", "meta0", "wide2", "meta1", "rest1"}; !slices.Equal(got, want) {
		t.Errorf("Boxes are %v, want %v", got, want)
	}
	if m, ok := bmff.Child(bs, "meta"); !ok || len(m.Body) != 0 || m.Off != 18 {
		t.Errorf("Child is %+v, %v, want the first, empty meta, its body at 18", m, ok)
	}
	if last := bs[len(bs)-1]; !last.ToEnd || last.Off != 53 || bs[2].Off != 34 || bs[2].ToEnd {
		t.Errorf("the boxes lie at %+v", bs)
	}
	if _, ok := bmff.Child(bs, "moov"); ok {
		t.Error("Child finds a box that is not there")
	}
}

// A box running past its bytes, of a size below its header, or a
// header cut short is ErrDamaged, the boxes before it read.
func TestDamagedBoxesAreRefused(t *testing.T) {
	good := box("ftyp", 1)
	for _, c := range []struct {
		name string
		tail []byte
	}{
		{"past its bytes", binary.BigEndian.AppendUint32(nil, 100)},
		{"below its header", slices.Concat([]byte{0, 0, 0, 4}, []byte("tiny"))},
		{"a header cut short", []byte{0, 0, 0}},
		{"a 64-bit size cut short", slices.Concat([]byte{0, 0, 0, 1}, []byte("wide"), []byte{0, 0})},
	} {
		bs, err := bmff.Boxes(slices.Concat(good, c.tail))
		if !errors.Is(err, bmff.ErrDamaged) || len(bs) != 1 || bs[0].Type != "ftyp" {
			t.Errorf("%s: %d boxes, %v; want the ftyp and ErrDamaged", c.name, len(bs), err)
		}
	}
	many := slices.Repeat(box("free"), bmff.MaxBoxes+1)
	if bs, err := bmff.Boxes(many); !errors.Is(err, bmff.ErrDamaged) || len(bs) != bmff.MaxBoxes {
		t.Errorf("%d boxes read of %d, %v; want %d and ErrDamaged", len(bs), bmff.MaxBoxes+1, err, bmff.MaxBoxes)
	}
}

func FuzzBoxes(f *testing.F) {
	f.Add(slices.Concat(box("ftyp", 1, 2), box("meta", box("pitm", 0, 0, 0, 0, 0, 1)...)))
	f.Fuzz(func(t *testing.T, b []byte) {
		bs, _ := bmff.Boxes(b)
		total := 0
		for _, x := range bs {
			total += len(x.Body)
		}
		if total > len(b) || len(bs) > bmff.MaxBoxes {
			t.Fatalf("%d boxes of %d bytes from %d", len(bs), total, len(b))
		}
	})
}
