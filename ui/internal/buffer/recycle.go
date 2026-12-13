package buffer

import (
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wlr"
)

// RecycleFor is how long Dmabufs keeps a buffer a surface let go before
// it frees it: long enough for a menu or tooltip opened again to take
// its last buffers back, short enough that a closed one costs nothing
// for long.
const RecycleFor = 10 * time.Second

// Dmabufs makes one GPU device's dmabuf buffers, and keeps the ones the
// surfaces let go, imported and with their targets, for RecycleFor:
// a surface of the same size and modifiers made in that time takes one
// back instead of waiting for an allocation and an import. It keeps at
// most SurfaceBuffers, the oldest going first. NewDmabufs makes one.
type Dmabufs struct {
	now    func() time.Time
	kept   []*Buffer
	closed bool
}

// NewDmabufs keeps the buffers let go for RecycleFor on the clock now
// reads, the one Expire is handed instants of.
func NewDmabufs(now func() time.Time) *Dmabufs {
	if now == nil {
		panic("buffer: NewDmabufs: nil time source")
	}
	return &Dmabufs{now: now}
}

// New returns a buffer of ext for modifiers mods: one let go of that
// storage and modifiers, else a new one, pending its target, made
// through allocate, and its import through mgr. Either is stale in all
// its content.
func (d *Dmabufs) New(allocate Allocate, mgr *wlr.ZwpDmabufV1, ext Extent, scale int, mods []fourcc.Modifier, rejected func(error)) (*Buffer, error) {
	if i := slices.IndexFunc(d.kept, func(b *Buffer) bool {
		return b.Storage == ext.Storage && slices.Equal(b.mods, mods)
	}); i >= 0 {
		b := d.kept[i]
		d.kept = slices.Delete(d.kept, i, i+1)
		b.Width, b.Height, b.Scale = ext.Content.W, ext.Content.H, scale
		b.Stale.Clear()
		b.Stale.Add(render.Rect{W: b.Width, H: b.Height})
		return b, nil
	}
	b, err := newDmabuf(allocate, mgr, ext, scale, mods, rejected)
	if err != nil {
		return nil, err
	}
	b.dmabufs = d
	return b, nil
}

// Kept is how many buffers wait to be taken back.
func (d *Dmabufs) Kept() int { return len(d.kept) }

// Expire frees the buffers let go RecycleFor or longer before now.
func (d *Dmabufs) Expire(now time.Time) {
	d.kept = slices.DeleteFunc(d.kept, func(b *Buffer) bool {
		if now.Sub(b.keptAt) < RecycleFor {
			return false
		}
		b.destroy()
		return true
	})
}

// Close frees every kept buffer and keeps none from now on: the device
// is going away.
func (d *Dmabufs) Close() {
	d.closed = true
	for _, b := range d.kept {
		b.destroy()
	}
	d.kept = nil
}

func (d *Dmabufs) keep(b *Buffer) bool {
	if d.closed || b.pending || b.Target == nil {
		return false
	}
	if len(d.kept) == SurfaceBuffers {
		d.kept[0].destroy()
		d.kept = slices.Delete(d.kept, 0, 1)
	}
	b.busy, b.pinned, b.used, b.freed, b.pool = false, false, false, false, nil
	b.keptAt = d.now()
	d.kept = append(d.kept, b)
	return true
}

func (b *Buffer) recycle() bool { return b.dmabufs != nil && b.dmabufs.keep(b) }

func (b *Buffer) destroy() {
	b.closeTarget()
	if b.WL != nil {
		_ = b.WL.Destroy()
		b.WL = nil
	}
}
