package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/digest"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/textsearch"
)

const (
	summaryColumns = `p.key, p.name, p.sort, p.organization, p.email, p.phone, p.face`

	peopleSQL = `SELECT ` + summaryColumns + `, p.sort, p.id FROM cards p INDEXED BY cards_people
		WHERE p.person = p.id AND p.is_group = 0 AND (p.sort, p.id) > (?, ?) ORDER BY p.sort, p.id LIMIT ?`
	// peopleInSQL lists a person who has several cards in the book by the first.
	peopleInSQL = `SELECT ` + summaryColumns + `, c.sort, c.id FROM cards c JOIN cards p ON p.id = c.person
		WHERE c.book = (SELECT id FROM books WHERE key = ?) AND c.is_group = 0 AND (c.sort, c.id) > (?, ?)
		AND NOT EXISTS (SELECT 1 FROM cards o WHERE o.person = c.person AND o.book = c.book AND o.id < c.id)
		ORDER BY c.sort, c.id LIMIT ?`

	// membersSQL and categorySQL read a whole group, which people put together.
	membersOfSQL = `SELECT DISTINCT c.person FROM cards g CROSS JOIN members m ON m.card = g.id CROSS JOIN cards c INDEXED BY cards_by_uid ON c.book = g.book AND c.uid = m.uid
		WHERE g.key = ? AND g.is_group = 1 AND c.is_group = 0`
	categoryOfSQL = `SELECT DISTINCT c.person FROM categories k JOIN cards c ON c.id = k.card
		WHERE k.book = (SELECT id FROM books WHERE key = ?) AND k.name = ?`
	groupPageSQL = `SELECT ` + summaryColumns + `, p.sort, p.id FROM json_each(?) j CROSS JOIN cards p ON p.id = j.value
		WHERE (p.sort, p.id) > (?, ?) ORDER BY p.sort, p.id LIMIT ?`

	groupsSQL = `SELECT b.key, b.read_only, g.key, g.name, (SELECT count(DISTINCT c.person) FROM members m CROSS JOIN cards c INDEXED BY cards_by_uid ON c.book = g.book AND c.uid = m.uid WHERE m.card = g.id AND c.is_group = 0)
		FROM books b CROSS JOIN cards g ON g.book = b.id AND g.is_group = 1 ORDER BY b.id, g.sort, g.id`
	categoriesSQL = `SELECT b.key, b.read_only, '', k.name, count(DISTINCT c.person)
		FROM books b CROSS JOIN categories k ON k.book = b.id CROSS JOIN cards c ON c.id = k.card GROUP BY b.id, k.name ORDER BY b.id, k.name`

	// inGroupsSQL and inCategoriesSQL count, of some people, who is in each group
	// that one of them is in.
	inGroupsSQL = `SELECT b.key, g.key, '', count(DISTINCT c.person) FROM json_each(?) j CROSS JOIN cards k ON k.key = j.value CROSS JOIN cards c ON c.person = k.person
		CROSS JOIN cards g ON g.book = c.book AND g.is_group = 1 CROSS JOIN members m ON m.card = g.id AND m.uid = c.uid CROSS JOIN books b ON b.id = g.book
		WHERE c.is_group = 0 GROUP BY g.id ORDER BY g.id`
	inCategoriesSQL = `SELECT b.key, '', t.name, count(DISTINCT c.person) FROM json_each(?) j CROSS JOIN cards k ON k.key = j.value CROSS JOIN cards c ON c.person = k.person
		CROSS JOIN categories t ON t.card = c.id CROSS JOIN books b ON b.id = t.book GROUP BY t.book, t.name ORDER BY t.book, t.name`

	// searchSQL reads every card that fits, of an address book as large as a
	// person's is.
	searchSQL = `WITH hits (card, tier) AS (
			SELECT rowid, 0 FROM card_words WHERE card_words MATCH ?
			UNION ALL SELECT rowid, 1 FROM card_words WHERE card_words MATCH ?)
		SELECT ` + summaryColumns + ` FROM hits h CROSS JOIN cards c ON c.id = h.card CROSS JOIN cards p ON p.id = c.person
		WHERE c.is_group = 0 GROUP BY p.id ORDER BY min(h.tier), max(c.sent) DESC, max(c.received) DESC, p.sort, p.id LIMIT ?`

	cardColumns = `c.key, l.key, b.key, b.read_only, i.name, c.nth, c.uid, c.is_group, c.picture, i.type, i.data`
	cardJoins   = ` CROSS JOIN items i ON i.id = c.item CROSS JOIN books b ON b.id = c.book CROSS JOIN cards l ON l.id = c.person`
	personsSQL  = `SELECT ` + cardColumns + ` FROM cards k CROSS JOIN cards c ON c.person = k.person` + cardJoins + `
		WHERE k.key IN (SELECT value FROM json_each(?)) GROUP BY c.id ORDER BY c.person, c.id`
	cardsSQL       = `SELECT ` + cardColumns + ` FROM cards c` + cardJoins + ` WHERE c.key IN (SELECT value FROM json_each(?)) ORDER BY c.id`
	cardsInItemSQL = `SELECT ` + cardColumns + ` FROM items i CROSS JOIN cards c ON c.item = i.id CROSS JOIN books b ON b.id = c.book CROSS JOIN cards l ON l.id = c.person
		WHERE i.book = (SELECT id FROM books WHERE key = ?) AND i.name IN (SELECT value FROM json_each(?)) ORDER BY c.id`
	cardsPageSQL       = `SELECT ` + cardColumns + `, c.sort, c.id FROM cards c` + cardJoins + ` WHERE c.book = (SELECT id FROM books WHERE key = ?) AND c.is_group = ? AND (c.sort, c.id) > (?, ?) ORDER BY c.sort, c.id LIMIT ?`
	cardsOfCategorySQL = `SELECT ` + cardColumns + ` FROM categories k CROSS JOIN cards c ON c.id = k.card` + cardJoins + ` WHERE k.book = (SELECT id FROM books WHERE key = ?) AND k.name = ? ORDER BY c.id`
	byUIDSQL           = `SELECT ` + cardColumns + ` FROM cards c` + cardJoins + ` WHERE c.book = (SELECT id FROM books WHERE key = ?) AND c.uid IN (SELECT value FROM json_each(?)) ORDER BY c.id`
	contentsSQL        = `SELECT name, type, data FROM items WHERE book = (SELECT id FROM books WHERE key = ?) AND name IN (SELECT value FROM json_each(?))`
	saidSQL            = `SELECT a, b, together FROM links WHERE a IN (SELECT value FROM json_each(?)) UNION SELECT a, b, together FROM links WHERE b IN (SELECT value FROM json_each(?))`
	summariesSQL       = `SELECT k.key, ` + summaryColumns + ` FROM cards k CROSS JOIN cards p ON p.id = k.person WHERE k.key IN (SELECT value FROM json_each(?))`

	byAddressSQL = `SELECT t.value, ` + summaryColumns + ` FROM traits t CROSS JOIN cards c ON c.id = t.card CROSS JOIN cards p ON p.id = c.person
		WHERE t.kind = ` + sameEmail + ` AND t.value IN (SELECT value FROM json_each(?)) ORDER BY t.value, c.id DESC`

	// daysSQL reads the days of everyone, as a calendar shows them.
	daysSQL = `SELECT p.key, p.name, d.occasion, d.year, d.month, d.day FROM days d CROSS JOIN cards c ON c.id = d.card CROSS JOIN cards p ON p.id = c.person
		WHERE NOT EXISTS (SELECT 1 FROM cards o JOIN days e ON e.card = o.id WHERE o.person = c.person AND o.id < c.id AND e.occasion = d.occasion)
		ORDER BY d.month, d.day, d.card, d.occasion`

	// most is how many cards may share an address, a number or a name before it
	// says nothing of who they are: that of a company, or none.
	most = `6`
	// pairsSQL goes through what cards share, once, by its index.
	pairsSQL = `WITH shared (kind, value) AS (SELECT kind, value FROM traits GROUP BY kind, value HAVING count(*) BETWEEN 2 AND ` + most + `)
		SELECT s.kind, p.key, q.key FROM shared s
		CROSS JOIN traits t ON t.kind = s.kind AND t.value = s.value CROSS JOIN cards c ON c.id = t.card
		CROSS JOIN traits u ON u.kind = s.kind AND u.value = s.value AND u.card > t.card CROSS JOIN cards d ON d.id = u.card
		CROSS JOIN cards p ON p.id = min(c.person, d.person) CROSS JOIN cards q ON q.id = max(c.person, d.person)
		WHERE c.person != d.person AND NOT EXISTS (SELECT 1 FROM links l WHERE l.a = min(c.key, d.key) AND l.b = max(c.key, d.key) AND l.together = 0)
		GROUP BY p.id, q.id ORDER BY count(DISTINCT s.kind) DESC, min(s.kind), p.sort, p.id, q.id LIMIT ?`
)

