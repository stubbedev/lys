package htmlview

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/onerender"
	"github.com/stubbedev/lys/lib/third_party/onerender/raster"
)

func TestARestyledDocumentDrawsIntoTheTilesItHadAndDropLetsThemGo(t *testing.T) {
	d := prepare(t, `<body style="margin:0">`+paragraph, nil, Viewport{Width: 300, DPR: 1})
	first, err := d.tile(place{})
	if err != nil {
		t.Fatal(err)
	}
	version := first.shown.Version
	if err := d.relayOut(); err != nil {
		t.Fatal(err)
	}
	again, err := d.tile(place{})
	if err != nil {
		t.Fatal(err)
	}
	if again != first || again.shown.Version <= version || !again.shown.Dirty.Eq(again.pix.Rect) {
		t.Errorf("laid out again, tile 0 is %p version %d dirty %v; want the tile it had, %p, at a later version, dirty whole", again, again.shown.Version, again.shown.Dirty, first)
	}
	refit(t, d, Viewport{Width: 200, DPR: 1})
	narrow, err := d.tile(place{})
	if err != nil {
		t.Fatal(err)
	}
	if narrow == first || narrow.pix.Rect.Dx() != 200 {
		t.Errorf("fitted narrower, tile 0 is %d px wide, the old tile reused %v", narrow.pix.Rect.Dx(), narrow == first)
	}
	if err := d.Drop(); err != nil {
		t.Fatal(err)
	}
	if d.Tiles() != 0 || len(d.spare) != 0 {
		t.Errorf("dropped, the document holds %d tiles and %d spares", d.Tiles(), len(d.spare))
	}
}

func TestARedrawVersionsOnlyTheRowsItDrew(t *testing.T) {
	d := prepare(t, `<body style="margin:0">`+paragraph+paragraph, nil, Viewport{Width: 300, DPR: 1})
	tile, err := d.tile(place{})
	if err != nil {
		t.Fatal(err)
	}
	version := tile.shown.Version
	if err := d.Press(1, 5, 1, false); err != nil {
		t.Fatal(err)
	}
	if err := d.Drag(100, 5); err != nil {
		t.Fatal(err)
	}
	band := d.bandOf(d.selected())
	if tile.shown.Version == version || tile.shown.DirtySince != tile.shown.Version-1 || !band.In(tile.shown.Dirty) || tile.shown.Dirty.Dy() >= tileRows {
		t.Errorf("a selection redrawn in rows %v left the tile at version %d since %d dirty %v", band, tile.shown.Version, tile.shown.DirtySince, tile.shown.Dirty)
	}
}

func TestTheLastTileOfATallDocumentLiesOnItsPaperAndRedrawsTheSame(t *testing.T) {
	d := prepare(t, `<body style="margin:0;color:#222">`+strings.Repeat(paragraph, 40), nil, Viewport{Width: 200, DPR: 1})
	last := (int(d.Height()) - 1) / tileRows
	if last == 0 || int(d.Height())%tileRows == 0 {
		t.Fatalf("the document is %v tall, want it to end inside a tile after the first", d.Height())
	}
	tile, err := d.tile(place{row: last})
	if err != nil {
		t.Fatal(err)
	}
	for i := 3; i < len(tile.pix.Pix); i += 4 {
		if tile.pix.Pix[i] != 0xff {
			t.Fatalf("pixel %d of the last tile has alpha %d, want every one opaque", i/4, tile.pix.Pix[i])
		}
	}
	if got, want := pixel(t, d, 199, (last+1)*tileRows-1), darkTheme.Paper.rgba(); got != want {
		t.Errorf("below the text the document is %v, want the paper %v", got, want)
	}
	drawn := slices.Clone(tile.pix.Pix)
	if err := d.draw(place{row: last}, tile, tile.pix.Rect); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(tile.pix.Pix, drawn) {
		t.Error("the last tile drawn again differs from the first drawing")
	}
}

// What asks for the height of a view gets the same little one at every scale,
// however tall the tiles are in CSS px.
func TestAMessageAsTallAsTheViewIsAsTallAtEveryScale(t *testing.T) {
	const lines = `text<br>text`
	for name, html := range map[string]string{
		"a table":           `<table height="100%"><tr><td>` + lines + `</table>`,
		"a wrapper":         `<div style="min-height:100vh">` + lines + `</div>`,
		"a wrapper of dvh":  `<div style="min-height:100dvh">` + lines + `</div>`,
		"rules for heights": `<style>@media (max-height:101px){p{margin:0;height:100px}}</style><p>` + lines + `</p>`,
	} {
		for _, dpr := range []float64{1, 1.5, 2} {
			d := prepare(t, `<body style="margin:0">`+html, nil, Viewport{Width: 400, DPR: dpr})
			if d.Height() != viewHeight {
				t.Errorf("%s at scale %v makes the message %v px tall, want %d", name, dpr, d.Height(), viewHeight)
			}
		}
	}
}

