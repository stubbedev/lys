package mcp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

type Confirmer interface {
	Confirm(ctx context.Context, tool, action string) (dialogqueueipc.Decision, error)
}

type Logger interface {
	Logf(format string, args ...any)
}

type registryOptions struct {
	// ConfirmTimeout is how long a question waits for its answer, 0 for as
	// long as the call does.
	ConfirmTimeout time.Duration
	Now            func() time.Time
}

type Registry struct {
	groups    []Group
	settings  Settings
	confirmer Confirmer
	logger    Logger
	opts      registryOptions

	mu    sync.RWMutex
	tools map[string]Tool
	// unheeded tells what of the saved policy has no effect, nothing for
	// nothing. Nobody knows what it was to keep off, so every call asks.
	unheeded locale.Text
}

func NewRegistry(groups []Group, settings Settings, confirmer Confirmer, logger Logger) *Registry {
	r := &Registry{
		groups: groups, confirmer: confirmer, logger: logger,
		opts: registryOptions{ConfirmTimeout: 2 * time.Minute, Now: time.Now},
	}
	r.SetSettings(settings)
	return r
}

// WaitForAnswers leaves each question open for as long as its call waits. It
// is for a program that asks in its own windows, and is called before the
// registry is shared.
func (r *Registry) WaitForAnswers() { r.opts.ConfirmTimeout = 0 }

func (r *Registry) SetSettings(settings Settings) {
	r.mu.Lock()
	r.settings = settings
	before := unheededText(r.unheeded)
	r.rebuildLocked()
	unheeded := unheededText(r.unheeded)
	r.mu.Unlock()
	if unheeded != "" && unheeded != before && r.logger != nil {
		r.logger.Logf("mcp policy: %s", unheeded)
	}
}

func (r *Registry) rebuildLocked() {
	r.tools = map[string]Tool{}
	var groups, tools []string
	for _, g := range r.groups {
		groups = append(groups, g.Name)
		allowed := r.settings.GroupAllowed(g.Name)
		for _, t := range g.Tools {
			tools = append(tools, t.Name)
			if allowed && r.settings.ToolAllowed(t.Name) {
				r.tools[t.Name] = t
			}
		}
	}
	r.unheeded = r.settings.unheeded(groups, tools)
}

// Groups is the groups with a tool that the rules allow, and those tools.
func (r *Registry) Groups() []Group {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var allowed []Group
	for _, g := range r.groups {
		tools := make([]Tool, 0, len(g.Tools))
		for _, t := range g.Tools {
			if _, ok := r.tools[t.Name]; ok {
				tools = append(tools, t)
			}
		}
		if g.Tools = tools; len(tools) > 0 {
			allowed = append(allowed, g)
		}
	}
	return allowed
}

// Tools is every tool that the rules allow.
func (r *Registry) Tools() []Tool {
	var tools []Tool
	for _, g := range r.Groups() {
		tools = append(tools, g.Tools...)
	}
	return tools
}

type Outcome string

const (
	OutcomeOK      Outcome = "ok"
	OutcomeError   Outcome = "error"
	OutcomeDenied  Outcome = "denied"
	OutcomeTimeout Outcome = "timeout"
)

// ErrUnconfirmed is a call that asks while there is nobody to ask.
var ErrUnconfirmed = errors.New("confirmation unavailable")

// ToolFailure is a call that was refused or that failed.
type ToolFailure struct {
	Outcome Outcome
	Err     error
}

func (e *ToolFailure) Error() string { return e.Err.Error() }
func (e *ToolFailure) Unwrap() error { return e.Err }

// admitted is a call that the rules and the user let through.
type admitted struct {
	tool Tool
	call call
	args json.RawMessage
	// decision is what let it through.
	decision dialogqueueipc.Decision
}

