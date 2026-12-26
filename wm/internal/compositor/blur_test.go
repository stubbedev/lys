package compositor

import (
	"errors"
	"image"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/wm/internal/region"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/render/soft"
	"github.com/stubbedev/lys/wm/internal/surface"
)

type countedTarget struct {
	render.TextureTarget
	destroyed *int
}

func (t countedTarget) Destroy() error {
	*t.destroyed++
	return nil
}

func TestABlurUnusedIsKeptForASecondAndDroppedWhenIdleOrDestroyed(t *testing.T) {
	var destroyed int
	var bc blurCaches
	kept, dropped, gone := new(surface.Surface), new(surface.Surface), new(surface.Surface)
	for _, s := range []*surface.Surface{kept, dropped, gone} {
		bc.of(s).chain = []render.TextureTarget{countedTarget{destroyed: &destroyed}}
	}
	bc.shared().chain = []render.TextureTarget{countedTarget{destroyed: &destroyed}}
	frame := func(now time.Duration, used ...*blurCache) {
		t.Helper()
		for _, b := range used {
			b.used = true
		}
		if err := bc.endFrame(now); err != nil {
			t.Fatal(err)
		}
	}

	frame(0, bc.of(kept), bc.of(dropped), bc.shared())
	frame(blurKeep/2, bc.of(kept))
	if destroyed != 0 || len(bc.bySurface) != 3 || bc.xray == nil {
		t.Fatalf("half a second unused: %d destroyed, caches %v, xray %v", destroyed, bc.bySurface, bc.xray)
	}
	frame(blurKeep, bc.of(kept))
	if destroyed != 3 || len(bc.bySurface) != 1 || bc.bySurface[kept] == nil || bc.xray != nil {
		t.Fatalf("a second unused: %d destroyed, caches %v, xray %v", destroyed, bc.bySurface, bc.xray)
	}

	if err := bc.dropAbsent(); err != nil {
		t.Fatal(err)
	}
	if destroyed != 3 || bc.bySurface[kept] == nil {
		t.Fatalf("idle dropped the chain the last frame drew: %d destroyed", destroyed)
	}
	frame(blurKeep + time.Millisecond)
	if err := bc.dropAbsent(); err != nil {
		t.Fatal(err)
	}
	if destroyed != 4 || len(bc.bySurface) != 0 {
		t.Fatalf("idle kept a chain the last frame did not draw: %d destroyed, caches %v", destroyed, bc.bySurface)
	}

	bc.of(gone).chain = []render.TextureTarget{countedTarget{destroyed: &destroyed}}
	if err := errors.Join(bc.forget(gone), bc.forget(kept)); err != nil {
		t.Fatal(err)
	}
	if destroyed != 5 || len(bc.bySurface) != 0 {
		t.Fatalf("a destroyed surface's chain: %d destroyed, caches %v", destroyed, bc.bySurface)
	}
}

func TestABlurBackFromAbsenceIsStaleOnlyIfWhatItBlursWasCommitted(t *testing.T) {
	c := &Compositor{committedAt: map[*surface.Surface]uint64{}}
	below, other := new(surface.Surface), new(surface.Surface)
	ops := []drawOp{{fill: true}, {surface: below}}
	c.contentChanged(below)
	epoch := c.contentEpoch
	c.contentChanged(other)
	if c.committedSince(ops, epoch) {
		t.Error("a commit to a surface the chain does not blur made it stale")
	}
	c.contentChanged(below)
	if !c.committedSince(ops, epoch) {
		t.Error("a commit to a surface the chain blurs left it fresh")
	}
}

