package imagedecode

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
)

// ErrNoProfile is a picture that embeds no colour profile.
var ErrNoProfile = errors.New("imagedecode: no embedded colour profile")

// The bounds an embedded profile is read within: its bytes, and how much
// of a file's head is read at once to find it.
const (
	maxProfileBytes = 4 << 20
	profileHead     = 8 << 10
)

// EmbeddedProfile is the ICC profile the picture r holds embeds, where
// its container says so before its pixels: a JPEG's APP2 ICC_PROFILE
// chunks in order, a PNG's iCCP chunk, a WebP's ICCP chunk, a TIFF's
// first IFD's InterColorProfile, a GIF's ICCRGBG1 application
// extension, an AVIF or HEIF picture's primary item's colr box;
// ErrNoProfile for none. A JPEG XL codestream's profile is known only
// once it decodes (decodeImage).
func EmbeddedProfile(r io.ReaderAt) ([]byte, error) {
	h := &headReader{r: r}
	if err := h.fill(); err != nil {
		return nil, err
	}
	return embedded(h)
}

// embedded is EmbeddedProfile of the picture h reads.
func embedded(h *headReader) ([]byte, error) {
	head := h.head
	switch {
	case bytes.HasPrefix(head, []byte{0xff, 0xd8}):
		return jpegProfile(h)
	case bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")):
		return pngProfile(h)
	case len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP":
		return webpProfile(h)
	case bytes.HasPrefix(head, []byte("GIF8")):
		return gifProfile(h)
	case isHEIF(head):
		return heifProfile(h)
	}
	if bo, ok := tiffOrder(head); ok {
		return tiffProfile(h, bo)
	}
	return nil, ErrNoProfile
}

// ProfiledFormat reports the head of a picture of a format decoded in
// process that can embed a colour profile: JPEG, PNG, WebP, GIF, AVIF,
// HEIF and JPEG XL. A TIFF is not told by its head, which camera raw
// files share.
func ProfiledFormat(head []byte) bool {
	switch {
	case bytes.HasPrefix(head, []byte{0xff, 0xd8, 0xff}),
		bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")),
		len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP",
		bytes.HasPrefix(head, []byte("GIF8")),
		bytes.HasPrefix(head, []byte{0xff, 0x0a}),
		bytes.HasPrefix(head, []byte("\x00\x00\x00\x0cJXL \r\n\x87\n")):
		return true
	}
	return isHEIF(head)
}

// tiffOrder is the byte order of a TIFF's head, false for no TIFF.
func tiffOrder(head []byte) (binary.ByteOrder, bool) {
	switch {
	case bytes.HasPrefix(head, []byte("II*\x00")):
		return binary.LittleEndian, true
	case bytes.HasPrefix(head, []byte("MM\x00*")):
		return binary.BigEndian, true
	}
	return nil, false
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
	e, err := tiffEntry(h, bo, 34675)
	if err != nil {
		return nil, err
	}
	return h.at(int64(bo.Uint32(e[8:])), int(min(bo.Uint32(e[4:]), maxProfileBytes+1)))
}

// tiffEntry is the 12-byte entry of tag in a TIFF's first IFD;
// ErrNoProfile for none.
func tiffEntry(h *headReader, bo binary.ByteOrder, tag uint16) ([]byte, error) {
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
		if e := entries[i : i+12]; bo.Uint16(e) == tag {
			return e, nil
		}
	}
	return nil, ErrNoProfile
}

// isSeparatedTIFF reports a TIFF whose first IFD's photometric
// interpretation is separated (5), CMYK, which only lys-docthumb
// decodes.
func isSeparatedTIFF(h *headReader) bool {
	bo, ok := tiffOrder(h.head)
	if !ok {
		return false
	}
	e, err := tiffEntry(h, bo, 262)
	return err == nil && bo.Uint16(e[8:]) == 5
}

// gifApplication is the identifier and authentication code of the GIF
// application extension an ICC profile rides in.
const gifApplication = "ICCRGBG1012"

// gifProfile is a GIF's ICCRGBG1 application extension's sub-blocks
// joined, from its blocks before its first picture.
func gifProfile(h *headReader) ([]byte, error) {
	lsd, err := h.at(10, 1)
	if err != nil {
		return nil, err
	}
	off := int64(13)
	if lsd[0]&0x80 != 0 {
		off += 3 << (lsd[0]&7 + 1)
	}
	for {
		b, err := h.at(off, 2)
		if err != nil {
			return nil, err
		}
		if b[0] != 0x21 {
			return nil, ErrNoProfile
		}
		off += 2
		if b[1] == 0xff {
			id, err := h.at(off, 12)
			if err != nil {
				return nil, err
			}
			if id[0] == 11 && string(id[1:]) == gifApplication {
				profile, _, err := gifSubBlocks(h, off+12)
				return profile, err
			}
		}
		_, next, err := gifSubBlocks(h, off)
		if err != nil {
			return nil, err
		}
		off = next
	}
}

// gifSubBlocks joins the sub-blocks at off, to their terminator, and is
// where they end.
func gifSubBlocks(h *headReader, off int64) ([]byte, int64, error) {
	var out []byte
	for {
		n, err := h.at(off, 1)
		if err != nil {
			return nil, 0, err
		}
		off++
		if n[0] == 0 {
			return out, off, nil
		}
		b, err := h.at(off, int(n[0]))
		if err != nil {
			return nil, 0, err
		}
		if len(out)+len(b) > maxProfileBytes {
			return nil, 0, fmt.Errorf("%w: GIF sub-blocks past %d bytes", ErrNoProfile, maxProfileBytes)
		}
		out = append(out, b...)
		off += int64(n[0])
	}
}

