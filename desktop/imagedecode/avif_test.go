package imagedecode

import (
	"bytes"
	"image"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
)

// An AVIF picture libheif wrote decodes from a file and from bytes, its
// MIME type and extension among the formats', and sizes before it
// decodes as the image it decodes to.
//
// The AVIF fixtures besides halves.avif: animated.avif is lib/avif's
// (lib/avif/testdata/README.md), three 32x24 frames of 100, 300 and 200
// ms with alpha, played three times; thumbnailed.avif is a 2048x1024
// red to blue gradient with a 256x128 thumbnail item, written by
// libheif 1.23.7 with libaom:
//
//	magick -size 2048x1024 gradient:red-blue -depth 8 PNG24:big.png
//	heif-enc --avif -q 30 -t 256 -o thumbnailed.avif big.png
func TestAVIFPicturesDecode(t *testing.T) {
	data, err := os.ReadFile(fixture(t, "halves.avif"))
	if err != nil {
		t.Fatal(err)
	}
	fromFile, err := Open(fixture(t, "halves.avif"))
	if err != nil {
		t.Fatal(err)
	}
	fromBytes, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, img := range []image.Image{fromFile, fromBytes} {
		if img.Bounds() != image.Rect(0, 0, 64, 48) || !near(rgba(img, 4, 24), red) || !near(rgba(img, 59, 24), blue) {
			t.Errorf("halves.avif decodes %v as %v then %v", img.Bounds(), rgba(img, 4, 24), rgba(img, 59, 24))
		}
	}
	if !slices.Contains(Types(), mediatype.AVIF) || !slices.Contains(Extensions(), "avif") {
		t.Error("AVIF is not among the formats decoded")
	}
	mimeType, need, err := MeasureData(data)
	if err != nil || mimeType != mediatype.AVIF || need < 64*48*4 {
		t.Errorf("halves.avif measures as %s of %d bytes: %v", mimeType, need, err)
	}
	cut := data[:len(data)*2/3]
	if img, err := Decode(cut); err == nil {
		t.Errorf("halves.avif cut short decodes to %v", img.Bounds())
	}
}

// A file whose major brand is the generic mif1 that names avif among its
// compatible brands, which the HEIF decoder's magic matches first,
// decodes as AVIF.
func TestAGenericBrandedAVIFDecodesAsAVIF(t *testing.T) {
	data, err := os.ReadFile(fixture(t, "halves.avif"))
	if err != nil {
		t.Fatal(err)
	}
	generic := slices.Clone(data)
	copy(generic[8:12], "mif1")
	img, err := Decode(generic)
	if err != nil || img.Bounds() != image.Rect(0, 0, 64, 48) {
		t.Fatalf("a mif1 AVIF decodes to %v: %v", img, err)
	}
	if mimeType, _, err := MeasureData(generic); err != nil || mimeType != mediatype.AVIF {
		t.Errorf("a mif1 AVIF measures as %q: %v", mimeType, err)
	}
}

// DecodeBytes covers what decoding an AVIF picture allocates, without
// overstating it past three times and its decoder's own share.
func TestDecodeBytesCoversAVIF(t *testing.T) {
	for _, name := range []string{"halves.avif", "thumbnailed.avif"} {
		est, err := DecodeBytes(fixture(t, name))
		if err != nil {
			t.Fatal(err)
		}
		got := allocated(t, func() error { _, err := Open(fixture(t, name)); return err })
		if est < got || est > 3*got+avifStreamBytes {
			t.Errorf("%s: estimated %d bytes, the decode allocated %d", name, est, got)
		}
	}
}

// An AVIF sequence is an animation: sized before it decodes, covering
// what decoding every frame allocates, and decoded to a
// render.Animation of its frames, delays and plays; a still AVIF is
// none and decodes as the still it is.
func TestAnAVIFSequenceIsAnAnimation(t *testing.T) {
	data, err := os.ReadFile(fixture(t, "animated.avif"))
	if err != nil {
		t.Fatal(err)
	}
	est, animated, err := AnimationBytes(bytes.NewReader(data))
	if err != nil || !animated {
		t.Fatalf("AnimationBytes = %d, %v, %v; want an animation", est, animated, err)
	}
	var img image.Image
	got := allocated(t, func() error {
		var err error
		img, err = DecodeAnimation(data)
		return err
	})
	a, ok := img.(*render.Animation)
	if !ok || a.Len() != 3 || a.Loops() != 3 {
		t.Fatalf("animated.avif decodes as %T %+v", img, img)
	}
	for i, want := range []time.Duration{100 * time.Millisecond, 300 * time.Millisecond, 200 * time.Millisecond} {
		if a.Delay(i) != want || a.Frames()[i].Bounds() != image.Rect(0, 0, 32, 24) {
			t.Errorf("frame %d shows %v for %v", i, a.Frames()[i].Bounds(), a.Delay(i))
		}
	}
	if est < got || est > 3*got {
		t.Errorf("estimated %d bytes, decoding every frame allocated %d", est, got)
	}
	still, err := os.ReadFile(fixture(t, "halves.avif"))
	if err != nil {
		t.Fatal(err)
	}
	if n, animated, err := AnimationBytes(bytes.NewReader(still)); animated || err != nil {
		t.Errorf("a still AVIF is an animation of %d bytes: %v", n, err)
	}
	if img, err := DecodeAnimation(still); err != nil || img.Bounds() != image.Rect(0, 0, 64, 48) {
		t.Errorf("a still AVIF decodes as %T: %v", img, err)
	}
	if n, animated, err := AnimationBytes(bytes.NewReader(data[:200])); animated || err != nil {
		t.Errorf("a sequence cut short is an animation of %d bytes: %v", n, err)
	}
}

// A large AVIF picture with a thumbnail item stands in as that
// thumbnail while it decodes, when the thumbnail is at least a quarter
// as wide as the picture shows; a small one or one without a
// thumbnail has no stand-in.
func TestAnAVIFThumbnailStandsIn(t *testing.T) {
	var mem memory.Shared
	stand, ok, err := OpenStandIn(&mem, fixture(t, "thumbnailed.avif"), image.Pt(1024, 1024))
	if err != nil || !ok {
		t.Fatalf("thumbnailed.avif has no stand-in: %v", err)
	}
	if stand.Size != image.Pt(2048, 1024) || stand.Image.Bounds() != image.Rect(0, 0, 256, 128) {
		t.Errorf("the stand-in is %v for a picture of %v", stand.Image.Bounds(), stand.Size)
	}
	if err := stand.Free(); err != nil {
		t.Error(err)
	}
	if _, ok, err := OpenStandIn(&mem, fixture(t, "thumbnailed.avif"), image.Pt(4096, 4096)); ok || err != nil {
		t.Errorf("a thumbnail an eighth as wide as the picture shows stands in: %v", err)
	}
	if _, ok, err := OpenStandIn(&mem, fixture(t, "halves.avif"), image.Pt(64, 64)); ok || err != nil {
		t.Errorf("a small AVIF has a stand-in: %v", err)
	}
}
