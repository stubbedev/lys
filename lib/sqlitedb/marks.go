package sqlitedb

import (
	"context"
	"fmt"
)

// MarksSchema makes the table of Marks.
const MarksSchema = `CREATE TABLE marks (
		mark TEXT PRIMARY KEY
	) STRICT, WITHOUT ROWID;`

const (
	markedSQL = `SELECT EXISTS (SELECT 1 FROM marks WHERE mark = ?)`
	markSQL   = `INSERT INTO marks (mark) VALUES (?) ON CONFLICT DO NOTHING`
)

// Marks remember what was done once and is not done again.
type Marks struct{ DB *DB }

// Marked reports whether what was marked.
func (m Marks) Marked(ctx context.Context, what string) (there bool, err error) {
	if err := m.DB.Read.QueryRowContext(ctx, markedSQL, what).Scan(&there); err != nil {
		return false, fmt.Errorf("look whether %s was done: %w", what, err)
	}
	return there, nil
}

// Mark remembers what.
func (m Marks) Mark(ctx context.Context, what string) error {
	if _, err := m.DB.Write.ExecContext(ctx, markSQL, what); err != nil {
		return fmt.Errorf("remember that %s was done: %w", what, err)
	}
	return nil
}
