package index

import (
	"database/sql"
	"errors"

	"github.com/stubbedev/lys/lib/sqlitedb"
)

// later makes the index at path one of a schema this program does not know.
func later(path string) error {
	db, err := sql.Open(sqlitedb.Driver, path)
	if err != nil {
		return err
	}
	_, err = db.Exec(`PRAGMA user_version = 1000`)
	return errors.Join(err, db.Close())
}
