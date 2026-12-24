package htmlwidget

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

const pictureDoc = `<body style="margin:0"><div style="height:30px"></div><img src="cid:a" alt="gone" style="display:block;margin-left:20px;width:40px;height:20px">`

func bluePicture() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 80, 40))
	for i := range 80 * 40 {
		img.Set(i%80, i/80, color.NRGBA{B: 0xff, A: 0xff})
	}
	return imagedecodetest.PNG(img)
}

func frame(v *View) (at func(x, y int) color.RGBA) {
	b := v.Bounds()
	buf := make([]byte, render.Stride(b.W)*b.H)
	v.Paint(render.New(buf, render.Stride(b.W), b.W, b.H))
	return func(x, y int) color.RGBA {
		i := y*render.Stride(b.W) + 4*x
		return color.RGBA{R: buf[i+2], G: buf[i+1], B: buf[i], A: buf[i+3]}
	}
}

func show(v *View, d *htmlview.Document, width int) {
	v.Show(d)
	v.Arrange(render.Rect{W: width, H: widget.SizeWithin(v, widget.Size{W: width, H: 1 << 20}).H})
}

func TestAPictureLandsThroughTheHostsLoopAndDamagesItsBoxAlone(t *testing.T) {
	h := posts()
	v := newView(t, h, 2)
	show(v, prepareWith(t, pictureDoc, map[string][]byte{"cid:a": bluePicture()}, v.Viewport(200)), 200)
	if got := frame(v)(80, 80); got == blue {
		t.Fatal("the picture is drawn in the frame that asked for it")
	}
	widget.CollectDamage(v)
	(<-h.posted)()
	rects, _ := widget.CollectDamage(v)
	if got, want := render.UnionAll(rects), (render.Rect{X: 40, Y: 60, W: 80, H: 40}); got != want {
		t.Errorf("a landed picture damages %+v, want its box %+v", got, want)
	}
	if got := frame(v)(80, 80); got != blue {
		t.Errorf("landed, the picture draws %v", got)
	}
	if n := len(h.posted); n != 0 {
		t.Errorf("%d more turns of the loop were asked for", n)
	}
}

func TestAPictureThatDoesNotDecodeLaysTheViewOutAgain(t *testing.T) {
	h := posts()
	v := newView(t, h, 1)
	whole := bluePicture()
	show(v, prepareWith(t, strings.ReplaceAll(pictureDoc, "height:20px", "height:auto"), map[string][]byte{"cid:a": whole[:len(whole)-30]}, v.Viewport(200)), 200)
	frame(v)
	before := v.Bounds().H
	(<-h.posted)()
	widget.CollectDamage(v)
	(<-h.posted)()
	if rects, _ := widget.CollectDamage(v); len(rects) == 0 {
		t.Error("a document laid out again damages nothing")
	}
	if got := widget.SizeWithin(v, widget.Size{W: 200, H: 1 << 20}).H; got == before {
		t.Errorf("with its alternative text for the picture the view is still %d tall", got)
	}
}

// A document another view shows by now lands its pictures there: the view
// that showed it when they were asked for leaves them alone.
func TestAPictureLandsInTheViewThatShowsItsDocumentNow(t *testing.T) {
	h, other := posts(), posts()
	v, now := newView(t, h, 1), newView(t, other, 1)
	moved := prepareWith(t, pictureDoc, map[string][]byte{"cid:a": bluePicture()}, v.Viewport(200))
	show(v, moved, 200)
	frame(v)
	stale := <-h.posted
	show(v, prepare(t, `<body style="margin:0"><div style="height:50px;background:#f00"></div>`, v.Viewport(200)), 200)
	at := frame(v)
	show(now, moved, 200)
	(<-other.posted)()
	frame(now)
	land := <-other.posted
	widget.CollectDamage(v)
	widget.CollectDamage(now)
	stale()
	if rects, _ := widget.CollectDamage(v); len(rects) != 0 {
		t.Errorf("a picture of the document shown before damages %v", rects)
	}
	if got := at(30, 40); got != red {
		t.Errorf("the document shown draws %v", got)
	}
	land()
	if rects, _ := widget.CollectDamage(now); len(rects) == 0 {
		t.Error("the view that shows the document now is not damaged by its picture")
	}
	if got := frame(now)(30, 40); got != blue {
		t.Errorf("the view that shows the document now draws %v where its picture is", got)
	}
}
