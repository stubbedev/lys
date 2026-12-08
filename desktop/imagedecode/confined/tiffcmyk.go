package confined

import (
	"bytes"
	"fmt"
	"image"
	"io"

	"golang.org/x/image/tiff/lzw"
)

// The TIFF tags and values a CMYK picture is read by.
const (
	tagInkSet            = 0x014C
	tagExtraSamples      = 0x0152
	photometricSeparated = 5
	inkSetCMYK           = 1
	compressionLZW       = 5
	compressionDeflate   = 8
	compressionZip       = 32946
	compressionPackBits  = 32773
	predictorHorizontal  = 2
)

// tiffOf is data read as a TIFF (II*\0 or MM\0*), false for none.
func tiffOf(data []byte) (rawTIFF, bool) {
	if len(data) < 8 {
		return rawTIFF{}, false
	}
	for _, m := range tiffMagics[:2] {
		if bytes.HasPrefix(data, []byte(m.magic)) {
			return rawTIFF{b: data, bo: m.bo}, true
		}
	}
	return rawTIFF{}, false
}

// isSeparatedTIFF reports a TIFF whose first IFD is a separated (CMYK)
// picture.
func isSeparatedTIFF(data []byte) bool {
	t, ok := tiffOf(data)
	if !ok {
		return false
	}
	ifd, _, err := t.ifd(t.bo.Uint32(data[4:]))
	if err != nil {
		return false
	}
	p, ok := t.first(ifd, tagPhotometric)
	return ok && p == photometricSeparated
}

// decodeCMYKTIFF decodes a TIFF's first picture, CMYK (separated, ink
// set CMYK) of 8 or 16 bits a sample, chunky, in strips or tiles,
// uncompressed, LZW, Deflate or PackBits, with or without horizontal
// differencing; samples past the fourth (an alpha's) are dropped.
func decodeCMYKTIFF(data []byte, maxPixels int) (*image.CMYK, error) {
	t, ok := tiffOf(data)
	if !ok {
		return nil, fmt.Errorf("%w: no TIFF", ErrDamaged)
	}
	ifd, _, err := t.ifd(t.bo.Uint32(data[4:]))
	if err != nil {
		return nil, err
	}
	value := func(tag uint16, def uint32) uint32 {
		if v, ok := t.first(ifd, tag); ok {
			return v
		}
		return def
	}
	w, h := int(value(tagImageWidth, 0)), int(value(tagImageLength, 0))
	if err := checkSize(w, h, maxPixels); err != nil {
		return nil, err
	}
	spp, bits := int(value(tagSamplesPerPixel, 1)), int(value(tagBitsPerSample, 1))
	compression, predictor := value(tagCompression, compressionNone), value(tagPredictor, 1)
	switch {
	case value(tagPhotometric, 0) != photometricSeparated || value(tagInkSet, inkSetCMYK) != inkSetCMYK:
		return nil, fmt.Errorf("%w: a TIFF of photometric %d, ink set %d", ErrUnsupported, value(tagPhotometric, 0), value(tagInkSet, inkSetCMYK))
	case spp < 4 || spp > 8 || bits != 8 && bits != 16:
		return nil, fmt.Errorf("%w: a CMYK TIFF of %d samples of %d bits", ErrUnsupported, spp, bits)
	case value(tagPlanarConfiguration, 1) != 1:
		return nil, fmt.Errorf("%w: a planar CMYK TIFF", ErrUnsupported)
	case predictor != 1 && predictor != predictorHorizontal:
		return nil, fmt.Errorf("%w: predictor %d", ErrUnsupported, predictor)
	}
	segs, segW, segH, err := t.segments(ifd, w, h)
	if err != nil {
		return nil, err
	}
	img := image.NewCMYK(image.Rect(0, 0, w, h))
	bytesPer := bits / 8
	rowBytes := segW * spp * bytesPer
	for i, seg := range segs {
		rows := segH
		if _, tiled := ifd[tagTileWidth]; !tiled {
			rows = min(segH, h-seg.y0)
		}
		raw, err := uncompress(seg.data, compression, rowBytes*rows)
		if err != nil {
			return nil, fmt.Errorf("segment %d: %w", i, err)
		}
		for y := range rows {
			row := raw[y*rowBytes : (y+1)*rowBytes]
			if predictor == predictorHorizontal {
				undoDifferencing(row, spp, bytesPer, t)
			}
			if seg.y0+y >= h {
				break
			}
			for x := range min(segW, w-seg.x0) {
				px := img.Pix[img.PixOffset(seg.x0+x, seg.y0+y):]
				for c := range 4 {
					o := (x*spp + c) * bytesPer
					px[c] = row[o]
					if bytesPer == 2 {
						px[c] = byte(t.bo.Uint16(row[o:]) >> 8)
					}
				}
			}
		}
	}
	return img, nil
}

// uncompress is the n bytes a segment holds, by its compression.
func uncompress(data []byte, compression uint32, n int) ([]byte, error) {
	switch compression {
	case compressionNone:
		if len(data) < n {
			return nil, fmt.Errorf("%w: %d bytes for %d", ErrDamaged, len(data), n)
		}
		return data[:n], nil
	case compressionLZW:
		r := lzw.NewReader(bytes.NewReader(data), lzw.MSB, 8)
		defer r.Close()
		out := make([]byte, n)
		if _, err := io.ReadFull(r, out); err != nil {
			return nil, fmt.Errorf("%w: its LZW data: %w", ErrDamaged, err)
		}
		return out, nil
	case compressionDeflate, compressionZip:
		return inflate(data, n)
	case compressionPackBits:
		out := make([]byte, n)
		if err := unpackBits(out, data); err != nil {
			return nil, err
		}
		return out, nil
	}
	return nil, fmt.Errorf("%w: compression %d", ErrUnsupported, compression)
}

// undoDifferencing adds each sample of row to the one a pixel before
// it, as horizontal differencing (predictor 2) subtracted it.
func undoDifferencing(row []byte, spp, bytesPer int, t rawTIFF) {
	if bytesPer == 1 {
		for i := spp; i < len(row); i++ {
			row[i] += row[i-spp]
		}
		return
	}
	stride := 2 * spp
	for i := stride; i+1 < len(row); i += 2 {
		t.bo.PutUint16(row[i:], t.bo.Uint16(row[i:])+t.bo.Uint16(row[i-stride:]))
	}
}
