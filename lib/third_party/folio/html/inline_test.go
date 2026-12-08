package html

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/folio/raster"
)

// A space between two elements is the text's that held it: an
// underlined element's underline and a highlighted element's background
// begin at its first character, not at the space before it, and end at
// its last, not at the space after it that the next text holds; a space
// inside the element is underlined with it.
func TestASpaceBetweenElementsKeepsTheStyleItWasSeenIn(t *testing.T) {
	d, err := Load([]byte(`<html><body style="margin:8px;font-size:32px;font-family:sans-serif"><p style="margin:0">` +
		`Plain, <span style="text-decoration:underline">under</span> and <span style="background-color:#ffff00">marked</span> then ` +
		`<span style="text-decoration:underline">in </span>side</p></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	img := pageImage(t, d, 0)
	at := wordsAt(t, d, 0)
	white := color.NRGBA{255, 255, 255, 255}
	ink := func(x0, x1, y0, y1 float32) int {
		n := 0
		for y := int(y0); y <= int(y1); y++ {
			for x := int(x0); x <= int(x1); x++ {
				if img.NRGBAAt(x, y) != white {
					n++
				}
			}
		}
		return n
	}
	plain, under, and, marked, then, in, side := at["Plain,"], at["under"], at["and"], at["marked"], at["then"], at["in"], at["side"]
	if n := ink(plain.X1+2, under.X0-2, under.Y1-10, under.Y1+6); n != 0 {
		t.Errorf("the space before the underlined word draws %d pixels, want none", n)
	}
	if n := ink(under.X1+2, and.X0-2, under.Y1-10, under.Y1+6); n != 0 {
		t.Errorf("the space after the underlined word draws %d pixels, want none", n)
	}
	if n := ink(under.X0+2, under.X1-2, under.Y1-10, under.Y1+2); n == 0 {
		t.Error("the underlined word has no underline")
	}
	if n := ink(and.X1+2, marked.X0-2, marked.Y0+2, marked.Y1-2); n != 0 {
		t.Errorf("the space before the highlighted word draws %d pixels, want none", n)
	}
	if n := ink(marked.X1+2, then.X0-2, marked.Y0+2, marked.Y1-2); n != 0 {
		t.Errorf("the space after the highlighted word draws %d pixels, want none", n)
	}
	if n := ink(in.X1+2, side.X0-2, in.Y1-10, in.Y1+2); n == 0 {
		t.Error("the space inside the underlined element is not underlined")
	}
}

// A box whose overflow is hidden keeps what it holds within it: an
// absolutely placed child past its bottom draws nothing and makes no
// page of its own, and one inside it draws; a box whose overflow is
// visible lets its child past it make a page.
func TestAClippingBoxKeepsWhatItHoldsWithin(t *testing.T) {
	page := func(overflow string) *Document {
		d, err := Load([]byte(`<html><body style="margin:0"><div style="position:relative;width:200px;height:100px;overflow:` + overflow + `">` +
			`<div style="position:absolute;left:10px;top:20px;width:50px;height:50px;background-color:#00ff00"></div>` +
			`<div style="position:absolute;left:10px;top:90px;width:50px;height:400px;background-color:#ff0000"></div></div></body></html>`))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.Layout(&LayoutOptions{Width: 200, Height: 100}); err != nil {
			t.Fatal(err)
		}
		return d
	}
	hidden := page("hidden")
	if n := hidden.NumPages(); n != 1 {
		t.Errorf("the clipping box lays out %d pages, want one", n)
	}
	img := pageImage(t, hidden, 0)
	if got := img.NRGBAAt(30, 40); got != (color.NRGBA{0, 255, 0, 255}) {
		t.Errorf("the child inside the box is %v, want green", got)
	}
	if got := img.NRGBAAt(30, 95); got != (color.NRGBA{255, 0, 0, 255}) {
		t.Errorf("the child crossing the box's bottom is %v inside it, want red", got)
	}
	if n := page("visible").NumPages(); n < 2 {
		t.Errorf("the box whose overflow is visible lays out %d pages, want its child's past it too", n)
	}
}

// A background picture repeated across a box that starts part way into
// a pixel draws its tiles meeting edge to edge: every row inside the box
// is the picture's own colour, none lighter where two tiles meet. One
// repeated only across stays where it is, half into the pixels at its
// edges, and keeps its own height: the rows below it are the page's.
func TestARepeatedBackgroundDrawsWithoutSeams(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "g.png"), []byte(pngOf(t, 4, 4, color.NRGBA{0, 255, 0, 255})), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := Load([]byte(`<html><body style="margin:0"><div style="margin-top:10.4px;margin-left:3.6px;width:40px;height:40px;background-image:url(g.png)"></div><div style="margin-top:9.6px;width:40px;height:40px;background-image:url(g.png);background-repeat:repeat-x;background-position:0 2.5px"></div></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.ReadBeside(dir); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	img := pageImage(t, d, 0)
	green, white := color.NRGBA{0, 255, 0, 255}, color.NRGBA{255, 255, 255, 255}
	for y := 11; y < 50; y++ {
		for x := 4; x < 43; x++ {
			if c := img.NRGBAAt(x, y); c != green {
				t.Fatalf("the background at %d, %d is %v, want the picture's green", x, y, c)
			}
		}
	}
	for x := range 40 {
		for _, y := range []int{62, 66} {
			if c := img.NRGBAAt(x, y); c == green || c == white {
				t.Fatalf("the strip's edge at %d, %d, half into the pixel, draws %v, want it part green", x, y, c)
			}
		}
		for y := 63; y < 66; y++ {
			if c := img.NRGBAAt(x, y); c != green {
				t.Fatalf("the strip at %d, %d is %v, want the picture's green", x, y, c)
			}
		}
		for y := 67; y < 101; y++ {
			if c := img.NRGBAAt(x, y); c != white {
				t.Fatalf("below the strip, %d, %d is %v, want the page's white", x, y, c)
			}
		}
	}
}

// A box of a set height with nothing in it and nothing to hold its top
// margin keeps its whole height below that margin: what follows it
// starts at the margin plus the height.
func TestAnEmptyBoxOfSetHeightKeepsItBelowItsMargin(t *testing.T) {
	d, err := Load([]byte(`<html><body style="margin:0"><div style="margin-top:10px;height:40px"></div><div style="height:10px;background:#f00"></div></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	img := pageImage(t, d, 0)
	top := -1
	for y := range img.Bounds().Dy() {
		if c := img.NRGBAAt(20, y); c.R == 255 && c.G == 0 {
			top = y
			break
		}
	}
	if top != 50 {
		t.Fatalf("the box after starts at %d, want 50: the margin and the height before it", top)
	}
}

// A tab in preformatted text goes to the next stop of tab-size spaces,
// 8 unless the style says, so text after it lines up; in a paragraph it
// is white space.
func TestAPreformattedTabGoesToItsTabSize(t *testing.T) {
	at := func(markup string) map[string]raster.Rect {
		t.Helper()
		d, err := Load([]byte(markup))
		if err != nil {
			t.Fatal(err)
		}
		defer d.Close()
		_, boxes := pageText(t, d, 0)
		return boxes
	}
	pre := at(`<html><body style="margin:0"><pre style="font-family:monospace;font-size:10px">A` + "\t" + `X
BCD` + "\t" + `Y
` + "\t" + `Z</pre></body></html>`)
	if x, y, z := pre["X"].X0, pre["Y"].X0, pre["Z"].X0; x != y || y != z || x <= pre["BCD"].X1 || pre["BCD"].X1 == 0 {
		t.Errorf("the text after the tabs starts at %v, %v and %v, want one stop past %v", x, y, z, pre["BCD"].X1)
	}
	four := at(`<html><body style="margin:0"><pre style="font-family:monospace;font-size:10px;tab-size:4">` + "\t" + `X
` + "\t\t" + `Y</pre></body></html>`)
	if x, y := four["X"].X0, four["Y"].X0; x <= 0 || y-x < x*0.99 || y-x > x*1.01 {
		t.Errorf("tabs of four spaces put X at %v and Y at %v, want Y twice as far", x, y)
	}
	eight := at(`<html><body style="margin:0"><pre style="font-family:monospace;font-size:10px">` + "\t" + `X</pre></body></html>`)
	if eight["X"].X0 < four["X"].X0*1.99 || eight["X"].X0 > four["X"].X0*2.01 {
		t.Errorf("a tab of 8 spaces puts X at %v, want twice the 4 spaces' %v", eight["X"].X0, four["X"].X0)
	}
	para := at(`<html><body style="margin:0"><p style="font-family:monospace;font-size:10px">A` + "\t" + `X</p></body></html>`)
	if para["X"].X0 > para["A"].X1+10 {
		t.Errorf("a paragraph's tab puts X at %v after A ends at %v, want a space", para["X"].X0, para["A"].X1)
	}
}