// A message is shown whole: what would stay in place while a window scrolls
// is in it once, where it stands in the text.
func TestWhatAWindowHoldsInPlaceIsDrawnOnceInAMessageOfThreeTiles(t *testing.T) {
	pinned := color.RGBA{R: 1, G: 200, B: 3, A: 0xff}
	const box = `width:50px;height:20px;background:rgb(1,200,3)`
	tall := strings.Repeat(`<p style="margin:0;height:100px">text</p>`, 15)
	for name, html := range map[string]string{
		"a fixed box":           tall + `<div style="position:fixed;top:0;left:0;` + box + `"></div>` + tall,
		"a fixed box below":     tall + `<div style="position:fixed;bottom:0;right:0;` + box + `"></div>` + tall,
		"a sticky box":          `<div style="height:1500px"></div><div style="position:sticky;top:0;` + box + `"></div>` + tall,
		"a sticky footer":       `<div style="height:1500px"></div><div style="position:sticky;bottom:0;` + box + `"></div>` + tall,
		"a box in a fixed one":  tall + `<div style="position:fixed;top:0;height:20px"><div style="position:absolute;top:0;` + box + `"></div></div>` + tall,
		"a generated fixed box": `<style>#x::before{content:"";display:block;position:fixed;` + box + `}</style>` + tall + `<div id="x"></div>` + tall,
	} {
		t.Run(name, func(t *testing.T) {
			d := prepare(t, `<body style="margin:0">`+html, nil, Viewport{Width: 200, DPR: 1})
			if rows := int(d.Height()+tileRows-1) / tileRows; rows != 3 {
				t.Fatalf("the message is %v px tall, want it in three tiles", d.Height())
			}
			img := whole(t, d)
			first, n := -1, 0
			for y := range img.Rect.Dy() {
				for x := range img.Rect.Dx() {
					if img.RGBAAt(x, y) == pinned {
						if first < 0 {
							first = y
						}
						n++
					}
				}
			}
			if first != 1500 || n != 50*20 {
				t.Errorf("the box is drawn from row %d on in %d pixels, want once at row 1500 in %d", first, n, 50*20)
			}
		})
	}
}

// The background of a message's body fills a view taller than the message.
func TestTheBodysBackgroundReachesBelowTheMessage(t *testing.T) {
	d := prepare(t, `<body style="margin:0;background:rgb(1,200,3)"><div style="height:1100px"></div>`, nil, Viewport{Width: 200, DPR: 1})
	for row := range 3 {
		at := (row+1)*tileRows - 1
		if got, want := pixel(t, d, 100, at), (color.RGBA{R: 1, G: 200, B: 3, A: 0xff}); got != want {
			t.Errorf("row %d is %v, want %v", at, got, want)
		}
	}
}

func TestAShortMessageHoldsNoPixelsBelowItsEnd(t *testing.T) {
	for name, body := range map[string]string{"plain": `<body>`, "coloured": `<body style="background:#123456">`} {
		host := testHost(t)
		d, err := Prepare(context.Background(), Source{HTML: []byte(body + paragraph), Look: darkTheme}, host, Viewport{Width: 700, DPR: 2})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := d.Close(); err != nil {
				t.Error(err)
			}
		})
		if d.deviceHeight() > tileRows/4 {
			t.Fatalf("the %s message is %d rows tall, want it short", name, d.deviceHeight())
		}
		shown(t, d, image.Rect(0, 0, d.DeviceWidth(), 3*tileRows))
		row := 4 * d.DeviceWidth()
		if got := host.Memory.Stats().Bytes; got >= row*(d.deviceHeight()+1) {
			t.Errorf("the %s message of %d rows holds %d bytes of pixels, want %d a row", name, d.deviceHeight(), got, row)
		}
		if got := d.Tiles(); got != 1 || d.ahead != nil {
			t.Errorf("a view taller than the %s message has it in %d tiles, want 1", name, got)
		}
	}
}

