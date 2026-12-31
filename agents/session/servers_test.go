package session

import (
	"context"
	"errors"
	"os"
	"reflect"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/approval"
	"github.com/stubbedev/lys/agents/library"
	"github.com/stubbedev/lys/agents/model/modeltest"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/tool/subagent"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/mcp"
)

// served are the servers of one session of the tests, one language server and
// one MCP server.
type served struct {
	place    tool.Place
	name     string
	switched []string
	started  int
	// broken is why they cannot be listed.
	broken error
}

func (s *served) Restart(ctx context.Context, name string, allows tool.Allows) error {
	if name != s.name {
		return tool.NoServer(name)
	}
	if err := allows(ctx, tool.Plan{Action: "start " + name, Claims: []tool.Claim{{Rule: name, Effect: op.Destructive, EachTime: true}}}); err != nil {
		return err
	}
	s.started++
	return nil
}

func (s *served) Switched(name string) { s.switched = append(s.switched, name) }

func (s *served) state() agentsapi.ServerState {
	if s.place.Off(s.name) {
		return agentsapi.ServerOff
	}
	return agentsapi.ServerReady
}

type languages struct{ *served }

func (l languages) States(context.Context) ([]agentsapi.LanguageServer, error) {
	return []agentsapi.LanguageServer{{Name: l.name, State: l.state()}}, l.broken
}

func (languages) Diagnostics() []agentsapi.FileDiagnostics {
	return []agentsapi.FileDiagnostics{{Path: "/b", Errors: 1}, {Path: "/a", Hints: 1}, {Path: "/b", Errors: 2, Infos: 1}, {Path: "/c"}}
}

type contexts struct{ *served }

func (c contexts) States(context.Context) ([]agentsapi.ContextServer, error) {
	return []agentsapi.ContextServer{{Name: c.name, State: c.state(), Tools: 2}}, c.broken
}

func (c contexts) Resources(context.Context) ([]agentsapi.Resource, error) {
	return []agentsapi.Resource{{Server: c.name, URI: "a:b"}}, nil
}

func (c contexts) Read(ctx context.Context, server, uri string, allows tool.Allows) (agentsapi.File, error) {
	if err := c.Restart(ctx, server, allows); err != nil {
		return agentsapi.File{}, err
	}
	return agentsapi.File{Name: uri}, nil
}

// serving runs a test whose sessions have the servers ls and web, and the
// tool that starts others. Those of each session are in at.
func serving(t *testing.T, m *modeltest.Model, test func(t *testing.T, h *harness, at map[agentsapi.SessionID][2]*served)) {
	t.Helper()
	with(t, m, nil, func(t *testing.T, h *harness) {
		at := map[agentsapi.SessionID][2]*served{}
		h.kit = func(ctx context.Context, place tool.Place) (tool.Set, error) {
			both := [2]*served{{place: place, name: "ls"}, {place: place, name: "web"}}
			at[place.Session] = both
			led, err := subagent.Kit(library.New(homeIn(h.dir)))(ctx, place)
			return tool.Set{Tools: append(led.Tools, slow("slow")), Languages: []tool.LanguageServers{languages{both[0]}}, Contexts: []tool.ContextServers{contexts{both[1]}}}, err
		}
		test(t, h, at)
	})
}

