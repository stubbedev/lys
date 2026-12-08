package gpu

import (
	"image"
	"testing"

	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/gputest"
	"github.com/stubbedev/lys/lib/render"
)

func contentTexel(x, y int) [4]byte {
	return [4]byte{uint8(60 * x), uint8(60 * y), 200, 255}
}

func contentTexture(t *testing.T, d *Device, w, h int, content image.Point) *Texture {
	t.Helper()
	px := make([][4]byte, 0, w*h)
	for y := range h {
		for x := range w {
			p := [4]byte{0, 255, 0, 255}
			if x < content.X && y < content.Y {
				p = contentTexel(x, y)
			}
			px = append(px, p)
		}
	}
	return newTexture(t, d, fourcc.ARGB8888, w, h, px)
}

func drawn(t *testing.T, d *Device, size image.Point, draw func(p *Pass)) *image.RGBA {
	t.Helper()
	tg, err := d.NewOffscreen(size.X, size.Y)
	if err != nil {
		t.Fatal(err)
	}
	defer tg.Close()
	runPass(t, d, tg, []image.Rectangle{{Max: size}}, func(p *Pass) {
		p.Clear(render.Color(0))
		draw(p)
	})
	return readTarget(t, tg)
}

func differences(a, b *image.RGBA, tol int) []image.Point {
	var out []image.Point
	for y := a.Rect.Min.Y; y < a.Rect.Max.Y; y++ {
		for x := a.Rect.Min.X; x < a.Rect.Max.X; x++ {
			if !gputest.Within(a.RGBAAt(x, y), b.RGBAAt(x, y), tol) {
				out = append(out, image.Pt(x, y))
			}
		}
	}
	return out
}

func TestADrawOfContentInARoomyTextureMatchesTheSameContentAlone(t *testing.T) {
	d := openDevice(t)
	content := image.Pt(4, 4)
	alone := contentTexture(t, d, content.X, content.Y, content)
	roomy := contentTexture(t, d, 8, 8, content)
	src := FRect{W: float64(content.X), H: float64(content.Y)}.Source()
	size := image.Pt(7, 7)
	glass := Glass{Saturation: 1, Brightness: 1, Contrast: 1}
	for name, draw := range map[string]func(p *Pass, tx *Texture){
		"texture": func(p *Pass, tx *Texture) {
			p.DrawTexture(tx, src, image.Rectangle{Max: size}, TransformNormal, 1, Mask{})
		},
		"turned texture": func(p *Pass, tx *Texture) {
			p.DrawTexture(tx, src, image.Rectangle{Max: size}, Transform90, 1, Mask{})
		},
		"glass": func(p *Pass, tx *Texture) {
			p.DrawGlass(tx, src, image.Rectangle{Max: size}, 1, Mask{}, glass)
		},
	} {
		want := drawn(t, d, size, func(p *Pass) { draw(p, alone) })
		got := drawn(t, d, size, func(p *Pass) { draw(p, roomy) })
		if diff := differences(got, want, 1); len(diff) > 0 {
			t.Errorf("%s: the roomy texture's margin shows at %v: %v, want %v", name, diff, got.RGBAAt(diff[0].X, diff[0].Y), want.RGBAAt(diff[0].X, diff[0].Y))
		}
	}
}

func TestPiecesOfContentDrawAsTheWholeAndOnlyTheirContentBoundsThem(t *testing.T) {
	d := openDevice(t)
	content := image.Pt(4, 4)
	tx := contentTexture(t, d, 8, 8, content)
	all := FRect{W: 4, H: 4}
	left, right := FRect{W: 2, H: 4}, FRect{X: 2, W: 2, H: 4}
	size := image.Pt(10, 10)
	whole := drawn(t, d, size, func(p *Pass) {
		p.DrawTexture(tx, all.Source(), image.Rectangle{Max: size}, TransformNormal, 1, Mask{})
	})
	pieces := func(l, r Source) *image.RGBA {
		return drawn(t, d, size, func(p *Pass) {
			p.DrawTexture(tx, l, image.Rect(0, 0, 5, 10), TransformNormal, 1, Mask{})
			p.DrawTexture(tx, r, image.Rect(5, 0, 10, 10), TransformNormal, 1, Mask{})
		})
	}
	if diff := differences(pieces(Source{Rect: left, Content: all}, Source{Rect: right, Content: all}), whole, 1); len(diff) > 0 {
		t.Errorf("pieces of one content show a seam at %v", diff)
	}
	diff := differences(pieces(left.Source(), right.Source()), whole, 1)
	if len(diff) == 0 {
		t.Fatal("pieces that are each their own content blend across the seam")
	}
	for _, p := range diff {
		if p.X != 4 && p.X != 5 {
			t.Errorf("pieces that are each their own content differ from the whole at %v, away from the seam", p)
		}
	}
}

func TestASourceOutsideItsTextureFailsTheDraw(t *testing.T) {
	d := openDevice(t)
	tx := newTexture(t, d, fourcc.ARGB8888, 2, 2, make([][4]byte, 4))
	tg, err := d.NewOffscreen(2, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer tg.Close()
	in := FRect{W: 1, H: 1}
	for name, src := range map[string]Source{
		"content outside": {Rect: in, Content: FRect{W: 3, H: 2}},
		"empty content":   {Rect: in, Content: FRect{W: 0, H: 1}},
		"rect outside":    {Rect: FRect{X: 1.5, W: 1, H: 1}, Content: FRect{W: 2, H: 2}},
	} {
		for kind, draw := range map[string]func(p *Pass){
			"DrawTexture": func(p *Pass) { p.DrawTexture(tx, src, image.Rect(0, 0, 1, 1), TransformNormal, 1, Mask{}) },
			"DrawGlass": func(p *Pass) {
				p.DrawGlass(tx, src, image.Rect(0, 0, 1, 1), 1, Mask{}, Glass{Saturation: 1, Brightness: 1, Contrast: 1})
			},
		} {
			p, err := d.Begin(tg, []image.Rectangle{{Max: tg.Size()}})
			if err != nil {
				t.Fatal(err)
			}
			draw(p)
			if err := p.End(); err == nil {
				t.Errorf("%s of a %s: the pass ended without an error", kind, name)
			}
		}
	}
}

func TestReachIsTheContentsOutermostTexelCentres(t *testing.T) {
	for _, c := range []struct {
		content FRect
		lo, hi  [2]float64
	}{
		{FRect{W: 4, H: 3}, [2]float64{0.5, 0.5}, [2]float64{3.5, 2.5}},
		{FRect{X: 2, Y: 1, W: 2, H: 1}, [2]float64{2.5, 1.5}, [2]float64{3.5, 1.5}},
		{FRect{X: 1, Y: 1, W: 0.5, H: 0.25}, [2]float64{1.25, 1.125}, [2]float64{1.25, 1.125}},
	} {
		lo, hi := Source{Rect: c.content, Content: c.content}.Reach()
		if lo != c.lo || hi != c.hi {
			t.Errorf("the reach of %+v is %v..%v, want %v..%v", c.content, lo, hi, c.lo, c.hi)
		}
	}
}
