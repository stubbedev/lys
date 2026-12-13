package drm

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"slices"

	kdrm "github.com/stubbedev/lys/lib/drm"
	"github.com/stubbedev/lys/lib/fourcc"

	"github.com/stubbedev/lys/wm/internal/gpu"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/render"
)

type attachable interface {
	attach(l *loop.Loop, modifiers modifierSupport)
}

var errUnshared = errors.New("the card scans out no linear buffer of the primary GPU")

type linearFirst struct {
	dev       device
	primary   *gpuAllocator
	modifiers modifierSupport
	own       allocator
	ownHow    string
}

func (a *linearFirst) attach(l *loop.Loop, modifiers modifierSupport) {
	a.modifiers = modifiers
	if own, ok := a.own.(attachable); ok {
		own.attach(l, modifiers)
	}
}

func (a *linearFirst) renderer() render.Renderer {
	return a.primary.gpu
}

func (a *linearFirst) renderable(format fourcc.Format) ([]fourcc.Modifier, error) {
	return a.own.renderable(format)
}

func (a *linearFirst) allocate(size image.Point, l layout) (*scanout, error) {
	if l.route == ownBuffer {
		return a.own.allocate(size, l)
	}
	d, err := a.primary.linearTarget(size, l.format)
	if err != nil {
		return nil, fmt.Errorf("drm: %w: %w", errUnshared, err)
	}
	fb, err := importFB(a.dev, d.buf, a.modifiers)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("drm: %w: %w", errUnshared, err), d.free())
	}
	return &scanout{target: d.target, fb: fb, modifier: d.buf.Modifier, fence: a.primary.fence, release: d.free}, nil
}

func (a *linearFirst) fallBack(l layout, err error) (layout, string, bool) {
	if l.route == ownBuffer || !refused(err) && !errors.Is(err, errUnshared) {
		return l, "", false
	}
	l.route = ownBuffer
	return l, a.ownHow, true
}

func (a *linearFirst) close() error {
	return a.own.close()
}

type copyAllocator struct {
	dev     device
	primary render.Renderer
	loop    *loop.Loop
}

func (a *copyAllocator) attach(l *loop.Loop, _ modifierSupport) {
	a.loop = l
}

func (a *copyAllocator) asyncReader() (render.AsyncReader, bool) {
	r, ok := a.primary.(render.AsyncReader)
	return r, ok && r.AsyncReads() && a.loop != nil
}

func (a *copyAllocator) renderer() render.Renderer {
	return a.primary
}

func (a *copyAllocator) named(how string) string {
	if r, ok := a.primary.(render.AsyncReader); ok && r.AsyncReads() {
		return how
	}
	return how + "; this renderer reads frames back synchronously, which holds up every output"
}

func (a *copyAllocator) renderable(fourcc.Format) ([]fourcc.Modifier, error) {
	return []fourcc.Modifier{fourcc.Linear}, nil
}

func (a *copyAllocator) allocate(size image.Point, l layout) (*scanout, error) {
	async, isAsync := a.asyncReader()
	var target render.ReadTarget
	var err error
	if isAsync {
		target, err = async.NewAsyncTarget(size)
	} else {
		target, err = a.primary.NewTarget(size)
	}
	if err != nil {
		return nil, fmt.Errorf("drm: a %v target on the primary GPU: %w", size, err)
	}
	dumb, err := a.dev.CreateDumb(size)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("drm: a %v scanout buffer: %w", size, err), target.Destroy())
	}
	fb, err := a.dev.AddFB2(kdrm.FB{Width: uint32(size.X), Height: uint32(size.Y), Format: l.format, Handles: [4]uint32{dumb.Handle}, Pitches: [4]uint32{dumb.Pitch}}) //nolint:gosec // scanout sizes fit
	if err != nil {
		return nil, errors.Join(fmt.Errorf("drm: a %v framebuffer: %w", size, err), a.dev.DestroyDumb(dumb), target.Destroy())
	}
	release := func() error { return errors.Join(a.dev.DestroyDumb(dumb), target.Destroy()) }
	if t, ok := target.(render.AsyncReadTarget); ok && isAsync {
		c := &offLoopCopy{loop: a.loop, target: t, dumb: dumb, stale: staleRows{height: size.Y}, release: release}
		return &scanout{target: target, fb: fb, fence: noFence, painted: c.stale.add, prepareLater: c.start, release: c.releaseWhenIdle}, nil
	}
	c := &syncCopy{target: target, dumb: dumb, stale: staleRows{height: size.Y}}
	return &scanout{
		target:   target,
		fb:       fb,
		fence:    noFence,
		syncRead: true,
		painted:  c.stale.add,
		prepare:  c.copy,
		release:  release,
	}, nil
}

