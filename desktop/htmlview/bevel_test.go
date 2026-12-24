package htmlview

import (
	"image/color"
	"strings"
	"testing"
)

const (
	bevelWidth = 10
	bevelBox   = `border-width:10px;width:20px;height:20px;margin:0;box-sizing:content-box`
)

func gray(v uint8) color.RGBA { return color.RGBA{R: v, G: v, B: v, A: 0xff} }

// The shades are those of headless Chromium.
func TestABevelledBorderHasTheTwoShadesBrowsersGiveItsColour(t *testing.T) {
	for name, c := range map[string]struct {
		html      string
		top, foot color.RGBA
	}{
		"gray":                     {`<div style="border-style:inset;border-color:gray;BOX">`, gray(0x2c), gray(0xd4)},
		"gray outset":              {`<div style="border-style:outset;border-color:gray;BOX">`, gray(0xd4), gray(0x2c)},
		"gray groove":              {`<div style="border-style:groove;border-color:gray;BOX">`, gray(0x2c), gray(0xd4)},
		"gray ridge":               {`<div style="border-style:ridge;border-color:gray;BOX">`, gray(0xd4), gray(0x2c)},
		"black":                    {`<div style="border-style:inset;border-color:black;BOX">`, gray(0x54), gray(0xa8)},
		"the darkest lightened":    {`<div style="border-style:inset;border-color:#202020;BOX">`, gray(0x74), gray(0xc8)},
		"the darkest not":          {`<div style="border-style:inset;border-color:#212121;BOX">`, gray(0), gray(0x75)},
		"white":                    {`<div style="border-style:inset;border-color:white;BOX">`, gray(0xab), gray(0xff)},
		"red":                      {`<div style="border-style:inset;border-color:red;BOX">`, color.RGBA{R: 0xab, A: 0xff}, red},
		"solid":                    {`<div style="border-style:solid;border-color:red;BOX">`, red, red},
		"no colour of its own":     {`<div style="color:red;border-style:inset;BOX">`, gray(0x9a), gray(0xee)},
		"the text's colour":        {`<div style="color:red;border-style:inset;border-color:currentcolor;BOX">`, gray(0x9a), gray(0xee)},
		"solid in the text's":      {`<div style="color:red;border-style:solid;BOX">`, red, red},
		"a rule":                   {`<hr style="BOX">`, gray(0x9a), gray(0xee)},
		"a table":                  {`<table cellspacing=0 style="color:red;border-style:inset;BOX"><tr><td></table>`, color.RGBA{R: 0xab, A: 0xff}, red},
		"a table that shares them": {`<table style="border-collapse:collapse"><tr><td style="color:red;border-style:inset;BOX;padding:0"></table>`, red, color.RGBA{R: 0xab, A: 0xff}},
	} {
		d := prepare(t, `<body style="margin:0;background:white">`+strings.Replace(c.html, "BOX", bevelBox, 1), nil, oneToOne)
		const x, foot = bevelWidth + 10, 2*bevelWidth + 20 - 2
		if top, bottom := pixel(t, d, x, 2), pixel(t, d, x, foot); top != c.top || bottom != c.foot {
			t.Errorf("%s has the shades %v and %v, want %v and %v", name, top, bottom, c.top, c.foot)
		}
	}
}

func TestABevelWithoutAColourIsToldFromOneInTheTextsColour(t *testing.T) {
	const like = `<div class=b style="color:gray"></div><div class=b style="color:gray;border-color:gray"></div>`
	d := prepare(t, `<style>body{margin:0}.b{border:10px inset;width:20px;height:20px}</style>`+like, nil, oneToOne)
	if none, own := pixel(t, d, 20, 2), pixel(t, d, 20, 42); none != gray(0x9a) || own != gray(0x2c) {
		t.Errorf("the borders are %v and %v, want %v and %v", none, own, gray(0x9a), gray(0x2c))
	}
}

func TestAnInheritedBorderOfTheTextsColourTakesThatOfItsOwnText(t *testing.T) {
	for parent, want := range map[string]color.RGBA{
		`color:red;border:4px solid`:      {G: 0xff, A: 0xff},
		`color:red;border:4px solid blue`: blue,
	} {
		d := prepare(t, `<body style="margin:0;background:white"><div style="`+parent+`"><div style="color:lime;border:inherit;height:20px"></div></div>`, nil, oneToOne)
		if got := pixel(t, d, 6, 15); got != want {
			t.Errorf("in %q the inner border is %v, want %v", parent, got, want)
		}
	}
}
