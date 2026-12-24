package imagedecode

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"os"

	"github.com/stubbedev/lys/lib/avif"
	"github.com/stubbedev/lys/lib/mediatype"
)

// DecodeBytes is how many bytes decoding the image file at path
// allocates for its pixels, read from its header before any pixel is:
// the decoded raster in its own color model, for a JPEG the coefficient
// blocks a progressive scan keeps besides, and for a HEIF or JPEG XL
// picture the planes its decoder works in.
func DecodeBytes(path string) (int64, error) {
	f, err := os.Open(path) //nolint:gosec // the caller's image path
	if err != nil {
		return 0, err
	}
	defer f.Close()
	m, err := measure(f)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", path, err)
	}
	return m.bytes, nil
}

// MeasureData is the MIME type of the encoded image data's format and
// how many bytes decoding it allocates for its pixels, as DecodeBytes
// counts a file's.
func MeasureData(data []byte) (string, int64, error) {
	m, err := measure(bytes.NewReader(data))
	return m.mimeType, m.bytes, err
}

// measured is what a picture's header says of it: the MIME type of its
// format, its size as stored, and the bytes decoding it allocates.
type measured struct {
	mimeType string
	size     image.Point
	bytes    int64
}

// measure reads the header of the image r holds from its start.
func measure(r io.ReadSeeker) (measured, error) {
	br := bufio.NewReader(r)
	if isJPEG(br) {
		size, n, err := jpegDecodeBytes(br)
		return measured{mediatype.JPEG, size, n}, err
	}
	if isAVIF(br) {
		size, n, err := avifDecodeBytes(br)
		return measured{mediatype.AVIF, size, n}, err
	}
	cfg, name, err := image.DecodeConfig(br)
	if err == nil {
		f, err := formatNamed(name)
		n := int64(cfg.Width)*int64(cfg.Height)*(bytesPerPixel(cfg.ColorModel)+f.workBytes) + f.overheadBytes()
		return measured{f.mimeType, image.Pt(cfg.Width, cfg.Height), n}, err
	}
	if _, seekErr := r.Seek(0, io.SeekStart); seekErr != nil {
		return measured{}, errors.Join(err, seekErr)
	}
	t, tgaErr := readTGAHeader(bufio.NewReader(r))
	if tgaErr != nil {
		return measured{}, err
	}
	return measured{typeTGA, image.Pt(t.w, t.h), int64(t.w) * int64(t.h) * int64(t.px+4)}, nil
}

// What decoding an AVIF picture holds besides its raster: avifWorkBytes
// a pixel (dav1d's 16-bit planes, a grid's assembled ones, and the
// raster its clean aperture or rotation copies into), and avifStreamBytes
// for each AV1 stream dav1d decodes, the decoder's own state.
const (
	avifWorkBytes   = 16
	avifStreamBytes = 512 << 10
)

// avifDecodeBytes sizes the decode of the AVIF picture br reads from
// its container: the raster of its depth and alpha, its work and its
// streams'.
func avifDecodeBytes(br *bufio.Reader) (image.Point, int64, error) {
	data, err := io.ReadAll(br)
	if err != nil {
		return image.Point{}, 0, err
	}
	cfg, err := avif.DecodeConfig(data)
	if err != nil {
		return image.Point{}, 0, err
	}
	info, err := avif.Probe(data)
	if err != nil {
		return image.Point{}, 0, err
	}
	return image.Pt(cfg.Width, cfg.Height), int64(cfg.Width)*int64(cfg.Height)*(bytesPerPixel(cfg.ColorModel)+avifWorkBytes) + int64(info.Streams)*avifStreamBytes, nil
}

// bytesPerPixel is what a decoded pixel of model m takes: YCbCr at its
// unsubsampled worst.
func bytesPerPixel(m color.Model) int64 {
	switch m {
	case color.GrayModel, color.AlphaModel:
		return 1
	case color.Gray16Model, color.Alpha16Model:
		return 2
	case color.YCbCrModel:
		return 3
	case color.RGBA64Model, color.NRGBA64Model:
		return 8
	}
	if _, ok := m.(color.Palette); ok {
		return 1
	}
	return 4
}

