package session

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/approval"
	"github.com/stubbedev/lys/agents/tool"
)

// serversAfter is how long what the servers of a session tell is gathered
// before a client hears that something changed.
const serversAfter = 250 * time.Millisecond

// ServersChanged implements tool.Host.
func (l *live) ServersChanged() {
	l.servers.mu.Lock()
	defer l.servers.mu.Unlock()
	l.servers.came()
}

// switchedOff reports a server that the user switched off for l itself.
func (l *live) switchedOff(name string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Contains(l.off, name)
}

// offAbove reports a server that is off for a session above l.
func (l *live) offAbove(name string) bool {
	for at := range l.above {
		if at.switchedOff(name) {
			return true
		}
	}
	return false
}

// isOff reports a server that l does without, as a session above it does.
func (l *live) isOff(name string) bool { return l.switchedOff(name) || l.offAbove(name) }

// allowsUser lets the user do themselves what no rule of theirs denies: they
// need not be asked about it.
func (l *live) allowsUser(ctx context.Context, plan tool.Plan) error {
	err := l.s.deps.Judge.Allow(ctx, approval.Call{Scopes: l.allowedBy(), Plan: plan}, func(context.Context, agentsapi.Approval) (agentsapi.Decision, error) {
		return agentsapi.AllowOnce, nil
	})
	if errors.Is(err, approval.ErrDenied) {
		return agentsapi.Errorf(agentsapi.CodeInvalid, "your rules do not allow it: %v", err)
	}
	return err
}

// noServer is err with the code of a server there is not.
func noServer(err error) error {
	if errors.Is(err, tool.ErrNoServer) {
		return agentsapi.Errorf(agentsapi.CodeNotFound, "%v", err)
	}
	return err
}

// equippedAs is the session id with its tools.
func (s *Service) equippedAs(ctx context.Context, id agentsapi.SessionID) (*live, tool.Set, error) {
	l, err := s.load(ctx, id)
	if err != nil {
		return nil, tool.Set{}, err
	}
	tools, err := l.equipped(ctx)
	return l, tools, err
}

// LanguageServers implements agentsapi.Inspections.
func (s *Service) LanguageServers(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.LanguageServer, error) {
	_, tools, err := s.equippedAs(ctx, id)
	if err != nil {
		return nil, err
	}
	return tools.LanguageServers(ctx)
}

// RestartLanguageServer implements agentsapi.Inspections.
func (s *Service) RestartLanguageServer(ctx context.Context, req agentsapi.NamedServer) (agentsapi.None, error) {
	l, tools, err := s.equippedAs(ctx, req.Session)
	if err != nil {
		return agentsapi.None{}, err
	}
	return agentsapi.None{}, noServer(tools.RestartLanguageServer(ctx, req.Name, l.allowsUser))
}

// FileDiagnostics implements agentsapi.Inspections.
func (s *Service) FileDiagnostics(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.FileDiagnostics, error) {
	_, tools, err := s.equippedAs(ctx, id)
	if err != nil {
		return nil, err
	}
	return tools.FileDiagnostics(), nil
}

// ContextServers implements agentsapi.Inspections.
func (s *Service) ContextServers(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.ContextServer, error) {
	_, tools, err := s.equippedAs(ctx, id)
	if err != nil {
		return nil, err
	}
	return tools.ContextServers(ctx)
}

// ReconnectServer implements agentsapi.Inspections.
func (s *Service) ReconnectServer(ctx context.Context, req agentsapi.NamedServer) (agentsapi.None, error) {
	l, tools, err := s.equippedAs(ctx, req.Session)
	if err != nil {
		return agentsapi.None{}, err
	}
	return agentsapi.None{}, noServer(tools.ReconnectServer(ctx, req.Name, l.allowsUser))
}

// Resources implements agentsapi.Inspections.
func (s *Service) Resources(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.Resource, error) {
	_, tools, err := s.equippedAs(ctx, id)
	if err != nil {
		return nil, err
	}
	return tools.Resources(ctx)
}

// ReadResource implements agentsapi.Inspections.
func (s *Service) ReadResource(ctx context.Context, req agentsapi.ResourceRef) (agentsapi.File, error) {
	l, tools, err := s.equippedAs(ctx, req.Session)
	if err != nil {
		return agentsapi.File{}, err
	}
	f, err := tools.ReadResource(ctx, req.Server, req.URI, l.allowsUser)
	return f, noServer(err)
}

// SwitchServer implements agentsapi.Inspections.
func (s *Service) SwitchServer(ctx context.Context, req agentsapi.SwitchServer) (agentsapi.None, error) {
	l, tools, err := s.equippedAs(ctx, req.Session)
	if err != nil {
		return agentsapi.None{}, err
	}
	if !req.Off && l.offAbove(req.Name) {
		return agentsapi.None{}, agentsapi.Errorf(agentsapi.CodeInvalid, "%s is off in the session that started this one", req.Name)
	}
	if l.switchedOff(req.Name) == req.Off {
		return agentsapi.None{}, nil
	}
	if req.Off {
		if err := hasServer(ctx, tools, req.Name); err != nil {
			return agentsapi.None{}, err
		}
	}
	if err := l.switches(context.WithoutCancel(ctx), req.Name, req.Off); err != nil {
		return agentsapi.None{}, err
	}
	for _, one := range append(s.below(l), l) {
		for _, servers := range one.made().Servers() {
			servers.Switched(req.Name)
		}
		one.ServersChanged()
	}
	return agentsapi.None{}, nil
}

// hasServer is nil when one of the tools has the server called name. What
// keeps the others from being listed is told only when none has.
func hasServer(ctx context.Context, tools tool.Set, name string) error {
	languages, errLanguages := tools.LanguageServers(ctx)
	contexts, errContexts := tools.ContextServers(ctx)
	if slices.ContainsFunc(languages, func(one agentsapi.LanguageServer) bool { return one.Name == name }) ||
		slices.ContainsFunc(contexts, func(one agentsapi.ContextServer) bool { return one.Name == name }) {
		return nil
	}
	if err := errors.Join(errLanguages, errContexts); err != nil {
		return err
	}
	return agentsapi.Errorf(agentsapi.CodeNotFound, "the session has no server %q", name)
}

// switches keeps with the session whether it does without the server called
// name.
func (l *live) switches(ctx context.Context, name string, off bool) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	next := slices.DeleteFunc(slices.Clone(l.off), func(held string) bool { return held == name })
	if off {
		next = append(next, name)
		slices.Sort(next)
	}
	if err := l.s.deps.Store.SetOff(ctx, l.id, next); err != nil {
		return err
	}
	l.off = next
	return nil
}

// made are the tools of the session if it has any yet.
func (l *live) made() tool.Set {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.tools == nil {
		return tool.Set{}
	}
	return *l.tools
}
