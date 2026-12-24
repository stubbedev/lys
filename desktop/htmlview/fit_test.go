package htmlview

import (
	"errors"
	"image"
	"image/draw"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/onerender"
)

// reading is a view that pans sideways.
var reading = Viewport{Width: 700, DPR: 1, LeastZoom: ReadableZoom}

// boxOf is where the element of an id lies, in laid CSS px of a page not
// scrolled.
func boxOf(t *testing.T, d *Document, id string) onerender.Rect {
	t.Helper()
	d.look(place{})
	r, ok := d.page.BoundingClientRect(elementByID(t, d, id))
	if !ok {
		t.Fatalf("#%s has no box", id)
	}
	return r
}

func TestAPictureWiderThanTheViewIsFittedToItsLineInItsProportions(t *testing.T) {
	photo := map[string][]byte{"cid:0": sizedPNG(4032, 3024)}
	const line = 700 - 2*bodyMarginPx
	for name, c := range map[string]struct {
		html string
		w, h float64
	}{
		"of its own size":         {`<img id="p" src="cid:0">`, line, line * 3 / 4},
		"sized by its attributes": {`<img id="p" src="cid:0" width="2000" height="1000">`, line, line / 2},
		"sized by its style":      {`<img id="p" src="cid:0" style="width:2000px;height:1000px;max-width:none">`, line, line / 2},
		"a rule":                  {`<img id="p" src="cid:0" width="1336" height="2">`, line, 1},
		"with margins":            {`<img id="p" src="cid:0" style="margin:0 14px">`, line - 28, (line - 28) * 3 / 4},
		"in a padded cell": {
			`<table cellspacing="0" cellpadding="20"><tr><td><img id="p" src="cid:0" width="690" height="345"></td></tr></table>`,
			line - 40, (line - 40) / 2,
		},
		"in a newsletter": {
			`<table width="600" align="center" cellspacing="0" cellpadding="0"><tr><td><img id="p" src="cid:0"></td></tr></table>`,
			600, 450,
		},
	} {
		t.Run(name, func(t *testing.T) {
			d := prepare(t, `<p>text</p>`+c.html, photo, reading)
			if d.laid != d.at || d.Width() != reading.Width {
				t.Fatalf("laid out at %+v, %v wide, want the text at its size in %+v", d.laid, d.Width(), reading)
			}
			if got := boxOf(t, d, "p"); math.Abs(got.W-c.w) > 0.1 || math.Abs(got.H-c.h) > 0.1 {
				t.Errorf("the picture is %v by %v, want %v by %v", got.W, got.H, c.w, c.h)
			}
		})
	}
}

// A page written right to left overflows to the left, where no view
// scrolls to: it keeps nothing there.
func TestAPageWrittenRightToLeftKeepsNothingPastItsLeftEdge(t *testing.T) {
	photo := map[string][]byte{"cid:0": sizedPNG(4032, 3024)}
	for name, c := range map[string]struct {
		html string
		zoom float64
	}{
		"a photo":                       {`<body dir="rtl"><p>text</p><img id="x" src="cid:0">`, 1},
		"a photo in a block of its own": {`<p>text</p><div dir="rtl"><img id="x" src="cid:0"></div>`, 1},
		"a table":                       {`<body dir="rtl" style="margin:0"><table id="x" width="1400"><tr><td>text</td></tr></table>`, 0.5},
		"a table that fits":             {`<body dir="rtl" style="margin:0"><table id="x" width="600"><tr><td>text</td></tr></table>`, 1},
	} {
		t.Run(name, func(t *testing.T) {
			d := prepare(t, c.html, photo, reading)
			if d.zoom() != c.zoom || d.Width() != reading.Width {
				t.Errorf("shown at %v of its size, %v wide, want %v in the view", d.zoom(), d.Width(), c.zoom)
			}
			if got := boxOf(t, d, "x"); got.X < 0 {
				t.Errorf("its content starts at %v, left of the view", got.X)
			}
		})
	}
}

// Content set aside left of the page, as hidden previews are, is not read.
func TestContentPastTheLeftEdgeOfAPageWrittenLeftToRightIsLeftThere(t *testing.T) {
	d := prepare(t, `<div style="position:absolute;left:-9999px;width:500px">preview</div>`+paragraph, nil, reading)
	if d.laid != d.at {
		t.Errorf("laid out at %+v, want %+v", d.laid, d.at)
	}
}

