// Package imagedecode opens raster images in the formats wallpapers can
// use: PNG, JPEG, GIF, BMP, TIFF, WebP (stdlib and golang.org/x/image),
// HEIF (github.com/gen2brain/h265, pure Go), JPEG XL
// (lib/third_party/jxl, pure Go), AVIF (lib/avif, on lys's pure-Go port
// of dav1d), plus farbfeld, PNM (P1-P6), and TGA, which Go has no
// decoder for and this package registers itself. SVG is listed as a
// wallpaper extension but is not decoded.
package imagedecode

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // GIF decoder
	_ "image/jpeg" // JPEG decoder
	_ "image/png"  // PNG decoder
	"io"
	"os"
	"slices"

	"github.com/gen2brain/h265/heic"
	_ "golang.org/x/image/bmp"  // BMP decoder
	_ "golang.org/x/image/tiff" // TIFF decoder
	_ "golang.org/x/image/webp" // WebP decoder

	"github.com/stubbedev/lys/lib/avif"
	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/parallel"
	"github.com/stubbedev/lys/lib/third_party/jxl"
)

func init() {
	jxl.Register()
	image.RegisterFormat("farbfeld", "farbfeld", decodeFarbfeld, decodeFarbfeldConfig)
	for _, magic := range []string{"P1", "P2", "P3", "P4", "P5", "P6"} {
		image.RegisterFormat("pnm", magic, decodePNM, decodePNMConfig)
	}
	for _, brand := range []string{"avif", "avis"} {
		image.RegisterFormat(formatAVIF, "????ftyp"+brand, decodeAVIF, decodeAVIFConfig)
	}
}

// formatAVIF is the format name AVIF registers under.
const formatAVIF = "avif"

// isAVIF reports whether br starts with an AVIF file's ftyp box. It
// finds one whose major brand is generic (mif1, msf1) and whose
// compatible brands name avif or avis, which the HEIF decoder's magic
// claims before AVIF's, so AVIF is checked for before the formats
// image.DecodeConfig sniffs.
func isAVIF(br *bufio.Reader) bool {
	head, _ := br.Peek(avifSniffBytes)
	return avif.Is(head)
}

// avifSniffBytes is how much of a file isAVIF reads for its ftyp box,
// whose brands lie in its first few dozen bytes.
const avifSniffBytes = 64

func decodeAVIF(r io.Reader) (image.Image, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return avif.Decode(data)
}

func decodeAVIFConfig(r io.Reader) (image.Config, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return image.Config{}, err
	}
	return avif.DecodeConfig(data)
}

// The MIME types of the formats measure knows without a format name.
const (
	typeTGA = "image/x-tga"
)

// What decoding a HEIF or JPEG XL picture holds besides its pixels: a
// HEIF decoder's own heicFixedBytes, and jxlThreadBytes for each
// goroutine a JPEG XL picture decodes on.
const (
	heicFixedBytes = 4 << 20
	jxlThreadBytes = 2 << 20
)

// format is a format Open decodes: the names image.DecodeConfig gives
// it, its MIME type and file extensions, the decoder lys reads it
// through where its package's image.Decode registration does not show
// it as lys does, and what decoding it allocates besides the raster: an
// amount a pixel, a fixed one and one for each goroutine it decodes on.
type format struct {
	names       []string
	mimeType    string
	exts        []string
	decode      func(io.Reader) (image.Image, []byte, error)
	workBytes   int64
	fixedBytes  int64
	threadBytes int64
}

func (f format) overheadBytes() int64 {
	return f.fixedBytes + f.threadBytes*int64(parallel.Background())
}

