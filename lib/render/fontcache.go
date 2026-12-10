package render

// A font's place in the process-wide caches. An entry keyed on a font
// is only ever hit by a caller holding that font, so an entry must
// never be what keeps its font alive: a face holds its font file's
// bytes, tens of megabytes for a CJK or emoji font, and a font loaded
// for a preview would otherwise stay alive until the budget pushed the
// last of its entries out, its bytes never counted against that budget.
// So the caches key on a cacheID, a weak reference that keeps nothing
// alive, and a shaped line, which refers to the faces it shaped with,
// is pinned by its font rather than held by the cache. A font in use
// keeps every entry the budget keeps; once the font is unreachable,
// its file's bytes are released with it, and its entries leave the
// caches.

import (
	"runtime"
	"sync"
	"weak"

	"github.com/stubbedev/lys/lib/lru"
)

// fontCaches is what one Typeface or Chain keeps for the caches: the
// shaped lines they hold of it. Only its font refers to it.
type fontCaches struct {
	id     cacheID
	mu     sync.Mutex
	pinned map[*ShapedText]struct{}
}

// cacheID is a font's identity in the caches' keys.
type cacheID = weak.Pointer[fontCaches]

// newFontCaches is the caches' part of font, a new Typeface or Chain:
// once font is unreachable, its entries leave every cache.
func newFontCaches[F Typeface | Chain](font *F) *fontCaches {
	c := &fontCaches{pinned: map[*ShapedText]struct{}{}}
	c.id = weak.Make(c)
	runtime.AddCleanup(font, forgetFont, c.id)
	return c
}

func (c *fontCaches) pin(s *ShapedText) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pinned[s] = struct{}{}
}

// unpin lets the cache entry of the font id go: its line, s, lives on
// only where a caller still holds it.
func unpin(id cacheID, s weak.Pointer[ShapedText]) {
	c, l := id.Value(), s.Value()
	if c == nil || l == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.pinned, l)
}

// keyedByFont is a cache key naming the font its entry is of.
type keyedByFont interface {
	comparable
	fontID() cacheID
}

// shapeCache is a cache of shaped lines, each pinned by its font while
// the cache keeps it.
type shapeCache[K keyedByFont] struct {
	*lru.Cache[K, weak.Pointer[ShapedText]]
}

// unpinEvicted lets the line s the budget pushed out of a cache go.
func unpinEvicted[K keyedByFont](k K, s weak.Pointer[ShapedText]) { unpin(k.fontID(), s) }

// fetch is the line cached under key for the font c, shaped by fill on
// a miss and pinned by c while the cache keeps it.
func (sc shapeCache[K]) fetch(c *fontCaches, key K, fill func() *ShapedText) *ShapedText {
	if w, ok := sc.Get(key); ok {
		if s := w.Value(); s != nil {
			return s
		}
	}
	s := fill()
	c.pin(s)
	w := weak.Make(s)
	if kept, added := sc.Add(key, w, shapedCost(s)); !added {
		unpin(c.id, w)
		if k := kept.Value(); k != nil {
			return k
		}
	}
	return s
}

// dropFont drops c's entries of the font id.
func dropFont[K keyedByFont, V any](c *lru.Cache[K, V], id cacheID) {
	var gone []K
	c.Each(func(k K, _ V) {
		if k.fontID() == id {
			gone = append(gone, k)
		}
	})
	for _, k := range gone {
		c.Remove(k)
	}
}

// forgetFont drops a collected font's entries from every cache.
func forgetFont(id cacheID) {
	dropFont(shapes.Cache, id)
	dropFont(runeShapes.Cache, id)
	forgetRuneLines(id)
	dropFont(glyphs, id)
	dropFont(bitmapStrikes, id)
	dropFont(colorGlyphs, id)
}

func (k shapeKey) fontID() cacheID  { return k.font.id }
func (k runeKey) fontID() cacheID   { return k.font.id }
func (k glyphKey) fontID() cacheID  { return k.face }
func (k bitmapKey) fontID() cacheID { return k.face }
func (k colorKey) fontID() cacheID  { return k.face }
