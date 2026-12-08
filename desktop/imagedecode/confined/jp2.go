package confined

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/third_party/folio/jpx"
	"github.com/stubbedev/lys/lib/third_party/folio/syntax"
)

// The heads of a JP2 or JPX file (its signature box) and of a bare
// JPEG 2000 codestream (SOC then SIZ).
var (
	jp2Signature = []byte{0, 0, 0, 12, 'j', 'P', ' ', ' ', 0x0d, 0x0a, 0x87, 0x0a}
	j2kHead      = []byte{0xff, 0x4f, 0xff, 0x51}
)

// isJP2 reports the head of a JP2 or JPX file or a bare codestream.
func isJP2(head []byte) bool {
	return bytes.HasPrefix(head, jp2Signature) || bytes.HasPrefix(head, j2kHead)
}

// The enumerated colour spaces a JP2 colour specification names that
// a picture is shown in.
const (
	jp2CMYK = 12
	jp2SRGB = 16
	jp2Grey = 17
	jp2SYCC = 18
)

// jp2Channel is how a channel of a JP2 picture is shown: its type (0
// colour, 1 opacity, 2 opacity premultiplied into the colour) and the
// colour it is (from 1), or 0 for the whole picture.
type jp2Channel struct{ typ, assoc int }

// jp2Mapping is where a channel's samples come from: a component, or a
// column of the palette that component indexes.
type jp2Mapping struct {
	component int
	column    int
	palette   bool
}

// jp2Header is what a JP2 file's header says of its codestream: its
// colour space (an enumerated one, or 0 for an ICC profile, icc; -1
// where it names none), its palette, the channels the palette makes, and how
// each channel is shown.
type jp2Header struct {
	colour   int
	icc      []byte
	palette  [][]uint8
	mappings []jp2Mapping
	channels map[int]jp2Channel
}

