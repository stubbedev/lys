package store

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/sqlitedb/sqlitedbtest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/mail/envelope"
	"github.com/stubbedev/lys/mail/mailapi"
)

func openStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func folderOf(t *testing.T, s *Store, account, name string) Folder {
	t.Helper()
	return folderWithRole(t, s, account, name, mailapi.RoleInbox)
}

var epoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func message(uid UID, flags Flags, id string, refs ...string) NewMessage {
	return NewMessage{
		UID: uid, Flags: flags, Size: 100,
		Envelope: envelope.Envelope{
			MessageID: id, References: refs, Date: epoch.Add(time.Duration(uid) * time.Minute),
			From: envelope.Address{Name: "Ada", Addr: "ada@example.org"}, Subject: fmt.Sprintf("subject %d", uid),
		},
		Snippet: "snippet", Text: "body text",
	}
}

func add(t *testing.T, s *Store, f Folder, msgs ...NewMessage) []MessageID {
	t.Helper()
	ids, err := s.AddMessages(context.Background(), f.ID, msgs)
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

func unread(t *testing.T, s *Store, f Folder) uint32 {
	t.Helper()
	got, err := s.Folder(context.Background(), f.ID)
	if err != nil {
		t.Fatal(err)
	}
	return got.Unread
}

func TestUnreadCountFollowsFlagsAndRemovals(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	f := folderOf(t, s, "work", "INBOX")
	add(t, s, f, message(1, 0, "a"), message(2, FlagSeen, "b"), message(3, FlagFlagged, "c"))
	if got := unread(t, s, f); got != 2 {
		t.Fatalf("unread after adding two unseen and one seen: %d", got)
	}
	if err := s.SetFlags(ctx, f.ID, []FlagUpdate{{UID: 1, Flags: FlagSeen}, {UID: 2, Flags: FlagSeen | FlagAnswered}}); err != nil {
		t.Fatal(err)
	}
	if got := unread(t, s, f); got != 1 {
		t.Fatalf("unread after reading one and answering a read one: %d", got)
	}
	if err := s.RemoveUIDs(ctx, f.ID, []UID{2}); err != nil {
		t.Fatal(err)
	}
	if got := unread(t, s, f); got != 1 {
		t.Fatalf("removing a read message changed the unread count to %d", got)
	}
	if err := s.RemoveUIDs(ctx, f.ID, []UID{3}); err != nil {
		t.Fatal(err)
	}
	if got := unread(t, s, f); got != 0 {
		t.Fatalf("unread after removing the last unseen: %d", got)
	}
	other := folderOf(t, s, "work", "Archive")
	add(t, s, other, message(1, 0, "d"))
	if got := unread(t, s, f); got != 0 {
		t.Fatalf("an unseen message in another folder counts in this one: %d", got)
	}
}

func TestAddingAKnownUIDUpdatesItsFlagsOnly(t *testing.T) {
	s := openStore(t)
	f := folderOf(t, s, "work", "INBOX")
	first := add(t, s, f, message(7, 0, "a"))
	changed := message(7, FlagSeen, "other")
	changed.Envelope.Subject = "changed"
	again := add(t, s, f, changed)
	if first[0] != again[0] {
		t.Fatalf("a known uid was stored twice: %d and %d", first[0], again[0])
	}
	m, err := s.Message(context.Background(), first[0])
	if err != nil {
		t.Fatal(err)
	}
	if !m.Flags.Seen() || m.Subject != "subject 7" || m.MessageID != "a" {
		t.Fatalf("got %+v, want the old envelope with the new flags", m)
	}
	if got := unread(t, s, f); got != 0 {
		t.Fatalf("unread %d after the known uid was read", got)
	}
}

func TestThreadsFollowReferencesAndInReplyTo(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	f := folderOf(t, s, "work", "INBOX")
	root := message(1, 0, "root@x")
	reply := message(2, 0, "reply@x")
	reply.Envelope.InReplyTo = "root@x"
	deep := message(3, 0, "deep@x", "root@x", "reply@x")
	unrelated := message(4, 0, "alone@x")
	ids := add(t, s, f, root, reply, deep, unrelated)
	thread := func(id MessageID) ThreadID {
		m, err := s.Message(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return m.Thread
	}
	if thread(ids[0]) != thread(ids[1]) || thread(ids[1]) != thread(ids[2]) {
		t.Fatalf("a reply chain is in threads %d, %d, %d", thread(ids[0]), thread(ids[1]), thread(ids[2]))
	}
	if thread(ids[3]) == thread(ids[0]) {
		t.Fatal("an unrelated message joined the thread")
	}
	members, err := s.Thread(ctx, thread(ids[0]), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(members) != 3 || members[0].ID != ids[0] {
		t.Fatalf("thread members %+v", members)
	}
}

func TestAMessageReferencingTwoThreadsMergesThem(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	f := folderOf(t, s, "work", "INBOX")
	ids := add(t, s, f, message(1, 0, "a@x"), message(2, 0, "b@x"))
	joined := add(t, s, f, message(3, 0, "c@x", "a@x", "b@x"))
	var threads []ThreadID
	for _, id := range append(ids, joined...) {
		m, err := s.Message(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		threads = append(threads, m.Thread)
	}
	if threads[0] != threads[1] || threads[1] != threads[2] {
		t.Fatalf("threads after a message joined both: %v", threads)
	}
	late := add(t, s, f, message(4, 0, "d@x", "b@x"))
	m, err := s.Message(ctx, late[0])
	if err != nil {
		t.Fatal(err)
	}
	if m.Thread != threads[0] {
		t.Fatalf("a reply to the merged-away thread went to %d, want %d", m.Thread, threads[0])
	}
}

func TestPagesVisitEveryMessageOnceNewestFirst(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	f := folderOf(t, s, "work", "INBOX")
	var msgs []NewMessage
	for uid := UID(1); uid <= 23; uid++ {
		m := message(uid, 0, "")
		m.Envelope.Date = epoch.Add(time.Duration(uid/3) * time.Hour)
		msgs = append(msgs, m)
	}
	add(t, s, f, msgs...)
	var seen []MessageID
	var after *Cursor
	for {
		page, err := s.Page(ctx, f.ID, Filter{}, after, 5)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) == 0 {
			break
		}
		for i, m := range page {
			if i > 0 && (m.Date.After(page[i-1].Date) || m.Date.Equal(page[i-1].Date) && m.ID > page[i-1].ID) {
				t.Fatalf("page out of order: %+v", page)
			}
			seen = append(seen, m.ID)
		}
		last := page[len(page)-1]
		after = &Cursor{Date: last.Date, ID: last.ID}
	}
	sorted := slices.Sorted(slices.Values(seen))
	if len(seen) != 23 || len(slices.Compact(sorted)) != 23 {
		t.Fatalf("pages visited %d messages, %d distinct", len(seen), len(slices.Compact(sorted)))
	}
	for _, limit := range []int{0, MaxPage + 1} {
		if _, err := s.Page(ctx, f.ID, Filter{}, nil, limit); err == nil {
			t.Errorf("a page of %d was served", limit)
		}
	}
}

func TestNewestUnreadSkipsReadMessages(t *testing.T) {
	s := openStore(t)
	f := folderOf(t, s, "work", "INBOX")
	add(t, s, f, message(1, 0, ""), message(2, FlagSeen, ""), message(3, 0, ""), message(4, FlagSeen, ""))
	got, err := s.Page(context.Background(), f.ID, Filter{Read: mailapi.ReadUnread}, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	var subjects []string
	for _, m := range got {
		subjects = append(subjects, m.Subject)
	}
	if !slices.Equal(subjects, []string{"subject 3", "subject 1"}) {
		t.Fatalf("newest unread: %v", subjects)
	}
}

func TestSearchFindsSenderSubjectAndText(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	f := folderOf(t, s, "work", "INBOX")
	a := message(1, 0, "")
	a.Envelope.Subject, a.Text = "Quarterly report", "the numbers are attached"
	b := message(2, 0, "")
	b.Envelope.From = envelope.Address{Name: "Grace Hopper", Addr: "grace@navy.example"}
	b.Text = "café meeting"
	ids := add(t, s, f, a, b)
	for _, tc := range []struct {
		terms string
		want  []MessageID
	}{
		{"quarterly", ids[:1]},
		{"numbers attached", ids[:1]},
		{"hopper", ids[1:]},
		{"cafe", ids[1:]},
		{"subject", []MessageID{ids[1]}},
		{"absent", nil},
		{`numbers" OR "hopper`, nil},
		{"NEAR(numbers", nil},
		{"quart", ids[:1]},
		{"num attached", nil},
		{`"are attached"`, ids[:1]},
		{`"attached are"`, nil},
		{"body -numbers", nil},
		{"meeting -numbers", ids[1:]},
		{"meeting -cafe", nil},
		{"-cafe", nil},
		{"   ", nil},
		{`"`, nil},
	} {
		got, err := s.Search(ctx, tc.terms, Filter{}, 0, 10)
		if err != nil {
			t.Fatalf("search %q: %v", tc.terms, err)
		}
		var gotIDs []MessageID
		for _, m := range got {
			gotIDs = append(gotIDs, m.ID)
		}
		if !slices.Equal(gotIDs, tc.want) {
			t.Errorf("search %q: %v, want %v", tc.terms, gotIDs, tc.want)
		}
	}
	if err := s.RemoveUIDs(ctx, f.ID, []UID{1}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Search(ctx, "quarterly", Filter{}, 0, 10); err != nil || len(got) != 0 {
		t.Fatalf("a removed message is still found: %v %v", got, err)
	}
}

func TestASummaryNamesItsAccountAndFolder(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	id := add(t, s, folderOf(t, s, "work", "INBOX"), message(1, 0, "a"))[0]
	lists := folderOf(t, s, "home", "Lists")
	other := add(t, s, lists, message(1, 0, "b"))[0]
	want := map[MessageID][2]string{id: {"work", "INBOX"}, other: {"home", "Lists"}}
	for name, read := range map[string]func() ([]Summary, error){
		"search": func() ([]Summary, error) { return s.Search(ctx, "body", Filter{}, 0, 10) },
		"from":   func() ([]Summary, error) { return s.From(ctx, "ada@example.org", Filter{}, nil, 10) },
	} {
		got, err := read()
		if err != nil || len(got) != len(want) {
			t.Fatalf("%s: %+v, %v", name, got, err)
		}
		for _, m := range got {
			if at := [2]string{m.AccountName, m.FolderName}; at != want[m.ID] {
				t.Errorf("%s: message %d is in %q, want %q", name, m.ID, at, want[m.ID])
			}
		}
	}
	if m, err := s.Message(ctx, other); err != nil || m.AccountName != "home" || m.FolderName != "Lists" || m.Folder != lists.ID {
		t.Errorf("the message is %+v, %v", m, err)
	}
}

func TestFromListsASendersNewestFirstUpToTheLimitAndPagesOn(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	f := folderOf(t, s, "work", "INBOX")
	grace := envelope.Address{Name: "Grace Hopper", Addr: "grace@navy.example"}
	var msgs []NewMessage
	for _, uid := range []UID{4, 9, 1, 7, 3, 8, 2} {
		m := written(uid, "", grace)
		if uid == 7 {
			m.Envelope.From.Addr = "Grace@Navy.Example"
		}
		msgs = append(msgs, m)
	}
	other := written(5, "", envelope.Address{Addr: "alan@example.net"}, grace)
	other.Envelope.Subject, other.Text = "grace@navy.example", "write to grace@navy.example or ada@lovelace.example"
	msgs = append(msgs, other)
	add(t, s, f, msgs...)
	uids := func(list []Summary) []int64 {
		out := make([]int64, len(list))
		for i, m := range list {
			out[i] = m.Date.Sub(epoch).Milliseconds() / time.Minute.Milliseconds()
		}
		return out
	}
	first, err := s.From(ctx, " GRACE@navy.example ", Filter{}, nil, 5)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := uids(first), []int64{9, 8, 7, 4, 3}; !slices.Equal(got, want) {
		t.Fatalf("the first page from grace is %v, want %v", got, want)
	}
	rest, err := s.From(ctx, "grace@navy.example", Filter{}, &Cursor{Date: first[4].Date, ID: first[4].ID}, 5)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := uids(rest), []int64{2, 1}; !slices.Equal(got, want) {
		t.Fatalf("the page after it is %v, want %v", got, want)
	}
	for _, addr := range []string{"ada@lovelace.example", "alan@navy.example", "nobody@example.org"} {
		if got, err := s.From(ctx, addr, Filter{}, nil, 5); err != nil || len(got) != 0 {
			t.Errorf("from %q: %v (%v), want nothing", addr, uids(got), err)
		}
	}
	if got, err := s.From(ctx, "alan@example.net", Filter{}, nil, 5); err != nil || !slices.Equal(uids(got), []int64{5}) {
		t.Errorf("from alan: %v (%v), want the one he sent", uids(got), err)
	}
	for _, addr := range []string{"", "  ", "grace"} {
		if _, err := s.From(ctx, addr, Filter{}, nil, 5); err == nil {
			t.Errorf("from %q was served", addr)
		}
	}
	if _, err := s.From(ctx, "grace@navy.example", Filter{}, nil, MaxPage+1); err == nil {
		t.Error("a page past the most was served")
	}
}

func TestResetFolderEmptiesItAndRecordsTheNewState(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	f := folderOf(t, s, "work", "INBOX")
	var msgs []NewMessage
	for uid := UID(1); uid <= writeBatch+10; uid++ {
		msgs = append(msgs, message(uid, 0, ""))
	}
	add(t, s, f, msgs...)
	other := folderOf(t, s, "work", "Archive")
	add(t, s, other, message(1, 0, ""))
	st := FolderState{UIDValidity: 9, UIDNext: 4, HighestModSeq: 0}
	if err := s.ResetFolder(ctx, f.ID, st); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.UIDBounds(ctx, f.ID); err != nil || ok {
		t.Fatalf("the reset folder still holds messages: %v %v", ok, err)
	}
	got, err := s.Folder(ctx, f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != st || got.Unread != 0 {
		t.Fatalf("reset folder %+v", got)
	}
	if span, ok, err := s.UIDBounds(ctx, other.ID); err != nil || !ok || span != (UIDSpan{Low: 1, High: 1}) {
		t.Fatalf("resetting one folder touched another: %+v %v %v", span, ok, err)
	}
}

func TestAUIDSpanHoldsItsEndsAndNothingPast(t *testing.T) {
	span := UIDSpan{Low: 3, High: 5}
	for uid, want := range map[UID]bool{2: false, 3: true, 4: true, 5: true, 6: false} {
		if span.Holds(uid) != want {
			t.Errorf("%+v holds %d: %v, want %v", span, uid, !want, want)
		}
	}
}

func TestLocateNamesTheFolderOfEachMessageAndRefusesUnknownOnes(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	f := folderOf(t, s, "work", "INBOX")
	ids := add(t, s, f, message(5, FlagSeen, ""), message(6, 0, ""))
	got, err := s.Locate(ctx, []MessageID{ids[1], ids[0], ids[1]})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].UID != 5 || got[1].UID != 6 || got[0].Name != "INBOX" || !got[0].Flags.Seen() {
		t.Fatalf("locations %+v", got)
	}
	if _, err := s.Locate(ctx, []MessageID{ids[0], 999}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("locating an unknown message: %v", err)
	}
	if _, err := s.Message(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("reading an unknown message: %v", err)
	}
}

func TestDropAccountRemovesEverythingOfItAlone(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	work := folderOf(t, s, "work", "INBOX")
	home := folderOf(t, s, "home", "INBOX")
	add(t, s, work, message(1, 0, "x"))
	kept := add(t, s, home, message(1, 0, "y"))
	if err := s.DropAccount(ctx, "work"); err != nil {
		t.Fatal(err)
	}
	if err := s.DropAccount(ctx, "never"); err != nil {
		t.Fatalf("dropping an unknown account: %v", err)
	}
	accounts, err := s.Accounts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(accounts) != 1 || accounts[0].Name != "home" {
		t.Fatalf("accounts %+v", accounts)
	}
	if _, err := s.Message(ctx, kept[0]); err != nil {
		t.Fatalf("dropping one account lost another's message: %v", err)
	}
}

func TestReopeningKeepsTheDataAndANewerSchemaIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mail.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	a, err := s.EnsureAccount(ctx, "work")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.EnsureAccount(ctx, "work")
	if err != nil || again != a {
		t.Fatalf("reopened account %d (%v), want %d", again, err, a)
	}
	if _, err := s.db.Write.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, len(migrations)+1)); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if s, err := Open(path); err == nil {
		_ = s.Close()
		t.Fatal("a schema newer than this lys-mail knows was opened")
	}
}

const planMessages = 120_000

func seed(t *testing.T, s *Store, f Folder) {
	t.Helper()
	if _, err := s.db.Write.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 4)
		INSERT INTO accounts (name) SELECT 'other ' || i FROM n`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Write.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 25000)
		INSERT INTO threads (id, account) SELECT i, CASE WHEN i <= 5000 THEN ? ELSE 1 + i % 5 END FROM n`, f.Account); err != nil {
		t.Fatal(err)
	}
	const tid = 1
	if _, err := s.db.Write.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 300)
		INSERT INTO folders (account, name, role) SELECT ?, 'folder ' || i, '' FROM n`, f.Account); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Write.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		INSERT INTO messages (folder, uid, thread, message_id, in_reply_to, date, sender_name, sender_addr, subject,
			recipients, snippet, size, flags)
		SELECT ?, i, ? + (i % 5000), 'id' || i, '', 1700000000 + i * 60, 'Sender ' || (i % 977), 's' || (i % 977) || '@x',
			'Subject ' || i, '{}', '', 1000, CASE WHEN i % 20 = 0 THEN 0 ELSE 1 END FROM n`, planMessages, f.ID, tid); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Write.Exec(`INSERT INTO message_text (rowid, sender, subject, body)
		SELECT id, sender_name, subject, 'body of ' || uid FROM messages`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Write.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		INSERT INTO thread_refs (account, message_id, thread) SELECT ?, 'id' || i, ? FROM n`, planMessages, f.Account, tid); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 20000)
			INSERT INTO addresses (id, addr, name, sent, received, told) SELECT i, 's' || i || '@x', 'Sender ' || i, i % 7, i % 31, i % 100 != 0 FROM n`,
		`INSERT INTO address_uses (address, message, account, use) SELECT a.id, 'id' || a.id, 1, 1 FROM addresses a`,
	} {
		if _, err := s.db.Write.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

type planCase struct {
	name, query string
	args        []any
	want        []string
}

func TestEveryQueryUsesItsIndexAtMailboxSize(t *testing.T) {
	if testbuild.Race {
		t.Skip("seeding the mailbox runs SQLite under the race detector for minutes, and the plans share no memory between goroutines; the test gate checks them")
	}
	path := filepath.Join(t.TempDir(), "mail.db")
	seeding, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	seed(t, seeding, folderOf(t, seeding, "work", "INBOX"))
	if err := seeding.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	var count int
	if err := s.db.Read.QueryRow(`SELECT count(*) FROM messages`).Scan(&count); err != nil || count != planMessages {
		t.Fatalf("seeded %d messages (%v)", count, err)
	}
	refs := `["id1","id2"]`
	cases := []planCase{
		{"account add", accountAddSQL, []any{"x"}, nil},
		{"account by name", accountByNameSQL, []any{"x"}, []string{"SEARCH accounts USING COVERING INDEX accounts_by_name (name=?)"}},
		{"accounts", accountsSQL, nil, []string{"SCAN accounts USING COVERING INDEX accounts_by_name"}},
		{"account drop", accountDropSQL, []any{1}, []string{"SEARCH accounts USING INTEGER PRIMARY KEY (rowid=?)"}},
		{"folders upsert", foldersUpsertSQL, []any{1, `[{"Name":"x","Role":"","Delim":"/"}]`}, []string{"SCAN json_each"}},
		{"folders", foldersSQL, []any{1}, []string{"SEARCH folders USING INDEX folders_by_name (account=?)"}},
		{"folder by name", folderByNameSQL, []any{1, "INBOX"}, []string{"SEARCH folders USING INDEX folders_by_name (account=? AND name=?)"}},
		{"folders listed", foldersListedSQL, []any{1}, []string{"SEARCH folders USING COVERING INDEX folders_by_name (account=?)"}},
		{"folder by id", folderByIDSQL, []any{1}, []string{"SEARCH folders USING INTEGER PRIMARY KEY (rowid=?)"}},
		{"folder state", folderStateSQL, []any{1, 1, 1, 1}, []string{"SEARCH folders USING INTEGER PRIMARY KEY (rowid=?)"}},
		{"folder drop", folderDropSQL, []any{1}, []string{"SEARCH folders USING INTEGER PRIMARY KEY (rowid=?)"}},
		{"folder messages", folderMessagesSQL, []any{1, writeBatch}, []string{"SEARCH messages USING INTEGER PRIMARY KEY (rowid=?)", "SEARCH messages USING COVERING INDEX messages_by_uid (folder=?)"}},
		{"thread refs", threadRefsSQL, []any{1, refs}, []string{"SEARCH thread_refs USING PRIMARY KEY (account=? AND message_id=?)"}},
		{"thread new", threadNewSQL, []any{1}, nil},
		{"thread messages", threadMessagesSQL, []any{1, 2}, []string{"SEARCH messages USING COVERING INDEX messages_by_thread (thread=?)"}},
		{"thread merge refs", threadMergeRefSQL, []any{1, 2}, []string{"SEARCH thread_refs USING COVERING INDEX thread_refs_by_thread (thread=?)"}},
		{"thread drop", threadDropSQL, []any{1}, []string{"SEARCH threads USING INTEGER PRIMARY KEY (rowid=?)"}},
		{"thread refs add", threadRefsAddSQL, []any{1, 1, refs}, nil},
		{"ids by uid", idsByUIDSQL, []any{1, `[5,6]`}, []string{"SEARCH messages USING COVERING INDEX messages_flags (folder=? AND uid=?)"}},
		{"flags change", flagsChangeSQL, []any{1, 1, `[1,2]`}, []string{"SEARCH messages USING INTEGER PRIMARY KEY (rowid=?)"}},
		{"flags pushed", flagsPushedSQL, []any{`[{"ID":1,"Flags":1,"Changed":1}]`}, []string{"SCAN p VIRTUAL TABLE INDEX", "SEARCH messages USING INTEGER PRIMARY KEY (rowid=?)"}},
		{"pending", pendingSQL, []any{1}, []string{"SEARCH f USING COVERING INDEX folders_by_name (account=?)", "SEARCH m USING INDEX messages_pending (folder=?)"}},
		{"messages drop", messagesDropSQL, []any{1, `[5,6]`}, []string{"SEARCH messages USING COVERING INDEX messages_flags (folder=? AND uid=?)"}},
		{"flags set", flagsSetSQL, []any{1, `[{"UID":5,"Flags":1}]`}, []string{"SCAN u VIRTUAL TABLE INDEX", "SEARCH m USING COVERING INDEX messages_by_uid (folder=? AND uid=?)", "SEARCH messages USING INTEGER PRIMARY KEY (rowid=?)"}},
		{"uids within", uidsWithinSQL, []any{1, `[{"Low":5,"High":6}]`}, []string{"SCAN s VIRTUAL TABLE INDEX", "SEARCH m USING COVERING INDEX messages_by_uid (folder=? AND uid>? AND uid<?)"}},
		{"lowest uid", uidMinSQL, []any{1}, []string{"SEARCH messages USING COVERING INDEX messages_by_uid (folder=?)"}},
		{"highest uid", uidMaxSQL, []any{1}, []string{"SEARCH messages USING COVERING INDEX messages_by_uid (folder=?)"}},
		{"thread", threadSQL, []any{1, 50}, []string{"SEARCH m USING INDEX messages_by_thread (thread=?)", "SEARCH a USING INTEGER PRIMARY KEY (rowid=?)"}},
		{"message", messageSQL, []any{1}, []string{"SEARCH m USING INTEGER PRIMARY KEY (rowid=?)", "SEARCH f USING INTEGER PRIMARY KEY (rowid=?)"}},
		{"locations", locationsSQL, []any{`[1,2]`}, []string{"SEARCH m USING INTEGER PRIMARY KEY (rowid=?)", "SEARCH f USING INTEGER PRIMARY KEY (rowid=?)"}},
		{"by message id", byMessageIDSQL, []any{"id7"}, []string{"SEARCH messages USING COVERING INDEX messages_by_message_id (message_id=?)"}},
		{"copies", copiesSQL, []any{"id7", 1, MaxCopies}, []string{"SEARCH m USING INDEX messages_by_message_id (message_id=?)", "SEARCH f USING INTEGER PRIMARY KEY (rowid=?)"}},
		{"address upsert", addressUpsertSQL, []any{`[{"addr":"s1@x","name":"S"}]`}, nil},
		{"address use", addressUseSQL, []any{`[{"addr":"s1@x","Message":"id1","Account":1,"Use":1}]`}, []string{"SCAN u VIRTUAL TABLE INDEX", "SEARCH a USING COVERING INDEX addresses_by_addr (addr=?)"}},
		{"addresses untold", untoldSQL, []any{100}, []string{"SCAN addresses USING INDEX addresses_untold"}},
		{"addresses told", toldSQL, []any{`[{"ID":1,"name":"S","Sent":1,"Received":1}]`}, []string{"SCAN m VIRTUAL TABLE INDEX", "SEARCH addresses USING INTEGER PRIMARY KEY (rowid=?)"}},
		{"address fill page", fillPageSQL, []any{0, fillPage}, []string{"SEARCH m USING INTEGER PRIMARY KEY (rowid>?)", "SEARCH f USING INTEGER PRIMARY KEY (rowid=?)"}},
		{"snippet page", snippetPageSQL, []any{0, fillPage}, []string{"SEARCH messages USING INTEGER PRIMARY KEY (rowid>?)"}},
		{"snippet set", snippetSetSQL, []any{`[{"ID":1,"Snippet":"x"}]`}, []string{"SCAN u VIRTUAL TABLE INDEX", "SEARCH messages USING INTEGER PRIMARY KEY (rowid=?)"}},
		{"address uses trigger", `UPDATE addresses SET sent = sent + 1 WHERE id = 1`, nil, []string{"SEARCH addresses USING INTEGER PRIMARY KEY (rowid=?)"}},
		{"address left trigger", `SELECT 1 FROM address_uses WHERE address = 1`, nil, []string{"SEARCH address_uses USING PRIMARY KEY (address=?)"}},
		{"address uses by account", `DELETE FROM address_uses WHERE account = 1`, nil, []string{"SEARCH address_uses USING INDEX address_uses_by_account (account=?)"}},
		{"unread trigger", `UPDATE folders SET unread = unread + 1 WHERE id = 1`, nil, []string{"SEARCH folders USING INTEGER PRIMARY KEY (rowid=?)"}},
		{"text trigger", `DELETE FROM message_text WHERE rowid = 1`, nil, []string{"SCAN message_text VIRTUAL TABLE INDEX"}},
	}
	day, cursor := time.Unix(1700000000, 0), &Cursor{Date: time.Unix(1700000000, 0), ID: 5}
	byDate := "SEARCH m USING INDEX messages_by_date (folder=?)"
	for _, l := range []struct {
		name  string
		f     Filter
		after *Cursor
		index string
	}{
		{"page", Filter{}, nil, byDate},
		{"page after", Filter{}, cursor, "SEARCH m USING INDEX messages_by_date (folder=? AND date<?)"},
		{"page unread", Filter{Read: mailapi.ReadUnread}, nil, "SEARCH m USING INDEX messages_unread (folder=?)"},
		{"page unread after", Filter{Read: mailapi.ReadUnread}, cursor, "SEARCH m USING INDEX messages_unread (folder=? AND date<?)"},
		{"page read", Filter{Read: mailapi.ReadSeen}, nil, byDate},
		{"page flagged", Filter{Flagged: true}, nil, "SEARCH m USING INDEX messages_flagged (folder=?)"},
		{"page with attachments", Filter{Attachments: true}, cursor, "SEARCH m USING INDEX messages_attached (folder=? AND date<?)"},
		{"page since", Filter{Since: day}, nil, "SEARCH m USING INDEX messages_by_date (folder=? AND date>?)"},
		{"page before", Filter{Before: day}, nil, "SEARCH m USING INDEX messages_by_date (folder=? AND date<?)"},
		{"page unread flagged today", Filter{Read: mailapi.ReadUnread, Flagged: true, Since: day}, cursor, "SEARCH m USING INDEX messages_"},
	} {
		q, args := listQuery(pageSQL, []any{1}, l.f, l.after, newestOrder, 50)
		cases = append(cases, planCase{l.name, q, args, []string{l.index, "SEARCH a USING INTEGER PRIMARY KEY (rowid=?)"}})
	}
	q, args := listQuery(searchSQL, []any{`"subject"`, int64(1 << 62)}, Filter{Read: mailapi.ReadUnread}, nil, searchOrder, 50)
	cases = append(cases, planCase{"search unread", q, args, []string{"SCAN message_text VIRTUAL TABLE INDEX", "SEARCH m USING INTEGER PRIMARY KEY (rowid=?)"}})
	for _, after := range []*Cursor{nil, cursor} {
		q, args := listQuery(fromSQL, []any{"s7@x"}, Filter{Flagged: true}, after, newestOrder, 50)
		cases = append(cases, planCase{"from flagged", q, args, []string{"SEARCH m USING INDEX messages_by_sender (sender_addr=?", "SEARCH a USING INTEGER PRIMARY KEY (rowid=?)"}})
	}
	for _, tc := range cases {
		plan := sqlitedbtest.Plan(t, s.db.Write, tc.query, tc.args...)
		t.Logf("%s:\n%s", tc.name, plan)
		for _, want := range tc.want {
			if !strings.Contains(plan, want) {
				t.Errorf("%s plan lacks %q:\n%s", tc.name, want, plan)
			}
		}
		if strings.Contains(plan, "TEMP B-TREE") {
			t.Errorf("%s plan sorts:\n%s", tc.name, plan)
		}
		for line := range strings.SplitSeq(plan, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "SCAN ") && !strings.Contains(line, "INDEX") && !strings.HasPrefix(line, "SCAN json_each") {
				t.Errorf("%s plan scans a table:\n%s", tc.name, plan)
			}
		}
	}
}

