package compositor

import (
	"errors"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/intconv"

	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/output"
	slcd "github.com/stubbedev/lys/wm/internal/protocol/server/lyscommitdeadline"
	sw "github.com/stubbedev/lys/wm/internal/protocol/server/wayland"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/internal/surface"
	"github.com/stubbedev/lys/wm/internal/wire"
)

const (
	commitDeadlineVersion = 1
	commitLeadStep        = 250 * time.Microsecond
)

type commitDeadline struct {
	res    *slcd.LysCommitDeadlineV1
	s      *surface.Surface
	hooks  *surface.Hooks
	lead   time.Duration
	sent   bool
	active bool
}

func (d *commitDeadline) committed(*surface.Update) error {
	d.active = true
	return nil
}

func (*commitDeadline) Destroy(*slcd.LysCommitDeadlineV1) error { return nil }

func (c *Compositor) addCommitDeadline(d *server.Display) error {
	_, err := d.AddGlobal(slcd.LysCommitDeadlineManagerV1Interface, commitDeadlineVersion, func(cl *server.Client, id wire.ObjectID, version uint32) error {
		_, err := slcd.NewLysCommitDeadlineManagerV1(cl, id, version, commitDeadlineManager{c})
		return err
	})
	return err
}

type commitDeadlineManager struct {
	c *Compositor
}

func (commitDeadlineManager) Destroy(*slcd.LysCommitDeadlineManagerV1) error { return nil }

func (m commitDeadlineManager) GetDeadline(_ *slcd.LysCommitDeadlineManagerV1, res *slcd.LysCommitDeadlineV1, wl *sw.WlSurface) (slcd.LysCommitDeadlineV1Handler, error) {
	s, err := surface.From(wl)
	if err != nil {
		return nil, err
	}
	d := &commitDeadline{res: res, s: s, active: true}
	d.hooks = &surface.Hooks{Commit: d.committed}
	s.AddHooks(d.hooks)
	m.c.commitDeadlines = append(m.c.commitDeadlines, d)
	drop := func() error {
		if slices.Contains(m.c.commitDeadlines, d) {
			s.RemoveHooks(d.hooks)
		}
		m.c.commitDeadlines = slices.DeleteFunc(m.c.commitDeadlines, func(o *commitDeadline) bool { return o == d })
		return nil
	}
	server.OnDestroy(res, drop)
	server.OnDestroy(wl, drop)
	return d, nil
}

func latchLead(b backend.Output) time.Duration {
	l, ok := b.(backend.Latching)
	if !ok {
		return 0
	}
	return (l.LatchLead() + commitLeadStep - 1) / commitLeadStep * commitLeadStep
}

func (c *Compositor) sendCommitDeadlines(o *output.Output, b backend.Output) error {
	if len(c.commitDeadlines) == 0 {
		return nil
	}
	lead := latchLead(b)
	var errs error
	for _, d := range c.commitDeadlines {
		if !d.active || !slices.Contains(c.shown[o], d.s) || !c.presentsOn(d.s, o) {
			continue
		}
		d.active = false
		if d.sent && d.lead == lead {
			continue
		}
		d.lead, d.sent = lead, true
		errs = errors.Join(errs, d.res.SendLead(intconv.Clamp[uint32](lead.Nanoseconds())))
	}
	return errs
}