func TestAPictureThatFitsKeepsItsSizeAndItsColumnBesideOneThatDoesNot(t *testing.T) {
	pictures := map[string][]byte{"cid:0": sizedPNG(4032, 3024), "cid:1": sizedPNG(200, 100)}
	const beside = `<table width="100%"><tr><td><img id="small" src="cid:1"></td><td width="100%">` + paragraph + `</td></tr></table>`
	for name, html := range map[string]string{"alone": beside, "under a photo": `<img src="cid:0">` + beside} {
		t.Run(name, func(t *testing.T) {
			d := prepare(t, html, pictures, reading)
			if got := boxOf(t, d, "small"); got.W != 200 || got.H != 100 {
				t.Errorf("the 200x100 picture is %v by %v", got.W, got.H)
			}
			if d.laid != d.at {
				t.Errorf("laid out at %+v, want %+v", d.laid, d.at)
			}
		})
	}
}

func TestAWidePictureInAColumnLeavesRoomForTheTextBesideItAndKeepsSome(t *testing.T) {
	for name, cell := range map[string]string{"a cell that takes all": `<td id="text" width="100%">`, "a plain cell": `<td id="text">`} {
		t.Run(name, func(t *testing.T) {
			d := prepare(t, `<table width="100%"><tr><td><img id="p" src="cid:0"></td>`+cell+strings.Repeat(paragraph, 3)+`</td></tr></table>`,
				map[string][]byte{"cid:0": sizedPNG(4032, 3024)}, reading)
			if d.laid != d.at {
				t.Errorf("laid out at %+v, want %+v", d.laid, d.at)
			}
			picture, text := boxOf(t, d, "p"), boxOf(t, d, "text")
			if least := reading.Width / 4; picture.W < least || text.W < least {
				t.Errorf("the picture is %v wide and the text beside it %v, want each at least %v", picture.W, text.W, least)
			}
		})
	}
}

func TestARowOfWidePicturesKeepsAQuarterOfTheViewForEach(t *testing.T) {
	d := prepare(t, `<body style="margin:0"><table cellspacing="0" cellpadding="0"><tr>`+strings.Repeat(`<td><img id="p" src="cid:0"></td>`, 5)+`</tr></table>`,
		map[string][]byte{"cid:0": sizedPNG(4000, 3000)}, reading)
	if got, want := boxOf(t, d, "p").W, reading.Width/4; got != want {
		t.Errorf("the first of five photos in a row is %v wide, want %v", got, want)
	}
	if want := reading.zoomed(5 * 175); d.laid != want {
		t.Errorf("the row is laid out at %+v, want it zoomed out whole, %+v", d.laid, want)
	}
}

func TestPicturesThatOverflowOnlyTogetherKeepTheirSizes(t *testing.T) {
	d := prepare(t, `<table cellspacing="0" cellpadding="0"><tr>`+strings.Repeat(`<td><img id="p" src="cid:0"></td>`, 4)+`</tr></table>`,
		map[string][]byte{"cid:0": sizedPNG(200, 100)}, reading)
	if got := boxOf(t, d, "p"); got.W != 200 || got.H != 100 {
		t.Errorf("a 200x100 picture in a row of four is %v by %v", got.W, got.H)
	}
	if want := reading.zoomed(4*200 + bodyMarginPx); d.laid != want {
		t.Errorf("the row is laid out at %+v, want it zoomed out whole, %+v", d.laid, want)
	}
}

// wideTable is a table width px wide whose last cell is a link in blue 100
// px wide.
func wideTable(width string) string {
	return `<body style="margin:0"><p id="text" style="margin:0;height:40px">text</p><table width="` + width + `" cellspacing="0" cellpadding="0"><tr><td><a id="first" href="https://example.com/near">first</a></td>` +
		`<td width="100"><a id="far" href="https://example.com/far" style="display:block;height:40px;width:100px;background:#00f">last</a></td></tr></table>`
}