func TestARemovedMessagesIDIsNeverGivenAgain(t *testing.T) {
	s := openStore(t)
	f := folderOf(t, s, "work", "INBOX")
	first := add(t, s, f, message(1, 0, "a"), message(2, 0, "b"))
	if err := s.ResetFolder(context.Background(), f.ID, FolderState{UIDValidity: 2}); err != nil {
		t.Fatal(err)
	}
	again := add(t, s, f, message(1, 0, "c"))
	if slices.Contains(first, again[0]) {
		t.Fatalf("id %d was given again after %v were removed", again[0], first)
	}
}

func TestUIDsWithinListsTheStoredMessagesOfTheSpansAlone(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	f := folderOf(t, s, "work", "INBOX")
	other := folderOf(t, s, "work", "Archive")
	add(t, s, f, message(9, 0, ""), message(3, 0, ""), message(4, 0, ""), message(12, 0, ""))
	add(t, s, other, message(5, 0, ""), message(10, 0, ""))
	for _, tc := range []struct {
		spans []UIDSpan
		want  []UID
	}{
		{nil, nil},
		{[]UIDSpan{{Low: 1, High: 2}, {Low: 5, High: 8}, {Low: 13, High: 1<<32 - 1}}, nil},
		{[]UIDSpan{{Low: 4, High: 4}, {Low: 9, High: 11}}, []UID{4, 9}},
		{[]UIDSpan{{Low: 1, High: 1<<32 - 1}}, []UID{3, 4, 9, 12}},
	} {
		if got, err := s.UIDsWithin(ctx, f.ID, tc.spans); err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("within %+v: %v %v, want %v", tc.spans, got, err, tc.want)
		}
	}
}