func summaryInto(s *contactsapi.Summary) []any {
	return []any{&s.ID, &s.Name, &s.Sort, &s.Organization, &s.Email, &s.Phone, &s.Picture}
}

func scanSummary(rows *sql.Rows, s *contactsapi.Summary) error {
	return rows.Scan(summaryInto(s)...)
}

// People are at most limit people after a cursor, by name.
func (s *Store) People(ctx context.Context, f contactsapi.Filter, after contactsapi.Cursor, limit int) (contactsapi.Page, error) {
	query, args := peopleSQL, []any{after.Sort, after.Row, limit}
	switch {
	case f.Group != "":
		members, err := s.members(ctx, f.Group)
		if err != nil {
			return contactsapi.Page{}, err
		}
		query, args = groupPageSQL, append([]any{members}, args...)
	case f.Book != "":
		query, args = peopleInSQL, append([]any{f.Book}, args...)
	}
	var page contactsapi.Page
	var last contactsapi.Cursor
	var err error
	page.People, err = sqlitedb.All(ctx, s.db.Read, func(rows *sql.Rows, one *contactsapi.Summary) error {
		return rows.Scan(append(summaryInto(one), &last.Sort, &last.Row)...)
	}, query, args...)
	if err != nil {
		return contactsapi.Page{}, fmt.Errorf("list the people: %w", err)
	}
	if len(page.People) == limit {
		page.Next = last
	}
	return page, nil
}

