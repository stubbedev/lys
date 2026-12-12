package render

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"weak"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/lib/waittest"
)

// adHocPadding is what each ad-hoc font file carries past its tables:
// a font loaded for a preview is up to tens of megabytes, every byte of
// it held by its faces.
const adHocPadding = 4 << 20

// adHocFiles are the font files shaped as ad-hoc fonts: an outline font
// and color fonts of each kind the glyph caches keep.
func adHocFiles(t *testing.T) [][]byte {
	t.Helper()
	files := [][]byte{goregular.TTF}
	for _, path := range []string{"color/twemoji_smiley-glyf_colr_1.ttf", "color/twemoji_smiley-picosvg.ttf", "color/twemoji_smiley-sbix.ttf"} {
		data, err := os.ReadFile("testdata/" + path)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, data)
	}
	return files
}

// useAdHocFont loads a padded copy of file the way a preview does and
// shapes and draws with every face and variant of it through every
// cache, then lets go of it. It returns a weak pointer to the copy's
// bytes and their size.
func useAdHocFont(t *testing.T, file []byte, filled *filledCaches) (weak.Pointer[byte], int) {
	t.Helper()
	data := append(append(make([]byte, 0, len(file)+adHocPadding), file...), make([]byte, adHocPadding)...)
	faces, _, err := LoadFonts(data, 64)
	if err != nil {
		t.Fatalf("load an ad-hoc font: %v", err)
	}
	cv, _ := newTestCanvas(160, 40)
	for _, face := range faces {
		for _, f := range []Font{face, face.Oblique(), face.Tabular(), face.WithFeatureSpec("liga=0"), NewChain(face), WithSpacing(face, Spacing{Letter: 1})} {
			for _, line := range []string{"Sphinx of black quartz 0123", "\U0001F601"} {
				f.Draw(cv, f.Shape(line, 18), 0, 30, RGB(255, 255, 255))
				f.ShapeRunes([]rune(line), 18)
			}
			f.ShapeRune('Q', 18)
		}
		filled.lines += entriesOf(shapes.Cache, face)
		filled.glyphs += entriesOf(glyphs, face)
		filled.colors += entriesOf(colorGlyphs, face)
		filled.strikes += entriesOf(bitmapStrikes, face)
	}
	return weak.Make(&data[0]), len(data)
}

// filledCaches counts the entries ad-hoc faces made in each cache.
type filledCaches struct{ lines, glyphs, colors, strikes int }

// Shaping and drawing with many large ad-hoc fonts in turn holds none
// of their bytes once they are let go: the caches never keep a font
// alive, whatever their budgets.
func TestAdHocFontsLeaveNoBytesInTheCaches(t *testing.T) {
	dropShapes()
	const rounds = 4
	var held []weak.Pointer[byte]
	var sizes []int
	var filled filledCaches
	for range rounds {
		for _, file := range adHocFiles(t) {
			w, n := useAdHocFont(t, file, &filled)
			held, sizes = append(held, w), append(sizes, n)
		}
	}
	if filled.lines == 0 || filled.glyphs == 0 || filled.colors == 0 || filled.strikes == 0 {
		t.Fatalf("the ad-hoc fonts left a cache empty: %+v", filled)
	}
	runtime.GC()
	kept, bytes := 0, 0
	for i, w := range held {
		if w.Value() != nil {
			kept++
			bytes += sizes[i]
		}
	}
	if kept != 0 {
		t.Errorf("%d of %d ad-hoc font files stay alive after their fonts were let go, %d bytes", kept, len(held), bytes)
	}
}

// A font in use keeps its entries: ad-hoc fonts coming and going around
// it neither evict its lines nor let go of a line only the cache holds.
func TestAFontInUseKeepsItsEntries(t *testing.T) {
	dropShapes()
	tf := testTypeface(t)
	chain := NewChain(tf)
	line := tf.Shape("the system font's line", 14)
	chained := chain.Shape("the system font's line", 14)
	unheld := weak.Make(tf.Shape("a line only the cache holds", 14))
	runeLine := weak.Make(tf.ShapeRunes([]rune("a rune line only the cache holds"), 14))
	for _, file := range adHocFiles(t) {
		useAdHocFont(t, file, &filledCaches{})
	}
	runtime.GC()
	shapes.TakeCounts()
	if tf.Shape("the system font's line", 14) != line || chain.Shape("the system font's line", 14) != chained {
		t.Error("a font in use lost a line to ad-hoc fonts coming and going")
	}
	if s := unheld.Value(); s == nil || tf.Shape("a line only the cache holds", 14) != s {
		t.Error("the cache let go of a line of a font in use while it kept the entry")
	}
	if s := runeLine.Value(); s == nil || tf.ShapeRunes([]rune("a rune line only the cache holds"), 14) != s {
		t.Error("the rune line table let go of a line of a font in use while it kept the entry")
	}
	if hits, misses := shapes.TakeCounts(); hits != 3 || misses != 0 {
		t.Errorf("the font in use hit %d and missed %d of its 3 lines", hits, misses)
	}
}

// A line the budget pushes out of the cache is no longer pinned by its
// font: a font shaping forever holds only what the budget keeps.
func TestAnEvictedLineIsLetGo(t *testing.T) {
	dropShapes()
	tf := testTypeface(t)
	first := weak.Make(tf.Shape("the first line", 14))
	filler := strings.Repeat("filler text padding the cache ", 7)
	for i := range shapeCacheBudget / (8 << 10) * 2 {
		tf.Shape(filler+strconv.Itoa(i), 14)
	}
	if _, ok := shapes.Get(shapeKey{font: spaced{font: tf}.key(), px: 14, text: "the first line"}); ok {
		t.Fatal("twice the budget in fillers did not push the first line out")
	}
	runtime.GC()
	if first.Value() != nil {
		t.Fatal("a line the budget pushed out stays pinned by its font")
	}
	tf.cache.mu.Lock()
	pinned := len(tf.cache.pinned)
	tf.cache.mu.Unlock()
	if lines := shapes.Len() + runeShapes.Len(); pinned > lines {
		t.Errorf("the font pins %d lines, more than the %d the caches hold", pinned, lines)
	}
	dropShapes()
}