func TestSetFlagsTakesTheLastOfAMessagesFlagsAndTouchesNoOther(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	f := folderOf(t, s, "work", "INBOX")
	other := folderOf(t, s, "work", "Archive")
	ids := add(t, s, f, message(1, 0, "a"), message(2, FlagSeen, "b"), message(3, FlagAnswered, "c"))
	ids = append(ids, add(t, s, other, message(1, 0, "d"))...)
	if err := s.SetFlags(ctx, f.ID, []FlagUpdate{{UID: 2, Flags: FlagFlagged}, {UID: 1, Flags: FlagSeen}, {UID: 2, Flags: FlagDraft}, {UID: 99, Flags: FlagSeen}}); err != nil {
		t.Fatal(err)
	}
	for i, want := range []Flags{FlagSeen, FlagDraft, FlagAnswered, 0} {
		if m, err := s.Message(ctx, ids[i]); err != nil || m.Flags != want {
			t.Errorf("message %d has the flags %b (%v), want %b", ids[i], m.Flags, err, want)
		}
	}
	if err := s.SetFlags(ctx, f.ID, nil); err != nil {
		t.Fatal(err)
	}
}

func TestCopiesAreTheAccountsMessagesOfOneMessageID(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	inbox := folderOf(t, s, "work", "INBOX")
	archive := folderOf(t, s, "work", "Archive")
	other := folderOf(t, s, "home", "INBOX")
	want := append(add(t, s, inbox, message(1, FlagSeen, "a@x"), message(2, 0, "b@x")), add(t, s, archive, message(7, 0, "a@x"))...)
	add(t, s, other, message(1, 0, "a@x"))
	got, err := s.Copies(ctx, inbox.Account, "a@x")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != want[0] || got[1].ID != want[2] || got[0].Name != "INBOX" || got[1].Name != "Archive" || got[1].UID != 7 || got[0].Flags != FlagSeen {
		t.Fatalf("copies %+v", got)
	}
	if got, err := s.Copies(ctx, inbox.Account, "nobody@x"); err != nil || len(got) != 0 {
		t.Fatalf("the copies of an unknown message: %+v %v", got, err)
	}
}

