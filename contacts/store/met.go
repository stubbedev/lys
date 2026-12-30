package store

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/digest"
	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/textsearch"
)

const (
	// metWriteSQL keeps the name that somebody first had, and forgets that they
	// were forgotten once the user writes to them again.
	metWriteSQL = `INSERT INTO met (address, name, sent, received) VALUES (?, ?, ?, ?)
		ON CONFLICT (address) DO UPDATE SET name = iif(met.name = '', excluded.name, met.name),
		forgotten = met.forgotten AND excluded.sent <= met.sent, sent = excluded.sent, received = excluded.received
		RETURNING id, name`
	metForgetSQL   = `UPDATE met SET forgotten = ? WHERE address = ? AND forgotten != ?`
	metKeysDropSQL = `DELETE FROM met_keys WHERE met = ?`
	metKeyAddSQL   = `INSERT INTO met_keys (met, word, prefix, sent, received) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`
	withAddressSQL = `SELECT card FROM traits WHERE kind = ` + sameEmail + ` AND value IN (SELECT value FROM json_each(?))`

	inNoCard = ` AND NOT EXISTS (SELECT 1 FROM traits t WHERE t.kind = ` + sameEmail + ` AND t.value = m.address)`
	// metFindSQL reads the keys of a beginning by rank until it has enough.
	metFindSQL = `SELECT m.name, m.address, k.sent, k.received FROM met_keys k CROSS JOIN met m ON m.id = k.met
		WHERE k.prefix = ? AND k.word >= ? AND k.word < ? AND m.forgotten = 0` + inNoCard + ` ORDER BY k.sent DESC, k.received DESC, k.met LIMIT ?`
	metTopSQL = `SELECT m.name, m.address, m.sent, m.received FROM met m WHERE m.forgotten = 0` + inNoCard + ` ORDER BY m.sent DESC, m.received DESC, m.id LIMIT ?`

	recipientColumns = `p.name, t.value, coalesce(m.sent, 0), coalesce(m.received, 0), p.key, p.face`
	// cardsFindSQL offers every address of a person whom the words fit.
	cardsFindSQL = `WITH people (id) AS (SELECT DISTINCT c.person FROM card_words w CROSS JOIN cards c ON c.id = w.rowid WHERE card_words MATCH ? AND c.is_group = 0)
		SELECT ` + recipientColumns + ` FROM people w CROSS JOIN cards p ON p.id = w.id CROSS JOIN cards o ON o.person = p.id
		CROSS JOIN traits t ON t.card = o.id AND t.kind = ` + sameEmail + ` LEFT JOIN met m ON m.address = t.value
		GROUP BY t.value ORDER BY t.value >= ? AND t.value < ? DESC, m.sent DESC, m.received DESC, p.sort, p.id, t.value LIMIT ?`
	cardsTopSQL = `SELECT ` + recipientColumns + ` FROM met m CROSS JOIN traits t ON t.kind = ` + sameEmail + ` AND t.value = m.address
		CROSS JOIN cards c ON c.id = t.card CROSS JOIN cards p ON p.id = c.person
		WHERE m.forgotten = 0 GROUP BY m.sent, m.received, m.id ORDER BY m.sent DESC, m.received DESC, m.id LIMIT ?`

	groupsFindSQL = `SELECT c.key, c.name FROM card_words w CROSS JOIN cards c ON c.id = w.rowid
		WHERE card_words MATCH ? AND c.is_group = 1 ORDER BY c.sort, c.id LIMIT ?`
	groupMailSQL = `SELECT p.name, p.email FROM cards p WHERE p.id IN (SELECT value FROM json_each(?)) AND p.email != '' ORDER BY p.sort, p.id`
)

// How somebody whom mail is with is found: by the beginnings of maxWords words,
// each kept by its first letters, up to prefixLetters of them.
const (
	maxWords      = 8
	prefixLetters = 3
)

func metWords(name, address string) []string {
	name = digest.Plain(name)
	_, domain, _ := strings.Cut(address, "@")
	words := make([]string, 0, maxWords)
	for _, w := range slices.Concat([]string{address, name, domain}, digest.Words(name), digest.Words(address)) {
		if w != "" && len(words) < maxWords && !slices.Contains(words, w) {
			words = append(words, w)
		}
	}
	return words
}

// beginning is the first letters of s.
func beginning(s string, letters int) string {
	n := 0
	for at := range s {
		if n == letters {
			return s[:at]
		}
		n++
	}
	return s
}

// Meet has those whom mail is with be as they are told.
func (s *Store) Meet(ctx context.Context, met []contactsapi.Met) error {
	return s.db.InTx(ctx, "remember whom mail is with", func(tx *sql.Tx) error {
		addresses := make([]string, 0, len(met))
		for _, m := range met {
			address := digest.AddressKey(m.Mailbox.Address)
			if address == "" {
				continue
			}
			name := strings.Join(strings.Fields(m.Mailbox.Name), " ")
			if strings.EqualFold(name, address) {
				name = ""
			}
			if err := meet(ctx, tx, name, address, m); err != nil {
				return err
			}
			addresses = append(addresses, address)
		}
		named, err := sqlitedb.List(addresses)
		if err != nil {
			return err
		}
		cards, err := sqlitedb.All(ctx, tx, sqlitedb.Column[int64], withAddressSQL, named)
		if err != nil {
			return err
		}
		return rank(ctx, tx, cards)
	})
}

