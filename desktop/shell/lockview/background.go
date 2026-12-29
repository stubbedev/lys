package lockview

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"log"
	"math"
	"math/bits"
	"slices"
	"sort"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/imagedecode"
	"github.com/stubbedev/lys/desktop/offheap"
	"github.com/stubbedev/lys/desktop/rastercache"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/parallel"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/login/program"
	"github.com/stubbedev/lys/ui/widget"
)

// Placed is a widget whose arranged box can be read back.
type Placed interface {
	widget.Widget
	Bounds() render.Rect
}

// HexFill converts a config color to a premultiplied fill.
func HexFill(c config.HexColor) render.Color {
	r, g, b, a := c.RGBA()
	return render.RGBA(r, g, b, a)
}

// Background builds the surface background (build_background): the
// backdrop scaled to cover under the .lock-bg-scrim legibility layer,
// or the configured color painted by a .lock-bg area when there is no
// backdrop.
func Background(bg *Backdrop, color render.Color) Placed {
	if bg == nil {
		fill := widget.NewDrawingArea(0, 0)
		fill.AddClass("lock-bg")
		fill.OnDraw = func(cv *render.Canvas, r render.Rect) { cv.FillRect(r, color) }
		return fill
	}
	pic := widget.NewImage(bg.Image)
	pic.SetScale(widget.ImageCover)
	scrim := widget.NewBox(widget.Column, 0, 0)
	scrim.AddClass("lock-bg-scrim")
	return widget.NewOverlay().Append(pic).Append(scrim)
}

// Backdrop is a background image at the size it is shown at, blurred,
// with its pixels off the Go heap. Image keeps its identity for as long
// as the pixels live, so a GPU renderer's texture of it can be dropped
// by ID before the pixels are freed.
type Backdrop struct {
	Image render.StillImage
	pix   memory.Slice[byte]
	mem   *memory.Shared
}

// Backdrops makes backdrops: Decode reads a background file, and a
// non-nil Cache keeps each finished backdrop for the next process.
type Backdrops struct {
	Decode func(mem *memory.Shared, path string) (imagedecode.Decoded, error)
	Cache  *rastercache.Cache
}

// SystemBackdrops are lys-login's backdrops, kept in its cache
// directory; on an error they are made without a cache.
func SystemBackdrops() (Backdrops, error) {
	cache, err := rastercache.Open(program.Login, "backdrop")
	return Backdrops{Decode: imagedecode.OpenOffHeapOriented, Cache: cache}, err
}

func backdropKey(path string, sigma float64, outputs []image.Point) rastercache.Key {
	sizes := slices.SortedFunc(slices.Values(outputs), func(a, b image.Point) int { return cmp.Or(cmp.Compare(a.X, b.X), cmp.Compare(a.Y, b.Y)) })
	variant := make([]string, 0, 1+len(sizes))
	variant = append(variant, strconv.FormatFloat(sigma, 'g', -1, 64))
	for _, o := range sizes {
		variant = append(variant, strconv.Itoa(o.X)+"x"+strconv.Itoa(o.Y))
	}
	return rastercache.Key{Path: path, Variant: variant}
}

// Load is the backdrop of path for outputs, blurred by sigma: read
// from the cache when it holds one for this file, else made as
// NewBackdrop makes it and kept.
func (b Backdrops) Load(mem *memory.Shared, path string, sigma float64, outputs []image.Point) (*Backdrop, error) {
	key := backdropKey(path, sigma, outputs)
	if b.Cache != nil {
		img, pix, err := b.Cache.Load(mem, key)
		if err != nil {
			log.Printf("background %s: making it again: %v", path, err) //nolint:gosec // the configured background's path
		}
		if img != nil {
			return &Backdrop{Image: render.NewStillImage(img), pix: pix, mem: mem}, nil
		}
	}
	source, cacheable := rastercache.StatSource(path)
	src, err := b.Decode(mem, path)
	if err != nil {
		return nil, fmt.Errorf("background %s unreadable: %w", path, err)
	}
	bg, err := NewBackdrop(mem, src.Image, sigma, outputs)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("background %s unusable: %w", path, err), src.Free())
	}
	if err := src.Free(); err != nil {
		return nil, errors.Join(fmt.Errorf("freeing the decoded background %s: %w", path, err), bg.Free())
	}
	if b.Cache != nil && cacheable {
		if err := b.Cache.Store(key, source, bg.Image.RGBA); err != nil {
			log.Printf("background %s: the next start makes it again: %v", path, err) //nolint:gosec // the configured background's path
		}
	}
	return &bg, nil
}

