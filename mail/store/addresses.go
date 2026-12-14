package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/mail/envelope"
	"github.com/stubbedev/lys/mail/mailapi"
)

type addressUse uint8

const (
	useSeen addressUse = iota
	useReceived
	useSent
)

func (u addressUse) literal() string { return strconv.Itoa(int(u)) }

const (
	MaxAddresses     = 50
	maxAddressWords  = 8
	prefixRunes      = 3
	maxRecorded      = 100
	fillPage         = 500
	addressUpsertSQL = `INSERT INTO addresses (addr, name) VALUES (?, ?)
		ON CONFLICT (addr) DO UPDATE SET name = excluded.name WHERE addresses.name = '' AND excluded.name != '' RETURNING id`
	addressByAddrSQL   = `SELECT id FROM addresses WHERE addr = ?`
	addressKeysDropSQL = `DELETE FROM address_keys WHERE address = ?`
	addressKeysAddSQL  = `INSERT INTO address_keys (address, word, prefix, sent, received)
		SELECT a.id, k.value ->> 0, k.value ->> 1, a.sent, a.received FROM addresses a, json_each(?) k WHERE a.id = ?
		ON CONFLICT DO NOTHING`
	addressUseSQL  = `INSERT INTO address_uses (address, message, account, use) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`
	addressTopSQL  = `SELECT id, name, addr FROM addresses ORDER BY sent DESC, received DESC, id LIMIT ?`
	addressFindSQL = `SELECT a.id, a.name, a.addr FROM address_keys k JOIN addresses a ON a.id = k.address
		WHERE k.prefix = ? AND k.word >= ? AND k.word < ? ORDER BY k.sent DESC, k.received DESC, k.address LIMIT ?`
	fillPageSQL = `SELECT m.id, m.message_id, m.sender_name, m.sender_addr, m.recipients, f.account, f.role
		FROM messages m JOIN folders f ON f.id = m.folder WHERE m.id > ? ORDER BY m.id LIMIT ?`
)

type addressSighting struct {
	address envelope.Address
	use     addressUse
}

func sightings(role mailapi.Role, from envelope.Address, r envelope.Recipients) []addressSighting {
	switch role {
	case mailapi.RoleDrafts, mailapi.RoleJunk:
		return nil
	case mailapi.RoleSent:
		out := make([]addressSighting, 0, len(r.To)+len(r.Cc))
		for _, a := range slices.Concat(r.To, r.Cc) {
			out = append(out, addressSighting{address: a, use: useSent})
		}
		return out
	}
	out := make([]addressSighting, 0, 1+len(r.To)+len(r.Cc))
	out = append(out, addressSighting{address: from, use: useReceived})
	for _, a := range slices.Concat(r.To, r.Cc) {
		out = append(out, addressSighting{address: a, use: useSeen})
	}
	return out
}

func normalAddress(a envelope.Address) (envelope.Address, bool) {
	addr := strings.ToLower(strings.TrimSpace(a.Addr))
	if strings.IndexByte(addr, '@') <= 0 {
		return envelope.Address{}, false
	}
	name := strings.Join(strings.Fields(a.Name), " ")
	if strings.EqualFold(name, addr) {
		name = ""
	}
	return envelope.Address{Name: name, Addr: addr}, true
}

func notWordRune(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }

func addressWords(a envelope.Address) []string {
	words := make([]string, 0, maxAddressWords)
	add := func(w string) {
		if w != "" && len(words) < maxAddressWords && !slices.Contains(words, w) {
			words = append(words, w)
		}
	}
	name := strings.ToLower(a.Name)
	add(a.Addr)
	add(name)
	add(a.Addr[strings.IndexByte(a.Addr, '@')+1:])
	for _, w := range strings.FieldsFunc(name, notWordRune) {
		add(w)
	}
	for _, w := range strings.FieldsFunc(a.Addr, notWordRune) {
		add(w)
	}
	return words
}

func runePrefix(s string, n int) string {
	i := 0
	for at := range s {
		if i == n {
			return s[:at]
		}
		i++
	}
	return s
}

func addressKeys(a envelope.Address) [][2]string {
	words := addressWords(a)
	out := make([][2]string, 0, len(words)*prefixRunes)
	for _, w := range words {
		for n := 1; n <= min(prefixRunes, utf8.RuneCountInString(w)); n++ {
			out = append(out, [2]string{w, runePrefix(w, n)})
		}
	}
	return out
}

