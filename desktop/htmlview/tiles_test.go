package htmlview

import (
	"bytes"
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
	if err := d.Fit(Viewport{Width: 200, DPR: 1}); err != nil {
		t.Fatal(err)
	}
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
	if d.Tiles() != 0 || len(d.spare) != 0 || d.shift != nil {
		t.Errorf("dropped, the document holds %d tiles, %d spares and a shift buffer %v", d.Tiles(), len(d.spare), d.shift != nil)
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
