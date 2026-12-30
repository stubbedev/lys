package session

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/prompt"
	"github.com/stubbedev/lys/agents/store"
)

const maxTitle = 80

// titleOf is the first line of text, short enough for a title.
func titleOf(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	line = strings.Join(strings.Fields(line), " ")
	if utf8.RuneCountInString(line) <= maxTitle {
		return line
	}
	return string([]rune(line)[:maxTitle-1]) + "…"
}

// entitle names a session without a title by its first prompt, and then
// better, beside the turn, by what the small model calls it. A title the user
// chose meanwhile stays.
func (t *turn) entitle(text string) {
	session := t.session()
	first := titleOf(text)
	if session.Title != "" || first == "" {
		return
	}
	rename := func(title string) {
		if err := t.change(t.s.ctx, func(s *agentsapi.Session) {
			if !s.Named {
				s.Title = title
			}
		}); err != nil && t.s.ctx.Err() == nil {
			t.s.deps.Logf("agents: name the session %s: %v", t.id, err)
		}
	}
	rename(first)
	t.s.turns.Go(func() {
		_ = t.contained(func() error {
			began := t.s.now()
			reply, info, err := t.s.quick(t.s.ctx, session.Small, []string{prompt.Title}, text, false)
			if err != nil {
				if t.s.ctx.Err() == nil {
					t.s.deps.Logf("agents: name the session %s: %v", t.id, model.Loggable(err))
				}
				return nil
			}
			if err := t.count(t.s.ctx, session.Small, info.Price.Of(reply.Usage), began, func(next *agentsapi.Session) {
				if !next.Named {
					next.Title = titleOf(agentsapi.Message{Parts: reply.Parts}.Text())
				}
			}); err != nil {
				t.s.deps.Logf("agents: name the session %s: %v", t.id, err)
			}
			return nil
		})
	})
}

// count counts a request that no message of the session comes of, and does with
// the session what came of it.
func (l *live) count(ctx context.Context, ref agentsapi.ModelRef, spent agentsapi.Spending, began time.Time, do func(*agentsapi.Session)) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	next := l.view.Session
	next.Spending, next.Updated = next.Plus(spent), l.s.now()
	do(&next)
	if err := l.s.deps.Store.AddSpent(ctx, next, store.Spent{At: began, Session: l.id, Model: ref, Spending: spent, Took: l.since(began)}); err != nil {
		return err
	}
	l.emit(agentsapi.SessionChanged{Session: next})
	return nil
}
