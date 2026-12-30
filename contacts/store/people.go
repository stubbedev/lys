package store

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/digest"
	"github.com/stubbedev/lys/lib/sqlitedb"
)

const (
	ofCards = ` WHERE c.id IN (SELECT value FROM json_each(?))`

	// A card that was just written has no person, 0, which it does not share
	// with the others that were.
	samePersonSQL = `SELECT DISTINCT o.id FROM cards c JOIN cards o ON o.person = c.person` + ofCards + ` AND c.is_group = 0 AND c.person != 0 ORDER BY o.id`
	// SQLite would begin with every name there is.
	sameNameSQL = `SELECT DISTINCT o.card FROM traits t CROSS JOIN traits o ON o.kind = t.kind AND o.value = t.value
		WHERE t.card IN (SELECT value FROM json_each(?)) AND t.kind = ` + sameName
	linkedSQL = `SELECT o.id FROM cards c JOIN links l ON l.a = c.key JOIN cards o ON o.key = l.b` + ofCards + ` AND l.together = 1
		UNION SELECT o.id FROM cards c JOIN links l ON l.b = c.key JOIN cards o ON o.key = l.a` + ofCards + ` AND l.together = 1`

	relativesSQL = `SELECT c.id, c.key, c.book, c.person, c.is_group, c.picture, c.face FROM cards c` + ofCards + ` ORDER BY c.id`
	traitsOfSQL  = `SELECT c.card, c.kind, c.value FROM traits c WHERE c.card IN (SELECT value FROM json_each(?)) ORDER BY c.card`
	linksOfSQL   = `SELECT l.a, l.b, l.together FROM cards c JOIN links l ON l.a = c.key` + ofCards + ` ORDER BY l.a, l.b`
	personSetSQL = `UPDATE cards SET person = ?, face = ? WHERE id = ?`
	keyToCardSQL = `SELECT id FROM cards WHERE key IN (SELECT value FROM json_each(?))`
	linkSQL      = `SELECT together FROM links WHERE a = ? AND b = ?`
	linkSetSQL   = `INSERT INTO links (a, b, together) VALUES (?, ?, ?) ON CONFLICT (a, b) DO UPDATE SET together = excluded.together`
	linkDropSQL  = `DELETE FROM links WHERE a = ? AND b = ?`
	linksTidySQL = `DELETE FROM links WHERE NOT EXISTS (SELECT 1 FROM cards WHERE key = a) OR NOT EXISTS (SELECT 1 FROM cards WHERE key = b)`
)

// regroup finds whose the cards of ids are, and those of everybody they may be
// or were one with.
func regroup(ctx context.Context, tx *sql.Tx, ids []int64) error {
	near := map[int64]bool{}
	for next := ids; len(next) > 0; {
		for _, id := range next {
			near[id] = true
		}
		some, err := sqlitedb.List(next)
		if err != nil {
			return err
		}
		next = nil
		for _, q := range [...]struct {
			query string
			args  []any
		}{{samePersonSQL, []any{some}}, {sameNameSQL, []any{some}}, {linkedSQL, []any{some, some}}} {
			if err := sqlitedb.Each(ctx, tx, func(rows *sql.Rows) error {
				var id int64
				err := rows.Scan(&id)
				if !near[id] {
					near[id] = true
					next = append(next, id)
				}
				return err
			}, q.query, q.args...); err != nil {
				return fmt.Errorf("find whose the cards are: %w", err)
			}
		}
	}
	if len(near) == 0 {
		return nil
	}
	return settle(ctx, tx, near)
}

type relative struct {
	digest.Relative
	person        int64
	group         bool
	picture, face string
}

// settle writes whose the cards of ids are, which are all those that may be one.
func settle(ctx context.Context, tx *sql.Tx, ids map[int64]bool) error {
	keys := make([]int64, 0, len(ids))
	for id := range ids {
		keys = append(keys, id)
	}
	slices.Sort(keys)
	some, err := sqlitedb.List(keys)
	if err != nil {
		return err
	}
	cards, err := sqlitedb.All(ctx, tx, func(rows *sql.Rows, r *relative) error {
		return rows.Scan(&r.ID, &r.Key, &r.Book, &r.person, &r.group, &r.picture, &r.face)
	}, relativesSQL, some)
	if err != nil {
		return err
	}
	at := make(map[int64]int, len(cards))
	for i, c := range cards {
		at[c.ID] = i
	}
	if err := sqlitedb.Each(ctx, tx, func(rows *sql.Rows) error {
		var card int64
		var t digest.Trait
		if err := rows.Scan(&card, &t.Kind, &t.Value); err != nil {
			return err
		}
		c := &cards[at[card]]
		c.Traits = append(c.Traits, t)
		return nil
	}, traitsOfSQL, some); err != nil {
		return err
	}
	links, err := sqlitedb.All(ctx, tx, func(rows *sql.Rows, l *digest.Link) error { return rows.Scan(&l.A, &l.B, &l.Together) }, linksOfSQL, some)
	if err != nil {
		return err
	}
	var people [][]digest.Relative
	var relatives []digest.Relative
	for _, c := range cards {
		if c.group {
			people = append(people, []digest.Relative{c.Relative})
		} else {
			relatives = append(relatives, c.Relative)
		}
	}
	set, err := tx.PrepareContext(ctx, personSetSQL)
	if err != nil {
		return err
	}
	defer func() { _ = set.Close() }()
	for _, person := range append(people, digest.People(relatives, links)...) {
		face := ""
		for _, r := range person {
			if p := cards[at[r.ID]].picture; face == "" {
				face = p
			}
		}
		for _, r := range person {
			if c := cards[at[r.ID]]; c.person == person[0].ID && c.face == face {
				continue
			}
			if _, err := set.ExecContext(ctx, person[0].ID, face, r.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// Said is what the user said of two cards, nil for nothing.
type Said struct {
	A, B     contactsapi.CardID
	Together *bool
}

// Say has what the user says of cards be so, and gives what they said before.
func (s *Store) Say(ctx context.Context, links []Said) (was []Said, err error) {
	err = s.db.InTx(ctx, "join or part people", func(tx *sql.Tx) error {
		was = was[:0]
		var keys []contactsapi.CardID
		for _, l := range links {
			l.A, l.B = min(l.A, l.B), max(l.A, l.B)
			before, err := sqlitedb.All(ctx, tx, sqlitedb.Column[bool], linkSQL, l.A, l.B)
			if err != nil {
				return err
			}
			old := Said{A: l.A, B: l.B}
			if len(before) > 0 {
				old.Together = &before[0]
			}
			was, keys = append(was, old), append(keys, l.A, l.B)
			if l.Together == nil {
				_, err = tx.ExecContext(ctx, linkDropSQL, l.A, l.B)
			} else {
				_, err = tx.ExecContext(ctx, linkSetSQL, l.A, l.B, *l.Together)
			}
			if err != nil {
				return err
			}
		}
		named, err := sqlitedb.List(keys)
		if err != nil {
			return err
		}
		ids, err := sqlitedb.All(ctx, tx, sqlitedb.Column[int64], keyToCardSQL, named)
		if err != nil {
			return err
		}
		return regroup(ctx, tx, ids)
	})
	return was, err
}

// Tidy forgets what was said of cards that are gone and cannot come back, and
// their pictures.
func (s *Store) Tidy(ctx context.Context) error {
	for _, query := range [...]string{linksTidySQL, picturesTidySQL} {
		if _, err := s.db.Write.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("forget cards that are gone: %w", err)
		}
	}
	return nil
}
