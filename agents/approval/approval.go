// Package approval decides whether a call of the agents' tools may run: by
// the rules lys-mcp keeps to, and where they say so by the user.
package approval

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/mcp/toollist"
)

// Scope is a session or a project whose allowances hold for a call.
type Scope struct {
	name string
	kept agentsapi.WorkspaceID
}

// OfProject is the scope of a project. What is allowed for it is kept.
func OfProject(id agentsapi.WorkspaceID) Scope { return Scope{name: "project/" + string(id), kept: id} }

// OfSession is the scope of a session. What is allowed for it is so as long as
// the judge is there.
func OfSession(id agentsapi.SessionID) Scope { return Scope{name: "session/" + string(id)} }

// OfPeer is the scope of what a session does at the word of another.
func OfPeer(id, peer agentsapi.SessionID) Scope {
	return Scope{name: "session/" + string(id) + "/" + string(peer)}
}

// Call is a call of a tool that waits to run.
type Call struct {
	// Scopes are those whose allowances hold for it. The first one takes what
	// the user allows from then on.
	Scopes []Scope
	// Standing holds for this call beside what was allowed in the Scopes.
	Standing []Standing
	ID       agentsapi.CallID
	Tool     string
	Args     json.RawMessage
	Public   mcp.Public
	Plan     tool.Plan
}

// Standing is a rule of a tool.Claim that need not be asked about, for files in
// the folders.
type Standing struct {
	Rule    string
	Folders []string
}

func (c Call) action() string { return cmp.Or(c.Plan.Action, c.Tool+" "+string(c.Args)) }

// Ask puts an approval, which has no id yet, to the user.
type Ask func(ctx context.Context, approval agentsapi.Approval) (agentsapi.Decision, error)

// ErrDenied is a call that the user or a rule of theirs denied.
var ErrDenied = errors.New("denied")

// Moot is a call that nobody was asked about, as it cannot be made.
type Moot struct{ Why error }

func (e *Moot) Error() string { return "nobody was asked: " + e.Why.Error() }

// Unwrap is why it cannot.
func (e *Moot) Unwrap() error { return e.Why }

// Kept keeps what is allowed in the projects.
type Kept interface {
	Allowances(ctx context.Context, id agentsapi.WorkspaceID) ([]agentsapi.Allowance, error)
	AddAllowances(ctx context.Context, id agentsapi.WorkspaceID, allowed []agentsapi.Allowance) error
}

// Deps is what a Judge works with.
type Deps struct {
	// Settings are read at each call.
	Settings func() mcp.Settings
	Env      xdg.Env
	Logger   mcp.Logger
	Kept     Kept
	// NewID makes an id nothing else has.
	NewID func() string
}

// Judge judges calls.
type Judge struct {
	deps     Deps
	registry *mcp.Registry
	home     string
	chats    *mcp.ChatScopes

	mu sync.Mutex
	// read are the projects whose allowances chats has.
	read map[agentsapi.WorkspaceID]bool
}

// NewJudge logs each refusal to the logger of deps, with the arguments that a
// tool says are public.
func NewJudge(deps Deps) *Judge {
	names := toollist.Groups()
	groups := make([]mcp.Group, len(names))
	for i, g := range names {
		groups[i].Name = g.Name
		for _, name := range g.Tools {
			groups[i].Tools = append(groups[i].Tools, mcp.Tool{Name: name})
		}
	}
	registry := mcp.NewRegistry(groups, deps.Settings(), confirmer{}, deps.Logger)
	registry.WaitForAnswers()
	home, _ := deps.Env.Home()
	return &Judge{deps: deps, registry: registry, home: home, chats: mcp.NewChatScopes(), read: map[agentsapi.WorkspaceID]bool{}}
}

// Forget has what is allowed in a project read anew.
func (j *Judge) Forget(id agentsapi.WorkspaceID) {
	j.mu.Lock()
	defer j.mu.Unlock()
	delete(j.read, id)
	j.chats.Drop(OfProject(id).name)
}

// allowed is what is allowed in a scope.
func (j *Judge) allowed(ctx context.Context, s Scope) (*mcp.ChatPermissions, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	chat := j.chats.For(s.name)
	if s.kept == "" || j.read[s.kept] {
		return chat, nil
	}
	kept, err := j.deps.Kept.Allowances(ctx, s.kept)
	if err != nil {
		return nil, err
	}
	for _, a := range kept {
		chat.Allow(a.Rule, a.Folders...)
	}
	j.read[s.kept] = true
	return chat, nil
}

type questionKey struct{}

