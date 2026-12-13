package drm

import (
	"bytes"
	"errors"
	"image"
	"slices"
	"testing"

	kdrm "github.com/stubbedev/lys/lib/drm"

	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/render/soft"
)

func bootDisplayOnly(t *testing.T, setup func(*fakeDevice)) (*rig, *gpuAllocator) {
	t.Helper()
	linear := fakeStack(&blitWorld{memory: map[int]*soft.Buffer{}}, "primary", true)
	r := boot(t, func(dev *fakeDevice) allocator {
		if setup != nil {
			setup(dev)
		}
		return &linearFirst{dev: device{kernel: dev}, primary: linear, own: &copyAllocator{dev: device{kernel: dev}, primary: linear.gpu}, ownHow: "a CPU copy"}
	})
	return r, linear
}

func (r *rig) drawRed(o *Output) uint64 {
	r.t.Helper()
	f, err := o.BeginFrame()
	if err != nil {
		r.t.Fatal(err)
	}
	p, err := f.Renderer.Begin(f.Target, render.Region{image.Rect(0, 0, 4, 4)})
	if err != nil {
		r.t.Fatal(err)
	}
	p.FillRect(image.Rect(0, 0, 4, 4), render.Color(0xffff0000), render.Mask{})
	if err := errors.Join(p.End(), o.Present(nil)); err != nil {
		r.t.Fatal(err)
	}
	return r.dev.commits[len(r.dev.commits)-1].values[[2]uint32{40, propFB}]
}

func TestADisplayOnlyCardScansOutThePrimarysLinearBuffer(t *testing.T) {
	r, linear := bootDisplayOnly(t, nil)
	o := r.b.Outputs()[0]
	fb := r.drawRed(o)
	if r.dev.scanouts[uint32(fb)] < primeHandles || r.dev.dumbs != 0 || r.b.SyncReads() != 0 {
		t.Fatalf("framebuffer %d is handle %d with %d dumb buffers and %d CPU reads, want the primary's linear buffer imported", fb, r.dev.scanouts[uint32(fb)], r.dev.dumbs, r.b.SyncReads())
	}
	if o.buffers[0].prepare != nil || o.buffers[0].prepareLater != nil {
		t.Fatal("a shared buffer copies its frame")
	}
	if fence := r.dev.commits[len(r.dev.commits)-1].values[[2]uint32{40, propInFence}]; fence == 0 || linear.gpu.(*fakeRenderer).world.log[0] != "primary fence" {
		t.Fatalf("the frame carries fence %d, want the primary GPU's", fence)
	}
}

func TestADisplayOnlyCardThatRefusesTheLinearBufferGetsTheCopy(t *testing.T) {
	var r *rig
	r, _ = bootDisplayOnly(t, func(dev *fakeDevice) {
		dev.refuseFrames = func(fb uint64) bool { return dev.scanouts[uint32(fb)] >= primeHandles }
	})
	if len(r.b.Outputs()) != 1 {
		t.Fatalf("outputs %v, reports %v", r.rec.log, r.reports)
	}
	o := r.b.Outputs()[0]
	fb := r.drawRed(o)
	pix := r.dev.pix[r.dev.scanouts[uint32(fb)]]
	if pix == nil || pix[2] != 0xff || r.b.SyncReads() != 1 {
		t.Fatalf("framebuffer %d after the refusal is no CPU copy of the red frame: %d reads", fb, r.b.SyncReads())
	}
	if len(r.reports) != 1 {
		t.Fatalf("reports %v, want the fallback named once", r.reports)
	}
}

func TestADisplayOnlyCardRefusedOnceForTheModeTakesTheLinearBufferAgainOnTheNextModeset(t *testing.T) {
	refusals := 1
	var r *rig
	r, _ = bootDisplayOnly(t, func(dev *fakeDevice) {
		dev.refuseFrames = func(fb uint64) bool {
			if refusals == 0 || dev.scanouts[uint32(fb)] < primeHandles {
				return false
			}
			refusals--
			return true
		}
	})
	o := r.b.Outputs()[0]
	if fb := r.drawRed(o); r.dev.scanouts[uint32(fb)] >= primeHandles || len(r.reports) != 1 {
		t.Fatalf("framebuffer %d after the refusal is handle %d with reports %v, want the CPU copy named once", fb, r.dev.scanouts[uint32(fb)], r.reports)
	}
	r.dev.flip(r.t, 10, uint32(len(r.dev.commits)))
	r.until("the copied frame's flip", func() bool { return !o.inFlight() })
	if err := o.Commit(backend.OutputState{Power: backend.PoweredOn, Mode: modeOf(modes[1])}); err != nil {
		t.Fatal(err)
	}
	reads := r.b.SyncReads()
	if fb := r.drawRed(o); r.dev.scanouts[uint32(fb)] < primeHandles || r.b.SyncReads() != reads {
		t.Fatalf("framebuffer %d after the next modeset is handle %d with %d more CPU reads, want the primary's linear buffer again", fb, r.dev.scanouts[uint32(fb)], r.b.SyncReads()-reads)
	}
	if o.layout.route != primaryBuffer || len(r.reports) != 1 {
		t.Fatalf("route %d, reports %v", o.layout.route, r.reports)
	}
}

