package nested

import (
	"time"

	"github.com/stubbedev/lys/lib/intconv"
	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/wm/internal/backend"
	clcd "github.com/stubbedev/lys/wm/internal/protocol/client/lyscommitdeadline"
	cpt "github.com/stubbedev/lys/wm/internal/protocol/client/presentationtime"
	cw "github.com/stubbedev/lys/wm/internal/protocol/client/wayland"
	"github.com/stubbedev/lys/wm/internal/wire"
)

var _ backend.Latching = (*Output)(nil)

type hostTiming struct {
	vblank  time.Duration
	refresh time.Duration
	lead    time.Duration
}

func (h hostTiming) pacing() backend.Pacing {
	return backend.Pacing{Vblank: h.vblank, Refresh: h.refresh, Paced: h.refresh}
}

func (o *Output) latchBy() time.Duration {
	return min(o.budget.Budget(o.host.refresh)+o.host.lead, o.host.refresh)
}

func (o *Output) latchWait() time.Duration {
	now := o.backend.loop.Now()
	p := o.host.pacing()
	if p.Refresh <= 0 || !p.Anchored(now) {
		return 0
	}
	return max(p.Aim(now)-o.latchBy()-now, 0)
}

func (o *Output) LatchLead() time.Duration {
	if o.host.refresh <= 0 {
		return 0
	}
	return min(o.budget.Lead(o.host.refresh)+o.host.lead, o.host.refresh)
}

func (o *Output) hostShown(at, refresh time.Duration) {
	if o.backend.loop.Virtual() || !o.backend.monotonic {
		return
	}
	if refresh != o.host.refresh {
		o.budget = backend.RenderBudget{}
	}
	o.host.refresh = max(refresh, 0)
	o.host.vblank = max(o.host.vblank, at)
}

func (o *Output) presentedAt(now time.Duration) time.Duration {
	if o.host.refresh > 0 && o.host.vblank <= now && now-o.host.vblank < o.host.refresh {
		return o.host.vblank
	}
	return now
}

func (o *Output) requestFeedback() error {
	if o.backend.presentation == nil {
		return nil
	}
	_, err := o.backend.presentation.Feedback(o.surface, hostFeedback{o})
	return err
}

type hostFeedback struct{ o *Output }

func (hostFeedback) SyncOutput(*cpt.WpPresentationFeedback, *cw.WlOutput) error { return nil }

func (f hostFeedback) Presented(_ *cpt.WpPresentationFeedback, secHi, secLo, nsec, refresh, _, _ uint32, _ cpt.WpPresentationFeedbackKind) error {
	f.o.hostShown(intconv.Duration(wire.Join(secHi, secLo), time.Second)+time.Duration(nsec), time.Duration(refresh))
	return nil
}

func (hostFeedback) Discarded(*cpt.WpPresentationFeedback) error { return nil }

type presentationEvents struct{ b *Backend }

func (e presentationEvents) ClockID(_ *cpt.WpPresentation, id uint32) error {
	e.b.monotonic = id == unix.CLOCK_MONOTONIC
	return nil
}

type hostDeadline struct{ o *Output }

func (d hostDeadline) Lead(_ *clcd.LysCommitDeadlineV1, nsec uint32) error {
	d.o.host.lead = time.Duration(nsec)
	return nil
}