func TestTheServersOfASessionAreLookedInto(t *testing.T) {
	serving(t, modeltest.Func(sayOK), func(t *testing.T, h *harness, _ map[agentsapi.SessionID][2]*served) {
		ctx, id := t.Context(), h.start()
		for name, tc := range map[string]struct {
			ask  func() (any, error)
			want any
		}{
			"languages": {func() (any, error) { return h.LanguageServers(ctx, id) }, []agentsapi.LanguageServer{{Name: "ls", State: agentsapi.ServerReady}}},
			"contexts":  {func() (any, error) { return h.ContextServers(ctx, id) }, []agentsapi.ContextServer{{Name: "web", State: agentsapi.ServerReady, Tools: 2}}},
			"resources": {func() (any, error) { return h.Resources(ctx, id) }, []agentsapi.Resource{{Server: "web", URI: "a:b"}}},
			"files":     {func() (any, error) { return h.FileDiagnostics(ctx, id) }, []agentsapi.FileDiagnostics{{Path: "/a", Hints: 1}, {Path: "/b", Errors: 3, Infos: 1}}},
			"a resource": {func() (any, error) {
				return h.ReadResource(ctx, agentsapi.ResourceRef{Session: id, Server: "web", URI: "a:b"})
			}, agentsapi.File{Name: "a:b"}},
		} {
			if got, err := tc.ask(); err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("%s: %+v, %v", name, got, err)
			}
		}
		for name, ask := range map[string]func(id agentsapi.SessionID, server string) error{
			"restart": func(id agentsapi.SessionID, server string) error {
				_, err := h.RestartLanguageServer(ctx, agentsapi.NamedServer{Session: id, Name: server})
				return err
			},
			"reconnect": func(id agentsapi.SessionID, server string) error {
				_, err := h.ReconnectServer(ctx, agentsapi.NamedServer{Session: id, Name: server})
				return err
			},
			"switch": func(id agentsapi.SessionID, server string) error {
				_, err := h.SwitchServer(ctx, agentsapi.SwitchServer{Session: id, Name: server, Off: true})
				return err
			},
			"read": func(id agentsapi.SessionID, server string) error {
				_, err := h.ReadResource(ctx, agentsapi.ResourceRef{Session: id, Server: server})
				return err
			},
		} {
			for _, of := range []struct {
				id     agentsapi.SessionID
				server string
			}{{id, "none"}, {"gone", "web"}} {
				if err := ask(of.id, of.server); !errors.Is(err, agentsapi.ErrNotFound) {
					t.Errorf("%s of %+v gives %v", name, of, err)
				}
			}
		}
	})
}

func TestTheUserRestartsWhatNoRuleDenies(t *testing.T) {
	serving(t, modeltest.Func(sayOK), func(t *testing.T, h *harness, at map[agentsapi.SessionID][2]*served) {
		settings := mcp.DefaultSettings()
		settings.DenyTools = []string{"agent_web"}
		h.judge = approval.NewJudge(approval.Deps{Settings: func() mcp.Settings { return settings }, Env: homeIn(h.dir), Logger: logger(t.Logf), Kept: keptBy{h}, NewID: h.newID})
		id := h.start()
		if _, err := h.RestartLanguageServer(t.Context(), agentsapi.NamedServer{Session: id, Name: "ls"}); err != nil || at[id][0].started != 1 {
			t.Errorf("one that no rule denies gives %v", err)
		}
		_, connected := h.ReconnectServer(t.Context(), agentsapi.NamedServer{Session: id, Name: "web"})
		_, read := h.ReadResource(t.Context(), agentsapi.ResourceRef{Session: id, Server: "web", URI: "a:b"})
		for _, err := range []error{connected, read} {
			if !errors.Is(err, agentsapi.ErrInvalid) || at[id][1].started != 0 {
				t.Errorf("one that a rule denies gives %v", err)
			}
		}
		if len(h.view().Approvals) > 0 {
			t.Error("the user is asked about what they do themselves")
		}
	})
}