func TestABlurAreaFollowsAShapeWithoutReallocating(t *testing.T) {
	bounds := image.Rect(0, 0, 1000, 600)
	var b blurCache
	small := image.Rect(10, 10, 60, 60)
	first := b.areaFor(small, bounds)
	if first.Size() != image.Pt(100, 100) || !small.In(first) {
		t.Errorf("the first draw takes area %v, want a rounded-up area holding %v", first, small)
	}
	b.chain, b.area = []render.TextureTarget{countedTarget{}}, first
	grown := image.Rect(10, 10, 60, 80)
	if got := b.areaFor(grown, bounds); got != first {
		t.Errorf("a growing shape takes area %v, want the area it fits, %v", got, first)
	}
	moved := image.Rect(400, 300, 480, 380)
	if got := b.areaFor(moved, bounds); got.Size() != first.Size() || !moved.In(got) {
		t.Errorf("a moved shape takes area %v, want one of the same size around %v", got, moved)
	}
	edge := image.Rect(950, 550, 1000, 600)
	if got := b.areaFor(edge, bounds); got.Size() != first.Size() || !edge.In(got) || !got.In(bounds) {
		t.Errorf("a shape at the edge takes area %v, want one of the same size inside the output", got)
	}
	b.area = image.Rect(0, 0, 512, 512)
	tiny := image.Rect(10, 10, 20, 20)
	if got := b.areaFor(tiny, bounds); got.Size() != image.Pt(20, 20) {
		t.Errorf("a shape far smaller than the area takes area %v, want a new rounded-up one", got)
	}
}

