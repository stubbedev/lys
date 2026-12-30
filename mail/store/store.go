package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/textsearch"
	"github.com/stubbedev/lys/mail/envelope"
	"github.com/stubbedev/lys/mail/mailapi"
)

// FileName is the store in the data directory of the service.
const FileName = "mail.db"

const (
	writeBatch = 1000
	maxRefs    = 64
)

var (
	ErrNotFound  = errors.New("not found")
	ErrNoAddress = errors.New("no address")
)

const (
	accountAddSQL    = `INSERT INTO accounts (name) VALUES (?) ON CONFLICT (name) DO NOTHING`
	accountByNameSQL = `SELECT id FROM accounts WHERE name = ?`
	accountDropSQL   = `DELETE FROM accounts WHERE id = ?`
	accountsSQL      = `SELECT id, name FROM accounts ORDER BY name`

	folderColumns    = `id, account, name, role, delim, uidvalidity, uidnext, highestmodseq, unread`
	foldersUpsertSQL = `INSERT INTO folders (account, name, role, delim)
		SELECT ?1, value ->> 'Name', value ->> 'Role', value ->> 'Delim' FROM json_each(?2) WHERE true
		ON CONFLICT (account, name) DO UPDATE SET role = excluded.role, delim = excluded.delim`
	foldersSQL        = `SELECT ` + folderColumns + ` FROM folders WHERE account = ? ORDER BY name`
	folderByNameSQL   = `SELECT ` + folderColumns + ` FROM folders WHERE account = ? AND name = ?`
	folderByIDSQL     = `SELECT ` + folderColumns + ` FROM folders WHERE id = ?`
	foldersListedSQL  = `SELECT 1 FROM folders WHERE account = ? LIMIT 1`
	folderStateSQL    = `UPDATE folders SET uidvalidity = ?, uidnext = ?, highestmodseq = ? WHERE id = ?`
	folderDropSQL     = `DELETE FROM folders WHERE id = ?`
	folderMessagesSQL = `DELETE FROM messages WHERE id IN (SELECT id FROM messages WHERE folder = ? LIMIT ?)`

	threadRefsSQL     = `SELECT thread FROM thread_refs WHERE account = ? AND message_id IN (SELECT value FROM json_each(?))`
	threadNewSQL      = `INSERT INTO threads (account) VALUES (?) RETURNING id`
	threadMessagesSQL = `UPDATE messages SET thread = ? WHERE thread = ?`
	threadMergeRefSQL = `UPDATE thread_refs SET thread = ? WHERE thread = ?`
	threadDropSQL     = `DELETE FROM threads WHERE id = ?`
	threadRefsAddSQL  = `INSERT INTO thread_refs (account, message_id, thread)
		SELECT ?1, value, ?2 FROM json_each(?3) WHERE true ON CONFLICT DO NOTHING`

	idsByUIDSQL   = `SELECT uid, id FROM messages WHERE folder = ? AND uid IN (SELECT value FROM json_each(?))`
	messageAddSQL = `INSERT INTO messages (folder, uid, thread, message_id, in_reply_to, date, sender_name, sender_addr,
		subject, recipients, snippet, size, flags, attachments) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`
	messageTextSQL = `INSERT INTO message_text (rowid, sender, subject, body) VALUES (?, ?, ?, ?)`
	flagsChangeSQL = `UPDATE messages SET flags = (flags & ~?1) | ?2, pending = pending | ?1
		WHERE id IN (SELECT value FROM json_each(?3))`
	flagsSetSQL = `UPDATE messages SET flags = (u.value ->> 'Flags' & ~pending) | (flags & pending) FROM json_each(?2) u
		WHERE messages.id = (SELECT m.id FROM messages m WHERE m.folder = ?1 AND m.uid = u.value ->> 'UID')
		AND flags & ~pending != u.value ->> 'Flags' & ~pending`
	flagsPushedSQL = `UPDATE messages SET pending = pending
		& ~(p.value ->> 'Changed' & ~((flags | p.value ->> 'Flags') & ~(flags & p.value ->> 'Flags')))
		FROM json_each(?) p WHERE messages.id = p.value ->> 'ID'`
	messagesDropSQL = `DELETE FROM messages WHERE folder = ? AND uid IN (SELECT value FROM json_each(?))`
	uidsWithinSQL   = `SELECT m.uid FROM json_each(?2) s CROSS JOIN messages m
		ON m.folder = ?1 AND m.uid BETWEEN s.value ->> 'Low' AND s.value ->> 'High'`
	uidMinSQL = `SELECT uid FROM messages WHERE folder = ? ORDER BY uid LIMIT 1`
	uidMaxSQL = `SELECT uid FROM messages WHERE folder = ? ORDER BY uid DESC LIMIT 1`

	summaryColumns = `m.id, m.thread, m.date, a.name, f.name, m.sender_name, m.sender_addr, m.subject, m.snippet, m.flags, m.attachments`
	summaryAccount = ` JOIN folders f ON f.id = m.folder JOIN accounts a ON a.id = f.account`
	summaryFrom    = ` FROM messages m` + summaryAccount
	pageSQL        = `SELECT ` + summaryColumns + summaryFrom + ` WHERE m.folder = ?`
	threadSQL      = `SELECT ` + summaryColumns + summaryFrom + ` WHERE m.thread = ? ORDER BY m.date, m.id LIMIT ?`
	searchSQL      = `SELECT ` + summaryColumns + ` FROM message_text JOIN messages m ON m.id = message_text.rowid` + summaryAccount + `
		WHERE message_text MATCH ? AND message_text.rowid < ?`
	searchOrder = ` ORDER BY message_text.rowid DESC LIMIT ?`
	fromSQL     = `SELECT ` + summaryColumns + summaryFrom + ` WHERE m.sender_addr = ? COLLATE NOCASE`
	newestOrder = ` ORDER BY m.date DESC, m.id DESC LIMIT ?`
	messageSQL  = `SELECT ` + summaryColumns + `,
		f.account, m.folder, m.uid, m.message_id, m.in_reply_to, m.size, m.recipients` + summaryFrom + ` WHERE m.id = ?`
	byMessageIDSQL = `SELECT id FROM messages WHERE message_id = ? ORDER BY id LIMIT 1`
	locationsSQL   = `SELECT m.id, f.account, m.folder, f.name, m.uid, m.flags
		FROM messages m JOIN folders f ON f.id = m.folder
		WHERE m.id IN (SELECT value FROM json_each(?)) ORDER BY m.id`
	pendingSQL = `SELECT m.id, f.account, m.folder, f.name, m.uid, m.flags, m.pending
		FROM folders f JOIN messages m ON m.folder = f.id AND m.pending != 0
		WHERE f.account = ? ORDER BY f.name, m.uid`
	copiesSQL = `SELECT m.id, f.account, m.folder, f.name, m.uid, m.flags
		FROM messages m JOIN folders f ON f.id = m.folder
		WHERE m.message_id = ? AND f.account = ? ORDER BY m.id LIMIT ?`
)

