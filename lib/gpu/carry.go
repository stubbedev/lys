package gpu

import (
	"errors"
	"fmt"
	"image"

	"github.com/stubbedev/lys/lib/dmabuf"
	"github.com/stubbedev/lys/lib/third_party/vk"
)

// Carry is what a consumer rotating through targets copies into the one
// it reuses before drawing: Rects of From, which was shown since, the
// rest of the target already being up to date. From is read where it
// stands, since it may still be on screen. A rect r takes From's pixels at r
// moved by Offset, as scrolling does, and the part of r without a source stays
// as it was: From may be of another size, a window's last frame before a
// resize, and only what both hold is copied. From may be the target itself
// when Offset is not zero: the pixels
// then go through a scratch surface, as one image's overlapping copies are
// undefined.
type Carry struct {
	From   *Target
	Rects  []image.Rectangle
	Offset image.Point
}

// Carries apply in order: where several write a pixel, the last one's source
// is what it holds.

func (d *Device) checkCarry(dst *Target, c Carry) error {
	src := c.From
	switch {
	case src == nil || src.closed:
		return errors.New("gpu: carrying from a closed target")
	case src == dst && c.Offset == (image.Point{}):
		return errors.New("gpu: carrying a target onto itself in place")
	case src == dst && dst.s.vf == floatTargetFormat:
		return errors.New("gpu: carrying a float target onto itself, which no scratch surface holds")
	case src.s.d != d:
		return errors.New("gpu: carrying across devices")
	case dst.s.vf != src.s.vf:
		return fmt.Errorf("gpu: carrying from %v %s onto %v %s", src.Size(), src.buf.Format, dst.Size(), dst.buf.Format)
	case src.s.layout == vk.ImageLayoutUndefined:
		return errors.New("gpu: carrying from a target never drawn")
	}
	return nil
}

// checkCarries checks carries onto dst and readies the scratch surface a
// carry of dst onto itself goes through.
func (d *Device) checkCarries(dst *Target, carries []Carry) error {
	var held image.Rectangle
	for _, c := range carries {
		if err := d.checkCarry(dst, c); err != nil {
			return err
		}
		if c.From != dst {
			continue
		}
		for _, r := range c.Rects {
			held = held.Union(c.within(r, dst))
		}
	}
	if held.Empty() {
		return nil
	}
	var err error
	d.filterTemp, err = d.fitSurface(d.filterTemp, held.Max.X, held.Max.Y)
	return err
}

// within is the part of r a carry of t onto itself moves: what has its
// source in t too.
func (c Carry) within(r image.Rectangle, t *Target) image.Rectangle {
	bounds := image.Rectangle{Max: t.Size()}
	return r.Intersect(bounds).Intersect(bounds.Sub(c.Offset))
}

// carrier records carries into one target: what Render and a Pass copy
// in before they draw. The device keeps one, as recording never
// interleaves, so a frame costs no allocation.
type carrier struct {
	d          *Device
	target     *Target
	copies     []vk.ImageCopy
	selfCopies []vk.ImageCopy
	selfRects  []image.Rectangle
	carried    []image.Rectangle
	// barriers counts the barriers overlapping carries took since start.
	barriers int
}

// start readies c to record carries into target.
func (c *carrier) start(d *Device, target *Target) {
	c.d, c.target, c.carried, c.barriers = d, target, c.carried[:0], 0
}

func (c *carrier) record(cb vk.CommandBuffer, carry Carry) {
	d, dst, src := c.d, c.target, carry.From
	bounds := image.Rectangle{Max: dst.Size()}
	if src == dst {
		c.recordSelf(cb, carry)
		return
	}
	layers := vk.ImageSubresourceLayers{AspectMask: vk.ImageAspectFlags(vk.ImageAspectColorBit), LayerCount: 1}
	srcLayout := vk.ImageLayoutGeneral
	acquired, held := false, src.held
	c.copies = c.copies[:0]
	issue := func() {
		if len(c.copies) == 0 {
			return
		}
		if !acquired {
			acquired = true
			src.acquire(cb, dmabuf.Read)
			if src.offscreen || held {
				src.s.to(cb, vk.ImageLayoutTransferSrcOptimal)
				srcLayout = vk.ImageLayoutTransferSrcOptimal
			}
		}
		dst.s.to(cb, vk.ImageLayoutTransferDstOptimal)
		d.cmds.CmdCopyImage(cb, src.s.image, srcLayout, dst.s.image, vk.ImageLayoutTransferDstOptimal, count(c.copies), &c.copies[0])
		c.copies = c.copies[:0]
	}
	from := image.Rectangle{Max: src.Size()}.Sub(carry.Offset)
	for _, r := range carry.Rects {
		if r = r.Intersect(bounds).Intersect(bounds.Sub(carry.Offset)).Intersect(from); r.Empty() {
			continue
		}
		if c.overlapsCarried(r) {
			issue()
			c.order(cb)
		}
		c.carried = append(c.carried, r)
		c.copies = append(c.copies, vk.ImageCopy{
			SrcSubresource: layers, SrcOffset: offset3D(r.Min.Add(carry.Offset)), DstSubresource: layers, DstOffset: offset3D(r.Min),
			Extent: extent3D(r.Dx(), r.Dy()),
		})
	}
	issue()
	if acquired && !held {
		src.release(cb)
	}
}