// formats are the formats Open decodes (a PNG is "apng" where
// github.com/kettek/apng is linked, as lib/render links it; TGA, which
// has no magic, has no name). A HEIF picture decodes turned as its
// container says, which its registration leaves as stored; a JPEG XL
// one decodes at any level, where its registration refuses level 10,
// which libjxl writes for a lossless picture with more than 8 bits or
// alpha.
var formats = []format{
	{names: []string{"png", "apng"}, mimeType: mediatype.PNG, exts: []string{"png"}},
	{names: []string{"jpeg"}, mimeType: mediatype.JPEG, exts: []string{"jpg", "jpeg"}},
	{names: []string{"gif"}, mimeType: mediatype.GIF, exts: []string{"gif"}},
	{names: []string{"webp"}, mimeType: mediatype.WebP, exts: []string{"webp"}},
	{names: []string{"bmp"}, mimeType: mediatype.BMP, exts: []string{"bmp"}},
	{names: []string{"tiff"}, mimeType: mediatype.TIFF, exts: []string{"tiff", "tif"}},
	{mimeType: typeTGA, exts: []string{"tga"}},
	{names: []string{"pnm"}, mimeType: mediatype.PNM, exts: []string{"pnm", "pbm", "pgm", "ppm"}},
	{names: []string{"farbfeld"}, mimeType: "image/x-farbfeld", exts: []string{"ff", "farbfeld"}},
	{
		names: []string{"heic"}, mimeType: "image/heif", exts: []string{"heic", "heif", "hif"}, workBytes: 10, fixedBytes: heicFixedBytes,
		decode: func(r io.Reader) (image.Image, []byte, error) {
			img, err := heic.Decode(r, heic.Options{AutoRotate: true, Threads: parallel.Background()})
			return img, nil, err
		},
	},
	{
		names: []string{"jxl"}, mimeType: mediatype.JXL, exts: []string{"jxl"}, workBytes: 38, threadBytes: jxlThreadBytes,
		decode: func(r io.Reader) (image.Image, []byte, error) {
			img, colour, err := jxl.DecodeColor(r, jxl.Options{Level: 10, Threads: parallel.Background()})
			return img, colour.ICCP, err
		},
	},
	{names: []string{formatAVIF}, mimeType: mediatype.AVIF, exts: []string{"avif"}},
}

// Types are the MIME types of the formats Open decodes.
func Types() []string {
	out := make([]string, len(formats))
	for i, f := range formats {
		out[i] = f.mimeType
	}
	return out
}

// Extensions are the file extensions of the formats Open decodes,
// lower case and without their dot.
func Extensions() []string {
	var out []string
	for _, f := range formats {
		out = append(out, f.exts...)
	}
	return out
}

// formatNamed is the format image.DecodeConfig names name.
func formatNamed(name string) (format, error) {
	for _, f := range formats {
		if slices.Contains(f.names, name) {
			return f, nil
		}
	}
	return format{}, fmt.Errorf("imagedecode: the format %q is not one lys decodes", name)
}

// decodeStored decodes the image rs holds from its start, through its
// format's own decoder where it has one, its colours as stored, and the
// profile its codestream carries: a JPEG XL picture's, nil for others,
// whose containers name theirs (EmbeddedProfile).
func decodeStored(rs io.ReadSeeker) (image.Image, []byte, error) {
	br := bufio.NewReader(rs)
	if isAVIF(br) {
		img, err := decodeAVIF(br)
		return img, nil, err
	}
	_, name, err := image.DecodeConfig(br)
	if err != nil {
		return nil, nil, err
	}
	f, err := formatNamed(name)
	if err != nil {
		return nil, nil, err
	}
	if _, err := rs.Seek(0, io.SeekStart); err != nil {
		return nil, nil, err
	}
	if f.decode != nil {
		return f.decode(bufio.NewReader(rs))
	}
	img, _, err := image.Decode(bufio.NewReader(rs))
	return img, nil, err
}

// decodeImage decodes the image rs holds from its start, ra reading
// the same bytes, converted to sRGB by its colour profile (convert):
// ErrNeedsHelper for one only lys-docthumb converts by, known before
// its pixels decode but for a JPEG XL picture's. name names the picture
// where a damaged profile is logged.
func decodeImage(rs io.ReadSeeker, ra io.ReaderAt, name string) (image.Image, error) {
	conv, err := converterBefore(ra, name)
	if err != nil {
		return nil, err
	}
	img, profile, err := decodeStored(rs)
	if err != nil {
		return nil, err
	}
	if profile != nil {
		if conv, err = converterFor(profile, name); err != nil {
			return nil, err
		}
	}
	d, err := convert(nil, Decoded{Image: img}, conv)
	return d.Image, err
}

