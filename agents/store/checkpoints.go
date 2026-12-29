package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/checkpoint"
)

// CheckpointID names a checkpoint. A later one has a greater one.
type CheckpointID int64

// Checkpoint is what the files of a workspace were before a prompt or, with a
// Rewind, before that.
type Checkpoint struct {
	ID        CheckpointID
	Workspace agentsapi.WorkspaceID
	Prompt    agentsapi.MessageID
	Rewind    agentsapi.RewindID
	Files     checkpoint.ID
}

const (
	checkpointColumns = `id, workspace, coalesce(message, 0), coalesce(rewind, 0), files`

	checkpointAddSQL         = `INSERT INTO checkpoints (workspace, message, rewind, files) VALUES (?, nullif(?, 0), nullif(?, 0), ?)`
	checkpointSQL            = `SELECT files FROM checkpoints WHERE message = ?`
	checkpointsSQL           = `SELECT ` + checkpointColumns + ` FROM checkpoints WHERE workspace = ? ORDER BY id DESC LIMIT ?`
	checkpointsEverywhereSQL = `SELECT ` + checkpointColumns + ` FROM checkpoints WHERE id > ? ORDER BY id LIMIT ?`
	checkpointsDropSQL       = `DELETE FROM checkpoints WHERE id IN (SELECT value FROM json_each(?))`

	placesSQL  = `SELECT num, id, root, gone FROM workspaces WHERE num > ? ORDER BY num LIMIT ?`
	goneSetSQL = `UPDATE workspaces SET gone = ? WHERE id = ?`

	// maxCheckpoints bounds a list of them.
	maxCheckpoints = 1000
)

func addCheckpoint(ctx context.Context, db execer, c Checkpoint) error {
	_, err := db.ExecContext(ctx, checkpointAddSQL, c.Workspace, c.Prompt, c.Rewind, c.Files)
	return err
}