// overlapsCarried reports whether r overlaps what earlier carries wrote since
// the last barrier: a copy into it must wait for theirs to stay in order.
func (c *carrier) overlapsCarried(r image.Rectangle) bool {
	for _, o := range c.carried {
		if o.Overlaps(r) {
			return true
		}
	}
	return false
}

// order makes the copies recorded so far finish before the next.
func (c *carrier) order(cb vk.CommandBuffer) {
	if c.target.s.layout == vk.ImageLayoutTransferDstOptimal {
		fullBarrier(c.d, cb, c.target.s.image, vk.ImageLayoutTransferDstOptimal, vk.ImageLayoutTransferDstOptimal, vk.QueueFamilyIgnored, vk.QueueFamilyIgnored)
		c.barriers++
	}
	c.carried = c.carried[:0]
}

// recordSelf moves pixels within the target: each rect's source into the
// filter surface at the rect's place, then all of them back. Rects that
// overlap move one at a time, in order.
func (c *carrier) recordSelf(cb vk.CommandBuffer, carry Carry) {
	c.selfRects = c.selfRects[:0]
	for _, r := range carry.Rects {
		if r = carry.within(r, c.target); !r.Empty() {
			c.selfRects = append(c.selfRects, r)
		}
	}
	disjoint := true
	for i, r := range c.selfRects {
		for _, o := range c.selfRects[:i] {
			disjoint = disjoint && !r.Overlaps(o)
		}
	}
	if disjoint {
		c.moveWithin(cb, c.selfRects, carry.Offset)
		return
	}
	for i := range c.selfRects {
		c.moveWithin(cb, c.selfRects[i:i+1], carry.Offset)
	}
}

func (c *carrier) moveWithin(cb vk.CommandBuffer, rects []image.Rectangle, offset image.Point) {
	if len(rects) == 0 {
		return
	}
	d, dst, temp := c.d, c.target, c.d.filterTemp
	layers := vk.ImageSubresourceLayers{AspectMask: vk.ImageAspectFlags(vk.ImageAspectColorBit), LayerCount: 1}
	c.copies, c.selfCopies = c.copies[:0], c.selfCopies[:0]
	for _, r := range rects {
		at, size := offset3D(r.Min), extent3D(r.Dx(), r.Dy())
		c.copies = append(c.copies, vk.ImageCopy{SrcSubresource: layers, SrcOffset: offset3D(r.Min.Add(offset)), DstSubresource: layers, DstOffset: at, Extent: size})
		c.selfCopies = append(c.selfCopies, vk.ImageCopy{SrcSubresource: layers, SrcOffset: at, DstSubresource: layers, DstOffset: at, Extent: size})
	}
	dst.s.to(cb, vk.ImageLayoutTransferSrcOptimal)
	temp.to(cb, vk.ImageLayoutTransferDstOptimal)
	d.cmds.CmdCopyImage(cb, dst.s.image, vk.ImageLayoutTransferSrcOptimal, temp.image, vk.ImageLayoutTransferDstOptimal, count(c.copies), &c.copies[0])
	temp.to(cb, vk.ImageLayoutTransferSrcOptimal)
	dst.s.to(cb, vk.ImageLayoutTransferDstOptimal)
	d.cmds.CmdCopyImage(cb, temp.image, vk.ImageLayoutTransferSrcOptimal, dst.s.image, vk.ImageLayoutTransferDstOptimal, count(c.selfCopies), &c.selfCopies[0])
	c.carried = append(c.carried[:0], rects...)
}
