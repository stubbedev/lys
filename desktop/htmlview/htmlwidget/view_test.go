package htmlwidget

import (
	"context"
	"errors"
	"image"
	"image/color"
	"log"
	"strings"
	"testing"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/htmlview/htmlviewtest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/ui/widget"
)

var (
	red  = htmlviewtest.Red
	blue = htmlviewtest.Blue
)

// look is a light desktop's look.
var look = htmlview.Look{Paper: htmlview.RGB{R: 0xfa, G: 0xfa, B: 0xf8}, Ink: htmlview.RGB{R: 0x18, G: 0x18, B: 0x1c}, Link: htmlview.RGB{R: 0x10, G: 0x50, B: 0xd0}, TextPx: 14}

func prepare(t *testing.T, html string, at htmlview.Viewport) *htmlview.Document {
	t.Helper()
	return prepareWith(t, html, nil, at)
}

func prepareWith(t *testing.T, html string, pictures map[string][]byte, at htmlview.Viewport) *htmlview.Document {
	t.Helper()
	fonts := htmlview.NewFonts(htmlviewtest.Geist{}, func() htmlview.Families {
		return htmlview.Families{Sans: htmlviewtest.Family, Mono: htmlviewtest.Family}
	}, log.New(&logtest.Log{}, "", 0))
	mem := new(memory.Shared)
	d, err := htmlview.Prepare(context.Background(), htmlview.Source{HTML: []byte(html), Resources: pictures, Look: look}, htmlview.Host{Fonts: fonts, Memory: mem}, at)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	t.Cleanup(func() {
		if err := errors.Join(d.Close(), mem.Close()); err != nil {
			t.Error(err)
		}
	})
	return d
}

// host is what a view's application does for it: posted is what it was
// handed to run on its loop.
type host struct {
	links  []string
	posted chan func()
}

// posts is a host whose loop the test is.
func posts() *host { return &host{posted: make(chan func(), 16)} }

// arrange arranges p in r, lands what is made for its document until that is
// laid out width wide, and arranges it so.
func (h *host) arrange(p *Page, r render.Rect, width float64) {
	p.Arrange(r)
	for p.view.Document().Viewport().Width != width {
		(<-h.posted)()
	}
	p.Arrange(r)
}

func newView(t *testing.T, h *host, scale float64) *View {
	t.Helper()
	return New(Config{Scale: func() float64 { return scale }, OnLink: func(href string) { h.links = append(h.links, href) }, Invoke: func(fn func()) { h.posted <- fn }, Log: log.New(&logtest.Log{}, "", 0)})
}

func shown(t *testing.T, v *View, html string, width int) {
	t.Helper()
	v.Show(prepare(t, html, v.Viewport(width)))
	sz := widget.SizeWithin(v, widget.Size{W: width, H: 1 << 20})
	v.Arrange(render.Rect{W: width, H: sz.H})
}

const linkDoc = `<body style="margin:0;font:16px sans-serif"><a href="https://example.com/x" style="display:block;height:40px">example</a><p style="margin:0;height:40px">plain words here</p>`

func TestAClickOnALinkOpensItAndADragOrAClickBesideItDoesNot(t *testing.T) {
	h := &host{}
	v := newView(t, h, 1)
	shown(t, v, linkDoc, 300)
	click := func(from, to widget.Point) {
		v.HoverMove(from)
		v.PressAt(from)
		v.DragMove(to)
		v.PressEnd()
		v.ClickAt(to)
	}
	click(widget.Point{X: 20, Y: 10}, widget.Point{X: 20, Y: 10})
	if len(h.links) != 1 || h.links[0] != "https://example.com/x" {
		t.Fatalf("a click on the link opened %q", h.links)
	}
	if got := v.CursorName(); got != xcursor.ShapePointer {
		t.Errorf("over the link the cursor is %q, want pointer", got)
	}
	click(widget.Point{X: 20, Y: 50}, widget.Point{X: 20, Y: 50})
	click(widget.Point{X: 5, Y: 10}, widget.Point{X: 200, Y: 60})
	if len(h.links) != 1 {
		t.Errorf("a click beside the link or a drag from it opened %q", h.links[1:])
	}
}

