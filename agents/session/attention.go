package session

import (
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/stubbedev/lys/agents/agentsapi"
)

// attention counts the clients that show a session to the user.
type attention struct {
	mu      sync.Mutex
	clients map[agentsapi.SessionID]int
}

func (a *attention) sessions() []agentsapi.SessionID {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Collect(maps.Keys(a.clients))
}

// Attend implements agentsapi.Attention.
func (s *Service) Attend(ctx context.Context, id agentsapi.SessionID) (agentsapi.None, error) {
	if _, err := s.load(ctx, id); err != nil {
		return agentsapi.None{}, err
	}
	s.attended(id, 1)
	defer s.attended(id, -1)
	select {
	case <-ctx.Done():
		return agentsapi.None{}, context.Cause(ctx)
	case <-s.ctx.Done():
		return agentsapi.None{}, agentsapi.ErrClosing
	}
}

// attended has by more clients show the session.
func (s *Service) attended(id agentsapi.SessionID, by int) {
	s.seen.mu.Lock()
	defer s.seen.mu.Unlock()
	if s.seen.clients == nil {
		s.seen.clients = map[agentsapi.SessionID]int{}
	}
	before := s.seen.clients[id]
	if s.seen.clients[id] += by; s.seen.clients[id] == 0 {
		delete(s.seen.clients, id)
	}
	if before == 0 || before+by == 0 {
		s.all.publish(id, s.now(), agentsapi.AttentionChanged{Attended: before == 0})
	}
}

// Unattended reports a session that nobody answers in, whose end whoever began
// it hears of.
func (s *Service) Unattended(ctx context.Context, id agentsapi.SessionID) (bool, error) {
	l, err := s.load(ctx, id)
	if err != nil {
		return false, err
	}
	return l.unattended, nil
}