// PendingBackdrop is a backdrop being made off the caller's goroutine. Once
// made it holds the pixels, or, standing by, the cache's open copy of them.
type PendingBackdrop struct {
	done   chan struct{}
	bg     *Backdrop
	err    error
	parked *parkedBackdrop
	taken  atomic.Bool
}

type parkedBackdrop struct {
	path   string
	stored rastercache.Reader
	mem    *memory.Shared
	remake func() (*Backdrop, error)
}

// parkedReadWait bounds how long a lock waits for its cached backdrop: a
// disk or a network home that does not answer must not hold the session
// unlocked.
const parkedReadWait = 2 * time.Second

func (p *parkedBackdrop) close() {
	if err := p.stored.Close(); err != nil {
		log.Printf("background %s: closing its cached raster: %v", p.path, err)
	}
}

func (p *parkedBackdrop) read() (*Backdrop, error) {
	defer p.close()
	img, pix, err := p.stored.Read(p.mem)
	if err != nil {
		return nil, err
	}
	return &Backdrop{Image: render.NewStillImage(img), pix: pix, mem: p.mem}, nil
}

func (p *parkedBackdrop) load() (*Backdrop, error) {
	reading := pend(func(r *PendingBackdrop) { r.bg, r.err = p.read() })
	late := time.NewTimer(parkedReadWait)
	defer late.Stop()
	select {
	case <-reading.done:
	case <-late.C:
		go func() {
			if err := reading.Discard(); err != nil {
				log.Printf("background %s: freeing what was read too late: %v", p.path, err)
			}
		}()
		return nil, fmt.Errorf("background %s: its cached raster was not read within %v", p.path, parkedReadWait)
	}
	bg, err := reading.Take()
	if err != nil {
		log.Printf("background %s: making it again: %v", p.path, err)
		return p.remake()
	}
	return bg, nil
}

// Start begins making the configured background's backdrop for
// outputs; nil when the background is a color.
func (b Backdrops) Start(mem *memory.Shared, login config.LoginConfig, wallpaper string, outputs []image.Point) *PendingBackdrop {
	path := login.Background.ImagePath(wallpaper)
	if path == "" {
		return nil
	}
	return pend(func(p *PendingBackdrop) { p.bg, p.err = b.Load(mem, path, login.Blur.Sigma(), outputs) })
}

// StandBy is Start for a backdrop that may wait all session before it is
// taken: with the cache holding a copy its pixels are freed, and Take reads
// them back. Without one it waits in memory.
func (b Backdrops) StandBy(mem *memory.Shared, login config.LoginConfig, wallpaper string, outputs []image.Point) *PendingBackdrop {
	path := login.Background.ImagePath(wallpaper)
	if path == "" {
		return nil
	}
	sigma := login.Blur.Sigma()
	load := func() (*Backdrop, error) { return b.Load(mem, path, sigma, outputs) }
	return pend(func(p *PendingBackdrop) {
		if p.bg, p.err = load(); p.err != nil || b.Cache == nil {
			return
		}
		stored, err := b.Cache.Find(backdropKey(path, sigma, outputs))
		if err != nil {
			log.Printf("background %s: standing by in memory: %v", path, err)
		}
		if stored == nil {
			return
		}
		p.parked = &parkedBackdrop{path: path, stored: stored, mem: mem, remake: load}
		if err := p.bg.Free(); err != nil {
			log.Printf("background %s: freeing it to stand by: %v", path, err)
		}
		p.bg = nil
	})
}

func pend(prepare func(*PendingBackdrop)) *PendingBackdrop {
	p := &PendingBackdrop{done: make(chan struct{})}
	go func() {
		defer close(p.done)
		prepare(p)
	}()
	return p
}

// Background is the prepared backdrop, or one made now when nothing
// was prepared.
func (b Backdrops) Background(prepared *PendingBackdrop, mem *memory.Shared, login config.LoginConfig, wallpaper string, outputs func() []image.Point) (*Backdrop, error) {
	if prepared == nil {
		prepared = b.Start(mem, login, wallpaper, outputs())
	}
	return prepared.Take()
}

// Take waits for the backdrop and hands it over once; later takes
// get nil.
func (p *PendingBackdrop) Take() (*Backdrop, error) {
	if !p.claim() {
		return nil, nil
	}
	if p.parked != nil {
		return p.parked.load()
	}
	return p.bg, p.err
}

