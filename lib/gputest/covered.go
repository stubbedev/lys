package gputest

import (
	"math/rand/v2"

	"github.com/stubbedev/lys/lib/render"
)

// PaintCovered paints the frame seed names onto cv: fills that cover one
// another, whole and in part, opaque and not, between every kind of call
// that reads a canvas back. The same seed paints the same frame on a canvas
// of the same size and scale, so one that drops what a fill covers is held
// to one that paints it all.
func PaintCovered(cv *render.Canvas, seed uint64) {
	rng := rand.New(rand.NewPCG(seed, 7)) //nolint:gosec // a frame its seed repeats
	p := covered{rng: rng, size: cv.UnmapRect(cv.Rect()), area: cv.Rect()}
	cv.Clear(cv.Rect(), render.RGB(230, 230, 235))
	p.paint(cv, 24, 2)
}

const refractBezel = 7

type covered struct {
	rng  *rand.Rand
	size render.Rect
	// area is the device rect of the canvas being painted.
	area render.Rect
}

// rect is a box thicker than refractBezel on both sides of its middle, one
// in two of them small.
func (p *covered) rect() render.Rect {
	most := p.size
	if p.rng.IntN(2) == 0 {
		most.W, most.H = most.W/8, most.H/8
	}
	w, h := 2*refractBezel+p.rng.IntN(most.W), 2*refractBezel+p.rng.IntN(most.H)
	return render.Rect{X: p.rng.IntN(p.size.W) - w/4, Y: p.rng.IntN(p.size.H) - h/4, W: w, H: h}
}

func (p *covered) radii() render.Corners {
	return render.Corners{TopLeft: p.rng.IntN(24), TopRight: p.rng.IntN(24), BottomRight: p.rng.IntN(24), BottomLeft: p.rng.IntN(24)}
}

// fraction is a sixteenth to 1, which it is half the time.
func (p *covered) fraction() float64 { return float64(float64(min(16, 1+p.rng.IntN(32))) / 16) }

// color is opaque three times in four.
func (p *covered) color() render.Color {
	a := uint8(255)
	if p.rng.IntN(4) == 0 {
		a = uint8(p.rng.IntN(255)) //nolint:gosec // below 255
	}
	n := p.rng.Uint32()
	return render.RGBA(uint8(n), uint8(n>>8), uint8(n>>16), a) //nolint:gosec // a random byte each
}

func (p *covered) paint(cv *render.Canvas, calls, depth int) {
	for range calls {
		p.call(cv, depth)
	}
}

func (p *covered) call(cv *render.Canvas, depth int) {
	kinds := 14
	if depth == 0 {
		kinds = 8
	}
	switch p.rng.IntN(kinds) {
	case 0, 1:
		cv.FillRect(p.rect(), p.color())
	case 2:
		cv.RoundedRectCorners(p.rect(), p.radii(), p.color())
	case 3:
		cv.RoundedRect(p.rect(), p.rng.IntN(24), p.color())
	case 4:
		cv.RoundedBorder(p.rect(), p.radii(), render.UniformInsets(1+p.rng.IntN(3)), p.color())
	case 5:
		prev := cv.PushClipRounded(p.rect(), p.radii())
		cv.FillRect(p.rect(), p.color())
		cv.PopClipRounded(prev)
	case 6:
		alpha, bright := cv.PushAlpha(p.fraction()), cv.PushBrightness(2*p.fraction())
		cv.RoundedRectCorners(p.rect(), p.radii(), p.color())
		cv.PopBrightness(bright)
		cv.PopAlpha(alpha)
	case 7:
		cv.Clear(p.rect(), p.color())
	case 8, 9:
		p.backdrop(cv)
	case 10, 11:
		p.composite(cv, depth)
	default:
		p.pair(cv, depth)
	}
}

func (p *covered) filters() *render.Filters {
	var fl render.Filters
	switch p.rng.IntN(3) {
	case 0:
		fl.Append(render.FilterOp{Kind: render.FilterBlur, Amount: float64(1 + p.rng.IntN(6))})
	case 1:
		fl.Append(render.FilterOp{Kind: render.FilterRefract, Amount: 12, Bezel: refractBezel})
	default:
		fl.Append(render.FilterOp{Kind: render.FilterDropShadow, Shadow: render.DropShadow{DX: 4, DY: 5, Blur: 3, Color: render.RGBA(0, 0, 0, 160)}})
	}
	return &fl
}

func (p *covered) backdrop(cv *render.Canvas) {
	box := p.rect()
	region := cv.MapRect(box).Intersect(p.area)
	if region.Empty() {
		return
	}
	l := cv.ScratchSnapshot(region)
	defer l.Release()
	render.ApplyFilters(l, region, p.filters(), render.FilterShape{Box: box, Radii: p.radii()})
	cv.Composite(l, region, render.Translate(float64(p.rng.IntN(20)-10), 0), 1)
}

func (p *covered) paintLayer(l *render.Layer, region render.Rect, calls, depth int) {
	on := p.area
	p.area = region
	p.paint(l.Canvas(), calls, depth)
	p.area = on
}

func (p *covered) layer(cv *render.Canvas, region render.Rect, depth int) *render.Layer {
	l := cv.ScratchLayer(region)
	p.paintLayer(l, region, 3, depth-1)
	return l
}

// composite draws a layer, paints on over what it drew and draws it again.
func (p *covered) composite(cv *render.Canvas, depth int) {
	region := cv.MapRect(p.rect()).Intersect(p.area)
	if region.Empty() {
		return
	}
	l := p.layer(cv, region, depth)
	defer l.Release()
	for range 2 {
		m := render.Translate(float64(p.rng.IntN(20)-10), float64(p.rng.IntN(20)-10))
		switch p.rng.IntN(5) {
		case 0:
			cv.DrawLayer(l, region, render.BlendNormal)
		case 1:
			cv.DrawLayer(l, region, render.BlendDifference)
		case 2:
			cv.Composite(l, region, m, p.fraction())
		case 3:
			cv.CompositeProjective(l, region, render.Affine3(m), 1)
		default:
			cv.DrawCanvasDevice(l.Canvas(), p.rng.IntN(20)-10, p.rng.IntN(20)-10)
		}
		p.paintLayer(l, region, 2, 0)
	}
}

// pair works one layer into another, or fades between the two.
func (p *covered) pair(cv *render.Canvas, depth int) {
	box := p.rect()
	region := cv.MapRect(box).Intersect(p.area)
	if region.Empty() {
		return
	}
	a, b := p.layer(cv, region, depth), p.layer(cv, region, depth)
	defer a.Release()
	defer b.Release()
	switch p.rng.IntN(5) {
	case 0:
		a.CrossFade(b, region, p.fraction())
	case 1:
		a.ApplyMaskLayer(b, region, render.MaskAlpha)
	case 2:
		var path render.Path
		render.RoundedRectPath(&path, box, p.radii())
		a.ApplyPathMask(&path, region)
	case 3:
		render.ApplyFilters(a, region, p.filters(), render.FilterShape{Box: box, Radii: p.radii()})
	default:
		cv.CompositeCrossFade(a, b, region, p.fraction())
	}
	p.paintLayer(b, region, 1, 0)
	p.paintLayer(a, region, 1, 0)
	cv.DrawLayer(a, region, render.BlendNormal)
	cv.DrawLayer(b, region, render.BlendNormal)
}
