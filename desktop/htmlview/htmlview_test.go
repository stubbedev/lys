package htmlview

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"log"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/fontfiles"
	"github.com/stubbedev/lys/ui/widget"
	"recursiveai.org/go/onerender"
)

const family = "Geist"

type geist struct{}

func (geist) Family(name string) ([][]byte, error) {
	if name != family {
		return nil, nil
	}
	return fontfiles.Installed{}.Family(name)
}

func (geist) Fallback(rune) ([]byte, error) { return nil, nil }

func (geist) Generic(string) (string, error) { return family, nil }

func geistDesktop() Families { return Families{Sans: family, Mono: family} }

// darkTheme is a dark desktop's look.
var darkTheme = Look{Paper: RGB{R: 0x20, G: 0x22, B: 0x26}, Ink: RGB{R: 0xe0, G: 0xe2, B: 0xe6}, Link: RGB{R: 0x70, G: 0xa0, B: 0xff}, Dark: true, TextPx: 14}

// lightTheme is a light desktop's look.
var lightTheme = Look{Paper: RGB{R: 0xfa, G: 0xfa, B: 0xf8}, Ink: RGB{R: 0x18, G: 0x18, B: 0x1c}, Link: RGB{R: 0x10, G: 0x50, B: 0xd0}, TextPx: 14}

func testFonts(t *testing.T) *Fonts {
	t.Helper()
	return NewFonts(geist{}, geistDesktop, log.New(&logtest.Log{}, "", 0))
}

func prepare(t *testing.T, html string, resources map[string][]byte, at Viewport) *Document {
	t.Helper()
	d, err := Prepare(context.Background(), Source{HTML: []byte(html), Resources: resources, Look: darkTheme}, testFonts(t), at)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	return d
}

func pixel(t *testing.T, d *Document, x, y int) color.RGBA {
	t.Helper()
	img, err := d.Tile(y / tileRows)
	if err != nil {
		t.Fatal(err)
	}
	return img.RGBAAt(x, y%tileRows)
}

func pngOf(t *testing.T, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

var (
	red  = color.RGBA{R: 0xff, A: 0xff}
	blue = color.RGBA{B: 0xff, A: 0xff}
)

const paragraph = `<p style="margin:0;font:16px sans-serif">The quick brown fox jumps over the lazy dog, again and again, until the line has to wrap.</p>`

func TestADocumentIsAsTallAsItsContentAndReflowsNarrower(t *testing.T) {
	d := prepare(t, `<body style="margin:0">`+strings.Repeat(paragraph, 4), nil, Viewport{Width: 800, DPR: 1})
	wide := d.Height()
	if wide <= 0 {
		t.Fatalf("height %v", wide)
	}
	if err := d.Fit(Viewport{Width: 200, DPR: 1}); err != nil {
		t.Fatal(err)
	}
	if d.Height() <= wide {
		t.Errorf("at 200 px the document is %v tall, at 800 px %v: it did not reflow", d.Height(), wide)
	}
}

func TestADocumentReadsAsUTF8WhateverItsMetaSays(t *testing.T) {
	for _, html := range []string{`<p>Café`, `<meta charset="windows-1252"><p>Café`} {
		d := prepare(t, html, nil, Viewport{Width: 400, DPR: 1})
		if err := d.Pointer(onerender.PointerDown, 0, 0); err != nil {
			t.Fatal(err)
		}
		if err := d.Pointer(onerender.PointerMove, 390, 30); err != nil {
			t.Fatal(err)
		}
		if text, _ := d.SelectedText(); !strings.Contains(text, "Café") {
			t.Errorf("%s reads %q, want Café", html, text)
		}
	}
}

func TestAShortDocumentEndsWithItsBodysMargin(t *testing.T) {
	d := prepare(t, `<div style="height:20px"></div>`, nil, Viewport{Width: 400, DPR: 1})
	if got, want := d.Height(), float64(20+2*bodyMarginPx); got != want {
		t.Errorf("a 20 px paragraph in the %d px body margin is %v tall, want %v", bodyMarginPx, got, want)
	}
	d = prepare(t, `<html style="height:100%"><body style="height:100%;margin:0"><div style="height:20px"></div>`, nil, Viewport{Width: 400, DPR: 1})
	if got := d.Height(); got != 20 {
		t.Errorf("a body stretched to the viewport makes the document %v tall, want its 20 px of content", got)
	}
}

func TestAViewportThatIsNotPositiveIsRefused(t *testing.T) {
	for _, at := range []Viewport{{Width: 0, DPR: 1}, {Width: 100, DPR: 0}, {Width: -1, DPR: 1}} {
		if _, err := Prepare(context.Background(), Source{Look: darkTheme}, testFonts(t), at); !errors.Is(err, ErrViewport) {
			t.Errorf("%+v: %v, want ErrViewport", at, err)
		}
	}
	d := prepare(t, "", nil, Viewport{Width: 100, DPR: 1})
	if err := d.Fit(Viewport{Width: 100, DPR: -2}); !errors.Is(err, ErrViewport) {
		t.Errorf("fitting to a negative ratio: %v, want ErrViewport", err)
	}
}

func TestADocumentIsDrawnOnItsPaperUnderItsOwnBackgrounds(t *testing.T) {
	d := prepare(t, `<body style="margin:0"><div style="height:20px;background:#f00"></div>`, nil, Viewport{Width: 100, DPR: 2})
	if got := pixel(t, d, 10, 10); got != red {
		t.Errorf("inside the red box %v, want red", got)
	}
	if got := pixel(t, d, 10, 60); got != (color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}) {
		t.Errorf("below it %v, want the white paper", got)
	}
}

