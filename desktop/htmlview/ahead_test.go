package htmlview

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/urischeme"
)

// aheadView is how many device rows of a document the tests show at once, and
// aheadStep how many they scroll by.
const aheadView, aheadStep = 800, 40

// viewAt draws the view of d that begins at device row y, and gives the tiles
// it had to draw for that.
func viewAt(t *testing.T, d *Document, y int) []place {
	t.Helper()
	had := map[place]bool{}
	for p := range d.tiles {
		had[p] = true
	}
	if d.ahead != nil {
		had[d.ahead.at] = true
	}
	var drew []place
	part := image.Rect(0, y, d.DeviceWidth(), y+aheadView)
	if err := d.Draw(part, noFill, func(_ image.Image, at image.Point) {
		if p := d.placeOf(at); !had[p] {
			drew = append(drew, p)
		}
	}); err != nil {
		t.Fatal(err)
	}
	return drew
}

// drawnAhead waits for the tile being drawn ahead.
func drawnAhead(d *Document) {
	if d.ahead != nil {
		<-d.ahead.done
	}
}

func tallDocument(t *testing.T, at Viewport) *Document {
	t.Helper()
	return prepare(t, `<body style="margin:0">`+strings.Repeat(paragraph+`<p><a href="https://example.org/">a link</a></p>`, 60), nil, at)
}

func TestASteadyScrollDrawsNoTileInAFrame(t *testing.T) {
	for name, at := range map[string]Viewport{"as wide as its view": {Width: 300, DPR: 1}, "wider than its view": {Width: 300, DPR: 1, LeastZoom: 1}} {
		t.Run(name, func(t *testing.T) {
			d := tallDocument(t, at)
			if at.LeastZoom > 0 {
				d = prepare(t, `<table width="700"><tr><td>`+strings.Repeat(paragraph, 300)+`</table>`, nil, at)
				if d.DeviceWidth() < 2*300 {
					t.Fatalf("the document is %d px wide, want it over several tiles", d.DeviceWidth())
				}
			}
			end := d.deviceHeight() - aheadView
			if end < 4*tileRows {
				t.Fatalf("the document is %d px tall, want it over five tiles", d.deviceHeight())
			}
			viewAt(t, d, 0)
			for y := 0; y <= end; y += aheadStep {
				drawnAhead(d)
				if drew := viewAt(t, d, y); len(drew) != 0 {
					t.Fatalf("scrolled down to %d a frame draws the tiles %v", y, drew)
				}
			}
			// The first frame on the way back is the one that tells of it.
			for y := end; y >= 0; y -= aheadStep {
				drawnAhead(d)
				if drew := viewAt(t, d, y); len(drew) != 0 {
					t.Fatalf("scrolled up to %d a frame draws the tiles %v", y, drew)
				}
			}
		})
	}
}

func TestNoTileIsDrawnBesideADocument(t *testing.T) {
	short := prepare(t, paragraph, nil, Viewport{Width: 300, DPR: 1})
	viewAt(t, short, 0)
	if short.ahead != nil || short.Tiles() != 1 {
		t.Errorf("a document in one tile has %d, and one drawn ahead: %v", short.Tiles(), short.ahead != nil)
	}
	d := tallDocument(t, Viewport{Width: 300, DPR: 1})
	last := (d.deviceHeight() - 1) / tileRows
	viewAt(t, d, last*tileRows)
	if d.ahead != nil {
		t.Errorf("below the last tile, %d, the tile %v is drawn", last, d.ahead.at)
	}
	viewAt(t, d, 2*tileRows)
	drawnAhead(d)
	viewAt(t, d, 0)
	if d.ahead != nil {
		t.Errorf("above the first tile the tile %v is drawn", d.ahead.at)
	}
}

