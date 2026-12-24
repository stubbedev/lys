package treetest

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"os"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/gputest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// DrawMode is how a Frames driver turns a frame into pixels.
type DrawMode int

const (
	// DrawRaster paints on the CPU, as lys-ui's shared-memory path.
	DrawRaster DrawMode = iota
	// DrawRecorded records a List and plays it onto a raster canvas:
	// the GPU path's recording and layer keeping, the CPU as player.
	DrawRecorded
	// DrawGPU records a List and renders it with Vulkan, as lys-ui's
	// GPU path, onto two offscreen targets in turn.
	DrawGPU
)

func (m DrawMode) String() string {
	return [...]string{"cpu", "recorded", "vulkan"}[m]
}

// ReportModes are the modes a frame cost report measures: the CPU, and
// Vulkan when LYS_TEST_GPU names a device.
func ReportModes() []DrawMode {
	if gputest.Enabled() {
		return []DrawMode{DrawRaster, DrawGPU}
	}
	return []DrawMode{DrawRaster}
}

// ReportSize is one output a frame cost report measures at: W x H
// logical pixels at device scale Num/120.
type ReportSize struct{ W, H, Num int }

// ReportSizes are the owner's laptop, 2880x1800 at scale 1.5, and a
// 1920x1080 output at scale 1.
var ReportSizes = []ReportSize{{1920, 1200, 180}, {1920, 1080, 120}}

// Tag names mode and size in a report line.
func (s ReportSize) Tag(mode DrawMode) string {
	return fmt.Sprintf("%s %dx%d@%d/120", mode, s.W*s.Num/render.FractionalDenom, s.H*s.Num/render.FractionalDenom, s.Num)
}

// Frames draws a widget tree's frames headless the way a lys-ui window
// draws them: layout, the damage drain, each scroll move at a whole
// device step copied in place, and the owed regions painted over the
// window background. Every frame is one refresh at 120 Hz on a clock
// the drivers of a test share and the tree's animations run on, so an
// animation lands at the same frame on every run, however slow the
// machine; a timer handed to After fires once its frame comes. A
// test that starts a driver must not run in parallel with another.
type Frames struct {
	root widget.Widget
	// content is the root Start was given, root hosting it as a window
	// does: the style root, which holds the device scale.
	content widget.Widget
	w, h    int
	num     int
	dw, dh  int
	bg      render.Color
	mode    DrawMode
	buf     []byte
	cv      *render.Canvas
	rec     *render.Canvas
	damage  widget.DamageCollector
	clock   *anim.Clock
	timers  []*frameTimer

	dev   *gpu.Device
	tg    [2]*gpu.Target
	drawn [2]bool
	cur   int
	// regions are the device-pixel regions the last frame painted, which
	// Frame hands to its FrameStat before the next frame reuses them.
	regions []render.Rect

	// whole asks the next frame to paint the whole window, as a window
	// at a new scale does; exposed are the device bands a resize grew
	// the window by, which the next frame paints; buffers counts the
	// pixel buffers and GPU targets readied since the last frame.
	whole   bool
	exposed []render.Rect
	buffers int
	// retired are the GPU targets of the last size, closed once the next
	// frame drew; lastFrame is the one of them holding the last frame,
	// which the next frame carries over from.
	retired   []*gpu.Target
	lastFrame *gpu.Target
	t         testing.TB
	// scratch is the frame's own buffers, kept so the driver allocates
	// nothing a frame: what a frame allocates is the tree's.
	scratch frameScratch
}

// frameScratch is the buffers a frame reuses: its regions, the GPU
// carries and the rects they copy, and disjoint's pieces.
type frameScratch struct {
	regions, out, pieces, cut []render.Rect
	carry                     []gpu.Carry
	carried                   []image.Rectangle
}

type frameTimer struct {
	at      time.Time
	fn      func()
	stopped bool
}

// FrameStat is what one frame cost: the CPU time of its phases (Paint
// covers recording and handing the List to its player; Record, of it,
// the recording alone, the GPU path's own paint; Submit, of it, the
// Render call that took the frame, its encoding, uploads and CPU masks,
// without the wait for the GPU to finish the frame before), the device pixels
// it painted, the List ops it recorded, its heap allocations, the
// scroll moves it copied of those it found, the times it arranged the
// root (once, unless arranging left layout pending), and in DrawGPU the
// work the GPU did for it.
type FrameStat struct {
	Layout, Collect, Paint time.Duration
	Record, Submit         time.Duration
	Painted, Ops, Arranges int
	Allocs, Bytes          uint64
	Moves, Copied          int
	// Buffers is the pixel buffers and GPU targets the frame's window
	// readied for a new size or scale.
	Buffers int
	GPU     gpu.FrameStats
	// Damage are the device-pixel regions the frame painted, in the
	// order it painted them: what the tree damaged, the bands a resize
	// grew the window by, and the moves it could not copy. A frame the
	// tree owes nothing damages nothing.
	Damage []render.Rect
}

