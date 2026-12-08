package doc

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"strconv"
	"strings"

	_ "golang.org/x/image/tiff" // the previews DOS EPS files carry

	"github.com/stubbedev/lys/lib/metafile"
)

// epsDOS starts an EPS file with a DOS binary header (C5D0D3C6).
const epsDOS = "\xc5\xd0\xd3\xc6"

// epsMaxPreview bounds an EPS preview's pixels.
const epsMaxPreview = 1 << 24

// isPostScript reports the head of a PostScript file, or an EPS file of
// a DOS binary header.
func isPostScript(b []byte) bool {
	return bytes.HasPrefix(b, []byte(epsDOS)) || bytes.HasPrefix(b, []byte("%!PS")) || bytes.HasPrefix(b, []byte("\x04%!PS"))
}

// openPostScript opens a PostScript or EPS file as the preview it
// carries, PostScript itself not being drawn: a DOS EPS file's TIFF or
// Windows Metafile, or an EPSI file's bitmap; a file of none is
// unsupported.
func openPostScript(r io.ReaderAt, size int64) (Document, error) {
	var head [30]byte
	if n, _ := r.ReadAt(head[:], 0); n == len(head) && string(head[:4]) == epsDOS {
		le := binary.LittleEndian
		read := func(at, n uint32) ([]byte, error) {
			if n == 0 || int64(at)+int64(n) > size || n > maxMetafile {
				return nil, fmt.Errorf("%w: an EPS preview of %d bytes at %d outside the file", ErrUnsupported, n, at)
			}
			b := make([]byte, n)
			if _, err := r.ReadAt(b, int64(at)); err != nil && err != io.EOF {
				return nil, fmt.Errorf("reading the EPS preview: %w", err)
			}
			return b, nil
		}
		if at, n := le.Uint32(head[20:]), le.Uint32(head[24:]); n > 0 {
			b, err := read(at, n)
			if err != nil {
				return nil, err
			}
			return pictureDoc(b, "the EPS file's TIFF preview")
		}
		if at, n := le.Uint32(head[12:]), le.Uint32(head[16:]); n > 0 {
			b, err := read(at, n)
			if err != nil {
				return nil, err
			}
			if metafile.Detect(b) == metafile.Unknown {
				return nil, fmt.Errorf("%w: an EPS file's metafile preview that is no metafile", ErrUnsupported)
			}
			return openMetafile(bytes.NewReader(b), int64(len(b)), nil)
		}
		return nil, fmt.Errorf("%w: a DOS EPS file carrying no preview; PostScript is not drawn", ErrUnsupported)
	}
	img, err := epsiPreview(io.NewSectionReader(r, 0, size))
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return nil, fmt.Errorf("encoding the EPSI preview: %w", err)
	}
	return pictureDoc(b.Bytes(), "the EPSI preview")
}

// epsiPreview reads the bitmap the %%BeginPreview comment among an EPSI
// file's opening comments carries: its width, height, depth (1, 2, 4 or 8 bits, 0 white) and
// rows as comment lines of hexadecimal, each row padded to a byte.
func epsiPreview(r io.Reader) (image.Image, error) {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 0, 1<<16), 1<<20)
	for s.Scan() {
		line := s.Text()
		args, ok := strings.CutPrefix(line, "%%BeginPreview:")
		if !ok {
			if !strings.HasPrefix(line, "%") {
				break
			}
			continue
		}
		f := strings.Fields(args)
		if len(f) < 3 {
			return nil, fmt.Errorf("%w: an EPSI preview of no size", ErrUnsupported)
		}
		w, werr := strconv.Atoi(f[0])
		h, herr := strconv.Atoi(f[1])
		depth, derr := strconv.Atoi(f[2])
		if werr != nil || herr != nil || derr != nil || w <= 0 || h <= 0 || w*h > epsMaxPreview || (depth != 1 && depth != 2 && depth != 4 && depth != 8) {
			return nil, fmt.Errorf("%w: an EPSI preview of %q", ErrUnsupported, args)
		}
		rowBytes := (w*depth + 7) / 8
		var data []byte
		for len(data) < rowBytes*h && s.Scan() {
			l := s.Text()
			if strings.HasPrefix(l, "%%EndPreview") {
				break
			}
			b, err := hex.DecodeString(strings.TrimSpace(strings.TrimPrefix(l, "%")))
			if err != nil {
				return nil, fmt.Errorf("%w: an EPSI preview line that is no hexadecimal", ErrUnsupported)
			}
			data = append(data, b...)
		}
		if len(data) < rowBytes*h {
			return nil, fmt.Errorf("%w: an EPSI preview of %d bytes, want %d", ErrUnsupported, len(data), rowBytes*h)
		}
		img := image.NewGray(image.Rect(0, 0, w, h))
		levels := 1<<depth - 1
		for y := range h {
			row := data[y*rowBytes:]
			for x := range w {
				bit := x * depth
				v := int(row[bit/8]>>(8-depth-bit%8)) & levels
				img.SetGray(x, y, color.Gray{Y: uint8(255 - v*255/levels)})
			}
		}
		return img, nil
	}
	return nil, fmt.Errorf("%w: a PostScript file carrying no preview; PostScript is not drawn", ErrUnsupported)
}
