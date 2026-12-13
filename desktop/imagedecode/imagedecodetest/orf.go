package imagedecodetest

import (
	"encoding/binary"
	"math/bits"

	"github.com/stubbedev/lys/lib/intconv"
)

// ORFParams are the parameters of Olympus's raw coding that its maker
// note's image processing IFD gives in tags 0x0640 to 0x0649 and 0x0650
// to 0x0653, in order (ORFParamTag).
type ORFParams [14]uint16

// ORFParamTag is the tag of the parameter i of ORFParams.
func ORFParamTag(i int) uint16 {
	if i < 10 {
		return intconv.Must[uint16](0x0640 + i)
	}
	return intconv.Must[uint16](0x0650 + i - 10)
}

// ORFClassic are the parameters that make Olympus's coding the one of
// its older 12-bit files as dcraw decodes them: a sign and two low bits,
// then the high part as a count of up to 12 zeros, the low part's bits
// adapting with the size of the value two columns back, a threshold of
// 32 between the predictor's neighbours, and a 7-byte header.
var ORFClassic = ORFParams{0, 5, 0, 2, 5, 4, 3, 2, 3, 4, 7, 12, 12, 5}

// ORFOptions describe an Olympus ORF file: its maker and model (as EXIF
// names them, "OLYMPUS CORPORATION" and "E-M1MarkII") and camera type
// (its maker note's, "D4593"; "" for none), its raw image's
// size, valid bits and values, the coding's parameters, its maker
// note's black levels (RGGB) and red and blue white balance (in 256ths
// of green; each nil for none), its EXIF CFA pattern (nil for none), a
// preview JPEG (nil none) and IFD0's orientation.
type ORFOptions struct {
	Make, Model string
	CameraType  string
	W, H, Bits  int
	Values      []uint16
	Params      ORFParams
	Black       []uint16
	WB          []uint16
	CFA         []byte
	Preview     []byte
	Orientation uint16
}

// ORF is an Olympus ORF file as o describes it, little-endian and
// beginning IIRO: IFD0 is the raw image (16 bits a sample, uncompressed
// as its tags say, its strip in Olympus's coding), with the maker, the
// model, the preview and the Exif IFD, whose maker note ("OLYMPUS", its
// offsets from its own head) holds the image processing IFD.
func ORF(o ORFOptions) []byte {
	le := binary.LittleEndian
	sub := []noteTag{}
	if o.WB != nil {
		sub = append(sub, noteTag{0x0100, 3, le.AppendUint16(le.AppendUint16(nil, o.WB[0]), o.WB[1])})
	}
	if o.Black != nil {
		var b []byte
		for _, v := range o.Black {
			b = le.AppendUint16(b, v)
		}
		sub = append(sub, noteTag{0x0600, 3, b})
	}
	sub = append(sub, noteTag{0x0611, 3, le.AppendUint16(nil, intconv.Must[uint16](o.Bits))})
	for i, p := range o.Params {
		sub = append(sub, noteTag{ORFParamTag(i), 3, le.AppendUint16(nil, p)})
	}
	var main []noteTag
	if o.CameraType != "" {
		main = append(main, noteTag{0x0207, 2, append([]byte(o.CameraType), 0)})
	}
	exif := []TIFFTag{{0x927C, 7, byteValues(olympusMakerNote(main, sub))}}
	if o.CFA != nil {
		cfa := []float64{2, 0, 2, 0}
		for _, c := range o.CFA {
			cfa = append(cfa, float64(c))
		}
		exif = append(exif, TIFFTag{0xA302, 7, cfa})
	}
	ifd0 := &RawIFD{Orientation: o.Orientation, JPEG: o.Preview, Compression: 1, Strip: OlympusEncode(o), Pointers: []IFDPointer{{0x8769, &RawIFD{Tags: exif}}}, Tags: []TIFFTag{
		{0x0100, 4, []float64{float64(o.W)}},
		{0x0101, 4, []float64{float64(o.H)}},
		{0x0102, 3, []float64{16}},
		{0x0106, 3, []float64{1}},
		{0x010F, 2, ascii(o.Make)},
		{0x0110, 2, ascii(o.Model)},
		{0x0115, 3, []float64{1}},
	}}
	return TIFFRaw("IIRO", ifd0)
}

// noteTag is a tag of a maker note's IFD and its value bytes.
type noteTag struct {
	tag, typ uint16
	value    []byte
}

// olympusMakerNote is Olympus's maker note: "OLYMPUS", its byte order
// and version, and an IFD of the main tags and a last one (0x2040, an
// IFD) leading to the image processing IFD of sub's tags, every offset
// counted from the note's head.
func olympusMakerNote(main, sub []noteTag) []byte {
	const head = 12
	mainSize := 2 + 12*(len(main)+1) + 4
	subAt := head + mainSize
	subIFD := noteIFD(binary.LittleEndian, sub, subAt+2+12*len(sub)+4)
	mainIFD := noteIFD(binary.LittleEndian, append(main, noteTag{0x2040, 13, binary.LittleEndian.AppendUint32(nil, intconv.Must[uint32](subAt))}), subAt+len(subIFD))
	return append(append(append([]byte("OLYMPUS\x00II\x03\x00"), mainIFD[:mainSize]...), subIFD...), mainIFD[mainSize:]...)
}

