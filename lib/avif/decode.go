package avif

import (
	"fmt"
	"image"
	"image/color"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/third_party/dav1d"
)

// Decode decodes the picture an AVIF file shows: its primary item, or
// the first frame of its image sequence, as Probe says which, turned
// upright as its transformative properties say. An 8-bit picture
// decodes to an *image.RGBA, or an *image.NRGBA with straight alpha;
// a 10- or 12-bit one to an *image.RGBA64 or *image.NRGBA64.
func Decode(data []byte) (image.Image, error) {
	f, err := parseFile(data)
	if err != nil {
		return nil, err
	}
	if f.fromTracks() {
		s, err := f.sequence()
		if err != nil {
			return nil, fmt.Errorf("avif: %w", err)
		}
		var first image.Image
		err = s.decode(func(_ int, img image.Image) bool {
			first = img
			return false
		})
		return first, err
	}
	p, err := f.primaryPicture()
	if err != nil {
		return nil, fmt.Errorf("avif: %w", err)
	}
	return p.decode()
}

// DecodeConfig is the size and colour model Decode decodes data to,
// read from its container.
func DecodeConfig(data []byte) (image.Config, error) {
	f, err := parseFile(data)
	if err != nil {
		return image.Config{}, err
	}
	var w, h, depth int
	var alpha, premultiplied bool
	if f.fromTracks() {
		s, err := f.sequence()
		if err != nil {
			return image.Config{}, fmt.Errorf("avif: %w", err)
		}
		w, h = s.show.size(s.width, s.height)
		depth, alpha, premultiplied = s.cfg.depth(), s.alpha != nil, s.premultiplied
	} else {
		p, err := f.primaryPicture()
		if err != nil {
			return image.Config{}, fmt.Errorf("avif: %w", err)
		}
		w, h = p.show.size(p.color.width, p.color.height)
		depth, alpha, premultiplied = p.color.cfg.depth(), p.alpha != nil, p.premultiplied
	}
	return image.Config{ColorModel: colorModel(depth, alpha && !premultiplied), Width: w, Height: h}, nil
}

func colorModel(depth int, straight bool) color.Model {
	switch {
	case depth > 8 && straight:
		return color.NRGBA64Model
	case depth > 8:
		return color.RGBA64Model
	case straight:
		return color.NRGBAModel
	}
	return color.RGBAModel
}

// DecodeThumbnail decodes the smallest thumbnail (thmb) of the primary
// item, as Decode decodes the item; false when it has none.
func DecodeThumbnail(data []byte) (image.Image, bool, error) {
	f, err := parseFile(data)
	if err != nil {
		return nil, false, err
	}
	p, ok, err := f.thumbnailPicture()
	if err != nil || !ok {
		return nil, false, err
	}
	img, err := p.decode()
	return img, err == nil, err
}

// Frame is one picture of an animation and how long it shows.
type Frame struct {
	Image    image.Image
	Duration time.Duration
}

// Animation is an image sequence decoded: every frame, in order, and
// how many times it plays, 0 for ever.
type Animation struct {
	Frames []Frame
	Loops  int
}

// DecodeAnimation decodes every frame of an AVIF file's image sequence;
// a file that shows a still picture is an animation of that one frame.
func DecodeAnimation(data []byte) (*Animation, error) {
	f, err := parseFile(data)
	if err != nil {
		return nil, err
	}
	if !f.fromTracks() {
		img, err := Decode(data)
		if err != nil {
			return nil, err
		}
		return &Animation{Frames: []Frame{{Image: img}}, Loops: 1}, nil
	}
	s, err := f.sequence()
	if err != nil {
		return nil, fmt.Errorf("avif: %w", err)
	}
	a := &Animation{Frames: make([]Frame, 0, len(s.color)), Loops: s.loops()}
	err = s.decode(func(i int, img image.Image) bool {
		a.Frames = append(a.Frames, Frame{Image: img, Duration: s.durationOf(i)})
		return true
	})
	if err != nil {
		return nil, err
	}
	return a, nil
}

// decode decodes the picture's colour and alpha and shows them.
func (p picture) decode() (image.Image, error) {
	color, sig, release, err := p.color.decode("colour")
	if err != nil {
		return nil, err
	}
	defer release()
	var alpha *plane
	if p.alpha != nil {
		a, aSig, releaseAlpha, err := p.alpha.decode("alpha")
		if err != nil {
			return nil, err
		}
		defer releaseAlpha()
		if alpha, err = alphaOf(a, aSig, &color); err != nil {
			return nil, fmt.Errorf("avif: item %d: %w", p.alpha.id, err)
		}
	}
	img, err := toImage(&color, alpha, p.premultiplied, p.colour.signal(sig))
	if err != nil {
		return nil, fmt.Errorf("avif: item %d: %w", p.color.id, err)
	}
	return p.show.apply(img), nil
}

// signal is the colour coding samples are in: the nclx's when the
// container has one, else the stream's.
func (c colour) signal(stream signal) signal {
	if c.nclx == nil {
		return stream
	}
	return signal{primaries: c.nclx.primaries, matrix: c.nclx.matrix, fullRange: c.nclx.fullRange}
}