func TestDamagedRowsMergeIntoTheSpansACopyMoves(t *testing.T) {
	for _, c := range []struct {
		name   string
		stale  []render.Rows
		damage render.Region
		want   []render.Rows
	}{
		{"no damage is the whole frame", []render.Rows{{From: 2, To: 3}}, nil, []render.Rows{{From: 0, To: 10}}},
		{"apart", nil, render.Region{image.Rect(0, 6, 4, 8), image.Rect(0, 1, 4, 2)}, []render.Rows{{From: 1, To: 2}, {From: 6, To: 8}}},
		{"overlapping and touching merge", []render.Rows{{From: 1, To: 3}}, render.Region{image.Rect(0, 2, 1, 5), image.Rect(3, 5, 4, 6)}, []render.Rows{{From: 1, To: 6}}},
		{"clipped to the frame", nil, render.Region{image.Rect(0, -3, 4, 2), image.Rect(0, 9, 4, 20), image.Rect(0, 12, 4, 14)}, []render.Rows{{From: 0, To: 2}, {From: 9, To: 10}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := addRows(c.stale, c.damage, 10); !slices.Equal(got, c.want) {
				t.Fatalf("rows %v, want %v", got, c.want)
			}
		})
	}
}

func TestAnOffLoopCopyMovesOnlyTheRowsPaintedSinceItsBufferWasLastCopied(t *testing.T) {
	primary := asyncPrimaryOf(soft.New())
	primary.finish()
	r := boot(t, func(dev *fakeDevice) allocator { return &copyAllocator{dev: device{kernel: dev}, primary: primary} })
	r.copiesOffLoop(primary)
	o := r.b.Outputs()[0]
	size := modeOf(o.mode).Size
	pitch := size.X * 4
	present := func(damage render.Region) []byte {
		t.Helper()
		f, err := o.BeginFrame()
		if err != nil {
			t.Fatal(err)
		}
		p, err := f.Renderer.Begin(f.Target, render.Region{{Max: size}})
		if err != nil {
			t.Fatal(err)
		}
		p.FillRect(image.Rectangle{Max: size}, render.Color(0xffff0000), render.Mask{})
		n := len(r.dev.commits)
		if err := errors.Join(p.End(), o.Present(damage)); err != nil {
			t.Fatal(err)
		}
		r.committedSince("the copied frame", o, n)
		fb := r.dev.commits[len(r.dev.commits)-1].values[[2]uint32{40, propFB}]
		r.dev.flip(r.t, 10, uint32(len(r.dev.commits)))
		r.until("the flip", func() bool { return !o.inFlight() })
		return r.dev.pix[r.dev.scanouts[uint32(fb)]]
	}
	first := present(nil)
	present(nil)
	clear(first)
	again := present(render.Region{image.Rect(0, 5, 1, 7)})
	if &again[0] != &first[0] {
		t.Fatal("the third frame did not reuse the first frame's buffer")
	}
	for y := range size.Y {
		want := byte(0)
		if y >= 5 && y < 7 {
			want = 0xff
		}
		if got := again[y*pitch+2]; got != want {
			t.Fatalf("row %d holds red %#x, want %#x", y, got, want)
		}
	}
}

type countingPrimary struct {
	*soft.Renderer
	readBack int
}

func (p *countingPrimary) NewTarget(size image.Point) (render.ReadTarget, error) {
	t, err := p.Renderer.NewTarget(size)
	if err != nil {
		return nil, err
	}
	return &countingTarget{ReadTarget: t, p: p}, nil
}

func (p *countingPrimary) Begin(target render.Target, damage render.Region, carry ...render.Carry) (render.Pass, error) {
	unwrap := func(t render.Target) render.Target {
		if c, ok := t.(*countingTarget); ok {
			return c.ReadTarget
		}
		return t
	}
	carry = slices.Clone(carry)
	for i := range carry {
		carry[i].From = unwrap(carry[i].From)
	}
	return p.Renderer.Begin(unwrap(target), damage, carry...)
}

type countingTarget struct {
	render.ReadTarget
	p *countingPrimary
}

func (t *countingTarget) Read(pix []byte, stride int) error {
	return t.ReadRows(pix, stride, render.AllRows(t.Size()))
}

func (t *countingTarget) ReadRows(pix []byte, stride int, rows render.Rows) error {
	t.p.readBack += (rows.To - rows.From) * t.Size().X * 4
	return t.ReadTarget.ReadRows(pix, stride, rows)
}

