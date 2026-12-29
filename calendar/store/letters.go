package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/sqlitedb"
)

const (
	letterAddSQL     = `INSERT INTO letters (letter, due) VALUES (?, ?)`
	letterNextSQL    = `SELECT id, letter, due, attempts, failure FROM letters ORDER BY due, id LIMIT 1`
	letterTriedSQL   = `UPDATE letters SET attempts = attempts + 1 WHERE id = ?`
	letterFailedSQL  = `UPDATE letters SET due = ?, failure = ? WHERE id = ?`
	letterDropSQL    = `DELETE FROM letters WHERE id = ?`
	lettersUntoldSQL = `DELETE FROM letters WHERE attempts = 0 AND id IN (SELECT value FROM json_each(?))`
	lettersFailedSQL = `SELECT id, letter, due, attempts, failure FROM letters WHERE failure != '' ORDER BY id LIMIT ?`
	lettersNowSQL    = `UPDATE letters SET due = ? WHERE failure != ''`
)

// Letter is a message that waits to be sent, in its writer's own form.
type Letter struct {
	ID   int64
	Data []byte
	Due  time.Time
	// Attempts is how often it was tried, and Failure what came of the last.
	Attempts int
	Failure  string
}

func scanLetter(row interface{ Scan(dest ...any) error }) (Letter, error) {
	var l Letter
	var due int64
	err := row.Scan(&l.ID, &l.Data, &due, &l.Attempts, &l.Failure)
	l.Due = time.Unix(due, 0)
	return l, err
}

// AddLetters has letters wait to be sent at due, all or none.
func (s *Store) AddLetters(ctx context.Context, due time.Time, letters ...[]byte) ([]int64, error) {
	ids := make([]int64, len(letters))
	err := s.db.InTx(ctx, "queue messages", func(tx *sql.Tx) error {
		for i, letter := range letters {
			done, err := tx.ExecContext(ctx, letterAddSQL, letter, due.Unix())
			if err != nil {
				return err
			}
			if ids[i], err = done.LastInsertId(); err != nil {
				return err
			}
		}
		return nil
	})
	return ids, err
}

// NextLetter is the one to send first, false for none.
func (s *Store) NextLetter(ctx context.Context) (Letter, bool, error) {
	l, err := scanLetter(s.db.Read.QueryRowContext(ctx, letterNextSQL))
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Letter{}, false, nil
	case err != nil:
		return Letter{}, false, fmt.Errorf("read the messages to send: %w", err)
	}
	return l, true, nil
}

// TryLetter notes that a letter is about to be sent, and reports false for one
// that is not there any more.
func (s *Store) TryLetter(ctx context.Context, id int64) (bool, error) {
	done, err := s.db.Write.ExecContext(ctx, letterTriedSQL, id)
	if err != nil {
		return false, fmt.Errorf("send a message: %w", err)
	}
	n, err := done.RowsAffected()
	return n == 1, err
}

// LetterFailed has a letter that could not be sent wait until due.
func (s *Store) LetterFailed(ctx context.Context, id int64, due time.Time, failure string) error {
	if _, err := s.db.Write.ExecContext(ctx, letterFailedSQL, due.Unix(), failure, id); err != nil {
		return fmt.Errorf("keep a message to send: %w", err)
	}
	return nil
}

// DropLetter is done with a letter.
func (s *Store) DropLetter(ctx context.Context, id int64) error {
	if _, err := s.db.Write.ExecContext(ctx, letterDropSQL, id); err != nil {
		return fmt.Errorf("take out a message to send: %w", err)
	}
	return nil
}

// errTried is a letter that may have been sent.
var errTried = errors.New("a message was sent already")

// Unsend takes letters out that none of was tried yet, and reports whether it
// did: all or none.
func (s *Store) Unsend(ctx context.Context, ids []int64) (bool, error) {
	names, err := sqlitedb.List(ids)
	if err != nil {
		return false, err
	}
	err = s.db.InTx(ctx, "take back messages", func(tx *sql.Tx) error {
		done, err := tx.ExecContext(ctx, lettersUntoldSQL, names)
		if err != nil {
			return err
		}
		n, err := done.RowsAffected()
		if err == nil && n != int64(len(ids)) {
			err = errTried
		}
		return err
	})
	if errors.Is(err, errTried) {
		return false, nil
	}
	return err == nil, err
}

// FailedLetters are those that could not be sent yet.
func (s *Store) FailedLetters(ctx context.Context, limit int) ([]Letter, error) {
	var out []Letter
	err := sqlitedb.Each(ctx, s.db.Read, func(rows *sql.Rows) error {
		l, err := scanLetter(rows)
		out = append(out, l)
		return err
	}, lettersFailedSQL, limit)
	if err != nil {
		return nil, fmt.Errorf("read the messages that were not sent: %w", err)
	}
	return out, nil
}

// RetryLetter has one that failed be due at a time, as if it had not.
func (s *Store) RetryLetter(ctx context.Context, id int64, due time.Time) error {
	return s.LetterFailed(ctx, id, due, "")
}

// RetryLetters has those that failed be due at a time.
func (s *Store) RetryLetters(ctx context.Context, due time.Time) error {
	if _, err := s.db.Write.ExecContext(ctx, lettersNowSQL, due.Unix()); err != nil {
		return fmt.Errorf("send the messages again: %w", err)
	}
	return nil
}
