package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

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

	mu           sync.RWMutex
	tools        map[string]Tool
	groupsByName map[string]Group
}

func NewRegistry(groups []Group, settings Settings, confirmer Confirmer, logger Logger) *Registry {
	r := &Registry{
		groups: groups, settings: settings, confirmer: confirmer, logger: logger,
		opts:  registryOptions{ConfirmTimeout: 2 * time.Minute, Now: time.Now},
		tools: map[string]Tool{}, groupsByName: map[string]Group{},
	}
	r.rebuild()
	return r
}

func (r *Registry) SetSettings(settings Settings) {
	r.mu.Lock()
	r.settings = settings
	r.rebuildLocked()
	r.mu.Unlock()
}

func (r *Registry) SetConfirmer(c Confirmer) {
	r.mu.Lock()
	r.confirmer = c
	r.mu.Unlock()
}

func (r *Registry) rebuild() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rebuildLocked()
}

func (r *Registry) rebuildLocked() {
	r.tools = map[string]Tool{}
	r.groupsByName = map[string]Group{}
	for _, g := range r.groups {
		if !r.settings.GroupAllowed(g.Name()) {
			continue
		}
		r.groupsByName[g.Name()] = g
		for _, t := range g.Tools() {
			if !r.settings.ToolAllowed(t.Name) {
				continue
			}
			r.tools[t.Name] = t
		}
	}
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
	t, outcome, err := r.admit(ctx, tool, args)
	if err != nil {
		return Result{}, outcome, err
	}
	if t.Route != nil {
		route, err := t.Route(args)
		if err != nil {
			r.logCall(tool, args, OutcomeError, err)
			return Result{}, OutcomeError, err
		}
		if route != nil {
			other, outcome, err := r.admit(ctx, route.Tool, route.Args)
			if err != nil {
				return Result{}, outcome, err
			}
			if route.Replaces {
				t, args = other, route.Args
			}
		}
	}
	res, err := t.Call(ctx, args)
	if err != nil {
		r.logCall(t.Name, args, OutcomeError, err)
		return Result{}, OutcomeError, err
	}
	r.logCall(t.Name, args, OutcomeOK, nil)
	return res, OutcomeOK, nil
}

// admit is the tool called tool when the settings, the scopes and the user
// allow its call with args, else what refused it.
func (r *Registry) admit(ctx context.Context, tool string, args json.RawMessage) (Tool, Outcome, error) {
	r.mu.RLock()
	settings := r.settings
	confirmer := r.confirmer
	t, ok := r.tools[tool]
	r.mu.RUnlock()
	if !ok || !settings.ToolAllowed(tool) {
		err := fmt.Errorf("%w: %s", ErrUnknownTool, tool)
		r.logCall(tool, args, OutcomeError, err)
		return Tool{}, OutcomeError, err
	}
	policy := PolicyOf(ctx)
	if err := checkScopes(policy, t, args); err != nil {
		policy.AuditDecision(tool, dialogqueueipc.Deny, OutcomeDenied, args)
		r.logCall(tool, args, OutcomeDenied, err)
		return Tool{}, OutcomeDenied, err
	}
	if settings.NeedsConfirm(tool) {
		if policy.ChatAllowed(tool) {
			policy.AuditDecision(tool, dialogqueueipc.AllowChat, OutcomeOK, args)
		} else {
			action := buildAction(t, args)
			if confirmer == nil {
				err := errors.New("confirmation unavailable: no shell dialog")
				policy.AuditDecision(tool, dialogqueueipc.Deny, OutcomeDenied, args)
				r.logCall(tool, args, OutcomeDenied, err)
				return Tool{}, OutcomeDenied, err
			}
			confirmCtx, cancel := context.WithTimeout(ctx, r.opts.ConfirmTimeout)
			decision, err := confirmer.Confirm(confirmCtx, tool, action)
			cancel()
			if err != nil {
				if errors.Is(err, context.DeadlineExceeded) || errors.Is(confirmCtx.Err(), context.DeadlineExceeded) {
					err = fmt.Errorf("confirmation timed out: %w", err)
					policy.AuditDecision(tool, dialogqueueipc.Deny, OutcomeTimeout, args)
					r.logCall(tool, args, OutcomeTimeout, err)
					return Tool{}, OutcomeTimeout, err
				}
				err = fmt.Errorf("confirmation unavailable: %w", err)
				policy.AuditDecision(tool, dialogqueueipc.Deny, OutcomeDenied, args)
				r.logCall(tool, args, OutcomeDenied, err)
				return Tool{}, OutcomeDenied, err
			}
			if err := policy.RecordDecision(tool, decision, args); err != nil {
				r.logCall(tool, args, OutcomeDenied, err)
				return Tool{}, OutcomeDenied, err
			}
			if decision == dialogqueueipc.Deny {
				err := errors.New("denied by user")
				r.logCall(tool, args, OutcomeDenied, err)
				return Tool{}, OutcomeDenied, err
			}
		}
	} else {
		policy.AuditDecision(tool, dialogqueueipc.AllowOnce, OutcomeOK, args)
	}
	return t, OutcomeOK, nil
}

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
			case "account":
				if !policy.AccountAllowed(item) {
					return Unknown("account", item)
				}
			case "folder":
				if !policy.FolderAllowed(item) {
					return Unknown("folder", item)
				}
			case "path":
				if !policy.PathAllowed(item) {
					return Unknown("path", item)
				}
			case "app":
				if !policy.AppAllowed(item) {
					return Unknown("app", item)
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
	return t.Name + " " + RedactArgs(t.Name, args)
}

func (r *Registry) logCall(tool string, args json.RawMessage, outcome Outcome, err error) {
	if r.logger == nil {
		return
	}
	argText := RedactArgs(tool, args)
	if err != nil {
		r.logger.Logf("mcp call tool=%s args=%s outcome=%s error=%q", tool, argText, outcome, err.Error())
		return
	}
	r.logger.Logf("mcp call tool=%s args=%s outcome=%s", tool, argText, outcome)
}

func IsSecretTool(tool string) bool {
	return strings.HasPrefix(tool, "secrets.") || strings.Contains(tool, "password") || strings.Contains(tool, "secret")
}

func RedactArgs(tool string, args json.RawMessage) string {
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
	if len(b) > 512 {
		return string(b[:512]) + "...[truncated]"
	}
	return string(b)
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
			return "[redacted]"
		case []any:
			return fmt.Sprintf("[%d items redacted]", len(x))
		default:
			if v != nil {
				return "[redacted]"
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
					r.logCall("resource:"+uri, nil, OutcomeDenied, err)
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