func TestASynchronousCopyReadsBackOnlyTheRowsPaintedSinceItsBufferWasLastCopied(t *testing.T) {
	primary := &countingPrimary{Renderer: soft.New()}
	r := boot(t, func(dev *fakeDevice) allocator { return &copyAllocator{dev: device{kernel: dev}, primary: primary} })
	o := r.b.Outputs()[0]
	size := modeOf(o.mode).Size
	row := size.X * 4
	present := func(damage render.Region) []byte {
		t.Helper()
		f, err := o.BeginFrame()
		if err != nil {
			t.Fatal(err)
		}
		p, err := f.Renderer.Begin(f.Target, render.Region{{Max: size}})
		if err != nil {
			t.Fatal(err)
		}
		p.FillRect(image.Rectangle{Max: size}, render.Color(0xffff0000), render.Mask{})
		if err := errors.Join(p.End(), o.Present(damage)); err != nil {
			t.Fatal(err)
		}
		fb := r.dev.commits[len(r.dev.commits)-1].values[[2]uint32{40, propFB}]
		r.dev.flip(r.t, 10, uint32(len(r.dev.commits)))
		r.until("the flip", func() bool { return !o.inFlight() })
		return r.dev.pix[r.dev.scanouts[uint32(fb)]]
	}
	first := present(nil)
	present(nil)
	if primary.readBack != 2*size.Y*row {
		t.Fatalf("%d bytes read back for two whole frames, want %d", primary.readBack, 2*size.Y*row)
	}
	clear(first)
	before := primary.readBack
	again := present(render.Region{image.Rect(0, 5, 1, 7), image.Rect(3, 6, 9, 9)})
	if &again[0] != &first[0] {
		t.Fatal("the third frame did not reuse the first frame's buffer")
	}
	if read := primary.readBack - before; read != 4*row {
		t.Fatalf("%d bytes read back for rows 5 to 9, want %d", read, 4*row)
	}
	for y := range size.Y {
		want := byte(0)
		if y >= 5 && y < 9 {
			want = 0xff
		}
		if got := again[y*row+2]; got != want {
			t.Fatalf("row %d holds red %#x, want %#x", y, got, want)
		}
	}
}

type gatedRead struct {
	render.ReadTarget
	gate chan error
	pix  []byte
}

func (t *gatedRead) ReadAsync(render.Region) (render.PendingRead, error) {
	return t, nil
}

func (t *gatedRead) Wait() error {
	return <-t.gate
}

func (t *gatedRead) Map() ([]byte, int, error) {
	return t.pix, t.Size().X * 4, nil
}

func (t *gatedRead) Release() error {
	return nil
}

func TestRowsPaintedWhileAnOffLoopCopyRunsWaitForTheNextCopy(t *testing.T) {
	const height, pitch = 10, 16
	for name, read := range map[string]error{"read": nil, "failed read": errors.New("the GPU lost the read")} {
		t.Run(name, func(t *testing.T) {
			l, err := loop.New()
			if err != nil {
				t.Fatal(err)
			}
			target, err := soft.New().NewTarget(image.Pt(4, height))
			if err != nil {
				t.Fatal(err)
			}
			gated := &gatedRead{ReadTarget: target, gate: make(chan error, 1), pix: bytes.Repeat([]byte{0xff}, pitch*height)}
			c := &offLoopCopy{loop: l, target: gated, dumb: kdrm.Dumb{Pix: make([]byte, pitch*height), Pitch: pitch}, stale: staleRows{height: height}, release: func() error { return nil }}
			copied := make(chan error, 1)
			on := func(f func() error) {
				t.Helper()
				result := make(chan error, 1)
				if err := l.Post(func() error { result <- f(); return nil }); err != nil {
					t.Fatal(err)
				}
				if err := <-result; err != nil {
					t.Fatal(err)
				}
			}
			ran := make(chan error, 1)
			go func() { ran <- l.Run() }()
			t.Cleanup(func() {
				on(func() error { l.Stop(); return nil })
				if err := errors.Join(<-ran, l.Close()); err != nil {
					t.Error(err)
				}
			})
			on(func() error {
				c.stale.add(render.Region{image.Rect(0, 1, 4, 3)})
				return c.start(func(err error) error { copied <- err; return nil })
			})
			paint := func() { on(func() error { c.stale.add(render.Region{image.Rect(0, 6, 4, 8)}); return nil }) }
			paint()
			gated.gate <- read
			var result error
			for painting := true; painting; {
				select {
				case result = <-copied:
					painting = false
				default:
					paint()
				}
			}
			if !errors.Is(result, read) {
				t.Fatalf("copy = %v, want %v", result, read)
			}
			want := []render.Rows{{From: 6, To: 8}}
			if read != nil {
				want = []render.Rows{{From: 1, To: 3}, {From: 6, To: 8}}
			}
			on(func() error {
				if !slices.Equal(c.stale.spans, want) {
					t.Errorf("stale rows %v after the copy, want %v", c.stale.spans, want)
				}
				return nil
			})
			for y := range height {
				wantPix := byte(0)
				if read == nil && y >= 1 && y < 3 {
					wantPix = 0xff
				}
				if got := c.dumb.Pix[y*pitch]; got != wantPix {
					t.Errorf("row %d holds %#x, want %#x", y, got, wantPix)
				}
			}
		})
	}
}
