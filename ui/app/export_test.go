package app

import (
	"errors"
	"io"
	"time"

	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/framepace"
	"github.com/stubbedev/lys/ui/internal/popup"
	"github.com/stubbedev/lys/ui/media"
)

const QuietWindow = 100 * time.Millisecond

// OpenDialogs returns the dialogs a test cannot reach through the API
// that opened them, oldest first.
func (a *Application) OpenDialogs() []*Dialog { return a.dialogs }

// SetVideoMemory makes a's Video surfaces take their buffers from alloc
// instead of /dev/udmabuf: an fd the compositor imports, its mapping,
// and how to free both. Writes through the mapping need no bracket.
func (a *Application) SetVideoMemory(alloc func(size int) (fd int, mem []byte, free func() error, err error)) {
	a.videoMemory = func(size int) (videoMemory, error) {
		fd, mem, free, err := alloc(size)
		if err != nil {
			return nil, err
		}
		return plainMemory{fdv: fd, mem: mem, free: free}, nil
	}
}

type plainMemory struct {
	fdv  int
	mem  []byte
	free func() error
}

func (m plainMemory) fd() int           { return m.fdv }
func (m plainMemory) bytes() []byte     { return m.mem }
func (m plainMemory) beginWrite() error { return nil }
func (m plainMemory) endWrite() error   { return nil }
func (m plainMemory) close() error      { return m.free() }

// GPUDevice is the device a's windows draw on, nil while they draw on
// the CPU.
func (a *Application) GPUDevice() *gpu.Device {
	if a.gpu == nil {
		return nil
	}
	return a.gpu.dev
}

// FaultGPU has a's renderer take err as its frame's failure.
func (a *Application) FaultGPU(err error) { a.gpu.fault(err) }

// HoldGPUOpen has a answer as it does while its GPU device opens, until
// the returned release: no device came of it, and the Videos waiting are
// woken.
func (a *Application) HoldGPUOpen() (release func()) {
	a.gpuTried, a.gpuPending = true, true
	return func() {
		a.gpuPending = false
		a.wakeGPUWaiting()
	}
}

// GPUWaiting is how many Videos wait for a's GPU device.
func (a *Application) GPUWaiting() int { return len(a.gpuWaiting) }

// UndecodedTextures is a media.TextureSource no device decodes: what a
// Video shows before it has a device, or with none.
type UndecodedTextures struct{}

// Info is a 32x16 video a second long.
func (UndecodedTextures) Info() media.Info {
	return media.Info{Width: 32, Height: 16, Duration: time.Second}
}

// Close closes nothing.
func (UndecodedTextures) Close() error { return nil }

// Seek moves nothing.
func (UndecodedTextures) Seek(time.Duration) error { return nil }

// ReadPacket has no packets.
func (UndecodedTextures) ReadPacket() (demux.Packet, error) { return demux.Packet{}, io.EOF }

// NewVideoDecoder refuses every device.
func (UndecodedTextures) NewVideoDecoder(*gpu.Device) (media.VideoDecoder, error) {
	return nil, errors.New("app test: no device decodes this")
}

// PaceStats reports how w's frames met the vblanks they aimed at; it
// runs on the loop goroutine.
func (w *Window) PaceStats() framepace.Stats {
	if hw := w.app.hostWindowOf(w); hw != nil {
		return hw.pacing.Pacer.Stats()
	}
	return framepace.Stats{}
}

// PaceStats reports how p's frames met the vblanks they aimed at; it
// runs on a's loop goroutine.
func (p *Popover) PaceStats(a *Application) framepace.Stats {
	for _, op := range a.openPopovers {
		if pc, ok := op.painter.(*popup.Painter); ok && op.popover == p {
			return pc.PaceStats()
		}
	}
	return framepace.Stats{}
}

// RendererStarted reports whether a has started its GPU renderer.
func (a *Application) RendererStarted() bool { return a.gpuTried }

// GPUImageBuffers is how many image buffers a's GPUAreas rotate.
func (a *Application) GPUImageBuffers() int {
	n := 0
	for _, w := range a.windows {
		for _, s := range w.gpu {
			if s.images != nil {
				k, _ := s.images.Footprint()
				n += k
			}
		}
	}
	return n
}

// WantsFrame reports whether a's animation clock wants the frame after
// now: an animation runs, or a timer is about to ring. It runs on a's loop
// goroutine.
func (a *Application) WantsFrame() bool {
	at, ok := a.anim.Next(anim.PaceTimer)
	return ok && at.Sub(a.anim.Now()) <= anim.FrameInterval
}

// Card is where the open menu at depth shows its card, in its popover's
// surface.
func (m *MenuPopover) Card(depth int) render.Rect { return m.levels[depth].menu.Bounds() }