// Total is the frame's time, its wait for the GPU included.
func (f FrameStat) Total() time.Duration { return f.Layout + f.Collect + f.Paint }

// CPU is the frame's own CPU time: Total, but for a recorded frame its
// recording and submission alone, not the wait for its player, which on
// Vulkan is the GPU's work (lavapipe's, on the CPU, in a report).
func (f FrameStat) CPU() time.Duration {
	if f.Record == 0 {
		return f.Total()
	}
	return f.Layout + f.Collect + f.Record + f.Submit
}

// frameClock is the time the drivers of the running test draw at, in
// Unix nanoseconds, and whether a running test started it.
var frameClock struct {
	ns     atomic.Int64
	pinned atomic.Bool
}

func frameNow() time.Time {
	frameClock.ns.CompareAndSwap(0, time.Now().UnixNano())
	return time.Unix(0, frameClock.ns.Load())
}

// PinFrameClock starts the frame clock for t no earlier than now, unless
// a test still running started it. Start calls it; what a tree launches
// before its driver starts waits for the driver's clock, and starts on
// it once Start hosts the tree.
func PinFrameClock(t testing.TB) {
	t.Helper()
	if !frameClock.pinned.CompareAndSwap(false, true) {
		return
	}
	now := time.Now().UnixNano()
	for {
		ns := frameClock.ns.Load()
		if ns >= now || frameClock.ns.CompareAndSwap(ns, now) {
			break
		}
	}
	t.Cleanup(func() { frameClock.pinned.Store(false) })
}

// NewFrames is a driver drawing in mode. Host a tree with Start.
func NewFrames(mode DrawMode) *Frames {
	return &Frames{mode: mode, clock: anim.NewClock(frameNow)}
}

// Now is the driver's time.
func (d *Frames) Now() time.Time { return frameNow() }

// SetMotion runs the tree's animations under m from now on, as an
// application's clock runs them under its anim.Motion.
func (d *Frames) SetMotion(m anim.Motion) { d.clock.SetMotion(m) }

// After is the window's timer: fn runs in the frame dur from now. The
// returned func cancels it.
func (d *Frames) After(dur time.Duration, fn func()) func() {
	tm := &frameTimer{at: frameNow().Add(dur), fn: fn}
	d.timers = append(d.timers, tm)
	return func() { tm.stopped = true }
}

// Start hosts root in a w x h window at device scale num/120 over bg,
// as a lys-ui window hosts it (app.WindowRoot).
func (d *Frames) Start(t testing.TB, root widget.Widget, w, h, num int, bg render.Color) {
	t.Helper()
	PinFrameClock(t)
	d.root, d.content, d.bg, d.t = app.WindowRoot(root), root, bg, t
	if d.mode == DrawGPU {
		if _, err := gputest.SetupTest(t); err != nil {
			t.Fatalf("GPU for LYS_TEST_GPU=%s: %v", os.Getenv("LYS_TEST_GPU"), err)
		}
		dev, err := gpu.Open(xdg.OS)
		if err != nil {
			t.Fatalf("open the GPU: %v", err)
		}
		t.Cleanup(dev.Close)
		d.dev = dev
		t.Cleanup(func() {
			for _, tg := range append(d.retired, d.tg[:]...) {
				if tg != nil {
					tg.Close()
				}
			}
		})
	}
	d.size(w, h, num)
	d.buffers, d.exposed = 0, nil
	t.Cleanup(widget.Host(d.root, d.clock))
	widget.SetDeviceScale(d.content, render.FractionalScale(num))
}

// Resize makes the window w x h logical pixels, as a compositor's
// configure during an edge drag does: the next frame lays the tree out
// at the new size into a buffer that keeps the last frame's pixels at
// their origin, as a window's does, and paints what the layout damaged
// and the band the window grew by.
func (d *Frames) Resize(w, h int) { d.size(w, h, d.num) }

