package store

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
)

const (
	changesAddSQL = `INSERT INTO changes (message, idx, path, added, removed)
		SELECT ?, ?, value ->> '$.path', value ->> '$.added', value ->> '$.removed' FROM json_each(?) WHERE true
		ON CONFLICT (message, idx, path) DO UPDATE SET added = excluded.added, removed = excluded.removed`

	// changedSQL are the changes of a session and of those it started that work
	// in the same place.
	changedSQL = `WITH RECURSIVE under (id, root) AS (
			SELECT id, session ->> '$.worktree.root' FROM sessions WHERE id = ?
			UNION ALL SELECT s.id, u.root FROM under u CROSS JOIN sessions s ON s.parent = u.id AND s.deleted IS NULL AND s.session ->> '$.worktree.root' IS u.root
		) SELECT c.path, c.added, c.removed FROM under CROSS JOIN messages m ON m.session = under.id AND m.dropped IS NULL CROSS JOIN changes c ON c.message = m.id`
)

// ChangedFiles are the files that a session changed, and those it started in
// the same place, by their paths.
func (s *Store) ChangedFiles(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.ChangedFile, error) {
	all, err := collect(ctx, s.db.Read, fmt.Sprintf("list what the session %s changed", id), func(r *sql.Rows) (c agentsapi.ChangedFile, err error) {
		return c, r.Scan(&c.Path, &c.Added, &c.Removed)
	}, changedSQL, id)
	if err != nil {
		return nil, err
	}
	files := map[string]agentsapi.ChangedFile{}
	for _, c := range all {
		had := files[c.Path]
		files[c.Path] = agentsapi.ChangedFile{Path: c.Path, Added: had.Added + c.Added, Removed: had.Removed + c.Removed}
	}
	return slices.SortedFunc(maps.Values(files), func(a, b agentsapi.ChangedFile) int { return strings.Compare(a.Path, b.Path) }), nil
}
