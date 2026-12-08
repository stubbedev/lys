package gpu

import (
	"errors"
	"fmt"
	"image"

	"github.com/stubbedev/lys/lib/dmabuf"
	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/third_party/vk"
)

// Upload copies pix into rects of the image the CPU holds the pixels of, on
// the CPU's side: staging memory and one transfer. It is how a frame reaches
// a buffer the device exports but does not render into — a layout whose
// ProbeLayout.Render is false, NVIDIA's linear one — from shared memory a
// compositor copied it into, where drawing into the image is no path at all.
// The consumer reads what it wrote once the dmabuf signals the frame, as it
// reads the one a pass drew.

// Upload copies pix — a frame whose rows are stride bytes apart, in the
// buffer's DRM format — over rects of the buffer, every rect inside it, and
// hands it to its consumer as a drawn frame would.
func (b *Buffer) Upload(rects []image.Rectangle, stride int, pix []byte) error {
	if b.closed {
		return errors.New("gpu: upload into a closed buffer")
	}
	d := b.d
	format := b.e.buf.Format
	if err := checkUpload(rects, stride, len(pix), format, b.e.buf.Width, b.e.buf.Height); err != nil {
		return err
	}
	if len(rects) == 0 {
		return nil
	}
	staging, offsets, err := d.stageRects(rects, stride, pix, format)
	if err != nil {
		return err
	}
	defer d.retire(staging)
	from := b.layout
	err = d.submit(func(cb vk.CommandBuffer) {
		d.awaitDmabuf(b.sync, dmabuf.Write)
		if from == vk.ImageLayoutUndefined {
			fullBarrier(d, cb, b.e.image, from, vk.ImageLayoutTransferDstOptimal, vk.QueueFamilyIgnored, vk.QueueFamilyIgnored)
		} else {
			fullBarrier(d, cb, b.e.image, from, vk.ImageLayoutTransferDstOptimal, vk.QueueFamilyForeignExt, d.family)
		}
		copyRects(d, cb, b.e.image, staging.buf, rects, offsets)
		fullBarrier(d, cb, b.e.image, vk.ImageLayoutTransferDstOptimal, vk.ImageLayoutGeneral, d.family, vk.QueueFamilyForeignExt)
	})
	if err != nil {
		return err
	}
	b.layout = vk.ImageLayoutGeneral
	return d.fenceDmabuf(b.sync, false)
}

// Upload copies pix over rects of the target, as Buffer.Upload does for a
// buffer: the same frames, into a layout the device renders into, uploaded
// rather than drawn.
func (t *Target) Upload(rects []image.Rectangle, stride int, pix []byte) error {
	switch {
	case t.closed:
		return errors.New("gpu: upload into a closed target")
	case t.s.vf == floatTargetFormat:
		return errors.New("gpu: upload into a float target")
	}
	d := t.s.d
	format := t.buf.Format
	if err := checkUpload(rects, stride, len(pix), format, t.s.w, t.s.h); err != nil {
		return err
	}
	if len(rects) == 0 {
		return nil
	}
	staging, offsets, err := d.stageRects(rects, stride, pix, format)
	if err != nil {
		return err
	}
	defer d.retire(staging)
	err = d.submit(func(cb vk.CommandBuffer) {
		t.acquire(cb, dmabuf.Write)
		for i, r := range rects {
			t.s.upload(cb, r, staging, intconv.Must[int](offsets[i]), r.Dx())
		}
		t.release(cb)
	})
	if err != nil {
		return err
	}
	return d.fenceDmabuf(t.sync, false)
}

// checkUpload refuses rects that lie outside a width x height image of
// format, or that pix, rows stride bytes apart, does not hold.
func checkUpload(rects []image.Rectangle, stride, n int, format fourcc.Format, width, height int) error {
	pf, err := pixelFormatOf(format)
	if err != nil {
		return err
	}
	px := pf.size
	full := image.Rect(0, 0, width, height)
	for _, r := range rects {
		if r.Empty() || !r.In(full) {
			return fmt.Errorf("gpu: upload %v outside a %v image", r, full.Size())
		}
		row := r.Dx() * px
		if stride < row || stride%px != 0 {
			return fmt.Errorf("gpu: upload rows of %d bytes for %d %d-byte pixels", stride, r.Dx(), px)
		}
		if need := r.Min.Y*stride + (r.Dy()-1)*stride + row; n < need {
			return fmt.Errorf("gpu: upload of %v from %d bytes, rows %d apart, needs %d", r, n, stride, need)
		}
	}
	return nil
}

// stageRects is staging memory holding pix's rects, one after another with
// their rows tight, and the offset of each in it.
func (d *Device) stageRects(rects []image.Rectangle, stride int, pix []byte, format fourcc.Format) (*buffer, []vk.DeviceSize, error) {
	pf, err := pixelFormatOf(format)
	if err != nil {
		return nil, nil, err
	}
	px := pf.size
	size := 0
	for _, r := range rects {
		size = alignUp(size, stagingAlign) + r.Dx()*px*r.Dy()
	}
	staging, err := d.newReadBuffer(size, vk.BufferUsageTransferSrcBit, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("gpu: %d bytes of upload staging: %w", size, err)
	}
	offsets := make([]vk.DeviceSize, len(rects))
	at := 0
	for i, r := range rects {
		at = alignUp(at, stagingAlign)
		row := r.Dx() * px
		dst := staging.mapped[at:]
		for y := range r.Dy() {
			copy(dst[y*row:(y+1)*row], pix[(r.Min.Y+y)*stride+r.Min.X*px:])
		}
		offsets[i] = intconv.Must[vk.DeviceSize](at)
		at += row * r.Dy()
	}
	return staging, offsets, nil
}

// copyRects records copying rects of staging, each tightly packed at its
// offset, into img, which is waiting in the transfer's layout.
func copyRects(d *Device, cb vk.CommandBuffer, img vk.Image, staging vk.Buffer, rects []image.Rectangle, offsets []vk.DeviceSize) {
	for i, r := range rects {
		region := &d.args.region
		*region = vk.BufferImageCopy{
			BufferOffset:     offsets[i],
			BufferRowLength:  intconv.Must[uint32](r.Dx()),
			ImageSubresource: vk.ImageSubresourceLayers{AspectMask: vk.ImageAspectFlags(vk.ImageAspectColorBit), LayerCount: 1},
			ImageOffset:      offset3D(r.Min),
			ImageExtent:      extent3D(r.Dx(), r.Dy()),
		}
		d.cmds.CmdCopyBufferToImage(cb, staging, img, vk.ImageLayoutTransferDstOptimal, 1, region)
	}
}
