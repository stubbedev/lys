package gpu

import (
	"errors"
	"fmt"
	"image"

	"github.com/stubbedev/lys/lib/dmabuf"
	"github.com/stubbedev/lys/lib/third_party/vk"
)

// Readback is host-visible memory a target is copied into for the CPU to
// read, without stalling whoever draws: Copy only queues the copy, and
// Wait, on any goroutine, blocks until it is done. It needs neither a
// dmabuf nor a sync_file, so it works on every device. Close it when
// done; the device closes the ones still open with it.
type Readback struct {
	d      *Device
	buf    *buffer
	fence  vk.Fence
	w, h   int
	copied bool
	closed bool
}

// NewReadback allocates memory for copies of a width x height target.
func (d *Device) NewReadback(width, height int) (*Readback, error) {
	if err := d.checkSize(width, height); err != nil {
		return nil, err
	}
	buf, err := d.newReadBuffer(width*height*4, vk.BufferUsageTransferDstBit, nil)
	if err != nil {
		return nil, fmt.Errorf("gpu: a %dx%d readback: %w", width, height, err)
	}
	fence, err := d.fence()
	if err != nil {
		buf.close()
		return nil, err
	}
	r := &Readback{d: d, buf: buf, fence: fence, w: width, h: height}
	d.readbacks[r] = struct{}{}
	return r, nil
}

// Copy queues copying the rects of src, a target of the readback's size
// that has been drawn, clipped to it, over what the readback held there;
// the rest keeps what earlier copies left. It returns the bytes it
// queued. A copy still running refuses it.
func (r *Readback) Copy(src *Target, rects []image.Rectangle) (int, error) {
	d := r.d
	switch {
	case r.closed || src == nil || src.closed:
		return 0, errors.New("gpu: Readback.Copy with a closed readback or target")
	case src.s.d != d:
		return 0, errors.New("gpu: Readback.Copy across devices")
	case src.Size() != image.Pt(r.w, r.h):
		return 0, fmt.Errorf("gpu: Readback.Copy of a %v target into a %dx%d readback", src.Size(), r.w, r.h)
	case src.s.layout == vk.ImageLayoutUndefined:
		return 0, errors.New("gpu: Readback.Copy of a target never drawn")
	case src.s.vf == floatTargetFormat:
		return 0, errors.New("gpu: Readback.Copy of a float target")
	}
	if r.copied {
		if s := d.cmds.GetFenceStatus(d.device, r.fence); s != vk.Success {
			if s == vk.NotReady {
				return 0, errors.New("gpu: Readback.Copy while a copy is running")
			}
			return 0, fmt.Errorf("gpu: vkGetFenceStatus (readback): %w", resultError(s))
		}
		if err := resetFence(d, r.fence); err != nil {
			return 0, err
		}
		r.copied = false
	}
	bounds, n := image.Rect(0, 0, r.w, r.h), 0
	err := d.submitAsync(func(cb vk.CommandBuffer) {
		src.acquire(cb, dmabuf.Read)
		for _, rect := range rects {
			if rect = rect.Intersect(bounds); rect.Empty() {
				continue
			}
			src.s.download(cb, rect, r.buf, (rect.Min.Y*r.w+rect.Min.X)*4, r.w)
			n += rect.Dx() * rect.Dy() * 4
		}
		d.hostReadBarrier(cb)
		src.release(cb)
	}, submission{})
	if err != nil {
		return 0, err
	}
	if s := d.cmds.QueueSubmit(d.queue, 0, nil, r.fence); s != vk.Success {
		return 0, fmt.Errorf("gpu: vkQueueSubmit (readback fence): %w", resultError(s))
	}
	r.copied = true
	return n, nil
}