func (p *PendingBackdrop) claim() bool {
	if p == nil || p.taken.Swap(true) {
		return false
	}
	<-p.done
	return true
}

// Ready is closed once the backdrop is made, and one that stands by is parked.
func (p *PendingBackdrop) Ready() <-chan struct{} { return p.done }

// Discard frees the backdrop unless it was taken.
func (p *PendingBackdrop) Discard() error {
	if !p.claim() {
		return nil
	}
	if p.parked != nil {
		p.parked.close()
	}
	if p.bg == nil {
		return nil
	}
	return p.bg.Free()
}

// NewBackdrop resamples src to the smallest size that still covers
// every one of outputs (device pixel sizes) and blurs it with a
// gaussian of standard deviation sigma in src's pixels, scaled with
// the image so the result looks as blurring src itself would. A src
// already no larger than that keeps its size: it is blurred as it is
// and scaled up where it is drawn. The pixels and the blur's scratch
// raster live in mem; the scratch is freed before it returns.
func NewBackdrop(mem *memory.Shared, src image.Image, sigma float64, outputs []image.Point) (Backdrop, error) {
	b := src.Bounds()
	if b.Empty() {
		return Backdrop{}, fmt.Errorf("cannot show an empty %v background", b)
	}
	scale := coverScale(b.Size(), outputs)
	size := scaledSize(b.Size(), scale)
	img, pix, err := offheap.NewRGBA(mem, size.X, size.Y)
	if err != nil {
		return Backdrop{}, err
	}
	areaResample(img, src)
	if err := blurOffHeap(mem, img, sigma*scale); err != nil {
		return Backdrop{}, errors.Join(err, offheap.Free(mem, pix))
	}
	return Backdrop{Image: render.NewStillImage(img), pix: pix, mem: mem}, nil
}

// Free frees the backdrop's pixels; nothing may draw them any more.
func (b Backdrop) Free() error {
	return offheap.Free(b.mem, b.pix)
}

// Retire lets go of the backdrop once no surface draws it: forget drops
// the renderer's texture now, and the pixels are freed once every List
// recorded until now has ended, so no frame still being played reads
// freed memory. A failed free is logged under who.
func (b Backdrop) Retire(forget func(render.ImageID), who string) {
	forget(b.Image.ID)
	render.Retire(func() {
		if err := b.Free(); err != nil {
			log.Printf("%s: freeing the background: %v", who, err)
		}
	})
}

// coverScale is the factor src scales by so it covers the largest of
// outputs, at most 1: the background is never enlarged before the
// blur. No outputs keeps the source size.
func coverScale(src image.Point, outputs []image.Point) float64 {
	scale := 0.0
	for _, o := range outputs {
		scale = max(scale, float64(o.X)/float64(src.X), float64(o.Y)/float64(src.Y))
	}
	if scale == 0 {
		return 1
	}
	return min(scale, 1)
}

// scaledSize is src scaled by scale, rounded up so the binding axis
// lands on the output's size exactly and the other still covers it.
func scaledSize(src image.Point, scale float64) image.Point {
	axis := func(n int) int { return max(1, int(math.Ceil(float64(float64(n)*scale)-1e-6))) }
	return image.Pt(axis(src.X), axis(src.Y))
}

const band = 64

func inBands(n, size int, worker func() func(lo, hi int)) {
	parallel.Each((n+size-1)/size, func() func(int) {
		run := worker()
		return func(i int) {
			lo := i * size
			run(lo, min(lo+size, n))
		}
	})
}

func strips(n int) int {
	workers := parallel.Background()
	return max(band, (n+workers-1)/workers)
}

func areaResample(dst *image.RGBA, src image.Image) {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dw, dh := dst.Rect.Dx(), dst.Rect.Dy()
	if sw == dw && sh == dh {
		inBands(dh, band, func() func(lo, hi int) {
			return func(lo, hi int) {
				draw.Draw(dst, image.Rect(0, lo, dw, hi).Add(dst.Rect.Min), src, sb.Min.Add(image.Pt(0, lo)), draw.Src)
			}
		})
		return
	}
	r := areaResampler{dst: dst, src: src, cols: areaSpans(sw, dw), lines: areaSpans(sh, dh), norm: float32(float64(dw) * float64(dh) / (float64(sw) * float64(sh)))}
	inBands(dh, band, func() func(lo, hi int) {
		s := r.scratch()
		return func(lo, hi int) { r.rows(s, lo, hi) }
	})
}

