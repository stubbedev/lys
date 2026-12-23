package render

import (
	"bufio"
	"bytes"
	"compress/lzw"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"io"
	"iter"
	"time"
)

const (
	gifTrailer    = 0x3b
	gifExtension  = 0x21
	gifDescriptor = 0x2c

	gifTextExtension        = 0x01
	gifControlExtension     = 0xf9
	gifCommentExtension     = 0xfe
	gifApplicationExtension = 0xff

	gifHasColorTable  = 0x80
	gifIsInterlaced   = 0x40
	gifHasTransparent = 0x01
)

// gifFile is an animated GIF's structure, read as image/gif reads it:
// what that refuses, this does.
type gifFile struct {
	animationLayout
	frames []gifFrame
}

// gifFrame is where a frame's pixels are in the file and how they
// decode: data, the sub-blocks with their terminator, of litWidth bit
// literals, each a color of the table at palette.
type gifFrame struct {
	palette     gifTable
	transparent int
	litWidth    int
	interlaced  bool
	data        [2]int
}

// gifTable is a color table: where it starts in the file, and its
// colors.
type gifTable struct{ at, colors int }

func gifError(format string, args ...any) error {
	return fmt.Errorf("%w: gif: %w", ErrNotAnimation, fmt.Errorf(format, args...))
}

func gifColorTable(s *fileScanner, packed byte) (gifTable, error) {
	if packed&gifHasColorTable == 0 {
		return gifTable{}, nil
	}
	t := gifTable{at: s.at, colors: 1 << (1 + packed&7)}
	return t, s.skip(3 * t.colors)
}

// scanGIF reads a GIF's blocks to its trailer.
func scanGIF(s *fileScanner) (*gifFile, error) {
	head, err := s.next(13)
	if err != nil {
		return nil, err
	}
	if v := string(head[:6]); v != "GIF87a" && v != "GIF89a" {
		return nil, gifError("version %q", v)
	}
	f := &gifFile{canvas: image.Pt(gifUint16(head[6:]), gifUint16(head[8:])), loops: gifLoops(-1)}
	global, err := gifColorTable(s, head[10])
	if err != nil {
		return nil, err
	}
	control := gifControl{transparent: -1}
	for {
		block, err := s.next(1)
		if err != nil {
			return nil, err
		}
		switch block[0] {
		case gifTrailer:
			return f, nil
		case gifExtension:
			err = f.scanExtension(s, &control)
		case gifDescriptor:
			err = f.scanFrame(s, global, control)
			control = gifControl{transparent: -1, disposal: control.disposal}
		default:
			err = gifError("a block starts %#x", block[0])
		}
		if err != nil {
			return nil, err
		}
	}
}

func gifUint16(b []byte) int { return int(b[0]) | int(b[1])<<8 }

// gifControl is what graphic control extensions say of the next frame.
type gifControl struct {
	transparent int
	delay       int
	disposal    byte
}

func (f *gifFile) scanExtension(s *fileScanner, control *gifControl) error {
	kind, err := s.next(1)
	if err != nil {
		return err
	}
	application := false
	switch kind[0] {
	case gifControlExtension:
		b, err := s.next(6)
		if err != nil {
			return err
		}
		if b[0] != 4 || b[5] != 0 {
			return gifError("a graphic control extension of %d bytes ending %d", b[0], b[5])
		}
		control.disposal, control.delay = b[1]>>2&7, gifUint16(b[2:])
		if b[1]&gifHasTransparent != 0 {
			control.transparent = int(b[4])
		}
		return nil
	case gifTextExtension:
		if err := s.skip(13); err != nil {
			return err
		}
	case gifCommentExtension:
	case gifApplicationExtension:
		size, err := s.next(1)
		if err != nil {
			return err
		}
		name, err := s.next(int(size[0]))
		if err != nil {
			return err
		}
		application = string(name) == "NETSCAPE2.0"
	default:
		return gifError("extension %#x", kind[0])
	}
	for first := true; ; first = false {
		size, err := s.next(1)
		if err != nil {
			return err
		}
		if size[0] == 0 {
			return nil
		}
		b, err := s.next(int(size[0]))
		if err != nil {
			return err
		}
		if application && first && len(b) == 3 && b[0] == 1 {
			f.loops = gifLoops(gifUint16(b[1:]))
		}
	}
}

func (f *gifFile) scanFrame(s *fileScanner, global gifTable, control gifControl) error {
	d, err := s.next(9)
	if err != nil {
		return err
	}
	at, size, packed := image.Pt(gifUint16(d), gifUint16(d[2:])), image.Pt(gifUint16(d[4:]), gifUint16(d[6:])), d[8]
	end := at.Add(size)
	if end.X > f.canvas.X || end.Y > f.canvas.Y {
		return gifError("a frame to %v on a canvas of %v", end, f.canvas)
	}
	palette, err := gifColorTable(s, packed)
	if err != nil {
		return err
	}
	if palette.colors == 0 {
		palette = global
	}
	if palette.colors == 0 {
		return gifError("no color table")
	}
	lit, err := s.next(1)
	if err != nil {
		return err
	}
	frame := gifFrame{palette: palette, transparent: control.transparent, litWidth: int(lit[0]), interlaced: packed&gifIsInterlaced != 0}
	if frame.litWidth < 2 || frame.litWidth > 8 {
		return gifError("literals of %d bits", frame.litWidth)
	}
	frame.data[0] = s.at
	for {
		n, err := s.next(1)
		if err != nil {
			return err
		}
		if n[0] == 0 {
			break
		}
		if err := s.skip(int(n[0])); err != nil {
			return err
		}
	}
	frame.data[1] = s.at
	step := animationStep{rect: image.Rectangle{Min: at, Max: end}, delay: gifZeroDelay, covers: frame.transparent < 0}
	if control.delay > 0 {
		step.delay = max(time.Duration(control.delay)*10*time.Millisecond, gifMinDelay)
	}
	switch control.disposal {
	case gif.DisposalBackground:
		step.dispose = disposeBackground
	case gif.DisposalPrevious:
		step.dispose = disposePrevious
	}
	f.frames, f.steps = append(f.frames, frame), append(f.steps, step)
	return nil
}

