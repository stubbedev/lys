package widget

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
)

type unseenCase struct {
	name  string
	build func(t *testing.T, content Widget) (root Widget, reveal func())
}

func unseenCases() []unseenCase {
	return []unseenCase{
		{name: "hidden stack page", build: func(_ *testing.T, content Widget) (Widget, func()) {
			s := NewStack().Add("other", newStub(300, 200)).Add("page", content)
			s.SetTransition(StackNone, 0)
			s.Show("other")
			return s, func() { s.Show("page") }
		}},
		{name: "scrolled out of view", build: func(_ *testing.T, content Widget) (Widget, func()) {
			col := NewBox(Column, 0, 0).Append(newStub(300, 800), false).Append(content, false)
			s := NewScroll(col)
			return s, func() { s.SetOffset(0, 760) }
		}},
		{name: "carousel page off to the side", build: func(t *testing.T, content Widget) (Widget, func()) {
			c := NewCarousel(TextFace{Font: adaptiveFace(t), Px: 14})
			c.Append(newStub(300, 200))
			c.Append(content)
			return c, func() { c.SetPage(1) }
		}},
		{name: "closed revealer", build: func(_ *testing.T, content Widget) (Widget, func()) {
			r := NewRevealer(content)
			r.SetTransition(RevealNone)
			return NewBox(Column, 0, 0).Append(r, false), func() { r.SetRevealed(true) }
		}},
		{name: "visibility hidden", build: func(_ *testing.T, content Widget) (Widget, func()) {
			content.(*Box).AddClass("hid")
			return NewBox(Column, 0, 0).Append(content, false), func() { content.(*Box).RemoveClass("hid") }
		}},
	}
}

func unseenFrame(root Widget) {
	SizeWithin(root, Size{W: 300, H: 200})
	root.Arrange(render.Rect{W: 300, H: 200})
	CollectDamage(root)
	data := make([]byte, render.Stride(300)*200)
	root.Paint(render.New(data, render.Stride(300), 300, 200))
}

func TestLoopingAnimationsParkWhileNoPaintReachesThem(t *testing.T) {
	for _, tc := range unseenCases() {
		t.Run(tc.name, func(t *testing.T) {
			c := pinAnimClock(t)
			loadCSS(t, `@keyframes pulse { from { opacity: 1; } to { opacity: 0.2; } }
				.kf { animation: pulse 500ms linear infinite; }
				.hid { visibility: hidden; }`)
			sp := NewSpinner(24)
			sp.SetSpinning(true)
			kf := NewBox(Column, 0, 0)
			kf.AddClass("kf")
			kf.SetSizeRequest(20, 20)
			content := NewBox(Column, 0, 0).Append(sp, false).Append(kf, false)
			root, reveal := tc.build(t, content)
			c.host(t, root)
			for range 2 {
				unseenFrame(root)
				AttachAnimations(c.clock)
			}

			gen := DamageGeneration()
			stepped := c.step()
			if stepped || c.active() || c.scheduled() {
				t.Errorf("unseen animations keep the clock: stepped %v, active %v, scheduled %v", stepped, c.active(), c.scheduled())
			}
			if got := DamageGeneration(); got != gen {
				t.Errorf("an unseen step moved the damage generation %d -> %d", gen, got)
			}

			reveal()
			unseenFrame(root)
			AttachAnimations(c.clock)
			if !c.scheduled() {
				t.Fatal("revealed animations did not restart the clock")
			}
			angle, opacity := sp.angle, kf.style(kf).Opacity
			gen = DamageGeneration()
			c.step()
			if sp.angle == angle {
				t.Error("the revealed spinner did not turn")
			}
			if kf.style(kf).Opacity == opacity {
				t.Error("the revealed keyframes did not run")
			}
			if DamageGeneration() == gen {
				t.Error("the revealed step damaged nothing")
			}
		})
	}
}

func TestOnScreenFollowsThePaintWalk(t *testing.T) {
	for _, tc := range unseenCases() {
		t.Run(tc.name, func(t *testing.T) {
			c := pinAnimClock(t)
			loadCSS(t, `.hid { visibility: hidden; }`)
			sp := NewSpinner(24)
			content := NewBox(Column, 0, 0).Append(sp, false)
			root, reveal := tc.build(t, content)
			c.host(t, root)
			unseenFrame(root)
			if onScreen(sp) {
				t.Error("onScreen holds for a spinner no paint reaches")
			}
			reveal()
			unseenFrame(root)
			if !onScreen(sp) {
				t.Error("onScreen fails for a spinner the paint reaches")
			}
		})
	}
}

func TestALeavingStackPageAnimatesUntilTheSwitchEnds(t *testing.T) {
	c := pinAnimClock(t)
	sp := NewSpinner(24)
	sp.SetSpinning(true)
	s := NewStack().Add("leaving", NewBox(Column, 0, 0).Append(sp, false)).Add("shown", newStub(300, 200))
	s.SetTransition(StackCrossfade, 200*time.Millisecond)
	s.Show("leaving")
	c.host(t, s)
	unseenFrame(s)
	AttachAnimations(c.clock)

	s.Show("shown")
	for s.Switching() {
		unseenFrame(s)
		AttachAnimations(c.clock)
		angle := sp.angle
		if !c.step() {
			t.Fatal("the switch stopped scheduling before it ended")
		}
		if s.Switching() && sp.angle == angle {
			t.Fatalf("the leaving page's spinner froze mid-switch at %v", angle)
		}
	}

	unseenFrame(s)
	AttachAnimations(c.clock)
	if onScreen(sp) {
		t.Error("onScreen holds for the left page once the switch ended")
	}
	c.step()
	if c.active() || c.scheduled() {
		t.Errorf("the left page's spinner keeps the clock: active %v, scheduled %v", c.active(), c.scheduled())
	}
}
