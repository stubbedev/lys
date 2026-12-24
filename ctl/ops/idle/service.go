package idle

import (
	"context"
	"iter"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/latest"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/idleinhibitipc"
)

// inhibition is what the operations need of the idle inhibition.
type inhibition interface {
	Now() time.Time
	Status(context.Context) (idleinhibitipc.Status, error)
	// Follow is the status now and after each change, until ctx ends.
	Follow(context.Context) iter.Seq2[idleinhibitipc.Status, error]
	Enable(context.Context, inhibitduration.Duration) error
	Disable(context.Context) error
	SetDuration(context.Context, inhibitduration.Duration) error
}

func onIdleInhibit1(c *dial.Connections) op.Service[inhibition] {
	return dial.Session(c, dial.Identity{Name: locale.Key("idle-service"), Provider: identity.Name},
		func(conn *dbus.Conn) inhibition { return service{idleinhibitipc.NewClient(conn)} })
}

// service is the idle inhibition over IdleInhibit1.
type service struct{ *idleinhibitipc.Client }

func (service) Now() time.Time { return time.Now() }

func (s service) Follow(ctx context.Context) iter.Seq2[idleinhibitipc.Status, error] {
	return latest.Of(ctx, s.Client.Follow)
}
