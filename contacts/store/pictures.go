package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const (
	pictureSQL    = `SELECT data FROM pictures WHERE picture = ? AND side = ?`
	pictureSetSQL = `INSERT INTO pictures (picture, side, data) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`
	// picturesTidySQL goes through the pictures that were shown.
	picturesTidySQL = `DELETE FROM pictures WHERE NOT EXISTS (SELECT 1 FROM cards c WHERE c.picture = pictures.picture AND c.picture != '')`
)

// Picture is the picture of a key at a side, 0 for as it was given, that was kept,
// false for none.
func (s *Store) Picture(ctx context.Context, key string, side int) (data []byte, there bool, err error) {
	switch err := s.db.Read.QueryRowContext(ctx, pictureSQL, key, side).Scan(&data); {
	case errors.Is(err, sql.ErrNoRows):
		return nil, false, nil
	case err != nil:
		return nil, false, fmt.Errorf("read a picture: %w", err)
	}
	return data, true, nil
}

// SetPicture keeps a picture at a side.
func (s *Store) SetPicture(ctx context.Context, key string, side int, data []byte) error {
	if _, err := s.db.Write.ExecContext(ctx, pictureSetSQL, key, side, data); err != nil {
		return fmt.Errorf("keep a picture: %w", err)
	}
	return nil
}