// SetScale moves the window to device scale num/120, as entering an
// output of another scale does: the next frame paints all of it.
func (d *Frames) SetScale(num int) {
	d.size(d.w, d.h, num)
	d.whole, d.lastFrame = true, nil
	widget.SetDeviceScale(d.content, render.FractionalScale(num))
}

// size readies the window's buffers for w x h at num/120 as a window's
// pool does: the pixel buffer grows geometrically and is reused while
// it holds the size, its pixels kept at their origin, and a GPU target
// is made for each size, the next frame carrying the last one's pixels
// over.
func (d *Frames) size(w, h, num int) {
	d.t.Helper()
	ow, oh, os := d.dw, d.dh, render.Stride(d.dw)
	d.w, d.h, d.num = w, h, num
	dw, dh := w*num/render.FractionalDenom, h*num/render.FractionalDenom
	if dw == ow && dh == oh && d.buf != nil {
		return
	}
	d.dw, d.dh = dw, dh
	ns := render.Stride(dw)
	need := ns * dh
	old := d.buf
	if cap(d.buf) < need {
		d.buf = make([]byte, max(need, 2*cap(d.buf)))
		d.buffers++
	}
	d.buf = d.buf[:need]
	keepRows(d.buf, ns, old, os, min(ow, dw), min(oh, dh))
	if dw > ow {
		d.exposed = append(d.exposed, render.Rect{X: ow, W: dw - ow, H: dh})
	}
	if dh > oh {
		d.exposed = append(d.exposed, render.Rect{Y: oh, W: dw, H: dh - oh})
	}
	if d.cv == nil {
		d.cv = render.NewScaled(d.buf, ns, dw, dh, render.FractionalScale(num))
	}
	if d.mode != DrawRaster && d.rec == nil {
		d.rec = render.NewRecorder(dw, dh, render.FractionalScale(num))
	}
	if d.mode != DrawGPU {
		return
	}
	if d.drawn[1-d.cur] {
		d.lastFrame = d.tg[1-d.cur]
	}
	for i, tg := range d.tg {
		next, err := d.dev.NewOffscreen(dw, dh)
		if err != nil {
			d.t.Fatalf("offscreen target %dx%d: %v", dw, dh, err)
		}
		if tg != nil {
			d.retired = append(d.retired, tg)
		}
		d.tg[i] = next
		d.buffers++
	}
	d.drawn = [2]bool{}
}

// keepRows moves the w x h pixels at the origin of src, rows src stride
// apart, to the origin of dst, rows stride apart: the buffer of the last
// size into the buffer of this one, which may be the same memory.
func keepRows(dst []byte, stride int, src []byte, srcStride, w, h int) {
	if w <= 0 || h <= 0 || src == nil {
		return
	}
	row := func(y int) { copy(dst[y*stride:y*stride+w*4], src[y*srcStride:y*srcStride+w*4]) }
	if stride > srcStride {
		for y := h - 1; y >= 0; y-- {
			row(y)
		}
		return
	}
	for y := range h {
		row(y)
	}
}

// CheckWhole fails t unless the window's pixels, on the CPU paths, are
// what painting it whole would give: a frame that copied or kept pixels
// rather than painting them must show the same.
func (d *Frames) CheckWhole(t testing.TB) {
	t.Helper()
	if d.mode == DrawGPU {
		return
	}
	stride := render.Stride(d.dw)
	want := make([]byte, stride*d.dh)
	cv := render.NewScaled(want, stride, d.dw, d.dh, render.FractionalScale(d.num))
	cv.ClearDevice(cv.Rect(), d.bg)
	cv.BeginOverlays()
	widget.PaintRoot(cv, d.root)
	cv.FlushOverlays()
	diff, first := 0, render.Rect{}
	for y := range d.dh {
		for x := range d.dw {
			at := y*stride + x*4
			if !bytes.Equal(want[at:at+4], d.buf[at:at+4]) {
				if diff == 0 {
					first = render.Rect{X: x, Y: y, W: 1, H: 1}
				}
				diff++
			}
		}
	}
	if diff != 0 {
		t.Errorf("the window differs from painting it whole in %d device px, the first at %v", diff, first)
	}
}

