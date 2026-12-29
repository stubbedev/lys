package store

import (
	"context"
	"fmt"
)

const (
	adoptedSQL    = `SELECT EXISTS (SELECT 1 FROM adopted WHERE folder = ?)`
	adoptedSetSQL = `INSERT INTO adopted (folder) VALUES (?) ON CONFLICT DO NOTHING`
)

// Adopted reports whether the folder was made a calendar once, for the shell's
// configuration that named it.
func (s *Store) Adopted(ctx context.Context, folder string) (there bool, err error) {
	if err := s.db.Read.QueryRowContext(ctx, adoptedSQL, folder).Scan(&there); err != nil {
		return false, fmt.Errorf("look for the folder %s: %w", folder, err)
	}
	return there, nil
}

// SetAdopted remembers that the folder was made a calendar.
func (s *Store) SetAdopted(ctx context.Context, folder string) error {
	if _, err := s.db.Write.ExecContext(ctx, adoptedSetSQL, folder); err != nil {
		return fmt.Errorf("remember the folder %s: %w", folder, err)
	}
	return nil
}
