package settings

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

type fakeAgents struct {
	projects  []agentsapi.Workspace
	allowed   map[agentsapi.WorkspaceID][]agentsapi.Allowance
	tools     map[string][]agentsapi.ServerTool
	readErr   error
	changeErr error
}

func (f *fakeAgents) Workspaces(context.Context, agentsapi.None) ([]agentsapi.Workspace, error) {
	return slices.Clone(f.projects), f.readErr
}

func (f *fakeAgents) Allowances(_ context.Context, id agentsapi.WorkspaceID) ([]agentsapi.Allowance, error) {
	return slices.Clone(f.allowed[id]), nil
}

func (f *fakeAgents) TrustWorkspace(_ context.Context, req agentsapi.TrustWorkspace) (agentsapi.Workspace, error) {
	if f.changeErr != nil {
		return agentsapi.Workspace{}, f.changeErr
	}
	at := slices.IndexFunc(f.projects, func(w agentsapi.Workspace) bool { return w.ID == req.Workspace })
	f.projects[at].Trusted = req.Trusted
	return f.projects[at], nil
}

func (f *fakeAgents) WithdrawAllowance(_ context.Context, req agentsapi.WithdrawAllowance) (agentsapi.None, error) {
	if f.changeErr == nil {
		f.allowed[req.Workspace] = slices.DeleteFunc(f.allowed[req.Workspace], func(a agentsapi.Allowance) bool { return a.ID == req.Allowance })
	}
	return agentsapi.None{}, f.changeErr
}

func (f *fakeAgents) ServerTools(_ context.Context, server string) ([]agentsapi.ServerTool, error) {
	return slices.Clone(f.tools[server]), f.readErr
}

func (f *fakeAgents) Changes(context.Context) (<-chan struct{}, func() error, error) {
	return make(chan struct{}), func() error { return nil }, nil
}

func (f *fakeAgents) Close() error { return nil }

func someProjects() *fakeAgents {
	return &fakeAgents{
		projects: []agentsapi.Workspace{
			{ID: "site", Root: "/home/ada/src/website", Trusted: true},
			{ID: "new", Root: "/home/ada/src/unknown"},
			{ID: "engine", Root: "/home/ada/src/engine", Trusted: true},
			{ID: "notes", Root: "/home/ada/notes"},
		},
		allowed: map[agentsapi.WorkspaceID][]agentsapi.Allowance{
			"engine": {{ID: "test", Says: "go test"}, {ID: "commit", Says: "git commit"}},
			"notes":  {{ID: "list", Says: "make"}},
		},
	}
}

// withModels sets up two providers, and has the agents use one of them.
func withModels(t *testing.T, k *kit) {
	t.Helper()
	for path, v := range map[string]any{
		config.AIProvidersPath: map[string]any{
			"claude": map[string]any{"type": "anthropic", "models": []any{map[string]any{"id": "claude-opus-5-6"}, map[string]any{"id": "claude-haiku-5-5"}}, "default-model": "claude-opus-5-6"},
			"local":  map[string]any{"type": "ollama", "default-model": "qwen3-coder:30b"},
		},
		"agents.small-model": "claude/claude-haiku-5-5",
	} {
		if err := k.store.set(path, v); err != nil {
			t.Fatal(err)
		}
	}
}

func atHome(name string) string {
	if name == "HOME" {
		return "/home/ada"
	}
	return ""
}

func TestTheAgentsPageMatchesItsGolden(t *testing.T) {
	set := func(k *kit) {
		withModels(t, k)
		k.agents = func() (agentsControl, error) { return someProjects(), nil }
		k.host.env = atHome
	}
	checkPageGolden(t, agentsPageID, set)
	checkPageGoldenAs(t, "agents-open", agentsPageID, set, func(win *window) {
		p := partsIn[*agentProjects](win.page)[0]
		p.opened["engine"], p.opened["notes"] = true, true
		p.lay(nil)
		p.load()
	})
	keyring, _ := keyringKit(t)
	if err := keyring.storeAPIKey(agentSearchKey(config.AgentSearchBrave), []byte("key")); err != nil {
		t.Fatal(err)
	}
	checkPageGoldenAs(t, "agents-search", agentsPageID, func(k *kit) {
		set(k)
		k.keyring = keyring.keyring
		choosesSearch(t, k, config.AgentSearchBrave)
	}, func(*window) {})
	checkPageGoldenAs(t, "agents-new", agentsPageID, func(k *kit) {
		k.agents = func() (agentsControl, error) { return &fakeAgents{}, nil }
	}, func(*window) {})
}

