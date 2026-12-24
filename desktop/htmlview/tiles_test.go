package htmlview

import (
	"bytes"
	"image/color"
	"slices"
	"strings"
	"testing"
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
	band := d.selectionBand()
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
	if got, want := tile.shown.RGBAAt(199, tileRows-1), darkTheme.Paper.rgba(); got != want {
		t.Errorf("below the text the last tile is %v, want the paper %v", got, want)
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
		tile, err := d.Tile(row)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := tile.RGBAAt(100, tileRows-1), (color.RGBA{R: 1, G: 200, B: 3, A: 0xff}); got != want {
			t.Errorf("tile %d ends in %v, want %v", row, got, want)
		}
	}
}
