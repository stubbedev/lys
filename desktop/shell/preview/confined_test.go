package preview

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/icc/icctest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/testbuild"

	"github.com/stubbedev/lys/desktop/dochelper/dochelpertest"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
	"github.com/stubbedev/lys/desktop/thumbnail"
)

// A Photoshop document shows as a picture, its merged pixels decoded by
// lys-docthumb rather than in this process; one the helper cannot
// decode fails, one past the pictures' budget is too large, and without
// a thumbnailer to run the helper it does not decode, while a PNG still
// decodes here as before.
func TestAPhotoshopDocumentShowsAsAPictureTheHelperDecodes(t *testing.T) {
	h := newHarness(t)
	dir := t.TempDir()
	img := imagedecodetest.Gradient(37, 11)
	psd := writeFile(t, filepath.Join(dir, "art.psd"), imagedecodetest.PSD(img, imagedecodetest.PSDOptions{Mode: imagedecodetest.PSDRGB, Depth: 8, Compression: imagedecodetest.PSDRLE, Alpha: true}))
	png := writeFile(t, filepath.Join(dir, "plain.png"), pngData(t, gradient(8, 8)))
	damaged := writeFile(t, filepath.Join(dir, "damaged.psd"), []byte("8BPS\x00\x01 nothing more"))
	h.src.Thumbnails = thumbnail.New(thumbnail.Config{DocumentHelper: dochelpertest.Installed(t), MIME: h.src.MIME})
	v := h.view(nil)
	h.show(v, psd)
	if v.Renderer() != Image || v.Shape().Size != image.Pt(37, 11) {
		t.Fatalf("the document shows as %v of %v, want a 37x11 picture", v.Renderer(), v.Shape().Size)
	}
	if got, want := color.RGBAModel.Convert(v.shown.picture.img.At(36, 10)), color.RGBAModel.Convert(img.NRGBAAt(36, 10)); got != want {
		t.Errorf("the corner pixel is %v, want %v", got, want)
	}
	h.show(v, damaged)
	if v.Renderer() != Failed || v.shown.failure != Undecodable {
		t.Errorf("a damaged document shows as %v (%v), want it undecodable", v.Renderer(), v.shown.failure)
	}
	v.Close()
	h.src.Pictures = NewPictures(4 * 37 * 11)
	small := h.view(nil)
	h.show(small, psd)
	if small.Renderer() != Image {
		t.Errorf("a document of exactly the budget shows as %v", small.Renderer())
	}
	small.Close()
	h.src.Pictures = NewPictures(4*37*11 - 4)
	tight := h.view(nil)
	h.show(tight, psd)
	if tight.Renderer() != Failed || tight.shown.failure != TooLarge {
		t.Errorf("a document past the budget shows as %v (%v), want it too large", tight.Renderer(), tight.shown.failure)
	}
	h.src.Pictures, h.src.Thumbnails = NewPictures(PictureBudget), nil
	bare := h.view(nil)
	h.show(bare, psd)
	if bare.Renderer() != Failed || bare.shown.failure != Undecodable {
		t.Errorf("with no helper the document shows as %v (%v), want it undecodable", bare.Renderer(), bare.shown.failure)
	}
	h.show(bare, png)
	if bare.Renderer() != Image {
		t.Errorf("with no helper a PNG shows as %v, want it decoded here", bare.Renderer())
	}
}

