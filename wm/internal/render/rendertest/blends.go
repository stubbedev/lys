package rendertest

import (
	"image"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/gputest"
	lrender "github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/render/soft"
)

type softBlends struct {
	targets  map[*soft.Buffer]*blendCounts
	textures map[render.Texture]*blendCounts
}

type blendCounts struct {
	w int
	n []int
}

func (c *blendCounts) At(x, y int) int { return c.n[y*c.w+x] }

func newSoftBlends() *softBlends {
	return &softBlends{targets: map[*soft.Buffer]*blendCounts{}, textures: map[render.Texture]*blendCounts{}}
}

func (b *softBlends) of(target render.Target) (*soft.Buffer, *blendCounts) {
	var buf *soft.Buffer
	switch t := target.(type) {
	case *soft.Buffer:
		buf = t
	case *soft.TextureTarget:
		buf = t.Buffer
	default:
		return nil, nil
	}
	c, ok := b.targets[buf]
	if !ok {
		c = &blendCounts{w: buf.W, n: make([]int, buf.W*buf.H)}
		b.targets[buf] = c
	}
	if tt, ok := target.(*soft.TextureTarget); ok {
		b.textures[tt.Texture()] = c
	}
	return buf, c
}

func (b *softBlends) Bound(target render.Target, base int) gputest.Bound {
	_, c := b.of(target)
	return gputest.Bound{Base: base, Blends: c}
}

func (b *softBlends) inner(t render.Texture) int {
	c, ok := b.textures[t]
	if !ok {
		return 0
	}
	return slices.Max(c.n)
}

func (b *softBlends) paint(t *testing.T, s *soft.Renderer, target render.Target, damage render.Region, draw func(render.Pass)) {
	t.Helper()
	buf, c := b.of(target)
	if buf == nil {
		Paint(t, s, target, damage, draw)
		return
	}
	Paint(t, s, target, damage, func(p render.Pass) {
		draw(&countingPass{Pass: p, blends: b, buf: buf, counts: c, damage: damage, before: make([]byte, len(buf.Pix))})
	})
}

type countingPass struct {
	render.Pass
	blends        *softBlends
	buf           *soft.Buffer
	counts        *blendCounts
	damage        render.Region
	before, alone []byte
}

func (p *countingPass) over(inner int, draw func()) {
	copy(p.before, p.buf.Pix)
	clear(p.buf.Pix)
	draw()
	p.alone = append(p.alone[:0], p.buf.Pix...)
	copy(p.buf.Pix, p.before)
	draw()
	for y := range p.buf.H {
		for x := range p.buf.W {
			o := y*p.buf.Stride + x*4
			i := y*p.buf.W + x
			p.counts.n[i] = lrender.OverBlends(lrender.ColorFromBytes(p.alone[o:]), lrender.ColorFromBytes(p.before[o:]), p.counts.n[i], inner)
		}
	}
}

func (p *countingPass) Clear(c render.Color) {
	p.Pass.Clear(c)
	bounds := image.Rect(0, 0, p.buf.W, p.buf.H)
	for _, d := range p.damage {
		d = d.Intersect(bounds)
		for y := d.Min.Y; y < d.Max.Y; y++ {
			clear(p.counts.n[y*p.buf.W+d.Min.X : y*p.buf.W+d.Max.X])
		}
	}
}

func (p *countingPass) FillRect(r image.Rectangle, c render.Color, m render.Mask) {
	p.over(0, func() { p.Pass.FillRect(r, c, m) })
}

func (p *countingPass) FillGradient(r image.Rectangle, g render.Gradient, m render.Mask) {
	p.over(p.blends.inner(g.Stops), func() { p.Pass.FillGradient(r, g, m) })
}

func (p *countingPass) Kawase(t render.Texture, dst image.Rectangle, offset float32, step render.KawaseStep) {
	p.over(p.blends.inner(t), func() { p.Pass.Kawase(t, dst, offset, step) })
}

func (p *countingPass) FillGoo(r image.Rectangle, c render.Color, g render.Goo) {
	p.over(0, func() { p.Pass.FillGoo(r, c, g) })
}

func (p *countingPass) DrawTexture(t render.Texture, src render.Source, dst image.Rectangle, transform render.Transform, alpha float32, m render.Mask) {
	p.over(p.blends.inner(t), func() { p.Pass.DrawTexture(t, src, dst, transform, alpha, m) })
}

func (p *countingPass) DrawScreenShader(s render.ScreenShader, t render.Texture, dst image.Rectangle, seconds float32) {
	p.over(p.blends.inner(t), func() { p.Pass.DrawScreenShader(s, t, dst, seconds) })
}

func (p *countingPass) DrawGlass(t render.Texture, src render.Source, dst image.Rectangle, alpha float32, m render.Mask, g render.Glass) {
	p.over(p.blends.inner(t), func() { p.Pass.DrawGlass(t, src, dst, alpha, m, g) })
}

func (b *softBlends) took(target render.Target) {
	_, c := b.of(target)
	clear(c.n)
}