func TestThatAgentsNeverAskIsAskedBack(t *testing.T) {
	k := testKit(t, "")
	pickers := &fakePickers{}
	k.pickers = pickers
	c := mustPartAt[*choiceControl](fieldControl(k, k.store, pageRow(t, agentsPageID, "agents.approvals")).widget())
	choose := func(to config.AgentApprovals) {
		pickChoice(c.pick, slices.IndexFunc(c.shown, func(s choiceShown) bool { return s.value == string(to) }))
	}
	holds := func(when string, want config.AgentApprovals, asked int) {
		t.Helper()
		shown, _ := c.current()
		got := k.store.svc.Config().Agents.Approvals
		if got != want || shown.value != string(want) || c.shown[c.pick.Selected()].value != string(want) || len(pickers.dialogs) != asked {
			t.Errorf("%s: it is %q and shows %+v, asked back %d times", when, got, shown, len(pickers.dialogs))
		}
	}
	choose(config.AgentApprovalsEdits)
	holds("edits", config.AgentApprovalsEdits, 0)
	choose(config.AgentApprovalsNever)
	holds("before the answer", config.AgentApprovalsEdits, 1)
	pickers.respond(app.ResponseCancel)
	holds("not sure", config.AgentApprovalsEdits, 1)
	choose(config.AgentApprovalsNever)
	pickers.respond(responseConfirm)
	holds("sure", config.AgentApprovalsNever, 2)
	choose(config.AgentApprovalsRules)
	holds("careful again", config.AgentApprovalsRules, 2)
}

func agentProjectsOf(t *testing.T, ctl *fakeAgents) *agentProjects {
	t.Helper()
	k := testKit(t, "")
	k.agents = func() (agentsControl, error) { return ctl, nil }
	k.host.env = atHome
	return newAgentProjects(k)
}

// rowsOf are the titles of the rows below the project named name.
func (p *agentProjects) rowsOf(name string) []string {
	var titles []string
	within := false
	for _, r := range partsIn[*settingRow](p.rows) {
		switch {
		case strings.HasPrefix(r.Description(), "~/"):
			within = r.Title() == name
		case within:
			titles = append(titles, r.Title())
		}
	}
	return titles
}

func TestTheProjectsSayWhatTheyMay(t *testing.T) {
	p := agentProjectsOf(t, someProjects())
	for name, want := range map[string][]string{
		"engine":  {worded("settings-agents-trusted"), "go test", "git commit"},
		"notes":   {worded("settings-agents-untrusted"), "make"},
		"website": {worded("settings-agents-trusted")},
		"unknown": nil,
	} {
		if got := p.rowsOf(name); !slices.Equal(got, want) {
			t.Errorf("%s says %q, want %q", name, got, want)
		}
	}
}

func TestAProjectIsChangedOnThePage(t *testing.T) {
	ctl := someProjects()
	p := agentProjectsOf(t, ctl)
	engine := agentProject{Workspace: ctl.projects[2], allowed: ctl.allowed["engine"]}
	p.withdraw(engine, engine.allowed[0])
	if got, want := p.rowsOf("engine"), []string{worded("settings-agents-trusted"), "git commit"}; !slices.Equal(got, want) {
		t.Errorf("then it says %q, want %q", got, want)
	}
	ctl.changeErr = errors.New("the database is locked")
	p.distrust(engine)
	if len(p.rowsOf("engine")) != 2 || i18n.Unisolated(p.outcome.Text()) != worded("settings-agents-not-changed") {
		t.Errorf("a refusal leaves %q and says %q", p.rowsOf("engine"), p.outcome.Text())
	}
	ctl.changeErr = nil
	p.distrust(engine)
	if got, want := p.rowsOf("engine"), []string{worded("settings-agents-untrusted"), "git commit"}; !slices.Equal(got, want) || p.outcome.kind.shown() {
		t.Errorf("no longer trusted it says %q, want %q", got, want)
	}
}

