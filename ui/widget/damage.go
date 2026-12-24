// Damage tracking turns per-widget invalidation flags into the repaint
// rects one frame needs. Widgets mark themselves through Invalidate,
// InvalidateRect, and InvalidateLayout; a DamageCollector drains the flags
// into a rect list the app clips painting to and sends as
// wl_surface.damage_buffer.
package widget

import (
	"slices"
	"sync/atomic"

	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/icons"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/style"
)

// maxDamageRects caps the rect list handed to the frame. Past the cap
// the remaining rects collapse into the running bounding box: more wire
// rects than this stops paying for itself.
const maxDamageRects = 32

// damageClipper is a container whose paint clips its children to clip
// when clips holds; holds reports that its last paint deferred nothing
// of theirs past the clip, so every child's damage may be cut to it.
type damageClipper interface {
	damageClip() (clip render.Rect, clips, holds bool)
}

// damageNoder is node's drain hook; every widget that embeds node has it.
type damageNoder interface {
	takeDamage() (bounds render.Rect, extra []render.Rect, dirty bool)
}

// scrollDrainer is a viewport that drains its scroll into the walk
// before its damage: a move the frame can copy, or the view it owes.
type scrollDrainer interface {
	drainScroll(c *DamageCollector)
}

// kidDamageWatcher is a container that keeps its children's pixels
// across frames (a stack's switch layers): the walk tells it each child
// that owed damage and what it owed, in root coordinates: the rects it
// drained and the views of the scroll moves it made, whose pixels moved
// on the window but not in a layer kept apart from it.
type kidDamageWatcher interface {
	kidDamaged(kid Widget, owed render.Rect)
}

// childser exposes a widget's children for tree walks (the same
// interface focus traversal uses).
type childser interface {
	Children() []Widget
}

// ChildAppender is the damage walk's child source: the same snapshot
// Children() returns, appended into a buffer the walk reuses across
// the whole traversal instead of a fresh slice per container per
// frame. Implementations must match Children() in order and membership;
// TestChildWalkMatchesChildren pins that over every container.
type ChildAppender interface {
	AppendChildren(buf []Widget) []Widget
}

// damageGen counts every mark that can turn a tree dirty: a widget
// invalidation, a style or theme generation move, a stale cascade.
// Draw owners compare it against the generation they last drained at
// and skip the walk when nothing anywhere was marked since, so pump
// work that touched no tree costs no CollectDamage pass. The +1 in
// DamageGeneration keeps zero meaning "never walked".
var damageGen atomic.Uint64

// damageWalks counts CollectDamage calls; tests use it to pin that a
// clean tree's walk is skipped.
var damageWalks atomic.Uint64

// DamageGeneration returns the current damage generation; it is never
// zero.
func DamageGeneration() uint64 { return damageGen.Load() + 1 }

// DamageWalks counts the damage walks the process has run; tests use
// it to pin the idle skip.
func DamageWalks() uint64 { return damageWalks.Load() }

// markDamage bumps the generation every drain-source flip owes, so no
// window can skip past a dirty tree, and marks the change for assistive
// technology with it.
func markDamage() { damageState.mark() }

// damageKind is what a damage mark may change besides pixels.
type damageKind uint8

const (
	// damageState may change what an assistive technology reads: a
	// setter's change, a move, a restyle.
	damageState damageKind = iota
	// damagePixels changes pixels alone: an animation's next frame, a
	// caret's blink. It marks nothing for assistive technology.
	damagePixels
)

// mark bumps the damage generation, and marks a change that may be of
// state for assistive technology.
func (k damageKind) mark() {
	damageGen.Add(1)
	if k == damageState {
		MarkA11yChanged()
	}
}

var keptLayerGen atomic.Uint64

// RepaintKeptLayers makes every layer a widget keeps across frames
// repaint at its next frame instead of compositing again: a host calls
// it after a frame that failed or went out incomplete, whose layers may
// not hold what was recorded into them.
func RepaintKeptLayers() { keptLayerGen.Add(1) }

