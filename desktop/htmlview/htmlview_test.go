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

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/htmlview/htmlviewtest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/render"
)

func geistDesktop() Families { return Families{Sans: htmlviewtest.Family, Mono: htmlviewtest.Family} }

// darkTheme is a dark desktop's look.
var darkTheme = Look{Paper: RGB{R: 0x20, G: 0x22, B: 0x26}, Ink: RGB{R: 0xe0, G: 0xe2, B: 0xe6}, Link: RGB{R: 0x70, G: 0xa0, B: 0xff}, Dark: true, TextPx: 14}

// lightTheme is a light desktop's look.
var lightTheme = Look{Paper: RGB{R: 0xfa, G: 0xfa, B: 0xf8}, Ink: RGB{R: 0x18, G: 0x18, B: 0x1c}, Link: RGB{R: 0x10, G: 0x50, B: 0xd0}, TextPx: 14}

func testHost(tb testing.TB) Host {
	tb.Helper()
	mem := new(memory.Shared)
	tb.Cleanup(func() {
		if err := mem.Close(); err != nil {
			tb.Error(err)
		}
	})
	return Host{Fonts: NewFonts(htmlviewtest.Geist{}, geistDesktop, log.New(&logtest.Log{}, "", 0)), Memory: mem}
}

// noFill takes what a document has filled of a part it is drawn in.
func noFill(image.Rectangle, render.Color) {}

func prepare(t *testing.T, html string, resources map[string][]byte, at Viewport) *Document {
	t.Helper()
	d, err := Prepare(context.Background(), Source{HTML: []byte(html), Resources: resources, Look: darkTheme}, testHost(t), at)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	})
	return d
}

// pixel is the pixel of the document once the pictures beside it are drawn.
func pixel(t *testing.T, d *Document, x, y int) color.RGBA {
	t.Helper()
	settle(t, d, y, y+1)
	return shown(t, d, image.Rect(x, y, x+1, y+1)).RGBAAt(x, y)
}

// shown is what a view shows of part of the document.
func shown(t *testing.T, d *Document, part image.Rectangle) *image.RGBA {
	t.Helper()
	img := image.NewRGBA(part)
	if err := d.DrawInto(img); err != nil {
		t.Fatal(err)
	}
	return img
}

func settle(t *testing.T, d *Document, from, to int) {
	t.Helper()
	if err := d.Settle(context.Background(), image.Rect(0, from, d.DeviceWidth(), to)); err != nil {
		t.Fatal(err)
	}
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
	red  = htmlviewtest.Red
	blue = htmlviewtest.Blue
)

const paragraph = `<p style="margin:0;font:16px sans-serif">The quick brown fox jumps over the lazy dog, again and again, until the line has to wrap.</p>`

func TestADocumentIsAsTallAsItsContentAndReflowsNarrower(t *testing.T) {
	d := prepare(t, `<body style="margin:0">`+strings.Repeat(paragraph, 4), nil, Viewport{Width: 800, DPR: 1})
	wide := d.Height()
	if wide <= 0 {
		t.Fatalf("height %v", wide)
	}
	refit(t, d, Viewport{Width: 200, DPR: 1})
	if d.Height() <= wide {
		t.Errorf("at 200 px the document is %v tall, at 800 px %v: it did not reflow", d.Height(), wide)
	}
}

func TestADocumentReadsAsUTF8WhateverItsMetaSays(t *testing.T) {
	for _, html := range []string{`<p>Café`, `<meta charset="windows-1252"><p>Café`} {
		d := prepare(t, html, nil, Viewport{Width: 400, DPR: 1})
		if err := d.Press(0, 0, 1, false); err != nil {
			t.Fatal(err)
		}
		if err := d.Drag(390, 30); err != nil {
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
		if _, err := Prepare(context.Background(), Source{Look: darkTheme}, testHost(t), at); !errors.Is(err, ErrViewport) {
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

func TestDrawingRowsDrawsTheTilesTheyLieInAtTheirTopsAndDropLetsThemGo(t *testing.T) {
	d := prepare(t, `<body style="margin:0"><div style="height:3000px;background:#f00"></div>`, nil, Viewport{Width: 50, DPR: 1})
	var tops []int
	if err := d.Draw(image.Rect(0, tileRows-10, 50, tileRows+10), noFill, func(tile image.Image, at image.Point) {
		tops = append(tops, at.Y)
		if got := color.RGBAModel.Convert(tile.At(5, 5)); got != red {
			t.Errorf("the tile at %v reads %v, want red", at, got)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if len(tops) != 2 || tops[0] != 0 || tops[1] != tileRows {
		t.Errorf("rows across the first tile's end drew tiles at %v, want 0 and %d", tops, tileRows)
	}
	if got := d.Tiles(); got != 2 {
		t.Errorf("%d tiles are held, want the 2 drawn", got)
	}
	if err := d.Drop(); err != nil {
		t.Fatal(err)
	}
	if got := d.Tiles(); got != 0 {
		t.Errorf("dropped, %d tiles are held", got)
	}
}