// Shown is what the window shows in r, in its logical pixels, as the
// last frame drawn left it: premultiplied RGBA in an image whose bounds
// are r on the device grid, read back from the GPU in DrawGPU.
func (d *Frames) Shown(t testing.TB, r render.Rect) *image.RGBA {
	t.Helper()
	dr := d.DeviceRect(r).Intersect(render.Rect{W: d.dw, H: d.dh})
	box := image.Rect(dr.X, dr.Y, dr.X+dr.W, dr.Y+dr.H)
	if d.mode == DrawGPU {
		img, err := d.tg[1-d.cur].ReadRect(box)
		if err != nil {
			t.Fatalf("read %v back from the GPU: %v", box, err)
		}
		return img
	}
	img := image.NewRGBA(box)
	stride := render.Stride(d.dw)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			src, dst := d.buf[y*stride+x*4:y*stride+x*4+4], img.Pix[img.PixOffset(x, y):img.PixOffset(x, y)+4]
			dst[0], dst[1], dst[2], dst[3] = src[2], src[1], src[0], src[3]
		}
	}
	return img
}

// DeviceRect is r, in the window's logical pixels, on the device grid.
func (d *Frames) DeviceRect(r render.Rect) render.Rect {
	return render.MapRect(r, render.FractionalScale(d.num))
}

func (d *Frames) tick() {
	now := time.Unix(0, frameClock.ns.Add(int64(time.Second/120)))
	d.clock.Tick(now)
	due := d.timers
	d.timers = nil
	for _, tm := range due {
		switch {
		case tm.stopped:
		case tm.at.After(now):
			d.timers = append(d.timers, tm)
		default:
			tm.fn()
		}
	}
}

// Busy reports whether the tree has an animation running or a timer
// handed to After still to fire.
func (d *Frames) Busy() bool { return d.clock.Active() || len(d.timers) > 0 }

// SettleIdle draws frames until the tree is not Busy, at most limit,
// and reports whether it came to rest.
func (d *Frames) SettleIdle(t testing.TB, limit int) bool {
	t.Helper()
	for range limit {
		if !d.Busy() {
			return true
		}
		d.Frame(t)
	}
	return !d.Busy()
}

// Settle draws n frames, for timers and animations to run out.
func (d *Frames) Settle(t testing.TB, n int) {
	t.Helper()
	for range n {
		d.Frame(t)
	}
}

// Frame advances the clock one frame and draws what the tree owes,
// carrying in its stat the regions it painted.
func (d *Frames) Frame(t testing.TB) FrameStat {
	t.Helper()
	d.tick()
	var st FrameStat
	a := testbuild.Allocated(func() { d.frame(t, &st) })
	st.Allocs, st.Bytes = a.Mallocs, a.Bytes
	st.Damage = slices.Clone(d.regions)
	return st
}

// frame draws the frame Frame counts into st.
func (d *Frames) frame(t testing.TB, st *FrameStat) {
	t.Helper()
	start := time.Now()
	r := render.Rect{W: d.w, H: d.h}
	widget.ArrangeOwn(d.root, r)
	st.Arranges = 1
	// As a window lays out (ui/app's draw): the root measured before each
	// check, so what stays pending is a subtree arranging restyled.
	for range 4 {
		widget.SizeWithin(d.root, widget.Size{W: d.w, H: d.h})
		if !widget.LayoutPending(d.root) {
			break
		}
		widget.ArrangeOwn(d.root, r)
		st.Arranges++
	}
	laid := time.Now()
	rects, moves, _ := d.damage.CollectFrame(d.root)
	collected := time.Now()
	full := render.Rect{W: d.dw, H: d.dh}
	last, kept := d.tg[1-d.cur], image.Rect(0, 0, d.dw, d.dh)
	if d.lastFrame != nil {
		last, kept = d.lastFrame, image.Rectangle{Max: d.lastFrame.Size()}.Intersect(kept)
	}
	carries := d.mode == DrawGPU && (d.drawn[1-d.cur] || d.lastFrame != nil)
	sc := &d.scratch
	carry, carried := sc.carry[:0], sc.carried[:0]
	if need := 1 + len(moves); cap(carried) < need {
		carried = make([]image.Rectangle, 0, 2*need)
	}
	carryRect := func(r image.Rectangle) []image.Rectangle {
		carried = append(carried, r)
		return carried[len(carried)-1 : len(carried) : len(carried)]
	}
	if carries {
		carry = append(carry, gpu.Carry{From: last, Rects: carryRect(kept)})
	}
	regions := sc.regions[:0]
	if d.whole {
		moves, rects = nil, nil
		regions = append(regions, render.Rect{W: d.dw, H: d.dh})
		d.whole = false
	}
	regions = append(regions, d.exposed...)
	d.exposed = d.exposed[:0]
	st.Buffers, d.buffers = d.buffers, 0
	for _, m := range moves {
		st.Moves++
		view := render.MapRect(m.View, render.FractionalScale(d.num))
		if m.DX*d.num%render.FractionalDenom != 0 || m.DY*d.num%render.FractionalDenom != 0 || d.mode == DrawGPU && !carries {
			regions = append(regions, view)
			continue
		}
		st.Copied++
		dx, dy := m.DX*d.num/render.FractionalDenom, m.DY*d.num/render.FractionalDenom
		if d.mode == DrawGPU {
			to := render.Rect{X: view.X + dx, Y: view.Y + dy, W: view.W, H: view.H}.Intersect(view)
			carry = append(carry, gpu.Carry{From: last, Rects: carryRect(image.Rect(to.X, to.Y, to.X+to.W, to.Y+to.H)), Offset: image.Pt(-dx, -dy)})
			continue
		}
		moveRect(d.buf, render.Stride(d.dw), view, dx, dy)
	}
	for _, x := range rects {
		regions = append(regions, render.MapRect(x, render.FractionalScale(d.num)).Intersect(full))
	}
	sc.regions, sc.carry, sc.carried = regions, carry, carried
	regions = sc.disjoint(regions)
	d.regions = regions
	if len(regions) > 0 || st.Copied > 0 || d.lastFrame != nil {
		d.draw(t, st, regions, carry, collected)
	}
	painted := time.Now()
	widget.AttachAnimations(d.clock)
	st.Layout, st.Collect, st.Paint = laid.Sub(start), collected.Sub(laid), painted.Sub(collected)
}