// heifBrands are the ftyp brands of the AVIF and HEIF pictures decoded
// in process.
var heifBrands = []string{"avif", "avis", "heic", "heix", "heim", "heis", "hevc", "hevx", "mif1", "msf1"}

// isHEIF reports an ISO base media file whose ftyp box names an AVIF or
// HEIF brand.
func isHEIF(head []byte) bool {
	if len(head) < 16 || string(head[4:8]) != "ftyp" {
		return false
	}
	size := min(int(binary.BigEndian.Uint32(head)), len(head))
	for o := 8; o+4 <= size; o += 4 {
		if o != 12 && slices.Contains(heifBrands, string(head[o:o+4])) {
			return true
		}
	}
	return false
}

// box is an ISO base media box: its type and its body.
type box struct {
	typ  string
	body []byte
}

// boxes are the boxes b holds one after another.
func boxes(b []byte) ([]box, error) {
	var out []box
	for len(b) >= 8 {
		size, typ := uint64(binary.BigEndian.Uint32(b)), string(b[4:8])
		head := uint64(8)
		switch size {
		case 0:
			size = uint64(len(b))
		case 1:
			if len(b) < 16 {
				return nil, fmt.Errorf("%w: a %q box cut short", ErrNoProfile, typ)
			}
			size, head = binary.BigEndian.Uint64(b[8:]), 16
		}
		if size < head || size > uint64(len(b)) {
			return nil, fmt.Errorf("%w: a %q box of %d bytes in %d", ErrNoProfile, typ, size, len(b))
		}
		out = append(out, box{typ, b[head:size]})
		b = b[size:]
	}
	return out, nil
}

// child is the first box of typ among bs.
func child(bs []box, typ string) (box, bool) {
	for _, b := range bs {
		if b.typ == typ {
			return b, true
		}
	}
	return box{}, false
}

// heifProfile is the ICC profile (colr of type prof or rICC) of an AVIF
// or HEIF file's primary item: its meta box's pitm names the item, its
// ipma the properties of ipco the item has.
func heifProfile(h *headReader) ([]byte, error) {
	var meta []byte
	for off := int64(0); meta == nil; {
		b, err := h.at(off, 16)
		if err != nil {
			return nil, err
		}
		size, head := int64(binary.BigEndian.Uint32(b)), int64(8)
		if size == 1 {
			size, head = int64(binary.BigEndian.Uint64(b[8:])), 16 //nolint:gosec // bounded below
		}
		if size < head {
			return nil, fmt.Errorf("%w: a top-level box of %d bytes", ErrNoProfile, size)
		}
		if string(b[4:8]) == "meta" {
			if meta, err = h.at(off+head, int(min(size-head, maxProfileBytes+1))); err != nil {
				return nil, err
			}
		}
		off += size
	}
	if len(meta) < 4 {
		return nil, ErrNoProfile
	}
	items, err := boxes(meta[4:])
	if err != nil {
		return nil, err
	}
	pitm, ok := child(items, "pitm")
	if !ok || len(pitm.body) < 6 {
		return nil, fmt.Errorf("%w: no primary item", ErrNoProfile)
	}
	primary := uint32(binary.BigEndian.Uint16(pitm.body[4:]))
	if pitm.body[0] != 0 {
		if len(pitm.body) < 8 {
			return nil, fmt.Errorf("%w: a pitm cut short", ErrNoProfile)
		}
		primary = binary.BigEndian.Uint32(pitm.body[4:])
	}
	iprp, ok := child(items, "iprp")
	if !ok {
		return nil, ErrNoProfile
	}
	props, err := boxes(iprp.body)
	if err != nil {
		return nil, err
	}
	ipco, ok := child(props, "ipco")
	if !ok {
		return nil, ErrNoProfile
	}
	properties, err := boxes(ipco.body)
	if err != nil {
		return nil, err
	}
	for _, ipma := range props {
		if ipma.typ != "ipma" {
			continue
		}
		indices, err := itemProperties(ipma.body, primary)
		if err != nil {
			return nil, err
		}
		for _, i := range indices {
			if i == 0 || i > len(properties) {
				continue
			}
			p := properties[i-1]
			if p.typ == "colr" && len(p.body) > 4 && (string(p.body[:4]) == "prof" || string(p.body[:4]) == "rICC") {
				return p.body[4:], nil
			}
		}
	}
	return nil, ErrNoProfile
}

// itemProperties are the 1-based ipco indices an ipma box associates
// with item.
func itemProperties(b []byte, item uint32) ([]int, error) {
	damaged := fmt.Errorf("%w: an ipma cut short", ErrNoProfile)
	if len(b) < 8 {
		return nil, damaged
	}
	version, flags := b[0], b[3]
	count := binary.BigEndian.Uint32(b[4:])
	b = b[8:]
	for range count {
		var id uint32
		if version < 1 {
			if len(b) < 3 {
				return nil, damaged
			}
			id, b = uint32(binary.BigEndian.Uint16(b)), b[2:]
		} else {
			if len(b) < 5 {
				return nil, damaged
			}
			id, b = binary.BigEndian.Uint32(b), b[4:]
		}
		n := int(b[0])
		b = b[1:]
		width := 1
		if flags&1 != 0 {
			width = 2
		}
		if len(b) < n*width {
			return nil, damaged
		}
		var indices []int
		for k := range n {
			if width == 2 {
				indices = append(indices, int(binary.BigEndian.Uint16(b[2*k:])&0x7fff))
			} else {
				indices = append(indices, int(b[k]&0x7f))
			}
		}
		b = b[n*width:]
		if id == item {
			return indices, nil
		}
	}
	return nil, nil
}