// Call calls tool with args once the rules admit it, and the call that it
// routes to.
func (r *Registry) Call(ctx context.Context, tool string, args json.RawMessage) (Result, Outcome, error) {
	ctx = WithPolicy(ctx, PolicyOf(ctx))
	a, outcome, err := r.admit(ctx, tool, args)
	if err != nil {
		return Result{}, outcome, err
	}
	res, err := a.call.run(ctx)
	if err != nil {
		r.logCall(a.tool, a.args, OutcomeError, a.tool.Public.reason(err))
		return Result{}, OutcomeError, err
	}
	r.logCall(a.tool, a.args, OutcomeOK, "")
	return res, OutcomeOK, nil
}

// AgentGroup is the group of the tools of lys' own coding agents. A rule for
// one of them is heeded wherever the rules are read, though no tool here goes
// by it.
const AgentGroup = "agent"

// Foreign is a call that another program makes.
type Foreign struct {
	Tool string
	Args json.RawMessage
	// Public is what may be repeated of it.
	Public Public
	// Effect is what the call does, as far as its program tells. The user is
	// always asked about one that is not declared.
	Effect op.Effect
	// Files are the files it is known to touch, by absolute paths, and Getenv
	// the environment that says which of them are the user's settings.
	Files  op.Files
	Getenv func(string) string
	// Action tells the user what the call does, empty for its name and
	// arguments.
	Action string
	// EachTime has the user asked whatever they allowed before, for a call
	// whose name does not tell what it does.
	EachTime bool
	// TellsFolders says that its program tells the user of the Folders of its
	// Reach by itself.
	TellsFolders bool
}

func (f Foreign) extent(known bool) extent {
	var e extent
	if len(f.Files.Reads)+len(f.Files.Changes) > 0 {
		e = extentOf(f.Files, f.Getenv)
	}
	e.eachTime, e.told = e.eachTime || known || f.EachTime, f.TellsFolders
	return e
}

// refusedFile is the refusal of the first file of the call that the rules
// keep off, nil for none.
func (f Foreign) refusedFile(limits op.Limits) error {
	for _, path := range slices.Concat(f.Files.Reads, f.Files.Changes) {
		if err := limits.Require(op.Tree, path); err != nil {
			return err
		}
	}
	return nil
}

// Judge is what the rules and the user say to a call that another program
// makes. One that a tool here could make is judged as that tool's. Of any
// other the rules know what Foreign tells; it is asked about each time when a
// tool here goes by its name.
func (r *Registry) Judge(ctx context.Context, f Foreign) (dialogqueueipc.Decision, *ToolFailure) {
	ctx = WithPolicy(ctx, PolicyOf(ctx))
	policy := PolicyOf(ctx)
	rules, own, known := r.rulesFor(f.Tool)
	refused := ErrPolicyDenied
	if rules.settings.ToolAllowed(f.Tool) {
		refused = f.refusedFile(policy.Limits())
	}
	if refused != nil {
		policy.AuditDecision(f.Tool, dialogqueueipc.Deny, OutcomeDenied, f.Public.Mask(f.Args))
		return dialogqueueipc.Deny, &ToolFailure{Outcome: OutcomeDenied, Err: refused}
	}
	text := op.Clean(cmp.Or(f.Action, f.Tool+" "+string(f.Args)))
	judged := admitted{tool: Tool{Name: f.Tool, Effect: f.Effect, Public: f.Public}, args: f.Args, call: call{
		action: text, details: text,
		extent: func(context.Context) (extent, error) { return f.extent(known), nil },
		say:    sayIn(locale.Desktop),
	}}
	if known {
		if c, err := own.begin(f.Args); err == nil {
			judged.tool, judged.call = own, c
		}
	}
	a, outcome, err := r.follow(ctx, rules, judged)
	if err != nil {
		return dialogqueueipc.Deny, &ToolFailure{Outcome: outcome, Err: err}
	}
	return a.decision, nil
}

// Reach is how far the permission of a chat for a call goes.
type Reach struct {
	// EachTime says that none does: the user is asked each time.
	EachTime bool
	// Folders are those it may change files in and below.
	Folders []string
}