type areaResampler struct {
	dst         *image.RGBA
	src         image.Image
	cols, lines []areaSpan
	norm        float32
}

type resampleScratch struct {
	row               *image.RGBA
	across, cur, next []float32
}

func (r areaResampler) scratch() resampleScratch {
	dw := r.dst.Rect.Dx()
	return resampleScratch{
		row:    image.NewRGBA(image.Rect(0, 0, r.src.Bounds().Dx(), 1)),
		across: make([]float32, 4*dw),
		cur:    make([]float32, 4*dw),
		next:   make([]float32, 4*dw),
	}
}

func (r areaResampler) rows(s resampleScratch, lo, hi int) {
	sb := r.src.Bounds()
	dw := r.dst.Rect.Dx()
	cur, next := s.cur, s.next
	clear(cur)
	clear(next)
	at := lo
	flush := func() {
		out := r.dst.Pix[at*r.dst.Stride : at*r.dst.Stride+4*dw]
		for i, v := range cur {
			out[i] = uint8(min(float32(v*r.norm)+0.5, 255))
		}
	}
	first := sort.Search(len(r.lines), func(y int) bool { return r.lines[y].to >= lo-1 })
	for y := first; y < len(r.lines); y++ {
		line := r.lines[y]
		if line.to >= hi {
			break
		}
		if line.to < lo && line.second == 0 {
			continue
		}
		draw.Draw(s.row, s.row.Rect, r.src, image.Pt(sb.Min.X, sb.Min.Y+y), draw.Src)
		clear(s.across)
		for x, col := range r.cols {
			spread(s.across, col, s.row.Pix[4*x:4*x+4])
		}
		if line.to < lo {
			addWeighted(cur, s.across, line.second)
			continue
		}
		if line.to > at {
			flush()
			cur, next = next, cur
			clear(next)
			at = line.to
		}
		addWeighted(cur, s.across, line.first)
		if line.second > 0 && line.to+1 < hi {
			addWeighted(next, s.across, line.second)
		}
	}
	flush()
}

// areaSpan is where one source pixel of an axis lands in the
// destination: weight first in pixel to, the rest, second, in to+1.
type areaSpan struct {
	to            int
	first, second float32
}

// areaSpans maps each of n source pixels onto m destination pixels
// (m <= n) by the fraction of each destination pixel it covers, in
// units of a source pixel.
func areaSpans(n, m int) []areaSpan {
	spans := make([]areaSpan, n)
	for i := range spans {
		start := i * m
		to := start / n
		edge := (to + 1) * n
		if start+m <= edge {
			spans[i] = areaSpan{to: to, first: 1}
			continue
		}
		first := float32(edge-start) / float32(m)
		spans[i] = areaSpan{to: to, first: first, second: 1 - first}
	}
	return spans
}

// spread adds the pixel p to row by its span.
func spread(row []float32, s areaSpan, p []uint8) {
	o := 4 * s.to
	for c := range 4 {
		row[o+c] += float32(s.first * float32(p[c]))
	}
	if s.second > 0 {
		for c := range 4 {
			row[o+4+c] += float32(s.second * float32(p[c]))
		}
	}
}

// addWeighted adds w times src to dst.
func addWeighted(dst, src []float32, w float32) {
	for i, v := range src {
		dst[i] += float32(w * v)
	}
}

// blurOffHeap blurs img in place through a scratch raster mem holds
// while it runs.
func blurOffHeap(mem *memory.Shared, img *image.RGBA, sigma float64) error {
	if sigma <= 0 {
		return nil
	}
	tmp, err := memory.MakeSlice[byte](mem, len(img.Pix))
	if err != nil {
		return fmt.Errorf("cannot allocate the blur's %v scratch: %w", img.Rect, err)
	}
	blur(img, tmp.Elems(), sigma)
	return offheap.Free(mem, tmp)
}

func blur(img *image.RGBA, tmp []uint8, sigma float64) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	sums := make([]uint64, 4*w)
	columns := strips(w)
	for _, r := range boxRadii(sigma) {
		inBands(h, band, func() func(lo, hi int) {
			return func(lo, hi int) { boxRows(img.Pix, tmp, w, lo, hi, img.Stride, r) }
		})
		inBands(w, columns, func() func(lo, hi int) {
			return func(lo, hi int) { boxColumns(tmp, img.Pix, lo, hi, h, img.Stride, r, sums[4*lo:4*hi]) }
		})
	}
}

