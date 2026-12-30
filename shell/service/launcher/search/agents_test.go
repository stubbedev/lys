package search

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/agents"
	"github.com/stubbedev/lys/shell/service/agents/agentstest"
)

// fakeAgents has two projects and sessions of every state. Each of what it is
// asked fails with the error of its name.
type fakeAgents struct {
	begun  []agentsapi.NewSession
	told   []agentsapi.Prompt
	shown  []agentsapi.SessionID
	ended  []agentsapi.SessionID
	waited []agentsapi.Waiting
	broken map[string]error
}

const begunSession agentsapi.SessionID = "begun"

func (f *fakeAgents) Workspaces(context.Context, agentsapi.None) ([]agentsapi.Workspace, error) {
	return []agentsapi.Workspace{
		{ID: agentstest.Project, Root: agentstest.Folder, Opened: time.Unix(1, 0)},
		{ID: "kitchen", Root: "/srv/kitchen", Opened: time.Unix(2, 0)},
	}, f.broken["list"]
}

func (f *fakeAgents) CreateSession(_ context.Context, req agentsapi.NewSession) (agentsapi.Session, error) {
	f.begun = append(f.begun, req)
	return agentsapi.Session{ID: begunSession}, f.broken["begin"]
}

func (f *fakeAgents) Prompt(_ context.Context, req agentsapi.Prompt) (agentsapi.Accepted, error) {
	f.told = append(f.told, req)
	return agentsapi.Accepted{}, f.broken["tell"]
}

func (f *fakeAgents) Cancel(_ context.Context, id agentsapi.SessionID) ([]agentsapi.Waiting, error) {
	f.ended = append(f.ended, id)
	return f.waited, f.broken["stop"]
}

func (f *fakeAgents) ShowSession(_ context.Context, id agentsapi.SessionID) error {
	f.shown = append(f.shown, id)
	return f.broken["show"]
}

func (f *fakeAgents) board() agents.Board {
	session := func(title string, state agentsapi.State) []agents.Session {
		return []agents.Session{{ID: agentsapi.SessionID(title), Title: title, State: state, Project: "garden"}}
	}
	return agents.Board{
		Used: true, Runs: true, Waiting: session("Water the beds", agentsapi.StateWaits), Working: session("Draw the path", agentsapi.StateWorks),
		Recent: append(session("Count the posts", agentsapi.StateIdle), session("Sort the seeds", agentsapi.StateFailed)...),
	}
}

func (f *fakeAgents) deps() AgentDeps {
	return AgentDeps{Board: f.board, Service: f, Windows: f, Home: "/home/x"}
}

// projectsFor opens the projects that text can be asked in.
func projectsFor(t *testing.T, f *fakeAgents, query string) (Provider, []Entry) {
	t.Helper()
	a := NewAgentAnswer(f.deps())
	rows := a.Answer(query)
	if len(rows) != 1 {
		t.Fatalf("%q: rows %q", query, answerTitles(rows))
	}
	p := a.Actions(rows[0])[0].Run(t.Context()).(Push).Level.Providers[0]
	return p, loaded(t, p.(Loader))
}

func TestAnAgentIsAskedInAProject(t *testing.T) {
	f := &fakeAgents{}
	p, rows := projectsFor(t, f, "agent Water the beds")
	var got []string
	for _, r := range rows {
		got = append(got, i18n.Detail(r.Title, r.Subtitle))
	}
	if want := []string{"kitchen · /srv", "garden · ~/code"}; !slices.Equal(got, want) {
		t.Errorf("the projects are %q, want the one opened last first: %q", got, want)
	}
	if len(f.begun) != 0 {
		t.Error("a session began before a project was chosen")
	}
	closes(t, p.Actions(rows[1])[0].Run(t.Context()))
	if want := []agentsapi.NewSession{{Workspace: agentstest.Project}}; !slices.Equal(f.begun, want) {
		t.Errorf("began %+v, want %+v, with nothing said of what runs without asking", f.begun, want)
	}
	if len(f.told) != 1 || f.told[0].Session != begunSession || f.told[0].Text != "Water the beds" {
		t.Errorf("told %+v", f.told)
	}
	if !slices.Equal(f.shown, []agentsapi.SessionID{begunSession}) {
		t.Errorf("showed %q", f.shown)
	}
}

func TestWhatIsNoRequestAsksNoAgent(t *testing.T) {
	a := NewAgentAnswer((&fakeAgents{}).deps())
	for _, q := range []string{"agent", "agent ", "agents water", "water the beds", ""} {
		if rows := a.Answer(q); rows != nil {
			t.Errorf("%q answered %q", q, answerTitles(rows))
		}
	}
}

func TestASessionThatDoesNotBeginSaysSo(t *testing.T) {
	for _, step := range []string{"begin", "tell", "show"} {
		t.Run(step, func(t *testing.T) {
			f := &fakeAgents{broken: map[string]error{step: errors.New("lost")}}
			p, rows := projectsFor(t, f, "agent Water the beds")
			o, ok := p.Actions(rows[0])[0].Run(t.Context()).(Failed)
			if !ok || o.Summary != shelllocale.T("launcher-agent-not-begun") || !errors.Is(o.Err, f.broken[step]) {
				t.Errorf("ended as %#v", o)
			}
		})
	}
}