// streamPlanes is a dav1d picture's planes and the colour coding its
// sequence header signals.
func streamPlanes(pic *dav1d.Picture) (planes, signal) {
	p := planes{width: pic.Width, height: pic.Height, depth: pic.BitDepth, pix: pic.Planes, stride: pic.Stride}
	switch pic.Layout {
	case dav1d.I400:
		p.layout = layout400
	case dav1d.I420:
		p.layout = layout420
	case dav1d.I422:
		p.layout = layout422
	default:
		p.layout = layout444
	}
	return p, signal{primaries: uint16(pic.ColorPrimaries), matrix: uint16(pic.MatrixCoefficients), fullRange: pic.FullRange}
}

// alphaOf is the luma of a decoded alpha picture as an alpha plane of
// the colour picture c: of its size and depth, widened to full range
// when coded in limited range.
func alphaOf(a planes, aSig signal, c *planes) (*plane, error) {
	if a.width != c.width || a.height != c.height || a.depth != c.depth {
		return nil, malformed("alpha of %dx%d at %d bits for colour of %dx%d at %d bits", a.width, a.height, a.depth, c.width, c.height, c.depth)
	}
	out := &plane{pix: a.pix[0], stride: a.stride[0]}
	if aSig.fullRange {
		return out, nil
	}
	pix := make([]uint16, a.width*a.height)
	for y := range a.height {
		for x := range a.width {
			pix[y*a.width+x] = limitedToFull(a.pix[0][y*a.stride[0]+x], a.depth)
		}
	}
	return &plane{pix: pix, stride: a.width}, nil
}

// limitedToFull is a limited-range sample of depth bits as full range,
// as libavif's avifLimitedToFullY turns an alpha plane coded in
// limited range.
func limitedToFull(v uint16, depth int) uint16 {
	lo, hi := 16<<(depth-8), 235<<(depth-8)
	full := 1<<depth - 1
	n := ((int(v)-lo)*full + (hi-lo)/2) / (hi - lo)
	return intconv.Clamp[uint16](min(max(n, 0), full))
}

// decode decodes a source: its one item, or each tile of its grid
// copied into planes of the grid's size. release returns the decoder's
// planes once the caller is done with them.
func (s source) decode(what string) (planes, signal, func(), error) {
	if s.rows == 0 {
		pic, err := s.tiles[0].decode(s, 0)
		if err != nil {
			return planes{}, signal{}, nil, fmt.Errorf("avif: %s item %d: %w", what, s.id, err)
		}
		p, sig := streamPlanes(pic)
		if err := s.check(p, s.tiles[0]); err != nil {
			pic.Release()
			return planes{}, signal{}, nil, fmt.Errorf("avif: %s item %d: %w", what, s.id, err)
		}
		return p, sig, pic.Release, nil
	}
	out := newPlanes(s.width, s.height, s.cfg.depth(), s.cfg.layout())
	sigs := make([]signal, len(s.tiles))
	errs := make([]error, len(s.tiles))
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), len(s.tiles)) {
		wg.Go(func() {
			for i := int(next.Add(1) - 1); i < len(s.tiles); i = int(next.Add(1) - 1) {
				sigs[i], errs[i] = s.decodeTile(&out, i)
			}
		})
	}
	wg.Wait()
	for i, err := range errs {
		if err == nil && sigs[i] != sigs[0] {
			err = malformed("coded as %+v, tile %d as %+v", sigs[i], s.tiles[0].id, sigs[0])
		}
		if err != nil {
			return planes{}, signal{}, nil, fmt.Errorf("avif: %s grid %d: tile %d: %w", what, s.id, s.tiles[i].id, err)
		}
	}
	return out, sigs[0], func() {}, nil
}

// decodeTile decodes tile i of a grid into its place in out. Tiles
// decode on as many goroutines as GOMAXPROCS allows; each writes only
// its own part of out, a subsampled grid's tiles being of even size.
func (s source) decodeTile(out *planes, i int) (signal, error) {
	t := s.tiles[i]
	pic, err := t.decode(s, 1)
	if err != nil {
		return signal{}, err
	}
	defer pic.Release()
	p, sig := streamPlanes(pic)
	if err := s.check(p, t); err != nil {
		return signal{}, err
	}
	out.paste(p, i%s.cols*t.width, i/s.cols*t.height)
	return sig, nil
}

// check holds a decoded picture to its item: the size its ispe gives
// (an alpha item may give none) and the depth and chroma its av1C does.
func (s source) check(p planes, t coded) error {
	if t.width != 0 && (p.width != t.width || p.height != t.height) {
		return malformed("decodes to %dx%d, its ispe says %dx%d", p.width, p.height, t.width, t.height)
	}
	if p.depth != s.cfg.depth() || p.layout != s.cfg.layout() {
		return malformed("decodes at %d bits in %s, its av1C says %d bits in %s", p.depth, p.layout, s.cfg.depth(), s.cfg.layout())
	}
	return nil
}

