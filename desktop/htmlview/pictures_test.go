package htmlview

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/memory-go"
	"golang.org/x/image/font/gofont/gomono"

	"github.com/stubbedev/lys/desktop/imagedecode"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/filemagic"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/third_party/onerender"
)

var oneToOne = Viewport{Width: 400, DPR: 1}

func filled(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return img
}

func encodedAs(t *testing.T, encode func(*bytes.Buffer) error) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := encode(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func pngFile(t *testing.T, img image.Image) []byte {
	return encodedAs(t, func(b *bytes.Buffer) error { return png.Encode(b, img) })
}

func bluePNG(t *testing.T, w, h int) []byte {
	return pngFile(t, filled(w, h, color.NRGBA{B: 0xff, A: 0xff}))
}

// sizedPNG is the header of a w x h PNG in eight-bit RGBA, with no pixels
// behind it: a decode of it fails, reading its size does not.
func sizedPNG(w, h int) []byte {
	head := binary.BigEndian.AppendUint32(nil, uint32(w))
	head = append(binary.BigEndian.AppendUint32(head, uint32(h)), 8, 6, 0, 0, 0)
	return slices.Concat([]byte(filemagic.PNG), imagedecodetest.PNGChunk("IHDR", head), imagedecodetest.PNGChunk("IEND", nil))
}

func dataURL(data []byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}

// named is the picture the document names address.
func named(t *testing.T, d *Document, address string) *picture {
	t.Helper()
	p, ok := d.pictures.named[onerender.PictureName{Address: address}]
	if !ok {
		t.Fatalf("the document asked for no picture %.40q", address)
	}
	return p
}

// photos is a document of n pictures cid:0 to cid:n-1, each style.
func photos(n int, style string) string {
	var b strings.Builder
	b.WriteString(`<body style="margin:0">`)
	for i := range n {
		fmt.Fprintf(&b, `<img src="cid:%d" alt="the photo" style="display:block;%s">`, i, style)
	}
	return b.String()
}

func TestAPictureIsDecodedAtTheSizeItIsDrawnAtAndNeverLarger(t *testing.T) {
	for name, c := range map[string]struct {
		w, h  int
		style string
		dpr   float64
		want  image.Point
	}{
		"drawn smaller":                    {600, 400, "width:60px;height:40px", 1, image.Pt(60, 40)},
		"drawn smaller at two pixels each": {600, 400, "width:60px;height:40px", 2, image.Pt(120, 80)},
		"drawn at its own size":            {60, 40, "", 1, image.Pt(60, 40)},
		"drawn larger":                     {60, 40, "width:300px;height:200px", 1, image.Pt(60, 40)},
		"cropped to a part of it":          {600, 400, "width:40px;height:40px;object-fit:cover", 1, image.Pt(60, 40)},
	} {
		t.Run(name, func(t *testing.T) {
			d := prepare(t, photos(1, c.style), map[string][]byte{"cid:0": bluePNG(t, c.w, c.h)}, Viewport{Width: 400, DPR: c.dpr})
			settle(t, d, 0, 1)
			if got := named(t, d, "cid:0").shown.size(); got != c.want {
				t.Errorf("decoded %v large, want %v", got, c.want)
			}
			if got := pixel(t, d, 10, 10); got != blue {
				t.Errorf("drawn %v, want blue", got)
			}
		})
	}
}

// Decoding and drawing a picture allocates as often whatever its size, in
// each format and pixel layout, and its pixels are not on the Go heap.
func TestAPicturesPixelsCostNoAllocations(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	const budget = 600
	deep := func(w, h int) image.Image {
		img := image.NewNRGBA64(image.Rect(0, 0, w, h))
		for i := range img.Pix {
			img.Pix[i] = 0x7f
		}
		return img
	}
	shades := func(w, h int) *image.Paletted {
		return image.NewPaletted(image.Rect(0, 0, w, h), color.Palette{color.NRGBA{B: 0xff, A: 0xff}, color.NRGBA{}})
	}
	for name, encode := range map[string]func(w, h int) []byte{
		"png":        func(w, h int) []byte { return bluePNG(t, w, h) },
		"16-bit png": func(w, h int) []byte { return pngFile(t, deep(w, h)) },
		"jpeg": func(w, h int) []byte {
			return encodedAs(t, func(b *bytes.Buffer) error { return jpeg.Encode(b, filled(w, h, color.NRGBA{B: 0xff, A: 0xff}), nil) })
		},
		"gif": func(w, h int) []byte {
			return encodedAs(t, func(b *bytes.Buffer) error { return gif.Encode(b, shades(w, h), nil) })
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, style := range []string{"", "width:300px;height:200px"} {
				d := prepare(t, photos(1, style), map[string][]byte{"cid:0": encode(390, 260)}, oneToOne)
				settle(t, d, 0, 1)
				n := testbuild.AllocsPerRun(3, func() {
					if err := d.Drop(); err != nil {
						t.Fatal(err)
					}
					settle(t, d, 0, 1)
				})
				if n > budget {
					t.Errorf("a picture of %d pixels drawn %q allocates %v times, past %d", 390*260, style, n, budget)
				}
			}
		})
	}
}

