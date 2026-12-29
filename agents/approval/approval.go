// Package approval decides whether a call of the agents' tools may run: by
// the rules lys-mcp keeps to, and where they say so by the user.
package approval

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/mcp/toollist"
)

// Call is a call of a tool that waits to run.
type Call struct {
	// Scopes are the sessions whose allowances hold for it. The first one
	// takes what the user allows for the session.
	Scopes []agentsapi.SessionID
	ID     agentsapi.CallID
	Tool   string
	Args   json.RawMessage
	Public mcp.Public
	Plan   tool.Plan
}

// Ask puts an approval, which has no id yet, to the user.
type Ask func(ctx context.Context, approval agentsapi.Approval) (agentsapi.Decision, error)

// ErrDenied is a call that the user or a rule of theirs denied.
var ErrDenied = errors.New("denied")

// Judge judges calls.
type Judge struct {
	registry *mcp.Registry
	settings func() mcp.Settings
	env      xdg.Env
	home     string
	chats    *mcp.ChatScopes
}

// NewJudge judges by the settings there are at each call. It logs each
// refusal to logger, with the arguments that a tool says are public.
func NewJudge(settings func() mcp.Settings, env xdg.Env, logger mcp.Logger) *Judge {
	names := toollist.Groups()
	groups := make([]mcp.Group, len(names))
	for i, g := range names {
		groups[i].Name = g.Name
		for _, name := range g.Tools {
			groups[i].Tools = append(groups[i].Tools, mcp.Tool{Name: name})
		}
	}
	registry := mcp.NewRegistry(groups, settings(), confirmer{}, logger)
	registry.WaitForAnswers()
	home, _ := env.Home()
	return &Judge{registry: registry, settings: settings, env: env, home: home, chats: mcp.NewChatScopes()}
}

type questionKey struct{}

// question is the one question of a call, whatever number of its claims has
// to be asked about.
type question struct {
	call   Call
	rules  []string
	once   bool
	ask    Ask
	answer agentsapi.Decision
}

type confirmer struct{}

// Confirm implements mcp.Confirmer.
func (confirmer) Confirm(ctx context.Context, _, action string) (agentsapi.Decision, error) {
	q, ok := ctx.Value(questionKey{}).(*question)
	if !ok {
		return agentsapi.Deny, errors.New("a question of no call")
	}
	if q.answer != "" {
		return q.answer, nil
	}
	answer, err := q.ask(ctx, agentsapi.Approval{Call: q.call.ID, Tool: q.call.Tool, Action: action, Rules: q.rules, Once: q.once})
	if err != nil {
		return agentsapi.Deny, err
	}
	q.answer = answer
	return answer, nil
}

func ruleName(rule string) string { return mcp.AgentGroup + "_" + rule }

// Allow returns nil once every claim of the call is allowed, asking the user
// at most once. Another error than ErrDenied is a question that was never
// answered.
func (j *Judge) Allow(ctx context.Context, call Call, ask Ask) error {
	settings := j.settings()
	j.registry.SetSettings(settings)
	q := &question{call: call, ask: ask}
	chats := make([]*mcp.ChatPermissions, len(call.Scopes))
	for i, s := range call.Scopes {
		chats[i] = j.chats.For(string(s))
	}
	ctx = context.WithValue(mcp.WithPolicy(ctx, mcp.Policy{
		Settings: settings, Home: j.home, Client: agentsapi.Program, Chat: chats[0], Outer: chats[1:],
	}), questionKey{}, q)
	claimed := make([]mcp.Foreign, len(call.Plan.Claims))
	for i, c := range call.Plan.Claims {
		claimed[i] = mcp.Foreign{
			Tool: ruleName(c.Rule), Args: call.Args, Public: call.Public, Effect: c.Effect, Files: c.Files, Getenv: j.env,
			Action: cmp.Or(call.Plan.Action, call.Tool+" "+string(call.Args)), EachTime: c.EachTime,
		}
		q.once = q.once || c.EachTime
		if rule := claimed[i].Tool; c.Effect != op.Read && !slices.Contains(q.rules, rule) && j.registry.Asks(ctx, claimed[i]) {
			q.rules = append(q.rules, rule)
		}
	}
	for _, c := range claimed {
		_, failure := j.registry.Judge(ctx, c)
		switch {
		case failure == nil:
		case ctx.Err() != nil:
			return context.Cause(ctx)
		case errors.Is(failure, mcp.ErrUnconfirmed):
			return failure
		case q.answer == agentsapi.Deny:
			return fmt.Errorf("the user %w it", ErrDenied)
		default:
			return fmt.Errorf("%w by a rule of the user: %w", ErrDenied, failure)
		}
	}
	return nil
}