func TestAWideLayoutIsDrawnNoSmallerThanTheLeastZoomAndReachesPastTheView(t *testing.T) {
	for width, want := range map[string]struct{ zoom, width float64 }{
		"700":  {1, 700},
		"875":  {0.8, 700},
		"1000": {0.7, 700},
		"1400": {0.7, 980},
		"4000": {0.7, 2800},
	} {
		t.Run(width, func(t *testing.T) {
			d := prepare(t, wideTable(width), nil, reading)
			if math.Abs(d.zoom()-want.zoom) > 1e-9 || math.Abs(d.Width()-want.width) > 1e-9 {
				t.Errorf("a table %s px wide shows at %v of its size, %v wide, want %v and %v", width, d.zoom(), d.Width(), want.zoom, want.width)
			}
			if got := boxOf(t, d, "text"); math.Abs(got.W*d.zoom()-reading.Width) > 1e-9 {
				t.Errorf("the paragraph over the table is %v of the view's px wide, want the view's width", got.W*d.zoom())
			}
			x, y := d.Width()-10, 50*d.zoom()
			if href, _ := d.Link(x, y); href != "https://example.com/far" {
				t.Errorf("at the table's right end the link is %q", href)
			}
			if href, _ := d.Link(d.Width()-110*d.zoom(), y); href == "https://example.com/far" {
				t.Error("left of the last cell is its link")
			}
			if got := whole(t, d).RGBAAt(int(x), int(y)); got != blue {
				t.Errorf("at the table's right end the document draws %v, want blue", got)
			}
		})
	}
	d := prepare(t, wideTable("1400"), nil, Viewport{Width: 700, DPR: 1})
	if d.zoom() != 0.5 || d.Width() != 700 {
		t.Errorf("in a view that pans nowhere the table shows at %v of its size, %v wide, want it whole", d.zoom(), d.Width())
	}
}

// whole is the document drawn, its tiles side by side.
func whole(t *testing.T, d *Document) *image.RGBA {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, d.deviceWidth(), int(math.Ceil(d.Height()*d.at.DPR))))
	if err := d.Draw(img.Rect, func(tile image.Image, at image.Point) {
		draw.Draw(img, tile.Bounds().Add(at), tile, image.Point{}, draw.Src)
	}); err != nil {
		t.Fatal(err)
	}
	return img
}

// quarterPixel is the most a pixel of light text on dark paper moves as its
// glyph's pen, between two quarters of a pixel, rounds to the other: a tile's
// own place in the document rounds it.
const quarterPixel = 0x40

// A table 1000 px wide lays out the same at any width of view: tiles 300 px
// wide draw what one of 1000 px does.
func TestTheTilesOfAWideDocumentMeetWithoutASeam(t *testing.T) {
	html := `<body style="margin:0"><table width="1000" border="1" style="height:1500px"><tr><td>` + strings.Repeat(paragraph, 4) + `</td><td width="300">` + paragraph + `</td></tr></table>`
	for _, dpr := range []float64{1, 1.5} {
		one := prepare(t, html, nil, Viewport{Width: 1000, DPR: dpr})
		many := prepare(t, html, nil, Viewport{Width: 300, DPR: dpr, LeastZoom: 1})
		if one.Tiles() != 0 || many.Width() != 1000 {
			t.Fatalf("the document is %v wide in the narrow view, want 1000", many.Width())
		}
		want, got := whole(t, one), whole(t, many)
		if rows := (want.Rect.Dy() + tileRows - 1) / tileRows; one.Tiles() != rows || many.Tiles() != 4*rows {
			t.Errorf("at %v px the views drew %d and %d tiles, want %d and four times that", dpr, one.Tiles(), many.Tiles(), rows)
		}
		if got.Rect != want.Rect {
			t.Fatalf("at %v px the tiles cover %v, want %v", dpr, got.Rect, want.Rect)
		}
		for i := range want.Pix {
			if max(got.Pix[i], want.Pix[i])-min(got.Pix[i], want.Pix[i]) > quarterPixel {
				at := i / 4
				t.Fatalf("at %v px the tiles differ from the whole at %d,%d", dpr, at%want.Rect.Dx(), at/want.Rect.Dx())
			}
		}
	}
}