// The pictures a document's budget has no room for are never decoded.
func TestPicturesPastTheBudgetShowAsTheirAlternativeText(t *testing.T) {
	resources := map[string][]byte{}
	for i := range 5 {
		resources[fmt.Sprintf("cid:%d", i)] = sizedPNG(8000, 8000)
	}
	d := prepare(t, photos(5, "width:20px;height:20px"), resources, oneToOne)
	for i := range 5 {
		if lost := named(t, d, fmt.Sprintf("cid:%d", i)).lost; (lost == nil) != (i < 3) || i >= 3 && !errors.Is(lost, errPastBudget) {
			t.Errorf("picture %d is let in with %v; the budget has room for three of 64 megapixels", i, lost)
		}
	}
	if d.pictures.admitted > perDocument.pixels {
		t.Errorf("%d pixels let in, past the budget of %d", d.pictures.admitted, perDocument.pixels)
	}
	one := prepare(t, photos(1, ""), map[string][]byte{"cid:0": sizedPNG(12000, 12000)}, oneToOne)
	if lost := named(t, one, "cid:0").lost; !errors.Is(lost, errPastBudget) {
		t.Errorf("a picture that decodes in %d bytes is let in: %v", int64(4*12000*12000), lost)
	}
	if one.Height() > 100 {
		t.Errorf("a picture past the budget holds a box %v tall, want its alternative text", one.Height())
	}
}

func TestOrdinaryMailIsWithinTheBudget(t *testing.T) {
	photo := encodedAs(t, func(b *bytes.Buffer) error {
		return jpeg.Encode(b, filled(1600, 1200, color.NRGBA{B: 0xff, A: 0xff}), nil)
	})
	resources := map[string][]byte{"cid:60": progressive(8064, 6048)}
	for i := range 60 {
		resources[fmt.Sprintf("cid:%d", i)] = photo
	}
	d := prepare(t, photos(61, "width:100%"), resources, oneToOne)
	for i := range 61 {
		if p := named(t, d, fmt.Sprintf("cid:%d", i)); p.lost != nil {
			t.Errorf("photo %d, %v large, does not show: %v", i, p.size, p.lost)
		}
	}
	if held := int64(60 * 4 * 1600 * 1200); held > perDocument.held {
		t.Errorf("sixty photos at their own size hold %d bytes, past the %d a document may", held, perDocument.held)
	}
}

// progressive is the header of a progressive 4:2:0 JPEG w by h large.
func progressive(w, h int) []byte {
	frame := binary.BigEndian.AppendUint16([]byte{8}, uint16(h))
	frame = append(binary.BigEndian.AppendUint16(frame, uint16(w)), 3, 1, 0x22, 0, 2, 0x11, 1, 3, 0x11, 1)
	return slices.Concat([]byte(filemagic.JPEG), imagedecodetest.Segment(0xc2, frame), []byte{0xff, 0xd9})
}

