package avif

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// shownRef is the reference of what a fixture's frame shows: its
// shown PNG where transforms change it, its converted one otherwise.
func shownRef(t *testing.T, name string) image.Image {
	t.Helper()
	if _, err := os.Stat(filepath.Join("testdata", "ref", name+".shown.png")); err == nil {
		return loadPNG(t, name+".shown")
	}
	return loadPNG(t, name)
}

// stillFixtures are the fixtures that show one picture.
var stillFixtures = []string{
	"alpha-10", "alpha-420", "alpha-premultiplied", "chroma-derived", "grid", "lossless-alpha", "mirrored",
	"progressive", "transformed", "ycgco", "yuv400-10-limited", "yuv400-8", "yuv420-8-bt601",
	"yuv420-8-bt709-limited", "yuv422-10-bt2020-limited", "yuv444-12-bt709",
}

// Every still fixture decodes to exactly what libavif shows of it:
// dav1d's planes, bit-exact, converted as libavif converts them and
// shown through its clean aperture, rotation and mirror. Lossy and
// lossless alike match to the bit, since neither the decode nor the
// conversion rounds unlike libavif's, so no tolerance is allowed.
func TestStillsDecodeAsLibavifShowsThem(t *testing.T) {
	for _, name := range stillFixtures {
		data := fixture(t, name+".avif")
		img, err := Decode(data)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		fp := loadPlanes(t, name+"-0")
		sameImage(t, name, img, shownRef(t, name+"-0"), fp.premultiplied)
		cfg, err := DecodeConfig(data)
		if err != nil || cfg.Width != img.Bounds().Dx() || cfg.Height != img.Bounds().Dy() || cfg.ColorModel != img.ColorModel() {
			t.Errorf("%s: DecodeConfig %+v (%v) for a %T of %v", name, cfg, err, img, img.Bounds())
		}
	}
}

// A sequence decodes to every frame libavif shows of it, alpha and
// all, to the bit, each lasting its sample's duration, the whole
// played as often as its edit list repeats; Decode shows its first.
func TestASequenceDecodesAsLibavifShowsIt(t *testing.T) {
	a, err := DecodeAnimation(fixture(t, "animated.avif"))
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{100 * time.Millisecond, 300 * time.Millisecond, 200 * time.Millisecond}
	if len(a.Frames) != len(want) || a.Loops != 3 {
		t.Fatalf("%d frames played %d times, want %d played 3 times", len(a.Frames), a.Loops, len(want))
	}
	for i, f := range a.Frames {
		name := fmt.Sprintf("animated-%d", i)
		sameImage(t, name, f.Image, loadPNG(t, name), false)
		if f.Duration != want[i] {
			t.Errorf("frame %d lasts %v, want %v", i, f.Duration, want[i])
		}
	}
	still, err := DecodeAnimation(fixture(t, "grid.avif"))
	if err != nil || len(still.Frames) != 1 || still.Loops != 1 {
		t.Errorf("a still decodes as an animation of %+v: %v", still, err)
	}
}

// The first frame of a sequence is what Decode shows of it, alpha and
// all, as libavif shows it.
func TestASequenceDecodesToItsFirstFrame(t *testing.T) {
	img, err := Decode(fixture(t, "animated.avif"))
	if err != nil {
		t.Fatal(err)
	}
	sameImage(t, "animated", img, loadPNG(t, "animated-0"), false)
}

// A file without a thumbnail has none to decode; one built with a
// thumbnail item decodes that, not its primary item.
func TestThumbnailsDecode(t *testing.T) {
	if _, ok, err := DecodeThumbnail(fixture(t, "grid.avif")); ok || err != nil {
		t.Errorf("grid.avif has a thumbnail: %v, %v", ok, err)
	}
	big, small := codedItem(t, "grid.avif", 2), codedItem(t, "yuv420-8-bt601.avif", 1)
	data := heifFile(1, []testItem{
		{id: 1, typ: "av01", data: big, props: []testProp{ispeProp(64, 64), av1CProp}},
		{id: 2, typ: "av01", data: small, props: []testProp{ispeProp(37, 23), av1CProp}},
	}, []testRef{{"thmb", 2, []uint16{1}}})
	thumb, ok, err := DecodeThumbnail(data)
	if err != nil || !ok {
		t.Fatalf("the built file's thumbnail: %v, %v", ok, err)
	}
	if thumb.Bounds().Size() != image.Pt(37, 23) {
		t.Errorf("the thumbnail decodes to %v", thumb.Bounds())
	}
	if img, err := Decode(data); err != nil || img.Bounds().Size() != image.Pt(64, 64) {
		t.Errorf("the primary item decodes to %v: %v", img, err)
	}
}

