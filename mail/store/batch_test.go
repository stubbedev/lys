package store

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/mail/envelope"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/store/sqlcount"
)

func countedStore(t *testing.T) (*Store, *sqlcount.Counter) {
	t.Helper()
	driver, counter := sqlcount.Register()
	s, err := OpenDriver(driver, filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, counter
}

func correspondence(first UID, n, refs, recipients int) []NewMessage {
	out := make([]NewMessage, n)
	for i := range out {
		uid := first + UID(i)
		var references []string
		for k := range refs {
			references = append(references, fmt.Sprintf("r%d-%d@x", uid, k))
		}
		m := message(uid, 0, fmt.Sprintf("m%d@x", uid), references...)
		m.Envelope.From = envelope.Address{Name: fmt.Sprintf("Person Number%d", uid%50), Addr: fmt.Sprintf("p%d@example.org", uid%50)}
		for k := range recipients {
			m.Envelope.Recipients.To = append(m.Envelope.Recipients.To, envelope.Address{Name: fmt.Sprintf("Team Mate%d", k), Addr: fmt.Sprintf("mate%d@example.org", k)})
		}
		m.Text = strings.Repeat("lorem ipsum dolor ", 100)
		out[i] = m
	}
	return out
}

func TestABatchPreparesItsStatementsOnceWhateverItsSize(t *testing.T) {
	s, counter := countedStore(t)
	ctx := context.Background()
	f := folderOf(t, s, "work", "INBOX")
	add(t, s, f, correspondence(1, 50, 10, 5)...)
	next := UID(1000)
	for _, n := range []int{1, 10, 100} {
		uids := make([]UID, n)
		flags := make([]FlagUpdate, n)
		for i := range uids {
			uids[i] = next + UID(i)
			flags[i] = FlagUpdate{UID: uids[i], Flags: FlagSeen}
		}
		var ids []MessageID
		for _, step := range []struct {
			what string
			want int
			do   func() error
		}{
			{"adding", 9, func() error {
				ids = add(t, s, f, correspondence(next, n, 10, 5)...)
				return nil
			}},
			{"adding again", 3, func() error {
				add(t, s, f, correspondence(next, n, 10, 5)...)
				return nil
			}},
			{"setting the flags", 1, func() error { return s.SetFlags(ctx, f.ID, flags) }},
			{"changing the flags", 1, func() error { return s.ChangeFlags(ctx, ids, FlagFlagged, true) }},
			{"recording the pushed flags", 1, func() error {
				done := make([]Pending, len(ids))
				for i, id := range ids {
					done[i] = Pending{ID: id, Flags: FlagSeen | FlagFlagged, Changed: FlagFlagged}
				}
				return s.Pushed(ctx, done)
			}},
			{"removing", 1, func() error { return s.RemoveUIDs(ctx, f.ID, uids) }},
		} {
			counter.Reset()
			if err := step.do(); err != nil {
				t.Fatal(err)
			}
			if got := counter.Prepared(); len(got) != step.want {
				t.Errorf("%s %d messages prepares %d statements, want %d:\n%s", step.what, n, len(got), step.want, strings.Join(got, "\n"))
			}
		}
		if left := pendingOf(t, s, f.Account); len(left) != 0 {
			t.Errorf("%d flag changes still wait for the server", len(left))
		}
		if got, err := s.IDsByUID(ctx, f.ID, uids); err != nil || len(got) != 0 {
			t.Errorf("%d of the removed messages are still stored (%v)", len(got), err)
		}
		next += 1000
	}
}

func TestAnAddedMessageAllocatesLittleBesideItsOwnRow(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	s := openStore(t)
	f := folderOf(t, s, "work", "INBOX")
	add(t, s, f, correspondence(1, 100, 10, 5)...)
	msgs := correspondence(1001, 100, 10, 5)
	got := testbuild.Allocated(func() { add(t, s, f, msgs...) })
	const budget = 150
	if perMessage := got.Mallocs / uint64(len(msgs)); perMessage > budget {
		t.Errorf("a message of 10 references and 5 recipients takes %d allocations, budget %d", perMessage, budget)
	}
}

func TestABatchNamesAnAddressByItsFirstNameAndCountsAMessageOnce(t *testing.T) {
	s := openStore(t)
	inbox := folderWithRole(t, s, "work", "INBOX", mailapi.RoleInbox)
	unnamed := envelope.Address{Addr: "Ada@Example.org"}
	ada := envelope.Address{Name: "Ada Lovelace", Addr: "ada@example.org"}
	countess := envelope.Address{Name: "Countess", Addr: "ada@example.org"}
	add(t, s, inbox, written(1, "a", unnamed, ada), written(2, "b", unnamed), written(3, "c", countess), written(4, "a", countess))
	if got := lookup(t, s, "love"); len(got) != 1 || got[0] != ada {
		t.Fatalf("by the first name she was given: %+v, want %+v", got, ada)
	}
	if got := lookup(t, s, "count"); len(got) != 0 {
		t.Fatalf("by a later name: %+v", got)
	}
	var received, keyed int
	if err := s.db.Read.QueryRow(`SELECT received FROM addresses WHERE addr = 'ada@example.org'`).Scan(&received); err != nil || received != 3 {
		t.Fatalf("ada wrote %d messages (%v), want 3", received, err)
	}
	if err := s.db.Read.QueryRow(`SELECT count(*) FROM address_keys WHERE received != 3`).Scan(&keyed); err != nil || keyed != 0 {
		t.Fatalf("%d of her keys rank by another count (%v)", keyed, err)
	}
	add(t, s, inbox, written(5, "e", countess), written(6, "f", envelope.Address{Addr: "bob@example.org"}))
	add(t, s, inbox, written(7, "g", envelope.Address{Name: "Bob", Addr: "bob@example.org"}))
	if got := lookup(t, s, "ada"); len(got) != 1 || got[0].Name != ada.Name {
		t.Fatalf("a later batch renamed her: %+v", got)
	}
	if got := lookup(t, s, "bob"); len(got) != 1 || got[0].Name != "Bob" {
		t.Fatalf("a later batch did not name bob: %+v", got)
	}
}

func TestABatchHoldingAUIDTwiceStoresItOnceWithTheLastFlags(t *testing.T) {
	s := openStore(t)
	f := folderOf(t, s, "work", "INBOX")
	first := add(t, s, f, message(1, 0, "a"))
	ids := add(t, s, f, message(2, 0, "b"), message(1, FlagSeen, "x"), message(2, FlagFlagged, "y"), message(1, FlagAnswered, "z"))
	if !slices.Equal(ids, []MessageID{ids[0], first[0], ids[0], first[0]}) || ids[0] == first[0] {
		t.Fatalf("ids %v after %v", ids, first)
	}
	for id, want := range map[MessageID]Flags{first[0]: FlagAnswered, ids[0]: FlagFlagged} {
		if m, err := s.Message(context.Background(), id); err != nil || m.Flags != want {
			t.Errorf("message %d has the flags %b (%v), want %b", id, m.Flags, err, want)
		}
	}
}

func TestABatchThatFailsStoresNothing(t *testing.T) {
	s := openStore(t)
	f := folderOf(t, s, "work", "INBOX")
	if _, err := s.db.Write.Exec(`CREATE TRIGGER refuse BEFORE INSERT ON address_uses BEGIN SELECT RAISE(ABORT, 'refused'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddMessages(context.Background(), f.ID, correspondence(1, 3, 2, 2)); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("a batch whose last statement fails: %v", err)
	}
	for _, table := range []string{"messages", "message_text", "threads", "thread_refs", "addresses", "address_keys"} {
		var n int
		if err := s.db.Read.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%d rows of %s are left of it (%v)", n, table, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.AddMessages(ctx, f.ID, correspondence(1, 3, 2, 2)); !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled batch: %v", err)
	}
}