type syncCopy struct {
	target render.ReadTarget
	dumb   kdrm.Dumb
	stale  staleRows
}

func (c *syncCopy) copy() error {
	for _, rows := range c.stale.spans {
		if err := c.target.ReadRows(c.dumb.Pix, int(c.dumb.Pitch), rows); err != nil {
			return err
		}
	}
	c.stale.reset()
	return nil
}

type offLoopCopy struct {
	loop     *loop.Loop
	target   render.AsyncReadTarget
	dumb     kdrm.Dumb
	stale    staleRows
	moving   []render.Rows
	release  func() error
	copying  bool
	released bool
}

func (c *offLoopCopy) releaseWhenIdle() error {
	if c.copying {
		c.released = true
		return nil
	}
	return c.release()
}

func (c *offLoopCopy) finished(done func(error) error, err error) error {
	c.copying = false
	if c.released {
		return errors.Join(err, c.release())
	}
	return done(err)
}

func (c *offLoopCopy) start(done func(error) error) error {
	pending, err := c.target.ReadAsync(render.Region{{Max: c.target.Size()}})
	if err != nil {
		return done(fmt.Errorf("start the read of a frame: %w", err))
	}
	c.copying = true
	c.moving = c.stale.take(c.moving)
	failed := func(err error) error {
		c.stale.restore(c.moving)
		return c.finished(done, errors.Join(err, pending.Release()))
	}
	go func() {
		err := pending.Wait()
		c.loop.Hand("a finished frame read", func() error {
			if err != nil {
				return failed(err)
			}
			pix, stride, err := pending.Map()
			if err != nil {
				return failed(err)
			}
			go func() {
				row, pitch := c.target.Size().X*4, int(c.dumb.Pitch)
				for _, s := range c.moving {
					for y := s.From; y < s.To; y++ {
						copy(c.dumb.Pix[y*pitch:y*pitch+row], pix[y*stride:])
					}
				}
				c.loop.Hand("a finished frame copy", func() error {
					return c.finished(done, pending.Release())
				})
			}()
			return nil
		})
	}()
	return nil
}

func noFence() (int, error) {
	return -1, nil
}

func (a *copyAllocator) close() error {
	return nil
}

func NewSecondary(l *loop.Loop, dev *kdrm.Device, primary *Backend, opts Options, canRender bool) (*Backend, string, error) {
	if err := atomic(dev); err != nil {
		return nil, "", err
	}
	own := device{kernel: dev}
	alloc, how := secondaryAllocator(own, primary, stackFor(opts.Renderer, opts.Paths), canRender)
	b, err := newBackend(l, own, alloc, opts)
	if err != nil {
		return nil, "", errors.Join(err, alloc.close())
	}
	return b, how, nil
}

type namedStack struct {
	name string
	open func(dev device) (*gpuAllocator, error)
}

func stackFor(renderer Renderer, paths gpu.Paths) *namedStack {
	if renderer == Lavapipe {
		return nil
	}
	return &namedStack{"Vulkan", func(dev device) (*gpuAllocator, error) { return newVulkanAllocator(dev, paths) }}
}

