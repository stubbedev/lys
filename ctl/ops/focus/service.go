package focus

import (
	"context"
	"iter"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/latest"
	"github.com/stubbedev/lys/desktop/identity"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/focusipc"
)

// sessions is what the operations need of the Focus sessions.
type sessions interface {
	Now() time.Time
	Session(context.Context) (focusipc.Session, error)
	// Follow is the session now and after each change, until ctx ends.
	Follow(context.Context) iter.Seq2[focusipc.Session, error]
	// Profiles is the names of the profiles, the one a session starts with
	// unless told first.
	Profiles(context.Context) ([]string, error)
	// Start starts a session of profile, "" for the first one.
	Start(ctx context.Context, profile string, ends time.Time) error
	// End is dbusx.ErrNotFound when no session runs.
	End(context.Context) error
}

func onFocus1(c *dial.Connections) op.Service[sessions] {
	return dial.Session(c, dial.Identity{Name: locale.Key("focus-service"), Provider: identity.Name},
		func(conn *dbus.Conn) sessions { return service{focusipc.NewClient(conn)} })
}

// service is the Focus sessions over Focus1.
type service struct{ *focusipc.Client }

func (service) Now() time.Time { return time.Now() }

func (s service) Follow(ctx context.Context) iter.Seq2[focusipc.Session, error] {
	return latest.Of(ctx, s.Client.Follow)
}
