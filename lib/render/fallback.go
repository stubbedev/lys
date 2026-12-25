package render

import (
	"sync"
	"sync/atomic"
)

// FallbackListener hears a chain's store-backed fallback faces
// (Chain.WithResolver).
type FallbackListener interface {
	// FaceMissed runs on the shaping goroutine whenever a line comes back
	// shaped with a rune whose face is still on its way, from the shaping
	// cache or fresh: the line shows that rune in the primary face until
	// FacesResolved.
	FaceMissed()
	// FacesResolved runs on the resolver's goroutine once every rune
	// queued so far is answered and an answer changed the shaping: the
	// lines that missed shape anew.
	FacesResolved()
}

// fallbackFaces resolves the runes a chain's own faces lack off the paint
// goroutine, as a font store reads and parses files to answer.
type fallbackFaces struct {
	resolve    func(r rune, weight int) *Typeface
	weight     int
	listener   FallbackListener
	generation atomic.Uint64

	mu      sync.Mutex
	done    map[rune]*Typeface
	queue   []rune
	queued  map[rune]struct{}
	running bool
}

func newFallbackFaces(c *Chain) *fallbackFaces {
	return &fallbackFaces{resolve: c.resolve, weight: c.primary.weight(), listener: c.listener, done: map[rune]*Typeface{}, queued: map[rune]struct{}{}}
}

// lookup is r's resolved face, nil for none; false while it is on its way,
// starting it.
func (w *fallbackFaces) lookup(r rune) (*Typeface, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if f, ok := w.done[r]; ok {
		return f, true
	}
	if _, ok := w.queued[r]; ok {
		return nil, false
	}
	w.queued[r] = struct{}{}
	w.queue = append(w.queue, r)
	if !w.running {
		w.running = true
		go w.run()
	}
	return nil, false
}

// run answers the queue until it is empty, runes queued meanwhile
// included, and then tells the listener once.
func (w *fallbackFaces) run() {
	changed := false
	for {
		w.mu.Lock()
		if len(w.queue) == 0 {
			w.running = false
			w.mu.Unlock()
			if changed {
				w.resolved()
			}
			return
		}
		r := w.queue[0]
		w.queue = w.queue[1:]
		w.mu.Unlock()
		changed = w.settle(r) || changed
	}
}

// settle resolves r unless it is resolved, here on the caller's goroutine,
// and reports whether the answer changed the shaping.
func (w *fallbackFaces) settle(r rune) bool {
	w.mu.Lock()
	_, known := w.done[r]
	w.mu.Unlock()
	if known {
		return false
	}
	f := w.resolve(r, w.weight)
	w.mu.Lock()
	w.done[r] = f
	delete(w.queued, r)
	w.mu.Unlock()
	if f == nil {
		return false
	}
	w.generation.Add(1)
	return true
}

// resolved tells the listener the shaping changed.
func (w *fallbackFaces) resolved() {
	if w.listener != nil {
		w.listener.FacesResolved()
	}
}

// missed tells the listener s shaped with a rune still on its way.
func (w *fallbackFaces) missed(s *ShapedText) {
	if s.pending && w.listener != nil {
		w.listener.FaceMissed()
	}
}

// FallbackGeneration changes whenever a resolved face changes how font
// shapes, which the shaping caches key on: lines shaped before it reshape.
// It is zero for a font with no store-backed fallback, and for nil.
func FallbackGeneration(font Font) uint64 {
	if font == nil {
		return 0
	}
	return font.fallbackGeneration()
}

func (c *Chain) fallbackGeneration() uint64 {
	if c.fallback == nil {
		return 0
	}
	return c.fallback.generation.Load()
}

func (*Typeface) fallbackGeneration() uint64 { return 0 }

func (f spaced) fallbackGeneration() uint64 { return f.font.fallbackGeneration() }