// Asks reports whether the user would be asked about f, as the rules are and
// after what they allowed, and how far a permission would go.
func (r *Registry) Asks(ctx context.Context, f Foreign) (Reach, bool) {
	rules, own, known := r.rulesFor(f.Tool)
	effect := f.Effect
	if known {
		effect = own.Effect
	}
	reach := f.extent(known)
	_, settled := rules.settled(PolicyOf(ctx), f.Tool, rules.unheeded != nil || asks(effect), reach)
	return Reach{EachTime: reach.eachTime, Folders: reach.folders()}, !settled
}

// unheededText is what unheeded says in English, for the log.
func unheededText(unheeded locale.Text) string { return locale.In(unheeded, locale.English()) }

// asks reports an effect that the user is always asked about: a destructive
// one, and one that is not declared.
func asks(effect op.Effect) bool { return effect != op.Read && effect != op.Write }

// rules is what a call is judged by.
type rules struct {
	settings  Settings
	confirmer Confirmer
	unheeded  locale.Text
}

// settled is the decision on a call of the tool called name that needs no
// question, false when the user is to be asked. One that asks byItself does so
// whatever the rules say of its name.
func (r rules) settled(policy Policy, name string, byItself bool, reach extent) (dialogqueueipc.Decision, bool) {
	switch {
	case !byItself && !reach.eachTime && !r.settings.NeedsConfirm(name):
		return dialogqueueipc.AllowOnce, true
	case !reach.eachTime && policy.ChatAllowed(name, reach.changes...):
		return dialogqueueipc.AllowChat, true
	}
	return dialogqueueipc.Deny, false
}

// rulesFor is the rules there are, and the tool called tool while they allow
// one.
func (r *Registry) rulesFor(tool string) (rules, Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[tool]
	return rules{settings: r.settings, confirmer: r.confirmer, unheeded: r.unheeded}, t, ok
}

// admit is the call of the tool called tool when the rules and the user allow
// it with args, else what refused it.
func (r *Registry) admit(ctx context.Context, tool string, args json.RawMessage) (admitted, Outcome, error) {
	rules, t, ok := r.rulesFor(tool)
	if !ok {
		err := fmt.Errorf("%w: %s", ErrUnknownTool, tool)
		r.logCall(Tool{Name: tool}, args, OutcomeError, err.Error())
		return admitted{}, OutcomeError, err
	}
	c, err := t.begin(args)
	if err != nil {
		r.logCall(t, args, OutcomeError, t.Public.reason(err))
		return admitted{}, OutcomeError, err
	}
	return r.follow(ctx, rules, admitted{tool: t, call: c, args: args})
}

// follow decides on a and then on the call that it routes to.
func (r *Registry) follow(ctx context.Context, rules rules, a admitted) (admitted, Outcome, error) {
	outcome, err := r.decide(ctx, rules, &a)
	if err != nil || a.call.route == nil {
		return a, outcome, err
	}
	other, outcome, err := r.admit(ctx, a.call.route.Tool, a.call.route.Args)
	if err != nil || a.call.route.Replaces {
		return other, outcome, err
	}
	if other.decision == dialogqueueipc.AllowOnce {
		a.decision = other.decision
	}
	return a, outcome, nil
}

