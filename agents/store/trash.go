package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
)

const (
	sessionTrashSQL = `UPDATE sessions SET deleted = ? WHERE id IN (SELECT value FROM json_each(?)) AND deleted IS NULL`

	trashedSQL = `SELECT s.deleted, p.deleted IS NOT NULL FROM sessions s LEFT JOIN sessions p ON p.id = s.parent WHERE s.id = ? AND s.deleted IS NOT NULL`

	sessionRestoreSQL = `WITH RECURSIVE under (id) AS (
			SELECT id FROM sessions WHERE id = ?1
			UNION ALL SELECT s.id FROM under u JOIN sessions s ON s.parent = u.id AND +s.deleted = ?2
		) UPDATE sessions SET deleted = NULL WHERE id IN (SELECT id FROM under)`

	expiredSQL        = `SELECT id, workspace, session FROM sessions WHERE deleted <= ? ORDER BY deleted, num DESC LIMIT ?`
	sessionsDeleteSQL = `DELETE FROM sessions WHERE id IN (SELECT value FROM json_each(?))`

	deletedSQL = `SELECT session, deleted FROM sessions WHERE deleted IS NOT NULL AND parent IS NULL ORDER BY deleted DESC, num LIMIT ?`

	// purgedEach is how many sessions one step of a purge takes.
	purgedEach = 200
)

// TrashSessions deletes sessions at now, so that RestoreSession can bring
// them back until they are purged. Ids are a session and its descendants.
func (s *Store) TrashSessions(ctx context.Context, ids []agentsapi.SessionID, now time.Time) error {
	list, err := toJSON(ids)
	if err == nil {
		_, err = s.db.Write.ExecContext(ctx, sessionTrashSQL, now.UnixMilli(), list)
	}
	if err != nil {
		return fmt.Errorf("delete the session %s: %w", ids[0], err)
	}
	return nil
}

// RestoreSession brings a deleted session back, with the descendants that were
// deleted with it.
func (s *Store) RestoreSession(ctx context.Context, id agentsapi.SessionID) error {
	return s.db.InTx(ctx, fmt.Sprintf("bring the session %s back", id), func(tx *sql.Tx) error {
		var deleted int64
		var orphan bool
		if err := tx.QueryRowContext(ctx, trashedSQL, id).Scan(&deleted, &orphan); err != nil {
			return notFound(err, "there is no deleted session %q", id)
		}
		if orphan {
			return agentsapi.Errorf(agentsapi.CodeInvalid, "the session that started %q is deleted too; bring that one back", id)
		}
		_, err := tx.ExecContext(ctx, sessionRestoreSQL, id, deleted)
		return err
	})
}

// DeletedSessions lists the sessions of the user that can be brought back, the
// latest deleted first.
func (s *Store) DeletedSessions(ctx context.Context) ([]agentsapi.DeletedSession, error) {
	return collect(ctx, s.db.Read, "list the deleted sessions", func(r *sql.Rows) (agentsapi.DeletedSession, error) {
		var text string
		var deleted int64
		if err := r.Scan(&text, &deleted); err != nil {
			return agentsapi.DeletedSession{}, err
		}
		d := agentsapi.DeletedSession{Deleted: millis(deleted)}
		return d, json.Unmarshal([]byte(text), &d.Session)
	}, deletedSQL, maxSessions)
}

// Purged is a session that is gone for good, and the workspace it was of.
type Purged struct {
	Session   agentsapi.SessionID
	Workspace agentsapi.WorkspaceID
	// Copy is the copy of the project that a session of the user worked in,
	// nil for none.
	Copy *agentsapi.Worktree
}

// Expired are some of the sessions that were deleted by then, each after those
// that it started, none when there are none.
func (s *Store) Expired(ctx context.Context, by time.Time) ([]Purged, error) {
	return collect(ctx, s.db.Read, "list the sessions that were deleted long ago", func(r *sql.Rows) (Purged, error) {
		var p Purged
		var text []byte
		if err := r.Scan(&p.Session, &p.Workspace, &text); err != nil {
			return p, err
		}
		var session agentsapi.Session
		err := json.Unmarshal(text, &session)
		if session.Parent == "" {
			p.Copy = session.Worktree
		}
		return p, err
	}, expiredSQL, by.UnixMilli(), purgedEach)
}

// DeleteSessions deletes sessions for good, with their descendants and all
// they hold. What they cost stays counted.
func (s *Store) DeleteSessions(ctx context.Context, ids []agentsapi.SessionID) error {
	list, err := toJSON(ids)
	if err == nil {
		_, err = s.db.Write.ExecContext(ctx, sessionsDeleteSQL, list)
	}
	if err != nil {
		return fmt.Errorf("delete %d sessions for good: %w", len(ids), err)
	}
	return nil
}