// draw paints the frame's regions over the window background and, on
// the recorded paths, hands the List and carry to its player, the frame
// owing a region, a copied move or the carry into a new size's target:
// a frame owing none of them draws nothing, as a window then skips
// acquiring and committing a buffer.
func (d *Frames) draw(t testing.TB, st *FrameStat, regions []render.Rect, carry []gpu.Carry, collected time.Time) {
	t.Helper()
	cv := d.cv.Reset(d.buf, render.Stride(d.dw), d.dw, d.dh, render.FractionalScale(d.num))
	if d.mode != DrawRaster {
		cv = d.rec.ResetRecorder(d.dw, d.dh, render.FractionalScale(d.num))
	}
	for _, region := range regions {
		prev := cv.PushClipDevice(region)
		cv.ClearDevice(region, d.bg)
		cv.BeginOverlays()
		widget.PaintRoot(cv, d.root)
		cv.FlushOverlays()
		cv.PopClip(prev)
		st.Painted += region.W * region.H
	}
	if d.mode == DrawRaster {
		return
	}
	st.Record = time.Since(collected)
	l := cv.Recording()
	st.Ops = l.Len()
	st.GPU, st.Submit = d.play(t, l, carry)
	l.End()
	for _, tg := range d.retired {
		tg.Close()
	}
	d.retired, d.lastFrame = d.retired[:0], nil
}