func TestAServerIsSwitchedOffForASessionAndItsAgents(t *testing.T) {
	m := hears(map[string][]agentsapi.Call{"go": {agent("a", "work", "")}, "work": {use("s", "slow", "")}})
	serving(t, m, func(t *testing.T, h *harness, at map[agentsapi.SessionID][2]*served) {
		h.prompt("go")
		synctest.Wait()
		child := h.agents(h.id)[0].ID
		w := h.view().Session.Workspace
		other, err := h.CreateSession(t.Context(), agentsapi.NewSession{Workspace: w, Model: h.view().Session.Model, Small: small})
		if err != nil {
			t.Fatal(err)
		}
		turn := func(id agentsapi.SessionID, name string, off bool) error {
			_, err := h.SwitchServer(t.Context(), agentsapi.SwitchServer{Session: id, Name: name, Off: off})
			return err
		}
		state := func(h *harness, id agentsapi.SessionID) agentsapi.ServerState {
			t.Helper()
			all, err := h.ContextServers(t.Context(), id)
			if err != nil || len(all) != 1 {
				t.Fatalf("there are %+v, %v", all, err)
			}
			return all[0].State
		}
		for range 2 {
			if err := turn(h.id, "web", true); err != nil {
				t.Fatal(err)
			}
		}
		if state(h, h.id) != agentsapi.ServerOff || state(h, child) != agentsapi.ServerOff || state(h, other.ID) != agentsapi.ServerReady {
			t.Error("it is not off for the session and its agents alone")
		}
		for _, id := range []agentsapi.SessionID{h.id, child} {
			if got := at[id][1].switched; !slices.Equal(got, []string{"web"}) {
				t.Errorf("the servers of %s hear %q", id, got)
			}
		}
		if err := turn(child, "web", false); !errors.Is(err, agentsapi.ErrInvalid) {
			t.Errorf("an agent has what is off above it: %v", err)
		}
		if err := os.CopyFS(h.crashed, os.DirFS(h.dir)); err != nil {
			t.Fatal(err)
		}
		later := &harness{t: t, dir: h.crashed, id: h.id, model: m, kit: h.kit}
		later.Service = later.open(t, h.crashed, models{large: m, small: m})
		if state(later, h.id) != agentsapi.ServerOff {
			t.Error("after a restart it is on")
		}
		if err := turn(h.id, "web", false); err != nil || state(h, h.id) != agentsapi.ServerReady || state(h, child) != agentsapi.ServerReady {
			t.Errorf("it is not on again: %v", err)
		}
	})
}

func TestWhatCannotBeListedDoesNotKeepAnotherFromBeingSwitched(t *testing.T) {
	serving(t, modeltest.Func(sayOK), func(t *testing.T, h *harness, at map[agentsapi.SessionID][2]*served) {
		id := h.start()
		if _, err := h.ContextServers(t.Context(), id); err != nil {
			t.Fatal(err)
		}
		at[id][1].broken = errors.New("the file cannot be read")
		if _, err := h.ContextServers(t.Context(), id); !errors.Is(err, at[id][1].broken) {
			t.Errorf("they are listed with %v", err)
		}
		for name, want := range map[string]error{"ls": nil, "none": at[id][1].broken} {
			if _, err := h.SwitchServer(t.Context(), agentsapi.SwitchServer{Session: id, Name: name, Off: true}); !errors.Is(err, want) {
				t.Errorf("%s is switched off with %v", name, err)
			}
		}
	})
}

func TestChangesOfTheServersAreToldOnceInAWhile(t *testing.T) {
	serving(t, modeltest.Func(sayOK), func(t *testing.T, h *harness, at map[agentsapi.SessionID][2]*served) {
		id := h.start()
		if _, err := h.LanguageServers(t.Context(), id); err != nil {
			t.Fatal(err)
		}
		host, before := at[id][0].place.Host, h.view().Cursor.Seq
		for range 100 {
			host.ServersChanged()
		}
		if told := h.view().Cursor.Seq - before; told != 0 {
			t.Errorf("%d events come at once", told)
		}
		time.Sleep(2 * serversAfter)
		if told := h.view().Cursor.Seq - before; told != 1 {
			t.Errorf("a hundred changes are %d events", told)
		}
		host.ServersChanged()
		time.Sleep(2 * serversAfter)
		if told := h.view().Cursor.Seq - before; told != 2 {
			t.Errorf("a later change is not told: %d", told)
		}
	})
}