// noteIFD is an IFD of tags in byte order bo, then the values that do
// not fit their entries, which are to lie at dataAt.
func noteIFD(bo binary.AppendByteOrder, tags []noteTag, dataAt int) []byte {
	ifd := bo.AppendUint16(nil, intconv.Must[uint16](len(tags)))
	start := dataAt
	var data []byte
	for _, t := range tags {
		size := map[uint16]int{2: 1, 3: 2, 4: 4, 7: 1, 13: 4}[t.typ]
		ifd = bo.AppendUint16(ifd, t.tag)
		ifd = bo.AppendUint16(ifd, t.typ)
		ifd = bo.AppendUint32(ifd, intconv.Must[uint32](len(t.value)/size))
		if len(t.value) <= 4 {
			ifd = append(ifd, append(t.value, make([]byte, 4-len(t.value))...)...)
			continue
		}
		ifd = bo.AppendUint32(ifd, intconv.Must[uint32](start+len(data)))
		data = append(data, t.value...)
	}
	return append(append(ifd, 0, 0, 0, 0), data...)
}

// OlympusEncode codes o's values in Olympus's coding with o's
// parameters, as LibRaw's olympus_load_raw decodes it: the header (as
// many bytes as 0x0653 says holding 1, then two zero bytes), then for
// each pixel a sign bit, the low bits 0x0643 and 0x0640 say, the high
// part of the rest as a count of zeros ended by a one (or, at 0x0652
// zeros, in the bits left to 15 and a bit skipped), and its low part in
// as many bits as the value two columns back and the run of small ones
// before it give, the rest predicted from the neighbours two left, two
// up and two up and left. The strip is padded with as many bytes as a
// decoder may read ahead. The coding of 0x0643 values past 2 is not
// written.
func OlympusEncode(o ORFOptions) []byte {
	p := o.Params
	t640, t641, t642, t643, t644 := int32(p[0]), int32(p[1]), int32(p[2]), int32(p[3]), int32(p[4])
	t645, t646, t647, t648, t649 := int32(p[5]), int32(p[6]), int32(p[7]), int32(p[8]), int32(p[9])
	t650, t651, t652 := int32(p[10]), int32(p[11]), max(1, int32(p[12]))
	var w bitWriter
	for range int(p[13]) - 1 {
		w.put(8, 0)
	}
	w.put(8, 1)
	w.put(16, 0)
	h := o.H + o.H&1
	raw := make([]uint16, o.W*h)
	var context [4]int32
	var lpred, pred1, glc, older int32
	for row := range h {
		for col := range o.W {
			prev := older
			older = glc
			psel := int32(0)
			if col > 1 && int32(1)<<(t645&31) >= prev {
				psel = context[3] + 1
			}
			context[3], context[2] = context[2], psel
			wbits := t649
			if col > 1 {
				t1, t2 := t650, t649
				if psel >= t646 {
					t1, t2 = t648, t647
				}
				wbits = t2 + max(int32(bits.Len32(uint32(prev)&0xffff))-t1, -1) + 1 //nolint:gosec // a coded value's bits
			}
			wbits = min(wbits, t651)
			v := pred1
			if col < 2 {
				v = 0
			}
			wPred := context[1]
			if col < 2 {
				wPred = t642
			}
			n, nw := t642, t642
			if row >= 2 {
				n = int32(raw[(row-2)*o.W+col] >> t640)
				if col >= 2 {
					nw = int32(raw[(row-2)*o.W+col-2] >> t640)
				}
			}
			n = olympusPredict(wPred, n, nw, int32(1)<<t641)
			value := int32(0)
			if row < o.H {
				value = int32(o.Values[row*o.W+col])
			}
			lowBits := value & (1<<t640 - 1)
			rest := value>>t640 - n
			var t643bits, code, gcode, vbits int32
			switch t643 {
			case 0:
				code = rest
			case 1:
				t643bits = rest & 1
				code = (rest-t643bits)/2 - v
			case 2:
				t643bits = rest & 3
				code = (rest-t643bits)/4 - v
			default:
				panic("imagedecodetest: an Olympus coding of 0x0643 past 2")
			}
			sign := int32(0)
			glc = code
			if code < 0 {
				sign, glc = 1, ^code
			}
			high := glc >> wbits
			w.put(1, uint64(sign))
			w.put(int(t643), uint64(t643bits))
			w.put(int(t640), uint64(lowBits)) //nolint:gosec // non-negative low bits
			zeros := min(high, t652)
			for range zeros {
				w.put(1, 0)
			}
			if high < t652 {
				w.put(1, 1)
			} else {
				if high>>(15-wbits) != 0 {
					panic("imagedecodetest: an Olympus value past its coding's reach")
				}
				w.put(int(15-wbits), uint64(high)) //nolint:gosec // checked within its bits
				w.put(1, 0)
			}
			w.put(int(wbits), uint64(glc&(1<<wbits-1))) //nolint:gosec // the low bits
			switch t643 {
			case 1:
				gcode = t643bits + 2*(v+code)
				vbits = v + gcode>>1
			case 2:
				gcode = t643bits + 4*(v+code)
				vbits = (gcode>>1)&^1 + v + gcode>>2
			default:
				gcode = code
			}
			pred1 = context[0]
			context[0] = 0
			if t644 != 15 {
				context[0] = vbits >> t644
			}
			context[1] = lpred
			lpred = gcode + n
			raw[row*o.W+col] = uint16(lowBits + (gcode+n)<<t640) //nolint:gosec // the value coded
		}
	}
	return append(w.flush(), make([]byte, 8)...)
}

// olympusPredict is the prediction from the neighbours two left (w),
// two up (n) and two up and left (nw), as LibRaw's olympus_load_raw
// makes it with threshold t.
func olympusPredict(w, n, nw, t int32) int32 {
	if w >= n && nw >= w {
		return n
	}
	switch {
	case nw <= n && w >= n:
		return w
	case nw < n || w >= n:
		if nw > w || w >= n {
			switch {
			case abs32(n-nw) > t:
				return n + w - nw
			case abs32(w-nw) <= t:
				return (n + w) >> 1
			default:
				return n + w - nw
			}
		}
		return n
	}
	return w
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}
