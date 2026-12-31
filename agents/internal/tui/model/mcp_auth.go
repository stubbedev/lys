package model

import (
	tea "charm.land/bubbletea/v2"

	"github.com/stubbedev/lys/agents/internal/tui/util"
	"github.com/stubbedev/lys/agents/internal/tui/workspace"
)

func (m *UI) loadMCPStates() tea.Msg { return mcpStatesMsg(m.com.Workspace) }

func mcpStatesMsg(ws workspace.Workspace) tea.Msg {
	states, err := ws.MCPGetStates()
	if err != nil {
		return util.NewErrorMsg(err)
	}
	return mcpStateChangedMsg{states: states}
}
