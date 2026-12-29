package subagent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/library"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/xdg"
)

// crew is a tool.Agents whose every agent has ended as the state says.
type crew struct {
	state   tool.AgentState
	started []tool.StartAgent
}

func (c *crew) one() (tool.Agent, error) {
	return tool.Agent{ID: "x", Kind: "general", Title: "T", State: c.state, Text: "said", Notes: []string{"noted"}}, nil
}

func (c *crew) Start(_ context.Context, start tool.StartAgent) (tool.Agent, error) {
	c.started = append(c.started, start)
	return c.one()
}

func (c *crew) List(context.Context) ([]tool.Agent, error) { return nil, nil }

func (c *crew) Wait(context.Context, agentsapi.SessionID) (tool.Agent, error) { return c.one() }

func (c *crew) Tell(context.Context, agentsapi.SessionID, string) (tool.Agent, error) { return c.one() }

func (c *crew) Cancel(context.Context, agentsapi.SessionID) (tool.Agent, error) { return c.one() }

func kit(t *testing.T, agents tool.Agents, trusted bool) tool.Set {
	t.Helper()
	home := t.TempDir()
	root := filepath.Join(home, "work")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	env := xdg.Env(func(name string) string { return map[string]string{"HOME": home}[name] })
	set, err := Kit(library.New(env))(t.Context(), tool.Place{Root: root, Trusted: func() bool { return trusted }, Agents: agents})
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func TestThereAreNoToolsWhereNoAgentMayBeStarted(t *testing.T) {
	if set := kit(t, nil, false); len(set.Tools) > 0 {
		t.Errorf("there are %v", set.Tools)
	}
}

func TestCalls(t *testing.T) {
	for name, tc := range map[string]struct {
		tool, args string
		state      tool.AgentState
		// want is what the call gives, or why it does not run, and effect the
		// greatest that it claims.
		want   string
		effect op.Effect
	}{
		"start":           {"agent", `{"title":"T","prompt":"p"}`, tool.AgentCompleted, "The agent x (T) answers:\n\nsaid\n\nnoted", op.Read},
		"start behind":    {"agent", `{"title":"T","prompt":"p","run_in_background":true}`, tool.AgentQueued, "The agent x is queued.", op.Read},
		"one that fails":  {"agent", `{"title":"T","prompt":"p"}`, tool.AgentFailed, "! the agent failed", op.Read},
		"no prompt":       {"agent", `{"title":"T","prompt":" "}`, "", "! the prompt is empty", 0},
		"no title":        {"agent", `{"title":" ","prompt":"p"}`, "", "! give a title", 0},
		"a long title":    {"agent", `{"title":"` + strings.Repeat("t", maxTitle+1) + `","prompt":"p"}`, "", "! give a title", 0},
		"no such kind":    {"agent", `{"title":"T","prompt":"p","kind":"none"}`, "", "! there is no kind of agent \"none\"; there are:\n- explore: ", 0},
		"a worktree":      {"agent", `{"title":"T","prompt":"p","worktree":true}`, tool.AgentCompleted, "said", op.Destructive},
		"list":            {"agents", `{"action":"list"}`, "", "You started none.", op.Read},
		"wait for nobody": {"agents", `{"action":"wait"}`, "", "! name the agent", 0},
		"tell nothing":    {"agents", `{"action":"tell","id":"x"}`, "", "! there is nothing to tell it", 0},
		"cancel":          {"agents", `{"action":"cancel","id":"x"}`, tool.AgentCancelled, "The agent x (T) cancelled.", op.Read},
		"no such action":  {"agents", `{"action":"hug","id":"x"}`, "", "! ", 0},
	} {
		t.Run(name, func(t *testing.T) {
			c := &crew{state: tc.state}
			set := kit(t, c, true)
			one, err := set.Find(tc.tool)
			if err != nil {
				t.Fatal(err)
			}
			effect, got := op.Effect(0), ""
			plan, err := one.Plan(t.Context(), json.RawMessage(tc.args))
			if err == nil {
				for _, claim := range plan.Claims {
					effect = max(effect, claim.Effect)
				}
				var out tool.Output
				out, err = plan.Run(t.Context(), nil)
				got = out.Text
			}
			if err != nil {
				got = "! " + err.Error()
			}
			if !strings.Contains(got, tc.want) || effect != tc.effect {
				t.Errorf("it gives %q and claims %v, want %q and %v", got, effect, tc.want, tc.effect)
			}
		})
	}
}

func TestNoWorktreeIsMadeOfAProjectNobodyTrusts(t *testing.T) {
	c := &crew{}
	set := kit(t, c, false)
	if _, err := set.Tools[0].Plan(t.Context(), json.RawMessage(`{"title":"T","prompt":"p","worktree":true}`)); err == nil || len(c.started) > 0 {
		t.Errorf("it is planned: %v", err)
	}
}