// The bytes decoded pictures hold are bounded too, and so are the pixels
// read for a picture drawn larger again and again: one that has a decode
// stays as it is, one that has none is lost.
func TestADecodePastTheBudgetIsNotMade(t *testing.T) {
	resources := map[string][]byte{"cid:0": bluePNG(t, 100, 100), "cid:1": bluePNG(t, 100, 100)}
	for name, budget := range map[string]pictureBudget{
		"held":   {pixels: 1 << 20, working: 1 << 20, held: bytesPerPixel * 100 * 100},
		"pixels": {pixels: 100 * 100, working: 1 << 20, held: 1 << 20},
	} {
		t.Run(name, func(t *testing.T) {
			d := prepare(t, photos(2, "width:50px;height:50px"), resources, oneToOne)
			d.pictures.budget = budget
			d.pictures.budget.held /= 4
			settle(t, d, 0, 1)
			first, second := named(t, d, "cid:0"), named(t, d, "cid:1")
			if first.lost != nil || !errors.Is(second.lost, errPastBudget) {
				t.Errorf("with room for one picture the first is lost to %v and the second to %v", first.lost, second.lost)
			}
			if d.pictures.held > budget.held || d.pictures.read > budget.pixels {
				t.Errorf("holding %d bytes, %d pixels read, past %+v", d.pictures.held, d.pictures.read, budget)
			}
			refit(t, d, Viewport{Width: 400, DPR: 2})
			d.pictures.budget.held = bytesPerPixel * 60 * 60
			settle(t, d, 0, 1)
			if first.lost != nil || first.shown.size() != image.Pt(50, 50) || pixel(t, d, 20, 20) != blue {
				t.Errorf("a picture whose larger decode is past the budget shows %v large, lost to %v; want it as it was", first.shown.size(), first.lost)
			}
		})
	}
}

func TestARelayoutDecodesAPictureAgainOnlyWhereItIsDrawnLarger(t *testing.T) {
	d := prepare(t, photos(1, "width:50%"), map[string][]byte{"cid:0": bluePNG(t, 600, 400)}, oneToOne)
	settle(t, d, 0, 1)
	for _, c := range []struct {
		width float64
		read  int64
		size  image.Point
	}{
		{300, 0, image.Pt(200, 133)},
		{400, 0, image.Pt(200, 133)},
		{800, 600 * 400, image.Pt(400, 267)},
		{500, 0, image.Pt(400, 267)},
		{2000, 600 * 400, image.Pt(600, 400)},
		{4000, 0, image.Pt(600, 400)},
	} {
		refit(t, d, Viewport{Width: c.width, DPR: 1})
		settle(t, d, 0, 1)
		if got := named(t, d, "cid:0").shown.size(); d.pictures.read != c.read || got != c.size {
			t.Errorf("laid out %v wide, %d pixels are decoded and the picture is held %v large; want %d and %v", c.width, d.pictures.read, got, c.read, c.size)
		}
	}
}

func TestAPictureDrawnAtTwoSizesIsDecodedOnceAtTheLarger(t *testing.T) {
	d := prepare(t, `<body style="margin:0"><img src="cid:0" style="display:block;width:30px;height:20px"><img src="cid:0" style="display:block;width:300px;height:200px">`,
		map[string][]byte{"cid:0": bluePNG(t, 600, 400)}, oneToOne)
	settle(t, d, 0, 1)
	if got := named(t, d, "cid:0").shown.size(); got != image.Pt(300, 200) || d.pictures.read != 600*400 {
		t.Errorf("held %v large after %d pixels, want 300x200 after one decode of %d", got, d.pictures.read, 600*400)
	}
}