// Whatever changes what the document shows while a tile is drawn ahead, or
// before that is in view, the tile shows it.
func TestATileDrawnAheadShowsTheDocumentAsItIsWhenItIsSeen(t *testing.T) {
	at := Viewport{Width: 300, DPR: 1}
	// The pictures are in the second tile, one still to come, and links read
	// others as they change.
	html := `<style>a:hover{background:url(cid:hover)}a:active{background:url(cid:active)}</style><body style="margin:0"><details><summary>more</summary>` + paragraph + `</details>` +
		strings.Repeat(paragraph+`<p><a href="https://example.org/">a link</a></p>`, 12) + `<img src="cid:p" width="40" height="40"><img src="cid:late" width="40" height="40">` + strings.Repeat(paragraph, 60)
	pictures := map[string][]byte{}
	for _, name := range []string{"hover", "active", "p"} {
		pictures[urischeme.CID+name] = pngOf(t, color.NRGBA{G: 200, A: 0xff})
	}
	opened := func(t *testing.T) *Document {
		d, err := Prepare(context.Background(), Source{HTML: []byte(html), Resources: pictures, ToCome: []string{urischeme.CID + "late"}, Look: darkTheme}, testHost(t), at)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := d.Close(); err != nil {
				t.Error(err)
			}
		})
		return d
	}
	link := func(d *Document) (x, y float64) {
		xs, ys := linkPoints(t, d)
		return xs[0], ys[0]
	}
	for name, change := range map[string]func(d *Document) error{
		"nothing":     func(*Document) error { return nil },
		"a selection": (*Document).SelectAll,
		"a drag": func(d *Document) error {
			return errors.Join(d.Press(1, 5, 1, false), d.Drag(200, 1900), d.Release(200, 1900))
		},
		"a hover": func(d *Document) error { _, _, err := d.Hover(link(d)); return err },
		"a focus": func(d *Document) error { _, err := d.FocusPrevLink(); return err },
		"selection colour": func(d *Document) error {
			err := errors.Join(d.SelectAll(), d.Drop())
			viewAt(t, d, 0)
			drawnAhead(d)
			return errors.Join(err, d.SetSelectionColors(0xff00ff00, 0))
		},
		"a press on a link": func(d *Document) error {
			x, y := link(d)
			return errors.Join(d.Press(x, y, 1, false), d.Release(x, y))
		},
		"a press on a summary": func(d *Document) error {
			if _, err := d.Activate(5, 5); err != nil || d.reflow == nil {
				return fmt.Errorf("a press on the summary has nothing laid out: %w", err)
			}
			return nil
		},
		"a picture that comes": func(d *Document) error {
			return d.Supply(map[string][]byte{urischeme.CID + "late": pngOf(t, color.NRGBA{B: 200, A: 0xff})})
		},
		"its own colours": func(d *Document) error { d.ReadAs(Reading{AsWritten: true}); return nil },
		"another scale":   func(d *Document) error { return d.Fit(Viewport{Width: 300, DPR: 1.5}) },
		"another width":   func(d *Document) error { return d.Fit(Viewport{Width: 260, DPR: 1}) },
		"a drop":          (*Document).Drop,
		"a jump":          func(d *Document) error { viewAt(t, d, 3*tileRows); return nil },
	} {
		for when, wait := range map[string]func(*Document){"while it is drawn": func(*Document) {}, "once it is drawn": drawnAhead} {
			t.Run(name+" "+when, func(t *testing.T) {
				want, got := opened(t), opened(t)
				viewAt(t, got, 0)
				if got.ahead == nil {
					t.Fatal("no tile is drawn ahead")
				}
				wait(got)
				if err := errors.Join(change(got), change(want)); err != nil {
					t.Fatal(err)
				}
				for _, d := range []*Document{want, got} {
					settle(t, d, 0, d.deviceHeight())
				}
				if err := want.Drop(); err != nil {
					t.Fatal(err)
				}
				settle(t, want, 0, want.deviceHeight())
				if !slices.Equal(whole(t, got).Pix, whole(t, want).Pix) {
					t.Error("the document is drawn otherwise than one that drew every tile since")
				}
			})
		}
	}
}

func TestThePicturesOfATileDrawnAheadDecodeBeforeItIsSeen(t *testing.T) {
	green := color.NRGBA{G: 200, A: 0xff}
	d := prepare(t, `<body style="margin:0"><div style="height:1200px"></div><img src="cid:p" width="40" height="40">`, map[string][]byte{"cid:p": pngOf(t, green)}, Viewport{Width: 300, DPR: 1})
	viewAt(t, d, 0)
	for d.pictures.held == 0 {
		<-d.news.ready
		if _, err := d.Land(); err != nil {
			t.Fatal(err)
		}
	}
	if drew := viewAt(t, d, 900); len(drew) != 0 {
		t.Errorf("the frame that shows the picture draws the tiles %v", drew)
	}
	if got := pixel(t, d, 5, 1205); got.G != green.G || got.R != green.R {
		t.Errorf("the picture shows as %v", got)
	}
}

func TestATileThatPanicsAheadIsDrawnByTheFrameThatShowsIt(t *testing.T) {
	at := Viewport{Width: 300, DPR: 1}
	want, got := tallDocument(t, at), tallDocument(t, at)
	got.spare = []*tile{{pix: &image.NRGBA{Rect: image.Rect(0, 0, 300, tileRows)}}}
	if err := got.start(place{row: 1}); err != nil {
		t.Fatal(err)
	}
	drawnAhead(got)
	if !errors.Is(got.ahead.err, ErrPanicked) {
		t.Fatalf("drawing into no pixels gives %v, want ErrPanicked", got.ahead.err)
	}
	if err := got.halt(); err != nil || got.Tiles() != 0 {
		t.Fatalf("halted, the document has %d tiles and gives %v", got.Tiles(), err)
	}
	got.spare = nil
	if !slices.Equal(whole(t, got).Pix, whole(t, want).Pix) {
		t.Error("the frame does not draw the tile that failed")
	}
}
