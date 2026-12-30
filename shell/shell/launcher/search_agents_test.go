package launcher

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/agents"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

func TestThePanelFindsSessionsOfTheAgents(t *testing.T) {
	useBundledIcons(t)
	h := newPanelHarness(t)
	h.s.d.Sheet = apptheme.New(h.cfg).Sheet
	h.cfg.Launcher.Search.Providers = []config.LauncherSearchProvider{config.SearchAgents}
	session := func(title, project string, state agentsapi.State) agents.Session {
		return agents.Session{ID: agentsapi.SessionID(title), Title: title, State: state, Project: project}
	}
	board := agents.Board{
		Used: true, Runs: true,
		Waiting: []agents.Session{session("Water the beds only when it is dry", "garden", agentsapi.StateWaits)},
		Working: []agents.Session{session("Draw the path to the shed", "garden", agentsapi.StateWorks)},
		Recent:  []agents.Session{session("Count the posts of the fence", "garden", agentsapi.StateIdle), session("Sort the seeds by month", "garden", agentsapi.StateFailed)},
	}
	deps := h.s.d.Search
	h.s.d.Search = func() search.Deps {
		d := deps()
		d.Now = time.Now
		d.Agents = &search.AgentDeps{Board: func() agents.Board { return board }, Home: "/home/x"}
		return d
	}
	p, _ := h.openPanel()
	data := make([]byte, render.Stride(renderW)*renderH)
	h.typed(p, "garden")
	h.waitTitles(p, "Water the beds only when it is dry", "Draw the path to the shed", "Count the posts of the fence", "Sort the seeds by month")
	paintPanel(p, data)
	savePanel(t, data, "agents")
}