// A line dropped from the caches, all at once or one font's entries at
// a time, is no longer pinned by its font: a font held forever, as the
// system font is, holds none of the lines the caches let go.
func TestADroppedLineIsLetGo(t *testing.T) {
	dropShapes()
	tf := testTypeface(t)
	lines := []weak.Pointer[ShapedText]{
		weak.Make(tf.Shape("a line the caches drop", 14)),
		weak.Make(tf.ShapeRune('Q', 14)),
		weak.Make(tf.ShapeRunes([]rune("a rune line the caches drop"), 14)),
	}
	dropShapes()
	runtime.GC()
	for i, l := range lines {
		if l.Value() != nil {
			t.Errorf("line %d stays pinned by its font after the caches dropped it", i)
		}
	}
	tf.Shape("a line one font's entries drop", 14)
	tf.ShapeRune('R', 14)
	dropFonts(shapes.Cache, fontSet{tf.cache.id: {}})
	dropFonts(runeShapes.Cache, fontSet{tf.cache.id: {}})
	tf.cache.mu.Lock()
	pinned := len(tf.cache.pinned)
	tf.cache.mu.Unlock()
	if pinned != 0 {
		t.Errorf("the font pins %d lines after its entries were dropped, want none", pinned)
	}
	runtime.KeepAlive(tf)
}

// A collected font's entries leave every cache, and no other font's do.
func TestForgettingAFontDropsOnlyItsEntries(t *testing.T) {
	dropShapes()
	gone, stays := loadFixtureFont(t, "color/twemoji_smiley-glyf_colr_1.ttf"), loadFixtureFont(t, "color/twemoji_smiley-glyf_colr_1.ttf")
	cv, _ := newTestCanvas(160, 40)
	for _, tf := range []*Typeface{gone, stays} {
		tf.Draw(cv, tf.Shape("\U0001F601 Sphinx", 18), 0, 30, RGB(255, 255, 255))
		tf.ShapeRune('Q', 18)
		tf.ShapeRunes([]rune("Sphinx"), 18)
	}
	forgetFont(gone.cache.id)
	sweepForgotten()
	for _, c := range []struct {
		name        string
		gone, stays int
	}{
		{"lines", entriesOf(shapes.Cache, gone), entriesOf(shapes.Cache, stays)},
		{"runes", entriesOf(runeShapes.Cache, gone), entriesOf(runeShapes.Cache, stays)},
		{"rune lines", runeLinesOf(gone), runeLinesOf(stays)},
		{"glyphs", entriesOf(glyphs, gone), entriesOf(glyphs, stays)},
		{"color glyphs", entriesOf(colorGlyphs, gone), entriesOf(colorGlyphs, stays)},
	} {
		if c.gone != 0 {
			t.Errorf("the forgotten font keeps %d %s", c.gone, c.name)
		}
		if c.stays == 0 {
			t.Errorf("the other font lost its %s", c.name)
		}
	}
	dropShapes()
}

// A collected font's cleanup never waits on a cache: the runtime runs
// every cleanup of the process on as few as one goroutine, and one
// held up holds up all the others. Its entries still leave the caches.
func TestACollectedFontsCleanupNeverWaitsOnTheCaches(t *testing.T) {
	dropShapes()
	gone := loadFixtureFont(t, "color/twemoji_smiley-glyf_colr_1.ttf")
	gone.ShapeRunes([]rune("Sphinx"), 18)
	if runeLinesOf(gone) == 0 {
		t.Fatal("the font left the rune line table empty")
	}
	forgot := make(chan struct{})
	runeLineMu.Lock()
	go func() {
		forgetFont(gone.cache.id)
		close(forgot)
	}()
	release := sync.OnceFunc(runeLineMu.Unlock)
	t.Cleanup(func() {
		release()
		<-forgot
	})
	waittest.For(t, forgot, "a collected font's cleanup while another goroutine holds a cache")
	release()
	sweepForgotten()
	if n := runeLinesOf(gone); n != 0 {
		t.Errorf("the collected font keeps %d rune lines", n)
	}
	dropShapes()
}

// Twins of a face are fonts of their own to the caches.
func TestTwinsAreFontsOfTheirOwn(t *testing.T) {
	tf := testTypeface(t)
	ids := map[cacheID]string{}
	for name, f := range map[string]*Typeface{"face": tf, "oblique": tf.Oblique(), "tabular": tf.Tabular(), "featured": tf.WithFeatureSpec("liga=0")} {
		if other, ok := ids[f.cache.id]; ok {
			t.Errorf("the %s and the %s share one identity in the caches", name, other)
		}
		ids[f.cache.id] = name
	}
}

func entriesOf[K keyedByFont, V any](c interface{ Each(func(K, V)) }, tf *Typeface) int {
	n := 0
	c.Each(func(k K, _ V) {
		if k.fontID() == tf.cache.id {
			n++
		}
	})
	return n
}

func runeLinesOf(tf *Typeface) int {
	runeLineMu.Lock()
	defer runeLineMu.Unlock()
	n := 0
	for s := range runeLines {
		for _, e := range runeLines[s] {
			if e.stamp != 0 && e.font.id == tf.cache.id {
				n++
			}
		}
	}
	return n
}