// DamageCollector drains a widget tree's pending invalidations into the
// repaint rects one frame owes. It keeps the walk's state and buffers,
// reused by every collection, so a surface that keeps its collector
// drains without allocating once they have grown. One collector serves
// one loop: two trees drained at once need two collectors. The zero
// value is ready to use.
type DamageCollector struct {
	rects        []render.Rect
	moves        []ScrollMove
	kids         kidStack
	backdrop     []render.Rect
	carriedRects []render.Rect
	// covers are the bounds the widgets above the one being walked owe
	// whole: a rect inside one is repainted already.
	covers []render.Rect
	// held is the clip cutting every widget's damage, whatever its own
	// ink, a clipping container's that defers nothing past it.
	held       bool
	icons      uint64
	takesMoves bool
	clip       render.Rect
	clipped    bool
	shift      viewShift
	shiftNext  viewShift
}

// CollectDamage drains every pending invalidation in the tree with a
// collector of its own and returns the repaint rects in root
// coordinates plus whether anything is owed. A frame loop keeps a
// DamageCollector instead, so its walks reuse their buffers.
func CollectDamage(root Widget) (rects []render.Rect, any bool) {
	var c DamageCollector
	return c.Collect(root)
}

// Collect drains every pending invalidation in the tree and returns the
// repaint rects in root coordinates plus whether anything is owed.
// Rects may overlap; the caller can clip painting to their bounding box
// and damage each rect on the wire. Draining clears the flags, so an
// empty result means the tree paints identically to the last frame.
// The rects are the collector's storage, valid until its next
// collection.
func (c *DamageCollector) Collect(root Widget) (rects []render.Rect, any bool) {
	c.takesMoves = false
	c.collect(root)
	return c.rects, len(c.rects) > 0
}

// CollectFrame is Collect for a frame that can copy pixels: a viewport
// that only scrolled reports a ScrollMove and owes only what the move
// exposed. The moves are the collector's storage too, valid until its
// next collection.
func (c *DamageCollector) CollectFrame(root Widget) (rects []render.Rect, moves []ScrollMove, any bool) {
	c.takesMoves = true
	c.collect(root)
	return c.rects, c.moves, len(c.rects) > 0 || len(c.moves) > 0
}

func (c *DamageCollector) collect(root Widget) {
	c.rects, c.moves = c.rects[:0], c.moves[:0]
	if root == nil {
		return
	}
	damageWalks.Add(1)
	c.backdrop = c.backdrop[:0]
	c.icons = icons.Default().Generation()
	c.clip, c.clipped, c.held, c.shift, c.shiftNext = render.Rect{}, false, false, viewShift{}, viewShift{}
	c.covers = c.covers[:0]
	bbox := c.collectInto(root)
	bbox = bbox.Union(c.widenForBackdrops())
	if len(c.rects) > maxDamageRects && !c.dropCovered() {
		c.rects = c.rects[:0]
		if !bbox.Empty() {
			c.rects = append(c.rects, bbox)
		}
	}
}

// dropCovered drops the rects another rect holds, the largest kept
// first: a container that moved owes its whole ink, and so does every
// descendant it carried, inside it. It reports whether what is left
// fits the cap; when it does not, the rects are left for the caller to
// collapse.
func (c *DamageCollector) dropCovered() bool {
	slices.SortFunc(c.rects, func(a, b render.Rect) int { return b.W*b.H - a.W*a.H })
	kept := 0
	for _, r := range c.rects {
		if slices.ContainsFunc(c.rects[:kept], func(k render.Rect) bool { return k.Intersect(r) == r }) {
			continue
		}
		if kept == maxDamageRects {
			return false
		}
		c.rects[kept] = r
		kept++
	}
	c.rects = c.rects[:kept]
	return true
}

func markUnlinked(w, kid Widget) {
	n, k := nodeOf(w), nodeOf(kid)
	if n != nil && (k == nil || k.parent != outerOf(w)) {
		n.markBranchStale()
	}
}

