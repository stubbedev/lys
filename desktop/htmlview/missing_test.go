package htmlview

import (
	"image"
	"image/color"
	"testing"
)

// inkedIn is where the document's first tile differs from its paper.
func inkedIn(t *testing.T, d *Document) image.Rectangle {
	t.Helper()
	tile := drawnTile(t, d).shown
	paper := d.colours.paper.rgba()
	var out image.Rectangle
	for y := range tile.Rect.Dy() {
		for x := range tile.Rect.Dx() {
			if tile.RGBAAt(x, y) != paper {
				out = out.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return out
}

func TestAPictureThatIsNotThereKeepsItsPlaceAndShowsItsText(t *testing.T) {
	const page = `<body style="margin:0;font-size:12px">`
	for name, c := range map[string]struct {
		attrs string
		box   image.Rectangle
	}{
		"its size as attributes": {`width="120" height="60"`, image.Rect(0, 0, 120, 60)},
		"a size in its style":    {`style="width:120px;height:60px"`, image.Rect(0, 0, 120, 60)},
		"a block":                {`width="120" height="60" style="display:block"`, image.Rect(0, 0, 120, 60)},
		"as wide as the page":    {`width="600" height="150" style="width:100%;height:auto"`, image.Rect(0, 0, 200, 50)},
		"too wide for the page":  {`width="400" height="200" style="max-width:100%;height:auto"`, image.Rect(0, 0, 200, 100)},
	} {
		t.Run(name, func(t *testing.T) {
			text := `alt="Shop now, and some more words than its box has the room for, line after line after line after line" `
			missing := prepareIn(t, darkTheme, page+`<img `+text+c.attrs+`>`)
			if got := inkedIn(t, missing); got != c.box {
				t.Errorf("the text of the missing picture and its edge are drawn in %v, want %v", got, c.box)
			}
			there := prepare(t, page+`<img src="cid:0" `+text+c.attrs+`>`, map[string][]byte{"cid:0": bluePNG(t, c.box.Dx(), c.box.Dy())}, Viewport{Width: 200, DPR: 1})
			if missing.Height() != there.Height() {
				t.Errorf("the page is %v tall without the picture and %v with it", missing.Height(), there.Height())
			}
		})
	}
}

func TestAPictureWithoutASizeIsItsText(t *testing.T) {
	d := prepareIn(t, darkTheme, `<body style="margin:0"><img alt="Shop"><div id="after">x</div>`)
	text := prepareIn(t, darkTheme, `<body style="margin:0"><span>Shop</span><div id="after">x</div>`)
	if got, want := inkedIn(t, d), inkedIn(t, text); got != want {
		t.Errorf("the text of a picture without a size is drawn in %v, want %v as a text's", got, want)
	}
	if got := inkedIn(t, prepareIn(t, darkTheme, `<body style="margin:0"><img alt="" width="100" height="40">`)); !got.Empty() {
		t.Errorf("a missing picture with nothing to say draws in %v", got)
	}
}

const green = `<rect width="40" height="40" fill="#00ff00"/>`

func TestAnSVGPictureIsDrawnAndOneThatHoldsAPictureIsNot(t *testing.T) {
	const open = `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="40">`
	embedded := `<image width="40" height="40" href="` + dataURL(bluePNG(t, 40, 40)) + `"/>`
	for name, c := range map[string]struct {
		svg   string
		drawn bool
	}{
		"a drawing":            {open + green + `</svg>`, true},
		"a word in its text":   {open + `<desc>an image of image/png</desc>` + green + `</svg>`, true},
		"a picture inside":     {open + green + embedded + `</svg>`, false},
		"a picture by another": {`<svg xmlns="http://www.w3.org/2000/svg" xmlns:s="http://www.w3.org/2000/svg" width="40" height="40">` + green + `<s:image width="40" height="40"/></svg>`, false},
	} {
		d := prepare(t, `<body style="margin:0"><img src="cid:0" style="display:block">`, map[string][]byte{"cid:0": []byte(c.svg)}, oneToOne)
		if got := pixel(t, d, 20, 20) == (color.RGBA{G: 0xff, A: 0xff}); got != c.drawn {
			t.Errorf("%s: drawn %v, want %v", name, got, c.drawn)
		}
	}
	inline := prepare(t, `<body style="margin:0"><svg width="40" height="40" style="display:block">`+green+embedded+`</svg>`, nil, oneToOne)
	if got := pixel(t, inline, 20, 20); got != (color.RGBA{G: 0xff, A: 0xff}) {
		t.Errorf("a drawing in the page with a picture inside draws %v, want what else it holds", got)
	}
}

func TestTheControlsOfAFormReadOnTheThemesPaper(t *testing.T) {
	d := prepareIn(t, darkTheme, `<button id="b" disabled>Confirm</button><input id="i" value="text" disabled><textarea id="t" disabled>x</textarea><select id="s" disabled><option>one</option></select>`)
	if d.colours.paper != darkTheme.Paper {
		t.Errorf("a form is drawn on %v, want the theme's paper", d.colours.paper)
	}
	for _, id := range []string{"b", "i", "t", "s"} {
		if got := inkOf(t, d, id); got != darkTheme.Ink {
			t.Errorf("#%s is %v, want the theme's ink", id, got)
		}
	}
	own := prepareIn(t, darkTheme, `<button id="b" disabled style="background:#123456;color:#fff">Confirm</button>`)
	if got := inkOf(t, own, "b"); got != (RGB{R: 0xff, G: 0xff, B: 0xff}) || own.colours.paper != webPaper {
		t.Errorf("a button in its own colours is %v on %v, want them on white", got, own.colours.paper)
	}
}
