package agent

import (
	"context"
	"errors"
	"io"
	"iter"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/agentsock"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/distinct"
	"github.com/stubbedev/lys/lib/xdg"
)

// sessions is what the operations need of the agents (agentsapi.Service).
type sessions interface {
	agentsapi.Watching
	Workspaces(ctx context.Context, req agentsapi.None) ([]agentsapi.Workspace, error)
	Sessions(ctx context.Context, req agentsapi.ListSessions) ([]agentsapi.Session, error)
	FindSession(ctx context.Context, req agentsapi.FindSession) (agentsapi.Session, error)
	Messages(ctx context.Context, req agentsapi.ListMessages) ([]agentsapi.Message, error)
	ChangeSession(ctx context.Context, req agentsapi.ChangeSession) (agentsapi.Session, error)
	Cancel(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.Waiting, error)
	DeletedSessions(ctx context.Context, req agentsapi.None) ([]agentsapi.DeletedSession, error)
	RestoreSession(ctx context.Context, id agentsapi.SessionID) (agentsapi.Session, error)
	DeleteSession(ctx context.Context, id agentsapi.SessionID) (agentsapi.None, error)
	Models(ctx context.Context, req agentsapi.None) ([]agentsapi.Model, error)
}

// onAgents is the service as what an operation needs of it.
func onAgents[S any](as func(*agentsock.Client) S) op.Service[S] {
	return op.Service[S]{
		Name: locale.Key("agent-service"), Provider: agentsapi.Program, Kind: kindOf,
		Dial: func(context.Context) (S, error) {
			path, err := agentsock.SocketPath(xdg.OS)
			if err != nil {
				var none S
				return none, err
			}
			return as(agentsock.NewClient(path)), nil
		},
	}
}

func kindOf(err error) op.Kind {
	switch {
	case errors.Is(err, agentsock.ErrNotRunning), errors.Is(err, io.ErrUnexpectedEOF):
		return op.NotRunning
	case errors.Is(err, agentsapi.ErrVersion):
		return op.OtherVersion
	}
	return op.Failed
}

// follow is the sessions, now and whenever they are others, until ctx ends.
func follow(ctx context.Context, on sessions) iter.Seq2[[]Session, error] {
	return distinct.Read(ctx, func(ctx context.Context) (<-chan struct{}, func() error, error) {
		ticks, stop := agentsapi.Ticks(ctx, func(ctx context.Context, tick func()) error {
			return agentsapi.TickFor(ctx, on, tick, changesTheList)
		})
		return ticks, stop, nil
	}, func(ctx context.Context) ([]Session, error) {
		projects, err := on.Workspaces(ctx, agentsapi.None{})
		if err != nil {
			return nil, err
		}
		return listed(ctx, on, projects, "", 0)
	})
}

func changesTheList(w agentsapi.What) bool {
	switch w.(type) {
	case agentsapi.SessionChanged, agentsapi.SessionDeleted, agentsapi.WorkspaceChanged:
		return true
	}
	return false
}
