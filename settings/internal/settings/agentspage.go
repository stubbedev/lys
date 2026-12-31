package settings

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"path/filepath"
	"slices"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/agentsock"
	"github.com/stubbedev/lys/agents/models"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/backoff"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const agentsPageID = "agents"

// agentsControl is what the page asks of lys-agentd.
type agentsControl interface {
	Workspaces(ctx context.Context, req agentsapi.None) ([]agentsapi.Workspace, error)
	TrustWorkspace(ctx context.Context, req agentsapi.TrustWorkspace) (agentsapi.Workspace, error)
	Allowances(ctx context.Context, id agentsapi.WorkspaceID) ([]agentsapi.Allowance, error)
	WithdrawAllowance(ctx context.Context, req agentsapi.WithdrawAllowance) (agentsapi.None, error)
	ServerTools(ctx context.Context, server string) ([]agentsapi.ServerTool, error)
	Changes(ctx context.Context) (ticks <-chan struct{}, stop func() error, err error)
	Close() error
}

// agentsConnection is lys-agentd, asked over a connection for each request.
type agentsConnection struct{ *agentsock.Client }

// agentsRetry is how long after lys-agentd was lost it is followed again.
var agentsRetry = backoff.Exponential{Initial: time.Second, Max: 30 * time.Second}

// Changes implements agentsControl.
func (c agentsConnection) Changes(ctx context.Context) (<-chan struct{}, func() error, error) {
	ticks, stop := followTrust(ctx, c)
	return ticks, stop, nil
}

// followTrust ticks when what the user trusts or always allows may have changed,
// first once the agents are followed, until stop.
func followTrust(ctx context.Context, agents agentsapi.Watching) (<-chan struct{}, func() error) {
	return agentsapi.Ticks(ctx, func(ctx context.Context, tick func()) error {
		for lost := 0; ; lost++ {
			err := agentsapi.TickFor(ctx, agents, func() {
				lost = 0
				tick()
			}, func(w agentsapi.What) bool {
				_, ok := w.(agentsapi.WorkspaceChanged)
				return ok
			})
			if ctx.Err() == nil && lost == 0 {
				log.Printf("settings: follow the agents: %v", err)
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(agentsRetry.Delay(lost)):
			}
		}
	})
}

// Close implements agentsControl. No connection outlives its request.
func (agentsConnection) Close() error { return nil }

func openAgents() (agentsControl, error) {
	path, err := agentsock.SocketPath(xdg.OS)
	if err != nil {
		return nil, fmt.Errorf("find the service of the agents: %w", err)
	}
	return agentsConnection{agentsock.NewClient(path)}, nil
}

// maxAnswer is the longest answer that can be chosen, in tokens.
const maxAnswer = 1_000_000

func hasAIProvider(s store) bool {
	return len(s.config(launcherAIPath).Launcher.Search.AI.ProviderIDs()) > 0
}

func agentsPage(*config.Config) pageSpec {
	const (
		searches = "agents.search.provider"
		models   = "settings-section-agents-models"
		projects = "settings-section-agents-projects"
	)
	return pageSpec{
		id: agentsPageID, navKey: "settings-nav-agents", icon: symbolic.Bot,
		header: "settings-page-agents",
		sections: []sectionSpec{
			{
				title: models, when: hasAIProvider, rows: []rowSpec{
					field("agents.model", agentModelRow("settings-agents-model-launcher")),
					field("agents.effort"),
					field("agents.small-model", agentModelRow("settings-agents-model-session")),
					field("agents.small-effort"),
					field("agents.max-output", spin(wholeSpin(0, maxAnswer))),
				},
				links: []pageLink{{launcherAIPageID, "settings-agents-link-providers"}},
			},
			{
				title: models, when: func(s store) bool { return !hasAIProvider(s) },
				links: []pageLink{{launcherAIPageID, "settings-agents-no-provider"}},
			},
			{
				title: "settings-section-agents-ask", rows: []rowSpec{
					field("agents.approvals", warned(string(config.AgentApprovalsNever), "settings-agents-never-ask")),
					field("agents.notifications"),
				},
			},
			{
				title: "settings-section-agents-search", rows: []rowSpec{
					field(searches),
					field("agents.search.url", hinted(func() string { return "https://search.example.org" }), shownWhen(searches, searching(config.AgentSearchProvider.NeedsURL))),
					{
						path: searches, key: "settings-agents-search-key", action: true,
						shownWhen: rowCondition{path: searches, holds: searching(config.AgentSearchProvider.NeedsKey)},
						editor: func(k *kit, s valuePlace, _ config.FieldMeta) control {
							return newSearchKey(k, slotOf[string](s))
						},
					},
				},
			},
			{
				title: "settings-section-agents-extensions", rows: []rowSpec{
					field(config.AgentMCPServersPath, agentServersRow),
					field(config.AgentHooksPath, cardRowFor(agentHookCards)),
					field(config.AgentLanguageServersPath, agentLanguagesRow),
				},
			},
		},
		footer:  func(k *kit) widget.Widget { return newAgentProjects(k).widget() },
		related: linksTo(pageLink{mcpPageID, "settings-agents-link-rules"}),
		panel: []panelSetting{
			{"agents.projects", projects, projects},
			{"agents.allowed", "settings-agents-allowed", projects},
		},
	}
}