func TestFoldersAreListedOnceTheAccountStoresOneAndNotBefore(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	fresh, err := s.EnsureAccount(ctx, "fresh")
	if err != nil {
		t.Fatal(err)
	}
	if listed, err := s.FoldersListed(ctx, fresh); err != nil || listed {
		t.Fatalf("an account with no folder yet is listed %t (%v)", listed, err)
	}
	f := folderOf(t, s, "work", "INBOX")
	if listed, err := s.FoldersListed(ctx, f.Account); err != nil || !listed {
		t.Fatalf("an account with its inbox is listed %t (%v)", listed, err)
	}
	if listed, err := s.FoldersListed(ctx, fresh); err != nil || listed {
		t.Fatalf("another account's folder lists this one: %t (%v)", listed, err)
	}
}

func TestFoldersKeepTheirIDsAndWhatTheyWereLastListedWith(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	a, err := s.EnsureAccount(ctx, "work")
	if err != nil {
		t.Fatal(err)
	}
	other := folderOf(t, s, "home", "Entwürfe")
	ids := map[string]FolderID{}
	for _, listed := range [][]Mailbox{
		{{Name: "Calendar/Birthdays", Delim: "/"}, {Name: "Entwürfe", Role: mailapi.RoleDrafts, Delim: "/"}},
		{{Name: `a "quoted" \ name`, Delim: "."}, {Name: "Entwürfe", Delim: "."}, {Name: "Calendar/Birthdays"}},
		{{Name: "Entwürfe", Role: mailapi.RoleArchive}},
		nil,
	} {
		if err := s.UpsertFolders(ctx, a, listed); err != nil {
			t.Fatal(err)
		}
		for _, m := range listed {
			f, err := s.FolderByName(ctx, a, m.Name)
			if err != nil || f.Role != m.Role || f.Delim != m.Delim {
				t.Fatalf("listed as %+v, stored %+v (%v)", m, f, err)
			}
			if id, known := ids[m.Name]; known && id != f.ID {
				t.Errorf("folder %q was %d and is %d once listed again", m.Name, id, f.ID)
			}
			ids[m.Name] = f.ID
		}
	}
	if folders, err := s.Folders(ctx, a); err != nil || len(folders) != len(ids) {
		t.Errorf("folders %+v (%v), want the %d listed", folders, err, len(ids))
	}
	if f, err := s.Folder(ctx, other.ID); err != nil || f != other {
		t.Errorf("another account's folder of the same name is %+v (%v), was %+v", f, err, other)
	}
}

