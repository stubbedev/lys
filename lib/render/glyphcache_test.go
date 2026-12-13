package render

import (
	"bytes"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

// TestGlyphAtlasWarmDrawMatchesCold pins the atlas's core promise: a
// draw served from the cache produces the identical canvas a fresh
// rasterization produces, for both the outline masks and the tinted
// blit.
func TestGlyphAtlasWarmDrawMatchesCold(t *testing.T) {
	tf := testTypeface(t)
	s := tf.Shape("atlas warm/cold", 16)

	cvCold, dataCold := newTestCanvas(300, 40)
	glyphs.DropAll()
	tf.Draw(cvCold, s, 4, 30, RGB(255, 255, 255))

	cvWarm, dataWarm := newTestCanvas(300, 40)
	tf.Draw(cvWarm, s, 4, 30, RGB(255, 255, 255)) // every glyph a cache hit

	if !bytes.Equal(dataCold, dataWarm) {
		t.Fatal("warm draw differs from the cold rasterization")
	}

	// The same cached masks tint to a different color untouched: the
	// blit applies the color, the cache stays colorless.
	cvRed, dataRed := newTestCanvas(300, 40)
	tf.Draw(cvRed, s, 4, 30, RGB(255, 0, 0))
	if bytes.Equal(dataRed, dataWarm) {
		t.Fatal("a second color reused the first color's pixels")
	}
	cold, _ := inkBounds(dataCold, Stride(300), 300, 40)
	red, _ := inkBounds(dataRed, Stride(300), 300, 40)
	if cold != red {
		t.Errorf("ink bounds moved between colors: %v vs %v", cold, red)
	}
}

func TestGlyphAtlasReuse(t *testing.T) {
	tf := testTypeface(t)

	t.Run("repeat draws add no entries", func(t *testing.T) {
		glyphs.DropAll()
		cv, _ := newTestCanvas(300, 40)
		tf.Draw(cv, tf.Shape("reuse", 16), 4, 30, RGB(255, 255, 255))
		afterOne := glyphs.Len()
		for range 5 {
			cv2, _ := newTestCanvas(300, 40)
			tf.Draw(cv2, tf.Shape("reuse", 16), 4, 30, RGB(255, 255, 255))
		}
		if glyphs.Len() != afterOne {
			t.Errorf("repeat draws grew the atlas from %d to %d entries", afterOne, glyphs.Len())
		}
	})

	t.Run("integer pen offsets share entries", func(t *testing.T) {
		glyphs.DropAll()
		cv, _ := newTestCanvas(320, 40)
		tf.Draw(cv, tf.Shape("aa", 16), 4, 30, RGB(255, 255, 255))
		n := glyphs.Len()
		tf.Draw(cv, tf.Shape("aa", 16), 5, 30, RGB(255, 255, 255)) // +1 px
		tf.Draw(cv, tf.Shape("aa", 16), 9, 31, RGB(255, 255, 255)) // +1 px down
		if glyphs.Len() != n {
			t.Errorf("whole-pixel offsets grew the atlas from %d to %d", n, glyphs.Len())
		}
	})

	t.Run("subpixel offsets quantize into buckets", func(t *testing.T) {
		glyphs.DropAll()
		// Fractional pens arise inside the line (advances are
		// 26.6), so exercise cachedOutlineRaster at fractional x
		// directly: 4.25 and 4.29 land in one bucket, 4.0 in
		// another, and the atlas grows by two entries total.
		s := tf.Shape("b", 16)
		gid := s.runs[0].out.Glyphs[0].GlyphID
		scale := 16.0 / tf.upem
		cachedOutlineRaster(GlyphPen{Face: tf, GID: gid, Scale: scale, X: 4.0, Y: 30.0})
		n := glyphs.Len()
		cachedOutlineRaster(GlyphPen{Face: tf, GID: gid, Scale: scale, X: 4.25, Y: 30.0})
		cachedOutlineRaster(GlyphPen{Face: tf, GID: gid, Scale: scale, X: 4.27, Y: 30.0})
		cachedOutlineRaster(GlyphPen{Face: tf, GID: gid, Scale: scale, X: 4.29, Y: 30.0})
		if got := glyphs.Len() - n; got != 1 {
			t.Errorf("nearby fractional offsets produced %d entries, want 1 (one bucket)", got)
		}
	})

	t.Run("a bucket's mask does not depend on the pen that filled it", func(t *testing.T) {
		s := tf.Shape("b", 16)
		gid := s.runs[0].out.Glyphs[0].GlyphID
		scale := 16.0 / tf.upem
		glyphs.DropAll()
		first, _ := cachedOutlineRaster(GlyphPen{Face: tf, GID: gid, Scale: scale, X: 4.26, Y: 30.0})
		glyphs.DropAll()
		cachedOutlineRaster(GlyphPen{Face: tf, GID: gid, Scale: scale, X: 4.49, Y: 30.0})
		glyphs.DropAll()
		second, _ := cachedOutlineRaster(GlyphPen{Face: tf, GID: gid, Scale: scale, X: 4.49, Y: 30.0})
		if !bytes.Equal(first.mask, second.mask) || first.ox != second.ox || first.w != second.w {
			t.Error("two pens in one bucket rasterized different masks: the cache keeps whichever came first")
		}
		glyphs.DropAll()
		other, _ := cachedOutlineRaster(GlyphPen{Face: tf, GID: gid, Scale: scale, X: 4.51, Y: 30.0})
		if bytes.Equal(first.mask, other.mask) {
			t.Error("pens in different buckets share one mask: the bucket offset is not applied")
		}
	})

	t.Run("device scale changes the key", func(t *testing.T) {
		glyphs.DropAll()
		data := make([]byte, Stride(320)*40)
		cv2x := NewScaled(data, Stride(320), 320, 40, DeviceScale{Num: 2, Denom: 1})
		tf.Draw(cv2x, tf.Shape("s", 16), 4, 30, RGB(255, 255, 255))
		n := glyphs.Len()
		cv1x, _ := newTestCanvas(320, 40)
		tf.Draw(cv1x, tf.Shape("s", 16), 4, 30, RGB(255, 255, 255))
		if glyphs.Len() != n+1 {
			t.Error("a 2x raster reused the 1x mask: the scale is missing from the key")
		}
	})
}

func TestGlyphAtlasWarmDrawAllocatesNothing(t *testing.T) {
	tf := testTypeface(t)
	cv, _ := newTestCanvas(400, 40)
	s := tf.Shape("warm draws allocate nothing per glyph", 16)
	tf.Draw(cv, s, 4, 30, RGB(255, 255, 255)) // warm every glyph

	allocs := testing.AllocsPerRun(20, func() {
		tf.Draw(cv, s, 4, 30, RGB(255, 255, 255))
	})
	if allocs != 0 {
		t.Errorf("warm draw allocated %v times per op, want 0 (rasterizer or mask leak)", allocs)
	}
}

// TestGlyphDrawPlacesInkAroundBaseline pins where a glyph lands: ink
// straddles the baseline the pen named (ascent above, a descender
// below), starting near the pen's x. A blit that ignores the raster's
// origin offset shifts the whole line and fails here.
func TestGlyphDrawPlacesInkAroundBaseline(t *testing.T) {
	tf := testTypeface(t)
	for _, dev := range []struct{ num, denom int }{{1, 1}, {240, 120}} {
		lw, lh := 200, 120 // logical canvas
		dw, lhDev := lw*dev.num/dev.denom, lh*dev.num/dev.denom
		data := make([]byte, Stride(dw)*lhDev)
		cv := NewScaled(data, Stride(dw), dw, lhDev, DeviceScale{Num: dev.num, Denom: dev.denom})
		tf.Draw(cv, tf.Shape("gx", 20), 10, lh-40, RGB(255, 255, 255))
		bounds, count := inkBounds(data, Stride(dw), dw, lhDev)
		if count == 0 {
			t.Fatalf("scale %d/%d: no ink drawn", dev.num, dev.denom)
		}
		base := (lh - 40) * dev.num / dev.denom
		penX := 10 * dev.num / dev.denom
		if bounds.Y >= base {
			t.Errorf("scale %d/%d: ink top at y=%d is below the baseline %d", dev.num, dev.denom, bounds.Y, base)
		}
		if bounds.Y+bounds.H <= base {
			t.Errorf("scale %d/%d: ink bottom at y=%d never crosses the baseline %d; the line is shifted up", dev.num, dev.denom, bounds.Y+bounds.H, base)
		}
		if bounds.X < penX-2 || bounds.X > penX+6 {
			t.Errorf("scale %d/%d: ink starts at x=%d, want within a few pixels of the pen %d", dev.num, dev.denom, bounds.X, penX)
		}
	}
}

// TestBitmapStrikeScaleCached pins the embedded-bitmap half of the
// atlas: the CatmullRom resample of a color emoji strike happens once
// per (face, glyph, size), and repeat draws reuse it pixel-for-pixel.
func TestBitmapStrikeScaleCached(t *testing.T) {
	tf := blendEmoji(t)
	s := tf.Shape("\U0001F600", 16)

	cvCold, cold := newTestCanvas(64, 64)
	bitmapStrikes.DropAll()
	tf.Draw(cvCold, s, 8, 50, RGB(255, 255, 255))
	if n := bitmapStrikes.Len(); n != 1 {
		t.Fatalf("cold emoji draw cached %d scaled strikes, want 1", n)
	}

	cvWarm, warm := newTestCanvas(64, 64)
	tf.Draw(cvWarm, s, 8, 50, RGB(255, 255, 255))
	if !bytes.Equal(cold, warm) {
		t.Fatal("warm emoji draw differs from the cold resample")
	}
	if bitmapStrikes.Len() != 1 {
		t.Errorf("repeat emoji draws left %d scaled strikes cached, want 1", bitmapStrikes.Len())
	}

	// A different size rescales: distinct key, its own entry.
	cvBig, _ := newTestCanvas(96, 96)
	tf.Draw(cvBig, tf.Shape("\U0001F600", 32), 8, 80, RGB(255, 255, 255))
	if bitmapStrikes.Len() != 2 {
		t.Errorf("a second size produced %d cached strikes total, want 2", bitmapStrikes.Len())
	}
}

// TestGlyphRasterSpaceGlyphParsesOnce checks the blank-glyph path
// (spaces: no outline segments, no bitmap) still blits nothing and does
// not wedge the atlas.
func TestGlyphRasterSpaceGlyphBlitsNothing(t *testing.T) {
	tf := testTypeface(t)
	cv, data := newTestCanvas(120, 32)
	tf.Draw(cv, tf.Shape("  ", 16), 4, 24, RGB(255, 255, 255))
	if _, count := inkBounds(data, Stride(120), 120, 32); count != 0 {
		t.Errorf("spaces produced %d ink pixels", count)
	}
	if px := pxAt(data, Stride(120), 60, 12); px != 0 {
		t.Errorf("space draw touched a pixel: %v", px)
	}
}

// A face keeps what its bitmap glyphs are, never their pixels: placing
// one, as measuring text does, decodes and scales nothing, and drawing
// one leaves only the scaled strike behind, in the budgeted scale cache
// (#18).
func TestBitmapGlyphsKeepNoPixels(t *testing.T) {
	tf := loadFixtureFont(t, "color/twemoji_smiley-sbix.ttf")
	gid, ok := tf.face.NominalGlyph('\U0001F601')
	if !ok {
		t.Fatal("the sbix fixture has no smiley")
	}
	bitmapStrikes.DropAll()
	scale := 32 / tf.upem
	if _, at, ok := bitmapPlacement(GlyphPen{Face: tf, GID: gid, Scale: scale, X: 4, Y: 40}); !ok || at.Empty() {
		t.Fatalf("the smiley's bitmap has no placement (%v, %v)", at, ok)
	}
	if n := bitmapStrikes.Len(); n != 0 {
		t.Errorf("placing a bitmap glyph scaled %d strikes, want none", n)
	}
	_, place, _ := bitmapPlacement(GlyphPen{Face: tf, GID: gid, Scale: scale, X: 4, Y: 40})
	r, ok := bitmapStrikeRaster(GlyphPen{Face: tf, GID: gid, Scale: scale, X: 4, Y: 40})
	if _, at, color := r.Color(); !ok || !color || at != place {
		t.Fatalf("the drawn strike covers %v for a %v placement", at, place)
	}
	if n := bitmapStrikes.Len(); n != 1 {
		t.Errorf("drawing a bitmap glyph cached %d scaled strikes, want 1", n)
	}
}

func TestPlayingARecordedGlyphLooksNothingUp(t *testing.T) {
	face, err := NewFixtureTypeface()
	if err != nil {
		t.Fatal(err)
	}
	shaped := face.Shape("resolved once", 14)
	rec := NewRecorder(200, 40, DeviceScale{Num: 1, Denom: 1})
	defer rec.Recording().End()
	shaped.Draw(rec, 4, 20, RGB(0, 0, 0))
	glyphLookups()
	rec.Recording().Raster(New(make([]byte, Stride(200)*40), Stride(200), 200, 40))
	if n := glyphLookups(); n != 0 {
		t.Errorf("playing a recording made %d glyph cache lookups, want 0", n)
	}
}

func glyphLookups() int {
	hits, misses := glyphs.TakeCounts()
	return hits + misses
}

func TestRecordingAWarmLineLooksNothingUp(t *testing.T) {
	face, err := NewFixtureTypeface()
	if err != nil {
		t.Fatal(err)
	}
	shaped := face.Shape("resolved once, recorded twice", 14)
	record := func() *List {
		rec := NewRecorder(300, 40, DeviceScale{Num: 3, Denom: 2})
		shaped.Draw(rec, 4, 20, RGB(0, 0, 0))
		return rec.Recording()
	}
	record().End()
	glyphLookups()
	warm := record()
	defer warm.End()
	if n := glyphLookups(); n != 0 {
		t.Errorf("recording a warm line made %d glyph cache lookups, want 0", n)
	}
	if warm.Len() == 0 {
		t.Fatal("the warm recording holds no glyphs")
	}
}

func TestRecordingALineAtANewScaleLooksItsGlyphsUp(t *testing.T) {
	face, err := NewFixtureTypeface()
	if err != nil {
		t.Fatal(err)
	}
	shaped := face.Shape("rescaled", 14)
	rec := NewRecorder(300, 40, DeviceScale{Num: 1, Denom: 1})
	shaped.Draw(rec, 4, 20, RGB(0, 0, 0))
	rec.Recording().End()
	glyphLookups()
	rescaled := NewRecorder(300, 40, DeviceScale{Num: 2, Denom: 1})
	defer rescaled.Recording().End()
	shaped.Draw(rescaled, 4, 20, RGB(0, 0, 0))
	if n := glyphLookups(); n == 0 {
		t.Error("recording a line at a new device scale looked no glyph up, so it reused masks of the old scale")
	}
}

func TestARecordedLinePaintsWhatTheRasterPathPaints(t *testing.T) {
	face, err := NewFixtureTypeface()
	if err != nil {
		t.Fatal(err)
	}
	shaped := face.Shape("Recorded glyphs, played back", 14)
	const w, h = 300, 40
	col := RGBA(20, 40, 60, 200)
	direct, played := make([]byte, Stride(w)*h), make([]byte, Stride(w)*h)
	cv := New(direct, Stride(w), w, h)
	shaped.Draw(cv, 4, 20, col)
	shaped.Draw(cv, 4, 20, col)
	rec := NewRecorder(w, h, DeviceScale{Num: 1, Denom: 1})
	defer rec.Recording().End()
	shaped.Draw(rec, 4, 20, col)
	shaped.Draw(rec, 4, 20, col)
	rec.Recording().Raster(New(played, Stride(w), w, h))
	if !bytes.Equal(direct, played) {
		t.Error("a recorded line played back differs from the raster path")
	}
}

func TestAColdGlyphRasterAllocatesOnlyItsMask(t *testing.T) {
	if testbuild.Race {
		t.Skip("the race detector's sync.Pool drops what is put back, so reused scratch reallocates")
	}
	tf := testTypeface(t)
	gid, ok := tf.face.NominalGlyph('g')
	if !ok {
		t.Fatal("the face has no g")
	}
	scale := 14 / tf.upem
	g, ok := cachedOutlineRaster(GlyphPen{Face: tf, GID: gid, Scale: scale})
	if !ok {
		t.Fatal("g has no outline")
	}
	key := glyphKey{face: tf.cache.id, scale: scale, gid: gid}
	cached := testing.AllocsPerRun(50, func() {
		glyphs.DropAll()
		glyphs.Put(key, g, len(g.mask))
	})
	cold := testing.AllocsPerRun(50, func() {
		glyphs.DropAll()
		cachedOutlineRaster(GlyphPen{Face: tf, GID: gid, Scale: scale})
	})
	if extra := cold - cached; extra != 2 {
		t.Errorf("rasterizing a glyph allocates %v times besides the atlas entry, want 2: its mask and the mask's header", extra)
	}
}

// A black-and-white bitmap strike resolves to a coverage mask the text
// color tints, placed where its strike sits: one mask for every pen and
// color. A color strike stays a color raster.
func TestBlackAndWhiteStrikesAreCoverageMasks(t *testing.T) {
	tf := loadFixtureFont(t, "bitmap/mono-strike.otb")
	gid := glyphOf(t, tf, 'W')
	scale := 24 / tf.upem
	var masks []*GlyphMask
	for _, pen := range [][2]float64{{4, 30}, {37.25, 30.5}} {
		_, place, ok := bitmapPlacement(GlyphPen{Face: tf, GID: gid, Scale: scale, X: pen[0], Y: pen[1]})
		if !ok {
			t.Fatal("W has no bitmap placement")
		}
		r := GlyphRasterOf(GlyphPen{Face: tf, GID: gid, Scale: scale, X: pen[0], Y: pen[1]}, RGB(200, 30, 30))
		m, at, ok := r.Mask()
		if !ok || at != place {
			t.Fatalf("W at %v resolved to mask %v covering %v, want a mask covering %v", pen, ok, at, place)
		}
		if _, _, color := r.Color(); color {
			t.Errorf("W at %v resolved to a color raster too", pen)
		}
		masks = append(masks, m)
	}
	if masks[0] != masks[1] {
		t.Error("W at two pens resolved to two masks, want one")
	}
	smiley := loadFixtureFont(t, "color/twemoji_smiley-sbix.ttf")
	r := GlyphRasterOf(GlyphPen{Face: smiley, GID: glyphOf(t, smiley, 0x1F601), Scale: 32 / smiley.upem, X: 4, Y: 40}, RGB(200, 30, 30))
	if _, _, mask := r.Mask(); mask {
		t.Error("the sbix smiley resolved to a coverage mask")
	}
	if _, _, color := r.Color(); !color {
		t.Error("the sbix smiley resolved to no color raster")
	}
}

// Text in a black-and-white strike face paints its strike's pixels in
// the text color, and nothing outside its placement.
func TestBlackAndWhiteStrikesPaintInTheTextColor(t *testing.T) {
	tf := loadFixtureFont(t, "bitmap/mono-strike.otb")
	const w, h = 64, 32
	col := RGB(200, 30, 30)
	cv, data := newTestCanvas(w, h)
	tf.Draw(cv, tf.Shape("W", 12), 8, 20, col)
	_, place, _ := bitmapPlacement(GlyphPen{Face: tf, GID: glyphOf(t, tf, 'W'), Scale: 12 / tf.upem, X: 8, Y: 20})
	full := 0
	for y := range h {
		for x := range w {
			px := pxAt(data, Stride(w), x, y)
			if px == 0 {
				continue
			}
			if !place.Contains(x, y) {
				t.Fatalf("pixel (%d, %d) is %v outside W's placement %v", x, y, px, place)
			}
			if px == col {
				full++
			}
		}
	}
	if full == 0 {
		t.Error("W painted no pixel in the text color")
	}
}