// A picture the helper decodes is read into pixels off the Go heap: a
// 1024 x 1024 Photoshop document, 4 MiB of pixels, loads allocating far
// less than that on the heap, however large the fontconfig file the
// helper's documents are drawn with, and its pixels are freed with it.
func TestAPictureTheHelperDecodesLivesOffTheHeap(t *testing.T) {
	var conf strings.Builder
	conf.WriteString("<fontconfig>\n")
	for i := range 4096 {
		fmt.Fprintf(&conf, "<dir>/nonexistent/fonts/%d</dir>\n", i)
	}
	conf.WriteString("</fontconfig>\n")
	t.Setenv("FONTCONFIG_FILE", writeFile(t, filepath.Join(t.TempDir(), "fonts.conf"), []byte(conf.String())))
	h := newHarness(t)
	h.src.Thumbnails = thumbnail.New(thumbnail.Config{DocumentHelper: dochelpertest.Installed(t), MIME: h.src.MIME})
	psd := writeFile(t, filepath.Join(t.TempDir(), "big.psd"), imagedecodetest.PSD(imagedecodetest.Gradient(1024, 1024), imagedecodetest.PSDOptions{Mode: imagedecodetest.PSDRGB, Depth: 8, Compression: imagedecodetest.PSDRLE}))
	var c Content
	got := testbuild.Allocated(func() { c = Load(context.Background(), h.src, Request{Path: psd}) }).Bytes
	if c.renderer != Image {
		t.Fatalf("the document loads as %v (%v)", c.renderer, c.err)
	}
	if got > 1<<20 {
		t.Errorf("loading 4 MiB of pixels allocated %d bytes on the Go heap, want under 1 MiB", got)
	}
	if held := h.src.Pictures.Held(); held != 4*1024*1024 {
		t.Errorf("the budget holds %d bytes, want the picture's %d", held, 4*1024*1024)
	}
	c.picture.free()
	if held := h.src.Pictures.Held(); held != 0 {
		t.Errorf("after the picture is freed the budget holds %d bytes", held)
	}
}

// A camera raw file shows as a picture, the largest one of its photo it
// carries, which lys-docthumb finds and decodes.
func TestACameraRawFileShowsAsItsPicture(t *testing.T) {
	h := newHarness(t)
	h.src.Thumbnails = thumbnail.New(thumbnail.Config{DocumentHelper: dochelpertest.Installed(t), MIME: h.src.MIME})
	cr2 := writeFile(t, filepath.Join(t.TempDir(), "photo.cr2"), imagedecodetest.TIFFRaw("II*\x00", &imagedecodetest.RawIFD{
		Compression: 6, Strip: imagedecodetest.JPEG(48, 32, color.NRGBA{200, 40, 40, 255}),
		Next: &imagedecodetest.RawIFD{JPEG: imagedecodetest.JPEG(12, 8, color.NRGBA{40, 40, 200, 255})},
	}))
	v := h.view(nil)
	h.show(v, cr2)
	if v.Renderer() != Image || v.Shape().Size != image.Pt(48, 32) {
		t.Fatalf("the raw file shows as %v of %v, want its 48x32 picture", v.Renderer(), v.Shape().Size)
	}
}

// A Windows and an Apple icon show as pictures, each its largest, which
// lys-docthumb decodes.
func TestAnIconShowsItsLargestPicture(t *testing.T) {
	h := newHarness(t)
	h.src.Thumbnails = thumbnail.New(thumbnail.Config{DocumentHelper: dochelpertest.Installed(t), MIME: h.src.MIME})
	dir := t.TempDir()
	rgb, mask := imagedecodetest.ICNSRLE(imagedecodetest.Gradient(128, 128))
	for name, data := range map[string][]byte{
		"app.ico":  imagedecodetest.ICO(false, imagedecodetest.DIB(imagedecodetest.Gradient(16, 16), 32), imagedecodetest.PNG(imagedecodetest.Gradient(64, 64))),
		"app.icns": imagedecodetest.ICNS(imagedecodetest.ICNSElement{Type: "icp4", Data: imagedecodetest.PNG(imagedecodetest.Gradient(64, 64))}, imagedecodetest.ICNSElement{Type: "it32", Data: rgb}, imagedecodetest.ICNSElement{Type: "t8mk", Data: mask}),
	} {
		v := h.view(nil)
		h.show(v, writeFile(t, filepath.Join(dir, name), data))
		want := image.Pt(64, 64)
		if name == "app.icns" {
			want = image.Pt(128, 128)
		}
		if v.Renderer() != Image || v.Shape().Size != want {
			t.Errorf("%s shows as %v of %v, want its %v picture", name, v.Renderer(), v.Shape().Size, want)
		}
	}
}

