package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/stubbedev/lys/agents/agentsapi"
)

const (
	promptAddSQL   = `INSERT INTO prompts (session, place, run, text, files, peer) VALUES (?, ?, ?, ?, ?, ?)`
	promptsSQL     = `SELECT place, run, text, files, peer FROM prompts WHERE session = ? ORDER BY place`
	promptsDropSQL = `DELETE FROM prompts WHERE session = ? AND place IN (SELECT value FROM json_each(?))`
)

// Waiting is a prompt that is no message of its session yet.
type Waiting struct {
	agentsapi.Queued
	Files []agentsapi.File
}

// AddPrompt stores a prompt that waits, so that one the service took outlasts
// it.
func (s *Store) AddPrompt(ctx context.Context, session agentsapi.SessionID, w Waiting) error {
	files, err := optional(w.Files, len(w.Files) > 0)
	var peer sql.NullString
	if err == nil {
		peer, err = optional(w.From, w.From != nil)
	}
	if err == nil {
		_, err = s.db.Write.ExecContext(ctx, promptAddSQL, session, w.Order, w.Run, w.Text, files, peer)
	}
	if err != nil {
		return fmt.Errorf("store a prompt: %w", err)
	}
	return nil
}

// Prompts are the prompts of a session that wait, in their order.
func (s *Store) Prompts(ctx context.Context, session agentsapi.SessionID) ([]Waiting, error) {
	return collect(ctx, s.db.Read, "read the prompts that wait", func(r *sql.Rows) (w Waiting, err error) {
		var files, peer sql.NullString
		if err := r.Scan(&w.Order, &w.Run, &w.Text, &files, &peer); err != nil {
			return w, err
		}
		if files.Valid {
			if err := json.Unmarshal([]byte(files.String), &w.Files); err != nil {
				return w, err
			}
		}
		w.From, err = fromOptional[agentsapi.Peer](peer)
		return w, err
	}, promptsSQL, session)
}

// DropPrompts forgets the prompts of a session with these orders.
func (s *Store) DropPrompts(ctx context.Context, session agentsapi.SessionID, orders []int64) error {
	if err := dropPrompts(ctx, s.db.Write, session, orders); err != nil {
		return fmt.Errorf("forget the prompts that waited: %w", err)
	}
	return nil
}

func dropPrompts(ctx context.Context, db execer, session agentsapi.SessionID, orders []int64) error {
	list, err := toJSON(orders)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, promptsDropSQL, session, list)
	return err
}
