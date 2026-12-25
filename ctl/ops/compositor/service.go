package compositor

import (
	"context"
	"errors"
	"iter"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/action"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

// compositor is what the operations need of lys-wm.
type compositor interface {
	// Dispatch runs actions that name no window.
	action.Runner
	action.WindowLister
	// Perform runs actions as somebody wrote them, on any window.
	Perform(ctx context.Context, actions []string) error
	Version(context.Context) (int, error)
	Binary(context.Context) (string, error)
	ConfigProblems(context.Context) (wmipc.ConfigProblems, error)
	Reload(context.Context) (wmipc.ConfigProblems, error)
	ReducedMotion(context.Context) (bool, error)
	Submap(context.Context) (string, error)
	Overview(context.Context) (bool, error)
	CastTarget(context.Context) (wmipc.CastTarget, error)
	BindDetails(context.Context) ([]wmipc.BindDetails, error)
	Layers(context.Context) ([]wmipc.Layer, error)
	Upgrade(context.Context, wmipc.UpgradeParams) (wmipc.UpgradeResult, error)
	// Changes yields the events of the kinds given, or of every kind, from
	// now on. State yields those that build the state of now before them.
	Changes(context.Context, []wmipc.EventKind) iter.Seq2[wmipc.Event, error]
	State(context.Context, []wmipc.EventKind) iter.Seq2[wmipc.Event, error]
}

func onSocket() op.Service[compositor] {
	return dial.Compositor(func(c *wmclient.Client) compositor { return service{c} })
}

// service is lys-wm over its socket.
type service struct{ *wmclient.Client }

func (s service) Perform(ctx context.Context, actions []string) error {
	return s.Dispatch(ctx, actions...)
}

func (s service) Changes(ctx context.Context, kinds []wmipc.EventKind) iter.Seq2[wmipc.Event, error] {
	return events(func() (*wmclient.Stream, error) { return s.Watch(ctx, kinds...) })
}

func (s service) State(ctx context.Context, kinds []wmipc.EventKind) iter.Seq2[wmipc.Event, error] {
	return events(func() (*wmclient.Stream, error) { return s.WatchSnapshot(ctx, kinds...) })
}

func events(open func() (*wmclient.Stream, error)) iter.Seq2[wmipc.Event, error] {
	return func(yield func(wmipc.Event, error) bool) {
		stream, err := open()
		if err != nil {
			yield(nil, err)
			return
		}
		for {
			event, err := stream.Next()
			if err != nil {
				yield(nil, errors.Join(err, stream.Close()))
				return
			}
			if !yield(event, nil) {
				_ = stream.Close()
				return
			}
		}
	}
}
