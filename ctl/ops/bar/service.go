package bar

import (
	"context"
	"iter"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/latest"
	"github.com/stubbedev/lys/desktop/identity"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/baripc"
)

// bars is what the operations need of the shell's bars. The output "" is
// every one, and the focused one to Focus and ToggleDashboard.
type bars interface {
	Outputs(context.Context) ([]baripc.Output, error)
	Show(ctx context.Context, output string) error
	Hide(ctx context.Context, output string) error
	Toggle(ctx context.Context, output string) error
	Reveal(ctx context.Context, output string) error
	Focus(ctx context.Context, output string) error
	ToggleDashboard(ctx context.Context, output string) error
	// Follow is the outputs now and after each change, until ctx ends.
	Follow(context.Context) iter.Seq2[[]baripc.Output, error]
}

func onBar1(c *dial.Connections) op.Service[bars] {
	return dial.Session(c, dial.Identity{Name: locale.Key("bar-service"), Provider: identity.Name},
		func(conn *dbus.Conn) bars { return service{baripc.NewClient(conn)} })
}

// service is the bars over Bar1.
type service struct{ *baripc.Client }

func (s service) Follow(ctx context.Context) iter.Seq2[[]baripc.Output, error] {
	return latest.Of(ctx, s.Client.Follow)
}
