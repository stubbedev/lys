package render

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/draw"
	"io"
	"math"
	"strings"
	"time"

	"github.com/kettek/apng"

	"github.com/stubbedev/lys/lib/filemagic"
	"github.com/stubbedev/lys/lib/intconv"
)

// apngFile is an APNG's structure: where in the file each frame's chunks
// are, and what a file of one frame alone starts with. Its chunks are
// checked as they decode.
type apngFile struct {
	animationLayout
	frames []apngFrame
	// header and tables are the file's IHDR body, and where its palette
	// and transparency chunks are.
	header [13]byte
	tables [][2]int
	// still is the chunks of a default image that is no frame.
	still [2]int
}

// apngFrame is a frame's chunks, from its control to before the next
// frame's, and how it draws.
type apngFrame struct {
	chunks [2]int
	at     image.Point
	op     draw.Op
}

// scanAPNG reads a PNG's chunks to its end. Before the image data are
// the first frame's control, or none when the default image is no
// frame; after it every control starts a frame.
func scanAPNG(s *fileScanner) (*apngFile, error) {
	if err := s.skip(len(filemagic.PNG)); err != nil {
		return nil, err
	}
	f := &apngFile{}
	animated, imageData, frameData := false, false, false
	var step animationStep
	frame := apngFrame{}
	controlled := false
	add := func(end int) {
		frame.chunks[1] = end
		if !controlled {
			f.still = frame.chunks
			return
		}
		f.frames, f.steps = append(f.frames, frame), append(f.steps, step)
	}
	for {
		start := s.at
		head, err := s.next(8)
		if err != nil {
			return nil, err
		}
		size, kind := int(binary.BigEndian.Uint32(head)), string(head[4:])
		if size > math.MaxInt32 {
			return nil, fmt.Errorf("%w: apng: a chunk %q of %d bytes", ErrNotAnimation, kind, size)
		}
		var body []byte
		if want, read := apngBody(kind); read {
			if size != want {
				return nil, fmt.Errorf("%w: apng: a chunk %q of %d bytes", ErrNotAnimation, kind, size)
			}
			if body, err = s.next(size); err != nil {
				return nil, err
			}
			size = 0
		}
		if (kind == "IHDR") != (start == len(filemagic.PNG)) {
			return nil, fmt.Errorf("%w: apng: a chunk %q at %d", ErrNotAnimation, kind, start)
		}
		switch kind {
		case "IHDR":
			f.header = [13]byte(body)
			f.canvas = apngPoint(body)
			px := uint64(4)
			if f.header[8] == 16 {
				px = 8
			}
			if f.canvas.X <= 0 || f.canvas.Y <= 0 {
				return nil, fmt.Errorf("%w: apng: a canvas of %v", ErrNotAnimation, f.canvas)
			}
			f.decodeBytes = intconv.MulSat(px, intconv.MulSat(intconv.Must[uint64](f.canvas.X), intconv.Must[uint64](f.canvas.Y)))
		case "PLTE", "tRNS":
			f.tables = append(f.tables, [2]int{start, start + 12 + size})
		case "acTL":
			animated = true
			f.loops = int(binary.BigEndian.Uint32(body[4:]))
		case "IDAT":
			if frameData {
				return nil, fmt.Errorf("%w: apng: image data after a frame's", ErrNotAnimation)
			}
			imageData = true
		case "fdAT":
			frameData = true
		case "fcTL":
			if imageData {
				add(start)
				frame = apngFrame{chunks: [2]int{start}}
			}
			controlled = true
			if err := frame.control(body, &step); err != nil {
				return nil, err
			}
			if !imageData {
				f.canvas = step.rect.Size()
			}
		case "IEND":
			if err := s.skip(4); err != nil {
				return nil, err
			}
			if !animated {
				return nil, ErrNotAnimation
			}
			add(s.at)
			return f, nil
		}
		if err := s.skip(size + 4); err != nil {
			return nil, err
		}
	}
}

// apngBody is the size of the chunks the scan reads, false for any
// other.
func apngBody(kind string) (int, bool) {
	switch kind {
	case "IHDR":
		return 13, true
	case "acTL":
		return 8, true
	case "fcTL":
		return 26, true
	case "IEND":
		return 0, true
	}
	return 0, false
}

func apngPoint(b []byte) image.Point {
	return image.Pt(int(intconv.Int32Bits(binary.BigEndian.Uint32(b))), int(intconv.Int32Bits(binary.BigEndian.Uint32(b[4:]))))
}

