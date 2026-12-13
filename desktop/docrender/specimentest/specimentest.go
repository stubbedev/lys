// Package specimentest writes font files a specimen shows that lys
// holds none of: PostScript Type 1 fonts, built from charstrings a test
// writes, and Mac suitcases (.dfont) of TrueType or OpenType fonts.
package specimentest

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/lib/intconv"
)

// Token is a number or an operator of a Type 1 charstring.
type Token interface{ appendTo(b []byte) []byte }

// N is a number of a Type 1 charstring.
type N int32

func (n N) appendTo(b []byte) []byte {
	switch v := int32(n); {
	case v >= -107 && v <= 107:
		return append(b, intconv.Must[byte](v+139))
	case v >= 108 && v <= 1131:
		v -= 108
		return append(b, intconv.Must[byte](247+v>>8), intconv.Must[byte](v&0xff))
	case v >= -1131 && v <= -108:
		v = -v - 108
		return append(b, intconv.Must[byte](251+v>>8), intconv.Must[byte](v&0xff))
	default:
		return binary.BigEndian.AppendUint32(append(b, 255), intconv.Uint32Bits(v))
	}
}

// Op is an operator of a Type 1 charstring; an escaped one is escaped
// plus its second byte.
type Op int

const escaped Op = 12 << 8

func (o Op) appendTo(b []byte) []byte {
	if o >= escaped {
		return append(b, 12, intconv.Must[byte](o-escaped))
	}
	return append(b, intconv.Must[byte](o))
}

// The Type 1 charstring operators.
const (
	HStem           Op = 1
	VStem           Op = 3
	VMoveTo         Op = 4
	RLineTo         Op = 5
	HLineTo         Op = 6
	VLineTo         Op = 7
	RRCurveTo       Op = 8
	ClosePath       Op = 9
	CallSubr        Op = 10
	Return          Op = 11
	HSBW            Op = 13
	EndChar         Op = 14
	RMoveTo         Op = 21
	HMoveTo         Op = 22
	VHCurveTo       Op = 30
	HVCurveTo       Op = 31
	DotSection         = escaped + 0
	VStem3             = escaped + 1
	HStem3             = escaped + 2
	Seac               = escaped + 6
	SBW                = escaped + 7
	Div                = escaped + 12
	CallOtherSubr      = escaped + 16
	Pop                = escaped + 17
	SetCurrentPoint    = escaped + 33
)

// Charstring is the unencrypted Type 1 charstring of program.
func Charstring(program ...Token) []byte {
	var b []byte
	for _, t := range program {
		b = t.appendTo(b)
	}
	return b
}

// Glyph is a glyph of a Type 1 font: its name and its unencrypted
// charstring.
type Glyph struct {
	Name       string
	Charstring []byte
}

// Type1 is a Type 1 font: its names, slant and matrix, its built-in
// encoding (code to glyph name; StandardEncoding when nil), its
// subroutines and glyphs, unencrypted, and how many leading bytes each
// charstring's encryption adds (lenIV; -1 stores them in the clear).
type Type1 struct {
	FontName, FamilyName, FullName, Weight string
	ItalicAngle                            int
	Matrix                                 [6]float64
	Encoding                               map[int]string
	Subrs                                  [][]byte
	Glyphs                                 []Glyph
	LenIV                                  int
}

// Thousandth is the FontMatrix of a font drawn on a 1000-unit em.
var Thousandth = [6]float64{0.001, 0, 0, 0.001, 0, 0}

// PFA is f as a PFA: its clear text, then its private part eexec
// encrypted in hex, then the trailer.
func (f Type1) PFA() []byte {
	enc := hex.EncodeToString(eexec(f.private()))
	var b bytes.Buffer
	b.Write(f.clear())
	for len(enc) > 0 {
		n := min(64, len(enc))
		b.WriteString(enc[:n] + "\n")
		enc = enc[n:]
	}
	b.Write(trailer())
	return b.Bytes()
}

// PFB is f as a PFB: a segment of its clear text, one of its private
// part eexec encrypted, one of the trailer, and the end mark.
func (f Type1) PFB() []byte {
	segment := func(kind byte, data []byte) []byte {
		return slices.Concat([]byte{0x80, kind}, binary.LittleEndian.AppendUint32(nil, intconv.Must[uint32](len(data))), data)
	}
	return slices.Concat(segment(1, f.clear()), segment(2, eexec(f.private())), segment(1, trailer()), []byte{0x80, 3})
}

