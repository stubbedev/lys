package bar

import (
	"context"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

// launcherAgents are the sessions of the agents that the launcher lists and
// begins, nil for somebody who never used them.
func launcherAgents(ctx ModuleContext, home string, token tokenMinter) *search.AgentDeps {
	if ctx.Agents == nil || !ctx.Agents.Board().Used {
		return nil
	}
	return &search.AgentDeps{
		Board: ctx.Agents.Board, Starter: ctx.AgentsStarter, Windows: agentWindows{window: ctx.AgentsWindow, token: token}, Home: home,
	}
}

// agentWindows has a session come to the front in Agents.
type agentWindows struct {
	window agentsWindow
	token  tokenMinter
}

// ShowSession implements search.AgentWindows.
func (w agentWindows) ShowSession(ctx context.Context, id agentsapi.SessionID) error {
	token, err := w.token(ctx)
	if err != nil {
		return err
	}
	return w.window.Open(ctx, id, token)
}
