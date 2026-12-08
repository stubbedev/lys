package widget

import (
	"slices"
	"sync"
)

// sizeMover is a widget whose measured size a transition of its own can
// move from frame to frame.
type sizeMover interface {
	// sizeMoving reports whether that transition is under way.
	sizeMoving() bool
	moverNode() *node
}

// sizeMovers are the widgets whose last frame stepped a transition of
// their measured size. Each step notes its widget again, and a query
// drops the ones no longer moving or no longer shown, so the list holds
// the few transitions running now.
var sizeMovers struct {
	mu sync.Mutex
	ws []sizeMover
}

// noteSizeStep records a step of w's size transition.
func noteSizeStep(w sizeMover) {
	sizeMovers.mu.Lock()
	defer sizeMovers.mu.Unlock()
	if !slices.Contains(sizeMovers.ws, w) {
		sizeMovers.ws = append(sizeMovers.ws, w)
	}
}

// SizeTransitioning reports whether a widget in root's tree, root
// included, is midway through a transition of its measured size: an
// interpolating stack's switch (Stack.SetInterpolateSize), a collapsing
// revealer's slide (Revealer.SetCollapse) or a CSS transition of a
// longhand that lays out. Until it lands, what root measures moves
// every frame toward a size the transition holds.
func SizeTransitioning(root Widget) bool {
	top := nodeOf(root)
	if top == nil {
		return false
	}
	sizeMovers.mu.Lock()
	defer sizeMovers.mu.Unlock()
	sizeMovers.ws = slices.DeleteFunc(sizeMovers.ws, func(w sizeMover) bool {
		return !w.sizeMoving() || !w.moverNode().hosted()
	})
	for _, w := range sizeMovers.ws {
		for n := w.moverNode(); n != nil; n = n.parentNode {
			if n == top {
				return true
			}
		}
	}
	return false
}