func TestProjectsThatCannotBeListedSaySo(t *testing.T) {
	p, rows := projectsFor(t, &fakeAgents{broken: map[string]error{"list": errors.New("lost")}}, "agent Water the beds")
	if len(rows) != 1 || rows[0].Title != shelllocale.T("launcher-agent-failed") {
		t.Errorf("rows %+v", rows)
	}
	if acts := p.Actions(rows[0]); acts != nil {
		t.Errorf("the failure offers %d actions", len(acts))
	}
}

func TestTheSessionsAreFoundByTitleAndProject(t *testing.T) {
	f := &fakeAgents{}
	l := NewAgents(f.deps())
	var got []string
	rows := loaded(t, l)
	for _, r := range rows {
		got = append(got, i18n.Detail(r.Title, r.Alert, r.Subtitle))
	}
	if want := []string{"Ask an Agent…", "Water the beds · Waiting for you · garden", "Draw the path · Working · garden", "Count the posts · garden", "Sort the seeds · Failed · garden"}; !slices.Equal(got, want) {
		t.Errorf("rows %q, want %q", got, want)
	}
	for query, want := range map[string][]string{
		"seeds":  {"#" + SectionAgents.Title(), "Sort the seeds"},
		"garden": {"#" + SectionAgents.Title(), "Water the beds", "Draw the path", "Count the posts", "Sort the seeds"},
	} {
		s := &sink{}
		start(t, s, nil, NewAgents(f.deps())).SetQuery(query, 1)
		until(t, s, want...)
	}
	closes(t, l.Actions(rows[2])[0].Run(t.Context()))
	if !slices.Equal(f.shown, []agentsapi.SessionID{"Draw the path"}) {
		t.Errorf("showed %q", f.shown)
	}
	f.broken = map[string]error{"show": errors.New("no window")}
	if o, ok := l.Actions(rows[2])[0].Run(t.Context()).(Failed); !ok || !errors.Is(o.Err, f.broken["show"]) {
		t.Errorf("without a window it ended as %#v", o)
	}
}

func TestASessionThatWorksCanBeStopped(t *testing.T) {
	f := &fakeAgents{}
	l := NewAgents(f.deps())
	stop, rows := shelllocale.T("launcher-agent-stop"), loaded(t, l)[1:]
	var offered []string
	for _, r := range rows {
		if slices.Contains(actionTitles(l.Actions(r)), stop) {
			offered = append(offered, r.Title)
		}
	}
	if want := []string{"Water the beds", "Draw the path"}; !slices.Equal(offered, want) {
		t.Errorf("%q can be stopped, want %q", offered, want)
	}
	act := actionTitled(t, l.Actions(rows[1]), stop)
	if o, ok := act.Run(t.Context()).(Reload); !ok || !slices.Equal(f.ended, []agentsapi.SessionID{"Draw the path"}) {
		t.Errorf("stopped %q and ended as %#v", f.ended, o)
	}
	f.waited = []agentsapi.Waiting{{Text: "then the fence"}}
	if o, ok := act.Run(t.Context()).(Copy); !ok || o.Text != "then the fence" {
		t.Errorf("what waited is lost: %#v", o)
	}
	f.broken = map[string]error{"stop": errors.New("lost")}
	want := shelllocale.T("launcher-agent-not-stopped", i18n.Str("session", "Draw the path"))
	if o, ok := act.Run(t.Context()).(Failed); !ok || o.Summary != want || !errors.Is(o.Err, f.broken["stop"]) {
		t.Errorf("one that cannot be stopped ended as %#v", o)
	}
}

func TestAnAgentIsAskedInALevel(t *testing.T) {
	l := NewAgents((&fakeAgents{}).deps())
	push, ok := l.Actions(loaded(t, l)[0])[0].Run(t.Context()).(Push)
	if !ok {
		t.Fatal("it opens no level")
	}
	s := &sink{}
	startLevel(t, s, push.Level, nil).SetQuery("Water the beds", 1)
	until(t, s, shelllocale.T("launcher-agent-ask"))
	if got := s.last().Rows[0].Entry.Subtitle; got != "Water the beds" {
		t.Errorf("it asks %q", got)
	}
}

func TestWithoutAgentsTheLauncherOffersNone(t *testing.T) {
	deps := (&fakeAgents{}).deps()
	cfg := config.DefaultsLauncher().Search
	offers := func(d *AgentDeps) bool {
		return slices.ContainsFunc(NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: func(string) string { return "" }, Now: time.Now, Agents: d}, t.TempDir()).Providers, func(p Provider) bool {
			_, ok := p.(*Agents)
			return ok
		})
	}
	if offers(nil) || !offers(&deps) {
		t.Errorf("offered without agents: %v, with them: %v", offers(nil), offers(&deps))
	}
}