// jpegDecodeBytes reads a JPEG's frame header and sizes what Go's
// decoder allocates for it: each component's plane, padded to whole
// MCUs; an int32 per sample for a progressive scan's coefficients; and
// the RGBA or CMYK raster a 3-component non-YCbCr or 4-component image
// is converted into.
func jpegDecodeBytes(r *bufio.Reader) (image.Point, int64, error) {
	if _, err := r.Discard(2); err != nil {
		return image.Point{}, 0, err
	}
	adobeRGB := false
	for {
		var m [4]byte
		if _, err := io.ReadFull(r, m[:2]); err != nil {
			return image.Point{}, 0, fmt.Errorf("imagedecode: JPEG before its frame header: %w", err)
		}
		for m[1] == 0xff {
			b, err := r.ReadByte()
			if err != nil {
				return image.Point{}, 0, fmt.Errorf("imagedecode: JPEG before its frame header: %w", err)
			}
			m[1] = b
		}
		if m[0] != 0xff {
			return image.Point{}, 0, fmt.Errorf("imagedecode: JPEG marker expected, found %#x", m[0])
		}
		if m[1] >= 0xd0 && m[1] <= 0xd7 || m[1] == 0x01 {
			continue
		}
		if _, err := io.ReadFull(r, m[2:]); err != nil {
			return image.Point{}, 0, fmt.Errorf("imagedecode: JPEG segment length: %w", err)
		}
		n := int(binary.BigEndian.Uint16(m[2:])) - 2
		if n < 0 {
			return image.Point{}, 0, fmt.Errorf("imagedecode: JPEG segment %#x of length %d", m[1], n+2)
		}
		switch m[1] {
		case 0xc0, 0xc1, 0xc2:
			seg := make([]byte, n)
			if _, err := io.ReadFull(r, seg); err != nil {
				return image.Point{}, 0, fmt.Errorf("imagedecode: JPEG frame header: %w", err)
			}
			return jpegFrameBytes(seg, m[1] == 0xc2, adobeRGB)
		case 0xee:
			seg := make([]byte, n)
			if _, err := io.ReadFull(r, seg); err != nil {
				return image.Point{}, 0, fmt.Errorf("imagedecode: JPEG Adobe segment: %w", err)
			}
			adobeRGB = len(seg) >= 12 && string(seg[:5]) == "Adobe" && seg[11] == 0
			continue
		case 0xd9, 0xda:
			return image.Point{}, 0, errors.New("imagedecode: JPEG without a frame header")
		}
		if _, err := r.Discard(n); err != nil {
			return image.Point{}, 0, fmt.Errorf("imagedecode: JPEG segment %#x: %w", m[1], err)
		}
	}
}

// jpegFrameBytes sizes a decode from a frame header's segment; adobeRGB
// is an Adobe segment marking the components untransformed RGB.
func jpegFrameBytes(seg []byte, progressive, adobeRGB bool) (image.Point, int64, error) {
	if len(seg) < 6 {
		return image.Point{}, 0, errors.New("imagedecode: short JPEG frame header")
	}
	h, w, nc := int64(binary.BigEndian.Uint16(seg[1:3])), int64(binary.BigEndian.Uint16(seg[3:5])), int(seg[5])
	if w == 0 || h == 0 || nc == 0 || len(seg) < 6+3*nc {
		return image.Point{}, 0, fmt.Errorf("imagedecode: JPEG frame %dx%d of %d components", w, h, nc)
	}
	var hmax, vmax int64 = 1, 1
	for i := range nc {
		hv := seg[6+3*i+1]
		hmax, vmax = max(hmax, int64(hv>>4)), max(vmax, int64(hv&0xf))
	}
	mcusX, mcusY := (w+8*hmax-1)/(8*hmax), (h+8*vmax-1)/(8*vmax)
	var samples int64
	for i := range nc {
		hv := seg[6+3*i+1]
		samples += mcusX * 8 * int64(hv>>4) * mcusY * 8 * int64(hv&0xf)
	}
	total := samples
	if progressive {
		total += 4 * samples
	}
	rgb := nc == 3 && (adobeRGB || seg[6] == 'R' && seg[9] == 'G' && seg[12] == 'B')
	if rgb || nc == 4 {
		total += 4 * w * h
	}
	return image.Pt(int(w), int(h)), total, nil
}
