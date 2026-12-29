package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/checkpoint"
)

// Checkpoint is what the files of a workspace were before a prompt.
type Checkpoint struct {
	Prompt agentsapi.MessageID
	Files  checkpoint.ID
}

const (
	checkpointAddSQL   = `INSERT INTO checkpoints (message, workspace, files) VALUES (?, ?, ?)`
	checkpointSQL      = `SELECT files FROM checkpoints WHERE message = ?`
	checkpointsSQL     = `SELECT message, files FROM checkpoints WHERE workspace = ? ORDER BY message DESC LIMIT ?`
	checkpointsDropSQL = `DELETE FROM checkpoints WHERE workspace = ? AND message < ?`

	saidInSQL       = `SELECT ` + messageColumns + ` FROM messages WHERE id = ? AND session = ? AND kind = ?`
	messagesDropSQL = `DELETE FROM messages WHERE session = ? AND id >= ?`
	seenDropSQL     = `DELETE FROM seen WHERE session = ?`

	// maxCheckpoints bounds a list of them.
	maxCheckpoints = 1000
)

// AddCheckpoint records what the files of a workspace were before a prompt.
func (s *Store) AddCheckpoint(ctx context.Context, workspace agentsapi.WorkspaceID, c Checkpoint) error {
	if _, err := s.db.Write.ExecContext(ctx, checkpointAddSQL, c.Prompt, workspace, c.Files); err != nil {
		return fmt.Errorf("record the files before message %d: %w", c.Prompt, err)
	}
	return nil
}

// Checkpoint is what the files were before a prompt, false when they were not
// kept.
func (s *Store) Checkpoint(ctx context.Context, prompt agentsapi.MessageID) (files checkpoint.ID, kept bool, err error) {
	err = s.db.Read.QueryRowContext(ctx, checkpointSQL, prompt).Scan(&files)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("look up the files before message %d: %w", prompt, err)
	}
	return files, true, nil
}

// Checkpoints are those of a workspace, the latest first.
func (s *Store) Checkpoints(ctx context.Context, workspace agentsapi.WorkspaceID) ([]Checkpoint, error) {
	return collect(ctx, s.db.Read, "list the files that are kept", func(r *sql.Rows) (c Checkpoint, err error) {
		return c, r.Scan(&c.Prompt, &c.Files)
	}, checkpointsSQL, workspace, maxCheckpoints)
}

// DropCheckpoints deletes those of a workspace before a prompt.
func (s *Store) DropCheckpoints(ctx context.Context, workspace agentsapi.WorkspaceID, before agentsapi.MessageID) error {
	if _, err := s.db.Write.ExecContext(ctx, checkpointsDropSQL, workspace, before); err != nil {
		return fmt.Errorf("drop the files that were kept before message %d: %w", before, err)
	}
	return nil
}

// SaidIn is the prompt id of a session.
func (s *Store) SaidIn(ctx context.Context, session agentsapi.SessionID, id agentsapi.MessageID) (Message, error) {
	found, err := s.messages(ctx, fmt.Sprintf("read message %d", id), saidInSQL, id, session, agentsapi.KindPrompt)
	if err != nil {
		return Message{}, err
	}
	if len(found) == 0 {
		return Message{}, agentsapi.Errorf(agentsapi.CodeNotFound, "the session has no prompt %d", id)
	}
	return found[0], nil
}

// DropMessages deletes the messages of a session from one on and what its
// model saw of files, and stores the session as it is then.
func (s *Store) DropMessages(ctx context.Context, session agentsapi.Session, from agentsapi.MessageID) error {
	return s.db.InTx(ctx, "delete the end of a session", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, messagesDropSQL, session.ID, from); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, seenDropSQL, session.ID); err != nil {
			return err
		}
		return setSession(ctx, tx, session)
	})
}
