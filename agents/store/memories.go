package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/lib/sqlitedb"
)

// Memory is something a session keeps for later ones.
type Memory struct {
	ID string
	// Scope is the project it is of, "" for all.
	Scope    string
	Category string
	Title    string
	Content  string
	Pinned   bool
	Updated  time.Time
}

const (
	memoryHead = `m.id, m.scope, m.category, m.title, m.pinned, m.updated`

	memorySetSQL = `INSERT INTO memories (id, scope, category, title, content, pinned, updated, uses) VALUES (?, ?, ?, ?, ?, ?, ?, 0)
		ON CONFLICT (scope, title) DO UPDATE SET category = excluded.category, content = excluded.content, pinned = excluded.pinned, updated = excluded.updated
		RETURNING id`
	memoryUseSQL = `UPDATE memories SET uses = uses + 1 WHERE id = ? AND scope IN ('', ?)
		RETURNING id, scope, category, title, pinned, updated, content`
	memoryDeleteSQL = `DELETE FROM memories WHERE id = ? AND scope IN ('', ?) RETURNING title`
	memoriesSQL     = `SELECT ` + memoryHead + ` FROM memories m WHERE m.scope = ? ORDER BY m.pinned DESC, m.updated DESC, m.num DESC LIMIT ?`
	memoriesFindSQL = `SELECT ` + memoryHead + ` FROM memory_texts t JOIN memories m ON m.num = t.rowid
		WHERE memory_texts MATCH ? AND m.scope IN ('', ?) ORDER BY t.rank LIMIT ?`
	// memoriesTrimSQL drops the least used of a scope past a number of them.
	memoriesTrimSQL = `DELETE FROM memories WHERE num IN (
			SELECT num FROM memories WHERE scope = ?1 AND pinned = 0 AND id <> ?2 ORDER BY uses, updated, num
			LIMIT max(0, (SELECT count(*) FROM memories WHERE scope = ?1) - ?3)
		)`

	// MaxMemories is how many memories a scope holds.
	MaxMemories = 500
)

func scanMemory(row scanner, more ...any) (Memory, error) {
	var m Memory
	var updated int64
	err := row.Scan(append([]any{&m.ID, &m.Scope, &m.Category, &m.Title, &m.Pinned, &updated}, more...)...)
	m.Updated = millis(updated)
	return m, err
}

// SetMemory stores m, in place of the one of its scope with the same title,
// whose id it then has. The least used that are not pinned go when a scope
// holds too many.
func (s *Store) SetMemory(ctx context.Context, m Memory) (id string, err error) {
	err = s.db.InTx(ctx, "store a memory", func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, memorySetSQL, m.ID, m.Scope, m.Category, m.Title, m.Content, m.Pinned, m.Updated.UnixMilli()).Scan(&id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, memoriesTrimSQL, m.Scope, id, MaxMemories)
		return err
	})
	return id, err
}

// UseMemory is the memory id, of all projects or of scope, and counts that it
// was read.
func (s *Store) UseMemory(ctx context.Context, id, scope string) (Memory, error) {
	var content string
	m, err := scanMemory(s.db.Write.QueryRowContext(ctx, memoryUseSQL, id, scope), &content)
	if err != nil {
		return Memory{}, fmt.Errorf("read a memory: %w", noMemory(err, id))
	}
	m.Content = content
	return m, nil
}

func noMemory(err error, id string) error { return notFound(err, "there is no memory %q", id) }

// DeleteMemory deletes the memory id, of all projects or of scope, and is its
// title.
func (s *Store) DeleteMemory(ctx context.Context, id, scope string) (title string, err error) {
	if err := s.db.Write.QueryRowContext(ctx, memoryDeleteSQL, id, scope).Scan(&title); err != nil {
		return "", fmt.Errorf("delete a memory: %w", noMemory(err, id))
	}
	return title, nil
}

// Memories are those of a scope without their contents, the pinned ones
// first and then the latest.
func (s *Store) Memories(ctx context.Context, scope string) ([]Memory, error) {
	return collect(ctx, s.db.Read, "list the memories", func(r *sql.Rows) (Memory, error) { return scanMemory(r) }, memoriesSQL, scope, MaxMemories)
}

// FindMemories are the memories of all projects and of scope that hold the
// words of query, the best first, without their contents.
func (s *Store) FindMemories(ctx context.Context, scope, query string, most int) ([]Memory, error) {
	words, err := sqlitedb.MatchWords(query)
	if err != nil {
		return nil, agentsapi.Errorf(agentsapi.CodeInvalid, "search the memories: %v", err)
	}
	return collect(ctx, s.db.Read, "search the memories", func(r *sql.Rows) (Memory, error) { return scanMemory(r) }, memoriesFindSQL, words, scope, most)
}
