// Package sqlitedb opens the SQLite databases lys keeps on disk: one
// writer and a few readers over a write-ahead log, with a schema that is
// brought up to date in steps.
package sqlitedb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // the pure-Go sqlite driver, with FTS5

	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/lib/livedb"
	"github.com/stubbedev/lys/lib/urischeme"
)

// Driver is the name of the driver that Open uses unless told otherwise.
const Driver = "sqlite"

// maxReaders is how many connections read at once.
const maxReaders = 4

// Migration is one step of a schema. Once released it does not change:
// what comes after it is another step.
type Migration struct {
	// Schema is run first, and Fill, unless it is nil, after it in the
	// same transaction.
	Schema string
	Fill   func(ctx context.Context, tx *sql.Tx) error
}

// Durability is what a transaction that was committed survives.
type Durability int

const (
	// Crash is a crash of the program. After a power cut the last ones may
	// be missing, and none is half there.
	Crash Durability = iota
	// PowerCut is a power cut too, at the price of a wait for the disk in
	// each. It is for what exists nowhere else.
	PowerCut
)

// synchronous is d as SQLite calls it.
func (d Durability) synchronous() string {
	if d == PowerCut {
		return "FULL"
	}
	return "NORMAL"
}

// Config is a database to open.
type Config struct {
	Path string
	// Migrations are the steps of the schema from an empty database on.
	Migrations []Migration
	Survives   Durability
	// Driver is the database/sql driver, Driver when empty.
	Driver string
}

// DB is an open database. Foreign keys are enforced.
type DB struct {
	// Write is one connection, whose transactions take the write lock when
	// they begin. Read cannot write, and does not wait for Write.
	Write, Read *sql.DB
	release     func()
}

func (c Config) dsn(key, value string) string {
	q := url.Values{}
	q.Set("_busy_timeout", "5000")
	q.Set("_foreign_keys", "1")
	q.Set("_journal_mode", "WAL")
	q.Set("_synchronous", c.Survives.synchronous())
	q.Set(key, value)
	return urischeme.AnyFile + fileuri.EncodePath(c.Path) + "?" + q.Encode()
}

// Open opens the database, making it and its directory when there is none,
// and brings its schema up to date.
func Open(ctx context.Context, cfg Config) (*DB, error) {
	if cfg.Driver == "" {
		cfg.Driver = Driver
	}
	if err := os.MkdirAll(filepath.Dir(cfg.Path), 0o700); err != nil {
		return nil, fmt.Errorf("database %s: create its directory: %w", cfg.Path, err)
	}
	db := &DB{release: livedb.Hold(cfg.Path)}
	if err := db.open(ctx, cfg); err != nil {
		return nil, errors.Join(fmt.Errorf("database %s: %w", cfg.Path, err), db.Close())
	}
	return db, nil
}

func (d *DB) open(ctx context.Context, cfg Config) error {
	var err error
	if d.Write, err = sql.Open(cfg.Driver, cfg.dsn("_txlock", "immediate")); err != nil {
		return fmt.Errorf("open: %w", err)
	}
	d.Write.SetMaxOpenConns(1)
	if err := d.migrate(ctx, cfg.Migrations); err != nil {
		return err
	}
	if d.Read, err = sql.Open(cfg.Driver, cfg.dsn("_query_only", "1")); err != nil {
		return fmt.Errorf("open for reading: %w", err)
	}
	d.Read.SetMaxOpenConns(maxReaders)
	return nil
}

// Close closes every connection.
func (d *DB) Close() error {
	defer d.release()
	var errs []error
	for _, db := range [...]*sql.DB{d.Read, d.Write} {
		if db != nil {
			errs = append(errs, db.Close())
		}
	}
	return errors.Join(errs...)
}

// migrate runs the steps the database has not had. PRAGMA user_version is
// how many it had.
func (d *DB) migrate(ctx context.Context, steps []Migration) error {
	var version int
	if err := d.Write.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("read the schema version: %w", err)
	}
	if version > len(steps) {
		return fmt.Errorf("the schema is at version %d, past the %d this program knows", version, len(steps))
	}
	for v := version; v < len(steps); v++ {
		if err := d.InTx(ctx, fmt.Sprintf("migrate to schema version %d", v+1), func(tx *sql.Tx) error {
			return steps[v].apply(ctx, tx, v+1)
		}); err != nil {
			return err
		}
	}
	return nil
}

func (m Migration) apply(ctx context.Context, tx *sql.Tx, version int) error {
	if _, err := tx.ExecContext(ctx, m.Schema); err != nil {
		return err
	}
	if m.Fill != nil {
		if err := m.Fill(ctx, tx); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, version))
	return err
}

// InTx runs do in a transaction that writes, which is undone when do
// fails. what tells in an error what was attempted.
func (d *DB) InTx(ctx context.Context, what string, do func(*sql.Tx) error) error {
	tx, err := d.Write.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := do(tx); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}
