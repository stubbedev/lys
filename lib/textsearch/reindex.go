package textsearch

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/sqlitedb"
)

// Texts is an FTS5 table that keeps none of its texts (contentless_delete),
// with its columns.
type Texts struct {
	Table   string
	Columns []string
}

const instancesSuffix = "_instances"

const (
	// atOnce is how many bytes of an index that is made anew are held before
	// they are written, for as few pieces of it as can be to be merged.
	atOnce = 32 << 20
	// usually is what FTS5 holds at other times.
	usually = 1 << 20
)

// Reindex makes tables anew: they find what they found, and keep the first
// letter and the first two of their words too, by which a search for the
// beginning of many does not read each of them. The texts are put together
// again from the index itself, which knows every word and where it is.
func Reindex(tables ...Texts) sqlitedb.Migration {
	var schema strings.Builder
	for _, t := range tables {
		fmt.Fprintf(&schema, `CREATE VIRTUAL TABLE temp.%s USING fts5vocab(main, %s, instance);`, t.Table+instancesSuffix, t.Table)
	}
	return sqlitedb.Migration{Schema: schema.String(), Fill: func(ctx context.Context, tx *sql.Tx) error {
		for _, t := range tables {
			if err := t.reindex(ctx, tx); err != nil {
				return fmt.Errorf("make the index %s anew: %w", t.Table, err)
			}
		}
		return nil
	}}
}

func (t Texts) reindex(ctx context.Context, tx *sql.Tx) error {
	all, err := t.read(ctx, tx)
	if err != nil {
		return err
	}
	columns := strings.Join(t.Columns, ", ")
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
		DROP TABLE temp.%[2]s;
		DROP TABLE main.%[1]s;
		CREATE VIRTUAL TABLE main.%[1]s USING fts5 (
			%[3]s,
			content = '', contentless_delete = 1,
			`+Option+`, prefix = '1 2'
		);
		INSERT INTO main.%[1]s (%[1]s, rank) VALUES ('hashsize', %[4]d);`, t.Table, t.Table+instancesSuffix, columns, atOnce)); err != nil {
		return err
	}
	if err := t.write(ctx, tx, columns, all); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, fmt.Sprintf(`INSERT INTO main.%[1]s (%[1]s, rank) VALUES ('hashsize', ?)`, t.Table), usually)
	return err
}

// instances are the words of the texts of an index, one text after the other.
type instances struct {
	docs []int64
	// starts are where in words the columns of each of docs start, one after
	// the other, and at last where they end.
	starts []int
	// words are where in terms each word is, 0 for one that is not known.
	words []uint32
	terms []string
}

// read is what the index knows. It has the words by their letters, and each
// goes to its place at once, as the index knows how long the texts are too: to
// sort them by their places costs far more.
func (t Texts) read(ctx context.Context, tx *sql.Tx) (instances, error) {
	all := instances{terms: []string{""}}
	row, words := map[int64]int{}, 0
	var sizes sql.RawBytes
	if err := sqlitedb.Each(ctx, tx, func(rows *sql.Rows) error {
		var doc int64
		if err := rows.Scan(&doc, &sizes); err != nil {
			return err
		}
		row[doc] = len(all.docs)
		all.docs = append(all.docs, doc)
		left := sizes
		for range t.Columns {
			size, rest, err := varint(left)
			if err != nil {
				return fmt.Errorf("the lengths of text %d: %w", doc, err)
			}
			all.starts = append(all.starts, words)
			words, left = words+size, rest
		}
		return nil
	}, fmt.Sprintf(`SELECT id, sz FROM main.%s_docsize ORDER BY id`, t.Table)); err != nil {
		return instances{}, fmt.Errorf("read how long the texts are: %w", err)
	}
	all.starts, all.words = append(all.starts, words), make([]uint32, words)

	var term string
	var docs, places sql.RawBytes
	if err := sqlitedb.Each(ctx, tx, func(rows *sql.Rows) error {
		if err := rows.Scan(&term, &docs, &places); err != nil {
			return err
		}
		word := uint32(len(all.terms)) //nolint:gosec // an index of four billion different words does not exist
		all.terms = append(all.terms, term)
		for len(docs) > 0 {
			var doc, place int64
			var err error
			if doc, docs, err = number(docs); err == nil {
				place, places, err = number(places)
			}
			if err != nil {
				return fmt.Errorf("where %q is: %w", term, err)
			}
			at, known := row[doc]
			columns := int64(len(t.Columns))
			start := at*len(t.Columns) + int(place%columns)
			offset := place / columns
			if !known || offset >= int64(all.starts[start+1]-all.starts[start]) {
				return fmt.Errorf("%q is at %d of text %d, which is not there", term, offset, doc)
			}
			all.words[all.starts[start]+int(offset)] = word
		}
		return nil
	}, t.wordsSQL()); err != nil {
		return instances{}, fmt.Errorf("read the words: %w", err)
	}
	return all, nil
}

// wordsSQL are the words, each with the texts it is in and, for each of those,
// its place there: how many are before it times the number of columns, and its
// column.
func (t Texts) wordsSQL() string {
	var column strings.Builder
	for i, name := range t.Columns {
		fmt.Fprintf(&column, ` WHEN '%s' THEN %d`, name, i)
	}
	return fmt.Sprintf(`SELECT term, group_concat(doc, ' '), group_concat(offset * %d + CASE col%s END, ' ') FROM temp.%s GROUP BY term`,
		len(t.Columns), column.String(), t.Table+instancesSuffix)
}

func (t Texts) write(ctx context.Context, tx *sql.Tx, columns string, all instances) error {
	put, err := tx.PrepareContext(ctx, fmt.Sprintf(`INSERT INTO main.%s (rowid, %s) VALUES (?%s)`, t.Table, columns, strings.Repeat(", ?", len(t.Columns))))
	if err != nil {
		return err
	}
	defer func() { _ = put.Close() }()
	args := make([]any, 1+len(t.Columns))
	var text []byte
	for i, doc := range all.docs {
		args[0] = doc
		for column := range t.Columns {
			at := i*len(t.Columns) + column
			text = text[:0]
			for _, word := range all.words[all.starts[at]:all.starts[at+1]] {
				if word != 0 {
					text = append(append(text, all.terms[word]...), ' ')
				}
			}
			args[1+column] = string(text)
		}
		if _, err := put.ExecContext(ctx, args...); err != nil {
			return fmt.Errorf("write text %d: %w", doc, err)
		}
	}
	return nil
}

// varint is the first of the numbers as SQLite writes them, and the others.
func varint(of []byte) (n int, others []byte, err error) {
	for i, b := range of {
		if n = n<<7 | int(b&0x7f); b < 0x80 {
			return n, of[i+1:], nil
		}
	}
	return 0, nil, errors.New("a number is cut off")
}

// number is the first of numbers with a space between them, and the others.
func number(of []byte) (n int64, others []byte, err error) {
	end := 0
	for end < len(of) && of[end] != ' ' {
		end++
	}
	n, err = strconv.ParseInt(string(of[:end]), 10, 64)
	return n, of[min(end+1, len(of)):], err
}