// control reads a frame control chunk's body.
func (f *apngFrame) control(b []byte, step *animationStep) error {
	size := apngPoint(b[4:])
	if size.X < 0 || size.Y < 0 {
		return fmt.Errorf("%w: apng: a frame of %v", ErrNotAnimation, size)
	}
	f.at = image.Pt(int(binary.BigEndian.Uint32(b[12:])), int(binary.BigEndian.Uint32(b[16:])))
	delay := (&apng.Frame{DelayNumerator: binary.BigEndian.Uint16(b[20:]), DelayDenominator: binary.BigEndian.Uint16(b[22:])}).GetDelay()
	*step = animationStep{rect: image.Rectangle{Min: f.at, Max: f.at.Add(size)}, delay: max(time.Duration(delay*float64(time.Second)), apngMinDelay)}
	switch b[24] {
	case apng.DISPOSE_OP_BACKGROUND:
		step.dispose = disposeBackground
	case apng.DISPOSE_OP_PREVIOUS:
		step.dispose = disposePrevious
	}
	f.op = draw.Over
	if b[25] == apng.BLEND_OP_SOURCE {
		f.op, step.covers = draw.Src, true
	}
	return nil
}

// openAPNG is an APNG's frames; a default image that is no frame decodes
// here once, and shows nowhere.
func openAPNG(data []byte) (*encodedFrames, error) {
	f, err := scanAPNG(&fileScanner{r: bufio.NewReader(bytes.NewReader(data))})
	if err != nil {
		return nil, err
	}
	p := &apngPainter{data: data, file: f}
	if p.lead, err = f.lead(data); err != nil {
		return nil, err
	}
	if f.still[1] > 0 {
		if _, err := p.decode(f.still); err != nil {
			return nil, err
		}
	}
	return &encodedFrames{animationLayout: f.animationLayout, fileBytes: len(data), painter: func() framePainter { return p }}, nil
}

// apngPainter decodes an APNG's frames, each from a file of its chunks
// alone: the decoder reads whole files only. The chunks of the default
// image make one as they are; any other frame's follow lead.
type apngPainter struct {
	data []byte
	file *apngFile
	lead []byte
}

var errAPNGEmpty = errors.New("a frame without image data")

func (p *apngPainter) paintFrame(dst *image.RGBA, i int) error {
	f := p.file.frames[i]
	img, err := p.decode(f.chunks)
	if err != nil {
		return err
	}
	b := img.Bounds()
	draw.Draw(dst, b.Sub(b.Min).Add(f.at), img, b.Min, f.op)
	return nil
}

func (p *apngPainter) decode(chunks [2]int) (image.Image, error) {
	parts, index := make([]io.Reader, 0, 3), 0
	if chunks[0] > 0 {
		parts, index = append(parts, bytes.NewReader(p.lead)), 1
	}
	parts = append(parts, bytes.NewReader(p.data[chunks[0]:chunks[1]]), strings.NewReader(apngEnd))
	a, err := apng.DecodeAll(io.MultiReader(parts...))
	if err != nil {
		return nil, err
	}
	if index >= len(a.Frames) || a.Frames[index].Image == nil {
		return nil, errAPNGEmpty
	}
	return a.Frames[index].Image, nil
}

const apngEnd = "\x00\x00\x00\x00IEND\xae\x42\x60\x82"

// lead is the start of a file whose next chunks are a frame's: the
// file's header and tables, and a default image of one pixel.
func (f *apngFile) lead(data []byte) ([]byte, error) {
	header := f.header
	binary.BigEndian.PutUint32(header[:], 1)
	binary.BigEndian.PutUint32(header[4:], 1)
	b := appendChunk([]byte(filemagic.PNG), "IHDR", header[:])
	for _, t := range f.tables {
		b = append(b, data[t[0]:t[1]]...)
	}
	samples := 1
	switch header[9] {
	case 2:
		samples = 3
	case 4:
		samples = 2
	case 6:
		samples = 4
	}
	var pixel bytes.Buffer
	w := zlib.NewWriter(&pixel)
	if _, err := w.Write(make([]byte, 1+(int(header[8])*samples+7)/8)); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return appendChunk(b, "IDAT", pixel.Bytes()), nil
}

func appendChunk(b []byte, kind string, body []byte) []byte {
	b = binary.BigEndian.AppendUint32(b, intconv.Must[uint32](len(body)))
	start := len(b)
	b = append(append(b, kind...), body...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[start:]))
}
