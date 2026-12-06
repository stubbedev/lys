package widget

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

type frameAudit struct {
	t      *testing.T
	c      *animClock
	root   Widget
	w, h   int
	prev   []byte
	frames []auditedFrame
}

type auditedFrame struct {
	damage  []render.Rect
	changed render.Rect
}

func (f auditedFrame) damaged() render.Rect {
	var u render.Rect
	for _, r := range f.damage {
		u = u.Union(r)
	}
	return u
}

func (f auditedFrame) area() int {
	a := 0
	for _, r := range f.damage {
		a += r.W * r.H
	}
	return a
}

func newFrameAudit(t *testing.T, c *animClock, root Widget, w, h int) *frameAudit {
	t.Helper()
	a := &frameAudit{t: t, c: c, root: root, w: w, h: h}
	c.host(t, root)
	a.prev = a.render()
	AttachAnimations(&c.clock)
	return a
}

func (a *frameAudit) render() []byte {
	SizeWithin(a.root, Size{W: a.w, H: a.h})
	a.root.Arrange(render.Rect{W: a.w, H: a.h})
	CollectDamage(a.root)
	return a.paint()
}

func (a *frameAudit) paint() []byte {
	data := make([]byte, render.Stride(a.w)*a.h)
	a.root.Paint(render.New(data, render.Stride(a.w), a.w, a.h))
	return data
}

func (a *frameAudit) drive() {
	a.t.Helper()
	for a.frame() {
		if len(a.frames) > 1000 {
			a.t.Fatal("the animation did not settle")
		}
	}
}

func (a *frameAudit) steps(n int) {
	a.t.Helper()
	for range n {
		if !a.frame() {
			a.t.Fatal("the animation stopped")
		}
	}
}

func (a *frameAudit) frame() bool {
	a.t.Helper()
	if !a.c.step() {
		return false
	}
	{
		SizeWithin(a.root, Size{W: a.w, H: a.h})
		a.root.Arrange(render.Rect{W: a.w, H: a.h})
		rects, _ := CollectDamage(a.root)
		f := auditedFrame{damage: slices.Clone(rects)}
		cur := a.paint()
		stride := render.Stride(a.w)
		for y := range a.h {
			for x := range a.w {
				i := y*stride + 4*x
				if slices.Equal(cur[i:i+4], a.prev[i:i+4]) {
					continue
				}
				f.changed = f.changed.Union(render.Rect{X: x, Y: y, W: 1, H: 1})
				if !slices.ContainsFunc(f.damage, func(r render.Rect) bool { return r.Contains(x, y) }) {
					a.t.Fatalf("frame %d changed pixel (%d, %d) outside its damage %v", len(a.frames), x, y, f.damage)
				}
			}
		}
		a.prev = cur
		a.frames = append(a.frames, f)
	}
	return true
}

func (a *frameAudit) noDamageWithoutChange() {
	a.t.Helper()
	if len(a.frames) == 0 {
		a.t.Fatal("no frame ran")
	}
	for i, f := range a.frames {
		if f.changed.Empty() && len(f.damage) > 0 {
			a.t.Errorf("frame %d of %d changed no pixel yet damaged %v", i, len(a.frames), f.damage)
		}
	}
}

func TestExpanderFramesDamageOnlyWhatMoves(t *testing.T) {
	c := pinAnimClock(t)
	loadCSS(t, `.body { background-color: #3366cc; }`)
	body := NewBox(Column, 0, 0)
	body.AddClass("body")
	body.SetSizeRequest(200, 47)
	e := NewExpander(entryFace(t), "Advanced", body)
	a := newFrameAudit(t, c, e, 300, 120)
	e.SetOpen(true)
	a.drive()
	a.noDamageWithoutChange()
	e.SetOpen(false)
	a.drive()
	a.noDamageWithoutChange()
}

func TestRevealerSlideFramesDamageOnlyWhatMoves(t *testing.T) {
	for _, collapse := range []bool{false, true} {
		t.Run(map[bool]string{false: "slide", true: "collapsing slide"}[collapse], func(t *testing.T) {
			c := pinAnimClock(t)
			loadCSS(t, `.body { background-color: #3366cc; }`)
			body := NewBox(Column, 0, 0)
			body.AddClass("body")
			body.SetSizeRequest(300, 80)
			r := NewRevealer(body)
			r.SetTransition(RevealSlideDown)
			r.SetCollapse(collapse)
			root := NewBox(Column, 0, 0).Append(r, false)
			a := newFrameAudit(t, c, root, 300, 100)
			r.SetRevealed(true)
			a.drive()
			a.noDamageWithoutChange()
			if r.layer != nil {
				t.Error("the landed reveal kept its layer")
			}
			r.SetRevealed(false)
			a.drive()
			a.noDamageWithoutChange()
		})
	}
}

func TestScrollBarFadeDamagesTheThumbAlone(t *testing.T) {
	c := pinAnimClock(t)
	s := NewScroll(newStub(40, 400))
	s.ShowBars = true
	a := newFrameAudit(t, c, s, 60, 100)
	s.SetHovered(true)
	a.drive()
	s.SetHovered(false)
	a.drive()
	a.noDamageWithoutChange()
	_, thumb := s.vBarGeometry()
	faded := 0
	for i, f := range a.frames {
		if len(f.damage) == 0 {
			continue
		}
		faded++
		if f.damaged() != thumb || f.area() != thumb.W*thumb.H {
			t.Errorf("fade frame %d damaged %v, want the thumb %v", i, f.damage, thumb)
		}
	}
	if faded == 0 {
		t.Fatal("the fade damaged no frame")
	}
}

func TestScrollBarFadeDamagesAPaintedTrack(t *testing.T) {
	c := pinAnimClock(t)
	loadCSS(t, `scrolledwindow { scrollbar-color: #ff0000 #00ff00; }`)
	s := NewScroll(newStub(40, 400))
	s.ShowBars = true
	a := newFrameAudit(t, c, s, 60, 100)
	s.SetHovered(true)
	a.drive()
	a.noDamageWithoutChange()
	track, _ := s.vBarGeometry()
	for i, f := range a.frames {
		if len(f.damage) > 0 && f.damaged() != track {
			t.Errorf("fade frame %d damaged %v, want the painted track %v", i, f.damage, track)
		}
	}
}

func TestPulseFramesDamageTheMovingBlock(t *testing.T) {
	c := pinAnimClock(t)
	bar := NewProgressBar(0)
	bar.SetPulsing(true)
	root := NewBox(Column, 0, 0).Append(bar, true)
	a := newFrameAudit(t, c, root, 400, 40)
	a.steps(60)
	a.noDamageWithoutChange()
	block := int(float64(bar.trough.bounds.W)*pulseBlock) + 2
	for i, f := range a.frames {
		if d := f.damaged(); d.W > 2*block || d.Intersect(bar.trough.bounds) != d {
			t.Errorf("pulse frame %d damaged %v, want the old and new blocks inside the trough %v", i, d, bar.trough.bounds)
		}
	}
}
