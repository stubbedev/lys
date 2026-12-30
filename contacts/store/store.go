// Package store keeps address books in SQLite: what itemsync knows of their
// items, and beside it what people are listed and found by, which changes with
// them in one transaction.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/sqlstore"
	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/textsearch"
)

// Store is the address books and what they hold.
type Store struct {
	db    *sqlitedb.DB
	words *textsearch.Vocabulary
}

// Open opens the store at path. What was changed offline is nowhere else, so it
// survives a power cut.
func Open(ctx context.Context, path string) (*Store, error) {
	db, err := sqlitedb.Open(ctx, sqlitedb.Config{Path: path, Migrations: migrations(), Survives: sqlitedb.PowerCut})
	if err != nil {
		return nil, fmt.Errorf("open the contacts: %w", err)
	}
	return &Store{db: db, words: textsearch.NewVocabulary(db.Read, "card_words")}, nil
}

// Close closes the store.
func (s *Store) Close() error {
	s.words.Close()
	return s.db.Close()
}

// ErrNoBook is an address book there is none of.
var ErrNoBook = errors.New("no such address book")

// Book is an address book and where it is kept. Place is a folder, or the address
// of a collection on a server.
type Book struct {
	ID       contactsapi.BookID
	Kind     contactsapi.Kind
	Name     string
	Account  string
	Place    string
	ReadOnly bool
	Usual    bool
}

const (
	bookColumns = `key, kind, account, place, name, read_only, usual`
	// booksSQL, removedSQL and usualDropSQL go through every address book: there
	// are as many as a person keeps.
	booksSQL       = `SELECT ` + bookColumns + ` FROM books WHERE removed = 0 ORDER BY account, id`
	removedSQL     = `SELECT ` + bookColumns + ` FROM books WHERE removed = 1 ORDER BY id`
	bookAddSQL     = `INSERT INTO books (key, kind, account, place, name, read_only) VALUES (?, ?, ?, ?, ?, ?)`
	bookSetSQL     = `UPDATE books SET place = ?, name = ?, read_only = ? WHERE key = ? AND removed = 0`
	bookRemovedSQL = `UPDATE books SET removed = ? WHERE key = ?`
	bookDropSQL    = `DELETE FROM books WHERE key = ?`
	bookRowSQL     = `SELECT id FROM books WHERE key = ?`
	usualDropSQL   = `UPDATE books SET usual = 0 WHERE usual = 1`
	usualSetSQL    = `UPDATE books SET usual = 1 WHERE key = ? AND removed = 0`
)

func (s *Store) books(ctx context.Context, query string) ([]Book, error) {
	out, err := sqlitedb.All(ctx, s.db.Read, func(rows *sql.Rows, b *Book) error {
		return rows.Scan(&b.ID, &b.Kind, &b.Account, &b.Place, &b.Name, &b.ReadOnly, &b.Usual)
	}, query)
	if err != nil {
		return nil, fmt.Errorf("list the address books: %w", err)
	}
	return out, nil
}

// Books are the address books there are, by account.
func (s *Store) Books(ctx context.Context) ([]Book, error) { return s.books(ctx, booksSQL) }

// Removed are those that were removed and are not forgotten yet.
func (s *Store) Removed(ctx context.Context) ([]Book, error) { return s.books(ctx, removedSQL) }

// AddBook adds b, whose ID no other has.
func (s *Store) AddBook(ctx context.Context, b Book) error {
	if _, err := s.db.Write.ExecContext(ctx, bookAddSQL, b.ID, b.Kind, b.Account, b.Place, b.Name, b.ReadOnly); err != nil {
		return fmt.Errorf("add the address book %q: %w", b.Name, err)
	}
	return nil
}

// known is ErrNoBook for a statement that met no address book.
func known(done sql.Result, err error, id contactsapi.BookID) error {
	if err != nil {
		return err
	}
	n, err := done.RowsAffected()
	if err == nil && n == 0 {
		err = fmt.Errorf("%w: %s", ErrNoBook, id)
	}
	return err
}

// SetBook makes the address book of b's ID as b is, but for its kind, its account
// and whether it is the usual one, which stay.
func (s *Store) SetBook(ctx context.Context, b Book) error {
	done, err := s.db.Write.ExecContext(ctx, bookSetSQL, b.Place, b.Name, b.ReadOnly, b.ID)
	if err = known(done, err, b.ID); err != nil {
		return fmt.Errorf("change the address book %q: %w", b.Name, err)
	}
	return nil
}

// Remove hides the address book, and its people, until Restore or Forget.
func (s *Store) Remove(ctx context.Context, id contactsapi.BookID) error {
	return s.db.InTx(ctx, "remove the address book "+string(id), func(tx *sql.Tx) error {
		row, err := bookRow(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, bookRemovedSQL, true, id); err != nil {
			return err
		}
		return dropCards(ctx, tx, cardsOfBookSQL, row)
	})
}

// Restore brings a removed address book back.
func (s *Store) Restore(ctx context.Context, id contactsapi.BookID) error {
	return s.db.InTx(ctx, "bring back the address book "+string(id), func(tx *sql.Tx) error {
		row, err := bookRow(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, bookRemovedSQL, false, id); err != nil {
			return err
		}
		return reindex(ctx, tx, row)
	})
}

// Forget deletes the address book with all it has.
func (s *Store) Forget(ctx context.Context, id contactsapi.BookID) error {
	if err := s.db.InTx(ctx, "forget the address book "+string(id), func(tx *sql.Tx) error {
		row, err := bookRow(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := dropCards(ctx, tx, cardsOfBookSQL, row); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, bookDropSQL, id)
		return err
	}); err != nil {
		return err
	}
	return sqlstore.Forget(ctx, s.db, string(id))
}

// SetUsual has new contacts go to the address book, or to none that was chosen
// for "".
func (s *Store) SetUsual(ctx context.Context, id contactsapi.BookID) error {
	return s.db.InTx(ctx, "choose the usual address book", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, usualDropSQL); err != nil || id == "" {
			return err
		}
		done, err := tx.ExecContext(ctx, usualSetSQL, id)
		return known(done, err, id)
	})
}

func bookRow(ctx context.Context, db interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}, id contactsapi.BookID,
) (row int64, err error) {
	if err = db.QueryRowContext(ctx, bookRowSQL, id).Scan(&row); errors.Is(err, sql.ErrNoRows) {
		err = ErrNoBook
	}
	return row, err
}

// Items are the records of an address book, for an itemsync.Engine.
func (s *Store) Items(ctx context.Context, id contactsapi.BookID) (itemsync.Store, error) {
	row, err := bookRow(ctx, s.db.Read, id)
	if err != nil {
		return nil, fmt.Errorf("open the address book %s: %w", id, err)
	}
	items, err := sqlstore.Open(ctx, s.db, string(id), index{book: row})
	if err != nil {
		return nil, fmt.Errorf("open the address book %s: %w", id, err)
	}
	return items, nil
}

// Problems are the changes that did not go as they were made, those of an address
// book by its ID.
func (s *Store) Problems() sqlstore.Problems { return sqlstore.Problems{DB: s.db} }

// Marks remember what others kept before that was taken over.
func (s *Store) Marks() sqlitedb.Marks { return sqlitedb.Marks{DB: s.db} }
