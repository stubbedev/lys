package session

import (
	"context"

	"github.com/stubbedev/lys/agents/agentsapi"
)

var errUnsupported = agentsapi.Errorf(agentsapi.CodeInvalid, "not supported")

// RecordCommand implements agentsapi.Inspections.
func (s *Service) RecordCommand(context.Context, agentsapi.RanCommand) (agentsapi.None, error) {
	return agentsapi.None{}, errUnsupported
}

// PromptHistory implements agentsapi.Inspections.
func (s *Service) PromptHistory(context.Context, agentsapi.HistoryOf) ([]agentsapi.PastPrompt, error) {
	return nil, errUnsupported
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
func (s *Service) ChangedFiles(context.Context, agentsapi.SessionID) ([]agentsapi.ChangedFile, error) {
	return nil, errUnsupported
}

// AgentKinds implements agentsapi.Inspections.
func (s *Service) AgentKinds(context.Context, agentsapi.WorkspaceID) ([]agentsapi.AgentKind, error) {
	return nil, errUnsupported
}
