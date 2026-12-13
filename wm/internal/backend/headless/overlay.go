package headless

import (
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/gpu"
)

var _ backend.OverlayPlanes = (*Output)(nil)

func (b *Backend) SetOverlayPlanes(n int, t gpu.ScanoutTarget) error {
	if n < 0 || n > backend.MaxOverlayPlanes {
		return fmt.Errorf("headless: %d overlay planes, want 0 to %d", n, backend.MaxOverlayPlanes)
	}
	b.overlayPlanes, b.overlayTarget = n, t
	return nil
}

func (b *Backend) RefuseOverlayFlips(refuse bool) {
	b.refuseOverlay = refuse
}

func (o *Output) OverlayPlanes() int {
	return o.backend.overlayPlanes
}

func (o *Output) OverlayTarget() gpu.ScanoutTarget {
	return o.backend.overlayTarget
}

func (o *Output) takesOverlay(l backend.Overlay) bool {
	return l.Key != nil && l.At.Valid(l.Buffer.Size, o.state.Mode.Size) && slices.Contains(o.backend.overlayTarget.Formats, gpu.FormatModifier{Format: l.Buffer.Format, Modifier: l.Buffer.Modifier})
}

func (o *Output) TestOverlays(layers []backend.Overlay) uint {
	var mask uint
	for i, l := range layers[:min(len(layers), o.backend.overlayPlanes)] {
		if o.takesOverlay(l) {
			mask |= 1 << i
		}
	}
	return mask
}

func (o *Output) SetOverlays(layers []backend.Overlay) error {
	if len(layers) > o.backend.overlayPlanes {
		return fmt.Errorf("headless: %d overlays on %s, which has %d overlay planes", len(layers), o.name, o.backend.overlayPlanes)
	}
	var next backend.OverlayLayers[*backend.Overlay]
	for i, l := range layers {
		if l.Key == nil {
			continue
		}
		if !o.takesOverlay(l) {
			return fmt.Errorf("headless: overlay plane %d of %s cannot show a %v buffer at %+v", i, o.name, l.Buffer.Format, l.At)
		}
		next[i] = &l
	}
	err := o.dropUnsent()
	o.overlay.Next = next
	return err
}

func (o *Output) dropUnsent() error {
	return o.overlay.DropUnsent(releaseOverlay)
}

func releaseOverlay(l *backend.Overlay) error {
	return l.Release()
}

func (o *Output) FlipOverlays() (backend.OverlayFlip, error) {
	if !o.state.Lit() || o.removed || o.inFrame || o.presentPending {
		return backend.OverlaysNotFlipped, nil
	}
	if o.backend.refuseOverlay {
		return backend.OverlaysRefused, o.dropUnsent()
	}
	o.latchOverlays()
	o.presentPending = true
	o.overlayFlips++
	return backend.OverlaysFlipped, o.arm()
}

func (o *Output) OverlayFlips() uint64 {
	return o.overlayFlips
}

func (o *Output) ShownOverlays() []backend.Placement {
	var at []backend.Placement
	for _, l := range o.overlay.Shown {
		if l != nil {
			at = append(at, l.At)
		}
	}
	return at
}

func (o *Output) latchOverlays() {
	o.overlay.Queued, o.overlayLatched = o.overlay.Next, true
}

func (o *Output) overlaysFlipped() error {
	if !o.overlayLatched {
		return nil
	}
	o.overlayLatched = false
	return o.overlay.Flipped(releaseOverlay)
}

func (o *Output) releaseOverlays() error {
	o.overlayLatched = false
	return errors.Join(o.dropUnsent(), o.overlay.DropSent(releaseOverlay))
}