// An OpenEXR and a Radiance picture show as pictures, tone mapped by
// lys-docthumb.
func TestAHighDynamicRangePictureShows(t *testing.T) {
	h := newHarness(t)
	h.src.Thumbnails = thumbnail.New(thumbnail.Config{DocumentHelper: dochelpertest.Installed(t), MIME: h.src.MIME})
	dir := t.TempDir()
	light := make([]imagedecodetest.HDRPixel, 40*24)
	for i := range light {
		v := float32(i%40) / 4
		light[i] = imagedecodetest.HDRPixel{R: v, G: v / 2, B: 1, A: 1}
	}
	for name, data := range map[string][]byte{
		"render.exr": imagedecodetest.EXR(40, 24, light, true, false, imagedecodetest.EXRPIZ),
		"sky.hdr":    imagedecodetest.Radiance(40, 24, light, true),
	} {
		v := h.view(nil)
		h.show(v, writeFile(t, filepath.Join(dir, name), data))
		if v.Renderer() != Image || v.Shape().Size != image.Pt(40, 24) {
			t.Errorf("%s shows as %v of %v, want its 40x24 picture", name, v.Renderer(), v.Shape().Size)
		}
	}
}

// A JPEG 2000 file and a bare codestream show as pictures, which
// lys-docthumb decodes.
func TestAJPEG2000PictureShows(t *testing.T) {
	h := newHarness(t)
	h.src.Thumbnails = thumbnail.New(thumbnail.Config{DocumentHelper: dochelpertest.Installed(t), MIME: h.src.MIME})
	dir := t.TempDir()
	img := imagedecodetest.Gradient(40, 24)
	comps := make([][]int, 3)
	for k := range comps {
		comps[k] = make([]int, 40*24)
		for i := range comps[k] {
			comps[k][i] = int(img.Pix[4*i+k])
		}
	}
	for name, data := range map[string][]byte{
		"scan.jp2":  imagedecodetest.JP2(40, 24, comps, imagedecodetest.JP2Options{Colour: 16, Levels: 2, RCT: true}),
		"frame.jpx": imagedecodetest.JP2(40, 24, comps, imagedecodetest.JP2Options{Colour: 16, Brand: "jpx "}),
		"tile.j2k":  imagedecodetest.JP2(40, 24, comps, imagedecodetest.JP2Options{Codestream: true, Levels: 1}),
	} {
		v := h.view(nil)
		h.show(v, writeFile(t, filepath.Join(dir, name), data))
		if v.Renderer() != Image || v.Shape().Size != image.Pt(40, 24) {
			t.Errorf("%s shows as %v of %v, want its 40x24 picture", name, v.Renderer(), v.Shape().Size)
		}
	}
}

// A DirectDraw Surface shows as a picture, its largest level, which
// lys-docthumb decodes.
func TestADirectDrawSurfaceShows(t *testing.T) {
	h := newHarness(t)
	h.src.Thumbnails = thumbnail.New(thumbnail.Config{DocumentHelper: dochelpertest.Installed(t), MIME: h.src.MIME})
	block := []byte{0, 0xf8, 0x1f, 0, 0x1b, 0x1b, 0x1b, 0x1b}
	var blocks []byte
	for range 10 * 6 {
		blocks = append(blocks, block...)
	}
	v := h.view(nil)
	h.show(v, writeFile(t, filepath.Join(t.TempDir(), "albedo.dds"), imagedecodetest.DDS(40, 24, imagedecodetest.DDSFormat{FourCC: "DXT1"}, blocks)))
	if v.Renderer() != Image || v.Shape().Size != image.Pt(40, 24) {
		t.Errorf("the surface shows as %v of %v, want its 40x24 picture", v.Renderer(), v.Shape().Size)
	}
}

