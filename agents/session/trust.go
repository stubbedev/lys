package session

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/approval"
	"github.com/stubbedev/lys/agents/internal/steer"
)

// Brought tells what the project at root has the agents run or go by, whose
// commands run with environ, whether it is trusted or not.
type Brought func(root string, environ []string) ([]steer.Brought, error)

// brought is what a project brings now, and the digest of all of it.
func (s *Service) brought(w agentsapi.Workspace) ([]steer.Brought, string, error) {
	all, err := s.deps.Brought(w.Root, s.environOf(w.ID))
	if err != nil {
		return nil, "", fmt.Errorf("look at what the project brings: %w", err)
	}
	digests := make([][2]string, len(all))
	for i, one := range all {
		digests[i] = [2]string{one.To, one.Digest}
	}
	text, err := json.Marshal(digests)
	if err != nil {
		return nil, "", err
	}
	digest, err := steer.Digest(string(text), nil)
	return all, digest, err
}

// Brings implements agentsapi.Workspaces.
func (s *Service) Brings(ctx context.Context, id agentsapi.WorkspaceID) (agentsapi.Brings, error) {
	w, err := s.deps.Store.Workspace(ctx, id)
	if err != nil {
		return agentsapi.Brings{}, err
	}
	all, digest, err := s.brought(w)
	if err != nil {
		return agentsapi.Brings{}, err
	}
	names := make([]string, len(all))
	for i, one := range all {
		names[i] = one.To
	}
	held, err := s.deps.Store.Consents(ctx, id, names)
	if err != nil {
		return agentsapi.Brings{}, err
	}
	out := agentsapi.Brings{Digest: digest, Trusted: w.Trusted}
	for _, one := range all {
		for _, thing := range one.Things {
			thing.Trusted = w.Trusted && held[one.To] == one.Digest
			out.Things = append(out.Things, thing)
		}
	}
	return out, nil
}

// TrustWorkspace implements agentsapi.Workspaces.
func (s *Service) TrustWorkspace(ctx context.Context, req agentsapi.TrustWorkspace) (agentsapi.Workspace, error) {
	w, err := s.trust(ctx, req)
	if err != nil {
		return agentsapi.Workspace{}, err
	}
	s.deps.Judge.Forget(w.ID)
	var unmade []*live
	s.mu.Lock()
	for _, l := range s.sessions {
		if l.workspace.ID == w.ID {
			l.trusted.Store(w.Trusted)
			unmade = append(unmade, l)
		}
	}
	s.mu.Unlock()
	for _, l := range unmade {
		if err := l.unmake(); err != nil {
			s.deps.Logf("agents: session %s: end its tools: %v", l.id, err)
		}
		l.ServersChanged()
	}
	s.tellOf(w)
	return w, nil
}

// tellOf tells that a workspace is not as it was.
func (s *Service) tellOf(w agentsapi.Workspace) {
	s.all.publish("", s.now(), agentsapi.WorkspaceChanged{Workspace: w})
}

// allows is nil once the call may run. It tells of what the user then allows in
// the project for good.
func (t *turn) allows(ctx context.Context, call approval.Call) error {
	always := false
	err := t.s.deps.Judge.Allow(ctx, call, func(ctx context.Context, a agentsapi.Approval) (agentsapi.Decision, error) {
		answer, err := t.approve(ctx, a)
		always = answer == agentsapi.AllowAlways
		return answer, err
	})
	if extent, _ := t.covers(); always && extent == agentsapi.ExtentProject {
		w := t.workspace
		w.Trusted = t.trusted.Load()
		t.s.tellOf(w)
	}
	return err
}

func (s *Service) trust(ctx context.Context, req agentsapi.TrustWorkspace) (agentsapi.Workspace, error) {
	if !req.Trusted || req.Reviewed == "" {
		return s.deps.Store.TrustWorkspace(ctx, req.Workspace, req.Trusted)
	}
	w, err := s.deps.Store.Workspace(ctx, req.Workspace)
	if err != nil {
		return w, err
	}
	all, digest, err := s.brought(w)
	if err != nil {
		return w, err
	}
	if digest != req.Reviewed {
		return w, agentsapi.Errorf(agentsapi.CodeInvalid, "what the project brings changed since it was shown; look at it again")
	}
	consents := make(map[string]string, len(all))
	for _, one := range all {
		consents[one.To] = one.Digest
	}
	return s.deps.Store.TrustReviewed(ctx, w.ID, consents)
}

// unmake has a session that did not begin make its tools anew, as others are
// there once the project is trusted. One that began keeps those it told the
// model of.
func (l *live) unmake() error {
	l.equipping.Lock()
	defer l.equipping.Unlock()
	l.mu.Lock()
	if l.tools == nil || l.setup != nil || l.turn != nil {
		l.mu.Unlock()
		return nil
	}
	tools := l.tools
	l.tools = nil
	l.mu.Unlock()
	return tools.Close()
}