func TestAPictureNamedByContentIDIsDrawnFromItsResource(t *testing.T) {
	html := `<body style="margin:0"><img src="cid:pic@example.com" style="display:block;width:20px;height:20px"><img src="cid:missing@example.com" style="display:block;width:20px;height:20px">`
	d := prepare(t, html, map[string][]byte{"cid:pic@example.com": pngOf(t, color.NRGBA{B: 0xff, A: 0xff})}, Viewport{Width: 100, DPR: 1})
	if got := pixel(t, d, 10, 10); got != blue {
		t.Errorf("the picture's pixel %v, want blue", got)
	}
	if got := pixel(t, d, 10, 30); got == blue {
		t.Error("a picture with no resource drew the other's pixels")
	}
}

func TestTheLastTileOfADocumentShowsItsEnd(t *testing.T) {
	html := `<body style="margin:0"><div style="height:1400px"></div><div style="height:50px;background:#f00"></div>`
	d := prepare(t, html, nil, Viewport{Width: 100, DPR: 1})
	if d.Height() != 1450 {
		t.Fatalf("height %v, want 1450", d.Height())
	}
	if got := pixel(t, d, 10, 1420); got != red {
		t.Errorf("the red box at row 1420 drew %v", got)
	}
	if got := pixel(t, d, 10, 1300); got == red {
		t.Error("the row above the red box drew red")
	}
	if got := pixel(t, d, 10, 1600); got == red {
		t.Error("past the document's end drew red, not the paper")
	}
}

type host struct {
	links []string
}

func newView(t *testing.T, h *host, scale float64) *View {
	t.Helper()
	return New(Config{Scale: func() float64 { return scale }, OnLink: func(href string) { h.links = append(h.links, href) }, Log: log.New(&logtest.Log{}, "", 0)})
}

func shown(t *testing.T, v *View, html string, width int) {
	t.Helper()
	v.Show(prepare(t, html, nil, v.Viewport(width)))
	sz := widget.SizeWithin(v, widget.Size{W: width, H: 1 << 20})
	v.Arrange(render.Rect{W: width, H: sz.H})
}

const linkDoc = `<body style="margin:0;font:16px sans-serif"><a href="https://example.com/x" style="display:block;height:40px">example</a><p style="margin:0;height:40px">plain words here</p>`

func TestAClickOnALinkOpensItAndADragOrAClickBesideItDoesNot(t *testing.T) {
	h := &host{}
	v := newView(t, h, 1)
	shown(t, v, linkDoc, 300)
	click := func(from, to widget.Point) {
		v.PressAt(from)
		v.DragMove(to)
		v.PressEnd()
		v.ClickAt(to)
	}
	click(widget.Point{X: 20, Y: 10}, widget.Point{X: 20, Y: 10})
	if len(h.links) != 1 || h.links[0] != "https://example.com/x" {
		t.Fatalf("a click on the link opened %q", h.links)
	}
	if got := v.CursorName(); got != "pointer" {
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
	if len(first.tiles) == 0 {
		t.Fatal("painting drew no tile")
	}
	v.Show(first)
	if len(first.tiles) == 0 {
		t.Error("showing the same document again dropped its tiles")
	}
	shown(t, v, `<p>next`, 50)
	if len(first.tiles) != 0 {
		t.Errorf("the document shown before keeps %d tiles", len(first.tiles))
	}
}