// A KTX 1 or 2 texture shows as a picture by its type, and a PowerVR
// texture, which has no type, by its name and magic, each decoded by
// lys-docthumb; a file named like a PowerVR texture that is none does
// not show as a picture.
func TestAKhronosOrPowerVRTextureShows(t *testing.T) {
	h := newHarness(t)
	h.src.Thumbnails = thumbnail.New(thumbnail.Config{DocumentHelper: dochelpertest.Installed(t), MIME: h.src.MIME})
	dir := t.TempDir()
	block := []byte{0x82, 0x41, 0x23, 0x4f, 0x9a, 0xbc, 0xde, 0xf0}
	var blocks []byte
	for range 10 * 6 {
		blocks = append(blocks, block...)
	}
	for name, data := range map[string][]byte{
		"wall.ktx":  imagedecodetest.KTX1(40, 24, 0, 0, 0x9274, nil, blocks),
		"wall.ktx2": imagedecodetest.KTX2(40, 24, 147, imagedecodetest.KTX2Zstd, blocks),
		"wall.pvr":  imagedecodetest.PVR(40, 24, 22, 0, nil, blocks),
	} {
		v := h.view(nil)
		h.show(v, writeFile(t, filepath.Join(dir, name), data))
		if v.Renderer() != Image || v.Shape().Size != image.Pt(40, 24) {
			t.Errorf("%s shows as %v of %v, want its 40x24 picture", name, v.Renderer(), v.Shape().Size)
		}
	}
	v := h.view(nil)
	h.show(v, writeFile(t, filepath.Join(dir, "notes.pvr"), []byte("plain notes, not a texture")))
	if v.Renderer() == Image {
		t.Error("a file named like a PowerVR texture that is none shows as a picture")
	}
}

// An ASTC file shows as a picture, which lys-docthumb decodes, as do
// ASTC and PVRTC textures in a PowerVR container.
func TestAnASTCOrPVRTCTextureShows(t *testing.T) {
	h := newHarness(t)
	h.src.Thumbnails = thumbnail.New(thumbnail.Config{DocumentHelper: dochelpertest.Installed(t), MIME: h.src.MIME})
	dir := t.TempDir()
	void := []byte{0xfc, 0xfd, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x00, 0x80, 0x00, 0x00, 0xff, 0xff}
	var astc, pvrtc []byte
	for range 10 * 6 {
		astc = append(astc, void...)
	}
	for range 8 * 4 * 2 {
		pvrtc = append(pvrtc, 0x1b, 0x1b, 0x1b, 0x1b, 0x00, 0xfc, 0x1f, 0x80)
	}
	for name, c := range map[string]struct {
		data []byte
		size image.Point
	}{
		"tile.astc":      {imagedecodetest.ASTC(4, 4, 40, 24, astc), image.Pt(40, 24)},
		"tile-astc.pvr":  {imagedecodetest.PVR(40, 24, 27, 0, nil, astc), image.Pt(40, 24)},
		"tile-pvrtc.pvr": {imagedecodetest.PVR(32, 16, 3, 0, nil, pvrtc), image.Pt(32, 16)},
	} {
		v := h.view(nil)
		h.show(v, writeFile(t, filepath.Join(dir, name), c.data))
		if v.Renderer() != Image || v.Shape().Size != c.size {
			t.Errorf("%s shows as %v of %v, want its %v picture", name, v.Renderer(), v.Shape().Size, c.size)
		}
	}
}

// The small picture formats show as pictures, which lys-docthumb
// decodes: QOI, SGI, PCX, X pixmaps and X bitmaps.
func TestASmallFormatPictureShows(t *testing.T) {
	h := newHarness(t)
	h.src.Thumbnails = thumbnail.New(thumbnail.Config{DocumentHelper: dochelpertest.Installed(t), MIME: h.src.MIME})
	dir := t.TempDir()
	img := imagedecodetest.Gradient(40, 24)
	plane := make([]uint16, 40*24)
	for i := range plane {
		plane[i] = uint16(img.Pix[4*i])
	}
	row := strings.Repeat("a", 40)
	rows := make([]string, 24)
	for i := range rows {
		rows[i] = row
	}
	for name, data := range map[string][]byte{
		"photo.qoi": imagedecodetest.QOI(img),
		"photo.sgi": imagedecodetest.SGI(40, 24, 1, true, plane, plane, plane),
		"photo.rgb": imagedecodetest.SGI(40, 24, 1, false, plane),
		"photo.pcx": imagedecodetest.PCX(40, 24, 8, 3, func(x, y, p int) int { return int(img.Pix[4*(y*40+x)+p]) }, nil, nil),
		"icon.xpm":  imagedecodetest.XPM([][2]string{{"a", "c #336699"}}, rows...),
		"icon.xbm":  imagedecodetest.XBM(40, 24, false, func(x, y int) bool { return x == y }),
	} {
		v := h.view(nil)
		h.show(v, writeFile(t, filepath.Join(dir, name), data))
		if v.Renderer() != Image || v.Shape().Size != image.Pt(40, 24) {
			t.Errorf("%s shows as %v of %v, want its 40x24 picture", name, v.Renderer(), v.Shape().Size)
		}
	}
}