// searching holds for a provider that searches the web and has the need.
func searching(needs func(config.AgentSearchProvider) bool) condition {
	return holding(func(p string) bool { return needs(config.AgentSearchProvider(p)) })
}

// agentModelRow chooses among the models of the AI providers; none is the
// message of what no model stands for.
func agentModelRow(none string) rowOpt {
	return withEditor(func(k *kit, s valuePlace, _ config.FieldMeta) control {
		return newChoiceControl(k, slotOf[string](s), closedChoice{
			options: append([]choice{{label: locale.T().Get(none)}}, aiModelChoices(k.store.config(launcherAIPath).Launcher.Search.AI)...), live: true,
		})
	})
}

// aiModelChoices are the models of every provider, each with whose it is.
func aiModelChoices(ai config.LauncherAIConfig) []choice {
	all := models.New(func() models.Settings { return models.Settings{AI: ai} }, nil).List()
	out := make([]choice, len(all))
	for i, m := range all {
		out[i] = choice{value: m.Ref.String(), label: i18n.Detail(m.Ref.Name(), m.Ref.Provider)}
	}
	return out
}

// agentProjects are the projects that the user trusts or always allows
// something in, each a row that opens to what that is.
type agentProjects struct {
	onBox
	k       *kit
	live    followed[agentsControl]
	rows    *widget.ItemGroup
	kept    *widgets.KeptRows[projectShape, agentProject]
	state   *cardState
	outcome *inlineState
	// opened are the projects whose rows are open.
	opened map[agentsapi.WorkspaceID]bool
}

// agentProject is a project with what is always allowed in it.
type agentProject struct {
	agentsapi.Workspace
	allowed []agentsapi.Allowance
}

// projectShape is what a project's row is built of.
type projectShape struct {
	id      agentsapi.WorkspaceID
	root    string
	trusted bool
}

func (a agentProject) shape() projectShape { return projectShape{a.ID, a.Root, a.Trusted} }

// allowanceShape is what an allowance's row is built of.
type allowanceShape struct {
	id   agentsapi.AllowanceID
	says string
}

func shapeOfAllowance(a agentsapi.Allowance) allowanceShape { return allowanceShape{a.ID, a.Says} }

func newAgentProjects(k *kit) *agentProjects {
	p := &agentProjects{k: k, rows: widget.NewItemGroup(), state: k.cardState(), outcome: k.inlineState(), opened: map[agentsapi.WorkspaceID]bool{}}
	p.kept = widgets.NewKeptRows(agentProject.shape, p.projectRow)
	p.root = rootBox{sectionStack(), owned{p}}
	p.root.Append(p.outcome.widget(), false)
	p.root.Append(newSection(k, "settings-section-agents-projects", p.rows), false)
	p.state.Loading(locale.T().Get("settings-agents-reading"))
	p.lay(nil)
	p.open()
	return p
}

func (p *agentProjects) open() {
	p.live.open(p.k, p.k.agents, p.load, func(err error) { p.unread(err, p.open) })
}

func (p *agentProjects) close() { p.live.close() }

func (p *agentProjects) unread(err error, again func()) {
	p.state.Error(locale.T().Get("settings-agents-unread"), err, again)
	p.lay(nil)
}

