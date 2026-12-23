package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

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
	// unheeded tells what of the saved policy has no effect, empty for
	// nothing. Nobody knows what it was to keep off, so every call asks.
	unheeded string
}

func NewRegistry(groups []Group, settings Settings, confirmer Confirmer, logger Logger) *Registry {
	r := &Registry{
		groups: groups, confirmer: confirmer, logger: logger,
		opts: registryOptions{ConfirmTimeout: 2 * time.Minute, Now: time.Now},
	}
	r.SetSettings(settings)
	return r
}

func (r *Registry) SetSettings(settings Settings) {
	r.mu.Lock()
	r.settings = settings
	r.rebuildLocked()
	unheeded := r.unheeded
	r.mu.Unlock()
	if unheeded != "" && r.logger != nil {
		r.logger.Logf("mcp policy: %s", unheeded)
	}
}

func (r *Registry) SetConfirmer(c Confirmer) {
	r.mu.Lock()
	r.confirmer = c
	r.mu.Unlock()
}

func (r *Registry) rebuildLocked() {
	r.tools = map[string]Tool{}
	var groups, tools []string
	for _, g := range r.groups {
		groups = append(groups, g.Name())
		allowed := r.settings.GroupAllowed(g.Name())
		for _, t := range g.Tools() {
			tools = append(tools, t.Name)
			if allowed && r.settings.ToolAllowed(t.Name) {
				r.tools[t.Name] = t
			}
		}
	}
	r.unheeded = r.settings.unheeded(groups, tools)
}

func (r *Registry) Tools() []Tool {
	r.mu.RLock()
	settings := r.settings
	r.mu.RUnlock()
	var out []Tool
	for _, g := range r.groups {
		if !settings.GroupAllowed(g.Name()) {
			continue
		}
		for _, t := range g.Tools() {
			if settings.ToolAllowed(t.Name) {
				out = append(out, t)
			}
		}
	}
	return out
}

func (r *Registry) Resources(ctx context.Context, policy Policy) []Resource {
	r.mu.RLock()
	settings := r.settings
	r.mu.RUnlock()
	var out []Resource
	for _, g := range r.groups {
		if !settings.GroupAllowed(g.Name()) {
			continue
		}
		resources := g.Resources()
		if lister, ok := g.(ResourceLister); ok {
			if more, err := lister.ListResources(ctx); err == nil {
				resources = append(resources, more...)
			}
		}
		for _, res := range resources {
			if !resourceAllowed(policy, res) {
				continue
			}
			out = append(out, res)
		}
	}
	return out
}

func resourceAllowed(p Policy, res Resource) bool {
	if res.Account != "" && !p.AccountAllowed(res.Account) {
		return false
	}
	if res.Folder != "" && !p.FolderAllowed(res.Folder) {
		return false
	}
	if res.Path != "" && !p.PathAllowed(res.Path) {
		return false
	}
	if res.App != "" && !p.AppAllowed(res.App) {
		return false
	}
	return true
}

type Outcome string

const (
	OutcomeOK      Outcome = "ok"
	OutcomeError   Outcome = "error"
	OutcomeDenied  Outcome = "denied"
	OutcomeTimeout Outcome = "timeout"
)

// Call calls tool with args once the rules admit it, and the call that it
// routes to.
func (r *Registry) Call(ctx context.Context, tool string, args json.RawMessage) (Result, Outcome, error) {
	ctx = WithPolicy(ctx, PolicyOf(ctx))
	t, c, outcome, err := r.admit(ctx, tool, args)
	if err != nil {
		return Result{}, outcome, err
	}
	if route := c.route; route != nil {
		other, routed, outcome, err := r.admit(ctx, route.Tool, route.Args)
		if err != nil {
			return Result{}, outcome, err
		}
		if route.Replaces {
			t, c, args = other, routed, route.Args
		}
	}
	res, err := c.run(ctx)
	if err != nil {
		r.logCall(t, args, OutcomeError, t.Public.reason(err))
		return Result{}, OutcomeError, err
	}
	r.logCall(t, args, OutcomeOK, "")
	return res, OutcomeOK, nil
}

