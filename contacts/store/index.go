package store

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"maps"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/digest"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/vcard"
)

const (
	itemWriteSQL = `INSERT INTO items (book, name, type, data) VALUES (?, ?, ?, ?)
		ON CONFLICT (book, name) DO UPDATE SET type = excluded.type, data = excluded.data RETURNING id`
	itemsDropSQL = `DELETE FROM items WHERE book = ? AND name IN (SELECT value FROM json_each(?))`
	itemsOfSQL   = `SELECT id, name, data FROM items WHERE book = ? ORDER BY name`

	cardWriteSQL = `INSERT INTO cards (key, item, book, nth, uid, is_group, person, name, sort, organization, email, phone, picture, face, sent, received)
		VALUES (?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?, ?, ?, '', 0, 0)
		ON CONFLICT (key) DO UPDATE SET item = excluded.item, book = excluded.book, nth = excluded.nth, uid = excluded.uid, is_group = excluded.is_group,
		name = excluded.name, sort = excluded.sort, organization = excluded.organization, email = excluded.email, phone = excluded.phone, picture = excluded.picture
		RETURNING id`
	traitsDropSQL     = `DELETE FROM traits WHERE card = ?`
	traitAddSQL       = `INSERT INTO traits (card, kind, value) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`
	membersDropSQL    = `DELETE FROM members WHERE card = ?`
	memberAddSQL      = `INSERT INTO members (card, uid) VALUES (?, ?) ON CONFLICT DO NOTHING`
	categoriesDropSQL = `DELETE FROM categories WHERE card = ?`
	categoryAddSQL    = `INSERT INTO categories (card, book, name) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`
	daysDropSQL       = `DELETE FROM days WHERE card = ?`
	dayAddSQL         = `INSERT INTO days (card, occasion, year, month, day) VALUES (?, ?, ?, ?, ?)`
	wordsDropSQL      = `DELETE FROM card_words WHERE rowid = ?`
	wordsAddSQL       = `INSERT INTO card_words (rowid, names, rest) VALUES (?, ?, ?)`

	cardsOfBookSQL  = `SELECT id FROM cards WHERE book = ? ORDER BY id`
	cardsOfItemsSQL = `SELECT c.id FROM items i JOIN cards c ON c.item = i.id WHERE i.book = ? AND i.name IN (SELECT value FROM json_each(?))`
	cardsLeftSQL    = `SELECT id FROM cards WHERE item = ? AND key NOT IN (SELECT value FROM json_each(?))`
	cardsDropSQL    = `DELETE FROM cards WHERE id IN (SELECT value FROM json_each(?))`

	// rankSQL counts the mail with everyone of an address of cards.
	rankSQL = `UPDATE cards SET
		sent = coalesce((SELECT sum(m.sent) FROM traits t JOIN met m ON m.address = t.value WHERE t.card = cards.id AND t.kind = ` + sameEmail + `), 0),
		received = coalesce((SELECT sum(m.received) FROM traits t JOIN met m ON m.address = t.value WHERE t.card = cards.id AND t.kind = ` + sameEmail + `), 0)
		WHERE id IN (SELECT value FROM json_each(?))`
)

// index implements sqlstore.Index for one address book.
type index struct{ book int64 }

// Written implements sqlstore.Index.
func (x index) Written(ctx context.Context, tx *sql.Tx, records []itemsync.Record) error {
	w := newWriter(tx, x.book)
	defer w.close()
	var deleted []itemsync.ID
	for _, r := range records {
		shown := r.Shown()
		if shown == nil {
			deleted = append(deleted, r.ID)
			continue
		}
		if err := w.record(ctx, r.ID, shown.Type, []byte(shown.Data)); err != nil {
			return fmt.Errorf("find %s by: %w", r.ID, err)
		}
	}
	if err := w.done(ctx); err != nil {
		return err
	}
	if len(deleted) == 0 {
		return nil
	}
	return x.Dropped(ctx, tx, deleted)
}

// Dropped implements sqlstore.Index.
func (x index) Dropped(ctx context.Context, tx *sql.Tx, ids []itemsync.ID) error {
	names, err := sqlitedb.List(ids)
	if err == nil {
		err = dropCards(ctx, tx, cardsOfItemsSQL, x.book, names)
	}
	if err == nil {
		_, err = tx.ExecContext(ctx, itemsDropSQL, x.book, names)
	}
	if err != nil {
		return fmt.Errorf("take %d items out: %w", len(ids), err)
	}
	return nil
}

// dropCards deletes the cards that a query lists, and has the rest of their
// people be people without them.
func dropCards(ctx context.Context, tx *sql.Tx, query string, args ...any) error {
	gone, err := sqlitedb.All(ctx, tx, sqlitedb.Column[int64], query, args...)
	if err != nil || len(gone) == 0 {
		return err
	}
	ids, err := sqlitedb.List(gone)
	if err != nil {
		return err
	}
	left, err := sqlitedb.All(ctx, tx, sqlitedb.Column[int64], samePersonSQL, ids)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, cardsDropSQL, ids); err != nil {
		return err
	}
	return regroup(ctx, tx, slices.DeleteFunc(left, func(id int64) bool { _, is := slices.BinarySearch(gone, id); return is }))
}

// reindex finds everything an address book has anew.
func reindex(ctx context.Context, tx *sql.Tx, book int64) error {
	type item struct {
		id   int64
		name itemsync.ID
		data []byte
	}
	items, err := sqlitedb.All(ctx, tx, func(rows *sql.Rows, i *item) error { return rows.Scan(&i.id, &i.name, &i.data) }, itemsOfSQL, book)
	if err != nil {
		return err
	}
	w := newWriter(tx, book)
	defer w.close()
	for _, i := range items {
		if err := w.item(ctx, i.id, i.name, i.data); err != nil {
			return err
		}
	}
	return w.done(ctx)
}

