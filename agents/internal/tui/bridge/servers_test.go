package bridge

import (
	"reflect"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stubbedev/lys/agents/agentsapi"
	mcptools "github.com/stubbedev/lys/agents/internal/tui/agent/tools/mcp"
	"github.com/stubbedev/lys/agents/internal/tui/pubsub"
)

func TestPromptsAreListedAgainOnlyWhenTheyChanged(t *testing.T) {
	w, service := over(t)
	var told []mcptools.EventType
	w.mu.Lock()
	w.viewed = asking
	w.send = func(msg tea.Msg) {
		if e, ok := msg.(pubsub.Event[mcptools.Event]); ok {
			told = append(told, e.Payload.Type)
		}
	}
	w.mu.Unlock()
	const stands, lists = mcptools.EventStateChanged, mcptools.EventPromptsListChanged
	for _, step := range []struct {
		state   agentsapi.ServerState
		prompts int
		want    mcptools.EventType
	}{
		{agentsapi.ServerIdle, 0, lists},
		{agentsapi.ServerStarting, 0, stands},
		{agentsapi.ServerFailed, 0, stands},
		{agentsapi.ServerStarting, 0, stands},
		{agentsapi.ServerFailed, 0, stands},
		{agentsapi.ServerReady, 2, lists},
		{agentsapi.ServerReady, 2, stands},
	} {
		told = nil
		service.Inspected.Contexts = []agentsapi.ContextServer{{Name: "web", State: step.state, Prompts: step.prompts}}
		w.tellServers(t.Context(), asking)
		if !reflect.DeepEqual(told, []mcptools.EventType{step.want}) {
			t.Errorf("%s with %d prompts is told as %v, not %v", step.state, step.prompts, told, step.want)
		}
	}
}