// asks reports an effect that the user is always asked about: a destructive
// one, and one that is not declared.
func asks(effect op.Effect) bool { return effect != op.Read && effect != op.Write }

// admit is the call of the tool called tool when the settings, the scopes
// and the user allow it with args, else what refused it.
func (r *Registry) admit(ctx context.Context, tool string, args json.RawMessage) (Tool, call, Outcome, error) {
	r.mu.RLock()
	settings, confirmer, unheeded := r.settings, r.confirmer, r.unheeded
	t, ok := r.tools[tool]
	r.mu.RUnlock()
	if !ok {
		err := fmt.Errorf("%w: %s", ErrUnknownTool, tool)
		r.logCall(Tool{Name: tool, Public: &Public{}}, args, OutcomeError, err.Error())
		return Tool{}, call{}, OutcomeError, err
	}
	c, err := t.call(args)
	if err != nil {
		r.logCall(t, args, OutcomeError, t.Public.reason(err))
		return Tool{}, call{}, OutcomeError, err
	}
	policy := PolicyOf(ctx)
	repeated := t.Public.Mask(tool, args)
	refuse := func(outcome Outcome, reason string, err error) (Tool, call, Outcome, error) {
		policy.AuditDecision(tool, dialogqueueipc.Deny, outcome, repeated)
		r.logCall(t, args, outcome, reason)
		return Tool{}, call{}, outcome, err
	}
	if err := checkScopes(policy, t, args); err != nil {
		return refuse(OutcomeDenied, t.Public.reason(err), err)
	}
	byItself := c.route == nil && (unheeded != "" || asks(t.Effect))
	if !byItself && c.question == "" && !settings.NeedsConfirm(tool) {
		policy.AuditDecision(tool, dialogqueueipc.AllowOnce, OutcomeOK, repeated)
		return t, c, OutcomeOK, nil
	}
	if policy.ChatAllowed(tool) {
		policy.AuditDecision(tool, dialogqueueipc.AllowChat, OutcomeOK, repeated)
		return t, c, OutcomeOK, nil
	}
	if confirmer == nil {
		err := errors.New("confirmation unavailable: no shell dialog")
		return refuse(OutcomeDenied, err.Error(), err)
	}
	if unheeded != "" {
		c.action += "\n\n" + unheeded
	}
	confirmCtx, cancel := context.WithTimeout(ctx, r.opts.ConfirmTimeout)
	defer cancel()
	decision, err := confirmer.Confirm(confirmCtx, tool, c.action)
	if err != nil {
		outcome, what := OutcomeDenied, "unavailable"
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(confirmCtx.Err(), context.DeadlineExceeded) {
			outcome, what = OutcomeTimeout, "timed out"
		}
		err = fmt.Errorf("confirmation %s: %w", what, err)
		return refuse(outcome, err.Error(), err)
	}
	if err := policy.RecordDecision(tool, decision, repeated); err != nil {
		r.logCall(t, args, OutcomeDenied, err.Error())
		return Tool{}, call{}, OutcomeDenied, err
	}
	if decision == dialogqueueipc.Deny {
		err := errors.New("denied by user")
		r.logCall(t, args, OutcomeDenied, err.Error())
		return Tool{}, call{}, OutcomeDenied, err
	}
	return t, c, OutcomeOK, nil
}

// The scopes of the policy: what an argument names that a rule can keep off.
const (
	scopeAccount = "account"
	scopeFolder  = "folder"
	scopePath    = "path"
	scopeApp     = "app"
)

