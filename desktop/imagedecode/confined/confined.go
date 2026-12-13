// Package confined decodes the picture formats lys decodes only in
// lys-docthumb, the helper that reads untrusted files in a process of
// its own, capped in memory and time (imagedecode.ConfinedTypes): never
// link it into a long-running process. Each decoder is pure Go, reads
// only within the bytes it is given, and allocates no more pixels than
// it is allowed.
package confined

import (
	"bytes"
	"errors"
	"fmt"
	"image"
)

// ErrUnknown is bytes of no format the package decodes, ErrUnsupported
// a picture of a form of its format the package does not decode,
// ErrTooLarge a picture of more pixels than allowed, and ErrDamaged one
// whose bytes do not hold what they say.
var (
	ErrUnknown     = errors.New("confined: no picture format it decodes")
	ErrUnsupported = errors.New("confined: a form of the picture format it does not decode")
	ErrTooLarge    = errors.New("confined: the picture has more pixels than allowed")
	ErrDamaged     = errors.New("confined: the picture is damaged")
)

// decoder is a format: whether a file's head is one, how it decodes one
// of at most maxPixels, and (a format that carries pictures of itself
// at other sizes, as camera raw files do) how it decodes one to fit a
// square of a side.
type decoder struct {
	name   string
	is     func(head []byte) bool
	decode func(data []byte, maxPixels int) (image.Image, error)
	fitted func(data []byte, maxPixels, side int) (image.Image, error)
}

// prefix is a test for heads beginning with magic.
func prefix(magic string) func([]byte) bool {
	return func(head []byte) bool { return bytes.HasPrefix(head, []byte(magic)) }
}

// decoders are the formats the package decodes.
var decoders = []decoder{
	{name: "profiled", is: isProfiled, decode: decodeProfiled},
	{name: "psd", is: prefix("8BPS"), decode: decodePSD},
	{name: "raw", is: isRawTIFF, decode: func(data []byte, maxPixels int) (image.Image, error) { return decodeTIFFRaw(data, maxPixels, 0) }, fitted: decodeTIFFRaw},
	{name: "raf", is: prefix("FUJIFILMCCD-RAW"), decode: decodeRAF, fitted: decodeRAFFitted},
	{name: "x3f", is: prefix("FOVb"), decode: decodeX3F},
	{name: "cr3", is: func(head []byte) bool { return len(head) >= 12 && string(head[4:12]) == "ftypcrx " }, decode: decodeCR3},
	{name: "exr", is: prefix("\x76\x2f\x31\x01"), decode: decodeEXR},
	{name: "radiance", is: isRadiance, decode: decodeRadiance},
	{name: "jp2", is: isJP2, decode: decodeJP2},
	{name: "dds", is: isDDS, decode: decodeDDS},
	{name: "ktx", is: isKTX, decode: decodeKTX},
	{name: "pvr", is: isPVR, decode: decodePVR},
	{name: "astc", is: isASTC, decode: decodeASTCFile},
	{name: "qoi", is: isQOI, decode: decodeQOI},
	{name: "sgi", is: isSGI, decode: decodeSGI},
	{name: "pcx", is: isPCX, decode: decodePCX},
	{name: "xpm", is: isXPM, decode: decodeXPM},
	{name: "xbm", is: isXBM, decode: decodeXBM},
	{name: "icns", is: isICNS, decode: decodeICNS},
	{name: "ico", is: isICO, decode: decodeICO},
}

// Is reports whether head begins a picture of a format the package
// decodes.
func Is(head []byte) bool {
	_, ok := decoderOf(head)
	return ok
}

// Decode decodes the picture data holds, at its full size, of at most
// maxPixels pixels.
func Decode(data []byte, maxPixels int) (image.Image, error) {
	return DecodeToFit(data, maxPixels, 0)
}

// DecodeToFit decodes the picture data holds, of at most maxPixels
// pixels, to fit a square of side (0 its full size): a format carrying
// pictures of itself at several sizes gives the cheapest one at least
// that large.
func DecodeToFit(data []byte, maxPixels, side int) (image.Image, error) {
	d, ok := decoderOf(data)
	if !ok {
		return nil, ErrUnknown
	}
	decode := d.decode
	if d.fitted != nil {
		decode = func(data []byte, maxPixels int) (image.Image, error) { return d.fitted(data, maxPixels, side) }
	}
	img, err := decode(data, maxPixels)
	if err != nil {
		return nil, fmt.Errorf("confined: decoding a %s picture: %w", d.name, err)
	}
	return img, nil
}

// decoderOf is the format head begins.
func decoderOf(head []byte) (decoder, bool) {
	for _, d := range decoders {
		if d.is(head) {
			return d, true
		}
	}
	return decoder{}, false
}

// checkSize refuses a picture of no area, or of more than maxPixels.
func checkSize(w, h, maxPixels int) error {
	if w <= 0 || h <= 0 {
		return fmt.Errorf("%w: a picture of %dx%d", ErrDamaged, w, h)
	}
	if w > maxPixels/h {
		return fmt.Errorf("%w: %dx%d, past %d pixels", ErrTooLarge, w, h, maxPixels)
	}
	return nil
}