// AddCheckpoint records what the files of a workspace were before a prompt.
func (s *Store) AddCheckpoint(ctx context.Context, c Checkpoint) error {
	if err := addCheckpoint(ctx, s.db.Write, c); err != nil {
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

func (s *Store) checkpoints(ctx context.Context, query string, args ...any) ([]Checkpoint, error) {
	return collect(ctx, s.db.Read, "list the files that are kept", func(r *sql.Rows) (c Checkpoint, err error) {
		return c, r.Scan(&c.ID, &c.Workspace, &c.Prompt, &c.Rewind, &c.Files)
	}, query, args...)
}

// Checkpoints are those of a workspace, the latest first.
func (s *Store) Checkpoints(ctx context.Context, workspace agentsapi.WorkspaceID) ([]Checkpoint, error) {
	return s.checkpoints(ctx, checkpointsSQL, workspace, maxCheckpoints)
}

// CheckpointsEverywhere are those of all workspaces, the oldest first.
func (s *Store) CheckpointsEverywhere(ctx context.Context) ([]Checkpoint, error) {
	return pages(maxCheckpoints, func(after Checkpoint) ([]Checkpoint, error) {
		return s.checkpoints(ctx, checkpointsEverywhereSQL, after.ID, maxCheckpoints)
	})
}

// pages is every page that read has, each after the last of the one before.
func pages[T any](size int, read func(after T) ([]T, error)) ([]T, error) {
	var all []T
	var after T
	for {
		page, err := read(after)
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
		if len(page) < size {
			return all, nil
		}
		after = page[len(page)-1]
	}
}

// DropCheckpoints deletes them.
func (s *Store) DropCheckpoints(ctx context.Context, ids []CheckpointID) error {
	list, err := toJSON(ids)
	if err == nil {
		_, err = s.db.Write.ExecContext(ctx, checkpointsDropSQL, list)
	}
	if err != nil {
		return fmt.Errorf("drop files that were kept: %w", err)
	}
	return nil
}

// Place is where a workspace is, and since when nothing is there: the zero
// time while something is.
type Place struct {
	Workspace agentsapi.WorkspaceID
	Root      string
	Gone      time.Time
	num       int64
}

// Places are those of all workspaces.
func (s *Store) Places(ctx context.Context) ([]Place, error) {
	return pages(maxWorkspaces, func(after Place) ([]Place, error) {
		return collect(ctx, s.db.Read, "list where the workspaces are", func(r *sql.Rows) (p Place, err error) {
			var gone sql.NullInt64
			err = r.Scan(&p.num, &p.Workspace, &p.Root, &gone)
			if gone.Valid {
				p.Gone = millis(gone.Int64)
			}
			return p, err
		}, placesSQL, after.num, maxWorkspaces)
	})
}

// SetGone records since when nothing is where a workspace was, the zero time
// when something is again.
func (s *Store) SetGone(ctx context.Context, id agentsapi.WorkspaceID, since time.Time) error {
	if _, err := s.db.Write.ExecContext(ctx, goneSetSQL, sql.NullInt64{Int64: since.UnixMilli(), Valid: !since.IsZero()}, id); err != nil {
		return fmt.Errorf("record whether the workspace %s is there: %w", id, err)
	}
	return nil
}

// Rewind is what undoes one: what the session and its files were before.
type Rewind struct {
	Restored agentsapi.Restores
	// Undo is the latest rewind before it, 0 for none.
	Undo    agentsapi.RewindID
	Todos   []agentsapi.Todo
	Context int64
	// Files is "" for one that did not put files back, and for one whose files
	// are no longer kept.
	Files checkpoint.ID
}

const (
	rewindAddSQL = `INSERT INTO rewinds (session, restored, former, todos, context) VALUES (?, ?, ?, ?, ?) RETURNING id`
	rewindSQL    = `SELECT r.restored, r.former, r.todos, r.context, coalesce(c.files, '') FROM rewinds r LEFT JOIN checkpoints c ON c.rewind = r.id WHERE r.id = ? AND r.session = ?`

	saidInSQL          = `SELECT ` + messageColumns + ` FROM messages WHERE id = ? AND session = ? AND dropped IS NULL`
	messagesDropSQL    = `UPDATE messages SET dropped = ? WHERE session = ? AND dropped IS NULL AND id >= ?`
	messagesDroppedSQL = `SELECT ` + messageColumns + ` FROM messages WHERE session = ? AND dropped >= ?`
	messagesReturnSQL  = `UPDATE messages SET dropped = NULL WHERE session = ? AND dropped >= ?`
	messagesForgetSQL  = `DELETE FROM messages WHERE session = ? AND dropped IS NOT NULL`
	seenDropSQL        = `DELETE FROM seen WHERE session = ?`
)

// AddRewind records what undoes a rewind that is about to begin, and returns
// the session with it.
func (s *Store) AddRewind(ctx context.Context, session agentsapi.Session, r Rewind) (agentsapi.Session, error) {
	todos, err := optional(r.Todos, len(r.Todos) > 0)
	if err != nil {
		return session, fmt.Errorf("record how to undo a rewind: %w", err)
	}
	err = s.db.InTx(ctx, "record how to undo a rewind", func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, rewindAddSQL, session.ID, r.Restored, r.Undo, todos, r.Context).Scan(&session.Undo); err != nil {
			return err
		}
		if r.Files != "" {
			if err := addCheckpoint(ctx, tx, Checkpoint{Workspace: session.Workspace, Rewind: session.Undo, Files: r.Files}); err != nil {
				return err
			}
		}
		return setSession(ctx, tx, session)
	})
	return session, err
}

// Rewind is what undoes the rewind id of a session.
func (s *Store) Rewind(ctx context.Context, session agentsapi.SessionID, id agentsapi.RewindID) (Rewind, error) {
	var r Rewind
	var todos sql.NullString
	if err := s.db.Read.QueryRowContext(ctx, rewindSQL, id, session).Scan(&r.Restored, &r.Undo, &todos, &r.Context, &r.Files); err != nil {
		return Rewind{}, notFound(err, "the session has no rewind %d", id)
	}
	held, err := fromOptional[[]agentsapi.Todo](todos)
	if err != nil {
		return Rewind{}, fmt.Errorf("read the rewind %d: %w", id, err)
	}
	if held != nil {
		r.Todos = *held
	}
	return r, nil
}

