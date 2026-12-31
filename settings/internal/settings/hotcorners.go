package settings

import (
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	cornerScreenW = 160
	cornerScreenH = 100
	cornerDotR    = 8
	// cornerMarkR is the dot inside a corner that does something.
	cornerMarkR = 3
)

var hotCornerKeys = []string{"top_left", "top_right", "bottom_left", "bottom_right"}

func hotCornersRow() rowSpec {
	paths := make([]string, len(hotCornerKeys))
	for i, c := range hotCornerKeys {
		paths[i] = "hot_corners." + c
	}
	return wmField(paths[0], withKey("wm-hot-corners-corners"), func(r *rowSpec) {
		r.fullWidth = true
		r.also = paths[1:]
		r.composed = func(k *kit, be backend, _ config.FieldMeta) control {
			return newHotCorners(k, paths, placesAt(be, paths))
		}
	})
}

type hotCorners struct {
	onOwn[*reflow]
	k        *kit
	paths    []string
	slots    []valuePlace
	screen   *cornerScreen
	title    *widget.Label
	editor   *widget.Box
	current  control
	selected int
}

// newHotCorners is the screen whose corners pick which one the side
// edits: the picked corner's name starts the side's first line and its
// Inherit, Off and On end it on the control edge, the corner's fields
// under them. The screen stands a section's gap off the side, so its
// right-hand corners never touch the name.
func newHotCorners(k *kit, paths []string, slots []valuePlace) *hotCorners {
	h := &hotCorners{k: k, paths: paths, slots: slots}
	h.setRoot(newReflow(sectionGap()), h)
	h.root.AddClass("hot-corners")
	h.screen = newCornerScreen(h)
	h.editor = gapBox(widget.Column)
	h.root.add(h.screen, false, widget.AlignStart)
	h.root.add(h.editor, true, widget.AlignStart)
	h.choose(0)
	return h
}

func (h *hotCorners) set(i int) bool {
	v := slotOf[any](h.slots[i]).shown()
	on, isBool := v.(bool)
	return v != nil && (!isBool || on)
}

func (h *hotCorners) choose(i int) {
	h.selected = i
	h.title = h.k.label(locale.T().Get(wmKey(h.paths[i])))
	h.editor.Clear()
	h.current = newHeadedWMSwitch(h.k, h.slots[i], wmItemFields(h.k.wm, wmObject(wmPath(h.paths[i]), "hot_corners.corner")), h.title)
	h.editor.Append(h.current.widget(), false)
	h.screen.mark()
	h.screen.Invalidate()
}

func (h *hotCorners) refresh() {
	h.current.refresh()
	h.screen.mark()
}

type cornerScreen struct {
	widget.Base
	h       *hotCorners
	handles []*spot[int]
	// marked are the corners that do something.
	marked []bool
}

// mark has the screen mark the corners that do something now.
func (s *cornerScreen) mark() {
	marked := make([]bool, len(s.handles))
	for i := range marked {
		marked[i] = s.h.set(i)
	}
	if !slices.Equal(marked, s.marked) {
		s.marked = marked
		s.Invalidate()
	}
}

func newCornerScreen(h *hotCorners) *cornerScreen {
	s := &cornerScreen{Base: widget.NewBase(), h: h, marked: make([]bool, len(h.paths))}
	for i, p := range h.paths {
		c := newSpot(i, h.choose)
		c.SetAccessibleName(locale.T().Get(wmKey(p)))
		s.handles = append(s.handles, c)
		widget.SetParents(s, c)
	}
	return s
}

func (s *cornerScreen) dots() []render.Rect {
	b := s.Bounds()
	d := 2 * cornerDotR
	left, right := b.X, b.X+b.W-d
	top, bottom := b.Y, b.Y+b.H-d
	return []render.Rect{{X: left, Y: top, W: d, H: d}, {X: right, Y: top, W: d, H: d}, {X: left, Y: bottom, W: d, H: d}, {X: right, Y: bottom, W: d, H: d}}
}

func (s *cornerScreen) Children() []widget.Widget { return s.AppendChildren(nil) }

func (s *cornerScreen) AppendChildren(buf []widget.Widget) []widget.Widget {
	return appendWidgets(buf, s.handles)
}

func (s *cornerScreen) Measure(axis widget.Axis, _ int) widget.Sizes {
	if axis == widget.Row {
		return widget.FixedSizes(cornerScreenW)
	}
	return widget.FixedSizes(cornerScreenH)
}

func (s *cornerScreen) Arrange(r render.Rect) {
	s.ArrangeSelf(r)
	for i, d := range s.dots() {
		widget.ArrangeOwn(s.handles[i], d)
	}
}

func (s *cornerScreen) Paint(cv *render.Canvas) {
	th := widget.Current()
	b := s.Bounds()
	screen := render.Rect{X: b.X + cornerDotR, Y: b.Y + cornerDotR, W: b.W - 2*cornerDotR, H: b.H - 2*cornerDotR}
	cv.RoundedRect(screen, tileRadius, th.MutedColor())
	cv.RoundedBorder(screen, render.UniformCorners(tileRadius), render.UniformInsets(1), th.Border)
	for i, d := range s.dots() {
		selected := i == s.h.selected
		fill, mark := th.CardColor(), th.Accent
		if selected {
			fill, mark = th.Accent, th.OnAccent
		}
		cv.RoundedRect(d, cornerDotR, fill)
		if s.marked[i] {
			m := render.Rect{X: d.X + cornerDotR - cornerMarkR, Y: d.Y + cornerDotR - cornerMarkR, W: 2 * cornerMarkR, H: 2 * cornerMarkR}
			cv.RoundedRect(m, cornerMarkR, mark)
		}
		switch {
		case widget.FocusVisible(s.handles[i]):
			cv.RoundedBorder(d, render.UniformCorners(cornerDotR), render.UniformInsets(focusRing), th.Text)
		case !selected:
			cv.RoundedBorder(d, render.UniformCorners(cornerDotR), render.UniformInsets(1), spotRing(th))
		}
	}
}

func (s *cornerScreen) HitTest(p widget.Point) widget.Widget { return s.HitLeaf(s, p) }

func (s *cornerScreen) PressAt(p widget.Point) {
	for i, d := range s.dots() {
		if d.Contains(p.X, p.Y) {
			s.h.choose(i)
			return
		}
	}
}

func (s *cornerScreen) FocusMoved(_, _ widget.Widget) { s.Invalidate() }