// decodeJP2 decodes a JP2 or JPX file, or a bare codestream, of at most
// maxPixels pixels, with folio's JPEG 2000 decoder: its channels mapped
// through its palette and shown as their definitions and its colour
// space say.
func decodeJP2(data []byte, maxPixels int) (image.Image, error) {
	cs, hd, err := jp2Boxes(data)
	if err != nil {
		return nil, err
	}
	w, h, n, err := j2kSize(cs)
	if err != nil {
		return nil, err
	}
	if err := checkSize(w, h, maxPixels); err != nil {
		return nil, err
	}
	img, err := jpx.Decode(cs, hd.palette != nil, int64(maxPixels)*int64(n))
	switch {
	case errors.Is(err, syntax.ErrUnsupported):
		return nil, fmt.Errorf("%w: %w", ErrUnsupported, err)
	case err != nil:
		return nil, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	return hd.picture(img)
}

// jp2Boxes are a file's codestream and its header: a bare codestream
// with none, shown by its component count; else the boxes to its first
// contiguous codestream (jp2c), the header (jp2h) before it. A JPX
// codestream in fragments (ftbl) is not read.
func jp2Boxes(data []byte) ([]byte, jp2Header, error) {
	hd := jp2Header{colour: -1}
	if bytes.HasPrefix(data, j2kHead) {
		return data, hd, nil
	}
	s := &span{b: data}
	fragmented := false
	for boxes := 0; s.off < len(data) && boxes < maxIFDEntries; boxes++ {
		kind, body, err := jp2Box(s)
		if err != nil {
			return nil, jp2Header{}, err
		}
		switch kind {
		case "jp2h":
			if hd, err = readJP2Header(body); err != nil {
				return nil, jp2Header{}, err
			}
		case "jp2c":
			return body, hd, nil
		case "ftbl":
			fragmented = true
		}
	}
	if fragmented {
		return nil, jp2Header{}, fmt.Errorf("%w: a codestream in fragments", ErrUnsupported)
	}
	return nil, jp2Header{}, fmt.Errorf("%w: no codestream", ErrDamaged)
}

// jp2Box is the next box of s: its kind and body, a length of 0 running
// to the end and of 1 given in the 64 bits after the kind.
func jp2Box(s *span) (string, []byte, error) {
	head, err := s.take(8)
	if err != nil {
		return "", nil, err
	}
	size, kind := uint64(binary.BigEndian.Uint32(head)), string(head[4:])
	header := uint64(8)
	switch size {
	case 0:
		size = intconv.Must[uint64](len(s.b)-s.off) + header
	case 1:
		long, err := s.take(8)
		if err != nil {
			return "", nil, err
		}
		size, header = binary.BigEndian.Uint64(long), 16
	}
	if size < header {
		return "", nil, fmt.Errorf("%w: a %q box of %d bytes", ErrDamaged, kind, size)
	}
	body, err := s.take(size - header)
	return kind, body, err
}

// readJP2Header reads a header box's colour specification (the first),
// palette, component mapping and channel definitions.
func readJP2Header(data []byte) (jp2Header, error) {
	hd := jp2Header{colour: -1}
	s := &span{b: data}
	be := binary.BigEndian
	for s.off < len(data) {
		kind, body, err := jp2Box(s)
		if err != nil {
			return jp2Header{}, err
		}
		switch kind {
		case "colr":
			if hd.colour != -1 || len(body) < 3 {
				continue
			}
			switch body[0] {
			case 1:
				if len(body) < 7 {
					return jp2Header{}, fmt.Errorf("%w: a colour specification of %d bytes", ErrDamaged, len(body))
				}
				hd.colour = int(be.Uint32(body[3:]))
			case 2, 3:
				hd.colour, hd.icc = 0, body[3:]
			default:
				return jp2Header{}, fmt.Errorf("%w: colour specification method %d", ErrUnsupported, body[0])
			}
		case "pclr":
			if hd.palette, err = readJP2Palette(body); err != nil {
				return jp2Header{}, err
			}
		case "cmap":
			if len(body)%4 != 0 {
				return jp2Header{}, fmt.Errorf("%w: a component mapping of %d bytes", ErrDamaged, len(body))
			}
			for i := 0; i < len(body); i += 4 {
				m := jp2Mapping{component: int(be.Uint16(body[i:])), column: int(body[i+3]), palette: body[i+2] == 1}
				if body[i+2] > 1 {
					return jp2Header{}, fmt.Errorf("%w: a component mapped by type %d", ErrDamaged, body[i+2])
				}
				hd.mappings = append(hd.mappings, m)
			}
		case "cdef":
			if len(body) < 2 || len(body) != 2+6*int(be.Uint16(body)) {
				return jp2Header{}, fmt.Errorf("%w: channel definitions of %d bytes", ErrDamaged, len(body))
			}
			hd.channels = map[int]jp2Channel{}
			for i := 2; i < len(body); i += 6 {
				hd.channels[int(be.Uint16(body[i:]))] = jp2Channel{typ: int(be.Uint16(body[i+2:])), assoc: int(be.Uint16(body[i+4:]))}
			}
		}
	}
	if (hd.palette == nil) != (hd.mappings == nil) {
		return jp2Header{}, fmt.Errorf("%w: a palette without its component mapping, or one without a palette", ErrDamaged)
	}
	return hd, nil
}

// readJP2Palette reads a palette's entries, each column's value scaled
// to eight bits; one of more entries than eight bits index is not
// shown.
func readJP2Palette(body []byte) ([][]uint8, error) {
	if len(body) < 3 {
		return nil, fmt.Errorf("%w: a palette of %d bytes", ErrDamaged, len(body))
	}
	entries, columns := int(binary.BigEndian.Uint16(body)), int(body[2])
	if entries < 1 || entries > 256 || columns < 1 || len(body) < 3+columns {
		return nil, fmt.Errorf("%w: a palette of %d entries of %d columns", ErrUnsupported, entries, columns)
	}
	depths := body[3 : 3+columns]
	at := 3 + columns
	out := make([][]uint8, entries)
	for e := range out {
		out[e] = make([]uint8, columns)
		for c, d := range depths {
			bits := int(d&0x7f) + 1
			size := (bits + 7) / 8
			if at+size > len(body) || bits > 32 {
				return nil, fmt.Errorf("%w: a palette cut short", ErrDamaged)
			}
			v := uint64(0)
			for _, b := range body[at : at+size] {
				v = v<<8 | uint64(b)
			}
			at += size
			if d&0x80 != 0 {
				v ^= 1 << (bits - 1)
			}
			out[e][c] = uint8(v * 255 / (1<<bits - 1)) //nolint:gosec // within 0..255
		}
	}
	return out, nil
}

// j2kSize is a codestream's width, height and components, from its
// size marker.
func j2kSize(cs []byte) (int, int, int, error) {
	if len(cs) < 42 || !bytes.HasPrefix(cs, j2kHead) {
		return 0, 0, 0, fmt.Errorf("%w: a codestream of no size marker", ErrDamaged)
	}
	be := binary.BigEndian
	w := int64(be.Uint32(cs[8:])) - int64(be.Uint32(cs[16:]))
	h := int64(be.Uint32(cs[12:])) - int64(be.Uint32(cs[20:]))
	if w <= 0 || h <= 0 || w > math.MaxInt32 || h > math.MaxInt32 {
		return 0, 0, 0, fmt.Errorf("%w: a codestream of %dx%d", ErrDamaged, w, h)
	}
	return int(w), int(h), int(be.Uint16(cs[40:])), nil
}

// picture is img shown as the header says: each channel (a component,
// or a palette column) by its definition, the colour ones in the colour
// space.
func (hd jp2Header) picture(img *jpx.Image) (image.Image, error) {
	n := img.Components
	channels := make([]jp2Mapping, n)
	for c := range channels {
		channels[c] = jp2Mapping{component: c}
	}
	if hd.palette != nil {
		channels = hd.mappings
	}
	for _, m := range channels {
		if m.component >= n || (m.palette && m.column >= len(hd.palette[0])) {
			return nil, fmt.Errorf("%w: a channel of component %d column %d", ErrDamaged, m.component, m.column)
		}
	}
	colours, alpha, premultiplied, err := hd.roles(len(channels))
	if err != nil {
		return nil, err
	}
	out := image.NewNRGBA(image.Rect(0, 0, img.Width, img.Height))
	var cmyk *image.CMYK
	if hd.icc != nil && len(colours) == 4 {
		cmyk = image.NewCMYK(out.Rect)
	}
	var c [4]uint8
	for p := range img.Width * img.Height {
		sample := func(ch int) (uint8, error) {
			m := channels[ch]
			v := img.Pix[p*n+m.component]
			if !m.palette {
				return v, nil
			}
			if int(v) >= len(hd.palette) {
				return 0, fmt.Errorf("%w: pixel %d indexes entry %d of a palette of %d", ErrDamaged, p, v, len(hd.palette))
			}
			return hd.palette[v][m.column], nil
		}
		for k, ch := range colours {
			if c[k], err = sample(ch); err != nil {
				return nil, err
			}
		}
		a := uint8(255)
		if alpha >= 0 {
			if a, err = sample(alpha); err != nil {
				return nil, err
			}
		}
		if premultiplied && a > 0 {
			for k := range colours {
				c[k] = uint8(min(255, int(c[k])*255/int(a)))
			}
		}
		if cmyk != nil {
			copy(cmyk.Pix[4*p:], c[:])
		}
		r, g, b := hd.rgb(c, len(colours))
		copy(out.Pix[4*p:], []uint8{r, g, b, a})
	}
	switch {
	case cmyk != nil:
		return convertCMYK(cmyk, hd.icc, out), nil
	case hd.icc != nil:
		return convertByProfile(out, hd.icc), nil
	}
	return out, nil
}

// roles are which channels are the colour space's colours, in order,
// and which is the picture's opacity (-1 none), premultiplied or not:
// as the channel definitions say, else the first channels the colours
// and, in a bare codestream of two or four, the last the opacity.
func (hd jp2Header) roles(channels int) ([]int, int, bool, error) {
	want, err := hd.colourCount(channels)
	if err != nil {
		return nil, 0, false, err
	}
	colours := make([]int, want)
	alpha, premultiplied := -1, false
	if hd.channels == nil {
		if channels < want {
			return nil, 0, false, fmt.Errorf("%w: %d channels for %d colours", ErrDamaged, channels, want)
		}
		for k := range colours {
			colours[k] = k
		}
		if hd.colour == -1 && (channels == 2 || channels == 4) {
			alpha = channels - 1
		}
		return colours, alpha, false, nil
	}
	for k := range colours {
		colours[k] = -1
	}
	for ch := range channels {
		def, ok := hd.channels[ch]
		switch {
		case !ok || def.typ > 2:
		case def.typ == 0 && def.assoc >= 1 && def.assoc <= want:
			colours[def.assoc-1] = ch
		case def.typ > 0 && def.assoc == 0:
			alpha, premultiplied = ch, def.typ == 2
		}
	}
	for k, ch := range colours {
		if ch < 0 {
			return nil, 0, false, fmt.Errorf("%w: no channel is colour %d", ErrDamaged, k+1)
		}
	}
	return colours, alpha, premultiplied, nil
}

// colourCount is how many colours the colour space has: an ICC
// profile's, or a bare codestream's, as many as the channels not its
// opacity are.
func (hd jp2Header) colourCount(channels int) (int, error) {
	switch hd.colour {
	case jp2Grey:
		return 1, nil
	case jp2SRGB, jp2SYCC:
		return 3, nil
	case jp2CMYK:
		return 4, nil
	case 0, -1:
		colour := channels
		for _, def := range hd.channels {
			if def.typ == 1 || def.typ == 2 {
				colour--
			}
		}
		if hd.channels == nil && hd.colour == -1 && (channels == 2 || channels == 4) {
			colour--
		}
		switch colour {
		case 1, 3, 4:
			return colour, nil
		}
		return 0, fmt.Errorf("%w: %d colour channels of no colour space it shows", ErrUnsupported, colour)
	}
	return 0, fmt.Errorf("%w: colour space %d", ErrUnsupported, hd.colour)
}

// rgb is a pixel's colours in red, green and blue: grey alike in each,
// sYCC turned (full range, as IEC 61966-2-1 gives it), CMYK as ink
// over white.
func (hd jp2Header) rgb(c [4]uint8, colours int) (uint8, uint8, uint8) {
	switch {
	case colours == 1:
		return c[0], c[0], c[0]
	case hd.colour == jp2SYCC:
		y, cb, cr := float64(c[0]), float64(c[1])-128, float64(c[2])-128
		return clampByte(y + float64(1.402*cr)), clampByte(y - float64(0.344136*cb) - float64(0.714136*cr)), clampByte(y + float64(1.772*cb))
	case colours == 4:
		k := 255 - int(c[3])
		ink := func(v uint8) uint8 { return uint8((255 - int(v)) * k / 255) } //nolint:gosec // within 0..255
		return ink(c[0]), ink(c[1]), ink(c[2])
	}
	return c[0], c[1], c[2]
}

// clampByte is v rounded into 0..255.
func clampByte(v float64) uint8 {
	return uint8(math.Round(min(max(v, 0), 255)))
}