type Store struct {
	db    *sqlitedb.DB
	words *textsearch.Vocabulary
	meets chan struct{}
}

func Open(path string) (*Store, error) { return OpenDriver(sqlitedb.Driver, path) }

func OpenDriver(driver, path string) (*Store, error) {
	db, err := sqlitedb.Open(context.Background(), sqlitedb.Config{Path: path, Migrations: migrations, Driver: driver})
	if err != nil {
		return nil, fmt.Errorf("mail store: %w", err)
	}
	return over(db), nil
}

func over(db *sqlitedb.DB) *Store {
	return &Store{db: db, words: textsearch.NewVocabulary(db.Read, "message_text"), meets: make(chan struct{}, 1)}
}

func (s *Store) Close() error {
	s.words.Close()
	return s.db.Close()
}

func (s *Store) EnsureAccount(ctx context.Context, name string) (AccountID, error) {
	if _, err := s.db.Write.ExecContext(ctx, accountAddSQL, name); err != nil {
		return 0, fmt.Errorf("store account %q: %w", name, err)
	}
	var id AccountID
	if err := s.db.Write.QueryRowContext(ctx, accountByNameSQL, name).Scan(&id); err != nil {
		return 0, fmt.Errorf("store account %q: %w", name, err)
	}
	return id, nil
}

type Account struct {
	ID   AccountID
	Name string
}

