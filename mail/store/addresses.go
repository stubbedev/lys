package store

import (
	"context"
	"database/sql"
	"encoding/json"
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
	addressUpsertSQL = `INSERT INTO addresses (addr, name) SELECT value ->> 'addr', coalesce(value ->> 'name', '') FROM json_each(?) WHERE true
		ON CONFLICT (addr) DO UPDATE SET name = excluded.name WHERE addresses.name = '' AND excluded.name != '' RETURNING id, addr, name`
	addressKeysDropSQL = `DELETE FROM address_keys WHERE address IN (SELECT value FROM json_each(?))`
	addressKeysAddSQL  = `INSERT INTO address_keys (address, word, prefix, sent, received)
		SELECT a.id, k.value ->> 'Word', k.value ->> 'Prefix', a.sent, a.received
		FROM json_each(?) k CROSS JOIN addresses a ON a.id = k.value ->> 'Address' WHERE true ON CONFLICT DO NOTHING`
	addressUseSQL = `INSERT INTO address_uses (address, message, account, use)
		SELECT a.id, u.value ->> 'Message', u.value ->> 'Account', u.value ->> 'Use'
		FROM json_each(?) u CROSS JOIN addresses a ON a.addr = u.value ->> 'addr' WHERE true ON CONFLICT DO NOTHING`
	addressTopSQL  = `SELECT id, name, addr FROM addresses ORDER BY sent DESC, received DESC, id LIMIT ?`
	addressFindSQL = `SELECT a.id, a.name, a.addr FROM address_keys k JOIN addresses a ON a.id = k.address
		WHERE k.prefix = ? AND k.word >= ? AND k.word < ? ORDER BY k.sent DESC, k.received DESC, k.address LIMIT ?`
	fillPageSQL = `SELECT m.id, m.message_id, m.sender_name, m.sender_addr, m.recipients, f.account, f.role
		FROM messages m JOIN folders f ON f.id = m.folder WHERE m.id > ? ORDER BY m.id LIMIT ?`
)

type sighting struct {
	envelope.Address
	Message string
	Account AccountID
	Use     addressUse
}

func sightings(account AccountID, message string, role mailapi.Role, from envelope.Address, r envelope.Recipients) []sighting {
	if role == mailapi.RoleDrafts || role == mailapi.RoleJunk {
		return nil
	}
	out := make([]sighting, 0, 1+len(r.To)+len(r.Cc))
	left := maxRecorded
	see := func(use addressUse, addresses ...envelope.Address) {
		addresses = addresses[:min(len(addresses), left)]
		left -= len(addresses)
		for _, a := range addresses {
			if a, ok := normalAddress(a); ok {
				out = append(out, sighting{Address: a, Message: message, Account: account, Use: use})
			}
		}
	}
	written := useSent
	if role != mailapi.RoleSent {
		see(useReceived, from)
		written = useSeen
	}
	see(written, r.To...)
	see(written, r.Cc...)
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

type addressKey struct {
	Address      int64
	Word, Prefix string
}

func addressKeys(id int64, a envelope.Address) []addressKey {
	words := addressWords(a)
	out := make([]addressKey, 0, len(words)*prefixRunes)
	for _, w := range words {
		for n := 1; n <= min(prefixRunes, utf8.RuneCountInString(w)); n++ {
			out = append(out, addressKey{Address: id, Word: w, Prefix: runePrefix(w, n)})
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

func distinctAddresses(seen []sighting) []envelope.Address {
	out := make([]envelope.Address, 0, len(seen))
	at := make(map[string]int, len(seen))
	for _, s := range seen {
		i, ok := at[s.Addr]
		switch {
		case !ok:
			at[s.Addr] = len(out)
			out = append(out, s.Address)
		case out[i].Name == "":
			out[i].Name = s.Name
		}
	}
	return out
}

func recordAddresses(ctx context.Context, tx *statements, seen []sighting) error {
	if len(seen) == 0 {
		return nil
	}
	uses, err := jsonList(seen)
	if err != nil {
		return fmt.Errorf("record the addresses of the messages: %w", err)
	}
	if err := storeAddresses(ctx, tx, distinctAddresses(seen)); err != nil {
		return fmt.Errorf("record the addresses of the messages: %w", err)
	}
	if _, err := tx.ExecContext(ctx, addressUseSQL, uses); err != nil {
		return fmt.Errorf("record the uses of the messages' addresses: %w", err)
	}
	return nil
}

func storeAddresses(ctx context.Context, tx *statements, addresses []envelope.Address) error {
	list, err := jsonList(addresses)
	if err != nil {
		return err
	}
	named, keys, err := upsertAddresses(ctx, tx, list)
	if err != nil || len(named) == 0 {
		return err
	}
	ids, err := jsonList(named)
	if err != nil {
		return err
	}
	words, err := jsonList(keys)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, addressKeysDropSQL, ids); err != nil {
		return fmt.Errorf("drop the old keys: %w", err)
	}
	if _, err := tx.ExecContext(ctx, addressKeysAddSQL, words); err != nil {
		return fmt.Errorf("add the keys: %w", err)
	}
	return nil
}

func upsertAddresses(ctx context.Context, tx *statements, list string) (named []int64, keys []addressKey, err error) {
	rows, err := tx.QueryContext(ctx, addressUpsertSQL, list)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		var a envelope.Address
		if err := rows.Scan(&id, &a.Addr, &a.Name); err != nil {
			return nil, nil, err
		}
		named = append(named, id)
		keys = append(keys, addressKeys(id, a)...)
	}
	return named, keys, rows.Err()
}

type filled struct {
	id         MessageID
	messageID  string
	from       envelope.Address
	recipients string
	account    AccountID
	role       string
}

func fillPageOf(ctx context.Context, tx *statements, after MessageID) ([]filled, error) {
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

func fillAddresses(ctx context.Context, sqlTx *sql.Tx) error {
	tx := newStatements(sqlTx)
	var after MessageID
	for {
		page, err := fillPageOf(ctx, tx, after)
		if err != nil {
			return fmt.Errorf("read the messages after %d: %w", after, err)
		}
		var seen []sighting
		for _, f := range page {
			var r envelope.Recipients
			if err := json.Unmarshal([]byte(f.recipients), &r); err != nil {
				return fmt.Errorf("message %d: its recipients: %w", f.id, err)
			}
			role, err := mailapi.ParseRole(f.role)
			if err != nil {
				return fmt.Errorf("message %d: %w", f.id, err)
			}
			seen = append(seen, sightings(f.account, messageKey(f.id, f.messageID), role, f.from, r)...)
		}
		if err := recordAddresses(ctx, tx, seen); err != nil {
			return fmt.Errorf("the messages after %d: %w", after, err)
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
		rows, err = s.db.Read.QueryContext(ctx, addressTopSQL, limit)
	} else {
		rows, err = s.db.Read.QueryContext(ctx, addressFindSQL, runePrefix(term, prefixRunes), term, term+string(utf8.MaxRune), limit*maxAddressWords)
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