func newPlanes(w, h, depth int, l layout) planes {
	p := planes{width: w, height: h, depth: depth, layout: l}
	p.pix[0], p.stride[0] = make([]uint16, w*h), w
	if l != layout400 {
		sx, sy := l.shift()
		cw, ch := (w+sx)>>sx, (h+sy)>>sy
		for i := 1; i < 3; i++ {
			p.pix[i], p.stride[i] = make([]uint16, cw*ch), cw
		}
	}
	return p
}

// paste copies tile into p with its top-left at (x, y), cut to p's
// size, as libavif lays out a grid's tiles; chroma offsets are whole
// samples, a subsampled grid's tiles being of even size.
func (p *planes) paste(tile planes, x, y int) {
	sx, sy := p.layout.shift()
	for i := range 3 {
		if p.pix[i] == nil {
			continue
		}
		px, py, w, h := x, y, min(tile.width, p.width-x), min(tile.height, p.height-y)
		if i > 0 {
			px, py, w, h = px>>sx, py>>sy, (w+sx)>>sx, (h+sy)>>sy
		}
		for row := range h {
			dst := p.pix[i][(py+row)*p.stride[i]+px:]
			copy(dst[:w], tile.pix[i][row*tile.stride[i]:])
		}
	}
}

// frameSizeLimit is the most pixels a frame of c may have: its ispe's
// area, or its source's for an alpha item without one, so a stream
// claiming more fails before dav1d allocates for it.
func (c coded) frameSizeLimit(s source) int {
	if c.width != 0 {
		return c.width * c.height
	}
	return s.width * s.height
}

// decode decodes one item's data as its a1op and lsel say: the first
// picture of its operating point, or with a layer selected, every
// layer's until the selected one's.
func (c coded) decode(s source, threads int) (*dav1d.Picture, error) {
	settings := dav1d.Settings{
		OperatingPoint: c.layers.operatingPoint,
		AllLayers:      c.layers.layer != noLayer,
		FrameSizeLimit: c.frameSizeLimit(s),
		Threads:        threads,
	}
	if c.layers.layer == noLayer {
		return dav1d.DecodeStill(c.data, settings)
	}
	d := dav1d.NewDecoder(settings)
	pic, err := d.Decode(c.data)
	for err == nil && pic != nil && int(pic.SpatialID) != c.layers.layer {
		pic.Release()
		pic, err = d.Next()
	}
	if err == nil && pic == nil {
		err = malformed("no picture of spatial layer %d", c.layers.layer)
	}
	return pic, err
}

// decode decodes the sequence's frames in order, each through one
// decoder for colour and one for alpha, and hands each, shown, to
// yield until it returns false. An alpha sample that shows no frame
// keeps the last alpha frame, as libavif keeps it.
func (s sequence) decode(yield func(int, image.Image) bool) error {
	limit := dav1d.Settings{FrameSizeLimit: s.width * s.height}
	color := dav1d.NewDecoder(limit)
	var alpha *dav1d.Decoder
	if s.alpha != nil {
		alpha = dav1d.NewDecoder(limit)
	}
	var lastAlpha *dav1d.Picture
	defer func() {
		if lastAlpha != nil {
			lastAlpha.Release()
		}
	}()
	for i := range s.color {
		img, err := s.frame(i, color, alpha, &lastAlpha)
		if err != nil {
			return fmt.Errorf("avif: frame %d: %w", i+1, err)
		}
		if !yield(i, img) {
			return nil
		}
	}
	return nil
}

func (s sequence) frame(i int, color, alpha *dav1d.Decoder, lastAlpha **dav1d.Picture) (image.Image, error) {
	pic, err := color.Decode(s.color[i].data)
	if err != nil {
		return nil, err
	}
	if pic == nil {
		return nil, malformed("the colour sample shows no frame")
	}
	defer pic.Release()
	p, sig := streamPlanes(pic)
	if p.width != s.width || p.height != s.height || p.depth != s.cfg.depth() {
		return nil, malformed("the colour sample decodes to %dx%d at %d bits, the track is %dx%d at %d", p.width, p.height, p.depth, s.width, s.height, s.cfg.depth())
	}
	var a *plane
	if alpha != nil {
		apic, err := alpha.Decode(s.alpha[i].data)
		if err != nil {
			return nil, fmt.Errorf("alpha: %w", err)
		}
		if apic != nil {
			if *lastAlpha != nil {
				(*lastAlpha).Release()
			}
			*lastAlpha = apic
		}
		if *lastAlpha == nil {
			return nil, malformed("the alpha sample shows no frame")
		}
		ap, aSig := streamPlanes(*lastAlpha)
		if a, err = alphaOf(ap, aSig, &p); err != nil {
			return nil, fmt.Errorf("alpha: %w", err)
		}
	}
	img, err := toImage(&p, a, s.premultiplied, s.colour.signal(sig))
	if err != nil {
		return nil, err
	}
	return s.show.apply(img), nil
}