// collectInto walks w, appending drained rects and returning the
// bounding box of everything it appended (empty when nothing). The
// children iterate from the walk's own snapshot buffer, so a
// container that mutates mid-drain changes the next frame, not this
// walk.
func (c *DamageCollector) collectInto(w Widget) render.Rect {
	if n := nodeOf(w); n != nil {
		if !n.damageStale && !n.damageVolatile && (!n.styleDirty || n.hidden) && n.themeSeen == themeGen.Load() && n.styleDmg == styleGen.Load() && n.paintScale == scaleGen.Load() && n.damageIcons == c.icons {
			return render.Rect{}
		}
		n.damageStale, n.damageIcons = false, c.icons
		n.settleLag()
		reach := len(c.backdrop)
		defer func() { n.damageVolatile = len(c.backdrop) != reach }()
	}
	if heldBack(w) || !ownVisible(w) {
		return c.drainGone(w)
	}
	// A style-marked widget recomputes before it drains: pre-order, so
	// a parent's inherited change marks and damages its subtree within
	// this same walk, and a class toggle lands in one frame.
	if n := nodeOf(w); n != nil && n.styleDirty {
		n.restyle(w)
	}
	bbox := render.Rect{}
	if n := nodeOf(w); n != nil {
		if v := n.style(w); v.Has(style.PropBackdropFilter) && !v.Backdrop.Empty() {
			if bs, ok := w.(Boundser); ok {
				reach := v.Backdrop.Extent().Grow(bs.Bounds())
				if c.clipped {
					reach = reach.Intersect(c.clip)
				}
				if !reach.Empty() {
					c.backdrop = append(c.backdrop, reach)
				}
			}
		}
	}
	savedClip, savedClipped, savedHeld, savedShift, covers := c.clip, c.clipped, c.held, c.shift, len(c.covers)
	defer func() {
		c.clip, c.clipped, c.held, c.shift = savedClip, savedClipped, savedHeld, savedShift
		c.covers = c.covers[:covers]
	}()
	n := nodeOf(w)
	clip := c.clipped && n != nil && (c.held || n.ownInkBounded(w))
	if sd, ok := w.(scrollDrainer); ok {
		sd.drainScroll(c)
	}
	bbox = bbox.Union(c.drain(w, clip))
	if c.shiftNext.moved() {
		c.shift.dx += c.shiftNext.dx
		c.shift.dy += c.shiftNext.dy
		c.shiftNext = viewShift{}
	}
	if dc, ok := w.(damageClipper); ok {
		if clip, clips, holds := dc.damageClip(); clips {
			if c.clipped {
				clip = clip.Intersect(c.clip)
			}
			c.clip, c.clipped, c.held = clip, true, holds
		}
	}
	if n != nil && n.culled {
		c.clip, c.clipped = render.Rect{}, true
	}
	watcher, watches := w.(kidDamageWatcher)
	c.kids.each(func(kids []Widget) []Widget { return c.appendKids(w, kids) }, func(k Widget) {
		if k != nil {
			markUnlinked(w, k)
			moved := len(c.moves)
			kb := c.collectInto(k)
			if watches {
				owed := kb
				for _, m := range c.moves[moved:] {
					owed = owed.Union(m.View)
				}
				if !owed.Empty() {
					watcher.kidDamaged(k, owed)
				}
			}
			bbox = bbox.Union(kb)
		}
	})
	if n != nil && !n.inkClosed && n.arranges > 0 {
		n.closeInk()
	}
	return bbox
}

// damageSpanner is a container that finds the children whose damage
// a clip lets through without visiting the rest (a Box's span).
type damageSpanner interface {
	appendDamageKids(buf []Widget, clip render.Rect) []Widget
}

// appendKids appends the children of w the walk visits: under a clip,
// only those whose damage it lets through when w can say which.
func (c *DamageCollector) appendKids(w Widget, kids []Widget) []Widget {
	if ds, ok := w.(damageSpanner); ok && c.clipped {
		return ds.appendDamageKids(kids, c.clip)
	}
	return appendKids(w, kids)
}

