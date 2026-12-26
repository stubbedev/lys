package compositor

import (
	"image"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/render/soft"
	"github.com/stubbedev/lys/wm/internal/surface"
)

var carryBounds = image.Rect(0, 0, 400, 200)

func slidWall(x int, extra ...drawOp) []drawOp {
	wall := image.Rect(x, 20, x+300, 180)
	ops := []drawOp{
		{fill: true, color: Background, dst: carryBounds, opaque: true},
		{fill: true, color: render.Color(0xff306090), dst: wall, opaque: true, mask: render.Mask{Keep: render.RoundRect{Rect: wall, Radius: 8}}},
		{fill: true, color: render.Color(0x80400000), dst: image.Rect(x+20, 40, x+120, 90)},
	}
	return append(ops, extra...)
}

func carriedScene(prev, cur []drawOp, content map[*surface.Surface][]image.Rectangle) *scene {
	sc := newScene()
	sc.prev.ops, sc.cur.ops = prev, cur
	sc.prev.cursorFrom, sc.cur.cursorFrom = len(prev), len(cur)
	sc.drawn = true
	for s, d := range content {
		sc.damaged(s, d)
	}
	sc.diffCarrying(carryBounds)
	return sc
}

func carriedPx(sc *scene) int {
	return render.Region(sc.carry.rects).Area()
}

func TestASlideCarriesWhatMovedAndPaintsWhatItExposed(t *testing.T) {
	sc := carriedScene(slidWall(-50), slidWall(-40), nil)
	if sc.carry.offset != image.Pt(-10, 0) {
		t.Fatalf("the slide carries from %v, want (-10,0)", sc.carry.offset)
	}
	want := image.Rect(10, 0, 400, 200)
	got := render.Region(sc.carry.rects)
	if got.Area() != want.Dx()*want.Dy() || got.AreaIn(want) != got.Area() {
		t.Fatalf("the slide carries %v, want %v", sc.carry.rects, want)
	}
	f := backend.Frame{Target: soft.NewBuffer(400, 200), Previous: soft.NewBuffer(400, 200), Age: 2}
	changed := sc.repaintFor(f, carryBounds)
	paint, carry := sc.carry.into(f, changed)
	if len(carry) != 1 || carry[0].From != f.Previous || carry[0].Offset != image.Pt(-10, 0) {
		t.Fatalf("the frame carries %+v", carry)
	}
	if exposed := image.Rect(0, 20, 10, 180); paint.Area() != exposed.Dx()*exposed.Dy() || paint.AreaIn(exposed) != paint.Area() {
		t.Errorf("the frame paints %v, want the strip %v the slide exposed", paint, exposed)
	}
	if carried := render.Region(carry[0].Rects).Area(); carried+paint.Area() != changed.Area() {
		t.Errorf("the frame carries %d and paints %d of the %d px that changed", carried, paint.Area(), changed.Area())
	}
}

func TestACarryLeavesOutWhatElseChanged(t *testing.T) {
	tex, err := soft.New().NewBlankTexture(render.ARGB8888, image.Pt(10, 10))
	if err != nil {
		t.Fatal(err)
	}
	still := drawOp{tex: tex, src: render.FRect{W: 10, H: 10}.Source(), dst: image.Rect(200, 100, 230, 130), alpha: 1, transform: render.Normal}
	s := &surface.Surface{}
	committed := drawOp{surface: s, size: image.Pt(300, 160), dst: image.Rect(60, 20, 360, 180), alpha: 1, transform: render.Normal, tex: still.tex, src: render.FRect{W: 10, H: 10}.Source()}
	moved := committed
	moved.dst = image.Rect(50, 20, 350, 180)
	for name, c := range map[string]struct {
		prev, cur []drawOp
		content   map[*surface.Surface][]image.Rectangle
		excluded  image.Rectangle
	}{
		"an op that stayed over the slide": {slidWall(50, still), slidWall(60, still), nil, still.dst},
		"an op that changed over the slide": {
			slidWall(50, drawOp{fill: true, color: render.Color(0xff00ff00), dst: image.Rect(300, 50, 320, 70)}),
			slidWall(60, drawOp{fill: true, color: render.Color(0xff0000ff), dst: image.Rect(310, 50, 330, 70)}),
			nil, image.Rect(310, 50, 330, 70),
		},
		"a commit to a surface that slid": {slidWall(50, moved), slidWall(60, committed), map[*surface.Surface][]image.Rectangle{s: {image.Rect(100, 50, 140, 90)}}, image.Rect(160, 70, 200, 110)},
	} {
		sc := carriedScene(c.prev, c.cur, c.content)
		if carriedPx(sc) == 0 {
			t.Errorf("%s: nothing carries", name)
			continue
		}
		for _, r := range sc.carry.rects {
			if r.Overlaps(c.excluded) {
				t.Errorf("%s: the carry %v takes in %v", name, r, c.excluded)
			}
		}
	}
}

func TestNoCarryWithoutASlide(t *testing.T) {
	for name, c := range map[string]struct {
		prev, cur []drawOp
		carries   bool
	}{
		"an identical frame":           {slidWall(50), slidWall(50), true},
		"a carry the output forbids":   {slidWall(50), slidWall(60), false},
		"a wall that grew as it moved": {slidWall(50), append(slidWall(60)[:1:1], drawOp{fill: true, color: render.Color(0xff000000), dst: image.Rect(60, 20, 380, 180), opaque: true}), true},
	} {
		sc := newScene()
		sc.prev.ops, sc.cur.ops = c.prev, c.cur
		sc.prev.cursorFrom, sc.cur.cursorFrom = len(c.prev), len(c.cur)
		sc.drawn = true
		if c.carries {
			sc.diffCarrying(carryBounds)
		} else {
			sc.diff(carryBounds)
		}
		if len(sc.carry.rects) != 0 {
			t.Errorf("%s carries %v", name, sc.carry.rects)
		}
	}
}

func TestACarryNeedsThePreviousFrameAtItsSize(t *testing.T) {
	sc := carriedScene(slidWall(50), slidWall(60), nil)
	for name, f := range map[string]backend.Frame{
		"no previous frame":        {Target: soft.NewBuffer(400, 200), Age: 2},
		"a previous of other size": {Target: soft.NewBuffer(400, 200), Previous: soft.NewBuffer(200, 200), Age: 2},
	} {
		changed := sc.repaintFor(f, carryBounds)
		paint, carry := sc.carry.into(f, changed)
		if len(carry) != 0 || paint.Area() != changed.Area() {
			t.Errorf("%s: the frame carries %+v and paints %d of %d", name, carry, paint.Area(), changed.Area())
		}
	}
}

func TestPlanningACarryAllocatesNothingOnceWarm(t *testing.T) {
	prev, cur := slidWall(50), slidWall(60)
	sc := carriedScene(prev, cur, nil)
	f := backend.Frame{Target: soft.NewBuffer(400, 200), Previous: soft.NewBuffer(400, 200), Age: 1}
	step := func() {
		sc.diffCarrying(carryBounds)
		sc.carry.into(f, sc.repaintFor(f, carryBounds))
	}
	step()
	if allocs := testbuild.AllocsPerRun(100, step); allocs != 0 {
		t.Fatalf("%v allocations per carried diff", allocs)
	}
}
