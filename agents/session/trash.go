package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/stubbedev/lys/agents/agentsapi"
)

// DeleteSession implements agentsapi.Sessions.
func (s *Service) DeleteSession(ctx context.Context, id agentsapi.SessionID) (agentsapi.None, error) {
	if _, err := s.deps.Store.Session(ctx, id); err != nil {
		return agentsapi.None{}, err
	}
	ids, err := s.deps.Store.WithDescendants(ctx, id)
	if err != nil {
		return agentsapi.None{}, err
	}
	defer s.expireLater()
	return agentsapi.None{}, s.leave(ctx, ids, func() error { return s.deps.Store.TrashSessions(ctx, ids, s.now()) })
}

// RestoreSession implements agentsapi.Sessions.
func (s *Service) RestoreSession(ctx context.Context, id agentsapi.SessionID) (agentsapi.Session, error) {
	if err := s.deps.Store.RestoreSession(ctx, id); err != nil {
		return agentsapi.Session{}, err
	}
	back, err := s.deps.Store.Session(ctx, id)
	if err != nil {
		return agentsapi.Session{}, err
	}
	s.all.publish(id, s.now(), agentsapi.SessionChanged{Session: back.Session})
	return back.Session, nil
}

// DeletedSessions implements agentsapi.Sessions.
func (s *Service) DeletedSessions(ctx context.Context, _ agentsapi.None) ([]agentsapi.DeletedSession, error) {
	return s.deps.Store.DeletedSessions(ctx)
}

// leave ends what goes on in sessions, has remove take them from the store and
// tells whoever follows them.
func (s *Service) leave(ctx context.Context, ids []agentsapi.SessionID, remove func() error) error {
	for _, id := range ids {
		l, err := s.load(ctx, id)
		if err != nil {
			return err
		}
		if err := l.retire(ctx); err != nil {
			return err
		}
	}
	if err := remove(); err != nil {
		return err
	}
	errs := make([]error, 0, len(ids))
	for _, id := range ids {
		s.mu.Lock()
		l := s.sessions[id]
		delete(s.sessions, id)
		s.mu.Unlock()
		l.mu.Lock()
		l.emit(agentsapi.SessionDeleted{})
		l.mu.Unlock()
		errs = append(errs, l.close(agentsapi.Errorf(agentsapi.CodeNotFound, "the session %q was deleted", id)))
	}
	return errors.Join(errs...)
}

func (s *Service) scratchOf(id agentsapi.SessionID) string {
	return filepath.Join(s.deps.Scratch, string(id))
}

// purge deletes sessions for good, with what their tools wrote for themselves.
func (s *Service) purge(ctx context.Context, ids []agentsapi.SessionID) error {
	if err := s.deps.Store.DeleteSessions(ctx, ids); err != nil {
		return err
	}
	errs := make([]error, len(ids))
	for i, id := range ids {
		errs[i] = os.RemoveAll(s.scratchOf(id))
	}
	return errors.Join(errs...)
}

// expire purges the sessions that were deleted too long ago to be brought
// back, and returns the workspaces they were of.
func (s *Service) expire(ctx context.Context) ([]agentsapi.WorkspaceID, error) {
	var of []agentsapi.WorkspaceID
	for {
		old, err := s.deps.Store.Expired(ctx, s.now().Add(-agentsapi.KeptDeleted))
		if err != nil || len(old) == 0 {
			return of, err
		}
		ids := make([]agentsapi.SessionID, len(old))
		for i, p := range old {
			ids[i], of = p.Session, append(of, p.Workspace)
			s.leaveCopy(ctx, p)
		}
		if err := s.purge(ctx, ids); err != nil {
			return of, fmt.Errorf("purge deleted sessions: %w", err)
		}
	}
}

// expireLater purges beside what goes on, with the files that were kept for
// the sessions alone.
func (s *Service) expireLater() {
	if !s.starts() {
		return
	}
	go func() {
		defer s.turns.Done()
		s.tidying.Lock()
		of, err := s.expire(s.ctx)
		s.tidying.Unlock()
		if err != nil && s.ctx.Err() == nil {
			s.deps.Logf("agents: %v", err)
		}
		if len(of) > 0 {
			s.tidyLater(of...)
		}
	}()
}
