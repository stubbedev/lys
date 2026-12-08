package imagedecode

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"os"

	"github.com/stubbedev/lys/lib/icc"
	"github.com/stubbedev/memory-go"
)

// ErrNoProfile is a picture that embeds no colour profile.
var ErrNoProfile = errors.New("imagedecode: no embedded colour profile")

// The bounds an embedded profile is read within: its bytes, and how much
// of a file's head is read at once to find it.
const (
	maxProfileBytes = 4 << 20
	profileHead     = 8 << 10
)

// EmbeddedProfile is the ICC profile the picture r holds embeds, of the
// formats decoded in process that embed one: a JPEG's APP2 ICC_PROFILE
// chunks in order, a PNG's iCCP chunk, a WebP's ICCP chunk, a TIFF's
// first IFD's InterColorProfile; ErrNoProfile for none.
func EmbeddedProfile(r io.ReaderAt) ([]byte, error) {
	h := &headReader{r: r}
	if err := h.fill(); err != nil {
		return nil, err
	}
	head := h.head
	switch {
	case bytes.HasPrefix(head, []byte{0xff, 0xd8}):
		return jpegProfile(h)
	case bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")):
		return pngProfile(h)
	case len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP":
		return webpProfile(h)
	case bytes.HasPrefix(head, []byte("II*\x00")):
		return tiffProfile(h, binary.LittleEndian)
	case bytes.HasPrefix(head, []byte("MM\x00*")):
		return tiffProfile(h, binary.BigEndian)
	}
	return nil, ErrNoProfile
}

// headReader reads a file's structure from its head, read once, and
// only past it from the file.
type headReader struct {
	r    io.ReaderAt
	head []byte
}

func (h *headReader) fill() error {
	h.head = make([]byte, profileHead)
	n, err := h.r.ReadAt(h.head, 0)
	h.head = h.head[:n]
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("reading for a colour profile: %w", err)
	}
	return nil
}

// at is n bytes at off, n within maxProfileBytes.
func (h *headReader) at(off int64, n int) ([]byte, error) {
	if n < 0 || n > maxProfileBytes || off < 0 {
		return nil, fmt.Errorf("%w: %d bytes at %d", ErrNoProfile, n, off)
	}
	if off+int64(n) <= int64(len(h.head)) {
		return h.head[off : off+int64(n)], nil
	}
	b := make([]byte, n)
	if _, err := h.r.ReadAt(b, off); err != nil {
		return nil, fmt.Errorf("%w: %d bytes at %d: %w", ErrNoProfile, n, off, err)
	}
	return b, nil
}

// jpegProfile joins a JPEG's ICC_PROFILE chunks (APP2), each its
// sequence number and count before its bytes, from its markers before
// its first scan.
func jpegProfile(h *headReader) ([]byte, error) {
	var chunks [][]byte
	total := 0
	for off := int64(2); ; {
		m, err := h.at(off, 4)
		if err != nil {
			return nil, err
		}
		kind, length := m[1], int(binary.BigEndian.Uint16(m[2:]))
		if m[0] != 0xff || kind == 0xda || kind == 0xd9 || length < 2 {
			break
		}
		if kind == 0xe2 && length >= 16 {
			seg, err := h.at(off+4, length-2)
			if err != nil {
				return nil, err
			}
			if bytes.HasPrefix(seg, []byte("ICC_PROFILE\x00")) {
				seq, count := int(seg[12]), int(seg[13])
				if seq < 1 || seq > count || (chunks != nil && count != len(chunks)) {
					return nil, fmt.Errorf("%w: ICC_PROFILE chunk %d of %d", ErrNoProfile, seq, count)
				}
				if chunks == nil {
					chunks = make([][]byte, count)
				}
				if total += len(seg) - 14; total > maxProfileBytes {
					return nil, fmt.Errorf("%w: ICC_PROFILE chunks past %d bytes", ErrNoProfile, maxProfileBytes)
				}
				chunks[seq-1] = seg[14:]
			}
		}
		off += 2 + int64(length)
	}
	if chunks == nil {
		return nil, ErrNoProfile
	}
	out := make([]byte, 0, total)
	for i, c := range chunks {
		if c == nil {
			return nil, fmt.Errorf("%w: no ICC_PROFILE chunk %d of %d", ErrNoProfile, i+1, len(chunks))
		}
		out = append(out, c...)
	}
	return out, nil
}