// DecodeStored decodes image bytes, sniffed as Decode sniffs them, its
// colours as stored, and the colour profile it embeds (nil for none),
// for lys-docthumb to convert by what Decode leaves to it
// (ErrNeedsHelper).
func DecodeStored(data []byte) (image.Image, []byte, error) {
	profile, err := EmbeddedProfile(bytes.NewReader(data))
	if err != nil && !errors.Is(err, ErrNoProfile) {
		return nil, nil, err
	}
	img, inCodestream, err := decodeStored(bytes.NewReader(data))
	if err != nil {
		return nil, nil, err
	}
	if inCodestream != nil {
		profile = inCodestream
	}
	return img, profile, nil
}

// Decode decodes image bytes, sniffed as Open sniffs a file, converted
// to sRGB by the colour profile it embeds: ErrNeedsHelper for one only
// lys-docthumb converts by.
func Decode(data []byte) (image.Image, error) {
	r := bytes.NewReader(data)
	img, err := decodeImage(r, r, fmt.Sprintf("a picture of %d bytes", len(data)))
	if err == nil || errors.Is(err, ErrNeedsHelper) {
		return img, err
	}
	if tga, tgaErr := decodeTGA(bytes.NewReader(data)); tgaErr == nil {
		return tga, nil
	}
	return nil, err
}

// Open decodes the image file at path. The format is sniffed from the
// content, except TGA, which has no magic and is tried last. It is
// converted to sRGB by the colour profile it embeds: ErrNeedsHelper for
// one only lys-docthumb converts by.
func Open(path string) (image.Image, error) {
	return OpenContext(context.Background(), path)
}

// OpenContext decodes the image file at path as Open does, and gives
// up with ctx's error at the decoder's next read once ctx is done. The
// file is opened once and read once (newStream), so a pipe decodes.
func OpenContext(ctx context.Context, path string) (image.Image, error) {
	f, err := os.Open(path) //nolint:gosec // the caller's image path
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return decodeFile(ctx, newStream(ctxReader{ctx, f}, f), f, path)
}

// OpenWithOrientation decodes the image file at path as Open does, and
// is the orientation its EXIF block records (as Orientation reads it),
// read from the same bytes, the file opened and read once: with
// ErrNeedsHelper too, for the helper's decode to be turned by.
func OpenWithOrientation(path string) (image.Image, exif.Orientation, error) {
	f, err := os.Open(path) //nolint:gosec // the caller's image path
	if err != nil {
		return nil, exif.TopLeft, err
	}
	defer f.Close()
	ctx := context.Background()
	s := newStream(ctxReader{ctx, f}, f)
	o := readOrientation(s, path)
	img, err := decodeFile(ctx, s, f, path)
	return img, o, err
}

// decodeFile decodes the picture s reads of the file f, opened from
// path, from its start, as OpenContext does: TGA, which has no magic,
// tried last, from s's start where s kept what was read, else from f's.
func decodeFile(ctx context.Context, s *stream, f *os.File, path string) (image.Image, error) {
	img, err := decodeImage(s, s, path)
	switch {
	case err == nil:
		return img, nil
	case errors.Is(err, ErrNeedsHelper):
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, fmt.Errorf("decoding %s: %w", path, ctxErr)
	}
	var again io.Reader = s
	if s.rewind() {
		s.stopRecording()
	} else {
		if _, seekErr := f.Seek(0, io.SeekStart); seekErr != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		again = ctxReader{ctx, f}
	}
	if tga, tgaErr := decodeTGA(bufio.NewReader(again)); tgaErr == nil {
		return tga, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, fmt.Errorf("decoding %s: %w", path, ctxErr)
	}
	return nil, fmt.Errorf("%s: %w", path, err)
}

// ctxReader reads r until ctx is done, then fails with ctx's error.
type ctxReader struct {
	ctx context.Context
	r   io.ReadSeeker
}

func (c ctxReader) Seek(offset int64, whence int) (int64, error) { return c.r.Seek(offset, whence) }

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