func TestAPictureDrawnSmallIsReducedOnceForAllTheDrawingsOfIt(t *testing.T) {
	at := func(small int) *Document {
		d := prepare(t, fmt.Sprintf(`<body style="margin:0"><img src="cid:0" style="display:block;width:%dpx;height:%dpx"><img src="cid:0" style="display:block;width:300px;height:200px"><p>text</p>`, small, small*2/3),
			map[string][]byte{"cid:0": bluePNG(t, 600, 400)}, oneToOne)
		settle(t, d, 0, 1)
		return d
	}
	d := at(30)
	tile := drawnTile(t, d)
	for range 3 {
		if err := d.draw(place{}, tile, tile.pix.Rect); err != nil {
			t.Fatal(err)
		}
		if got := d.pictures.reduced.Len(); got != 1 {
			t.Errorf("%d reductions are kept of a picture drawn small, want one for all its drawings", got)
		}
	}
	if err := d.Drop(); err != nil {
		t.Fatal(err)
	}
	if got := d.pictures.reduced.Len(); got != 0 {
		t.Errorf("a dropped document keeps %d reductions", got)
	}
	if large := at(180); large.pictures.reduced.Len() != 0 {
		t.Error("a picture drawn at more than half its size is reduced")
	}
}

// A picture decoded larger is reduced anew: the pixels it was made of are gone.
func TestAPictureDecodedLargerKeepsNoReductionOfTheSmaller(t *testing.T) {
	d := prepare(t, `<body style="margin:0"><img src="cid:0" width="30" height="20"><div style="height:1500px"></div><img src="cid:0" width="90" height="60"><div style="height:1500px"></div><img src="cid:0" width="300" height="200">`,
		map[string][]byte{"cid:0": bluePNG(t, 600, 400)}, oneToOne)
	for _, c := range []struct {
		until     int
		size      image.Point
		reduction int
	}{{1, image.Pt(30, 20), 0}, {1600, image.Pt(90, 60), 1}, {d.deviceHeight(), image.Pt(300, 200), 2}} {
		settle(t, d, 0, c.until)
		if got := d.pictures.reduced.Len(); got != c.reduction || named(t, d, "cid:0").shown.size() != c.size {
			t.Errorf("drawn down to %d the picture is %v large with %d reductions, want %v with %d", c.until, named(t, d, "cid:0").shown.size(), got, c.size, c.reduction)
		}
	}
}

// landed waits for a picture to decode and lands it, as a host's loop does.
func landed(t *testing.T, d *Document) Landing {
	t.Helper()
	<-d.news.ready
	landing, err := d.Land()
	if err != nil {
		t.Fatal(err)
	}
	return landing
}

func TestAPicturesBoxIsEmptyUntilItLandsAndOnlyItIsDrawnAgain(t *testing.T) {
	html := `<body style="margin:0">` + paragraph + `<img src="cid:0" alt="a photo" style="position:absolute;left:30px;top:100px;width:60px;height:40px">`
	d := prepare(t, html, map[string][]byte{"cid:0": bluePNG(t, 600, 400)}, oneToOne)
	tile, err := d.tile(place{})
	if err != nil {
		t.Fatal(err)
	}
	box := image.Rect(30, 100, 90, 140)
	paper := tile.shown.RGBAAt(350, box.Min.Y)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if got := tile.shown.RGBAAt(x, y); got != paper {
				t.Fatalf("before it lands, the picture's box has %v at %d,%d", got, x, y)
			}
		}
	}
	height, version := d.Height(), tile.shown.Version
	landing := landed(t, d)
	if tile.shown.Version != version+1 || tile.shown.Dirty != box {
		t.Errorf("landing drew %v of the tile again, want %v alone", tile.shown.Dirty, box)
	}
	if want := []Box{{X: 30, Y: 100, W: 60, H: 40}}; !slices.Equal(landing.Boxes, want) || landing.Relaid {
		t.Errorf("landing changed %+v, want %v", landing, want)
	}
	if got := tile.shown.RGBAAt(60, 120); got != blue {
		t.Errorf("landed, the picture draws %v", got)
	}
	if d.Height() != height {
		t.Errorf("landing made the document %v tall from %v", d.Height(), height)
	}
	if again, err := d.Land(); err != nil || again.Relaid || len(again.Boxes) != 0 {
		t.Errorf("with nothing to land, Land changed %+v, %v", again, err)
	}
}