// pngProfile is a PNG's iCCP chunk's profile (its name, a zero, the
// compression method 0, then zlib data), from its chunks before IDAT.
func pngProfile(h *headReader) ([]byte, error) {
	for off := int64(8); ; {
		c, err := h.at(off, 8)
		if err != nil {
			return nil, err
		}
		length, kind := int64(binary.BigEndian.Uint32(c)), string(c[4:])
		switch kind {
		case "IDAT", "IEND":
			return nil, ErrNoProfile
		case "iCCP":
			body, err := h.at(off+8, int(min(length, maxProfileBytes+1)))
			if err != nil {
				return nil, err
			}
			name := bytes.IndexByte(body, 0)
			if name < 0 || name+2 > len(body) || body[name+1] != 0 {
				return nil, fmt.Errorf("%w: an iCCP chunk of no name or method", ErrNoProfile)
			}
			zr, err := zlib.NewReader(bytes.NewReader(body[name+2:]))
			if err != nil {
				return nil, fmt.Errorf("%w: its iCCP chunk: %w", ErrNoProfile, err)
			}
			defer zr.Close()
			profile, err := io.ReadAll(io.LimitReader(zr, maxProfileBytes))
			if err != nil {
				return nil, fmt.Errorf("%w: its iCCP chunk: %w", ErrNoProfile, err)
			}
			return profile, nil
		}
		off += 12 + length
	}
}

// webpProfile is a WebP's ICCP chunk, from its chunks before its
// picture.
func webpProfile(h *headReader) ([]byte, error) {
	for off := int64(12); ; {
		c, err := h.at(off, 8)
		if err != nil {
			return nil, err
		}
		kind, length := string(c[:4]), int64(binary.LittleEndian.Uint32(c[4:]))
		switch kind {
		case "ICCP":
			return h.at(off+8, int(min(length, maxProfileBytes+1)))
		case "VP8 ", "VP8L", "ANMF":
			return nil, ErrNoProfile
		}
		off += 8 + length + length&1
	}
}

// tiffProfile is a TIFF's first IFD's InterColorProfile (tag 34675).
func tiffProfile(h *headReader, bo binary.ByteOrder) ([]byte, error) {
	if len(h.head) < 8 {
		return nil, ErrNoProfile
	}
	ifd := int64(bo.Uint32(h.head[4:]))
	c, err := h.at(ifd, 2)
	if err != nil {
		return nil, err
	}
	entries, err := h.at(ifd+2, 12*int(bo.Uint16(c)))
	if err != nil {
		return nil, err
	}
	for i := 0; i < len(entries); i += 12 {
		e := entries[i : i+12]
		if bo.Uint16(e) == 34675 {
			return h.at(int64(bo.Uint32(e[8:])), int(min(bo.Uint32(e[4:]), maxProfileBytes+1)))
		}
	}
	return nil, ErrNoProfile
}

// ConvertsConfined reports whether the picture r holds embeds a colour
// profile package icc does not convert by in process (one of tables,
// CMYK, Lab, or damaged): the picture is decoded in lys-docthumb, which
// converts by it.
func ConvertsConfined(r io.ReaderAt) bool {
	data, err := EmbeddedProfile(r)
	if err != nil {
		return false
	}
	_, err = icc.Parse(data)
	return err != nil
}