// samePixels holds d, and what a view shows below it, against its page painted
// in one piece.
func samePixels(t *testing.T, name string, d *Document) {
	t.Helper()
	const below = 300
	got := shown(t, d, image.Rect(0, 0, d.DeviceWidth(), d.deviceHeight()+below))
	want := image.NewNRGBA(got.Rect)
	px := d.laid.DPR
	part := onerender.Rect{W: float64(want.Rect.Dx()) / px, H: float64(want.Rect.Dy()) / px}
	if err := d.page.Paint(&d.list, onerender.PaintOptions{Part: part, DevicePixelRatio: px}); err != nil {
		t.Fatal(err)
	}
	if err := raster.DrawRegion(want, want.Rect, &d.list, d.rasterOptions()); err != nil {
		t.Fatal(err)
	}
	for i := range want.Pix {
		if got.Pix[i] != want.Pix[i] {
			t.Errorf("%s: the row %d of %d is %v, painted whole it is %v", name, i/want.Stride, d.deviceHeight(), got.Pix[i&^3:(i|3)+1], want.Pix[i&^3:(i|3)+1])
			return
		}
	}
}

// The rows below a document's last tile are filled and not drawn, which shows
// nowhere.
func TestBelowItsEndADocumentIsAsItsPageIsPainted(t *testing.T) {
	for name, html := range map[string]string{
		"text":                      paragraph,
		"a coloured body":           `<body style="background:#123456">` + paragraph,
		"a line on a body":          `<body style="background:#654321">text`,
		"a line on two colours":     `<html style="background:#123456"><body style="background:#654321">text`,
		"a line in a table":         `<style>html{display:table;border-collapse:collapse;border:9px solid red;height:150px}</style>text`,
		"a coloured root":           `<html style="background:#123456"><body style="background:#654321">` + paragraph,
		"a translucent body":        `<body style="background:rgba(45,210,59,.08)">` + paragraph,
		"a gradient":                `<body style="background:linear-gradient(red,blue)">` + paragraph,
		"a gradient over a colour":  `<body style="background:#123456 linear-gradient(90deg,red,transparent)">` + paragraph,
		"a faded root":              `<html style="opacity:.5;background:#ff0000">` + paragraph,
		"a coloured body in a root": `<html style="opacity:.5"><body style="background:#ff0000">` + paragraph,
		"a shadow":                  paragraph + `<div style="height:20px;background:#0f0;box-shadow:0 60px 20px red"></div>`,
		"an outline":                paragraph + `<div style="height:20px;outline:40px solid red"></div>`,
		"a box moved down":          paragraph + `<div style="height:20px;background:red;transform:translateY(200px)"></div>`,
		"a box laid lower":          paragraph + `<div style="height:20px;background:red;position:relative;top:120px"></div>`,
		"what overflows":            `<div style="height:20px"><div style="height:150px;background:red"></div></div>`,
		"nothing":                   ``,
		"a border on the root":      `<style>html{height:150px;border-bottom:9px solid red}</style>` + paragraph,
		"an outline on the root":    `<style>html{height:150px;outline:4px solid red}</style>` + paragraph,
		"a shadow in the root":      `<style>html{height:150px;box-shadow:inset 0 0 9px red}</style>` + paragraph,
		"a border on the body":      `<body style="border-bottom:9px solid red">` + paragraph,
		"a body on another root":    `<html style="background:#123456"><body style="background:#654321;height:120px">` + paragraph,
		"a body moved down":         `<body style="background:#123456;transform:translateY(90px)">` + paragraph,
		"columns on the root":       `<style>html{height:150px;columns:2;column-rule:3px solid red}</style>` + paragraph,
	} {
		for _, dpr := range []float64{1, 1.5} {
			d := prepare(t, html, nil, Viewport{Width: 200, DPR: dpr})
			samePixels(t, fmt.Sprintf("%s at scale %v", name, dpr), d)
		}
	}
}

func TestTheLastTileGrowsWithWhatAPointerMakesTheDocumentPaint(t *testing.T) {
	d := prepare(t, `<style>a:hover{box-shadow:0 90px 0 red}</style><body style="margin:0">`+paragraph+`<a href="https://example.com/">a link</a>`, nil, Viewport{Width: 200, DPR: 1})
	samePixels(t, "before", d)
	before := d.tiles[place{}].pix.Rect.Dy()
	for _, at := range []float64{d.Height() - 9, 5} {
		if _, _, err := d.Hover(5, at); err != nil {
			t.Fatal(err)
		}
		samePixels(t, fmt.Sprintf("the pointer at %v", at), d)
		if grown := d.tiles[place{}].pix.Rect.Dy() > before; grown != (at > 5) {
			t.Errorf("with the pointer at %v the tile holds %d rows, before it %d", at, d.tiles[place{}].pix.Rect.Dy(), before)
		}
	}
}