// A DNG shows its raw image developed, at its full size, rather than
// the smaller preview it carries.
func TestADNGShowsItsDevelopedPicture(t *testing.T) {
	h := newHarness(t)
	h.src.Thumbnails = thumbnail.New(thumbnail.Config{DocumentHelper: dochelpertest.Installed(t), MIME: h.src.MIME})
	samples := make([]uint16, 40*24)
	for i := range samples {
		samples[i] = uint16(256 + i%40*50)
	}
	dng := imagedecodetest.DNG(imagedecodetest.DNGOptions{
		W: 40, H: 24, Bits: 12, Samples: samples, CFA: "RGGB", Black: 256, White: 4095, Lossless: true,
		ColorMatrix1: []float64{0.9, -0.3, -0.1, -0.4, 1.3, 0.1, -0.1, 0.2, 0.6}, Illuminant1: 21, Neutral: []float64{0.5, 1, 0.7},
		Preview: imagedecodetest.JPEG(20, 12, color.NRGBA{200, 40, 40, 255}),
	})
	v := h.view(nil)
	h.show(v, writeFile(t, filepath.Join(t.TempDir(), "shot.dng"), dng))
	if v.Renderer() != Image || v.Shape().Size != image.Pt(40, 24) {
		t.Errorf("the DNG shows as %v of %v, want its developed 40x24 picture", v.Renderer(), v.Shape().Size)
	}
}

// A picture whose colour profile is of tables shows converted by
// lys-docthumb, which alone parses such a profile, and without a helper
// does not decode; one of a matrix profile converts here.
func TestAPictureOfATableProfileShowsAsTheHelperConvertsIt(t *testing.T) {
	h := newHarness(t)
	dir := t.TempDir()
	in := color.NRGBA{51, 128, 204, 255}
	pic := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := 0; i < len(pic.Pix); i += 4 {
		pic.Pix[i], pic.Pix[i+1], pic.Pix[i+2], pic.Pix[i+3] = in.R, in.G, in.B, in.A
	}
	table := icctest.Table{Inputs: 3, Grid: 2, Entries: 2, Points: func(in []float64) [3]float64 { return [3]float64{in[1], 0.5, 0.5} }}
	tablePNG := writeFile(t, filepath.Join(dir, "table.png"), imagedecodetest.PNGWithICC(pic, icctest.Profile("RGB ", "Lab ", icctest.Tag{Sig: "A2B0", Body: table.Lut16()})))
	c := icctest.SRGBColorants
	matrixPNG := writeFile(t, filepath.Join(dir, "matrix.png"), imagedecodetest.PNGWithICC(pic, icctest.Profile("RGB ", "XYZ ", icctest.Shaper(c[0], c[1], c[2], icctest.Gamma(1.8))...)))
	h.src.Thumbnails = thumbnail.New(thumbnail.Config{DocumentHelper: dochelpertest.Installed(t), MIME: h.src.MIME})
	v := h.view(nil)
	h.show(v, tablePNG)
	if v.Renderer() != Image {
		t.Fatalf("the picture shows as %v", v.Renderer())
	}
	if got := color.NRGBAModel.Convert(v.shown.picture.img.At(1, 1)).(color.NRGBA); max(got.R, got.G, got.B)-min(got.R, got.G, got.B) > 3 || got.G < 112 || got.G > 128 {
		t.Errorf("a picture whose table makes its green the lightness shows %v, want a grey of about L 50", got)
	}
	h.show(v, matrixPNG)
	if got := color.NRGBAModel.Convert(v.shown.picture.img.At(1, 1)).(color.NRGBA); v.Renderer() != Image || got == in {
		t.Errorf("a picture of a gamma 1.8 profile shows as %v, %v, want it converted", v.Renderer(), got)
	}
	v.Close()
	h.src.Thumbnails = nil
	bare := h.view(nil)
	h.show(bare, tablePNG)
	if bare.Renderer() != Failed || bare.shown.failure != Undecodable {
		t.Errorf("with no helper the picture shows as %v (%v), want it undecodable", bare.Renderer(), bare.shown.failure)
	}
	h.show(bare, matrixPNG)
	if bare.Renderer() != Image {
		t.Errorf("with no helper a picture of a matrix profile shows as %v, want it converted here", bare.Renderer())
	}
}