func TestAPictureInTheLastTileLandsWhereItIsDrawn(t *testing.T) {
	html := `<body style="margin:0"><div style="height:1300px"></div><img src="cid:0" style="display:block;width:60px;height:40px">`
	d := prepare(t, html, map[string][]byte{"cid:0": bluePNG(t, 600, 400)}, oneToOne)
	tile, err := d.tile(place{row: 1})
	if err != nil {
		t.Fatal(err)
	}
	if want := (Box{X: 0, Y: 1300, W: 60, H: 40}); !slices.Equal(landed(t, d).Boxes, []Box{want}) {
		t.Errorf("the picture did not land in %v", want)
	}
	if want := image.Rect(0, 1300-tileRows, 60, 1340-tileRows); tile.shown.Dirty != want || tile.shown.RGBAAt(30, want.Min.Y+20) != blue {
		t.Errorf("the tile drew %v again, want the picture in %v", tile.shown.Dirty, want)
	}
}

// What CSS names decodes as an img does: once, off the frame, and within
// the same budget.
func TestThePicturesOfStylesDecodeWithinTheBudget(t *testing.T) {
	for name, c := range map[string]struct {
		html string
		x, y int
	}{
		"background":   {`<div style="width:100px;height:100px;background:url(cid:0) 0 0/100px 100px"></div>`, 50, 50},
		"tiled":        {`<div style="width:100px;height:100px;background:url(cid:0) 0 0/20px 20px"></div>`, 50, 50},
		"list marker":  {`<ul style="margin:0;list-style:url(cid:0) inside"><li>x</ul>`, 60, 10},
		"border image": {`<div style="width:60px;height:60px;border:20px solid #f00;border-image-source:url(cid:0);border-image-slice:30"></div>`, 10, 50},
		"content":      {`<style>p::before{content:url(cid:0)}</style><p style="margin:0">`, 10, 10},
	} {
		t.Run(name, func(t *testing.T) {
			html := `<body style="margin:0">` + c.html
			d := prepare(t, html, map[string][]byte{"cid:0": bluePNG(t, 100, 100)}, oneToOne)
			if got := pixel(t, d, c.x, c.y); got != blue {
				t.Errorf("draws %v, want blue", got)
			}
			if p := named(t, d, "cid:0"); d.pictures.read != area(p.size) || p.shown.pix == nil {
				t.Errorf("%d pixels decoded, want one decode of %v", d.pictures.read, p.size)
			}
			bomb := prepare(t, html, map[string][]byte{"cid:0": sizedPNG(20000, 20000)}, oneToOne)
			settle(t, bomb, 0, 1)
			if p := named(t, bomb, "cid:0"); !errors.Is(p.lost, errPastBudget) || bomb.pictures.read != 0 {
				t.Errorf("past the budget it is lost to %v, %d pixels decoded", p.lost, bomb.pictures.read)
			}
		})
	}
}