// Wait blocks until the last Copy is done, on any goroutine, while the
// device goes on drawing on another; Close must not overlap it.
func (r *Readback) Wait() error {
	if r.closed || !r.copied {
		return errors.New("gpu: Readback.Wait with no copy running")
	}
	if err := r.d.awaitWork(r.waitRound); err != nil {
		return fmt.Errorf("gpu: vkWaitForFences (readback): %w", err)
	}
	return nil
}

func (r *Readback) waitRound(timeout uint64) vk.Result {
	return r.d.cmds.WaitForFences(r.d.device, 1, &r.fence, vk.True, timeout)
}

// Idle reports whether the readback is open with no copy running, so
// the next Copy is taken.
func (r *Readback) Idle() bool {
	return !r.closed && (!r.copied || r.d.cmds.GetFenceStatus(r.d.device, r.fence) == vk.Success)
}

// Pixels is the last finished copy: the target's rows in its own format,
// 4 bytes a pixel, and the bytes between rows. They stay valid until the
// next Copy or Close.
func (r *Readback) Pixels() ([]byte, int, error) {
	if r.closed || !r.copied {
		return nil, 0, errors.New("gpu: Readback.Pixels with no copy")
	}
	if s := r.d.cmds.GetFenceStatus(r.d.device, r.fence); s != vk.Success {
		return nil, 0, fmt.Errorf("gpu: Readback.Pixels before its copy finished: %w", resultError(s))
	}
	if err := r.buf.invalidate(); err != nil {
		return nil, 0, err
	}
	return r.buf.mapped, r.w * 4, nil
}

// Close releases the readback; closing it again, or after its device,
// does nothing.
func (r *Readback) Close() {
	if r.closed {
		return
	}
	r.closed = true
	d := r.d
	delete(d.readbacks, r)
	d.discard(r)
}

// hostReadBarrier records making the transfers before it available to
// the host: a fence alone signals their end, not their visibility.
func (d *Device) hostReadBarrier(cb vk.CommandBuffer) {
	b := &d.args.memory
	*b = vk.MemoryBarrier{
		SType:         vk.StructureTypeMemoryBarrier,
		SrcAccessMask: vk.AccessFlags(vk.AccessTransferWriteBit),
		DstAccessMask: vk.AccessFlags(vk.AccessHostReadBit),
	}
	d.cmds.CmdPipelineBarrier(cb, vk.PipelineStageFlags(vk.PipelineStageTransferBit), vk.PipelineStageFlags(vk.PipelineStageHostBit), 0, 1, b, 0, nil, 0, nil)
}

// ReadRGBA draws the frame, which the caller holds, scaled to fill a
// size image, into memory as RGBA, its colours converted as DrawFrame
// converts them: a still of the video for the CPU, a thumbnail's, read
// back at the size it is shown rather than as the decoder's YCbCr
// planes. It waits for the decode and the draw within the device's
// wait limit, on the device's goroutine with no pass open.
func (f *VideoFrame) ReadRGBA(size image.Point) (*image.RGBA, error) {
	if f.state != frameHeld {
		return nil, errors.New("gpu: ReadRGBA of a frame the caller does not hold")
	}
	d := f.v.d
	tg, err := d.NewOffscreen(size.X, size.Y)
	if err != nil {
		return nil, fmt.Errorf("gpu: a %v target to read a frame back through: %w", size, err)
	}
	defer tg.Close()
	bounds := image.Rectangle{Max: size}
	p, err := d.Begin(tg, []image.Rectangle{bounds})
	if err != nil {
		return nil, fmt.Errorf("gpu: drawing a frame to read back: %w", err)
	}
	picture := f.Size()
	p.DrawFrame(f, FRect{W: float64(picture.X), H: float64(picture.Y)}, bounds, TransformNormal, 1, Mask{})
	if err := p.End(); err != nil {
		return nil, fmt.Errorf("gpu: drawing a frame to read back: %w", err)
	}
	img, err := tg.ReadPixels()
	if err != nil {
		return nil, fmt.Errorf("gpu: reading a frame back: %w", err)
	}
	return img, nil
}