// play hands the frame's List to its player: the raster canvas, or the
// GPU, waiting while the GPU is a frame behind as a window waits for its
// next frame callback, and copying every image itself, where a window holds
// the frame until workers have, so a count never depends on how fast those
// are. It returns the work the GPU did for it and the time of the Render
// call that took it.
func (d *Frames) play(t testing.TB, l *render.List, carry []gpu.Carry) (gpu.FrameStats, time.Duration) {
	t.Helper()
	if d.mode == DrawRecorded {
		l.Raster(d.cv.Reset(d.buf, render.Stride(d.dw), d.dw, d.dh, render.FractionalScale(d.num)))
		return gpu.FrameStats{}, 0
	}
	var submit time.Duration
	for {
		d.dev.CopyStills()
		began := time.Now()
		err := d.dev.Render(l, d.tg[d.cur], carry...)
		submit = time.Since(began)
		if errors.Is(err, gpu.ErrBusy) {
			if err := d.dev.AwaitRoom(); err != nil {
				t.Fatalf("wait for the GPU to take a frame: %v", err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("render a frame on the GPU: %v", err)
		}
		break
	}
	d.drawn[d.cur] = true
	d.cur = 1 - d.cur
	return d.dev.LastFrameStats(), submit
}

// moveRect moves area's pixels of buf by dx, dy device pixels, dropping
// what falls outside area, as a window's buffer copy does.
func moveRect(buf []byte, stride int, area render.Rect, dx, dy int) {
	to := render.Rect{X: area.X + dx, Y: area.Y + dy, W: area.W, H: area.H}.Intersect(area)
	for i := range to.H {
		y := to.Y + i
		if dy > 0 {
			y = to.Y + to.H - 1 - i
		}
		at := y*stride + to.X*4
		from := (y-dy)*stride + (to.X-dx)*4
		copy(buf[at:at+to.W*4], buf[from:from+to.W*4])
	}
}

// disjoint makes the regions paint no pixel twice as a window's region
// does: two worth merging (the box around them hardly bigger) merge, and
// of two that cross but are not, the later is cut around the earlier, so
// two thin bands crossing at a corner paint their pixels, not the box
// around them. The result is valid until the next call.
func (sc *frameScratch) disjoint(rs []render.Rect) []render.Rect {
	out := sc.out[:0]
	for _, r := range rs {
		for merged := true; merged && !r.Empty(); {
			merged = false
			for i, o := range out {
				if area(r.Union(o)) <= 2*(area(r)+area(o)) {
					r = r.Union(o)
					out = slices.Delete(out, i, i+1)
					merged = true
					break
				}
			}
		}
		pieces := append(sc.pieces[:0], r)
		for _, o := range out {
			cut := sc.cut[:0]
			for _, p := range pieces {
				cut = p.AppendSubtract(cut, o)
			}
			sc.pieces, sc.cut = cut, pieces
			pieces = cut
		}
		sc.pieces = pieces
		out = append(out, slices.DeleteFunc(pieces, render.Rect.Empty)...)
	}
	sc.out = out
	return out
}

func area(r render.Rect) int { return r.W * r.H }

// Scenario is one interaction's frames.
type Scenario struct {
	Name   string
	Frames []FrameStat
}

// Median is the median over the scenario's frames of what f reads.
func Median[T int | uint64 | time.Duration](s Scenario, f func(FrameStat) T) T {
	v := make([]T, len(s.Frames))
	for i, fr := range s.Frames {
		v[i] = f(fr)
	}
	slices.Sort(v)
	return v[len(v)/2]
}

// Max is the most over the scenario's frames of what f reads.
func Max[T int | uint64 | time.Duration](s Scenario, f func(FrameStat) T) T {
	var m T
	for _, fr := range s.Frames {
		m = max(m, f(fr))
	}
	return m
}

func (s Scenario) String() string {
	us := func(d time.Duration) float64 { return float64(d) / float64(time.Microsecond) }
	copied, moves := 0, 0
	for _, f := range s.Frames {
		copied, moves = copied+f.Copied, moves+f.Moves
	}
	return fmt.Sprintf("%-40s n=%3d  layout %7.0f us  paint %8.0f us  record %7.0f us  submit %6.0f us  cpu %8.0f us (max %8.0f)  total %8.0f us (max %8.0f)  painted %8d px  ops %6d  allocs %6d  bytes %9d  copied %d/%d  passes %d (max %d)",
		s.Name, len(s.Frames),
		us(Median(s, func(f FrameStat) time.Duration { return f.Layout })),
		us(Median(s, func(f FrameStat) time.Duration { return f.Paint })),
		us(Median(s, func(f FrameStat) time.Duration { return f.Record })),
		us(Median(s, func(f FrameStat) time.Duration { return f.Submit })),
		us(Median(s, FrameStat.CPU)), us(Max(s, FrameStat.CPU)),
		us(Median(s, FrameStat.Total)), us(Max(s, FrameStat.Total)),
		Median(s, func(f FrameStat) int { return f.Painted }),
		Median(s, func(f FrameStat) int { return f.Ops }),
		Median(s, func(f FrameStat) uint64 { return f.Allocs }),
		Median(s, func(f FrameStat) uint64 { return f.Bytes }),
		copied, moves,
		Median(s, func(f FrameStat) int { return f.GPU.Passes }),
		Max(s, func(f FrameStat) int { return f.GPU.Passes }))
}

// Run draws n frames, calling step before each when it is not nil.
func (d *Frames) Run(t testing.TB, name string, n int, step func(i int)) Scenario {
	t.Helper()
	s := Scenario{Name: name, Frames: make([]FrameStat, 0, n)}
	for i := range n {
		if step != nil {
			step(i)
		}
		s.Frames = append(s.Frames, d.Frame(t))
	}
	return s
}

// RequireFrameCost skips a report unless LYS_FRAMECOST asks for it: its
// times are for reading, never for gating.
func RequireFrameCost(t testing.TB) {
	t.Helper()
	if os.Getenv("LYS_FRAMECOST") == "" {
		t.Skip("LYS_FRAMECOST asks for the frame cost report")
	}
}