func (s *Store) Accounts(ctx context.Context) ([]Account, error) {
	rows, err := s.db.Read.QueryContext(ctx, accountsSQL)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []Account
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.ID, &a.Name); err != nil {
			return nil, fmt.Errorf("list accounts: %w", err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	return out, nil
}

func (s *Store) DropAccount(ctx context.Context, name string) error {
	var id AccountID
	switch err := s.db.Read.QueryRowContext(ctx, accountByNameSQL, name).Scan(&id); {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return fmt.Errorf("drop account %q: %w", name, err)
	}
	folders, err := s.Folders(ctx, id)
	if err != nil {
		return fmt.Errorf("drop account %q: %w", name, err)
	}
	for _, f := range folders {
		if err := s.DropFolder(ctx, f.ID); err != nil {
			return fmt.Errorf("drop account %q: %w", name, err)
		}
	}
	return s.db.InTx(ctx, fmt.Sprintf("drop account %q", name), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, accountDropSQL, id)
		return err
	})
}

func (s *Store) UpsertFolders(ctx context.Context, account AccountID, boxes []Mailbox) error {
	what := fmt.Sprintf("store %d folders of account %d", len(boxes), account)
	list, err := jsonList(boxes)
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	if _, err := s.db.Write.ExecContext(ctx, foldersUpsertSQL, account, list); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

func scanFolder(row interface{ Scan(...any) error }) (Folder, error) {
	var f Folder
	var role string
	var next uint32
	if err := row.Scan(&f.ID, &f.Account, &f.Name, &role, &f.Delim, &f.State.UIDValidity, &next, &f.State.HighestModSeq, &f.Unread); err != nil {
		return Folder{}, err
	}
	r, err := mailapi.ParseRole(role)
	if err != nil {
		return Folder{}, err
	}
	f.Role, f.State.UIDNext = r, UID(next)
	return f, nil
}

func (s *Store) Folders(ctx context.Context, account AccountID) ([]Folder, error) {
	rows, err := s.db.Read.QueryContext(ctx, foldersSQL, account)
	if err != nil {
		return nil, fmt.Errorf("list folders of account %d: %w", account, err)
	}
	defer func() { _ = rows.Close() }()
	var out []Folder
	for rows.Next() {
		f, err := scanFolder(rows)
		if err != nil {
			return nil, fmt.Errorf("list folders of account %d: %w", account, err)
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list folders of account %d: %w", account, err)
	}
	return out, nil
}

func (s *Store) FolderByName(ctx context.Context, account AccountID, name string) (Folder, error) {
	f, err := scanFolder(s.db.Read.QueryRowContext(ctx, folderByNameSQL, account, name))
	if errors.Is(err, sql.ErrNoRows) {
		return Folder{}, fmt.Errorf("folder %q of account %d: %w", name, account, ErrNotFound)
	}
	if err != nil {
		return Folder{}, fmt.Errorf("folder %q of account %d: %w", name, account, err)
	}
	return f, nil
}

func (s *Store) FoldersListed(ctx context.Context, account AccountID) (bool, error) {
	var one int
	err := s.db.Read.QueryRowContext(ctx, foldersListedSQL, account).Scan(&one)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("whether account %d has listed its folders: %w", account, err)
	default:
		return true, nil
	}
}

func (s *Store) Folder(ctx context.Context, id FolderID) (Folder, error) {
	f, err := scanFolder(s.db.Read.QueryRowContext(ctx, folderByIDSQL, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Folder{}, fmt.Errorf("folder %d: %w", id, ErrNotFound)
	}
	if err != nil {
		return Folder{}, fmt.Errorf("folder %d: %w", id, err)
	}
	return f, nil
}

func (s *Store) SetFolderState(ctx context.Context, id FolderID, st FolderState) error {
	if _, err := s.db.Write.ExecContext(ctx, folderStateSQL, st.UIDValidity, uint32(st.UIDNext), st.HighestModSeq, id); err != nil {
		return fmt.Errorf("store the state of folder %d: %w", id, err)
	}
	return nil
}

func (s *Store) clearFolder(ctx context.Context, id FolderID) error {
	for {
		var n int64
		err := s.db.InTx(ctx, fmt.Sprintf("clear folder %d", id), func(tx *sql.Tx) error {
			res, err := tx.ExecContext(ctx, folderMessagesSQL, id, writeBatch)
			if err != nil {
				return err
			}
			n, err = res.RowsAffected()
			return err
		})
		if err != nil {
			return err
		}
		if n < writeBatch {
			return nil
		}
	}
}

func (s *Store) ResetFolder(ctx context.Context, id FolderID, st FolderState) error {
	if err := s.clearFolder(ctx, id); err != nil {
		return err
	}
	return s.SetFolderState(ctx, id, st)
}

func (s *Store) DropFolder(ctx context.Context, id FolderID) error {
	if err := s.clearFolder(ctx, id); err != nil {
		return err
	}
	return s.db.InTx(ctx, fmt.Sprintf("drop folder %d", id), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, folderDropSQL, id)
		return err
	})
}