// members are the rows of the people of a group, as json_each reads them.
func (s *Store) members(ctx context.Context, id contactsapi.GroupID) (string, error) {
	g, err := ParseGroup(id)
	if err != nil {
		return "", err
	}
	query, args := membersOfSQL, []any{g.Card}
	if g.Card == "" {
		query, args = categoryOfSQL, []any{g.Book, g.Category}
	}
	people, err := sqlitedb.All(ctx, s.db.Read, sqlitedb.Column[int64], query, args...)
	if err != nil {
		return "", fmt.Errorf("list a group: %w", err)
	}
	return sqlitedb.List(people)
}

// Groups are all groups: the cards that are one, and the categories of others.
func (s *Store) Groups(ctx context.Context) ([]contactsapi.Group, error) {
	var out []contactsapi.Group
	for _, query := range [...]string{groupsSQL, categoriesSQL} {
		some, err := sqlitedb.All(ctx, s.db.Read, func(rows *sql.Rows, g *contactsapi.Group) error {
			var card contactsapi.CardID
			if err := rows.Scan(&g.Book, &g.ReadOnly, &card, &g.Name, &g.People); err != nil {
				return err
			}
			g.ID = GroupKey{Card: card}.ID()
			if card == "" {
				g.ID = GroupKey{Book: g.Book, Category: g.Name}.ID()
			}
			return nil
		}, query)
		if err != nil {
			return nil, fmt.Errorf("list the groups: %w", err)
		}
		out = append(out, some...)
	}
	return out, nil
}

// Memberships are the groups that people are in, and how many of them.
func (s *Store) Memberships(ctx context.Context, ids []contactsapi.CardID) ([]contactsapi.Membership, error) {
	keys, err := sqlitedb.List(ids)
	if err != nil {
		return nil, err
	}
	var out []contactsapi.Membership
	for _, query := range [...]string{inGroupsSQL, inCategoriesSQL} {
		some, err := sqlitedb.All(ctx, s.db.Read, func(rows *sql.Rows, m *contactsapi.Membership) error {
			var g GroupKey
			if err := rows.Scan(&g.Book, &g.Card, &g.Category, &m.People); err != nil {
				return err
			}
			m.Group = g.ID()
			return nil
		}, query, keys)
		if err != nil {
			return nil, fmt.Errorf("list the groups of people: %w", err)
		}
		out = append(out, some...)
	}
	return out, nil
}

// Search are at most limit people whom the words of a digest.Query fit, those
// whom it names before others.
func (s *Store) Search(ctx context.Context, words string, limit int) ([]contactsapi.Summary, error) {
	return s.search(ctx, textsearch.Parse(words, textsearch.EachBegins), limit)
}

// Find is Search that goes on, as a textsearch.Search does, where that finds
// too little.
func (s *Store) Find(ctx context.Context, words string, limit int) (contactsapi.Found, error) {
	look, known := s.words.Search(words, textsearch.EachBegins), map[contactsapi.CardID]bool{}
	people, err := textsearch.All(ctx, look, limit, func(q textsearch.Query, more int) ([]contactsapi.Summary, error) {
		found, err := s.search(ctx, q, more+len(known))
		found = slices.DeleteFunc(found, func(p contactsapi.Summary) bool { return known[p.ID] })
		found = found[:min(len(found), more)]
		for _, p := range found {
			known[p.ID] = true
		}
		return found, err
	})
	if err != nil {
		return contactsapi.Found{}, fmt.Errorf("find people by %q: %w", words, err)
	}
	return contactsapi.Found{People: people, Instead: look.Reach().Instead}, nil
}