// A picture in memory of a profile of tables, and a CMYK TIFF file, show
// as the helper decodes them, a JPEG of a table turned as its EXIF
// orientation shows it; a picture of a damaged profile shows as stored
// here, and the log names the file.
func TestPicturesOnlyTheHelperShowsShowThroughIt(t *testing.T) {
	h := newHarness(t)
	dir := t.TempDir()
	in := color.NRGBA{51, 128, 204, 255}
	pic := image.NewNRGBA(image.Rect(0, 0, 8, 4))
	for i := 0; i < len(pic.Pix); i += 4 {
		pic.Pix[i], pic.Pix[i+1], pic.Pix[i+2], pic.Pix[i+3] = in.R, in.G, in.B, in.A
	}
	table := icctest.Table{Inputs: 3, Grid: 2, Entries: 2, Points: func(in []float64) [3]float64 { return [3]float64{in[1], 0.5, 0.5} }}
	tableProfile := icctest.Profile("RGB ", "Lab ", icctest.Tag{Sig: "A2B0", Body: table.Lut16()})
	tablePNG := imagedecodetest.PNGWithICC(pic, tableProfile)
	cmyk := image.NewCMYK(image.Rect(0, 0, 4, 4))
	cmykTIFF := writeFile(t, filepath.Join(dir, "cmyk.tif"), imagedecodetest.CMYKTIFF(cmyk, imagedecodetest.CMYKTIFFOptions{Compression: 1}))
	turned := writeFile(t, filepath.Join(dir, "turned.jpg"), imagedecodetest.AfterSOI(imagedecodetest.OrientedJPEG(t, pic, 6), imagedecodetest.ICCSegments(tableProfile, 1000)...))
	c := icctest.SRGBColorants
	damaged := writeFile(t, filepath.Join(dir, "damaged.png"), imagedecodetest.PNGWithICC(pic, icctest.Profile("RGB ", "XYZ ", icctest.Shaper(c[0], c[1], c[2], icctest.Gamma(1.8))...)[:200]))
	h.src.Thumbnails = thumbnail.New(thumbnail.Config{DocumentHelper: dochelpertest.Installed(t), MIME: h.src.MIME})
	v := h.view(func(c *Config) { c.Open = func(string) {} })
	v.ShowPicture(Memory{Name: "copied", Read: func() ([]byte, error) { return tablePNG, nil }})
	h.until("the picture in memory", func() bool { return v.Renderer() != Loading })
	if got := color.NRGBAModel.Convert(v.shown.picture.img.At(1, 1)).(color.NRGBA); v.Renderer() != Image || got.G < 112 || got.G > 128 {
		t.Errorf("a picture in memory of a table shows as %v, %v, want the grey its table makes", v.Renderer(), got)
	}
	h.show(v, cmykTIFF)
	if v.Renderer() != Image {
		t.Fatalf("a CMYK TIFF shows as %v: %v", v.Renderer(), v.shown.err)
	}
	if got := color.NRGBAModel.Convert(v.shown.picture.img.At(1, 1)).(color.NRGBA); v.Renderer() != Image || got != (color.NRGBA{255, 255, 255, 255}) {
		t.Errorf("a CMYK TIFF of no ink shows as %v, %v, want white", v.Renderer(), got)
	}
	h.show(v, turned)
	if v.Renderer() != Image || v.Shape().Size != image.Pt(4, 8) {
		t.Errorf("a turned JPEG of a table shows as %v of %v, want 4x8", v.Renderer(), v.Shape().Size)
	}
	logged := logtest.Capture(t)
	h.show(v, damaged)
	if got := color.NRGBAModel.Convert(v.shown.picture.img.At(1, 1)).(color.NRGBA); v.Renderer() != Image || got != in {
		t.Errorf("a picture of a damaged profile shows as %v, %v, want %v as stored", v.Renderer(), got, in)
	}
	if said := logged.String(); !strings.Contains(said, damaged) || !strings.Contains(said, "colour profile is damaged") {
		t.Errorf("the log says %q, want the damaged profile of %s", said, damaged)
	}
}