// A document's fonts, SVG images and float shapes could decode pictures of
// their own: they are not read, whatever they are called.
func TestNothingElseADocumentNamesDecodes(t *testing.T) {
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="40" height="40"><image width="40" height="40" href="` + dataURL(bluePNG(t, 40, 40)) + `"/></svg>`)
	d := prepare(t, `<body style="margin:0"><img src="`+dataURL(svg)+`" style="display:block;width:40px;height:40px">`, nil, oneToOne)
	if got := pixel(t, d, 20, 20); got == blue || named(t, d, dataURL(svg)).lost == nil {
		t.Errorf("an SVG called a PNG draws %v", got)
	}
	half := filled(100, 100, color.NRGBA{})
	draw.Draw(half, image.Rect(0, 0, 50, 100), image.NewUniform(color.NRGBA{B: 0xff, A: 0xff}), image.Point{}, draw.Src)
	float := func(style string) *image.RGBA {
		d := prepare(t, `<body style="margin:0"><div style="float:left;width:100px;height:100px;`+style+`"></div>`+paragraph, map[string][]byte{"cid:0": pngFile(t, half)}, oneToOne)
		img, err := d.Tile(0)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	if !bytes.Equal(float("shape-outside:url(cid:0)").Pix, float("").Pix) {
		t.Error("a float takes its shape from a picture")
	}
	const text = `<body style="margin:0;font:16px own,sans-serif">words of i and l`
	plain := prepare(t, text, nil, oneToOne)
	own := prepare(t, `<style>@font-face{font-family:own;src:url(`+dataURL(gomono.TTF)+`)}</style>`+text, nil, oneToOne)
	want, err := plain.Tile(0)
	if err != nil {
		t.Fatal(err)
	}
	got, err := own.Tile(0)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Pix, want.Pix) {
		t.Error("text is set in a font the document carries")
	}
}

func TestAPictureThatDoesNotDecodeGivesWayToItsAlternativeText(t *testing.T) {
	whole := bluePNG(t, 200, 150)
	corrupt := slices.Concat(whole[:len(whole)-20], []byte("not the end of it....."))
	html := photos(3, "")
	d := prepare(t, html, map[string][]byte{"cid:0": corrupt, "cid:1": whole, "cid:2": sizedPNG(200, 150)}, oneToOne)
	if d.Height() != 450 {
		t.Fatalf("three pictures of 150 rows are laid out %v tall", d.Height())
	}
	if _, err := d.tile(place{}); err != nil {
		t.Fatal(err)
	}
	var relaid, lost int
	for !d.settled() {
		landing := landed(t, d)
		if landing.Relaid {
			relaid++
		}
		if landing.Failed != nil {
			lost++
		}
	}
	if relaid != 1 || lost != 2 {
		t.Errorf("two lost pictures laid the document out %d times and were told of %d times", relaid, lost)
	}
	if got := d.Height(); got <= 150 || got >= 300 {
		t.Errorf("the document is %v tall, want the whole picture and two lines of text", got)
	}
	settle(t, d, 0, 1)
	if named(t, d, "cid:1").lost != nil || d.pictures.read != 3*200*150 {
		t.Errorf("laid out again, %d pixels have been decoded, want each picture once", d.pictures.read)
	}
}

func TestADroppedDocumentHoldsNothingAndDecodesAgain(t *testing.T) {
	host := testHost(t)
	d, err := Prepare(context.Background(), Source{HTML: []byte(photos(1, "width:60px;height:40px")), Resources: map[string][]byte{"cid:0": bluePNG(t, 600, 400)}, Look: darkTheme}, host, oneToOne)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got := pixel(t, d, 30, 20); got != blue {
			t.Errorf("draws %v", got)
		}
		if err := d.Drop(); err != nil {
			t.Fatal(err)
		}
		if held := host.Memory.Stats(); held.Live != 0 {
			t.Errorf("dropped, the document holds %+v", held)
		}
	}
}

// A document dropped at any point of a decode leaves nothing in its memory
// once the decode has ended, and Close waits for that, so the memory is
// closed after with nobody writing to it.
func TestADocumentDroppedWhileItsPicturesDecodeLeaksNothing(t *testing.T) {
	picture := bluePNG(t, 1200, 900)
	for i := range 12 {
		mem := new(memory.Shared)
		d, err := Prepare(context.Background(), Source{HTML: []byte(photos(2, "width:300px")), Resources: map[string][]byte{"cid:0": picture, "cid:1": picture}, Look: darkTheme}, Host{Fonts: testHost(t).Fonts, Memory: mem}, oneToOne)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.tile(place{}); err != nil {
			t.Fatal(err)
		}
		switch i % 3 {
		case 1:
			landed(t, d)
		case 2:
			if err := d.Drop(); err != nil {
				t.Fatal(err)
			}
			if got := pixel(t, d, 100, 100); got != blue {
				t.Errorf("shown again, the picture draws %v", got)
			}
		}
		if err := d.Close(); err != nil {
			t.Fatal(err)
		}
		if held := mem.Stats(); held.Live != 0 {
			t.Errorf("closed, the document holds %+v", held)
		}
		if err := mem.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSettlingGivesUpWithItsContext(t *testing.T) {
	d := prepare(t, photos(1, ""), map[string][]byte{"cid:0": bluePNG(t, 200, 150)}, oneToOne)
	d.pictures.bench.working.Lock()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := d.Settle(ctx, image.Rect(0, 0, 1, 1)); !errors.Is(err, context.Canceled) {
		t.Errorf("with a decode under way, settling ends with %v", err)
	}
	d.pictures.bench.working.Unlock()
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAPhotoShowsTurnedAsItRecordsUnlessTheStyleSaysNot(t *testing.T) {
	img := filled(80, 40, color.NRGBA{B: 0xff, A: 0xff})
	for y := range 40 {
		for x := range 40 {
			img.SetNRGBA(x, y, color.NRGBA{R: 0xff, A: 0xff})
		}
	}
	photo := imagedecodetest.OrientedJPEG(t, img, uint16(exif.RightTop))
	d := prepare(t, photos(1, ""), map[string][]byte{"cid:0": photo}, oneToOne)
	if d.Height() != 80 || !near(pixel(t, d, 20, 20), red) || !near(pixel(t, d, 20, 60), blue) {
		t.Errorf("turned a quarter, the photo is %v tall, %v over %v", d.Height(), pixel(t, d, 20, 20), pixel(t, d, 20, 60))
	}
	d = prepare(t, photos(1, "image-orientation:none"), map[string][]byte{"cid:0": photo}, oneToOne)
	if d.Height() != 40 || !near(pixel(t, d, 20, 20), red) || !near(pixel(t, d, 60, 20), blue) {
		t.Errorf("as stored, the photo is %v tall, %v beside %v", d.Height(), pixel(t, d, 20, 20), pixel(t, d, 60, 20))
	}
}

func near(a, b color.RGBA) bool {
	apart := func(x, y uint8) bool { return max(x, y)-min(x, y) > 8 }
	return !apart(a.R, b.R) && !apart(a.G, b.G) && !apart(a.B, b.B)
}

func TestAPictureOfAnotherFormatDoesNotShowWhateverItIsCalled(t *testing.T) {
	bmp := append([]byte("BM"), make([]byte, 60)...)
	d := prepare(t, photos(1, ""), map[string][]byte{"cid:0": bmp}, oneToOne)
	if lost := named(t, d, "cid:0").lost; !errors.Is(lost, imagedecode.ErrNotEmbeddable) {
		t.Errorf("a BMP is let in: %v", lost)
	}
}

// A document laid out again shows the tile it showed last where that tile
// lies, not the top of its new page.
func TestAFittedDocumentDrawsTheTileItDrewLastAtItsOwnRows(t *testing.T) {
	d := prepare(t, `<body style="margin:0"><div style="height:2000px;background:#f00"></div><div style="height:4000px;background:#00f"></div>`, nil, oneToOne)
	if got := pixel(t, d, 10, 2100); got != blue {
		t.Fatalf("row 2100 draws %v", got)
	}
	refit(t, d, Viewport{Width: 300, DPR: 1})
	if got := pixel(t, d, 10, 2100); got != blue {
		t.Errorf("fitted, row 2100 draws %v, want blue", got)
	}
}
