package htmlview

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

// frame is a picture of three by three squares of 10 px, each of a colour of
// its own.
func frame(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 30, 30))
	for y := range 30 {
		for x := range 30 {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(100 * (x / 10)), G: uint8(100 * (y / 10)), B: uint8(20 * (x % 10)), A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestALengthBesideAPicturesAddressLeavesTheAddress(t *testing.T) {
	const address = "cid:2em@x.example"
	for _, url := range []string{"url(" + address + ")", "url( '" + address + "' )"} {
		d := prepare(t, `<body style="margin:0"><div style="width:40px;height:40px;background-image:`+url+`,linear-gradient(red 1em,red 2em)"></div>`,
			map[string][]byte{address: bluePNG(t, 10, 10)}, oneToOne)
		if got := pixel(t, d, 5, 5); got != blue {
			t.Errorf("%s draws %v, want blue", url, got)
		}
	}
}

func TestABorderImageShorthandDrawsAsItsLonghands(t *testing.T) {
	draw := func(declarations string) *image.RGBA {
		d := prepare(t, `<body style="margin:0"><div style="margin:20px;width:75px;height:45px;border:12px solid #0f0;`+declarations+`"></div>`,
			map[string][]byte{"cid:0": frame(t)}, Viewport{Width: 160, DPR: 1})
		settle(t, d, 0, int(d.Height()))
		img, err := d.Tile(0)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	plain := draw("")
	for shorthand, longhands := range map[string]string{
		"url(cid:0) 10":                       "border-image-source:url(cid:0);border-image-slice:10",
		"10 url(cid:0) repeat":                "border-image-source:url(cid:0);border-image-slice:10;border-image-repeat:repeat",
		"url(cid:0) 10 fill round stretch":    "border-image-source:url(cid:0);border-image-slice:10 fill;border-image-repeat:round stretch",
		"url(cid:0) 10 / 5px 2":               "border-image-source:url(cid:0);border-image-slice:10;border-image-width:5px 2",
		"url(cid:0) 10 / 1 / 4px":             "border-image-source:url(cid:0);border-image-slice:10;border-image-outset:4px",
		"url(cid:0) 10 / / 4px space":         "border-image-source:url(cid:0);border-image-slice:10;border-image-outset:4px;border-image-repeat:space",
		"url(cid:0) 10 / 1em / 1 round space": "border-image-source:url(cid:0);border-image-slice:10;border-image-width:1em;border-image-outset:1;border-image-repeat:round space",
	} {
		short, long := draw("border-image:"+shorthand), draw(longhands)
		if !bytes.Equal(short.Pix, long.Pix) {
			t.Errorf("border-image:%s is not drawn as %s", shorthand, longhands)
		}
		if bytes.Equal(short.Pix, plain.Pix) {
			t.Errorf("border-image:%s draws the plain border", shorthand)
		}
	}
	for _, invalid := range []string{"url(cid:0) 10 / 5px /", "url(cid:0) 10px", "url(cid:0) 10 url(cid:0)"} {
		if !bytes.Equal(draw("border-image:"+invalid).Pix, plain.Pix) {
			t.Errorf("border-image:%s draws something other than the plain border", invalid)
		}
	}
}