func TestProjectsThatCannotBeRead(t *testing.T) {
	ctl := someProjects()
	ctl.readErr = errors.New("the service is closing")
	p := agentProjectsOf(t, ctl)
	if !p.state.kind.failed() || p.rowsOf("engine") != nil {
		t.Errorf("unread projects show %q", p.rowsOf("engine"))
	}
	ctl.readErr = nil
	p.state.runAction()
	if p.state.kind.shown() || p.rowsOf("engine") == nil {
		t.Error("trying again does not read them")
	}
	ctl.projects = nil
	p.load()
	if p.state.kind != stateEmpty {
		t.Error("no project is not said")
	}
}

// watched is a service of agents that is lost once it told of its events.
type watched struct {
	events chan agentsapi.Event
	lost   chan error
}

func (w watched) Activity(context.Context, agentsapi.None) (agentsapi.Activity, error) {
	return agentsapi.Activity{Cursor: agentsapi.Cursor{Life: "l"}}, nil
}

func (w watched) Follow(ctx context.Context, _ agentsapi.Follow, deliver func(agentsapi.Event) error) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-w.lost:
			return err
		case e := <-w.events:
			if err := deliver(e); err != nil {
				return err
			}
		}
	}
}

func TestThePageFollowsWhatIsTrusted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := watched{make(chan agentsapi.Event), make(chan error)}
		ticks, stop := followTrust(t.Context(), w)
		ticked := func(when string, want bool) {
			t.Helper()
			synctest.Wait()
			select {
			case _, open := <-ticks:
				if !open || !want {
					t.Errorf("%s: open %v, want a tick %v", when, open, want)
				}
			default:
				if want {
					t.Errorf("%s: nothing is told", when)
				}
			}
		}
		ticked("followed", true)
		w.events <- agentsapi.Event{What: agentsapi.WorkspaceChanged{}}
		ticked("a project changed", true)
		w.events <- agentsapi.Event{What: agentsapi.SessionDeleted{}}
		ticked("a session went", false)
		w.lost <- errors.New("the service is gone")
		ticked("lost", false)
		time.Sleep(agentsRetry.Initial)
		ticked("found again", true)
		if err := stop(); err != nil {
			t.Error(err)
		}
		synctest.Wait()
		if _, open := <-ticks; open {
			t.Error("it goes on once stopped")
		}
	})
}

func TestTheModelsAreThoseOfTheProviders(t *testing.T) {
	k := testKit(t, "")
	if hasAIProvider(k.store) {
		t.Error("there is a provider in an empty config")
	}
	withModels(t, k)
	if !hasAIProvider(k.store) {
		t.Error("the providers are not seen")
	}
	want := []string{"claude/claude-haiku-5-5", "claude/claude-opus-5-6", "local/qwen3-coder:30b"}
	var got []string
	for _, c := range aiModelChoices(k.store.svc.Config().Launcher.Search.AI) {
		got = append(got, c.value)
	}
	if slices.Sort(got); !slices.Equal(got, want) {
		t.Errorf("the models are %q, want %q", got, want)
	}
}

func TestTheAgentsPageLeadsToTheProvidersOnce(t *testing.T) {
	for name, tc := range map[string]struct {
		set  func(*kit)
		says string
	}{
		"without a provider": {func(*kit) {}, "settings-agents-no-provider"},
		"with providers":     {func(k *kit) { withModels(t, k) }, "settings-agents-link-providers"},
	} {
		k := testKit(t, "")
		tc.set(k)
		page := laidOutPageOf(k, agentsPageID, windowWidth).page
		var leads []string
		for _, r := range shownLinks(page) {
			if r.page == launcherAIPageID {
				leads = append(leads, r.root.Description())
			}
		}
		if want := []string{worded(tc.says)}; !slices.Equal(leads, want) || linkedTwice(page) != nil {
			t.Errorf("%s: the page leads there with %q, want %q", name, leads, want)
		}
	}
}

func TestAPageThatLinksTwiceIsFound(t *testing.T) {
	k := testKit(t, "")
	laidOutPageOf(k, agentsPageID, windowWidth)
	box := gapBox(widget.Column)
	var last *pageLinkRow
	for range 2 {
		row, ok := k.pageLinkRow(pageLink{mcpPageID, "settings-agents-link-rules"})
		if !ok {
			t.Fatal("there is no MCP page")
		}
		box.Append(row.widget(), false)
		last = row
	}
	if twice := linkedTwice(box); !slices.Equal(twice, []string{mcpPageID}) {
		t.Errorf("linked twice are %q", twice)
	}
	last.root.SetVisible(false)
	if twice := linkedTwice(box); twice != nil {
		t.Errorf("a hidden link counts: %q", twice)
	}
}