func (s *Store) search(ctx context.Context, query textsearch.Query, limit int) ([]contactsapi.Summary, error) {
	out, err := sqlitedb.All(ctx, s.db.Read, scanSummary, searchSQL, inNames(query), query.Match(), limit)
	if err != nil {
		return nil, fmt.Errorf("search the people for %s: %w", query.Match(), err)
	}
	return out, nil
}

// inNames is query as it finds names alone.
func inNames(query textsearch.Query) string { return query.MatchIn("names") }

// Card is a card and the item it is in. Person is the card its person is named
// by, and Nth where in the item's file it is.
type Card struct {
	ID, Person contactsapi.CardID
	Book       contactsapi.BookID
	ReadOnly   bool
	Item       itemsync.ID
	Nth        int
	UID        string
	Group      bool
	Picture    string
	Content    itemsync.Content
}

func cardInto(c *Card, data *[]byte) []any {
	return []any{&c.ID, &c.Person, &c.Book, &c.ReadOnly, &c.Item, &c.Nth, &c.UID, &c.Group, &c.Picture, &c.Content.Type, data}
}

func scanCard(rows *sql.Rows, c *Card) error {
	var data []byte
	err := rows.Scan(cardInto(c, &data)...)
	c.Content.Data = string(data)
	return err
}