func TestAListingThatCannotBeStoredLeavesTheFoldersAsTheyWere(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	inbox := folderOf(t, s, "work", "INBOX")
	if _, err := s.db.Write.ExecContext(ctx, `CREATE TRIGGER refuse BEFORE INSERT ON folders WHEN new.name = 'Refused' BEGIN SELECT RAISE(ABORT, 'refused'); END`); err != nil {
		t.Fatal(err)
	}
	listed := []Mailbox{{Name: inbox.Name, Role: inbox.Role, Delim: "/"}, {Name: "Lists", Delim: "/"}, {Name: "Refused", Delim: "/"}}
	if err := s.UpsertFolders(ctx, inbox.Account, listed); err == nil {
		t.Fatal("a folder that cannot be stored was no error")
	}
	if folders, err := s.Folders(ctx, inbox.Account); err != nil || !slices.Equal(folders, []Folder{inbox}) {
		t.Errorf("after the refused listing the folders are %+v (%v), want %+v alone", folders, err, inbox)
	}
}

func folderWithRole(t *testing.T, s *Store, account, name string, role mailapi.Role) Folder {
	t.Helper()
	ctx := context.Background()
	a, err := s.EnsureAccount(ctx, account)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertFolders(ctx, a, []Mailbox{{Name: name, Role: role}}); err != nil {
		t.Fatal(err)
	}
	f, err := s.FolderByName(ctx, a, name)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// met are the addresses that nobody was told of, the most written to first.
func met(t *testing.T, s *Store) []Met {
	t.Helper()
	got, err := s.Untold(t.Context(), 100)
	if err != nil {
		t.Fatal(err)
	}
	slices.SortStableFunc(got, func(a, b Met) int { return cmp.Or(cmp.Compare(b.Sent, a.Sent), cmp.Compare(b.Received, a.Received)) })
	return got
}

func counted(list []Met) string {
	out := make([]string, len(list))
	for i, m := range list {
		out[i] = fmt.Sprintf("%s<%s>%d/%d", m.Name, m.Addr, m.Sent, m.Received)
	}
	return strings.Join(out, " ")
}

func written(uid UID, id string, from envelope.Address, to ...envelope.Address) NewMessage {
	m := message(uid, 0, id)
	m.Envelope.From = from
	m.Envelope.Recipients.To = to
	return m
}

func TestAddressesAreCountedAndToldOfOnce(t *testing.T) {
	s := openStore(t)
	inbox := folderWithRole(t, s, "work", "INBOX", mailapi.RoleInbox)
	sent := folderWithRole(t, s, "work", "Sent", mailapi.RoleSent)
	junk := folderWithRole(t, s, "work", "Junk", mailapi.RoleJunk)
	me := envelope.Address{Name: "Me", Addr: "me@example.org"}
	grace := envelope.Address{Name: "Grace Hopper", Addr: "Grace@Navy.example"}
	gary := envelope.Address{Name: "Gary", Addr: "gary@example.org"}
	add(t, s, inbox, written(1, "a", gary, me), written(2, "b", gary, me), written(3, "c", envelope.Address{Addr: "grace@navy.example"}, me))
	select {
	case <-s.Meets():
	default:
		t.Error("nobody hears of new addresses")
	}
	add(t, s, sent, written(1, "d", me, grace))
	add(t, s, junk, written(1, "e", envelope.Address{Name: "Gambler", Addr: "gamble@spam.example"}, me))
	first := met(t, s)
	if got, want := counted(first), "Grace Hopper<grace@navy.example>1/1 Gary<gary@example.org>0/2 Me<me@example.org>0/0"; got != want {
		t.Fatalf("met: %s, want %s", got, want)
	}
	add(t, s, inbox, written(4, "f", gary, me))
	if err := s.Told(t.Context(), first); err != nil {
		t.Fatal(err)
	}
	if got, want := counted(met(t, s)), "Gary<gary@example.org>0/3"; got != want {
		t.Errorf("one that changed while it was told: %q, want %q", got, want)
	}
	if err := s.Told(t.Context(), met(t, s)); err != nil {
		t.Fatal(err)
	}
	add(t, s, sent, written(2, "d", me, grace))
	if got := met(t, s); len(got) != 0 {
		t.Errorf("a message seen again: %s", counted(got))
	}
}

func TestAMessageSeenTwiceCountsOnce(t *testing.T) {
	s := openStore(t)
	inbox := folderWithRole(t, s, "work", "INBOX", mailapi.RoleInbox)
	archive := folderWithRole(t, s, "work", "Archive", mailapi.RoleArchive)
	ada := envelope.Address{Name: "Ada", Addr: "ada@example.org"}
	bob := envelope.Address{Name: "Bob", Addr: "bob@example.org"}
	add(t, s, inbox, written(1, "a", ada), written(2, "b", bob), written(3, "c", bob))
	add(t, s, archive, written(1, "a", ada), written(2, "a2", ada))
	if got, want := counted(met(t, s)), "Ada<ada@example.org>0/2 Bob<bob@example.org>0/2"; got != want {
		t.Fatalf("met: %s, want %s", got, want)
	}
}

func TestDroppingAnAccountForgetsTheAddressesOnlyItSaw(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	work := folderWithRole(t, s, "work", "INBOX", mailapi.RoleInbox)
	home := folderWithRole(t, s, "home", "INBOX", mailapi.RoleInbox)
	add(t, s, work, written(1, "a", envelope.Address{Addr: "boss@work.example"}), written(2, "b", envelope.Address{Addr: "friend@home.example"}))
	add(t, s, home, written(1, "c", envelope.Address{Addr: "friend@home.example"}))
	if err := s.DropAccount(ctx, "work"); err != nil {
		t.Fatal(err)
	}
	if got, want := counted(met(t, s)), "<friend@home.example>0/1"; got != want {
		t.Fatalf("after dropping work: %s, want %s", got, want)
	}
}

func TestOpeningAnOlderStoreRecordsItsAddresses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mail.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	sent := folderWithRole(t, s, "work", "Sent", mailapi.RoleSent)
	add(t, s, sent, written(1, "a", envelope.Address{Addr: "me@example.org"}, envelope.Address{Name: "Ada Lovelace", Addr: "ada@example.org"}))
	addresses := slices.IndexFunc(migrations, func(m sqlitedb.Migration) bool { return strings.Contains(m.Schema, "CREATE TABLE addresses") })
	for _, q := range []string{`DROP TABLE message_text_vocabulary`, `DROP INDEX messages_flagged`, `DROP INDEX messages_attached`, `ALTER TABLE messages DROP COLUMN flagged`, `DROP TABLE address_uses`, `DROP TABLE addresses`, `ALTER TABLE messages DROP COLUMN attachments`, `DROP INDEX messages_by_sender`, `DROP INDEX messages_pending`, `ALTER TABLE messages DROP COLUMN pending`, fmt.Sprintf(`PRAGMA user_version = %d`, addresses)} {
		if _, err := s.db.Write.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if got, want := counted(met(t, s)), "Ada Lovelace<ada@example.org>1/0"; got != want {
		t.Fatalf("after migrating: %s, want %s", got, want)
	}
}

// beforeTold takes a store back to what the contacts taking over its addresses
// found.
const beforeTold = `DROP TABLE message_text_vocabulary;
	DROP TRIGGER addresses_change;
	DROP INDEX addresses_untold;
	ALTER TABLE addresses DROP COLUMN told;
	CREATE TABLE address_keys (address INTEGER) STRICT;
	CREATE INDEX addresses_by_rank ON addresses (sent);
	CREATE TRIGGER addresses_rank AFTER UPDATE OF sent ON addresses BEGIN SELECT 1; END;`

func TestAnOlderStoresSnippetsLoseWhatNobodySees(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mail.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	f := folderOf(t, s, "work", "INBOX")
	filled := message(1, 0, "")
	filled.Snippet = "Short preview" + strings.Repeat("\u00a0\u200c", 80)
	msgs := []NewMessage{filled}
	for uid := range UID(fillPage) {
		msgs = append(msgs, message(uid+2, 0, ""))
	}
	last := message(fillPage+2, 0, "")
	last.Snippet = "\u200bHello"
	add(t, s, f, append(msgs, last)...)
	if _, err := s.db.Write.Exec(beforeTold + fmt.Sprintf(`PRAGMA user_version = %d`, slices.IndexFunc(migrations, func(m sqlitedb.Migration) bool { return m.Schema == "" }))); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	got := map[string]int{}
	rows, err := s.db.Read.Query(`SELECT snippet, count(*) FROM messages GROUP BY snippet`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var text string
		var n int
		if err := rows.Scan(&text, &n); err != nil {
			t.Fatal(err)
		}
		got[text] = n
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if want := map[string]int{"Short preview": 1, "Hello": 1, "snippet": fillPage}; !maps.Equal(got, want) {
		t.Errorf("the snippets are %v, want %v", got, want)
	}
}

func TestAnOlderStoreForgetsItsModSeqsOnceAndNothingElse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mail.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	f := folderOf(t, s, "work", "INBOX")
	add(t, s, f, message(1, 0, ""))
	known := FolderState{UIDValidity: 9, UIDNext: 4, HighestModSeq: 70}
	const before = 8
	for _, tc := range []struct {
		version int
		undone  string
		want    uint64
	}{{before, beforeTold, 0}, {len(migrations), "", known.HighestModSeq}} {
		if err := s.SetFolderState(ctx, f.ID, known); err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Write.Exec(tc.undone + fmt.Sprintf(`PRAGMA user_version = %d`, tc.version)); err != nil {
			t.Fatal(err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		if s, err = Open(path); err != nil {
			t.Fatal(err)
		}
		got, err := s.Folder(ctx, f.ID)
		if err != nil {
			t.Fatal(err)
		}
		want := known
		want.HighestModSeq = tc.want
		if got.State != want || got.Unread != 1 {
			t.Errorf("a store of version %d opens with %+v, want %+v and 1 unread", tc.version, got, want)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestByMessageIDFindsTheFirstCopyOfAMessageAndNoOther(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	inbox := folderOf(t, s, "work", "INBOX")
	archive := folderOf(t, s, "work", "Archive")
	first := add(t, s, inbox, message(1, 0, "a@x"), message(2, 0, "b@x"))
	add(t, s, archive, message(1, 0, "a@x"))
	if got, err := s.ByMessageID(ctx, "a@x"); err != nil || got != first[0] {
		t.Fatalf("a@x: %d %v, want %d", got, err, first[0])
	}
	if _, err := s.ByMessageID(ctx, "c@x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown Message-ID: %v", err)
	}
}

func TestASummarySaysWhetherItsMessageCarriesAttachments(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	inbox := folderOf(t, s, "work", "INBOX")
	with := message(1, 0, "with@x")
	with.Attachments = true
	ids := add(t, s, inbox, with, message(2, 0, "without@x"))
	want := map[MessageID]bool{ids[0]: true, ids[1]: false}
	page, err := s.Page(ctx, inbox.ID, Filter{}, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	found, err := s.Search(ctx, "body", Filter{}, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	for what, list := range map[string][]Summary{"a page": page, "a search": found} {
		if len(list) != len(want) {
			t.Fatalf("%s lists %d messages, want %d", what, len(list), len(want))
		}
		for _, m := range list {
			if m.Attachments != want[m.ID] {
				t.Errorf("%s says message %d carries attachments: %v, want %v", what, m.ID, m.Attachments, want[m.ID])
			}
		}
	}
	for id, w := range want {
		m, err := s.Message(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if m.Attachments != w {
			t.Errorf("message %d carries attachments: %v, want %v", id, m.Attachments, w)
		}
	}
}

func pendingOf(t *testing.T, s *Store, account AccountID) map[MessageID]Pending {
	t.Helper()
	list, err := s.Pending(context.Background(), account)
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[MessageID]Pending, len(list))
	for _, p := range list {
		out[p.ID] = p
	}
	return out
}

func TestAFlagChangedHereWaitsForTheServerAndOutlivesItsOldFlags(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	f := folderOf(t, s, "work", "INBOX")
	ids := add(t, s, f, message(1, 0, "a"), message(2, FlagFlagged, "b"), message(3, 0, "c"))
	if err := s.ChangeFlags(ctx, ids[:2], FlagSeen, true); err != nil {
		t.Fatal(err)
	}
	if got := unread(t, s, f); got != 1 {
		t.Fatalf("unread %d after reading two of three here", got)
	}
	pending := pendingOf(t, s, f.Account)
	if len(pending) != 2 || pending[ids[0]].Changed != FlagSeen || pending[ids[1]].Flags != FlagSeen|FlagFlagged || pending[ids[1]].Name != "INBOX" {
		t.Fatalf("pending %+v", pending)
	}
	if err := s.SetFlags(ctx, f.ID, []FlagUpdate{{UID: 1, Flags: FlagAnswered}, {UID: 3, Flags: FlagSeen}}); err != nil {
		t.Fatal(err)
	}
	if got := pendingOf(t, s, f.Account)[ids[0]].Flags; got != FlagSeen|FlagAnswered {
		t.Fatalf("the server's old flags undid the change waiting for it: %b", got)
	}
	if got := unread(t, s, f); got != 0 {
		t.Fatalf("unread %d after the server read the third", got)
	}
	sent := pendingOf(t, s, f.Account)
	if err := s.ChangeFlags(ctx, ids[1:2], FlagSeen, false); err != nil {
		t.Fatal(err)
	}
	if err := s.Pushed(ctx, []Pending{sent[ids[0]], sent[ids[1]]}); err != nil {
		t.Fatal(err)
	}
	after := pendingOf(t, s, f.Account)
	if _, ok := after[ids[0]]; ok || len(after) != 1 || after[ids[1]].Flags.Seen() {
		t.Fatalf("after the server took the first change and the second was undone here: %+v", after)
	}
	if err := s.SetFlags(ctx, f.ID, []FlagUpdate{{UID: 1, Flags: 0}}); err != nil {
		t.Fatal(err)
	}
	if got := unread(t, s, f); got != 2 {
		t.Fatalf("unread %d: a pushed change still overrides the server", got)
	}
	other := folderOf(t, s, "home", "INBOX")
	more := add(t, s, other, message(1, 0, "d"))
	if err := s.ChangeFlags(ctx, more, FlagFlagged, true); err != nil {
		t.Fatal(err)
	}
	if got := pendingOf(t, s, f.Account); len(got) != 1 {
		t.Fatalf("another account's change is listed with this one's: %+v", got)
	}
}

func subjects(list []Summary) []string {
	out := make([]string, len(list))
	for i, m := range list {
		out[i] = m.Subject
	}
	return out
}

func TestAFilterListsTheMessagesItHoldsAndNoOthers(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	inbox := folderOf(t, s, "work", "INBOX")
	other := folderOf(t, s, "home", "INBOX")
	attached := message(4, FlagSeen, "d")
	attached.Attachments = true
	add(t, s, inbox, message(1, 0, "a"), message(2, FlagSeen|FlagFlagged, "b"), message(3, FlagFlagged, "c"), attached)
	add(t, s, other, message(5, 0, "e"))
	third := epoch.Add(3 * time.Minute)
	for _, tc := range []struct {
		name  string
		f     Filter
		want  []string
		fifth bool
	}{
		{"nothing", Filter{}, []string{"subject 4", "subject 3", "subject 2", "subject 1"}, true},
		{"unread", Filter{Read: mailapi.ReadUnread}, []string{"subject 3", "subject 1"}, true},
		{"read", Filter{Read: mailapi.ReadSeen}, []string{"subject 4", "subject 2"}, false},
		{"flagged", Filter{Flagged: true}, []string{"subject 3", "subject 2"}, false},
		{"unread and flagged", Filter{Read: mailapi.ReadUnread, Flagged: true}, []string{"subject 3"}, false},
		{"with attachments", Filter{Attachments: true}, []string{"subject 4"}, false},
		{"since the third", Filter{Since: third}, []string{"subject 4", "subject 3"}, true},
		{"before the third", Filter{Before: third}, []string{"subject 2", "subject 1"}, false},
		{"read with attachments before the third", Filter{Read: mailapi.ReadSeen, Attachments: true, Before: third}, nil, false},
	} {
		page, err := s.Page(ctx, inbox.ID, tc.f, nil, 10)
		if err != nil {
			t.Fatal(err)
		}
		if got := subjects(page); !slices.Equal(got, tc.want) {
			t.Errorf("%s: the page lists %q, want %q", tc.name, got, tc.want)
		}
		every := tc.want
		if tc.fifth {
			every = append([]string{"subject 5"}, every...)
		}
		merged, err := s.Merged(ctx, []FolderID{inbox.ID, other.ID}, tc.f, nil, 10)
		if err != nil {
			t.Fatal(err)
		}
		found, err := s.Search(ctx, "body", tc.f, 0, 10)
		if err != nil {
			t.Fatal(err)
		}
		from, err := s.From(ctx, "ada@example.org", tc.f, nil, 10)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(subjects(merged), every) || !slices.Equal(subjects(found), every) || !slices.Equal(subjects(from), every) {
			t.Errorf("%s: every inbox lists %q, the search %q and the sender %q, want %q", tc.name, subjects(merged), subjects(found), subjects(from), every)
		}
	}
	page, err := s.Page(ctx, inbox.ID, Filter{Read: mailapi.ReadUnread}, &Cursor{Date: third}, 10)
	if err != nil || !slices.Equal(subjects(page), []string{"subject 1"}) {
		t.Fatalf("the unread page after the third: %q %v", subjects(page), err)
	}
}

func TestTheMailOf056IsKept(t *testing.T) {
	path := sqlitedbtest.Former(t, "0.5.6")
	for range 2 {
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		accounts, err := s.Accounts(t.Context())
		if err != nil || len(accounts) != 2 {
			t.Fatalf("accounts %+v, %v", accounts, err)
		}
		for _, a := range accounts {
			inbox, err := s.FolderByName(t.Context(), a.ID, "INBOX")
			if err != nil || inbox.Unread != 3 {
				t.Errorf("%s: the inbox %+v, %v", a.Name, inbox, err)
			}
			msgs, err := s.Merged(t.Context(), []FolderID{inbox.ID}, Filter{}, nil, 10)
			if err != nil || len(msgs) != 5 || msgs[0].Subject != "Letter 4" || !msgs[4].Attachments || msgs[2].Flags&FlagFlagged == 0 {
				t.Errorf("%s: messages %+v, %v", a.Name, msgs, err)
			}
			if pending, err := s.Pending(t.Context(), a.ID); err != nil || len(pending) != 3 {
				t.Errorf("%s: changes the server has not heard of: %+v, %v", a.Name, pending, err)
			}
		}
		if got, want := counted(met(t, s)), "Nora Lind<nora@example.org>0/10"; !strings.Contains(got, want) {
			t.Errorf("met %s, want %s", got, want)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAnOlderStoreFindsEveryMessageStill(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mail.db")
	db, err := sqlitedb.Open(t.Context(), sqlitedb.Config{Path: path, Migrations: sqlitedbtest.Before(t, migrations, `prefix = '1'`)})
	if err != nil {
		t.Fatal(err)
	}
	s := over(db)
	one, two, gone := message(1, 0, "a"), message(2, 0, "b"), message(3, 0, "c")
	one.Text, two.Envelope.Subject, gone.Text = "The oven comes at eight", "Über den Ofen", "The oven is gone"
	f := folderOf(t, s, "work", "INBOX")
	ids := add(t, s, f, one, two, gone)
	if err := s.RemoveUIDs(t.Context(), f.ID, []UID{3}); err != nil {
		t.Fatal(err)
	}
	changes := 0
	for range 2 {
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		if s, err = Open(path); err != nil {
			t.Fatal(err)
		}
		for terms, want := range map[string][]MessageID{"o": {ids[1], ids[0]}, "ada": {ids[1], ids[0]}, `"oven comes"`: {ids[0]}, "uber den ofe": {ids[1]}, "gone": nil} {
			found, err := s.Search(t.Context(), terms, Filter{}, 0, 10)
			got := make([]MessageID, len(found))
			for i, m := range found {
				got[i] = m.ID
			}
			if err != nil || !slices.Equal(got, want) {
				t.Errorf("%q finds %v, %v, want %v", terms, got, err, want)
			}
		}
		was := changes
		if changes = sqlitedbtest.SchemaChanges(t, s.db.Read); was != 0 && was != changes {
			t.Error("a second start makes the index again")
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestThePagesOfASearchNeitherRepeatNorSkipAMessage(t *testing.T) {
	for _, tc := range []struct {
		name, terms, comes string
		texts              []string
		want               string
		instead            string
	}{
		{"what was typed, then parts", "ferien", "ferien osterferien", []string{"sommerferien", "ferien", "ferien und sommerferien", "winterferien", "suppe", "ferienhaus"}, "6 3 2 | 4 1", ""},
		{"parts alone", "ferien", "ferien osterferien", []string{"sommerferien", "winterferien", "sommerferien winterferien"}, "| 3 2 1", ""},
		{"what was meant, then parts", "recpie", "recpie ourrecpies", []string{"recipe", "myrecpies", "recipe myrecpies", "recipes", "recital"}, "4 3 1 | 2", "recipe"},
		{"what was typed alone", "recipe", "recipe", []string{"recipe", "recipes", "soup"}, "2 1 |", ""},
	} {
		for limit := 1; limit < 5; limit++ {
			for _, come := range []bool{false, true} {
				s := openStore(t)
				f := folderOf(t, s, "work", "INBOX")
				old := map[MessageID]int{}
				for i, text := range tc.texts {
					m := message(UID(i+1), 0, "")
					m.Text = text
					old[add(t, s, f, m)[0]] = i + 1
				}
				var whole, parts []string
				at, instead, uid := Place{}, "", len(tc.texts)
				for range 20 {
					page, err := s.Find(t.Context(), tc.terms, Filter{}, at, limit)
					if err != nil {
						t.Fatal(err)
					}
					for i, m := range page.Messages {
						if n := old[m.ID]; n == 0 {
							continue
						} else if i < len(page.Messages)-page.Parts {
							whole = append(whole, strconv.Itoa(n))
						} else {
							parts = append(parts, strconv.Itoa(n))
						}
					}
					at, instead = page.Next, page.Next.Reach.Instead
					if len(page.Messages) < limit {
						break
					}
					if come {
						uid++
						m := message(UID(uid), 0, "")
						m.Text = tc.comes
						add(t, s, f, m)
					}
				}
				got := strings.TrimSpace(strings.Join(whole, " ") + " | " + strings.Join(parts, " "))
				if got != tc.want || instead != tc.instead {
					t.Errorf("%s, %d at a time, mail coming %v: %q with %q instead, want %q with %q", tc.name, limit, come, got, instead, tc.want, tc.instead)
				}
			}
		}
	}
}

func TestFindHoldsToItsFilterAndItsLimit(t *testing.T) {
	s := openStore(t)
	f := folderOf(t, s, "work", "INBOX")
	seen, unread := message(1, FlagSeen, ""), message(2, 0, "")
	seen.Text, unread.Text = "sommerferien", "ferien"
	add(t, s, f, seen, unread)
	found, err := s.Find(t.Context(), "ferien", Filter{Read: mailapi.ReadSeen}, Place{}, 9)
	if err != nil || len(found.Messages) != 1 || found.Messages[0].Snippet != seen.Snippet || found.Parts != 1 {
		t.Errorf("what is read is %+v, %v", found, err)
	}
	if _, err := s.Find(t.Context(), "ferien", Filter{}, Place{}, 0); err == nil {
		t.Error("a page of none was read")
	}
	if found, err := s.Find(t.Context(), `"`, Filter{}, Place{}, 9); err != nil || len(found.Messages) != 0 {
		t.Errorf("no word finds %+v, %v", found, err)
	}
}
