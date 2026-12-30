package session

import (
	"strings"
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
			spent := info.Price.Of(reply.Usage)
			t.mu.Lock()
			defer t.mu.Unlock()
			next := t.view.Session
			next.Spending, next.Updated = next.Plus(spent), t.s.now()
			if title := titleOf(agentsapi.Message{Parts: reply.Parts}.Text()); !next.Named {
				next.Title = title
			}
			if err := t.s.deps.Store.AddSpent(t.s.ctx, next, store.Spent{At: began, Session: t.id, Model: session.Small, Spending: spent, Took: t.since(began)}); err != nil {
				t.s.deps.Logf("agents: name the session %s: %v", t.id, err)
				return nil
			}
			t.emit(agentsapi.SessionChanged{Session: next})
			return nil
		})
	})
}
