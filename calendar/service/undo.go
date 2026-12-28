package service

import (
	"context"
	"slices"
	"strconv"
	"sync"

	"github.com/stubbedev/lys/calendar/calendarapi"
)

// undo undoes a change, and gives what undoes that.
type undo func(context.Context) (undo, error)

// maxUndo is how many changes can be undone.
const maxUndo = 200

// journal is the changes that can be undone, the oldest first.
type journal struct {
	mu    sync.Mutex
	last  int
	steps []undoable
}

type undoable struct {
	token calendarapi.Token
	undo  undo
}

func (j *journal) add(u undo) calendarapi.Token {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.last++
	token := calendarapi.Token(strconv.Itoa(j.last))
	if len(j.steps) == maxUndo {
		j.steps = slices.Delete(j.steps, 0, 1)
	}
	j.steps = append(j.steps, undoable{token, u})
	return token
}

// take is what undoes the change of a token, which it does not a second time.
func (j *journal) take(token calendarapi.Token) (undo, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	at := slices.IndexFunc(j.steps, func(u undoable) bool { return u.token == token })
	if at < 0 {
		return nil, false
	}
	u := j.steps[at].undo
	j.steps = slices.Delete(j.steps, at, at+1)
	return u, true
}

// Undo undoes a change.
func (s *Service) Undo(ctx context.Context, token calendarapi.Token) (calendarapi.Token, error) {
	release, err := s.begin(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	u, ok := s.undoing.take(token)
	if !ok {
		return "", calendarapi.ErrNoUndo
	}
	back, err := u(ctx)
	if err != nil {
		return "", refusal(err)
	}
	return s.undoing.add(back), nil
}
