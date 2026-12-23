package gpu

import (
	"errors"
	"fmt"
	"image"
	"sync"

	"github.com/stubbedev/lys/lib/parallel"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/vk"
)

// frameImageBytes is how many bytes of images a frame copies before the next
// new still goes to a worker. Into memory the driver has just handed out, its
// pages not there yet, a MiB took 0.35 ms on a Core Ultra 7 258V: these are
// 1.4 ms, a fifth of a frame at 144 Hz.
const frameImageBytes = 4 << 20

// affords reports whether the frame has time left to copy n more bytes of
// images, which it always has when it may leave nothing out (CopyStills).
func (f *frame) affords(n int) bool {
	return f.whole || f.stats.imageBytes+n <= frameImageBytes
}

type stillUpload struct {
	key     imageKey
	w, h    int
	staging *buffer
	surface *surface
	dropped bool
}

// stillUploads are the stills workers are copying into staging memory of
// their own, the device's goroutine recording the transfer when one is done.
type stillUploads struct {
	pending map[imageKey]*stillUpload
	wg      sync.WaitGroup
	// slots are the workers that may run at once.
	slots chan struct{}
	mu    sync.Mutex
	done  []*stillUpload
	err   error
}

func (st *stillUploads) wait() { st.wg.Wait() }

// run runs work on a worker, once fewer than parallel.Background others do.
func (st *stillUploads) run(work func()) {
	if st.slots == nil {
		st.slots = make(chan struct{}, parallel.Background())
	}
	slots := st.slots
	st.wg.Go(func() {
		slots <- struct{}{}
		defer func() { <-slots }()
		work()
	})
}

func (st *stillUploads) forget(gone map[render.ImageID]struct{}) {
	for key, u := range st.pending {
		if _, ok := gone[key.id]; ok {
			u.dropped = true
		}
	}
}

func (d *Device) startStillUpload(key imageKey, t texels) {
	st := &d.images.stills
	if _, ok := st.pending[key]; ok {
		return
	}
	if st.pending == nil {
		st.pending = map[imageKey]*stillUpload{}
	}
	b := t.rect
	u := &stillUpload{key: key, w: b.Dx(), h: b.Dy()}
	st.pending[key] = u
	release := render.Hold()
	st.run(func() {
		defer release()
		err := d.prepareStill(u, t)
		st.mu.Lock()
		defer st.mu.Unlock()
		if err != nil {
			st.err = errors.Join(st.err, fmt.Errorf("gpu: a %dx%d image's upload: %w", u.w, u.h, err))
			return
		}
		st.done = append(st.done, u)
	})
}

func (d *Device) prepareStill(u *stillUpload, t texels) error {
	staging, err := d.newBuffer(u.w*u.h*4, vk.BufferUsageTransferSrcBit)
	if err != nil {
		return err
	}
	copyRows(staging.mapped, t, t.rect)
	s, err := d.newSampledSurface(u.w, u.h, t.format)
	if err != nil {
		staging.close()
		return err
	}
	u.staging, u.surface = staging, s
	return nil
}

// adoptStills records the transfer of each still the worker finished, in a
// submission of its own: it draws once that has finished.
func (d *Device) adoptStills() error {
	st := &d.images.stills
	st.mu.Lock()
	done, err := st.done, st.err
	st.done, st.err = nil, nil
	st.mu.Unlock()
	for _, u := range done {
		delete(st.pending, u.key)
		if err == nil && !u.dropped {
			err = d.adoptStill(u)
		} else {
			u.surface.close()
		}
		d.retire(u.staging)
	}
	if err != nil {
		return err
	}
	if len(done) == 0 {
		return nil
	}
	if err := d.flushBatch(); err != nil {
		d.dropImages(func(_ imageKey, t *imageTexture) bool { return t.readyAfter > d.submitted })
		return err
	}
	return nil
}

func (d *Device) adoptStill(u *stillUpload) error {
	ims := &d.images
	if ims.limit == 0 {
		ims.limit = maxImages
	}
	if len(ims.byImage) >= ims.limit {
		d.evictLRU()
	}
	if err := u.surface.ready(); err != nil {
		u.surface.close()
		return err
	}
	cb, err := d.batchCommands()
	if err != nil {
		u.surface.close()
		return err
	}
	u.surface.upload(cb, image.Rect(0, 0, u.w, u.h), u.staging, 0, u.w)
	u.surface.to(cb, vk.ImageLayoutShaderReadOnlyOptimal)
	if ims.byImage == nil {
		ims.byImage = map[imageKey]*imageTexture{}
	}
	ims.byImage[u.key] = &imageTexture{s: u.surface, used: ims.frames, readyAfter: d.submitted + 1}
	return nil
}

func (d *Device) closeStills() {
	st := &d.images.stills
	for _, u := range st.done {
		u.surface.close()
		u.staging.close()
	}
	st.done = nil
}

// FrameIncomplete reports that the last Render left out an image still on its
// way to the GPU: the caller shows that frame to no one and draws it again.
func (d *Device) FrameIncomplete() bool { return d.incomplete }

// CopyStills has the next Render copy every still it draws itself, however
// long that takes, so that it leaves none out: for a frame that has waited
// long enough.
func (d *Device) CopyStills() { d.copyStills = true }
