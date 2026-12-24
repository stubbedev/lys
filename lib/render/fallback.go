package render

import (
	"sync"
	"sync/atomic"
)

// FallbackListener hears a chain's store-backed fallback faces
// (Chain.WithResolver).
type FallbackListener interface {
	// FaceMissed runs on the shaping goroutine whenever a line comes back
	// shaped with a cluster whose face is still on its way, from the shaping
	// cache or fresh: the line shows it in the chain's own faces until
	// FacesResolved.
	FaceMissed()
	// FacesResolved runs on the resolver's goroutine once every cluster
	// queued so far is answered and an answer changed the shaping: the
	// lines that missed shape anew.
	FacesResolved()
}

// fallbackFaces resolves the clusters a chain's own faces do not draw whole
// off the paint goroutine, as a font store reads and parses files to answer.
type fallbackFaces struct {
	resolve    func(cluster string, weight int) *Typeface
	weight     int
	listener   FallbackListener
	generation atomic.Uint64

	mu      sync.Mutex
	done    map[string]*Typeface
	queue   []string
	queued  map[string]struct{}
	running bool
}

func newFallbackFaces(c *Chain) *fallbackFaces {
	return &fallbackFaces{resolve: c.resolve, weight: c.Primary().weight(), listener: c.listener, done: map[string]*Typeface{}, queued: map[string]struct{}{}}
}

// lookup is cluster's resolved face, nil for none; false while it is on its way,
// starting it.
func (w *fallbackFaces) lookup(cluster string) (*Typeface, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if f, ok := w.done[cluster]; ok {
		return f, true
	}
	if _, ok := w.queued[cluster]; ok {
		return nil, false
	}
	w.queued[cluster] = struct{}{}
	w.queue = append(w.queue, cluster)
	if !w.running {
		w.running = true
		go w.run()
	}
	return nil, false
}

// run answers the queue until it is empty, clusters queued meanwhile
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
		cluster := w.queue[0]
		w.queue = w.queue[1:]
		w.mu.Unlock()
		changed = w.settle(cluster) || changed
	}
}

// settle resolves cluster unless it is resolved, here on the caller's goroutine,
// and reports whether the answer changed the shaping.
func (w *fallbackFaces) settle(cluster string) bool {
	w.mu.Lock()
	_, known := w.done[cluster]
	w.mu.Unlock()
	if known {
		return false
	}
	f := w.resolve(cluster, w.weight)
	w.mu.Lock()
	w.done[cluster] = f
	delete(w.queued, cluster)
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

// missed tells the listener s shaped with a cluster still on its way.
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