func (c *DamageCollector) drain(w Widget, clip bool) render.Rect {
	dn, ok := w.(damageNoder)
	if !ok {
		return render.Rect{}
	}
	var why string
	if debug.Enabled {
		why = damageReasons(nodeOf(w))
	}
	bounds, extras, dirty := dn.takeDamage()
	if !dirty {
		return render.Rect{}
	}
	if debug.Enabled && !bounds.Empty() {
		noteDamage(w, bounds, why)
	}
	bbox := c.emit(bounds, clip, true)
	for _, r := range extras {
		bbox = bbox.Union(c.emit(r, clip, false))
	}
	return bbox
}

func (c *DamageCollector) drainGone(w Widget) render.Rect {
	bbox := c.drain(w, false)
	c.kids.each(func(kids []Widget) []Widget { return appendKids(w, kids) }, func(k Widget) {
		if k == nil {
			return
		}
		if n := nodeOf(k); n != nil {
			if !n.damageStale {
				return
			}
			n.damageStale = false
		}
		bbox = bbox.Union(c.drainGone(k))
	})
	return bbox
}

// emit owes r, clipped when clip holds; a rect inside bounds an
// ancestor owes whole is repainted already and is not owed again. A
// widget's own bounds, whole, read where the move placed it, and cover
// what its descendants owe. Any other rect may have been marked before
// a moved view's move, which carried its pixels, so it is owed there
// too.
func (c *DamageCollector) emit(r render.Rect, clip, whole bool) render.Rect {
	box := render.Rect{}
	for _, d := range [2]render.Rect{r, r.Shifted(c.shift.dx, c.shift.dy)} {
		if clip {
			d = d.Intersect(c.clip)
		}
		if !d.Empty() {
			box = box.Union(d)
			if !slices.ContainsFunc(c.covers, func(k render.Rect) bool { return k.Intersect(d) == d }) {
				c.rects = append(c.rects, d)
				if whole {
					c.covers = append(c.covers, d)
				}
			}
		}
		if whole || !c.shift.moved() {
			break
		}
	}
	return box
}

// widenForBackdrops adds every backdrop reach the damage touches: a
// backdrop filter reads the backdrop around its box, and outside the
// damage the canvas still holds last frame's filtered pixels, so a box
// repaints whole (and the reach around it) whenever any of it does.
// Added reaches can touch further boxes, so it runs to a fixed point.
// It returns the bounding box of what it added.
func (c *DamageCollector) widenForBackdrops() render.Rect {
	added := render.Rect{}
	for grew := true; grew; {
		grew = false
		for i := 0; i < len(c.backdrop); {
			reach := c.backdrop[i]
			if !touches(c.rects, reach) {
				i++
				continue
			}
			c.rects = append(c.rects, reach)
			added = added.Union(reach)
			c.backdrop[i] = c.backdrop[len(c.backdrop)-1]
			c.backdrop = c.backdrop[:len(c.backdrop)-1]
			grew = true
		}
	}
	return added
}

// touches reports whether any rect overlaps r.
func touches(rects []render.Rect, r render.Rect) bool {
	for _, d := range rects {
		if !d.Intersect(r).Empty() {
			return true
		}
	}
	return false
}

// InkRect is the rect w paints over: the rect it is shown at grown by
// what its paint overflows it with, a shadow or an outline, and by the
// extent a widget painting past its ink declares (a toast's shadow ring
// and entrance slide).
func InkRect(w Widget) render.Rect {
	r := ShownRect(w)
	if n := nodeOf(w); n != nil {
		r = n.ink.Grow(r)
	}
	if pe, ok := w.(paintExtenter); ok {
		r = r.Union(pe.paintExtent())
	}
	return r
}

// paintExtenter is a widget whose paint can reach past its ink.
type paintExtenter interface{ paintExtent() render.Rect }

// DamageArea returns the total pixel area the rects cover, counting
// overlaps once per rect. Tests use it to pin how much of a frame a
// damage-restricted repaint touches.
func DamageArea(rects []render.Rect) int {
	area := 0
	for _, r := range rects {
		if !r.Empty() {
			area += r.W * r.H
		}
	}
	return area
}
