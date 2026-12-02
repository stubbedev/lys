package widget

import "github.com/stubbedev/lys/lib/render"

// PaintReach is how far root's tree, as last arranged, paints outside
// root's bounds: every widget's ink (a box shadow, an outline) and every
// Revealer's through each frame of the transitions it plays or reserves,
// cut by the clips that hold them. A surface sized to root reserves it
// around root, so neither the elevation nor the motion meets the
// surface's edge.
func PaintReach(root Widget) render.Insets {
	var walk reachWalk
	return overhang(ShownRect(root), walk.reach(root, render.Rect{}, false))
}

// reachWalk measures what a subtree paints over. kids is the walk's
// child stack, kept between walks so a frame measuring its subtree
// allocates nothing.
type reachWalk struct {
	kids []Widget
}

// reach is the rect w and its descendants paint over, each cut by clip
// when clipped holds and by the clips between it and w.
func (rw *reachWalk) reach(w Widget, clip render.Rect, clipped bool) render.Rect {
	if !ownVisible(w) {
		return render.Rect{}
	}
	if r, ok := w.(*Revealer); ok {
		return clipReach(r.motionReach(), clip, clipped)
	}
	reach := clipReach(InkRect(w), clip, clipped)
	if dc, ok := w.(damageClipper); ok {
		if own, clips, _ := dc.damageClip(); clips {
			if clipped {
				own = own.Intersect(clip)
			}
			clip, clipped = own, true
		}
	}
	start := len(rw.kids)
	rw.kids = appendKids(w, rw.kids)
	end := len(rw.kids)
	for i := start; i < end; i++ {
		if kid := rw.kids[i]; kid != nil {
			reach = reach.Union(rw.reach(kid, clip, clipped))
		}
	}
	clear(rw.kids[start:end])
	rw.kids = rw.kids[:start]
	return reach
}

func clipReach(r, clip render.Rect, clipped bool) render.Rect {
	if clipped {
		return r.Intersect(clip)
	}
	return r
}

// overhang is how far r reaches past b on each side, nothing on a side
// it stays inside.
func overhang(b, r render.Rect) render.Insets {
	if r.Empty() {
		return render.Insets{}
	}
	return render.Insets{
		Top:    max(0, b.Y-r.Y),
		Right:  max(0, r.X+r.W-(b.X+b.W)),
		Bottom: max(0, r.Y+r.H-(b.Y+b.H)),
		Left:   max(0, b.X-r.X),
	}
}
