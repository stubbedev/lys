package widget

import (
	"sync/atomic"
	"weak"

	"github.com/stubbedev/lys/lib/render"
)

var faceEpoch atomic.Uint64

// FontFallback hears the fallback chains the widgets shape with
// (render.Chain.WithResolver). A line shaped while a rune's face is on its
// way charges the widget whose layout or paint shaped it; once faces land,
// each loop lays out and paints again only the widgets it charged, on its
// next pass. Answers that land before a loop has taken the last one share
// that pass. Without a loop, only text shaped from here on takes the new
// faces.
var FontFallback render.FallbackListener = fontFallback{}

type fontFallback struct{}

// FaceMissed charges the widget whose layout or paint runs.
func (fontFallback) FaceMissed() {
	if n := shapingNode.Load(); n != nil {
		n.faceMissed.Store(true)
	}
}

// FacesResolved queues the charged widgets' relayout on every loop.
func (fontFallback) FacesResolved() {
	faceEpoch.Add(1)
	for _, l := range eventLoops.all() {
		l.queueOnce(&l.faceOwed, l.reshapeMissed)
	}
}

// shapingNode is the node whose own measure, arrange or paint runs, which
// a line shaped with a face on its way charges.
var shapingNode atomic.Pointer[node]

// shapeAs starts n's measure, arrange or paint: what it shapes from here
// on is its own. It returns the node to hand back to (shapedAs).
func (n *node) shapeAs() *node { return shapingNode.Swap(n) }

// shapedAs ends n's measure, arrange or paint, handing shaping back to
// prev, and lists n with its loop when what it shaped missed a face.
func (n *node) shapedAs(prev *node) {
	shapingNode.Store(prev)
	if n.faceMissed.Load() && n.faceMissed.Swap(false) {
		n.missedFace()
	}
}

// missedFace lists n with the calling loop: it lays out and paints again
// once faces land.
func (n *node) missedFace() {
	l := currentLoop()
	if l == nil {
		return
	}
	if l.faceMissed == nil {
		l.faceMissed = map[weak.Pointer[node]]struct{}{}
	}
	l.faceMissed[weak.Make(n)] = struct{}{}
}

// noteShaped lists n when sh shaped with a face on its way: what a widget
// that keeps its shaped text calls, wherever it shaped it.
func (n *node) noteShaped(sh *render.ShapedText) {
	if sh.Pending() {
		n.missedFace()
	}
}

// reshapeMissed lays out and paints again every widget the loop listed:
// the faces they missed have landed.
func (l *eventLoop) reshapeMissed() {
	missed := l.faceMissed
	l.faceMissed = nil
	for wp := range missed {
		if n := wp.Value(); n != nil {
			n.InvalidateLayout()
			n.Invalidate()
		}
	}
}

func settleFaces(face render.Font, s string) {
	base, _ := render.SpacingOf(face)
	c, ok := base.(*render.Chain)
	if !ok || currentLoop() != nil {
		return
	}
	for _, r := range s {
		c.Prewarm(r)
	}
}