func secondaryAllocator(dev device, primary *Backend, stack *namedStack, canRender bool) (allocator, string) {
	cpu := &copyAllocator{dev: dev, primary: primary.Renderer()}
	p := primary.shared
	if p == nil {
		return cpu, cpu.named(fmt.Sprintf("a CPU copy, since the primary renders with %T, which shares no buffers", primary.alloc))
	}
	if !canRender {
		return linearFirstOr(dev, p, cpu, cpu.named("a CPU copy, since "+filepath.Base(dev.Path())+" has no render node"))
	}
	own, how := ownBuffers(dev, blitFactory{primary: p, now: primary.now}, cpu, stack)
	return linearFirstOr(dev, p, own, how)
}

func ownBuffers(dev device, blits blitFactory, cpu *copyAllocator, stack *namedStack) (allocator, string) {
	name := filepath.Base(dev.Path())
	if stack == nil {
		return cpu, cpu.named("a CPU copy, since the primary renders on the CPU, where a copy costs what rendering would")
	}
	local, err := stack.open(dev)
	if err != nil {
		return cpu, cpu.named(fmt.Sprintf("a CPU copy, since %s cannot render: %v", name, err))
	}
	a := blits.blit(local)
	how := "a GPU blit with " + stack.name + " on " + name
	direct := a.probe()
	throughVulkan := direct != nil
	if throughVulkan {
		if err := a.copyThroughVulkan(); err != nil {
			return cpu, cpu.named(fmt.Sprintf("a CPU copy, since the GPUs share no buffer: %v", errors.Join(direct, err, local.close())))
		}
		how += ", from a linear copy of each frame that Vulkan makes on the primary GPU"
	}
	lazy, err := newLazyBlit(a, func() (*blitAllocator, error) {
		local, err := stack.open(dev)
		if err != nil {
			return nil, err
		}
		b := blits.blit(local)
		if throughVulkan {
			if err := b.copyThroughVulkan(); err != nil {
				return nil, errors.Join(err, local.close())
			}
		}
		return b, nil
	})
	if err != nil {
		return cpu, cpu.named(fmt.Sprintf("a CPU copy, since %s gives no formats to render: %v", name, err))
	}
	return lazy, how + ", opened only while " + name + " drives an output"
}

func linearFirstOr(dev device, primary *gpuAllocator, own allocator, ownHow string) (allocator, string) {
	if err := primary.rendersLinear(); err != nil {
		return own, fmt.Sprintf("%s; %v", ownHow, err)
	}
	return &linearFirst{dev: dev, primary: primary, own: own, ownHow: ownHow}, "the primary GPU's linear buffers, or, where " + filepath.Base(dev.Path()) + " refuses them, " + ownHow
}

type staleRows struct {
	spans  []render.Rows
	height int
}

func (s *staleRows) add(damage render.Region) {
	s.spans = addRows(s.spans, damage, s.height)
}

func (s *staleRows) reset() {
	s.spans = s.spans[:0]
}

func (s *staleRows) take(into []render.Rows) []render.Rows {
	taken := append(into[:0], s.spans...)
	s.reset()
	return taken
}

func (s *staleRows) restore(rows []render.Rows) {
	s.spans = mergeRows(append(s.spans, rows...))
}

func addRows(spans []render.Rows, damage render.Region, height int) []render.Rows {
	if len(damage) == 0 {
		return append(spans[:0], render.Rows{From: 0, To: height})
	}
	for _, r := range damage {
		if from, to := max(r.Min.Y, 0), min(r.Max.Y, height); from < to {
			spans = append(spans, render.Rows{From: from, To: to})
		}
	}
	return mergeRows(spans)
}

func mergeRows(spans []render.Rows) []render.Rows {
	slices.SortFunc(spans, func(a, b render.Rows) int { return cmp.Compare(a.From, b.From) })
	merged := spans[:0]
	for _, s := range spans {
		if n := len(merged); n > 0 && s.From <= merged[n-1].To {
			merged[n-1].To = max(merged[n-1].To, s.To)
			continue
		}
		merged = append(merged, s)
	}
	return merged
}