// SaidIn is what the user, or another session, said as the message id of a
// session.
func (s *Store) SaidIn(ctx context.Context, session agentsapi.SessionID, id agentsapi.MessageID) (Message, error) {
	found, err := s.messages(ctx, fmt.Sprintf("read message %d", id), saidInSQL, id, session)
	if err != nil {
		return Message{}, err
	}
	if len(found) == 0 || !found[0].Kind.Asks() {
		return Message{}, agentsapi.Errorf(agentsapi.CodeNotFound, "the session has no prompt %d", id)
	}
	return found[0], nil
}

// DropMessages takes the messages from one on out of a session, for its rewind
// Undo to bring back, forgets what its model saw of files, and stores the
// session as it is then.
func (s *Store) DropMessages(ctx context.Context, session agentsapi.Session, from agentsapi.MessageID) error {
	return s.db.InTx(ctx, "drop the end of a session", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, messagesDropSQL, session.Undo, session.ID, from); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, seenDropSQL, session.ID); err != nil {
			return err
		}
		return setSession(ctx, tx, session)
	})
}

// Dropped are the messages that a rewind of a session and those after it
// dropped, while they can be brought back.
func (s *Store) Dropped(ctx context.Context, session agentsapi.SessionID, since agentsapi.RewindID) ([]Message, error) {
	found, err := s.messages(ctx, "read the messages that were dropped", messagesDroppedSQL, session, since)
	slices.SortFunc(found, func(a, b Message) int { return cmp.Compare(a.ID, b.ID) })
	return found, err
}

// ReturnMessages brings them back, and stores the session as it is then.
func (s *Store) ReturnMessages(ctx context.Context, session agentsapi.Session, since agentsapi.RewindID) error {
	return s.db.InTx(ctx, "bring back the end of a session", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, messagesReturnSQL, session.ID, since); err != nil {
			return err
		}
		return setSession(ctx, tx, session)
	})
}

// ForgetDropped deletes the messages that rewinds of a session dropped, and
// reports whether there were any.
func (s *Store) ForgetDropped(ctx context.Context, session agentsapi.SessionID) (bool, error) {
	done, err := s.db.Write.ExecContext(ctx, messagesForgetSQL, session)
	if err != nil {
		return false, fmt.Errorf("delete the messages that were dropped: %w", err)
	}
	n, err := done.RowsAffected()
	return n > 0, err
}

const (
	writtenAddSQL = `INSERT OR IGNORE INTO written (session, path, digest) VALUES (?, ?, ?)`
	writtenSQL    = `SELECT j.key FROM json_each(?) j CROSS JOIN written w ON w.session = ? AND w.path = j.value ->> 0 AND w.digest = j.value ->> 1`
)

// AddWritten records that a tool of a session wrote a file, and the
// checkpoint.Digest of what.
func (s *Store) AddWritten(ctx context.Context, session agentsapi.SessionID, path, digest string) error {
	if _, err := s.db.Write.ExecContext(ctx, writtenAddSQL, session, path, digest); err != nil {
		return fmt.Errorf("record that %s was written: %w", path, err)
	}
	return nil
}

// Content is what a file holds, by its checkpoint.Digest.
type Content struct{ Path, Digest string }

// Written reports for each of files whether a tool of the session wrote that
// content of it.
func (s *Store) Written(ctx context.Context, session agentsapi.SessionID, files []Content) ([]bool, error) {
	pairs := make([][2]string, len(files))
	for i, f := range files {
		pairs[i] = [2]string{f.Path, f.Digest}
	}
	list, err := toJSON(pairs)
	if err != nil {
		return nil, err
	}
	found, err := collect(ctx, s.db.Read, "look up who wrote the files", func(r *sql.Rows) (i int, err error) { return i, r.Scan(&i) }, writtenSQL, list, session)
	if err != nil {
		return nil, err
	}
	out := make([]bool, len(files))
	for _, i := range found {
		out[i] = true
	}
	return out, nil
}