// question is the one question of a call, whatever number of its claims has
// to be asked about.
type question struct {
	judge  *Judge
	call   Call
	always []agentsapi.Grant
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
	if q.answer == "" {
		answer, err := q.put(ctx, action)
		if err != nil {
			return agentsapi.Deny, err
		}
		q.answer = answer
	}
	return q.answer, nil
}

func (q *question) put(ctx context.Context, action string) (agentsapi.Decision, error) {
	a := agentsapi.Approval{Call: q.call.ID, Tool: q.call.Tool, Action: op.Visible(q.call.action()), Always: q.always}
	if q.call.Plan.Shows != nil {
		var err error
		if a.Detail, err = q.call.Plan.Shows(ctx); err != nil {
			return agentsapi.Deny, &Moot{err}
		}
	}
	more, _ := strings.CutPrefix(action, op.Clean(q.call.action()))
	d := &a.Detail
	d.Note = strings.TrimSpace(d.Note + "\n" + strings.TrimSpace(more))
	for _, text := range []*string{&d.Note, &d.Command, &d.Dir, &d.Path, &d.Diff} {
		*text = op.Visible(*text)
	}
	answer, err := q.ask(ctx, a)
	if err != nil {
		return agentsapi.Deny, err
	}
	project := q.call.Scopes[0].kept
	if answer != agentsapi.AllowAlways || project == "" || len(q.always) == 0 {
		return answer, nil
	}
	allowed := make([]agentsapi.Allowance, len(q.always))
	for i, g := range q.always {
		allowed[i] = agentsapi.Allowance{ID: agentsapi.AllowanceID(q.judge.deps.NewID()), Grant: g}
	}
	return answer, q.judge.deps.Kept.AddAllowances(context.WithoutCancel(ctx), project, allowed)
}

func ruleName(rule string) string { return mcp.AgentGroup + "_" + rule }

// granted is all that a permission for a claim allows.
func granted(c tool.Claim, folders []string) agentsapi.Grant {
	g := agentsapi.Grant{Rule: ruleName(c.Rule), Says: c.Allows}
	if g.Says == "" {
		g.Says = locale.Text("agents-always-rule", i18n.Str("rule", g.Rule))
	}
	if len(folders) > 0 {
		g.Folders = folders
		g.Says = locale.Text("agents-always-in", i18n.Str("what", g.Says), i18n.Str("folders", strings.Join(folders, ", ")))
	}
	g.Says = op.Visible(g.Says)
	return g
}

// Allow returns nil once every claim of the call is allowed, asking the user
// at most once. Another error than ErrDenied is a question that was never
// answered, or with Moot never asked.
func (j *Judge) Allow(ctx context.Context, call Call, ask Ask) error {
	settings := j.deps.Settings()
	j.registry.SetSettings(settings)
	q := &question{judge: j, call: call, ask: ask}
	chats := make([]*mcp.ChatPermissions, len(call.Scopes))
	for i, s := range call.Scopes {
		var err error
		if chats[i], err = j.allowed(ctx, s); err != nil {
			return err
		}
	}
	standing := mcp.NewChatPermissions("")
	for _, s := range call.Standing {
		standing.Allow(ruleName(s.Rule), s.Folders...)
	}
	ctx = context.WithValue(mcp.WithPolicy(ctx, mcp.Policy{
		Settings: settings, Home: j.home, Client: agentsapi.Program, Chat: chats[0], Outer: append(chats[1:], standing),
	}), questionKey{}, q)
	claimed := make([]mcp.Foreign, len(call.Plan.Claims))
	eachTime := false
	for i, c := range call.Plan.Claims {
		claimed[i] = mcp.Foreign{
			Tool: ruleName(c.Rule), Args: call.Args, Public: call.Public, Effect: c.Effect, Files: c.Files, Getenv: j.deps.Env,
			Action: call.action(), EachTime: c.EachTime, TellsFolders: true,
		}
		reach, asked := j.registry.Asks(ctx, claimed[i])
		eachTime = eachTime || reach.EachTime
		if g := granted(c, reach.Folders); asked && !slices.ContainsFunc(q.always, func(o agentsapi.Grant) bool { return reflect.DeepEqual(o, g) }) {
			q.always = append(q.always, g)
		}
	}
	if eachTime {
		q.always = nil
	}
	for _, c := range claimed {
		_, failure := j.registry.Judge(ctx, c)
		var moot *Moot
		switch {
		case failure == nil:
		case ctx.Err() != nil:
			return context.Cause(ctx)
		case errors.As(failure, &moot):
			return moot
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