// writer writes what cards are found by.
type writer struct {
	tx      *sql.Tx
	book    int64
	stmts   map[string]*sql.Stmt
	written map[int64]bool
	left    []int64
}

func newWriter(tx *sql.Tx, book int64) *writer {
	return &writer{tx: tx, book: book, stmts: map[string]*sql.Stmt{}, written: map[int64]bool{}}
}

// stmt is query prepared, once it is needed: most writes are of one card, which
// needs few of them.
func (w *writer) stmt(ctx context.Context, query string) (*sql.Stmt, error) {
	if st, ok := w.stmts[query]; ok {
		return st, nil
	}
	st, err := w.tx.PrepareContext(ctx, query)
	if err != nil {
		return nil, err
	}
	w.stmts[query] = st
	return st, nil
}

func (w *writer) close() {
	for _, st := range w.stmts {
		_ = st.Close()
	}
}

func (w *writer) exec(ctx context.Context, query string, args ...any) error {
	st, err := w.stmt(ctx, query)
	if err == nil {
		_, err = st.ExecContext(ctx, args...)
	}
	return err
}

// keyOf names the nth card of an item: the first by the item, and another by its
// UID, or where it has none by its place.
func keyOf(item itemsync.ID, nth int, uid string) contactsapi.CardID {
	switch {
	case nth == 0:
		return contactsapi.CardID(item)
	case uid == "":
		return contactsapi.CardID(string(item) + "#" + strconv.Itoa(nth))
	}
	return contactsapi.CardID(string(item) + "/" + uid)
}

// record keeps an item and tells what it is found by.
func (w *writer) record(ctx context.Context, id itemsync.ID, typ string, data []byte) error {
	write, err := w.stmt(ctx, itemWriteSQL)
	if err != nil {
		return err
	}
	var item int64
	if err := write.QueryRowContext(ctx, w.book, id, typ, data).Scan(&item); err != nil {
		return err
	}
	return w.item(ctx, item, id, data)
}

// item tells what the cards of an item are found by. One that does not read, or
// whose file ends within it, is found by nothing.
func (w *writer) item(ctx context.Context, item int64, name itemsync.ID, data []byte) error {
	cards, err := vcard.Read(data)
	if err != nil {
		log.Printf("contacts: an item does not read: %v", err)
	}
	var keys []contactsapi.CardID
	for nth, c := range cards {
		if c.Err != nil {
			continue
		}
		key := keyOf(name, nth, c.UID)
		if slices.Contains(keys, key) {
			key = keyOf(name, nth, "")
		}
		keys = append(keys, key)
		if err := w.card(ctx, item, nth, key, digest.Of(c)); err != nil {
			return err
		}
	}
	kept, err := sqlitedb.List(keys)
	if err != nil {
		return err
	}
	left, err := w.stmt(ctx, cardsLeftSQL)
	if err != nil {
		return err
	}
	rows, err := left.QueryContext(ctx, item, kept)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		w.left = append(w.left, id)
	}
	return rows.Err()
}

func (w *writer) card(ctx context.Context, item int64, nth int, key contactsapi.CardID, d digest.Card) error {
	write, err := w.stmt(ctx, cardWriteSQL)
	if err != nil {
		return err
	}
	var id int64
	if err := write.QueryRowContext(ctx, key, item, w.book, nth, digest.UIDKey(d.UID), d.Group,
		d.Name, d.Sort, d.Organization, d.Email, d.Phone, d.Picture).Scan(&id); err != nil {
		return err
	}
	w.written[id] = true
	for _, query := range [...]string{traitsDropSQL, membersDropSQL, categoriesDropSQL, daysDropSQL, wordsDropSQL} {
		if err := w.exec(ctx, query, id); err != nil {
			return err
		}
	}
	for _, m := range d.Members {
		if err := w.exec(ctx, memberAddSQL, id, m); err != nil {
			return err
		}
	}
	if d.Group {
		return w.exec(ctx, wordsAddSQL, id, d.Names, "")
	}
	for _, t := range d.Traits {
		if err := w.exec(ctx, traitAddSQL, id, t.Kind, t.Value); err != nil {
			return err
		}
	}
	for _, c := range d.Categories {
		if err := w.exec(ctx, categoryAddSQL, id, w.book, c); err != nil {
			return err
		}
	}
	for _, day := range [...]struct {
		occasion contactsapi.Occasion
		date     vcard.Date
	}{{contactsapi.Birthday, d.Birthday}, {contactsapi.Anniversary, d.Anniversary}} {
		if day.date.Month == 0 || day.date.Day == 0 {
			continue
		}
		if err := w.exec(ctx, dayAddSQL, id, day.occasion, day.date.Year, int(day.date.Month), day.date.Day); err != nil {
			return err
		}
	}
	return w.exec(ctx, wordsAddSQL, id, d.Names, d.Rest)
}

// done has what was written be people.
func (w *writer) done(ctx context.Context) error {
	if len(w.left) > 0 {
		gone, err := sqlitedb.List(w.left)
		if err != nil {
			return err
		}
		if err := dropCards(ctx, w.tx, `SELECT value FROM json_each(?) ORDER BY value`, gone); err != nil {
			return err
		}
	}
	ids := slices.Sorted(maps.Keys(w.written))
	if err := rank(ctx, w.tx, ids); err != nil {
		return err
	}
	return regroup(ctx, w.tx, ids)
}

func rank(ctx context.Context, tx *sql.Tx, ids []int64) error {
	cards, err := sqlitedb.List(ids)
	if err == nil {
		_, err = tx.ExecContext(ctx, rankSQL, cards)
	}
	return err
}
