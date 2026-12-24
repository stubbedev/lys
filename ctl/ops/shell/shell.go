// Package shell is the operations on lys-shell itself: whether it runs, and
// starting and stopping it.
package shell

import (
	"context"
	"errors"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/dbusx"
)

// startTimeout bounds a start: the bus answers it only once the shell serves
// its interfaces.
const startTimeout = time.Minute

// Noun is `lysctl shell`.
func Noun(c *dial.Connections) op.Noun { return noun(onShell1(c)) }

func noun(on op.Service[shell]) op.Noun {
	return op.Noun{
		Name:    "shell",
		Area:    op.Shell,
		Summary: locale.Key("shell-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{status(on), start(on), stop(on), restart(on), inspect(on)}
		},
	}
}

// State is how far the session's shell is.
type State string

const (
	// Stopped is a session without a shell.
	Stopped State = "stopped"
	// Starting is a shell that does not show everything yet.
	Starting State = "starting"
	Running  State = "running"
)

// Status is what the shell is doing.
type Status struct {
	State State `json:"state"`
}

func (s Status) view() op.Document {
	state := op.Text(s.State)
	if s.State != Running {
		state = state.In(op.Muted)
	}
	return op.Answer(state)
}

func statusOf(ctx context.Context, s shell) (Status, error) {
	running, err := s.Running(ctx)
	if err != nil {
		return Status{}, err
	}
	if !running {
		return Status{State: Stopped}, nil
	}
	started, err := s.Started(ctx)
	switch {
	case errors.Is(err, dbusx.ErrNotRunning):
		return Status{State: Starting}, nil
	case err != nil:
		return Status{}, err
	case !started:
		return Status{State: Starting}, nil
	}
	return Status{State: Running}, nil
}

func status(on op.Service[shell]) op.Operation {
	return op.New(on, op.Spec[shell, op.None, Status]{
		Verb: "status", Effect: op.Read,
		Summary: locale.Key("shell-status"),
		Help:    locale.Say("shell-status-help", locale.Str("stopped", string(Stopped)), locale.Str("starting", string(Starting)), locale.Str("running", string(Running))),
		Run:     func(ctx context.Context, s shell, _ op.None) (Status, error) { return statusOf(ctx, s) },
		View:    Status.view,
	})
}

// failed is a start that did not work. That the bus found no shell to start
// says nothing about one that is not running.
func failed(err error) error {
	if err == nil {
		return nil
	}
	return &op.Error{Kind: op.Failed, Err: err}
}

func start(on op.Service[shell]) op.Operation {
	return op.New(on, op.Spec[shell, op.None, op.None]{
		Verb: "start", Effect: op.Write, Timeout: startTimeout,
		Summary: locale.Key("shell-start"),
		Help:    locale.Key("shell-start-help"),
		Run: func(ctx context.Context, s shell, _ op.None) (op.None, error) {
			return op.None{}, failed(s.Start(ctx))
		},
		View: op.Done,
	})
}

func stop(on op.Service[shell]) op.Operation {
	return op.New(on, op.Spec[shell, op.None, op.None]{
		Verb: "stop", Effect: op.Write,
		Summary: locale.Key("shell-stop"),
		Help:    locale.Key("shell-stop-help"),
		Run:     func(ctx context.Context, s shell, _ op.None) (op.None, error) { return op.None{}, s.Stop(ctx) },
		View:    op.Done,
	})
}

func restart(on op.Service[shell]) op.Operation {
	return op.New(on, op.Spec[shell, op.None, op.None]{
		Verb: "restart", Effect: op.Write, Timeout: startTimeout,
		Summary: locale.Key("shell-restart"),
		Help:    locale.Key("shell-restart-help"),
		Run: func(ctx context.Context, s shell, _ op.None) (op.None, error) {
			return op.None{}, failed(s.Restart(ctx))
		},
		View: op.Done,
	})
}

func inspect(on op.Service[shell]) op.Operation {
	return op.New(on, op.Spec[shell, op.None, op.None]{
		Verb: "inspect", Effect: op.Write,
		Summary: locale.Key("shell-inspect"),
		Help:    locale.Key("shell-inspect-help"),
		Run:     func(ctx context.Context, s shell, _ op.None) (op.None, error) { return op.None{}, s.Inspect(ctx) },
		View:    op.Done,
	})
}