// ConvertsConfinedFile is ConvertsConfined of the file at path; false
// for one it cannot open, whose decode then tells why.
func ConvertsConfinedFile(path string) bool {
	f, err := os.Open(path) //nolint:gosec // the caller's image path
	if err != nil {
		return false
	}
	defer f.Close()
	return ConvertsConfined(f)
}

// profileOf is the converter of the profile the picture r holds embeds;
// nil for none, an sRGB one, or one package icc does not convert by.
func profileOf(r io.ReaderAt) *icc.Converter {
	data, err := EmbeddedProfile(r)
	if err != nil {
		return nil
	}
	p, err := icc.Parse(data)
	if err != nil || p.Identity() {
		return nil
	}
	return p.Converter()
}

// withProfile is d with its colours converted to sRGB by the profile the
// picture r holds embeds, where package icc converts by it: an eight-bit
// RGBA, NRGBA, grey or paletted picture in place, another (YCbCr,
// sixteen-bit) into an RGBA raster, in mem when it is not nil, d freed.
// A grey picture with an RGB profile, or the other way round, keeps its
// colours.
func withProfile(mem *memory.Shared, d Decoded, r io.ReaderAt) (Decoded, error) {
	c := profileOf(r)
	if c == nil {
		return d, nil
	}
	grey := c.Channels() == 1
	switch m := d.Image.(type) {
	case *image.RGBA:
		if !grey {
			convertPremultiplied(m.Pix, c)
		}
		return d, nil
	case *image.NRGBA:
		if !grey {
			for i := 0; i < len(m.Pix); i += 4 {
				m.Pix[i], m.Pix[i+1], m.Pix[i+2] = c.RGB(m.Pix[i], m.Pix[i+1], m.Pix[i+2])
			}
		}
		return d, nil
	case *image.Gray:
		if grey {
			for i, v := range m.Pix {
				m.Pix[i], _, _ = c.RGB(v, v, v)
			}
		}
		return d, nil
	case *image.Paletted:
		for i, col := range m.Palette {
			n, _ := color.NRGBAModel.Convert(col).(color.NRGBA)
			if grey {
				n.G, n.B = n.R, n.R
			}
			n.R, n.G, n.B = c.RGB(n.R, n.G, n.B)
			m.Palette[i] = n
		}
		return d, nil
	}
	_, isGrey := d.Image.(*image.Gray16)
	if grey != isGrey {
		return d, nil
	}
	b := d.Image.Bounds()
	out := Decoded{Image: image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))}
	if mem != nil {
		var err error
		if out, _, err = OffHeapRGBA(mem, b.Dx(), b.Dy()); err != nil {
			return Decoded{}, errors.Join(err, d.Free())
		}
	}
	dst, _ := out.Image.(*image.RGBA)
	draw.Draw(dst, dst.Rect, d.Image, b.Min, draw.Src)
	if err := d.Free(); err != nil {
		return Decoded{}, errors.Join(fmt.Errorf("freeing the pixels converted from: %w", err), out.Free())
	}
	convertPremultiplied(dst.Pix, c)
	return out, nil
}

// convertPremultiplied converts premultiplied RGBA pixels by c, each
// unpremultiplied first and premultiplied again.
func convertPremultiplied(pix []byte, c *icc.Converter) {
	for i := 0; i < len(pix); i += 4 {
		a := int(pix[i+3])
		if a == 0 {
			continue
		}
		px := pix[i : i+3 : i+3]
		if a == 255 {
			px[0], px[1], px[2] = c.RGB(px[0], px[1], px[2])
			continue
		}
		var n [3]uint8
		for k, v := range px {
			n[k] = uint8(min(255, (int(v)*255+a/2)/a)) //nolint:gosec // at most 255
		}
		n[0], n[1], n[2] = c.RGB(n[0], n[1], n[2])
		for k, v := range n {
			px[k] = uint8((int(v)*a + 127) / 255) //nolint:gosec // at most a
		}
	}
}