func TestABlurWhoseLevelsAreSkippedIsDroppedAndRedrawnWhole(t *testing.T) {
	r := &offThreadRenderer{Renderer: soft.New()}
	c := &Compositor{renderer: r}
	newTarget := func(size image.Point) (render.TextureTarget, error) { return r.NewTextureTarget(size) }
	b := &blurCache{}
	area := image.Rect(0, 0, 64, 64)
	below := []drawOp{{fill: true, dst: area, color: render.Color(0xffff0000), opaque: true}}
	spec := chainSpec{offset: 2, passes: 2}
	for _, skipping := range []bool{true, false} {
		r.skipping = skipping
		drawn, err := c.renderBlur(newTarget, &pendingBlur{cache: b, spec: spec, area: area}, below, colorOut{plans: &c.plans}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if drawn == skipping {
			t.Fatalf("a blur whose levels were skipped %v reported drawn %v", skipping, drawn)
		}
		if stale := (&pendingBlur{cache: b, spec: spec, area: area}).stale(below, colorOut{plans: &c.plans}); stale != skipping {
			t.Errorf("a blur whose levels were skipped %v is stale %v after, want %v", skipping, stale, skipping)
		}
	}
}

func TestAGrowingBlurAllocatesItsChainABoundedNumberOfTimes(t *testing.T) {
	r := soft.New()
	c := &Compositor{renderer: r}
	bounds := image.Rect(0, 0, 1000, 600)
	spec := chainSpec{offset: 2, passes: 3}
	b := &blurCache{}
	newTarget := func(size image.Point) (render.TextureTarget, error) { return r.NewTextureTarget(size) }
	before := r.Counts().Targets
	frames := 0
	for w := 100; w <= 400; w += 6 {
		frames++
		pb := &pendingBlur{cache: b, spec: spec, area: b.areaFor(image.Rect(100, 100, 100+w, 100+w/2), bounds)}
		if drawn, err := c.renderBlur(newTarget, pb, nil, colorOut{}, nil); err != nil || !drawn {
			t.Fatalf("a blur drew %v: %v", drawn, err)
		}
		if len(b.chain) != spec.passes+1 {
			t.Fatalf("a chain of %d passes holds %d targets, want %d", spec.passes, len(b.chain), spec.passes+1)
		}
	}
	if got := (r.Counts().Targets - before) / uint64(spec.passes+1); got > 4 {
		t.Fatalf("a blur growing over %d frames allocated its chain %d times", frames, got)
	}
}

func TestAChainRebuiltAtItsSizeAllocatesNoTargets(t *testing.T) {
	r := soft.New()
	c := &Compositor{renderer: r}
	newTarget := func(size image.Point) (render.TextureTarget, error) { return r.NewTextureTarget(size) }
	spec := chainSpec{offset: 2, passes: 3}
	area := image.Rect(0, 0, 256, 128)
	b := &blurCache{}
	draw := func(area image.Rectangle) uint64 {
		t.Helper()
		before := r.Counts().Targets
		if drawn, err := c.renderBlur(newTarget, &pendingBlur{cache: b, spec: spec, area: area}, nil, colorOut{}, nil); err != nil || !drawn {
			t.Fatalf("a blur drew %v: %v", drawn, err)
		}
		return r.Counts().Targets - before
	}
	if got := draw(area); got != uint64(spec.passes+1) {
		t.Fatalf("a first chain allocated %d targets, want %d", got, spec.passes+1)
	}
	if err := b.destroy(); err != nil {
		t.Fatal(err)
	}
	if got := draw(area); got != 0 {
		t.Errorf("a chain rebuilt at the size it was freed at allocated %d targets, want none", got)
	}
	if err := b.destroy(); err != nil {
		t.Fatal(err)
	}
	if got := draw(image.Rect(0, 0, 384, 128)); got != uint64(spec.passes+1) {
		t.Errorf("a chain rebuilt at a new size allocated %d targets, want %d", got, spec.passes+1)
	}
}

func TestAChainRedrawsWhenItsBlurSettingsChange(t *testing.T) {
	spec := chainSpec{offset: 2, passes: 1}
	b := &blurCache{chain: []render.TextureTarget{countedTarget{}}, spec: spec, area: image.Rect(0, 0, 10, 10)}
	if (&pendingBlur{cache: b, spec: spec, area: b.area}).stale(nil, colorOut{}) {
		t.Error("a chain with nothing changed redraws")
	}
	if !(&pendingBlur{cache: b, spec: chainSpec{offset: 4, passes: 1}, area: b.area}).stale(nil, colorOut{}) {
		t.Error("a chain does not redraw when its size changes")
	}
}

func TestPendingOpsOfAFailedBlurAreDropped(t *testing.T) {
	var f frame
	b := &blurCache{}
	p := f.pend(pendingBlur{cache: b, area: image.Rect(0, 0, 4, 4)}, nil)
	f.blurs[p-1].failed = true
	kept, holed := f.settle([]drawOp{{pending: p}, {fill: true}})
	if len(kept) != 1 || !kept[0].fill {
		t.Fatalf("settled to %+v, want only the fill", kept)
	}
	if holed {
		t.Error("dropping a translucent glass draw left a hole")
	}
	if _, holed := f.settle([]drawOp{{pending: p, opaque: true}}); !holed {
		t.Error("dropping an opaque glass draw, which hid what is beneath it, left no hole")
	}
}

func TestSharedChainsPendOnce(t *testing.T) {
	var f frame
	b := &blurCache{}
	area := image.Rect(0, 0, 4, 4)
	below := []drawOp{{fill: true, dst: area}}
	if a, c := f.pendShared(pendingBlur{cache: b, area: area}, below), f.pendShared(pendingBlur{cache: b, area: area}, below); a != c || len(f.blurs) != 1 {
		t.Fatalf("pended %d and %d, %d blurs", a, c, len(f.blurs))
	}
}

func blurOf(t *testing.T, c *Compositor, r *soft.Renderer, pb *pendingBlur, below []drawOp, damage *region.Set) []byte {
	t.Helper()
	newTarget := func(size image.Point) (render.TextureTarget, error) { return r.NewTextureTarget(size) }
	if _, err := c.renderBlur(newTarget, pb, below, colorOut{plans: &c.plans}, damage); err != nil {
		t.Fatal(err)
	}
	b, ok := pb.cache.chain[0].(*soft.TextureTarget)
	if !ok {
		t.Fatalf("chain target %T", pb.cache.chain[0])
	}
	return slices.Clone(b.Pix)
}

func TestAChangeUnderABlurRefiltersOnlyWhatItsReachTouchesAndMatchesAWholeRedraw(t *testing.T) {
	r := soft.New()
	area := image.Rect(0, 0, 256, 192)
	pix := make([]byte, area.Dx()*area.Dy()*4)
	for i := range pix {
		pix[i] = byte(i*7 + i/1024)
	}
	tex, err := r.NewTexture(render.XRGB8888, area.Size(), area.Dx()*4, pix)
	if err != nil {
		t.Fatal(err)
	}
	below := []drawOp{{tex: tex, src: render.FRect{W: 256, H: 192}.Source(), dst: area, alpha: 1}}
	spec := chainSpec{offset: 1.5, passes: 2}
	c := &Compositor{renderer: r}
	partial := &pendingBlur{cache: &blurCache{}, spec: spec, area: area}
	blurOf(t, c, r, partial, below, nil)
	whole := c.tallied.filterPx

	changed := image.Rect(120, 90, 130, 96)
	band := make([]byte, changed.Dx()*changed.Dy()*4)
	for i := range band {
		band[i] = 0xff
	}
	if err := tex.Update(changed, changed.Dx()*4, band); err != nil {
		t.Fatal(err)
	}
	damage := region.Capped(maxDamageRects)
	damage.Add(changed)
	version := partial.cache.version
	before := c.tallied.filterPx
	got := blurOf(t, c, r, partial, below, &damage)
	if filtered := c.tallied.filterPx - before; filtered*4 > whole {
		t.Errorf("a %v change refiltered %d pixels, a whole redraw %d", changed.Size(), filtered, whole)
	}
	if partial.cache.version != version || !partial.cache.partial {
		t.Error("a partial redraw changed the chain's version, so its op repaints whole")
	}
	if level := partial.cache.levels[0]; len(level) != 1 || !changed.In(level[0]) || level[0] == area {
		t.Errorf("a partial redraw damages %v, want a rect around %v", level, changed)
	}
	want := blurOf(t, c, r, &pendingBlur{cache: &blurCache{}, spec: spec, area: area}, below, nil)
	if !slices.Equal(got, want) {
		t.Error("the partially redrawn blur differs from a whole redraw of the same content")
	}
}

func TestAPartialBlurRedrawAllocatesNothing(t *testing.T) {
	r := soft.New()
	area := image.Rect(0, 0, 128, 96)
	tex, err := r.NewTexture(render.XRGB8888, area.Size(), area.Dx()*4, make([]byte, area.Dx()*area.Dy()*4))
	if err != nil {
		t.Fatal(err)
	}
	c := &Compositor{renderer: r}
	pb := &pendingBlur{cache: &blurCache{}, spec: chainSpec{offset: 2, passes: 2}, area: area}
	below := []drawOp{{tex: tex, src: render.FRect{W: 128, H: 96}.Source(), dst: area, alpha: 1}}
	if _, err := c.renderBlur(r.NewTextureTarget, pb, below, colorOut{plans: &c.plans}, nil); err != nil {
		t.Fatal(err)
	}
	damage := region.Capped(maxDamageRects)
	damage.Add(image.Rect(40, 40, 50, 50))
	redraw := func() {
		if _, err := c.renderBlur(r.NewTextureTarget, pb, below, colorOut{plans: &c.plans}, &damage); err != nil {
			t.Fatal(err)
		}
	}
	redraw()
	if allocs := testbuild.AllocsPerRun(50, redraw); allocs != 0 {
		t.Fatalf("%v allocations per partial blur redraw", allocs)
	}
}

func TestOnlyTheFirstLevelOfABlurChainIsCleared(t *testing.T) {
	r := soft.New()
	area := image.Rect(0, 0, 64, 48)
	c := &Compositor{renderer: r}
	pb := &pendingBlur{cache: &blurCache{}, spec: chainSpec{offset: 2, passes: 3}, area: area}
	before := r.Counts().Clears
	if _, err := c.renderBlur(r.NewTextureTarget, pb, []drawOp{{fill: true, dst: area}}, colorOut{plans: &c.plans}, nil); err != nil {
		t.Fatal(err)
	}
	if got := r.Counts().Clears - before; got != 1 {
		t.Fatalf("a chain of %d levels counted %d clears, want 1", len(pb.cache.chain), got)
	}
}
