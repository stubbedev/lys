package session

import (
	"context"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/store"
	"github.com/stubbedev/lys/agents/tool/shell"
)

var errUnsupported = agentsapi.Errorf(agentsapi.CodeInvalid, "not supported")

// RecordCommand implements agentsapi.Inspections.
func (s *Service) RecordCommand(ctx context.Context, req agentsapi.RanCommand) (agentsapi.None, error) {
	if strings.TrimSpace(req.Command) == "" {
		return agentsapi.None{}, agentsapi.Errorf(agentsapi.CodeInvalid, "the command is empty")
	}
	l, err := s.load(ctx, req.Session)
	if err != nil {
		return agentsapi.None{}, err
	}
	if err := l.ledByUser(); err != nil {
		return agentsapi.None{}, err
	}
	ctx = context.WithoutCancel(ctx)
	if err := l.settle(ctx); err != nil {
		return agentsapi.None{}, err
	}
	return agentsapi.None{}, l.record(ctx, agentsapi.Ran{Command: req.Command, Output: shell.Bounded(req.Output), Exit: req.Exit})
}

// record keeps a command that the user ran at the end of the session.
func (l *live) record(ctx context.Context, ran agentsapi.Ran) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case l.retired:
		return l.deleted()
	case l.turn != nil:
		return agentsapi.Errorf(agentsapi.CodeBusy, "the session is at work; record the command when the turn has ended")
	}
	if err := l.goOn(ctx); err != nil {
		return err
	}
	m := message(agentsapi.KindCommand, ran)
	m.Created = l.s.now()
	m, err := l.s.deps.Store.AddMessage(ctx, l.id, m)
	if err != nil {
		return err
	}
	l.emit(agentsapi.MessageAdded{Message: m.Message})
	l.trim(2 * store.PageMessages)
	return nil
}

// PromptHistory implements agentsapi.Inspections.
func (s *Service) PromptHistory(ctx context.Context, req agentsapi.HistoryOf) ([]agentsapi.PastPrompt, error) {
	if _, err := s.deps.Store.Workspace(ctx, req.Workspace); err != nil {
		return nil, err
	}
	if req.Session != "" {
		session, err := s.deps.Store.Session(ctx, req.Session)
		if err != nil {
			return nil, err
		}
		if session.Workspace != req.Workspace {
			return nil, agentsapi.Errorf(agentsapi.CodeInvalid, "the session %s is of another workspace", req.Session)
		}
	}
	return s.deps.Store.PromptHistory(ctx, req)
}

// LanguageServers implements agentsapi.Inspections.
func (s *Service) LanguageServers(context.Context, agentsapi.SessionID) ([]agentsapi.LanguageServer, error) {
	return nil, errUnsupported
}

// RestartLanguageServer implements agentsapi.Inspections.
func (s *Service) RestartLanguageServer(context.Context, agentsapi.NamedServer) (agentsapi.None, error) {
	return agentsapi.None{}, errUnsupported
}

// FileDiagnostics implements agentsapi.Inspections.
func (s *Service) FileDiagnostics(context.Context, agentsapi.SessionID) ([]agentsapi.FileDiagnostics, error) {
	return nil, errUnsupported
}

// ContextServers implements agentsapi.Inspections.
func (s *Service) ContextServers(context.Context, agentsapi.SessionID) ([]agentsapi.ContextServer, error) {
	return nil, errUnsupported
}

// ReconnectServer implements agentsapi.Inspections.
func (s *Service) ReconnectServer(context.Context, agentsapi.NamedServer) (agentsapi.None, error) {
	return agentsapi.None{}, errUnsupported
}

// SwitchServer implements agentsapi.Inspections.
func (s *Service) SwitchServer(context.Context, agentsapi.SwitchServer) (agentsapi.None, error) {
	return agentsapi.None{}, errUnsupported
}

// Resources implements agentsapi.Inspections.
func (s *Service) Resources(context.Context, agentsapi.SessionID) ([]agentsapi.Resource, error) {
	return nil, errUnsupported
}

// ReadResource implements agentsapi.Inspections.
func (s *Service) ReadResource(context.Context, agentsapi.ResourceRef) (agentsapi.File, error) {
	return agentsapi.File{}, errUnsupported
}

// ChangedFiles implements agentsapi.Inspections.
func (s *Service) ChangedFiles(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.ChangedFile, error) {
	if _, err := s.deps.Store.Session(ctx, id); err != nil {
		return nil, err
	}
	return s.deps.Store.ChangedFiles(ctx, id)
}

// AgentKinds implements agentsapi.Inspections.
func (s *Service) AgentKinds(ctx context.Context, id agentsapi.WorkspaceID) ([]agentsapi.AgentKind, error) {
	p, err := s.projectOf(ctx, id)
	if err != nil {
		return nil, err
	}
	all, err := s.deps.Library.Agents(p)
	kinds := make([]agentsapi.AgentKind, len(all))
	for i, a := range all {
		kinds[i] = agentsapi.AgentKind{Name: a.Name, Description: a.Description, Path: a.Path, Problem: a.Problem}
	}
	return kinds, err
}
