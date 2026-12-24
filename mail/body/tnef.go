package body

import (
	"encoding/binary"
	"iter"
	"strings"
	"unicode/utf16"

	"github.com/stubbedev/lys/mail/charset"
)

// tnefMagic begins a winmail.dat, the parts of a message as Outlook packs
// them into one for others of its kind (MS-OXTNEF).
const tnefMagic = 0x223e9f78

// The attributes of a TNEF stream that are read.
const (
	tnefBody       = 0x0002800c
	tnefProperties = 0x00069003
	tnefNextFile   = 0x00069002
	tnefFileData   = 0x0006800f
	tnefFileTitle  = 0x00018010
	tnefFileProps  = 0x00069005
)

// The bytes of a TNEF stream beside its values: the key behind the magic, and
// the head and checksum of an attribute.
const (
	tnefKey       = 2
	tnefHead      = 9
	tnefChecksum  = 2
	tnefHeadLevel = 1
)

// The MAPI properties that are read.
const (
	mapiBody      = 0x1000
	mapiHTML      = 0x1013
	mapiData      = 0x3701
	mapiShortName = 0x3704
	mapiLongName  = 0x3707
	mapiType      = 0x370e
	// mapiNamed is the first property known by a name written beside it.
	mapiNamed = 0x8000
)

// The types of MAPI properties whose values say their size, and the flag of
// a type with more than one value.
const (
	mapiObject   = 0x0d
	mapiString   = 0x1e
	mapiUnicode  = 0x1f
	mapiBinary   = 0x102
	mapiMultiple = 0x1000
)

const mapiGUID = 16

// mapiWidths are the bytes a value of each other type takes.
var mapiWidths = map[uint16]int{
	0x02: 4, 0x03: 4, 0x04: 4, 0x05: 8, 0x06: 8, 0x07: 8, 0x0a: 4, 0x0b: 4, 0x14: 8, 0x40: 8, 0x48: mapiGUID,
}

type tnefFile struct {
	name, media string
	data        []byte
}

type tnef struct {
	text, html []byte
	files      []tnefFile
}

// littleEndian reads numbers and pieces off the front of a stream. Past its
// end it is spent, and what it reads is zero.
type littleEndian struct {
	b     []byte
	spent bool
}

func (r *littleEndian) take(n uint32) []byte {
	if uint64(n) > uint64(len(r.b)) {
		r.b, r.spent = nil, true
		return nil
	}
	out := r.b[:n:n]
	r.b = r.b[n:]
	return out
}

func (r *littleEndian) u16() uint16 {
	if b := r.take(2); b != nil {
		return binary.LittleEndian.Uint16(b)
	}
	return 0
}

func (r *littleEndian) u32() uint32 {
	if b := r.take(4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}

// sized is a value behind its size, filled up to a multiple of four.
func (r *littleEndian) sized() []byte {
	out := r.take(r.u32())
	r.b = r.b[min((4-len(out)%4)%4, len(r.b)):]
	return out
}

// readTNEF is what the winmail.dat data holds, up to where it breaks off;
// false for one that is none.
func readTNEF(data []byte) (tnef, bool) {
	r := littleEndian{b: data}
	if r.u32() != tnefMagic {
		return tnef{}, false
	}
	r.take(tnefKey)
	var out tnef
	for len(r.b) >= tnefHead && len(out.files) < maxAttachment {
		r.take(tnefHeadLevel)
		id := r.u32()
		value := r.take(r.u32())
		if r.spent {
			break
		}
		r.take(tnefChecksum)
		out.attribute(id, value)
	}
	return out, true
}

func (t *tnef) attribute(id uint32, value []byte) {
	switch id {
	case tnefBody:
		t.text = []byte(terminated(value))
	case tnefProperties:
		for p := range properties(value) {
			switch p.id {
			case mapiBody:
				t.text = []byte(p.text())
			case mapiHTML:
				t.html = p.value
			}
		}
	case tnefNextFile:
		t.files = append(t.files, tnefFile{})
	}
	if len(t.files) == 0 {
		return
	}
	file := &t.files[len(t.files)-1]
	switch id {
	case tnefFileData:
		file.data = value
	case tnefFileTitle:
		if file.name == "" {
			file.name = terminated(value)
		}
	case tnefFileProps:
		file.describe(value)
	}
}

// describe takes in the properties of a file, whose name is longer than its
// title may be.
func (f *tnefFile) describe(value []byte) {
	for p := range properties(value) {
		switch p.id {
		case mapiLongName:
			f.name = p.text()
		case mapiShortName:
			if f.name == "" {
				f.name = p.text()
			}
		case mapiType:
			f.media = strings.ToLower(p.text())
		case mapiData:
			if f.data == nil && p.kind == mapiBinary {
				f.data = p.value
			}
		}
	}
}

// terminated is the text of eight-bit characters b up to its zero.
func terminated(b []byte) string {
	text, _, _ := strings.Cut(string(b), "\x00")
	return string(charset.Decode("", []byte(text), charset.Western))
}

// property is a MAPI property with the first of its values.
type property struct {
	id, kind uint16
	value    []byte
}

func (p property) text() string {
	switch p.kind {
	case mapiUnicode:
		units := make([]uint16, 0, len(p.value)/2)
		for r := (littleEndian{b: p.value}); len(r.b) > 1; {
			u := r.u16()
			if u == 0 {
				break
			}
			units = append(units, u)
		}
		return string(utf16.Decode(units))
	case mapiString:
		return terminated(p.value)
	}
	return ""
}

func properties(b []byte) iter.Seq[property] {
	return func(yield func(property) bool) {
		r := littleEndian{b: b}
		for range r.u32() {
			p := property{kind: r.u16(), id: r.u16()}
			if p.id >= mapiNamed {
				r.take(mapiGUID)
				if byNumber := r.u32() == 0; byNumber {
					r.u32()
				} else {
					r.sized()
				}
			}
			p.value = r.first(p.kind)
			p.kind &^= mapiMultiple
			if r.spent || !yield(p) {
				return
			}
		}
	}
}

// first reads the values of a property of type kind and is the first.
func (r *littleEndian) first(kind uint16) []byte {
	count := uint32(1)
	single := kind &^ mapiMultiple
	width := mapiWidths[single]
	saysSize := single == mapiString || single == mapiUnicode || single == mapiObject || single == mapiBinary
	if !saysSize && width == 0 {
		r.b, r.spent = nil, true
		return nil
	}
	if saysSize || kind != single {
		count = r.u32()
	}
	var first []byte
	for i := uint32(0); i < count && !r.spent; i++ {
		var value []byte
		if saysSize {
			value = r.sized()
		} else {
			value = r.take(uint32(width)) //nolint:gosec // at most mapiGUID
		}
		if i == 0 {
			first = value
		}
	}
	return first
}
