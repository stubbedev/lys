package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
)

type openMessage struct {
	id      agentsapi.MessageID
	session agentsapi.SessionID
}

// Lost is the result of a call whose service ended before it had one; ran
// says whether the call may have run.
type Lost func(session agentsapi.SessionID, call agentsapi.Call, ran bool) agentsapi.Result

// Recover closes what a service that ended during a turn left open: an
// answer that was being written ends as interrupted, and each call that has
// no result gets the one lost makes for it. It returns the sessions it changed.
func (s *Store) Recover(ctx context.Context, now time.Time, lost Lost) ([]agentsapi.SessionID, error) {
	open, err := collect(ctx, s.db.Read, "find what was interrupted", func(r *sql.Rows) (m openMessage, err error) {
		return m, r.Scan(&m.id, &m.session)
	}, openSQL)
	if err != nil {
		return nil, err
	}
	sessions := make([]agentsapi.SessionID, 0, len(open))
	for _, o := range open {
		if err := s.recover(ctx, o, now, lost); err != nil {
			return sessions, fmt.Errorf("recover the session %s: %w", o.session, err)
		}
		sessions = append(sessions, o.session)
	}
	return sessions, nil
}

func (s *Store) recover(ctx context.Context, o openMessage, now time.Time, lost Lost) error {
	round, err := s.messages(ctx, "read what was interrupted", messagesFromSQL, o.session, o.id)
	if err != nil {
		return err
	}
	if len(round) == 0 {
		return errors.New("its open message is gone")
	}
	answer, results := round[0], (*Message)(nil)
	if len(round) > 1 && round[1].Kind == agentsapi.KindResults {
		results = &round[1]
	}
	has := map[agentsapi.CallID]bool{}
	if results != nil {
		for _, p := range results.Parts {
			if r, ok := p.(agentsapi.Result); ok {
				has[r.Call] = true
			}
		}
	}
	ran := answer.Finish != nil && answer.Finish.Reason == agentsapi.StopTools
	var missing agentsapi.Parts
	for _, c := range answer.Calls() {
		if !has[c.ID] {
			missing = append(missing, lost(o.session, c, ran))
		}
	}
	return s.db.InTx(ctx, "close what was interrupted", func(tx *sql.Tx) error {
		if answer.Finish == nil {
			answer.Finish = &agentsapi.Finish{Reason: agentsapi.StopInterrupted, Took: now.Sub(answer.Created)}
			if err := finishMessage(ctx, tx, answer); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, messageCloseSQL, o.id); err != nil {
			return err
		}
		if len(missing) == 0 {
			return nil
		}
		if results == nil {
			return addMessage(ctx, tx, o.session, &Message{Kind: agentsapi.KindResults, Parts: missing, Created: now})
		}
		for i, r := range missing {
			if err := setPart(ctx, tx, results.ID, len(results.Parts)+i, r); err != nil {
				return err
			}
		}
		return nil
	})
}