// An item whose lsel selects a layer decodes every layer up to it and
// shows that one: the progressive fixture's first layer is a 64x64
// picture of its own, the one a1lx sizes.
func TestASelectedLayerDecodes(t *testing.T) {
	layers := codedItem(t, "progressive.avif", 1)
	lx := mkbox("a1lx", []byte{0}, be16(0xdc), be16(0), be16(0))
	data := heifFile(1, []testItem{{id: 1, typ: "av01", data: layers, props: []testProp{
		ispeProp(64, 64), av1CProp, {box: lx}, {box: mkbox("lsel", be16(0)), essential: true},
	}}}, nil)
	img, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Size() != image.Pt(64, 64) {
		t.Errorf("layer 0 decodes to %v", img.Bounds())
	}
	data = heifFile(1, []testItem{{id: 1, typ: "av01", data: layers[:0xdc], props: []testProp{
		ispeProp(64, 64), av1CProp, {box: mkbox("lsel", be16(1)), essential: true},
	}}}, nil)
	if _, err := Decode(data); err == nil || !strings.Contains(err.Error(), "spatial layer 1") {
		t.Errorf("a layer the data lacks decodes: %v", err)
	}
}

// codedItem is the data of item id of a fixture.
func codedItem(t *testing.T, name string, id uint32) []byte {
	t.Helper()
	f, err := parseFile(fixture(t, name))
	if err != nil {
		t.Fatal(err)
	}
	b, err := f.meta.data(f.data, f.meta.byID[id])
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A picture whose stream does not decode, or decodes unlike its
// container says, fails with an error saying which item; a frame
// larger than its ispe fails before dav1d allocates for it; and a
// stream cut short fails without panicking.
func TestUndecodablePicturesFail(t *testing.T) {
	small := codedItem(t, "yuv420-8-bt601.avif", 1)
	for name, c := range map[string]struct {
		data []byte
		want string
	}{
		"a size unlike ispe": {heifFile(1, []testItem{{id: 1, typ: "av01", data: small, props: []testProp{ispeProp(64, 64), av1CProp}}}, nil), "ispe says 64x64"},
		"a frame past ispe":  {heifFile(1, []testItem{{id: 1, typ: "av01", data: small, props: []testProp{ispeProp(16, 16), av1CProp}}}, nil), "exceeds the limit of 256 pixels"},
		"a depth unlike av1C": {heifFile(1, []testItem{{id: 1, typ: "av01", data: small, props: []testProp{
			ispeProp(37, 23), {box: mkbox("av1C", []byte{0x81, 0x00, 0x4c, 0x00}), essential: true},
		}}}, nil), "av1C says 10 bits"},
		"garbage": {heifFile(1, []testItem{{id: 1, typ: "av01", data: []byte("not an AV1 stream"), props: []testProp{ispeProp(37, 23), av1CProp}}}, nil), "item 1"},
	} {
		_, err := Decode(c.data)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want an error saying %q", name, err, c.want)
		}
	}
	data := fixture(t, "alpha-420.avif")
	for n := 0; n < len(data); n += 7 {
		cut := slices.Clone(data[:n])
		if _, err := Decode(cut); err == nil {
			t.Fatalf("alpha-420.avif cut to %d bytes decodes", n)
		}
	}
	if _, err := Decode([]byte("GIF89a")); !errors.Is(err, ErrMalformed) {
		t.Errorf("a GIF decodes with %v", err)
	}
}

// An alpha plane coded in limited range widens to full range as
// libavif's avifLimitedToFullY widens it, and one sized unlike its
// colour picture is refused.
func TestLimitedRangeAlphaWidens(t *testing.T) {
	for _, c := range []struct {
		v, want uint16
		depth   int
	}{{16, 0, 8}, {235, 255, 8}, {128, 130, 8}, {0, 0, 8}, {255, 255, 8}, {64, 0, 10}, {940, 1023, 10}, {3760, 4095, 12}} {
		if got := limitedToFull(c.v, c.depth); got != c.want {
			t.Errorf("limitedToFull(%d, %d) = %d, want %d", c.v, c.depth, got, c.want)
		}
	}
	color := planes{width: 2, height: 1, depth: 8}
	alpha := planes{width: 2, height: 1, depth: 8, pix: [3][]uint16{{16, 235}}, stride: [3]int{2}}
	a, err := alphaOf(alpha, signal{}, &color)
	if err != nil || !slices.Equal(a.pix, []uint16{0, 255}) {
		t.Errorf("a limited-range alpha plane widens to %v: %v", a, err)
	}
	alpha.width = 3
	if _, err := alphaOf(alpha, signal{fullRange: true}, &color); !errors.Is(err, ErrMalformed) {
		t.Errorf("an alpha plane of another size: %v", err)
	}
}
