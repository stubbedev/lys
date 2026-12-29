package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/sqlitedb"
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
	maxRecorded      = 100
	fillPage         = 500
	addressUpsertSQL = `INSERT INTO addresses (addr, name) SELECT value ->> 'addr', coalesce(value ->> 'name', '') FROM json_each(?) WHERE true
		ON CONFLICT (addr) DO UPDATE SET name = excluded.name WHERE addresses.name = '' AND excluded.name != ''`
	addressUseSQL = `INSERT INTO address_uses (address, message, account, use)
		SELECT a.id, u.value ->> 'Message', u.value ->> 'Account', u.value ->> 'Use'
		FROM json_each(?) u CROSS JOIN addresses a ON a.addr = u.value ->> 'addr' WHERE true ON CONFLICT DO NOTHING`
	untoldSQL = `SELECT id, name, addr, sent, received FROM addresses WHERE told = 0 ORDER BY id LIMIT ?`
	toldSQL   = `UPDATE addresses SET told = 1 FROM json_each(?) m
		WHERE addresses.id = m.value ->> 'ID' AND name = coalesce(m.value ->> 'name', '') AND sent = m.value ->> 'Sent' AND received = m.value ->> 'Received'`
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
	_, err = tx.ExecContext(ctx, addressUpsertSQL, list)
	return err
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

// Met is an address of the messages kept, and how many went to it and came from
// it.
type Met struct {
	ID int64
	envelope.Address
	Sent, Received int64
}

// Meets gets a value once addresses were recorded that the messages before had
// not, or in other numbers.
func (s *Store) Meets() <-chan struct{} { return s.meets }

// Untold are at most limit addresses that are other than Told was last given
// them.
func (s *Store) Untold(ctx context.Context, limit int) ([]Met, error) {
	out, err := sqlitedb.All(ctx, s.db.Read, func(rows *sql.Rows, m *Met) error {
		return rows.Scan(&m.ID, &m.Name, &m.Addr, &m.Sent, &m.Received)
	}, untoldSQL, limit)
	if err != nil {
		return nil, fmt.Errorf("the addresses nobody was told of: %w", err)
	}
	return out, nil
}

// Told remembers that met were told of, but for those that changed since.
func (s *Store) Told(ctx context.Context, met []Met) error {
	list, err := jsonList(met)
	if err == nil {
		_, err = s.db.Write.ExecContext(ctx, toldSQL, list)
	}
	if err != nil {
		return fmt.Errorf("remember the addresses told of: %w", err)
	}
	return nil
}