func TestADragSelectsTheTextItCrosses(t *testing.T) {
	v := newView(t, &host{}, 1)
	shown(t, v, linkDoc, 300)
	if _, ok := v.SelectedText(); ok {
		t.Fatal("a fresh view has a selection")
	}
	v.PressAt(widget.Point{X: 1, Y: 50})
	v.DragMove(widget.Point{X: 290, Y: 50})
	v.PressEnd()
	if text, ok := v.SelectedText(); !ok || !strings.Contains(text, "plain words") {
		t.Errorf("the drag across the paragraph selected %q", text)
	}
}

// A document is laid out for the scale of the window before the view is drawn
// in it, and again only as that changes.
func TestADocumentIsLaidOutForTheScaleOfTheViewsWindow(t *testing.T) {
	h := posts()
	v := newView(t, h, 1.5)
	if got := v.Viewport(300).DPR; got != 1.5 {
		t.Errorf("in no window a document is for scale %v, want the desktop's 1.5", got)
	}
	for _, num := range []int{240, 180} {
		widget.SetDeviceScale(v, render.FractionalScale(num))
		want := htmlview.Viewport{Width: 200, DPR: 1.5 * float64(num) / 120}
		if got := v.Viewport(300); got != want {
			t.Errorf("in a window at scale %d/120 a document is for %+v, want %+v", num, got, want)
		}
		if v.Document() == nil {
			shown(t, v, linkDoc, 300)
		}
		v.Arrange(v.Bounds())
		for range 2 {
			if got := v.Document().Viewport(); got != want {
				t.Errorf("at scale %d/120 the document is at %+v, want %+v", num, got, want)
			}
			frame(v)
			if err := v.Document().Settle(t.Context(), image.Rect(0, 0, 1, 1)); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestAViewIsTheDocumentsHeightAtTheDesktopScale(t *testing.T) {
	html := `<body style="margin:0"><div style="height:300px"></div>`
	one, two := newView(t, &host{}, 1), newView(t, &host{}, 2)
	shown(t, one, html, 400)
	shown(t, two, html, 400)
	if got := one.Bounds().H; got != 300 {
		t.Errorf("at scale 1 the view is %d tall, want 300", got)
	}
	if got := two.Bounds().H; got != 600 {
		t.Errorf("at scale 2 the view is %d tall, want 600", got)
	}
	if got := two.Document().Viewport().Width; got != 200 {
		t.Errorf("at scale 2 a 400 px view lays the document out %v wide, want 200", got)
	}
}

func TestAViewPaintsWhatItsClipReaches(t *testing.T) {
	v := newView(t, &host{}, 1)
	shown(t, v, `<body style="margin:0"><div style="height:30px;background:#f00"></div><div style="height:30px;background:#00f"></div>`, 50)
	buf := make([]byte, render.Stride(50)*60)
	v.Paint(render.New(buf, render.Stride(50), 50, 60))
	at := func(y int) color.RGBA {
		i := y*render.Stride(50) + 10*4
		return color.RGBA{R: buf[i+2], G: buf[i+1], B: buf[i], A: buf[i+3]}
	}
	if at(10) != red || at(40) != blue {
		t.Errorf("the canvas reads %v at row 10 and %v at row 40, want red then blue", at(10), at(40))
	}
}

// A view given only its document's height paints nothing below it: the
// last tile's paper past the document's end stays inside the view.
func TestAViewPaintsNoPaperPastItsBounds(t *testing.T) {
	v := newView(t, &host{}, 1)
	shown(t, v, `<body style="margin:0"><div style="height:30px;background:#f00"></div>`, 50)
	if got := v.Bounds().H; got != 30 {
		t.Fatalf("the view is %d tall, want its document's 30", got)
	}
	const rows = 200
	buf := make([]byte, render.Stride(50)*rows)
	v.Paint(render.New(buf, render.Stride(50), 50, rows))
	at := func(y int) color.RGBA {
		i := y*render.Stride(50) + 10*4
		return color.RGBA{R: buf[i+2], G: buf[i+1], B: buf[i], A: buf[i+3]}
	}
	if at(10) != red {
		t.Errorf("inside the red box the canvas reads %v", at(10))
	}
	for _, y := range []int{30, 100, rows - 1} {
		if got := at(y); got != (color.RGBA{}) {
			t.Errorf("below the view, row %d reads %v, want nothing painted", y, got)
		}
	}
}

func TestAViewLetsGoOfTheTilesOfTheDocumentItShowedBefore(t *testing.T) {
	v := newView(t, &host{}, 1)
	shown(t, v, `<body style="margin:0"><div style="height:30px;background:#f00"></div>`, 50)
	first := v.Document()
	v.Paint(render.New(make([]byte, render.Stride(50)*30), render.Stride(50), 50, 30))
	if first.Tiles() == 0 {
		t.Fatal("painting drew no tile")
	}
	v.Show(first)
	if first.Tiles() == 0 {
		t.Error("showing the same document again dropped its tiles")
	}
	shown(t, v, `<p>next`, 50)
	if got := first.Tiles(); got != 0 {
		t.Errorf("the document shown before keeps %d tiles", got)
	}
}

func TestAPointInAZoomedDocumentFindsWhatIsDrawnThere(t *testing.T) {
	h := &host{}
	v := newView(t, h, 1)
	shown(t, v, htmlviewtest.Wide, 200)
	v.PressAt(widget.Point{X: 190, Y: 30})
	v.PressEnd()
	v.ClickAt(widget.Point{X: 190, Y: 30})
	v.PressAt(widget.Point{X: 100, Y: 30})
	v.PressEnd()
	v.ClickAt(widget.Point{X: 100, Y: 30})
	if len(h.links) != 1 || h.links[0] != "https://example.com/far" {
		t.Errorf("clicks on the drawn link and beside it opened %q, want the link once", h.links)
	}
}

// A message laid out for a width while another took its place in the view is
// not shown.
func TestALayoutOfTheMessageShownBeforeIsNotShown(t *testing.T) {
	h := posts()
	v := newView(t, h, 1)
	shown(t, v, `<body style="margin:0"><div style="height:30px;background:#f00"></div>`, 300)
	v.Arrange(render.Rect{W: 200, H: 30})
	late := <-h.posted
	shown(t, v, `<body style="margin:0"><div style="height:30px;background:#00f"></div>`, 200)
	widget.CollectDamage(v)
	late()
	if rects, _ := widget.CollectDamage(v); len(rects) != 0 {
		t.Errorf("the message shown before damages %v", rects)
	}
	if got := frame(v)(150, 10); got != blue {
		t.Errorf("the view draws %v, want the message shown last", got)
	}
}

// Until a layout for a wider view lands, the message's paper is beside it.
func TestAWiderViewHasTheDocumentsPaperBesideItUntilItsLayoutLands(t *testing.T) {
	h := posts()
	v := newView(t, h, 1)
	shown(t, v, `<body style="margin:0"><div style="height:30px;background:#f00"></div>`, 200)
	paper := color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff} // a document with colours of its own is on white
	v.Arrange(render.Rect{W: 300, H: 30})
	if at := frame(v); at(150, 10) != red || at(250, 10) != paper {
		t.Errorf("before it lands the view draws %v and beside it %v, want red and its paper", at(150, 10), at(250, 10))
	}
	(<-h.posted)()
	if at := frame(v); at(250, 10) != red {
		t.Errorf("landed, the view draws %v at its right, want red", at(250, 10))
	}
}