func jsonList[T any](v []T) (string, error) {
	if len(v) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func threadKeys(e envelope.Envelope) []string {
	refs := e.References
	if len(refs) > maxRefs {
		refs = append(refs[:1:1], refs[len(refs)-maxRefs+1:]...)
	}
	keys := make([]string, 0, len(refs)+2)
	add := func(k string) {
		if k != "" && !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	for _, k := range refs {
		add(k)
	}
	add(e.InReplyTo)
	add(e.MessageID)
	return keys
}

func threadFor(ctx context.Context, tx *statements, account AccountID, keys []string) (ThreadID, error) {
	list, err := jsonList(keys)
	if err != nil {
		return 0, err
	}
	rows, err := tx.QueryContext(ctx, threadRefsSQL, account, list)
	if err != nil {
		return 0, fmt.Errorf("find the thread: %w", err)
	}
	var found []ThreadID
	for rows.Next() {
		var t ThreadID
		if err := rows.Scan(&t); err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("find the thread: %w", err)
		}
		found = append(found, t)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return 0, fmt.Errorf("find the thread: %w", err)
	}
	var thread ThreadID
	if len(found) == 0 {
		if err := tx.id(ctx, &thread, threadNewSQL, account); err != nil {
			return 0, fmt.Errorf("start a thread: %w", err)
		}
	} else {
		slices.Sort(found)
		found = slices.Compact(found)
		thread = found[0]
		for _, other := range found[1:] {
			for _, q := range []string{threadMessagesSQL, threadMergeRefSQL} {
				if _, err := tx.ExecContext(ctx, q, thread, other); err != nil {
					return 0, fmt.Errorf("merge thread %d into %d: %w", other, thread, err)
				}
			}
			if _, err := tx.ExecContext(ctx, threadDropSQL, other); err != nil {
				return 0, fmt.Errorf("merge thread %d into %d: %w", other, thread, err)
			}
		}
	}
	if _, err := tx.ExecContext(ctx, threadRefsAddSQL, account, thread, list); err != nil {
		return 0, fmt.Errorf("record %q in thread %d: %w", keys, thread, err)
	}
	return thread, nil
}

func (s *Store) AddMessages(ctx context.Context, folder FolderID, msgs []NewMessage) ([]MessageID, error) {
	f, err := s.Folder(ctx, folder)
	if err != nil {
		return nil, err
	}
	uids := make([]UID, len(msgs))
	for i, m := range msgs {
		uids[i] = m.UID
	}
	ids := make([]MessageID, len(msgs))
	met := false
	err = s.db.InTx(ctx, fmt.Sprintf("store %d messages in folder %q", len(msgs), f.Name), func(sqlTx *sql.Tx) error {
		tx := newStatements(sqlTx)
		stored, err := idsByUID(ctx, tx, folder, uids)
		if err != nil {
			return err
		}
		var known []FlagUpdate
		var seen []sighting
		for i, m := range msgs {
			id, ok := stored[m.UID]
			if ok {
				known = append(known, FlagUpdate{UID: m.UID, Flags: m.Flags})
			} else {
				if id, err = addMessage(ctx, tx, f, m); err != nil {
					return fmt.Errorf("uid %d: %w", m.UID, err)
				}
				stored[m.UID] = id
				seen = append(seen, sightings(f.Account, messageKey(id, m.Envelope.MessageID), f.Role, m.Envelope.From, m.Envelope.Recipients)...)
			}
			ids[i] = id
		}
		if err := setFlags(ctx, tx, folder, known); err != nil {
			return err
		}
		met = len(seen) > 0
		return recordAddresses(ctx, tx, seen)
	})
	if err != nil {
		return nil, err
	}
	if met {
		select {
		case s.meets <- struct{}{}:
		default:
		}
	}
	return ids, nil
}

func addMessage(ctx context.Context, tx *statements, f Folder, m NewMessage) (MessageID, error) {
	e := m.Envelope
	thread, err := threadFor(ctx, tx, f.Account, threadKeys(e))
	if err != nil {
		return 0, err
	}
	recipients, err := json.Marshal(e.Recipients)
	if err != nil {
		return 0, err
	}
	var id MessageID
	if err := tx.id(ctx, &id, messageAddSQL, f.ID, uint32(m.UID), thread, e.MessageID, e.InReplyTo,
		e.Date.Unix(), e.From.Name, e.From.Addr, e.Subject, string(recipients), m.Snippet, m.Size,
		uint8(m.Flags&flagsMask), m.Attachments); err != nil {
		return 0, err
	}
	sender := strings.TrimSpace(e.From.Name + " " + e.From.Addr)
	if _, err := tx.ExecContext(ctx, messageTextSQL, id, sender, e.Subject, m.Text); err != nil {
		return 0, fmt.Errorf("index the text: %w", err)
	}
	return id, nil
}

func latestFlags(updates []FlagUpdate) []FlagUpdate {
	sorted := slices.Clone(updates)
	slices.SortStableFunc(sorted, func(a, b FlagUpdate) int { return cmp.Compare(a.UID, b.UID) })
	latest := sorted[:0]
	for i, u := range sorted {
		if i+1 < len(sorted) && sorted[i+1].UID == u.UID {
			continue
		}
		latest = append(latest, FlagUpdate{UID: u.UID, Flags: u.Flags & flagsMask})
	}
	return latest
}

func (s *Store) SetFlags(ctx context.Context, folder FolderID, updates []FlagUpdate) error {
	return setFlags(ctx, s.db.Write, folder, updates)
}

func setFlags(ctx context.Context, db execer, folder FolderID, updates []FlagUpdate) error {
	for chunk := range slices.Chunk(latestFlags(updates), writeBatch) {
		what := fmt.Sprintf("store the flags of %d messages in folder %d from uid %d on", len(chunk), folder, chunk[0].UID)
		list, err := jsonList(chunk)
		if err != nil {
			return fmt.Errorf("%s: %w", what, err)
		}
		if _, err := db.ExecContext(ctx, flagsSetSQL, folder, list); err != nil {
			return fmt.Errorf("%s: %w", what, err)
		}
	}
	return nil
}

func (s *Store) ChangeFlags(ctx context.Context, ids []MessageID, flag Flags, set bool) error {
	list, err := jsonList(ids)
	if err != nil {
		return fmt.Errorf("change flags %b of messages %v: %w", flag, ids, err)
	}
	if _, err := s.db.Write.ExecContext(ctx, flagsChangeSQL, uint8(flag&flagsMask), uint8(Flags(0).With(flag, set)&flagsMask), list); err != nil {
		return fmt.Errorf("change flags %b of messages %v: %w", flag, ids, err)
	}
	return nil
}

func (s *Store) Pending(ctx context.Context, account AccountID) ([]Pending, error) {
	what := fmt.Sprintf("the flag changes of account %d the server has yet to hear", account)
	rows, err := s.db.Read.QueryContext(ctx, pendingSQL, account)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	defer func() { _ = rows.Close() }()
	var out []Pending
	for rows.Next() {
		var p Pending
		var uid uint32
		var flags, changed uint8
		if err := rows.Scan(&p.ID, &p.Account, &p.Folder, &p.Name, &uid, &flags, &changed); err != nil {
			return nil, fmt.Errorf("%s: %w", what, err)
		}
		p.UID, p.Flags, p.Changed = UID(uid), Flags(flags), Flags(changed)
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
}

func (s *Store) Pushed(ctx context.Context, done []Pending) error {
	what := fmt.Sprintf("record %d flag changes the server has", len(done))
	list, err := jsonList(done)
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	if _, err := s.db.Write.ExecContext(ctx, flagsPushedSQL, list); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

func (s *Store) RemoveUIDs(ctx context.Context, folder FolderID, uids []UID) error {
	for chunk := range slices.Chunk(uids, writeBatch) {
		what := fmt.Sprintf("remove %d messages from folder %d from uid %d on", len(chunk), folder, chunk[0])
		list, err := jsonList(chunk)
		if err != nil {
			return fmt.Errorf("%s: %w", what, err)
		}
		if _, err := s.db.Write.ExecContext(ctx, messagesDropSQL, folder, list); err != nil {
			return fmt.Errorf("%s: %w", what, err)
		}
	}
	return nil
}

func (s *Store) UIDsWithin(ctx context.Context, folder FolderID, spans []UIDSpan) ([]UID, error) {
	if len(spans) == 0 {
		return nil, nil
	}
	what := fmt.Sprintf("the messages of folder %d within %d spans of uids", folder, len(spans))
	list, err := jsonList(spans)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	rows, err := s.db.Read.QueryContext(ctx, uidsWithinSQL, folder, list)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	defer func() { _ = rows.Close() }()
	var out []UID
	for rows.Next() {
		var uid uint32
		if err := rows.Scan(&uid); err != nil {
			return nil, fmt.Errorf("%s: %w", what, err)
		}
		out = append(out, UID(uid))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
}

func (s *Store) UIDBounds(ctx context.Context, folder FolderID) (UIDSpan, bool, error) {
	var lo, hi uint32
	switch err := s.db.Read.QueryRowContext(ctx, uidMinSQL, folder).Scan(&lo); {
	case errors.Is(err, sql.ErrNoRows):
		return UIDSpan{}, false, nil
	case err != nil:
		return UIDSpan{}, false, fmt.Errorf("the lowest uid of folder %d: %w", folder, err)
	}
	if err := s.db.Read.QueryRowContext(ctx, uidMaxSQL, folder).Scan(&hi); err != nil {
		return UIDSpan{}, false, fmt.Errorf("the highest uid of folder %d: %w", folder, err)
	}
	return UIDSpan{Low: UID(lo), High: UID(hi)}, true, nil
}

func scanSummaries(rows *sql.Rows) ([]Summary, error) {
	defer func() { _ = rows.Close() }()
	var out []Summary
	for rows.Next() {
		var m Summary
		var date int64
		var flags uint8
		if err := rows.Scan(&m.ID, &m.Thread, &date, &m.AccountName, &m.FolderName, &m.From.Name, &m.From.Addr, &m.Subject, &m.Snippet, &flags, &m.Attachments); err != nil {
			return nil, err
		}
		m.Date, m.Flags = time.Unix(date, 0).UTC(), Flags(flags)
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) summaries(ctx context.Context, what, query string, args ...any) ([]Summary, error) {
	rows, err := s.db.Read.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	out, err := scanSummaries(rows)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
}

const MaxPage = 500

func checkLimit(limit int) error {
	if limit < 1 || limit > MaxPage {
		return fmt.Errorf("a page of %d messages is not within 1 to %d", limit, MaxPage)
	}
	return nil
}

func listQuery(base string, args []any, f Filter, after *Cursor, order string, limit int) (string, []any) {
	var q strings.Builder
	q.WriteString(base)
	switch f.Read {
	case mailapi.ReadAny:
	case mailapi.ReadUnread:
		q.WriteString(` AND m.seen = 0`)
	case mailapi.ReadSeen:
		q.WriteString(` AND m.seen = 1`)
	}
	if f.Flagged {
		q.WriteString(` AND m.flagged = 1`)
	}
	if f.Attachments {
		q.WriteString(` AND m.attachments = 1`)
	}
	if !f.Since.IsZero() {
		q.WriteString(` AND m.date >= ?`)
		args = append(args, f.Since.Unix())
	}
	if !f.Before.IsZero() {
		q.WriteString(` AND m.date < ?`)
		args = append(args, f.Before.Unix())
	}
	if after != nil {
		q.WriteString(` AND (m.date, m.id) < (?, ?)`)
		args = append(args, after.Date.Unix(), after.ID)
	}
	q.WriteString(order)
	return q.String(), append(args, limit)
}

func (s *Store) Page(ctx context.Context, folder FolderID, f Filter, after *Cursor, limit int) ([]Summary, error) {
	if err := checkLimit(limit); err != nil {
		return nil, err
	}
	q, args := listQuery(pageSQL, []any{folder}, f, after, newestOrder, limit)
	return s.summaries(ctx, fmt.Sprintf("a page of folder %d with %+v", folder, f), q, args...)
}

func (s *Store) Thread(ctx context.Context, thread ThreadID, limit int) ([]Summary, error) {
	if err := checkLimit(limit); err != nil {
		return nil, err
	}
	return s.summaries(ctx, fmt.Sprintf("thread %d", thread), threadSQL, thread, limit)
}

func (s *Store) Search(ctx context.Context, terms string, f Filter, before MessageID, limit int) ([]Summary, error) {
	if err := checkLimit(limit); err != nil {
		return nil, err
	}
	return s.search(ctx, textsearch.Parse(terms, textsearch.LastBegins), f, before, limit)
}

func (s *Store) search(ctx context.Context, q textsearch.Query, f Filter, before MessageID, limit int) ([]Summary, error) {
	if before <= 0 {
		before = MessageID(1<<63 - 1)
	}
	query, args := listQuery(searchSQL, []any{q.Match(), before}, f, nil, searchOrder, limit)
	return s.summaries(ctx, fmt.Sprintf("search %s with %+v", q.Match(), f), query, args...)
}

// Place is where a page of Find ends: before a message of those the search was
// at. The zero Place is before the first page.
type Place struct {
	Before MessageID
	Reach  textsearch.Reach
}

// Found is a page of Find. The last Parts of its messages have what was typed
// only within their words. Each message is on one page, and one that comes
// meanwhile takes the place of none.
type Found struct {
	Messages []Summary
	Parts    int
	Next     Place
}

// Find is Search that goes on, as a textsearch.Search does, where that finds
// too little: the last to come first, and those with only a part of a word
// after all others.
func (s *Store) Find(ctx context.Context, terms string, f Filter, at Place, limit int) (Found, error) {
	if err := checkLimit(limit); err != nil {
		return Found{}, err
	}
	look := s.words.Resume(terms, textsearch.LastBegins, at.Reach)
	out, before, begun := Found{}, at.Before, at.Before > 0
	for {
		some, err := s.search(ctx, look.Query(), f, before, limit-len(out.Messages))
		if err != nil {
			return Found{}, err
		}
		out.Messages = append(out.Messages, some...)
		if len(look.Reach().Holding) > 0 {
			out.Parts += len(some)
		}
		if len(some) > 0 {
			before, begun = some[len(some)-1].ID, true
		}
		if len(out.Messages) == limit {
			break
		}
		if more, err := look.Loosen(ctx, begun); err != nil {
			return Found{}, fmt.Errorf("find mail by %q: %w", terms, err)
		} else if !more {
			break
		}
		before = 0
	}
	out.Next = Place{Before: before, Reach: look.Reach()}
	return out, nil
}

func (s *Store) From(ctx context.Context, addr string, f Filter, after *Cursor, limit int) ([]Summary, error) {
	if err := checkLimit(limit); err != nil {
		return nil, err
	}
	a, ok := normalAddress(envelope.Address{Addr: addr})
	if !ok {
		return nil, fmt.Errorf("the messages from %q: %w", addr, ErrNoAddress)
	}
	q, args := listQuery(fromSQL, []any{a.Addr}, f, after, newestOrder, limit)
	return s.summaries(ctx, fmt.Sprintf("the messages from %s with %+v", a.Addr, f), q, args...)
}

func (s *Store) Message(ctx context.Context, id MessageID) (Message, error) {
	var m Message
	var date int64
	var flags uint8
	var uid uint32
	var recipients string
	err := s.db.Read.QueryRowContext(ctx, messageSQL, id).Scan(&m.ID, &m.Thread, &date, &m.AccountName, &m.FolderName, &m.From.Name, &m.From.Addr,
		&m.Subject, &m.Snippet, &flags, &m.Attachments, &m.Account, &m.Folder, &uid, &m.MessageID, &m.InReplyTo,
		&m.Size, &recipients)
	if errors.Is(err, sql.ErrNoRows) {
		return Message{}, fmt.Errorf("message %d: %w", id, ErrNotFound)
	}
	if err != nil {
		return Message{}, fmt.Errorf("message %d: %w", id, err)
	}
	if err := json.Unmarshal([]byte(recipients), &m.Recipients); err != nil {
		return Message{}, fmt.Errorf("message %d: its recipients: %w", id, err)
	}
	m.Date, m.Flags, m.UID = time.Unix(date, 0).UTC(), Flags(flags), UID(uid)
	return m, nil
}

func (s *Store) ByMessageID(ctx context.Context, messageID string) (MessageID, error) {
	var id MessageID
	err := s.db.Read.QueryRowContext(ctx, byMessageIDSQL, messageID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("message <%s>: %w", messageID, ErrNotFound)
	}
	if err != nil {
		return 0, fmt.Errorf("message <%s>: %w", messageID, err)
	}
	return id, nil
}

func (s *Store) locations(ctx context.Context, what string, capacity int, query string, args ...any) ([]Location, error) {
	rows, err := s.db.Read.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	defer func() { _ = rows.Close() }()
	out := make([]Location, 0, capacity)
	for rows.Next() {
		var l Location
		var uid uint32
		var flags uint8
		if err := rows.Scan(&l.ID, &l.Account, &l.Folder, &l.Name, &uid, &flags); err != nil {
			return nil, fmt.Errorf("%s: %w", what, err)
		}
		l.UID, l.Flags = UID(uid), Flags(flags)
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
}

const MaxCopies = 50

func (s *Store) Copies(ctx context.Context, account AccountID, messageID string) ([]Location, error) {
	return s.locations(ctx, fmt.Sprintf("the copies of message <%s> in account %d", messageID, account), 1, copiesSQL, messageID, account, MaxCopies)
}

func (s *Store) Locate(ctx context.Context, ids []MessageID) ([]Location, error) {
	ids = slices.Compact(slices.Sorted(slices.Values(ids)))
	list, err := jsonList(ids)
	if err != nil {
		return nil, fmt.Errorf("locate messages %v: %w", ids, err)
	}
	out, err := s.locations(ctx, fmt.Sprintf("locate messages %v", ids), len(ids), locationsSQL, list)
	if err != nil {
		return nil, err
	}
	if len(out) != len(ids) {
		return nil, fmt.Errorf("locate messages %v: %d of them are not stored: %w", ids, len(ids)-len(out), ErrNotFound)
	}
	return out, nil
}

const MaxMerged = 64

func newestFirst(a, b Summary) int {
	if c := b.Date.Compare(a.Date); c != 0 {
		return c
	}
	return cmp.Compare(b.ID, a.ID)
}

func newestOf(lists [][]Summary, limit int) []Summary {
	out := slices.Concat(lists...)
	slices.SortFunc(out, newestFirst)
	return out[:min(len(out), limit)]
}

func (s *Store) Merged(ctx context.Context, folders []FolderID, f Filter, after *Cursor, limit int) ([]Summary, error) {
	if err := checkLimit(limit); err != nil {
		return nil, err
	}
	if len(folders) > MaxMerged {
		return nil, fmt.Errorf("a page of %d folders, past %d", len(folders), MaxMerged)
	}
	lists := make([][]Summary, 0, len(folders))
	for _, folder := range folders {
		page, err := s.Page(ctx, folder, f, after, limit)
		if err != nil {
			return nil, err
		}
		lists = append(lists, page)
	}
	return newestOf(lists, limit), nil
}

func (s *Store) IDsByUID(ctx context.Context, folder FolderID, uids []UID) (map[UID]MessageID, error) {
	return idsByUID(ctx, s.db.Read, folder, uids)
}

func idsByUID(ctx context.Context, db queryer, folder FolderID, uids []UID) (map[UID]MessageID, error) {
	what := fmt.Sprintf("the messages of %d uids in folder %d", len(uids), folder)
	list, err := jsonList(uids)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	rows, err := db.QueryContext(ctx, idsByUIDSQL, folder, list)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	defer func() { _ = rows.Close() }()
	out := make(map[UID]MessageID, len(uids))
	for rows.Next() {
		var uid uint32
		var id MessageID
		if err := rows.Scan(&uid, &id); err != nil {
			return nil, fmt.Errorf("%s: %w", what, err)
		}
		out[UID(uid)] = id
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
}