func meet(ctx context.Context, tx *sql.Tx, name, address string, m contactsapi.Met) error {
	var id int64
	if err := tx.QueryRowContext(ctx, metWriteSQL, address, name, m.Sent, m.Received).Scan(&id, &name); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, metKeysDropSQL, id); err != nil {
		return err
	}
	for _, w := range metWords(name, address) {
		for n := 1; n <= min(prefixLetters, utf8.RuneCountInString(w)); n++ {
			if _, err := tx.ExecContext(ctx, metKeyAddSQL, id, w, beginning(w, n), m.Sent, m.Received); err != nil {
				return err
			}
		}
	}
	return nil
}

// SetForgotten has somebody whom mail is with be offered, or no more, and gives
// whether they were before.
func (s *Store) SetForgotten(ctx context.Context, address string, forgotten bool) (changed bool, err error) {
	done, err := s.db.Write.ExecContext(ctx, metForgetSQL, forgotten, digest.AddressKey(address), forgotten)
	if err != nil {
		return false, fmt.Errorf("forget %s: %w", address, err)
	}
	n, err := done.RowsAffected()
	return n > 0, err
}

// ranked is a recipient and how much mail is with them.
type ranked struct {
	contactsapi.Recipient
	sent, received int64
}

// Recipients are at most limit people, others whom mail is with and groups that
// words fit, a digest.Query, or, for none, those whom most mail is with.
func (s *Store) Recipients(ctx context.Context, words string, limit int) ([]contactsapi.Recipient, error) {
	query := textsearch.Parse(words, textsearch.EachBegins)
	stranger := func(rows *sql.Rows, r *ranked) error {
		r.To = make([]contactsapi.Mailbox, 1)
		err := rows.Scan(&r.Name, &r.To[0].Address, &r.sent, &r.received)
		r.To[0].Name = r.Name
		return err
	}
	person := func(rows *sql.Rows, r *ranked) error {
		r.To = make([]contactsapi.Mailbox, 1)
		err := rows.Scan(&r.Name, &r.To[0].Address, &r.sent, &r.received, &r.ID, &r.Picture)
		r.To[0].Name = r.Name
		return err
	}
	type read struct {
		scan  func(*sql.Rows, *ranked) error
		query string
		args  []any
	}
	reads := [...]read{{person, cardsTopSQL, []any{limit}}, {stranger, metTopSQL, []any{limit}}}
	if !query.Empty() {
		reads = [...]read{
			{person, cardsFindSQL, []any{query.Match(), words, words + last, limit}},
			{stranger, metFindSQL, []any{beginning(words, prefixLetters), words, words + last, limit * maxWords}},
		}
	}
	var all []ranked
	for _, r := range reads {
		some, err := sqlitedb.All(ctx, s.db.Read, r.scan, r.query, r.args...)
		if err != nil {
			return nil, fmt.Errorf("the recipients for %q: %w", words, err)
		}
		all = append(all, some...)
	}
	starts := func(r ranked) int {
		if words != "" && strings.HasPrefix(r.To[0].Address, words) {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(all, func(a, b ranked) int {
		if strings.Contains(words, "@") && starts(a) != starts(b) {
			return starts(a) - starts(b)
		}
		if a.sent != b.sent {
			return int(b.sent - a.sent)
		}
		return int(b.received - a.received)
	})
	out := make([]contactsapi.Recipient, 0, limit)
	if !query.Empty() {
		groups, err := s.groupsFor(ctx, query, limit)
		if err != nil {
			return nil, err
		}
		out = append(out, groups...)
	}
	seen := map[string]bool{}
	for _, r := range all {
		if len(out) >= limit {
			break
		}
		if address := r.To[0].Address; !seen[address] {
			seen[address] = true
			out = append(out, r.Recipient)
		}
	}
	return out[:min(len(out), limit)], nil
}

// maxGroups is how many groups are offered at once, each of which is read whole.
const maxGroups = 3

// groupsFor are the groups whose name fits query, with whom to write to.
func (s *Store) groupsFor(ctx context.Context, query textsearch.Query, limit int) ([]contactsapi.Recipient, error) {
	found, err := sqlitedb.All(ctx, s.db.Read, func(rows *sql.Rows, r *contactsapi.Recipient) error { return rows.Scan(&r.ID, &r.Name) },
		groupsFindSQL, inNames(query), min(limit, maxGroups))
	if err != nil {
		return nil, fmt.Errorf("the groups for %s: %w", inNames(query), err)
	}
	var out []contactsapi.Recipient
	for _, r := range found {
		r.Group = GroupKey{Card: r.ID}.ID()
		if r.To, err = s.Mailboxes(ctx, r.Group); err != nil {
			return nil, err
		}
		if len(r.To) > 0 {
			out = append(out, r)
		}
	}
	return out, nil
}

// Mailboxes are the first addresses of the people of a group.
func (s *Store) Mailboxes(ctx context.Context, id contactsapi.GroupID) ([]contactsapi.Mailbox, error) {
	people, err := s.members(ctx, id)
	if err != nil {
		return nil, err
	}
	out, err := sqlitedb.All(ctx, s.db.Read, func(rows *sql.Rows, m *contactsapi.Mailbox) error { return rows.Scan(&m.Name, &m.Address) }, groupMailSQL, people)
	if err != nil {
		return nil, fmt.Errorf("whom a group is written to: %w", err)
	}
	return out, nil
}
