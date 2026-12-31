package compositor

import (
	"image"
	"slices"
	"time"

	"github.com/stubbedev/lys/wm/internal/wm"
)

type relayouts struct {
	rank    map[wm.WindowID]int
	kept    []int
	stays   []bool
	windows []wm.WindowID
	areas   []image.Rectangle
	popups  []placedPopup
}

func (r *relayouts) diff(was, now wm.Arrangement) (windows []wm.WindowID, areas []image.Rectangle) {
	if r.rank == nil {
		r.rank = map[wm.WindowID]int{}
	}
	clear(r.rank)
	for i, p := range was.Windows {
		r.rank[p.ID] = i
	}
	r.kept, r.windows, r.areas = r.kept[:0], r.windows[:0], r.areas[:0]
	r.stays = slices.Grow(r.stays[:0], len(was.Windows))[:len(was.Windows)]
	clear(r.stays)
	for _, p := range now.Windows {
		i, had := r.rank[p.ID]
		if had {
			r.stays[i] = true
		}
		if had && was.Windows[i] == p {
			r.kept = append(r.kept, i)
			continue
		}
		r.windows = append(r.windows, p.ID)
	}
	for i, p := range was.Windows {
		if r.stays[i] {
			continue
		}
		r.windows = append(r.windows, p.ID)
		if drawn(p) {
			r.areas = append(r.areas, p.Rect)
		}
	}
	r.areas = restacked(was.Windows, r.kept, r.areas)
	r.areas = changedRects(was.TabBars, now.TabBars, sameTabBar, tabBarRect, r.areas)
	r.areas = changedRects(was.Rings, now.Rings, sameRing, ringRect, r.areas)
	return r.windows, r.areas
}

func drawn(p wm.Placement) bool {
	return p.Visible || p.Offscreen
}

func restacked(was []wm.Placement, kept []int, areas []image.Rectangle) []image.Rectangle {
	if slices.IsSorted(kept) {
		return areas
	}
	for i, below := range kept {
		for _, above := range kept[i+1:] {
			if below < above {
				continue
			}
			x, y := was[below], was[above]
			if r := x.Rect.Intersect(y.Rect); drawn(x) && drawn(y) && !r.Empty() {
				areas = append(areas, r)
			}
		}
	}
	return areas
}

func changedRects[T any](was, now []T, same func(T, T) bool, rect func(T) image.Rectangle, areas []image.Rectangle) []image.Rectangle {
	areas = appendMissing(was, now, same, rect, areas)
	return appendMissing(now, was, same, rect, areas)
}

func appendMissing[T any](from, in []T, same func(T, T) bool, rect func(T) image.Rectangle, areas []image.Rectangle) []image.Rectangle {
	for _, x := range from {
		found := false
		for _, y := range in {
			if same(x, y) {
				found = true
				break
			}
		}
		if !found {
			areas = append(areas, rect(x))
		}
	}
	return areas
}

func sameTabBar(x, y wm.TabBar) bool {
	return x.Rect == y.Rect && x.Active == y.Active && x.Workspace == y.Workspace && x.Shown == y.Shown && x.Clip == y.Clip && slices.Equal(x.Tabs, y.Tabs)
}

func tabBarRect(b wm.TabBar) image.Rectangle {
	return b.Rect
}

func sameRing(x, y wm.GroupRing) bool {
	return x == y
}

func ringRect(r wm.GroupRing) image.Rectangle {
	return r.Rect
}

func (c *Compositor) relaid(was, now wm.Arrangement, at time.Duration, changed []reshapedTree) []reshapedTree {
	windows, areas := c.relayouts.diff(was, now)
	for _, id := range windows {
		if w := c.windowByID(id); w != nil {
			changed = c.windowTrees(w, at, changed)
		}
	}
	for _, r := range areas {
		changed = append(changed, reshapedTree{at: r})
	}
	return changed
}

func (c *Compositor) windowTrees(w *window, now time.Duration, into []reshapedTree) []reshapedTree {
	shown := w.shown(now)
	top := reshapedTree{root: w.top.Surface()}
	if shown {
		top.at = w.motion.Source().Union(w.motion.Target())
	}
	into = append(into, top)
	c.relayouts.popups = appendPopups(c.relayouts.popups[:0], w.top.Popups(), c.contentMin(w))
	for _, p := range c.relayouts.popups {
		t := reshapedTree{root: p.popup.Surface()}
		if shown {
			t.at = flat(p.origin).extent(t.root.TreeBounds())
		}
		into = append(into, t)
	}
	clear(c.relayouts.popups)
	return into
}

func (c *Compositor) overviewReached(changed []reshapedTree) []reshapedTree {
	if c.overview == nil || len(changed) == 0 {
		return changed
	}
	for _, o := range c.outputs {
		if c.overview.views[o] != nil {
			changed = append(changed, reshapedTree{at: o.Logical()})
		}
	}
	return changed
}

func (c *Compositor) takeReached() []reshapedTree {
	r := c.reached[:0]
	c.reached = nil
	return r
}

func (c *Compositor) scheduleChanged(changed []reshapedTree) error {
	err := c.scheduleReached(changed)
	clear(changed)
	c.reached = changed[:0]
	return err
}
