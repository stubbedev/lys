package seat

import (
	"errors"
	"time"

	"github.com/stubbedev/lys/wm/internal/backend"
	srp "github.com/stubbedev/lys/wm/internal/protocol/server/relativepointer"
	sw "github.com/stubbedev/lys/wm/internal/protocol/server/wayland"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/internal/wire"
)

const relativePointerVersion = 1

func (s *Seat) bindRelativePointer(c *server.Client, id wire.ObjectID, version uint32) error {
	_, err := srp.NewZwpRelativePointerManagerV1(c, id, version, relativePointers{s, c})
	return err
}

type relativePointers struct {
	s *Seat
	c *server.Client
}

func (relativePointers) Destroy(*srp.ZwpRelativePointerManagerV1) error { return nil }

func (m relativePointers) GetRelativePointer(_ *srp.ZwpRelativePointerManagerV1, res *srp.ZwpRelativePointerV1, _ *sw.WlPointer) (srp.ZwpRelativePointerV1Handler, error) {
	r := m.s.resources(m.c)
	track(m.s, r, &r.relatives, res)
	return relativePointer{}, nil
}

type relativePointer struct{}

func (relativePointer) Destroy(*srp.ZwpRelativePointerV1) error { return nil }

func (s *Seat) RelativeMotion(e backend.PointerMotion) error {
	_, r := s.resourcesAt(s.pointer.focus)
	if r == nil {
		return nil
	}
	hi, lo := wire.Halves(uint64(max(e.Time, 0) / time.Microsecond))
	var errs error
	for _, rel := range r.relatives {
		errs = errors.Join(errs, rel.SendRelativeMotion(hi, lo,
			wire.FixedFromFloat(e.DX), wire.FixedFromFloat(e.DY), wire.FixedFromFloat(e.UnaccelDX), wire.FixedFromFloat(e.UnaccelDY)))
	}
	return errs
}
