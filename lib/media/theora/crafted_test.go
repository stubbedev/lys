package theora_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math/bits"
	"testing"

	"github.com/stubbedev/lys/lib/media/theora"
)

// bitWriter writes fields most significant bit first.
type bitWriter struct {
	b    []byte
	used int
}

func (w *bitWriter) put(v uint64, n int) *bitWriter {
	for i := n - 1; i >= 0; i-- {
		if w.used%8 == 0 {
			w.b = append(w.b, 0)
		}
		w.b[len(w.b)-1] |= byte(v>>i&1) << (7 - w.used%8)
		w.used++
	}
	return w
}

func header(kind byte, body []byte) []byte {
	return append(append([]byte{kind}, "theora"...), body...)
}

// identification is the header of a stream of one macro block shown
// whole, in 4:2:0.
func identification(change func(b []byte)) []byte {
	b := make([]byte, 35)
	b[0], b[1], b[2] = 3, 2, 1
	binary.BigEndian.PutUint16(b[3:], 1)
	binary.BigEndian.PutUint16(b[5:], 1)
	b[9], b[12] = 16, 16
	b[18], b[22] = 25, 1
	if change != nil {
		change(b)
	}
	return header(0x80, b)
}

// craftedSetup is a setup header without a loop filter, whose matrices
// all divide by 40 and whose Huffman codes are the tokens themselves in
// five bits. tree writes a table when it is not nil.
func craftedSetup(tree func(w *bitWriter)) []byte {
	w := &bitWriter{}
	w.put(0, 3)
	for range 2 {
		w.put(6, 4)
		for range 64 {
			w.put(100, 7)
		}
	}
	w.put(0, 9)
	for range 64 {
		w.put(10, 8)
	}
	w.put(62, bits.Len(62))
	for i := range 5 {
		w.put(0, 1)
		if i >= 2 {
			w.put(0, 1)
		}
	}
	if tree == nil {
		tree = func(w *bitWriter) { tokenTree(w, 0, 0) }
	}
	for range 80 {
		tree(w)
	}
	return header(0x82, w.b)
}

func tokenTree(w *bitWriter, token uint64, depth int) {
	if depth == 5 {
		w.put(1, 1).put(token, 5)
		return
	}
	w.put(0, 1)
	tokenTree(w, token<<1, depth+1)
	tokenTree(w, token<<1|1, depth+1)
}

var comment = header(0x81, nil)

// intraFrame is the header of an intra frame of quality 0, with the
// indices of the DC tokens' tables.
func intraFrame() *bitWriter { return new(bitWriter).put(0, 1+1+6+1+3).put(0, 4+4) }

func craftedDecoder(t *testing.T) *theora.Decoder {
	t.Helper()
	d, err := theora.NewDecoder(identification(nil), comment, craftedSetup(nil))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// A run of zero ended blocks is one of every block not yet ended, those
// whose next token starts later included, and a block without AC
// coefficients is flat: here the first luma block's DC coefficient of 1
// predicts the others'.
func TestARunOfZeroEndsEveryBlock(t *testing.T) {
	packet := intraFrame().put(9, 5).put(6, 5).put(0, 12).put(0, 4+4)
	pictures, err := craftedDecoder(t).Decode(packet.b, 0)
	if err != nil {
		t.Fatal(err)
	}
	p := pictures[0]
	for i, v := range p.Y {
		if v != 129 {
			t.Fatalf("luma sample %d is %d, want 129", i, v)
		}
	}
	for i := range p.Cb {
		if p.Cb[i] != 128 || p.Cr[i] != 128 {
			t.Fatalf("chroma sample %d is %d and %d, want 128", i, p.Cb[i], p.Cr[i])
		}
	}
}

func TestInvalidFramesFail(t *testing.T) {
	d := craftedDecoder(t)
	if _, err := d.Decode(intraFrame().put(6, 5).put(0, 12).put(0, 8).b, 0); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name   string
		packet *bitWriter
	}{
		{"a header packet", new(bitWriter).put(0x80, 8)},
		{"reserved bits set", new(bitWriter).put(1, 1+1+6+1+3).put(0, 64)},
		{"more blocks ended than there are", intraFrame().put(5, 5).put(0, 4).put(0, 64)},
		{"zeros past the last coefficient", intraFrame().put(9, 5).put(4, 5).put(0, 3).put(0, 8).put(8, 5).put(63, 6).put(0, 64)},
		{"a value past the last coefficient", intraFrame().put(8, 5).put(60, 6).put(4, 5).put(0, 3).put(0, 8).put(29, 5).put(0, 4).put(0, 64)},
		{"super blocks past the last", new(bitWriter).put(1, 2).put(0, 6+1).put(1, 1).put(63, 6).put(0, 64)},
		{"no tokens", intraFrame()},
	} {
		if _, err := d.Decode(c.packet.b, 0); !errors.Is(err, theora.ErrInvalidFrame) {
			t.Errorf("%s: %v, want ErrInvalidFrame", c.name, err)
		}
	}
}

