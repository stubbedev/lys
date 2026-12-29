package service

import (
	"context"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/undolog"
)

type undo = undolog.Step

// Undo undoes a change.
func (s *Service) Undo(ctx context.Context, token calendarapi.Token) (calendarapi.Token, error) {
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	u, ok := s.undoing.Take(token)
	if !ok {
		return "", calendarapi.ErrNoUndo
	}
	back, err := u(ctx)
	if err != nil {
		return "", refusal(err)
	}
	return s.undoing.Add(back), nil
}