// boxPasses is how many box blurs stand in for one gaussian.
const boxPasses = 3

// boxRadii picks boxPasses box radii whose successive application
// matches a gaussian of sigma (Kovesi, "Fast Almost-Gaussian
// Filtering").
func boxRadii(sigma float64) []int {
	const n = boxPasses
	ideal := math.Sqrt(12*sigma*sigma/float64(n) + 1)
	lower := int(math.Floor(ideal))
	if lower%2 == 0 {
		lower--
	}
	upper := lower + 2
	m := int(math.Round((float64(12*sigma*sigma) - float64(n*lower*lower) - float64(4*float64(n*lower)) - float64(3*float64(n))) / (float64(-4*float64(lower)) - 4)))
	radii := make([]int, n)
	for i := range radii {
		width := upper
		if i < m {
			width = lower
		}
		radii[i] = (width - 1) / 2
	}
	return radii
}

// spanDivisor divides a box's sum by its span with a multiply instead
// of a division, exactly: the sum of span bytes is below 255 * span,
// and the multiplier's error stays under one span for every such sum
// while 255 * span * span fits 64 bits.
type spanDivisor struct{ m uint64 }

func newSpanDivisor(span int) spanDivisor {
	return spanDivisor{m: ^uint64(0)/intconv.Clamp[uint64](span) + 1}
}

// mean is sum / span.
func (d spanDivisor) mean(sum uint64) uint8 {
	q, _ := bits.Mul64(sum, d.m)
	return uint8(q & 0xff)
}

func boxRows(src, dst []uint8, w, lo, hi, stride, radius int) {
	div := newSpanDivisor(2*radius + 1)
	for y := lo; y < hi; y++ {
		in := src[y*stride : y*stride+4*w]
		out := dst[y*stride : y*stride+4*w]
		var r, g, b, a uint64
		for i := -radius; i <= radius; i++ {
			p := in[4*min(max(i, 0), w-1):]
			r, g, b, a = r+uint64(p[0]), g+uint64(p[1]), b+uint64(p[2]), a+uint64(p[3])
		}
		for x := range w {
			o := out[4*x : 4*x+4]
			o[0], o[1], o[2], o[3] = div.mean(r), div.mean(g), div.mean(b), div.mean(a)
			enter := in[4*min(x+radius+1, w-1):]
			enter = enter[:4]
			leave := in[4*max(x-radius, 0):]
			leave = leave[:4]
			r += uint64(enter[0]) - uint64(leave[0])
			g += uint64(enter[1]) - uint64(leave[1])
			b += uint64(enter[2]) - uint64(leave[2])
			a += uint64(enter[3]) - uint64(leave[3])
		}
	}
}

func boxColumns(src, dst []uint8, lo, hi, h, stride, radius int, sums []uint64) {
	div := newSpanDivisor(2*radius + 1)
	n := 4 * (hi - lo)
	rowOf := func(y int) []uint8 {
		o := min(max(y, 0), h-1)*stride + 4*lo
		return src[o : o+n]
	}
	clear(sums)
	for i := -radius; i <= radius; i++ {
		for k, v := range rowOf(i) {
			sums[k] += uint64(v)
		}
	}
	for y := range h {
		o := y*stride + 4*lo
		out := dst[o : o+n]
		enter, leave := rowOf(y+radius+1), rowOf(y-radius)
		for k := range out {
			out[k] = div.mean(sums[k])
			sums[k] += uint64(enter[k]) - uint64(leave[k])
		}
	}
}

// centered is the middle square of an image.
type centered struct {
	image.Image
	bounds image.Rectangle
}

func (c centered) Bounds() image.Rectangle { return c.bounds }

// SquareThumbnail is src's middle square area-resampled to px on a side, for a
// picture only ever drawn that small and cropped to cover: the source's pixels
// are not kept. A source no larger on either side comes back as it is.
func SquareThumbnail(src image.Image, px int) image.Image {
	b := src.Bounds()
	if b.Dx() <= px && b.Dy() <= px {
		return src
	}
	side := min(b.Dx(), b.Dy())
	if side < px {
		px = side
	}
	at := b.Min.Add(image.Pt((b.Dx()-side)/2, (b.Dy()-side)/2))
	dst := image.NewRGBA(image.Rect(0, 0, px, px))
	areaResample(dst, centered{Image: src, bounds: image.Rectangle{Min: at, Max: at.Add(image.Pt(side, side))}})
	return dst
}