// decide is whether the rules, the scopes and the user allow a, and by which
// decision.
func (r *Registry) decide(ctx context.Context, rules rules, a *admitted) (Outcome, error) {
	policy, t, c := PolicyOf(ctx), a.tool, a.call
	repeated := t.Public.Mask(a.args)
	refuse := func(outcome Outcome, reason string, err error) (Outcome, error) {
		policy.AuditDecision(t.Name, dialogqueueipc.Deny, outcome, repeated)
		r.logCall(t, a.args, outcome, reason)
		return outcome, err
	}
	if err := checkScopes(policy, t, a.args); err != nil {
		return refuse(OutcomeDenied, t.Public.reason(err), err)
	}
	reach, err := c.extent(ctx)
	if err != nil {
		r.logCall(t, a.args, OutcomeError, t.Public.reason(err))
		return OutcomeError, err
	}
	byItself := c.question != "" || c.route == nil && (rules.unheeded != nil || asks(t.Effect))
	if decision, ok := rules.settled(policy, t.Name, byItself, reach); ok {
		a.decision = decision
		policy.AuditDecision(t.Name, a.decision, OutcomeOK, repeated)
		return OutcomeOK, nil
	}
	asked, folders := ctx, reach.folders()
	switch {
	case reach.eachTime:
		c.action = cmp.Or(reach.question, c.action)
		if c.details != c.action {
			c.action += "\n\n" + c.details
		}
		once := policy
		once.Chat = nil
		asked = WithPolicy(ctx, once)
	case policy.Chat != nil && len(folders) > 0 && !reach.told:
		c.action += "\n\n" + c.say(locale.Say("mcp-chat-folders", locale.Str("tool", t.Name), locale.Str("folders", strings.Join(folders, ", "))))
	}
	if c.subject != nil {
		subject, err := c.subject(ctx)
		if err != nil {
			r.logCall(t, a.args, OutcomeError, t.Public.reason(err))
			return OutcomeError, err
		}
		if subject != "" {
			c.action += "\n\n" + c.say(locale.Say("mcp-subject", locale.Str("subject", subject)))
		}
	}
	if rules.confirmer == nil {
		err := fmt.Errorf("%w: no shell dialog", ErrUnconfirmed)
		return refuse(OutcomeDenied, err.Error(), err)
	}
	if rules.unheeded != nil {
		c.action += "\n\n" + c.say(rules.unheeded)
	}
	confirmCtx, cancel := asked, context.CancelFunc(func() {})
	if r.opts.ConfirmTimeout > 0 {
		confirmCtx, cancel = context.WithTimeout(asked, r.opts.ConfirmTimeout)
	}
	defer cancel()
	decision, err := rules.confirmer.Confirm(confirmCtx, t.Name, c.action)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(confirmCtx.Err(), context.DeadlineExceeded) {
			err = fmt.Errorf("confirmation timed out: %w", err)
			return refuse(OutcomeTimeout, err.Error(), err)
		}
		err = fmt.Errorf("%w: %w", ErrUnconfirmed, err)
		return refuse(OutcomeDenied, err.Error(), err)
	}
	if reach.eachTime && decision == dialogqueueipc.AllowChat {
		decision = dialogqueueipc.AllowOnce
	}
	if err := policy.RecordDecision(t.Name, decision, repeated, folders...); err != nil {
		r.logCall(t, a.args, OutcomeDenied, err.Error())
		return OutcomeDenied, err
	}
	if decision == dialogqueueipc.Deny {
		err := errors.New("denied by user")
		r.logCall(t, a.args, OutcomeDenied, err.Error())
		return OutcomeDenied, err
	}
	a.decision = decision
	return OutcomeOK, nil
}

func checkScopes(policy Policy, t Tool, args json.RawMessage) error {
	if len(t.ScopeArgs) == 0 || len(args) == 0 {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(args, &m); err != nil {
		return nil
	}
	limits := policy.Limits()
	for name, v := range m {
		scope := t.scopeOf(name)
		if scope == "" {
			continue
		}
		for _, item := range stringValues(v) {
			if err := limits.Require(scope, item); err != nil {
				return err
			}
		}
	}
	return nil
}

func stringValues(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func (r *Registry) logCall(t Tool, args json.RawMessage, outcome Outcome, reason string) {
	if r.logger == nil {
		return
	}
	argText := t.Public.Mask(args)
	if reason != "" {
		r.logger.Logf("mcp call tool=%s args=%s outcome=%s error=%q", t.Name, argText, outcome, reason)
		return
	}
	r.logger.Logf("mcp call tool=%s args=%s outcome=%s", t.Name, argText, outcome)
}
