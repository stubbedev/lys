// Package subagent is the tools that have other sessions help one.
package subagent

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/library"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/toolname"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/mcp"
)

const (
	ruleAgent    = mcp.AgentGroup
	ruleWorktree = "agent_worktree"

	// maxTitle and maxOffered bound a title, in characters, and the list of
	// the kinds that a session begins with.
	maxTitle   = 80
	maxOffered = 8_000
	usual      = "general"
)

type startArgs struct {
	Prompt     string `json:"prompt" doc:"All that it has to know: the task, what is known already, which files matter, and what to answer. It sees nothing of this conversation."`
	Title      string `json:"title" doc:"What it does, in a few words, for the user."`
	Kind       string `json:"kind,omitempty" doc:"The kind of agent; general unless given."`
	Background bool   `json:"run_in_background,omitempty" doc:"Return at once. You are told when it ends."`
	Worktree   bool   `json:"worktree,omitempty" doc:"Have it work in a git worktree of its own, on its own branch, with the changes that are not committed. Use it when several change files at once."`
}

type action string

const (
	actionList   action = tool.ActionList
	actionWait   action = "wait"
	actionTell   action = tool.ActionTell
	actionCancel action = "cancel"
)

type leadArgs struct {
	Action action `json:"action" enum:"list,wait,tell,cancel" doc:"tell gives an agent more to go by, and has one that ended go on; wait gives the answer of one."`
	ID     string `json:"id,omitempty" doc:"The agent."`
	Text   string `json:"text,omitempty" doc:"What to tell it."`
}

type subagents struct {
	held  library.Library
	place tool.Place
}

// Kit makes the tools with the kinds that held has. There are none in a
// session that may start no other.
func Kit(held library.Library) tool.Kit {
	return func(_ context.Context, place tool.Place) (tool.Set, error) {
		if place.Agents == nil {
			return tool.Set{}, nil
		}
		s := subagents{held, place}
		kinds, err := s.kinds()
		if err != nil {
			return tool.Set{}, err
		}
		return tool.Set{Tools: []tool.Tool{s.start(kinds), s.lead()}}, nil
	}
}

func (s subagents) kinds() ([]library.Agent, error) {
	all, err := s.held.Agents(library.Project{Root: s.place.Root, Trusted: s.place.Trusted()})
	return slices.DeleteFunc(all, func(a library.Agent) bool { return a.Problem != "" }), err
}

func offered(kinds []library.Agent) string {
	var out strings.Builder
	for _, k := range kinds {
		text := fmt.Sprintf("\n- %s: %s", k.Name, k.Description)
		if out.Len()+len(text) > maxOffered {
			out.WriteString("\n- and more, which an unknown kind lists")
			break
		}
		out.WriteString(text)
	}
	return out.String()
}

func (s subagents) start(kinds []library.Agent) tool.Tool {
	return tool.Define(tool.Spec{
		Name: toolname.Agent, Description: "Have another agent do a part of the work, and get its answer. It keeps what it reads out of this conversation: use it for wide searches and for parts that stand alone, " +
			"several at once when they do not depend on each other. Do small things yourself. It may do no more than you may, and the user is asked as they would be for you. The kinds are:" + offered(kinds),
		Parallel: true, Public: mcp.Public{Arguments: []string{"title", "kind"}},
	}, func(_ context.Context, a startArgs) (tool.Plan, error) {
		a.Title = strings.Join(strings.Fields(a.Title), " ")
		switch {
		case strings.TrimSpace(a.Prompt) == "":
			return tool.Plan{}, errors.New("the prompt is empty")
		case a.Title == "" || len([]rune(a.Title)) > maxTitle:
			return tool.Plan{}, fmt.Errorf("give a title of at most %d characters", maxTitle)
		}
		kind, err := s.kind(cmp.Or(a.Kind, usual))
		if err != nil {
			return tool.Plan{}, err
		}
		start := tool.StartAgent{Kind: kind, Title: a.Title, Prompt: a.Prompt, Worktree: a.Worktree || kind.Worktree, Awaited: !a.Background}
		plan := tool.Plan{
			Action: locale.Text("agents-agent", i18n.Str("kind", kind.Name), i18n.Str("title", a.Title)),
			Claims: []tool.Claim{{Rule: ruleAgent, Effect: op.Read}},
		}
		if start.Worktree {
			if !s.place.Trusted() {
				return tool.Plan{}, errors.New("the user has not trusted this project, so there is no worktree of it: git runs programs that a repository names")
			}
			plan.Action += "\n" + locale.Text("agents-agent-worktree")
			plan.Claims = append(plan.Claims, tool.Claim{Rule: ruleWorktree, Effect: op.Destructive, Allows: locale.Text("agents-always-worktree")})
		}
		plan.Run = func(ctx context.Context, _ func(string)) (tool.Output, error) {
			one, err := s.place.Agents.Start(ctx, start)
			if err != nil {
				return tool.Output{}, err
			}
			if a.Background {
				return tool.Output{Text: fmt.Sprintf("The agent %s is %s. You are told when it ends.", one.ID, one.State), Detail: agentsapi.Detail{Agent: one.ID}}, nil
			}
			return s.wait(ctx, one.ID)
		}
		return plan, nil
	})
}

