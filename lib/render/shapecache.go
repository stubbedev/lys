package render

// The text caches: a process-wide LRU for shaping results, keyed by
// (font, pixel size, string), and the machinery both it and the glyph
// atlas share. Shaping is the most expensive text operation -
// itemization plus glyph positioning, allocating as it goes - and
// widgets re-shape the same string many times per frame (Entry's paint
// alone shapes three times). Text is immutable per key, so entries are
// never invalidated, only evicted: a string that edits reshapes under a
// new key and the stale one ages out.

import (
	"hash/maphash"
	"math"
	"slices"
	"sync"
	"unicode/utf8"
	"unsafe"
	"weak"

	"github.com/stubbedev/lys/lib/lru"
	"github.com/stubbedev/lys/lib/text"
)

// shapeKey identifies one shaped line. The font field compares by
// the identity of its *Typeface or *Chain and by its spacing - so
// a chain held by the app reuses its entries across frames and two
// chains over the same faces stay separate keys; neither deep face
// equality nor per-chain rune picks leak into the key. The direction is part of the key: the
// same text under an explicit left-to-right vs right-to-left base
// resolves and reorders differently.
type shapeKey struct {
	font fontKey
	gen  uint64
	px   float64
	text string
	dir  text.Direction
}

// Cache budgets. Shaped lines are small (a few hundred bytes each) and
// rasterized glyphs are 8bpp masks, so tens of megabytes bound the
// worst text-heavy window with room to spare.
const (
	shapeCacheBudget = 16 << 20 // shaped lines
	glyphCacheBudget = 8 << 20  // glyph masks and scaled bitmap strikes
	// runeShapeCacheBudget bounds the rune-keyed cache the per-rune
	// probes share. Entries cost exactly what a one-rune shape costs
	// (tens of bytes plus its glyphs), and a text-heavy window touches
	// a few hundred distinct runes, so a megabyte is far above use and
	// the LRU covers the rest.
	runeShapeCacheBudget = 1 << 20
	// subpixelBuckets quantizes a glyph's fractional pen offset: four
	// buckets per axis bound the cache blowup a fractional device
	// scale (150/120) would otherwise cause while keeping positional
	// error at a quarter pixel, under the AA ramp's own resolution.
	subpixelBuckets = 4
	// shapeOverhead is the per-entry cost model constant: ShapedText
	// itself, the run slice, and map bookkeeping.
	shapeOverhead = 128
	// glyphBytesPerRun is the per-glyph cost of a shaping.Glyph: nine
	// fixed.Int26_6 fields plus cluster, counts, and ID.
	glyphBytesPerRun  = 96
	negativeEntryCost = 16
)

// shapeCache is the process-wide shaping cache. Hit from widgets on the
// loop goroutine today, mutex-guarded regardless; the fill work (the
// shaper itself) runs outside the lock, so concurrent misses on one
// Typeface remain as unsafe as ever - the same contract Typeface has
// always had.
var shapes = shapeCache[shapeKey]{lru.NewEvicting(shapeCacheBudget, unpinEvicted[shapeKey])}

// cachedShape returns the shape of text at px for font under base
// direction d, filling the cache on a miss. The returned pointer is
// shared: ShapedText is immutable once built, so every caller may keep
// and read it freely.
func cachedShape(font spaced, px float64, s string, d text.Direction, fill func() *ShapedText) *ShapedText {
	return shapes.fetch(font.font.caches(), shapeKey{font: font.key(), gen: FallbackGeneration(font.font), px: px, text: s, dir: d}, fill)
}

// runeKey identifies one shaped rune. The same font identity and size
// semantics as shapeKey, minus the string: a probe's cost was the
// one-rune string each lookup built, so the key stores the rune.
type runeKey struct {
	font fontKey
	gen  uint64
	px   float64
	r    rune
}

// runeShapes is the rune-keyed half of the shaping cache, serving the
// per-rune probes (Font.ShapeRune). Same LRU, same cost model.
var runeShapes = shapeCache[runeKey]{lru.NewEvicting(runeShapeCacheBudget, unpinEvicted[runeKey])}

// cachedShapeRune returns the shape of one rune at px for font,
// filling the cache on a miss; the fill must produce what Shape of the
// one-rune string would, so both caches agree entry for entry.
func cachedShapeRune(font spaced, px float64, r rune, fill func() *ShapedText) *ShapedText {
	return runeShapes.fetch(font.font.caches(), runeKey{font: font.key(), gen: FallbackGeneration(font.font), px: px, r: r}, fill)
}

