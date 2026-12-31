package servicetest

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/agents/agentsapi"
)

// Inspected is what the service tells of its sessions, and what the client
// asked to be done with them.
type Inspected struct {
	History   []agentsapi.PastPrompt
	Languages []agentsapi.LanguageServer
	Found     []agentsapi.FileDiagnostics
	Contexts  []agentsapi.ContextServer
	Resources []agentsapi.Resource
	// Contents are what the resources hold.
	Contents map[agentsapi.ResourceRef]agentsapi.File
	Changed  []agentsapi.ChangedFile
	Kinds    []agentsapi.AgentKind

	Recorded    []agentsapi.RanCommand
	Histories   []agentsapi.HistoryOf
	Restarted   []agentsapi.NamedServer
	Reconnected []agentsapi.NamedServer
	Switched    []agentsapi.SwitchServer
}

// RecordCommand implements agentsapi.Service.
func (s *Service) RecordCommand(_ context.Context, req agentsapi.RanCommand) (agentsapi.None, error) {
	s.Mu.Lock()
	refused, v := s.Refused, s.Views[req.Session]
	switch {
	case refused != nil:
	case v == nil:
		refused = agentsapi.ErrNotFound
	case v.Turn != nil:
		refused = agentsapi.ErrBusy
	default:
		s.Inspected.Recorded = append(s.Inspected.Recorded, req)
	}
	id := agentsapi.MessageID(FirstOrder + len(s.Said) + len(s.Inspected.Recorded) - 1)
	s.Mu.Unlock()
	if refused != nil {
		return agentsapi.None{}, refused
	}
	s.Happens(req.Session, Ran(id, agentsapi.Ran{Command: req.Command, Output: req.Output, Exit: req.Exit}))
	return agentsapi.None{}, nil
}

// Ran is that the user ran a command.
func Ran(id agentsapi.MessageID, ran agentsapi.Ran) agentsapi.What {
	return added(agentsapi.Message{ID: id, Kind: agentsapi.KindCommand, Created: Now, Parts: agentsapi.Parts{ran}})
}

// PromptHistory implements agentsapi.Service.
func (s *Service) PromptHistory(_ context.Context, req agentsapi.HistoryOf) ([]agentsapi.PastPrompt, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.Inspected.Histories = append(s.Inspected.Histories, req)
	return slices.Clone(s.Inspected.History), s.Refused
}

// LanguageServers implements agentsapi.Service.
func (s *Service) LanguageServers(context.Context, agentsapi.SessionID) ([]agentsapi.LanguageServer, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return slices.Clone(s.Inspected.Languages), s.Refused
}

// RestartLanguageServer implements agentsapi.Service.
func (s *Service) RestartLanguageServer(_ context.Context, req agentsapi.NamedServer) (agentsapi.None, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.Inspected.Restarted = append(s.Inspected.Restarted, req)
	return agentsapi.None{}, s.Refused
}

// FileDiagnostics implements agentsapi.Service.
func (s *Service) FileDiagnostics(context.Context, agentsapi.SessionID) ([]agentsapi.FileDiagnostics, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return slices.Clone(s.Inspected.Found), s.Refused
}

// ContextServers implements agentsapi.Service.
func (s *Service) ContextServers(context.Context, agentsapi.SessionID) ([]agentsapi.ContextServer, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return slices.Clone(s.Inspected.Contexts), s.Refused
}

// ReconnectServer implements agentsapi.Service.
func (s *Service) ReconnectServer(_ context.Context, req agentsapi.NamedServer) (agentsapi.None, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.Inspected.Reconnected = append(s.Inspected.Reconnected, req)
	return agentsapi.None{}, s.Refused
}

// SwitchServer implements agentsapi.Service.
func (s *Service) SwitchServer(_ context.Context, req agentsapi.SwitchServer) (agentsapi.None, error) {
	s.Mu.Lock()
	refused := s.Refused
	if refused == nil {
		s.Inspected.Switched = append(s.Inspected.Switched, req)
		state := agentsapi.ServerIdle
		if req.Off {
			state = agentsapi.ServerOff
		}
		for i := range s.Inspected.Languages {
			if s.Inspected.Languages[i].Name == req.Name {
				s.Inspected.Languages[i].State = state
			}
		}
		for i := range s.Inspected.Contexts {
			if s.Inspected.Contexts[i].Name == req.Name {
				s.Inspected.Contexts[i].State = state
			}
		}
	}
	s.Mu.Unlock()
	if refused == nil {
		s.Happens(req.Session, agentsapi.ServersChanged{})
	}
	return agentsapi.None{}, refused
}

// Resources implements agentsapi.Service.
func (s *Service) Resources(context.Context, agentsapi.SessionID) ([]agentsapi.Resource, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return slices.Clone(s.Inspected.Resources), s.Refused
}

// ReadResource implements agentsapi.Service.
func (s *Service) ReadResource(_ context.Context, req agentsapi.ResourceRef) (agentsapi.File, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	f, ok := s.Inspected.Contents[req]
	if s.Refused == nil && !ok {
		return f, agentsapi.Errorf(agentsapi.CodeNotFound, "there is no resource %s", req.URI)
	}
	return f, s.Refused
}

// ChangedFiles implements agentsapi.Service.
func (s *Service) ChangedFiles(context.Context, agentsapi.SessionID) ([]agentsapi.ChangedFile, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return slices.Clone(s.Inspected.Changed), s.Refused
}

// AgentKinds implements agentsapi.Service.
func (s *Service) AgentKinds(context.Context, agentsapi.WorkspaceID) ([]agentsapi.AgentKind, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return slices.Clone(s.Inspected.Kinds), s.Refused
}