func (s subagents) kind(name string) (library.Agent, error) {
	kinds, err := s.kinds()
	if err != nil {
		return library.Agent{}, err
	}
	i := slices.IndexFunc(kinds, func(k library.Agent) bool { return k.Name == name })
	if i < 0 {
		return library.Agent{}, fmt.Errorf("there is no kind of agent %q; there are:%s", name, offered(kinds))
	}
	return kinds[i], nil
}

func (s subagents) wait(ctx context.Context, id agentsapi.SessionID) (tool.Output, error) {
	one, err := s.place.Agents.Wait(ctx, id)
	if err != nil {
		return tool.Output{Detail: agentsapi.Detail{Agent: id}}, err
	}
	return output(one)
}

// output is what a session is told of an agent that ended.
func output(one tool.Agent) (tool.Output, error) {
	out := tool.Output{Text: one.Report(), Detail: agentsapi.Detail{Agent: one.ID}}
	if one.State == tool.AgentFailed {
		return out, errors.New("the agent failed")
	}
	return out, nil
}

func (s subagents) lead() tool.Tool {
	return tool.Define(tool.Spec{
		Name: toolname.Agents, Description: "List the agents you started, wait for one, tell one something or cancel one. An agent goes by its id.",
		Parallel: true, Public: mcp.Public{Arguments: []string{"action", "id"}},
	}, func(_ context.Context, a leadArgs) (tool.Plan, error) {
		id := agentsapi.SessionID(a.ID)
		if a.Action != actionList && id == "" {
			return tool.Plan{}, errors.New("name the agent by its id")
		}
		plan := func(message string, do func(ctx context.Context) (tool.Output, error)) (tool.Plan, error) {
			return tool.Plan{
				Action: locale.Text(message, i18n.Str("agent", a.ID)), Claims: []tool.Claim{{Rule: ruleAgent, Effect: op.Read}},
				Run: func(ctx context.Context, _ func(string)) (tool.Output, error) { return do(ctx) },
			}, nil
		}
		switch a.Action {
		case actionList:
			return plan("agents-agent-list", func(ctx context.Context) (tool.Output, error) {
				all, err := s.place.Agents.List(ctx)
				if err != nil || len(all) == 0 {
					return tool.Output{Text: "You started none."}, err
				}
				lines := make([]string, len(all))
				for i, one := range all {
					lines[i] = fmt.Sprintf("%s: %s (%s), %s", one.ID, one.Title, one.Kind, one.State)
				}
				return tool.Output{Text: strings.Join(lines, "\n")}, nil
			})
		case actionWait:
			return plan("agents-agent-wait", func(ctx context.Context) (tool.Output, error) { return s.wait(ctx, id) })
		case actionTell:
			if strings.TrimSpace(a.Text) == "" {
				return tool.Plan{}, errors.New("there is nothing to tell it")
			}
			return plan("agents-agent-tell", func(ctx context.Context) (tool.Output, error) {
				one, err := s.place.Agents.Tell(ctx, id, a.Text)
				if err != nil {
					return tool.Output{}, err
				}
				return tool.Output{Text: fmt.Sprintf("It is told. It is %s.", one.State), Detail: agentsapi.Detail{Agent: id}}, nil
			})
		case actionCancel:
			return plan("agents-agent-cancel", func(ctx context.Context) (tool.Output, error) {
				one, err := s.place.Agents.Cancel(ctx, id)
				if err != nil {
					return tool.Output{}, err
				}
				return output(one)
			})
		}
		return tool.Plan{}, fmt.Errorf("there is no action %q", a.Action)
	})
}
