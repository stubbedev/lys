package vulkan

import (
	"errors"
	"fmt"
	"image"

	lgpu "github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/intconv"

	"github.com/stubbedev/lys/wm/internal/render"
)

func (r *Renderer) AsyncReads() bool {
	return true
}

func (r *Renderer) NewAsyncTarget(size image.Point) (render.AsyncReadTarget, error) {
	return r.textureTarget(offscreenTarget, size)
}

func closeReadback(rb *lgpu.Readback) {
	rb.Close()
}

func (r *Renderer) takeReadback(size image.Point) (*lgpu.Readback, error) {
	if rb, ok := r.readbacks.Take(size); ok {
		return rb, nil
	}
	rb, err := r.d.NewReadback(size.X, size.Y)
	if err != nil {
		return nil, err
	}
	r.counts.Readbacks++
	return rb, nil
}

func (r *Renderer) recycleReadback(size image.Point, rb *lgpu.Readback) {
	if r.lost != nil || r.closed || !rb.Idle() {
		rb.Close()
		return
	}
	r.readbacks.Put(size, bytesPerPixel[offscreenTarget], rb, closeReadback)
}

type pendingRead struct {
	r        *Renderer
	t        *Target
	size     image.Point
	rb       *lgpu.Readback
	mapped   bool
	released bool
}

func (t *Target) ReadAsync(changed render.Region) (render.PendingRead, error) {
	if t.reading != nil {
		return nil, fmt.Errorf("vulkan: a read of the %v target is still pending", t.Size())
	}
	if t.r.lost != nil {
		return render.NewLostRead(t.size), nil
	}
	if t.back == nil {
		rb, err := t.r.takeReadback(t.size)
		if err != nil {
			return nil, err
		}
		t.back, changed = rb, render.Region{{Max: t.size}}
	}
	n, err := t.back.Copy(t.t, changed)
	if err != nil {
		return nil, fmt.Errorf("vulkan: copy the %v target into its readback: %w", t.Size(), err)
	}
	t.r.counts.DownloadedBytes += intconv.Must[uint64](n)
	t.reading = &pendingRead{r: t.r, t: t, size: t.size, rb: t.back}
	return t.reading, nil
}

func (p *pendingRead) Wait() error {
	return p.rb.Wait()
}

func (p *pendingRead) Map() ([]byte, int, error) {
	switch {
	case p.mapped:
		return nil, 0, errors.New("vulkan: a pending read is already mapped")
	case p.t == nil:
		return nil, 0, errors.New("vulkan: the target of a pending read was destroyed")
	}
	pix, stride, err := p.rb.Pixels()
	if err != nil {
		return nil, 0, err
	}
	p.mapped = true
	return pix, stride, nil
}

func (p *pendingRead) Release() error {
	if p.released {
		return nil
	}
	p.released, p.mapped = true, false
	if p.t == nil {
		p.r.recycleReadback(p.size, p.rb)
		return nil
	}
	p.t.reading = nil
	p.t = nil
	return nil
}
