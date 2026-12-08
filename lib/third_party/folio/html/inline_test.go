package html

import (
	"image/color"
	"testing"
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