// The rune-keyed half of the line cache: widgets that hold their
// contents as rune slices (text areas, entries while composing) shape
// through it, so a frame's probes never convert runes to a string per
// call. Slices are not comparable, so the key is a hash over
// (font, size, direction, runes) with full equality on the bucket
// compare. The table is set-associative with a fixed way count, so its
// memory is bounded by construction; entries leave by collision, or
// with their font.
const (
	runeLineSets = 512
	runeLineWays = 4
)

type runeLineEntry struct {
	font  fontKey
	gen   uint64
	px    float64
	dir   text.Direction
	rs    []rune
	val   weak.Pointer[ShapedText]
	stamp uint64
}

var (
	runeLineMu    sync.Mutex
	runeLines     [runeLineSets][runeLineWays]runeLineEntry
	runeLineClock uint64
)

var runeLineSeeding struct {
	once sync.Once
	seed maphash.Seed
}

// runeLineSeed is the seed of the rune line hashes, drawn when the
// first line is hashed.
func runeLineSeed() maphash.Seed {
	runeLineSeeding.once.Do(func() { runeLineSeeding.seed = maphash.MakeSeed() })
	return runeLineSeeding.seed
}

// cachedShapeRunes returns the shape of rs at px for font under base
// direction d, filling the table on a miss; the fill must produce what
// ShapeDir of the string form would, so both caches agree entry for
// entry.
func cachedShapeRunes(font spaced, px float64, rs []rune, d text.Direction, fill func() *ShapedText) *ShapedText {
	fk := font.key()
	key := runeLineHash(fk, px, rs, d)
	gen := FallbackGeneration(font.font)
	runeLineMu.Lock()
	set := &runeLines[key%runeLineSets]
	runeLineClock++
	for i := range set {
		e := &set[i]
		if e.stamp != 0 && e.font == fk && e.gen == gen && e.px == px && e.dir == d && slices.Equal(e.rs, rs) {
			if sh := e.val.Value(); sh != nil {
				e.stamp = runeLineClock
				runeLineMu.Unlock()
				return sh
			}
		}
	}
	runeLineMu.Unlock()
	sh := fill()
	font.font.caches().pin(sh)
	runeLineMu.Lock()
	defer runeLineMu.Unlock()
	set = &runeLines[key%runeLineSets]
	var victim *runeLineEntry
	for i := range set {
		if set[i].stamp == 0 || victim == nil || set[i].stamp < victim.stamp {
			victim = &set[i]
		}
	}
	if victim.stamp != 0 {
		unpin(victim.font.id, victim.val)
	}
	*victim = runeLineEntry{font: fk, gen: gen, px: px, dir: d, rs: slices.Clone(rs), val: weak.Make(sh), stamp: runeLineClock}
	return sh
}

// forgetRuneLines empties the rune line table's entries of the fonts
// gone.
func forgetRuneLines(gone fontSet) {
	runeLineMu.Lock()
	defer runeLineMu.Unlock()
	for s := range runeLines {
		for w := range runeLines[s] {
			if _, ok := gone[runeLines[s][w].font.id]; ok {
				runeLines[s][w] = runeLineEntry{}
			}
		}
	}
}

// runeLineHash folds the key's parts into the set index. The hash is
// O(runes) per probe, the same order the string-keyed map's own hash
// pays over the bytes.
func runeLineHash(font fontKey, px float64, rs []rune, d text.Direction) uint64 {
	h := uint64(0xcbf29ce484222325)
	mix := func(x uint64) {
		h ^= x
		h *= 0x100000001b3
	}
	mix(maphash.Comparable(runeLineSeed(), font))
	mix(math.Float64bits(px))
	mix(uint64(d))
	for _, r := range rs {
		mix(uint64(r & 0x7fffffff))
	}
	return h
}

// shapedCost estimates an entry's memory: the string, the caret table,
// and one row per shaped glyph.
func shapedCost(s *ShapedText) int {
	return shapeOverhead + int(unsafe.Sizeof(glyphPlan{})) + len(s.text) +
		(glyphBytesPerRun+int(unsafe.Sizeof(resolvedGlyph{})))*s.glyphCount() +
		8*(utf8.RuneCountInString(s.text)+1)
}

// dropRuneLines empties the rune-keyed caches; tests use it to pin
// miss-path costs and keep caches fixture-local.
func dropRuneLines() {
	runeLineMu.Lock()
	defer runeLineMu.Unlock()
	for s := range runeLines {
		for _, e := range runeLines[s] {
			if e.stamp != 0 {
				unpin(e.font.id, e.val)
			}
		}
	}
	runeLines = [runeLineSets][runeLineWays]runeLineEntry{}
	runeShapes.DropAll()
}