func messageKey(id MessageID, messageID string) string {
	if messageID != "" {
		return messageID
	}
	return "#" + strconv.FormatInt(int64(id), 10)
}

func recordAddresses(ctx context.Context, tx *sql.Tx, account AccountID, message string, seen []addressSighting) error {
	for _, s := range seen[:min(len(seen), maxRecorded)] {
		a, ok := normalAddress(s.address)
		if !ok {
			continue
		}
		id, err := storeAddress(ctx, tx, a)
		if err != nil {
			return fmt.Errorf("record address %s: %w", a.Addr, err)
		}
		if _, err := tx.ExecContext(ctx, addressUseSQL, id, message, account, uint8(s.use)); err != nil {
			return fmt.Errorf("record address %s: %w", a.Addr, err)
		}
	}
	return nil
}

func storeAddress(ctx context.Context, tx *sql.Tx, a envelope.Address) (int64, error) {
	var id int64
	switch err := tx.QueryRowContext(ctx, addressUpsertSQL, a.Addr, a.Name).Scan(&id); {
	case errors.Is(err, sql.ErrNoRows):
		err := tx.QueryRowContext(ctx, addressByAddrSQL, a.Addr).Scan(&id)
		return id, err
	case err != nil:
		return 0, err
	}
	keys, err := json.Marshal(addressKeys(a))
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, addressKeysDropSQL, id); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, addressKeysAddSQL, string(keys), id); err != nil {
		return 0, err
	}
	return id, nil
}

type filled struct {
	id         MessageID
	messageID  string
	from       envelope.Address
	recipients string
	account    AccountID
	role       string
}

func fillPageOf(ctx context.Context, tx *sql.Tx, after MessageID) ([]filled, error) {
	rows, err := tx.QueryContext(ctx, fillPageSQL, after, fillPage)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]filled, 0, fillPage)
	for rows.Next() {
		var f filled
		if err := rows.Scan(&f.id, &f.messageID, &f.from.Name, &f.from.Addr, &f.recipients, &f.account, &f.role); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func fillAddresses(ctx context.Context, tx *sql.Tx) error {
	var after MessageID
	for {
		page, err := fillPageOf(ctx, tx, after)
		if err != nil {
			return fmt.Errorf("read the messages after %d: %w", after, err)
		}
		for _, f := range page {
			var r envelope.Recipients
			if err := json.Unmarshal([]byte(f.recipients), &r); err != nil {
				return fmt.Errorf("message %d: its recipients: %w", f.id, err)
			}
			role, err := mailapi.ParseRole(f.role)
			if err != nil {
				return fmt.Errorf("message %d: %w", f.id, err)
			}
			if err := recordAddresses(ctx, tx, f.account, messageKey(f.id, f.messageID), sightings(role, f.from, r)); err != nil {
				return fmt.Errorf("message %d: %w", f.id, err)
			}
		}
		if len(page) < fillPage {
			return nil
		}
		after = page[len(page)-1].id
	}
}

func addressTerm(terms string) string {
	return strings.ToLower(strings.Join(strings.Fields(terms), " "))
}

func (s *Store) Addresses(ctx context.Context, terms string, limit int) ([]envelope.Address, error) {
	if limit < 1 || limit > MaxAddresses {
		return nil, fmt.Errorf("a list of %d addresses is not within 1 to %d", limit, MaxAddresses)
	}
	term := addressTerm(terms)
	what := fmt.Sprintf("the addresses matching %q", term)
	var rows *sql.Rows
	var err error
	if term == "" {
		rows, err = s.read.QueryContext(ctx, addressTopSQL, limit)
	} else {
		rows, err = s.read.QueryContext(ctx, addressFindSQL, runePrefix(term, prefixRunes), term, term+string(utf8.MaxRune), limit*maxAddressWords)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	defer func() { _ = rows.Close() }()
	out := make([]envelope.Address, 0, limit)
	ids := make(map[int64]struct{}, limit)
	for rows.Next() && len(out) < limit {
		var id int64
		var a envelope.Address
		if err := rows.Scan(&id, &a.Name, &a.Addr); err != nil {
			return nil, fmt.Errorf("%s: %w", what, err)
		}
		if _, dup := ids[id]; dup {
			continue
		}
		ids[id] = struct{}{}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
}