func checkScopes(policy Policy, t Tool, args json.RawMessage) error {
	if len(t.ScopeArgs) == 0 || len(args) == 0 {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(args, &m); err != nil {
		return nil
	}
	for name, v := range m {
		kind := t.scopeOf(name)
		for _, item := range stringValues(v) {
			if item == "" {
				continue
			}
			switch kind {
			case scopeAccount:
				if !policy.AccountAllowed(item) {
					return Unknown(scopeAccount, item)
				}
			case scopeFolder:
				if !policy.FolderAllowed(item) {
					return Unknown(scopeFolder, item)
				}
			case scopePath:
				if !policy.PathAllowed(item) {
					return Unknown(scopePath, item)
				}
			case scopeApp:
				if !policy.AppAllowed(item) {
					return Unknown(scopeApp, item)
				}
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

func buildAction(t Tool, args json.RawMessage) string {
	if t.Summary != nil {
		if s := t.Summary(args); s != "" {
			return s
		}
	}
	if len(args) == 0 || string(args) == "null" {
		return t.Name
	}
	return t.Name + " " + string(RedactArgs(t.Name, args))
}

func (r *Registry) logCall(t Tool, args json.RawMessage, outcome Outcome, reason string) {
	if r.logger == nil {
		return
	}
	argText := t.Public.Mask(t.Name, args)
	if reason != "" {
		r.logger.Logf("mcp call tool=%s args=%s outcome=%s error=%q", t.Name, argText, outcome, reason)
		return
	}
	r.logger.Logf("mcp call tool=%s args=%s outcome=%s", t.Name, argText, outcome)
}

func IsSecretTool(tool string) bool {
	return strings.HasPrefix(tool, "secrets.") || strings.Contains(tool, "password") || strings.Contains(tool, "secret")
}

func RedactArgs(tool string, args json.RawMessage) Masked {
	if len(args) == 0 || string(args) == "null" {
		return "{}"
	}
	var v any
	if err := json.Unmarshal(args, &v); err != nil {
		return "[unreadable]"
	}
	v = redactValue("", v, IsSecretTool(tool))
	b, err := json.Marshal(v)
	if err != nil {
		return "[unreadable]"
	}
	return masked(b)
}

func redactValue(key string, v any, all bool) any {
	k := strings.ToLower(key)
	if all || strings.Contains(k, "body") || strings.Contains(k, "text") || strings.Contains(k, "html") ||
		strings.Contains(k, "password") || strings.Contains(k, "secret") || strings.Contains(k, "token") ||
		strings.Contains(k, "value") || strings.Contains(k, "content") || strings.Contains(k, "data") {
		switch x := v.(type) {
		case string:
			if x == "" {
				return ""
			}
			return redacted
		case []any:
			return fmt.Sprintf("[%d items redacted]", len(x))
		default:
			if v != nil {
				return redacted
			}
		}
	}
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k2, v2 := range x {
			out[k2] = redactValue(k2, v2, all)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = redactValue(key, e, all)
		}
		return out
	default:
		return v
	}
}

func (r *Registry) ReadResource(ctx context.Context, uri string) (Result, Outcome, error) {
	policy := PolicyOf(ctx)
	r.mu.RLock()
	settings := r.settings
	r.mu.RUnlock()
	for _, g := range r.groups {
		if !settings.GroupAllowed(g.Name()) {
			continue
		}
		for _, res := range g.Resources() {
			if res.URI == uri {
				if !resourceAllowed(policy, res) {
					err := Unknown("resource", uri)
					r.logCall(Tool{Name: "resource:" + uri}, nil, OutcomeDenied, err.Error())
					return Result{}, OutcomeDenied, err
				}
				result, err := res.Read(WithPolicy(ctx, policy))
				if err != nil {
					return Result{}, OutcomeError, err
				}
				return result, OutcomeOK, nil
			}
		}
		if reader, ok := g.(ResourceReader); ok {
			result, err := reader.ReadResource(WithPolicy(ctx, policy), uri)
			if err == nil {
				return result, OutcomeOK, nil
			}
			if !errors.Is(err, ErrNotFound) {
				return Result{}, OutcomeError, err
			}
		}
	}
	return Result{}, OutcomeError, fmt.Errorf("%w: %s", ErrNotFound, uri)
}

var ErrNotFound = errors.New("not found")