func (f Type1) clear() []byte {
	m := f.Matrix
	if m == ([6]float64{}) {
		m = Thousandth
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "%%!PS-AdobeFont-1.0: %s 001.000\n11 dict begin\n/FontInfo 8 dict dup begin\n", f.FontName)
	fmt.Fprintf(&b, "/FullName (%s) readonly def\n/FamilyName (%s) readonly def\n/Weight (%s) readonly def\n", f.FullName, f.FamilyName, f.Weight)
	fmt.Fprintf(&b, "/ItalicAngle %d def\n/isFixedPitch false def\n/UnderlinePosition -100 def\n/UnderlineThickness 50 def\nend readonly def\n", f.ItalicAngle)
	fmt.Fprintf(&b, "/FontName /%s def\n", f.FontName)
	if f.Encoding == nil {
		b.WriteString("/Encoding StandardEncoding def\n")
	} else {
		b.WriteString("/Encoding 256 array\n0 1 255 {1 index exch /.notdef put} for\n")
		codes := make([]int, 0, len(f.Encoding))
		for c := range f.Encoding {
			codes = append(codes, c)
		}
		slices.Sort(codes)
		for _, c := range codes {
			fmt.Fprintf(&b, "dup %d /%s put\n", c, f.Encoding[c])
		}
		b.WriteString("readonly def\n")
	}
	fmt.Fprintf(&b, "/PaintType 0 def\n/FontType 1 def\n/FontMatrix [%s %s %s %s %s %s] readonly def\n", num(m[0]), num(m[1]), num(m[2]), num(m[3]), num(m[4]), num(m[5]))
	b.WriteString("/FontBBox {-100 -250 1100 950} readonly def\ncurrentdict end\ncurrentfile eexec\n")
	return b.Bytes()
}

func num(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

func (f Type1) private() []byte {
	var b bytes.Buffer
	b.WriteString("dup /Private 8 dict dup begin\n/RD{string currentfile exch readstring pop}executeonly def\n/ND{noaccess def}executeonly def\n/NP{noaccess put}executeonly def\n")
	fmt.Fprintf(&b, "/lenIV %d def\n/BlueValues [-20 0 700 720] def\n/Subrs %d array\n", f.LenIV, len(f.Subrs))
	for i, s := range f.Subrs {
		cs := f.encrypt(s)
		fmt.Fprintf(&b, "dup %d %d RD ", i, len(cs))
		b.Write(cs)
		b.WriteString(" NP\n")
	}
	fmt.Fprintf(&b, "ND\n2 index /CharStrings %d dict dup begin\n", len(f.Glyphs))
	for _, g := range f.Glyphs {
		cs := f.encrypt(g.Charstring)
		fmt.Fprintf(&b, "/%s %d RD ", g.Name, len(cs))
		b.Write(cs)
		b.WriteString(" ND\n")
	}
	b.WriteString("end\nend\nreadonly put\nnoaccess put\ndup/FontName get exch definefont pop\nmark currentfile closefile\n")
	return b.Bytes()
}

// encrypt is charstring cs encrypted as f stores it.
func (f Type1) encrypt(cs []byte) []byte {
	if f.LenIV < 0 {
		return slices.Clone(cs)
	}
	return encrypt(slices.Concat(make([]byte, f.LenIV), cs), 4330)
}

// eexec is the private part p encrypted after four leading bytes.
func eexec(p []byte) []byte { return encrypt(slices.Concat([]byte("lys!"), p), 55665) }

// encrypt is plain under the Type 1 cipher keyed r.
func encrypt(plain []byte, r uint16) []byte {
	const c1, c2 = 52845, 22719
	out := make([]byte, len(plain))
	for i, p := range plain {
		c := p ^ byte(r>>8)
		out[i] = c
		r = (uint16(c)+r)*c1 + c2
	}
	return out
}

// trailer is what follows a Type 1 font's encrypted part: 512 zeros and
// cleartomark.
func trailer() []byte {
	var b bytes.Buffer
	for range 8 {
		b.WriteString("0000000000000000000000000000000000000000000000000000000000000000\n")
	}
	b.WriteString("cleartomark\n")
	return b.Bytes()
}

// Dfont is a Mac suitcase (.dfont) of fonts, each a whole TTF or OTF
// file, as sfnt resources of its resource fork in order: the data of
// each after the 256-byte header, then the map listing them.
func Dfont(fonts ...[]byte) []byte {
	const dataAt, typeListAt = 256, 28
	var data []byte
	refs := make([]byte, 0, 12*len(fonts))
	for i, f := range fonts {
		refs = binary.BigEndian.AppendUint16(refs, uint16(128+i))
		refs = binary.BigEndian.AppendUint16(refs, 0xffff)
		refs = binary.BigEndian.AppendUint32(refs, intconv.Must[uint32](len(data)))
		refs = binary.BigEndian.AppendUint32(refs, 0)
		data = binary.BigEndian.AppendUint32(data, intconv.Must[uint32](len(f)))
		data = append(data, f...)
	}
	types := slices.Concat([]byte{0, 0}, []byte("sfnt"), binary.BigEndian.AppendUint16(nil, intconv.Must[uint16](len(fonts)-1)), []byte{0, 10})
	resourceMap := slices.Concat(make([]byte, 24), binary.BigEndian.AppendUint16(nil, typeListAt), binary.BigEndian.AppendUint16(nil, intconv.Must[uint16](typeListAt+len(types)+len(refs))), types, refs)
	header := make([]byte, dataAt)
	binary.BigEndian.PutUint32(header, dataAt)
	binary.BigEndian.PutUint32(header[4:], intconv.Must[uint32](dataAt+len(data)))
	binary.BigEndian.PutUint32(header[8:], intconv.Must[uint32](len(data)))
	binary.BigEndian.PutUint32(header[12:], intconv.Must[uint32](len(resourceMap)))
	return slices.Concat(header, data, resourceMap)
}