func (p *agentProjects) load() {
	ask(p.k, &p.live, readAgentProjects, func(projects []agentProject, err error) {
		if err != nil {
			p.unread(err, p.load)
			return
		}
		if len(projects) == 0 {
			p.state.Empty(symbolic.Folder, locale.T().Get("settings-agents-no-projects"))
		} else {
			p.state.Clear()
		}
		p.lay(projects)
	})
}

// readAgentProjects are the projects to list, by their names.
func readAgentProjects(ctx context.Context, service agentsControl) ([]agentProject, error) {
	all, err := service.Workspaces(ctx, agentsapi.None{})
	if err != nil {
		return nil, err
	}
	var out []agentProject
	for _, w := range all {
		allowed, err := service.Allowances(ctx, w.ID)
		if err != nil {
			return nil, fmt.Errorf("what is always allowed in %s: %w", w.Root, err)
		}
		if w.Trusted || len(allowed) > 0 {
			out = append(out, agentProject{w, allowed})
		}
	}
	slices.SortFunc(out, func(a, b agentProject) int {
		return cmp.Or(cmp.Compare(filepath.Base(a.Root), filepath.Base(b.Root)), cmp.Compare(a.Root, b.Root))
	})
	return out, nil
}

func (p *agentProjects) lay(projects []agentProject) {
	p.rows.SetItems(underState(p.state, p.kept.Of(projects))...)
}

func (p *agentProjects) projectRow(of agentProject) widgets.KeptRow[agentProject] {
	t, k := locale.T(), p.k
	name := filepath.Base(of.Root)
	card := widget.NewBox(widget.Column, 0, 0)
	head := k.row(name, k.homePath(of.Root))
	head.SetMedia(k.icon(symbolic.Folder), widget.MediaTile)
	parts := widget.NewBox(widget.Column, 0, 0)
	parts.AddClass("online-account-parts")
	trust, shield := k.keyRow("settings-agents-untrusted"), symbolic.Shield
	if of.Trusted {
		mark := k.icon(symbolic.ShieldCheck, css.Success)
		mark.SetTooltip(t.Get("settings-agents-trusted"))
		head.AddTitleSuffix(mark)
		trust, shield = k.keyRow("settings-agents-trusted"), symbolic.ShieldCheck
		trust.withControl(k.iconTextButton(symbolic.Close, t.Get("settings-agents-distrust"), func() { p.distrust(of) }))
	}
	trust.SetMedia(k.icon(shield), widget.MediaTile)
	allowed := widgets.NewKeptRows(shapeOfAllowance, func(a agentsapi.Allowance) widgets.KeptRow[agentsapi.Allowance] {
		row := k.row(a.Says, t.Get("settings-agents-allowed")).withControl(
			k.iconTextButton(symbolic.RotateCcw, t.Get("settings-agents-ask-again"), func() { p.withdraw(of, a) }))
		row.SetMedia(k.icon(symbolic.Check), widget.MediaTile)
		return widgets.KeptRow[agentsapi.Allowance]{Root: row}
	})
	card.Append(head, false)
	card.Append(parts, false)
	k.rowDisclosure(head, p.opened[of.ID], func(open bool) {
		p.opened[of.ID] = open
		parts.SetVisible(open)
	})
	return widgets.KeptRow[agentProject]{Root: card, Show: func(now agentProject) {
		parts.SetChildren(append([]widget.Widget{trust}, allowed.Of(now.allowed)...)...)
	}}
}

func (p *agentProjects) distrust(of agentProject) {
	p.do(func(ctx context.Context, ctl agentsControl) error {
		_, err := ctl.TrustWorkspace(ctx, agentsapi.TrustWorkspace{Workspace: of.ID})
		return err
	})
}

func (p *agentProjects) withdraw(in agentProject, a agentsapi.Allowance) {
	p.do(func(ctx context.Context, ctl agentsControl) error {
		_, err := ctl.WithdrawAllowance(ctx, agentsapi.WithdrawAllowance{Workspace: in.ID, Allowance: a.ID})
		return err
	})
}

// do changes a project, which the page then follows, and shows what failed.
func (p *agentProjects) do(work func(context.Context, agentsControl) error) {
	ask(p.k, &p.live, func(ctx context.Context, ctl agentsControl) (struct{}, error) { return struct{}{}, work(ctx, ctl) },
		func(_ struct{}, err error) {
			p.outcome.Result(locale.T().Get("settings-agents-not-changed"), err)
			p.load()
		})
}
