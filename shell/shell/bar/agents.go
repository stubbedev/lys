package bar

import (
	"context"
	"errors"
	"log"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/agentsapp"
	"github.com/stubbedev/lys/agents/agentsock"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/jinja"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logutil"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/agents"
	"github.com/stubbedev/lys/ui/widget"
)

// agentsWindow is the window of Agents.
type agentsWindow interface {
	Open(ctx context.Context, id agentsapi.SessionID, token string) error
	Begin(ctx context.Context, token string) error
}

// agentsApp asks the window of Agents, which that starts.
type agentsApp struct{ remote dbusx.Remote }

func (a agentsApp) Open(ctx context.Context, id agentsapi.SessionID, token string) error {
	return a.remote.Tell(ctx, "Open", string(id), token)
}

func (a agentsApp) Begin(ctx context.Context, token string) error {
	return a.remote.Tell(ctx, "Begin", token)
}

// startAgents follows the sessions of the agents while their service runs on the
// session bus conn, none without one.
func startAgents(ctx *ModuleContext, conn *dbus.Conn) func() {
	if conn == nil {
		return func() {}
	}
	path, err := agentsock.SocketPath(xdg.OS)
	if err != nil {
		log.Printf("agents: %v", err)
		return func() {}
	}
	home, _ := xdg.OS.Home()
	client, failed := agentsock.NewClient(path), logutil.Logged("agents")
	ctx.Agents = agents.Follow(agents.Deps{
		Service: client, Runs: agents.UnitRuns(conn, failed), Used: agents.EverUsed(xdg.OS, failed), Failed: failed, Home: home,
	})
	ctx.AgentsStarter = client
	ctx.AgentsWindow = agentsApp{dbusx.NewRemote(conn, agentsapp.Address)}
	return ctx.Agents.Close
}

var errAgentsNoService = errors.New("agents: requires lys-agentd, which needs the session bus")

const (
	// agentsWaitingClass is on the module while a session waits for the user, and
	// agentsIdleClass while nothing goes on.
	agentsWaitingClass = "agents-waiting"
	agentsIdleClass    = "agents-idle"
)

// agentsModule says how many sessions of the agents work, or wait for the user.
type agentsModule struct {
	ctx    ModuleContext
	btn    *barButton
	chrome moduleChrome
	board  agents.Board
}

func newAgents(ctx ModuleContext) (Module, error) {
	if ctx.Agents == nil {
		return nil, errAgentsNoService
	}
	m := &agentsModule{ctx: ctx}
	m.btn = newBarButton(ctx, barview.Icon(ctx.Config.AgentsModule.Icon()), "")
	changes, stop := ctx.Agents.Changes()
	m.render()
	follow(ctx, changes, stop, func(struct{}) { m.render() })
	return m, nil
}

func (m *agentsModule) render() {
	m.board = m.ctx.Agents.Board()
	m.btn.SetLabel(jinja.RenderOr(m.ctx.Config.AgentsModule.Format, barview.AgentsVars(len(m.board.Waiting), len(m.board.Working))))
	m.btn.SetDescription(agentsSummary(m.board))
	m.showChrome()
}

// agentsSummary is what goes on in b, in words.
func agentsSummary(b agents.Board) string {
	part := func(name string, sessions []agents.Session) string {
		if len(sessions) == 0 {
			return ""
		}
		return shelllocale.T(name, i18n.Int("count", int64(len(sessions))))
	}
	if len(b.Waiting)+len(b.Working) == 0 {
		return shelllocale.T("agents-idle")
	}
	return i18n.Unisolated(i18n.Detail(part("agents-waiting", b.Waiting), part("agents-working", b.Working)))
}

// showChrome hides the module from somebody who never used the agents.
func (m *agentsModule) showChrome() {
	if m.chrome == nil {
		return
	}
	setClass(m.chrome, agentsWaitingClass, len(m.board.Waiting) > 0)
	setClass(m.chrome, agentsIdleClass, len(m.board.Waiting)+len(m.board.Working) == 0)
	m.chrome.SetVisible(m.board.Used)
}

func (m *agentsModule) setChrome(c moduleChrome) {
	m.chrome = c
	m.showChrome()
}

func (m *agentsModule) Root() widget.Widget { return m.btn }

func (m *agentsModule) button() *barButton { return m.btn }
