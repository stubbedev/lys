package search

import (
	"cmp"
	"context"
	"log"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/launchermatch"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/agents"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// AgentService begins and stops sessions; an agentsock.Client does.
type AgentService interface {
	Workspaces(ctx context.Context, req agentsapi.None) ([]agentsapi.Workspace, error)
	CreateSession(ctx context.Context, req agentsapi.NewSession) (agentsapi.Session, error)
	Prompt(ctx context.Context, req agentsapi.Prompt) (agentsapi.Accepted, error)
	Cancel(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.Waiting, error)
}

// AgentWindows shows a session in Agents.
type AgentWindows interface {
	ShowSession(ctx context.Context, id agentsapi.SessionID) error
}

// AgentDeps are what the sessions of the agents are listed, begun and shown with.
type AgentDeps struct {
	// Board is what goes on now, with no session while the service does not run.
	Board   func() agents.Board
	Service AgentService
	Windows AgentWindows
	Home    string
}

// agentWord starts a session: `agent water the plants`.
const agentWord = "agent "

var iconAgent launcher.Icon = launcher.IconName(symbolic.Bot)

// AgentAnswer answers words with asking an agent for what they say.
type AgentAnswer struct {
	agents AgentDeps
	// word is what starts a request, "" where every text is one.
	word string
}

// NewAgentAnswer answers `agent …`.
func NewAgentAnswer(d AgentDeps) *AgentAnswer { return &AgentAnswer{agents: d, word: agentWord} }

// Spec implements Provider.
func (*AgentAnswer) Spec() Spec { return Spec{Section: SectionAnswer} }

func (a *AgentAnswer) prefixes() []string { return []string{strings.TrimSpace(a.word)} }

// agentRequest is what an agent is asked, an answer's data.
type agentRequest string

// Answer implements Answerer.
func (a *AgentAnswer) Answer(query string) []Entry {
	text, ok := typedArg(query, a.word)
	if !ok || text == "" {
		return nil
	}
	return []Entry{{ID: "agent-ask", Title: shelllocale.T("launcher-agent-ask"), Subtitle: text, Icon: iconAgent, Data: agentRequest(text)}}
}

// Actions implements Provider: a project is chosen for it next.
func (a *AgentAnswer) Actions(e Entry) []Action {
	text, ok := e.Data.(agentRequest)
	if !ok {
		return nil
	}
	return []Action{{Title: shelllocale.T("launcher-agent-choose"), Icon: symbolic.Folder, Run: func(context.Context) Outcome {
		return Push{Level: &Level{
			Title: string(text), Placeholder: shelllocale.T("launcher-agent-project-placeholder"),
			Providers: []Provider{&agentProjects{agents: a.agents, text: string(text)}},
		}}
	}}}
}

// agentProjects are the projects to begin a session in, the one opened last first.
type agentProjects struct {
	agents AgentDeps
	text   string
}

// Spec implements Provider.
func (*agentProjects) Spec() Spec { return Spec{Section: SectionNone} }

// Load implements Loader.
func (p *agentProjects) Load(ctx context.Context, publish func([]Entry)) {
	projects, err := p.agents.Service.Workspaces(ctx, agentsapi.None{})
	if err != nil {
		log.Printf("launcher: agents: %v", err)
		publish([]Entry{{ID: "agent-failed", Title: shelllocale.T("launcher-agent-failed")}})
		return
	}
	slices.SortStableFunc(projects, func(a, b agentsapi.Workspace) int { return cmp.Compare(b.Opened.UnixNano(), a.Opened.UnixNano()) })
	entries := make([]Entry, len(projects))
	for i, w := range projects {
		entries[i] = Entry{
			ID: string(w.ID), Title: filepath.Base(w.Root), Subtitle: xdg.CollapseHome(filepath.Dir(w.Root), p.agents.Home), SubtitleFit: launchermatch.FitFolder,
			Icon: iconFolder, Order: i, Data: w,
		}
	}
	publish(entries)
}

// Actions implements Provider: the session begins and comes to the front.
func (p *agentProjects) Actions(e Entry) []Action {
	w, ok := e.Data.(agentsapi.Workspace)
	if !ok {
		return nil
	}
	return []Action{{Title: shelllocale.T("launcher-agent-begin"), Icon: symbolic.Bot, Run: func(ctx context.Context) Outcome {
		if err := p.begin(ctx, w.ID); err != nil {
			return Failed{Summary: shelllocale.T("launcher-agent-not-begun"), Err: err}
		}
		return Close{}
	}}}
}

func (p *agentProjects) begin(ctx context.Context, in agentsapi.WorkspaceID) error {
	s, err := p.agents.Service.CreateSession(ctx, agentsapi.NewSession{Workspace: in})
	if err != nil {
		return err
	}
	if _, err := p.agents.Service.Prompt(ctx, agentsapi.Prompt{Session: s.ID, Text: p.text}); err != nil {
		return err
	}
	return p.agents.Windows.ShowSession(ctx, s.ID)
}

// Agents lists the sessions of the agents from two typed letters, those that wait
// for the user first, and Ask an Agent to begin one.
type Agents struct{ agents AgentDeps }

// NewAgents lists the sessions.
func NewAgents(d AgentDeps) *Agents { return &Agents{agents: d} }

// Spec implements Provider.
func (*Agents) Spec() Spec { return Spec{Section: SectionAgents, MinQuery: 2} }

// agentCommand is the Ask an Agent row's data.
type agentCommand struct{}

// Load implements Loader.
func (l *Agents) Load(_ context.Context, publish func([]Entry)) {
	keywords := shelllocale.T("launcher-agent-keywords")
	entries := []Entry{{ID: "agent-new", Learn: "agent-new", Title: shelllocale.T("launcher-agent-ask"), Keywords: keywords, Icon: iconAgent, Data: agentCommand{}}}
	board := l.agents.Board()
	for _, s := range slices.Concat(board.Waiting, board.Working, board.Recent) {
		e := Entry{ID: "agent:" + string(s.ID), Learn: "agent:" + string(s.ID), Title: s.Title, Subtitle: s.Project, Keywords: keywords, Icon: iconAgent, Order: len(entries), Data: s}
		switch s.State {
		case agentsapi.StateWaits:
			e.Subtitle = i18n.Detail(shelllocale.T("dropdown-agents-waiting"), s.Project)
		case agentsapi.StateWorks:
			e.Subtitle = i18n.Detail(shelllocale.T("dropdown-agents-working"), s.Project)
		case agentsapi.StateFailed:
			e.Alert = shelllocale.T("agents-failed")
		case agentsapi.StateIdle:
		}
		entries = append(entries, e)
	}
	publish(entries)
}

// Actions implements Provider.
func (l *Agents) Actions(e Entry) []Action {
	switch d := e.Data.(type) {
	case agentCommand:
		return []Action{{Title: shelllocale.T("launcher-agent-ask"), Icon: symbolic.Bot, Run: func(context.Context) Outcome {
			return Push{Level: &Level{
				Title: shelllocale.T("launcher-agent-ask"), Placeholder: shelllocale.T("launcher-agent-placeholder"),
				Providers: []Provider{&AgentAnswer{agents: l.agents}},
			}}
		}}}
	case agents.Session:
		return l.sessionActions(d)
	}
	return nil
}

func (l *Agents) sessionActions(s agents.Session) []Action {
	actions := []Action{{Title: shelllocale.T("launcher-agent-open"), Icon: symbolic.Bot, Run: func(ctx context.Context) Outcome {
		if err := l.agents.Windows.ShowSession(ctx, s.ID); err != nil {
			return failed(s.Title, err)
		}
		return Close{}
	}}}
	if s.State == agentsapi.StateWorks || s.State == agentsapi.StateWaits {
		actions = append(actions, Action{Title: shelllocale.T("launcher-agent-stop"), Icon: symbolic.Square, Run: func(ctx context.Context) Outcome { return l.stop(ctx, s) }})
	}
	return actions
}

// stop ends what s does. The words of the prompts that waited there, which the
// service drops, are copied for the user to send again.
func (l *Agents) stop(ctx context.Context, s agents.Session) Outcome {
	waited, err := l.agents.Service.Cancel(ctx, s.ID)
	if err != nil {
		return Failed{Summary: shelllocale.T("launcher-agent-not-stopped", i18n.Str("session", s.Title)), Err: err}
	}
	if back := desk.WrittenAgain(waited); back.Text != "" {
		return Copy{Text: back.Text}
	}
	return Reload{}
}
