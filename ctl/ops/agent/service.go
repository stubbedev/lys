package agent

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/agentsock"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/xdg"
)

// sessions is what the operations need of the agents (agentsapi.Service).
type sessions interface {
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

func onAgents() op.Service[sessions] {
	return op.Service[sessions]{
		Name: locale.Key("agent-service"), Provider: agentsapi.Program, Kind: kindOf,
		Dial: func(context.Context) (sessions, error) {
			path, err := agentsock.SocketPath(xdg.OS)
			if err != nil {
				return nil, err
			}
			return agentsock.NewClient(path), nil
		},
	}
}

func kindOf(err error) op.Kind {
	switch {
	case errors.Is(err, agentsock.ErrNotRunning):
		return op.NotRunning
	case errors.Is(err, agentsapi.ErrVersion):
		return op.OtherVersion
	}
	return op.Failed
}