func (s *Store) cards(ctx context.Context, what, query string, args ...any) ([]Card, error) {
	out, err := sqlitedb.All(ctx, s.db.Read, scanCard, query, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
}

// Persons are all cards of the people that ids are of, those of one person
// together.
func (s *Store) Persons(ctx context.Context, ids []contactsapi.CardID) ([]Card, error) {
	keys, err := sqlitedb.List(ids)
	if err != nil {
		return nil, err
	}
	return s.cards(ctx, "read people", personsSQL, keys)
}

// Cards are the cards of ids.
func (s *Store) Cards(ctx context.Context, ids []contactsapi.CardID) ([]Card, error) {
	keys, err := sqlitedb.List(ids)
	if err != nil {
		return nil, err
	}
	return s.cards(ctx, "read cards", cardsSQL, keys)
}

// InItems are the cards of items of an address book.
func (s *Store) InItems(ctx context.Context, in contactsapi.BookID, items []itemsync.ID) ([]Card, error) {
	names, err := sqlitedb.List(items)
	if err != nil {
		return nil, err
	}
	return s.cards(ctx, "read the cards of items", cardsInItemSQL, in, names)
}

// OfCategory are the cards of an address book that say they are of a category.
func (s *Store) OfCategory(ctx context.Context, in contactsapi.BookID, name string) ([]Card, error) {
	return s.cards(ctx, "read the cards of a category", cardsOfCategorySQL, in, name)
}

// Contents are what items of an address book hold, those there are.
func (s *Store) Contents(ctx context.Context, in contactsapi.BookID, items []itemsync.ID) (map[itemsync.ID]itemsync.Content, error) {
	names, err := sqlitedb.List(items)
	if err != nil {
		return nil, err
	}
	out := make(map[itemsync.ID]itemsync.Content, len(items))
	if err := sqlitedb.Each(ctx, s.db.Read, func(rows *sql.Rows) error {
		var id itemsync.ID
		var c itemsync.Content
		var data []byte
		err := rows.Scan(&id, &c.Type, &data)
		c.Data = string(data)
		out[id] = c
		return err
	}, contentsSQL, in, names); err != nil {
		return nil, fmt.Errorf("read items: %w", err)
	}
	return out, nil
}

// SaidOf is what the user said of cards and others.
func (s *Store) SaidOf(ctx context.Context, ids []contactsapi.CardID) ([]Said, error) {
	keys, err := sqlitedb.List(ids)
	if err != nil {
		return nil, err
	}
	out, err := sqlitedb.All(ctx, s.db.Read, func(rows *sql.Rows, l *Said) error {
		var together bool
		err := rows.Scan(&l.A, &l.B, &together)
		l.Together = &together
		return err
	}, saidSQL, keys, keys)
	if err != nil {
		return nil, fmt.Errorf("read what was said of cards: %w", err)
	}
	return out, nil
}

// ByUID are the cards of an address book with one of UIDs, each a digest.UIDKey.
func (s *Store) ByUID(ctx context.Context, in contactsapi.BookID, uids []string) ([]Card, error) {
	keys, err := sqlitedb.List(uids)
	if err != nil {
		return nil, err
	}
	return s.cards(ctx, "read cards by their UID", byUIDSQL, in, keys)
}

// page is how many cards InBook reads at once.
const page = 500

// InBook calls each with the cards of an address book, by name, its groups last.
func (s *Store) InBook(ctx context.Context, id contactsapi.BookID, each func([]Card) error) error {
	for _, groups := range [...]bool{false, true} {
		after := contactsapi.Cursor{}
		for {
			some, err := sqlitedb.All(ctx, s.db.Read, func(rows *sql.Rows, c *Card) error {
				var data []byte
				err := rows.Scan(append(cardInto(c, &data), &after.Sort, &after.Row)...)
				c.Content.Data = string(data)
				return err
			}, cardsPageSQL, id, groups, after.Sort, after.Row, page)
			if err != nil {
				return fmt.Errorf("read an address book: %w", err)
			}
			if err := each(some); err != nil {
				return err
			}
			if len(some) < page {
				break
			}
		}
	}
	return nil
}

// Summaries are the people that ids are of, each by the id it was asked for by.
func (s *Store) Summaries(ctx context.Context, ids []contactsapi.CardID) (map[contactsapi.CardID]contactsapi.Summary, error) {
	keys, err := sqlitedb.List(ids)
	if err != nil {
		return nil, err
	}
	out := make(map[contactsapi.CardID]contactsapi.Summary, len(ids))
	if err := sqlitedb.Each(ctx, s.db.Read, func(rows *sql.Rows) error {
		var id contactsapi.CardID
		var one contactsapi.Summary
		err := rows.Scan(append([]any{&id}, summaryInto(&one)...)...)
		out[id] = one
		return err
	}, summariesSQL, keys); err != nil {
		return nil, fmt.Errorf("read who people are: %w", err)
	}
	return out, nil
}

// ByAddress are the people that addresses are of, by its digest.AddressKey.
func (s *Store) ByAddress(ctx context.Context, addresses []string) (map[string]contactsapi.Summary, error) {
	wanted := make([]string, len(addresses))
	for i, a := range addresses {
		wanted[i] = digest.AddressKey(a)
	}
	keys, err := sqlitedb.List(wanted)
	if err != nil {
		return nil, err
	}
	out := map[string]contactsapi.Summary{}
	if err := sqlitedb.Each(ctx, s.db.Read, func(rows *sql.Rows) error {
		var address string
		var one contactsapi.Summary
		err := rows.Scan(append([]any{&address}, summaryInto(&one)...)...)
		out[address] = one
		return err
	}, byAddressSQL, keys); err != nil {
		return nil, fmt.Errorf("find whose addresses are: %w", err)
	}
	return out, nil
}

// Days are the birthdays and anniversaries of everyone, by month and day.
func (s *Store) Days(ctx context.Context) ([]contactsapi.Day, error) {
	out, err := sqlitedb.All(ctx, s.db.Read, func(rows *sql.Rows, d *contactsapi.Day) error {
		return rows.Scan(&d.Person, &d.Name, &d.Occasion, &d.Year, &d.Month, &d.Day)
	}, daysSQL)
	if err != nil {
		return nil, fmt.Errorf("list the birthdays: %w", err)
	}
	return out, nil
}

// Pairs are at most limit pairs of people who share something and may be one,
// those who share most first.
func (s *Store) Pairs(ctx context.Context, limit int) ([]contactsapi.Pair, error) {
	type found struct {
		why  contactsapi.Likeness
		a, b contactsapi.CardID
	}
	pairs, err := sqlitedb.All(ctx, s.db.Read, func(rows *sql.Rows, f *found) error { return rows.Scan(&f.why, &f.a, &f.b) }, pairsSQL, limit)
	if err != nil {
		return nil, fmt.Errorf("look for people who are there twice: %w", err)
	}
	var ids []contactsapi.CardID
	for _, p := range pairs {
		ids = append(ids, p.a, p.b)
	}
	who, err := s.Summaries(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]contactsapi.Pair, len(pairs))
	for i, p := range pairs {
		out[i] = contactsapi.Pair{A: who[p.a], B: who[p.b], Why: p.why}
	}
	return out, nil
}

// ErrNoGroup is a name of a group that is none.
var ErrNoGroup = errors.New("no such group")

// last sorts after whatever begins as what is before it.
const last = string(utf8.MaxRune)