func TestATilePannedOutOfViewIsLetGo(t *testing.T) {
	d := prepare(t, wideTable("4000"), nil, reading)
	at := func(x int) {
		if err := d.Draw(image.Rect(x, 0, x+700, 100), func(image.Image, image.Point) {}); err != nil {
			t.Fatal(err)
		}
	}
	at(300)
	if want := []place{{}, {col: 1}}; !slices.Equal(d.held(), want) {
		t.Errorf("across the first column's end the tiles %v are held, want %v", d.held(), want)
	}
	at(2100)
	if want := []place{{col: 3}}; !slices.Equal(d.held(), want) {
		t.Errorf("panned to the end the tiles %v are held, want %v", d.held(), want)
	}
}

func TestAPicturePastTheViewLandsWhereItIsDrawn(t *testing.T) {
	d := prepare(t, `<body style="margin:0"><div style="width:1000px;height:100px;position:relative"><img src="cid:0" style="position:absolute;left:250px;top:20px;width:100px;height:40px"></div>`,
		map[string][]byte{"cid:0": bluePNG(t, 100, 40)}, Viewport{Width: 300, DPR: 1, LeastZoom: 1})
	whole(t, d)
	if want := []Box{{X: 250, Y: 20, W: 50, H: 40}, {X: 300, Y: 20, W: 50, H: 40}}; !slices.Equal(landed(t, d).Boxes, want) {
		t.Errorf("the picture did not land in %v", want)
	}
	img := whole(t, d)
	for x, want := range map[int]bool{249: false, 250: true, 299: true, 300: true, 349: true, 350: false} {
		if got := img.RGBAAt(x, 40) == blue; got != want {
			t.Errorf("landed, column %d draws the picture %v, want %v", x, got, want)
		}
	}
}

func TestTextPastTheViewSelectsAndIsFocused(t *testing.T) {
	d := prepare(t, `<body style="margin:0"><p style="margin:0;white-space:nowrap;font:16px sans-serif">`+strings.Repeat("near ", 60)+`<a href="https://example.com/far">distant</a></p>`,
		nil, Viewport{Width: 300, DPR: 1, LeastZoom: 1})
	if d.Width() <= 600 {
		t.Fatalf("the line is %v wide, want it past two views", d.Width())
	}
	if _, err := d.FocusNextLink(); err != nil {
		t.Fatal(err)
	}
	if href, box, ok := d.FocusedLink(); !ok || href != "https://example.com/far" || math.Abs(box.X+box.W-d.Width()) > 1 {
		t.Errorf("the focused link is %q in %+v, want it at the line's end", href, box)
	}
	if err := d.SetSelectionColors(render.Color(0xff00ff00), 0); err != nil {
		t.Fatal(err)
	}
	before := whole(t, d)
	if err := d.Press(d.Width()-20, 8, wordClicks, false); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.SelectedText(); got != "distant" {
		t.Errorf("a double click at the line's end selects %q", got)
	}
	if after := whole(t, d); slices.Equal(before.Pix, after.Pix) {
		t.Error("the selection past the view is not drawn")
	}
	if x, _, _, ok := d.Focus(); !ok || math.Abs(x-d.Width()) > 2 {
		t.Errorf("the selection's focus is at %v, want the line's end at %v", x, d.Width())
	}
	if err := d.Extend(LineStart); err != nil {
		t.Fatal(err)
	}
	if x, _, _, ok := d.Focus(); !ok || x != 0 {
		t.Errorf("extended to the line's start the focus is at %v", x)
	}
	if err := d.Extend(LineEnd); err != nil {
		t.Fatal(err)
	}
	if x, _, _, ok := d.Focus(); !ok || math.Abs(x-d.Width()) > 2 {
		t.Errorf("extended to the line's end the focus is at %v, want %v", x, d.Width())
	}
}

func TestALeastZoomThatIsNoShareIsRefused(t *testing.T) {
	d := prepare(t, "", nil, reading)
	for _, least := range []float64{-0.1, 1.1, math.NaN()} {
		if err := d.Fit(Viewport{Width: 100, DPR: 1, LeastZoom: least}); !errors.Is(err, ErrViewport) {
			t.Errorf("a least zoom of %v: %v, want ErrViewport", least, err)
		}
	}
}