// gifLoops maps the GIF loop count (0 forever, -1 once, n: n more
// times) onto Animation.Loops (0 forever, else total plays).
func gifLoops(n int) int {
	switch {
	case n == 0:
		return 0
	case n < 0:
		return 1
	}
	return n + 1
}

func openGIF(data []byte) (*encodedFrames, error) {
	f, err := scanGIF(&fileScanner{r: bufio.NewReader(bytes.NewReader(data))})
	if err != nil {
		return nil, err
	}
	return &encodedFrames{animationLayout: f.animationLayout, fileBytes: len(data), painter: func() framePainter { return &gifPainter{data: data, file: f} }}, nil
}

// gifPainter decodes a GIF's frames, a row at a time, allocating nothing
// after its first.
type gifPainter struct {
	data   []byte
	file   *gifFile
	blocks gifBlocks
	lzw    lzw.Reader
	row    []byte
	colors [256][4]byte
}

var (
	errGIFPixels = errors.New("too much image data")
	errGIFColor  = errors.New("a pixel past the color table")
)

func (p *gifPainter) paintFrame(dst *image.RGBA, i int) error {
	f, r := &p.file.frames[i], p.file.steps[i].rect
	known := p.loadColors(f)
	p.blocks = gifBlocks{data: p.data[f.data[0]:f.data[1]]}
	p.lzw.Reset(&p.blocks, lzw.LSB, f.litWidth)
	if cap(p.row) < max(r.Dx(), 1) {
		p.row = make([]byte, max(p.file.canvas.X, 1))
	}
	row := p.row[:r.Dx()]
	for y := range gifRows(r.Dy(), f.interlaced) {
		if _, err := io.ReadFull(&p.lzw, row); err != nil {
			return err
		}
		at := dst.PixOffset(r.Min.X, r.Min.Y+y)
		out := dst.Pix[at : at+4*len(row)]
		for x, c := range row {
			if int(c) >= known {
				return errGIFColor
			}
			if int(c) == f.transparent || int(c) >= f.palette.colors {
				continue
			}
			*(*[4]byte)(out[4*x:]) = p.colors[c]
		}
	}
	if n, err := p.lzw.Read(p.row[:1]); n != 0 || !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return errors.Join(errGIFPixels, err)
	}
	if !p.blocks.finished() {
		return errGIFPixels
	}
	return nil
}

// loadColors reads f's colors, and is how many a pixel may name: those
// of its table, and up to its transparent one when that is past them.
func (p *gifPainter) loadColors(f *gifFrame) int {
	table := p.data[f.palette.at:]
	for c := range f.palette.colors {
		p.colors[c] = [4]byte{table[3*c], table[3*c+1], table[3*c+2], 0xff}
	}
	return max(f.palette.colors, f.transparent+1)
}

// gifRows are the rows a frame of h stores its pixels in, in turn.
func gifRows(h int, interlaced bool) iter.Seq[int] {
	return func(yield func(int) bool) {
		passes := [...]struct{ from, step int }{{0, 8}, {4, 8}, {2, 4}, {1, 2}}
		if !interlaced {
			passes = [...]struct{ from, step int }{{0, 1}, {h, 1}, {h, 1}, {h, 1}}
		}
		for _, pass := range passes {
			for y := pass.from; y < h; y += pass.step {
				if !yield(y) {
					return
				}
			}
		}
	}
}

// gifBlocks are a frame's data sub-blocks, terminator included, read as
// one stream.
type gifBlocks struct {
	data  []byte
	left  int
	ended bool
}

// fill goes on to the next sub-block, false at the terminator.
func (b *gifBlocks) fill() bool {
	b.left, b.data = int(b.data[0]), b.data[1:]
	b.ended = b.left == 0
	return !b.ended
}

func (b *gifBlocks) ReadByte() (byte, error) {
	if b.left == 0 && (b.ended || !b.fill()) {
		return 0, io.EOF
	}
	c := b.data[0]
	b.data, b.left = b.data[1:], b.left-1
	return c, nil
}

func (b *gifBlocks) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	c, err := b.ReadByte()
	if err != nil {
		return 0, err
	}
	p[0] = c
	return 1, nil
}

// finished reports whether no more than the stray bytes image/gif
// allows are left: the rest of the sub-block being read, or one more of
// a single byte.
func (b *gifBlocks) finished() bool {
	if b.ended {
		return true
	}
	if b.left == 0 {
		if !b.fill() {
			return true
		}
		if b.left > 1 {
			return false
		}
	}
	b.data = b.data[b.left:]
	return !b.fill()
}