func TestInvalidHeadersFail(t *testing.T) {
	id, setup := identification(nil), craftedSetup(nil)
	changed := func(at int, v byte) []byte {
		return identification(func(b []byte) { b[at] = v })
	}
	deep := craftedSetup(func(w *bitWriter) { w.put(0, 40) })
	wide := craftedSetup(func(w *bitWriter) {
		w.put(0, 1).put(1, 1).put(0, 5)
		tokenTree(w, 0, 0)
	})
	for _, c := range []struct {
		name               string
		id, comment, setup []byte
	}{
		{"no headers", nil, nil, nil},
		{"a cut identification header", id[:20], comment, setup},
		{"headers out of order", id, setup, comment},
		{"version 4", changed(0, 4), comment, setup},
		{"version 3.3", changed(1, 3), comment, setup},
		{"no macro blocks", changed(4, 0), comment, setup},
		{"no picture", changed(9, 0), comment, setup},
		{"a picture past the frame", changed(9, 17), comment, setup},
		{"a picture moved past the frame", changed(13, 1), comment, setup},
		{"no frame rate", changed(18, 0), comment, setup},
		{"pixel format 1", changed(34, 1<<3), comment, setup},
		{"reserved bits set", changed(34, 1), comment, setup},
		{"65535 macro blocks", identification(func(b []byte) { b[3], b[4] = 0xff, 0xff }), comment, setup},
		{"8192x8192", identification(func(b []byte) { b[3], b[4], b[5], b[6] = 2, 0, 2, 0 }), comment, setup},
		{"no setup", id, comment, header(0x82, nil)},
		{"a cut setup header", id, comment, setup[:len(setup)-9]},
		{"a code of 40 bits", id, comment, deep},
		{"a table of 33 codes", id, comment, wide},
	} {
		if _, err := theora.NewDecoder(c.id, c.comment, c.setup); !errors.Is(err, theora.ErrInvalidHeader) {
			t.Errorf("%s: %v, want ErrInvalidHeader", c.name, err)
		}
	}
}

// The picture region is counted from the coded frame's lower left: here
// it straddles the upper two blocks, the left one bright.
func TestCropsToThePictureRegion(t *testing.T) {
	d, err := theora.NewDecoder(identification(func(b []byte) { b[9], b[12], b[13], b[14] = 4, 8, 6, 8 }), comment, craftedSetup(nil))
	if err != nil {
		t.Fatal(err)
	}
	// The lower blocks end, the upper right one undoes its prediction of
	// 62, the upper left one is 69, and the chroma blocks end.
	packet := intraFrame().put(1, 5).put(21, 5).put(1, 1).put(62-37, 5).put(22, 5).put(0, 1+9).put(1, 5)
	packet.put(0, 4+4).put(1, 5)
	pictures, err := d.Decode(packet.b, 0)
	if err != nil {
		t.Fatal(err)
	}
	p := pictures[0]
	if p.Width != 4 || p.Height != 8 {
		t.Fatalf("a picture of %dx%d, want 4x8", p.Width, p.Height)
	}
	for y := range p.Height {
		if row := p.Y[y*p.StrideY:][:p.Width]; !bytes.Equal(row, []byte{214, 214, 128, 128}) {
			t.Fatalf("row %d is %d", y, row)
		}
	}
}
