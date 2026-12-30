package store

import (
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

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/digest"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/sqlstore"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/sqlitedb/sqlitedbtest"
	"github.com/stubbedev/lys/lib/testbuild"
)

func day(d, hour int) time.Time { return time.Date(2026, 6, d, hour, 0, 0, 0, time.UTC) }

func readerIn(t testing.TB, zone string) digest.Reader {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	return digest.Reader{Zone: loc, Me: func(p ical.Person) bool { return p.Address == "me@example.com" }}
}

// opened is a store with the calendars "work" and "home" at now.
func opened(t testing.TB, now *time.Time) *Store {
	t.Helper()
	s, err := Open(t.Context(), filepath.Join(t.TempDir(), "calendar.db"), readerIn(t, "UTC"), func() time.Time { return *now })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	for i, id := range []calendarapi.CalendarID{"work", "home"} {
		if err := s.AddCalendar(t.Context(), Calendar{
			ID: id, Kind: calendarapi.Local, Look: calendarapi.Look{Name: string(id), Shown: true, Order: int32(i)},
			Holds: calendarapi.Holds{Events: true, Todos: true},
		}); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

// entry is a component of a UID: its name and its lines, parted by blanks.
func entry(uid, text string) string {
	kind, lines, _ := strings.Cut(text, " ")
	return fmt.Sprintf("BEGIN:%s\r\nUID:%s\r\n%s\r\nEND:%s\r\n", kind, uid, strings.ReplaceAll(lines, " ", "\r\n"), kind)
}

func content(entries ...string) *itemsync.Content {
	return &itemsync.Content{Type: mediatype.Calendar, Data: "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" + strings.Join(entries, "") + "END:VCALENDAR\r\n"}
}

func record(id string, c *itemsync.Content) itemsync.Record {
	return itemsync.Record{ID: itemsync.ID(id), Name: itemsync.Name(id), Edit: &itemsync.Edit{Content: c}}
}

func write(t testing.TB, s *Store, in calendarapi.CalendarID, records ...itemsync.Record) {
	t.Helper()
	items, err := s.Items(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	if err := items.Update(t.Context(), func(tx itemsync.Tx) error { return tx.Write(t.Context(), records) }); err != nil {
		t.Fatal(err)
	}
}

// uids are the UIDs of entries as they came.
func uids(t testing.TB, entries []Entry, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Series.UID
	}
	return strings.Join(out, " ")
}

func sorted(text string) string {
	words := strings.Fields(text)
	slices.Sort(words)
	return strings.Join(words, " ")
}

const alarm = " BEGIN:VALARM ACTION:DISPLAY TRIGGER:-PT15M END:VALARM"

func TestAMonthIsRead(t *testing.T) {
	now := day(1, 0)
	s := opened(t, &now)
	write(t, s, "work",
		record("a", content(entry("june", "VEVENT DTSTART:20260615T100000Z"), entry("july", "VEVENT DTSTART:20260715T100000Z"))),
		record("b", content(entry("weekly", "VEVENT DTSTART:20200101T100000Z RRULE:FREQ=WEEKLY"))),
		record("c", content(entry("later", "VEVENT DTSTART:20270101T100000Z RRULE:FREQ=WEEKLY"))),
		record("d", content(entry("todo", "VTODO DUE:20260615T100000Z"))),
	)
	write(t, s, "home", record("a", content(entry("home", "VEVENT DTSTART:20260620T100000Z"))))
	month := func(kind Kind) string {
		entries, err := s.Within(t.Context(), kind, day(10, 0), day(25, 0))
		return sorted(uids(t, entries, err))
	}
	if got := month(Events); got != "home june weekly" {
		t.Errorf("events: %s", got)
	}
	if got := month(Todos); got != "todo" {
		t.Errorf("todos: %s", got)
	}

	write(t, s, "work", record("a", content(entry("july", "VEVENT DTSTART:20260616T100000Z"))))
	if got := month(Events); got != "home july weekly" {
		t.Errorf("once june is gone and july moved: %s", got)
	}
	write(t, s, "work", record("b", nil))
	if got := month(Events); got != "home july" {
		t.Errorf("once weekly is deleted: %s", got)
	}
	hidden := Calendar{ID: "home", Look: calendarapi.Look{Name: "home"}}
	if err := s.SetCalendar(t.Context(), hidden); err != nil {
		t.Fatal(err)
	}
	if got := month(Events); got != "july" {
		t.Errorf("once home is hidden: %s", got)
	}
}

func TestAnEntryKeepsItsIDWhenItChanges(t *testing.T) {
	now := day(1, 0)
	s := opened(t, &now)
	write(t, s, "work", record("a", content(entry("1", "VEVENT DTSTART:20260615T100000Z SUMMARY:x"))))
	was, err := s.UIDsIn(t.Context(), []string{"1", "2"}, "work")
	if err != nil || len(was) != 1 {
		t.Fatal(was, err)
	}
	write(t, s, "work", record("a", content(entry("1", "VEVENT DTSTART:20260616T100000Z SUMMARY:y"))))
	is, err := s.ByID(t.Context(), was[0].ID)
	if err != nil || len(is) != 1 || is[0].Series.Entry.Summary != "y" || is[0].Item != "a" || is[0].Calendar != "work" {
		t.Errorf("it is %+v, %v", is, err)
	}
	if other, err := s.UIDsIn(t.Context(), []string{"1"}, "home"); len(other) != 0 || err != nil {
		t.Errorf("in another calendar: %v, %v", other, err)
	}
}

func TestWordsAreSearched(t *testing.T) {
	now := day(1, 0)
	s := opened(t, &now)
	write(t, s, "work",
		record("a", content(entry("noma", "VEVENT DTSTART:20260615T100000Z SUMMARY:Lunch LOCATION:Noma ATTENDEE;CN=Zoë:mailto:z@example.com"))),
		record("b", content(entry("milk", "VTODO SUMMARY:Lunchbox"))),
	)
	for words, want := range map[string]string{"lun": "noma", "nom LUNCH": "noma", "zoe": "noma", "dinner": "", "  ": "", `"no`: "noma", "z@example.com": "noma", "lunch -noma": "", "lunch -milk": "noma", `"lunch noma"`: ""} {
		entries, err := s.Search(t.Context(), Events, words, 10)
		if got := uids(t, entries, err); got != want {
			t.Errorf("%q finds %q, want %q", words, got, want)
		}
	}
	write(t, s, "work", record("a", content(entry("noma", "VEVENT DTSTART:20260615T100000Z SUMMARY:Dinner"))))
	entries, err := s.Search(t.Context(), Events, "lunch", 10)
	if got := uids(t, entries, err); got != "" {
		t.Errorf("once it is called otherwise lunch finds %s", got)
	}
}

func TestTodosAreListed(t *testing.T) {
	now := day(1, 0)
	s := opened(t, &now)
	write(t, s, "work",
		record("a", content(entry("second", "VTODO X-APPLE-SORT-ORDER:20"))),
		record("b", content(entry("first", "VTODO X-APPLE-SORT-ORDER:10"))),
		record("c", content(entry("part", "VTODO X-APPLE-SORT-ORDER:30 RELATED-TO:first"))),
		record("d", content(entry("old", "VTODO COMPLETED:20260501T000000Z"))),
		record("e", content(entry("older", "VTODO COMPLETED:20260401T000000Z"))),
	)
	write(t, s, "home", record("a", content(entry("milk", "VTODO SUMMARY:milk"))), record("b", content(entry("bread", "VTODO COMPLETED:20260415T000000Z"))))
	todo := func(in calendarapi.CalendarID) string {
		entries, err := s.ToDo(t.Context(), in, 10)
		return uids(t, entries, err)
	}
	if got := todo("work"); got != "first second part" {
		t.Errorf("work: %s", got)
	}
	if got := todo(""); got != "first second part milk" {
		t.Errorf("all: %s", got)
	}
	end := time.Unix(1<<40, 0)
	done, err := s.Done(t.Context(), "", end, 0, 2)
	if got := uids(t, done, err); got != "old bread" {
		t.Fatalf("done: %s", got)
	}
	rest, err := s.Done(t.Context(), "", done[1].Series.Done(), done[1].ID, 2)
	if got := uids(t, rest, err); got != "older" {
		t.Errorf("done before those: %s", got)
	}
	in, err := s.Done(t.Context(), "home", end, 0, 5)
	if got := uids(t, in, err); got != "bread" {
		t.Errorf("done at home: %s", got)
	}
	parts, err := s.Parts(t.Context(), []string{"first", "milk"}, 10)
	if got := uids(t, parts, err); got != "part" {
		t.Errorf("parts: %s", got)
	}
}

func TestThePartsOfATodoAreCountedInItsCalendar(t *testing.T) {
	now := day(1, 0)
	s := opened(t, &now)
	write(t, s, "work",
		record("a", content(entry("party", "VTODO SUMMARY:Party"))),
		record("b", content(entry("cake", "VTODO RELATED-TO:party"))),
		record("c", content(entry("candles", "VTODO RELATED-TO:party COMPLETED:20260501T000000Z"))),
		record("d", content(entry("dance", "VEVENT DTSTART:20260615T100000Z RELATED-TO:party"))),
		record("e", content(entry("alone", "VTODO SUMMARY:Alone"))),
	)
	write(t, s, "home", record("a", content(entry("chairs", "VTODO RELATED-TO:party"))))
	got, err := s.PartCounts(t.Context(), []string{"party", "alone", "gone"})
	want := map[Whole]PartCount{{"work", "party"}: {All: 2, Done: 1}, {"home", "party"}: {All: 1}}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("counted %v, %v, want %v", got, err, want)
	}
}

func remind(t *testing.T, s *Store, now time.Time) []Reminder {
	t.Helper()
	due, more, err := s.Remind(t.Context(), now)
	if err != nil || more {
		t.Fatal(more, err)
	}
	return due
}

func next(t *testing.T, s *Store) string {
	t.Helper()
	at, ok, err := s.NextAlarm(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		return ""
	}
	return at.UTC().Format("02T15:04")
}

func TestRemindersComeOnceEach(t *testing.T) {
	now := day(1, 0)
	s := opened(t, &now)
	write(t, s, "work",
		record("a", content(entry("daily", "VEVENT DTSTART:20260601T100000Z RRULE:FREQ=DAILY"+alarm))),
		record("b", content(entry("once", "VEVENT DTSTART:20260602T120000Z"+alarm))),
	)
	if got := next(t, s); got != "01T09:45" {
		t.Fatalf("the first is at %s", got)
	}
	if got := remind(t, s, day(1, 9)); len(got) != 0 {
		t.Errorf("too early: %v", got)
	}
	due := remind(t, s, day(3, 9))
	if len(due) != 2 || !due[0].Due.Equal(day(2, 10).Add(-15*time.Minute)) || !due[1].Due.Equal(day(2, 12).Add(-15*time.Minute)) {
		t.Fatalf("after two days asleep: %v", due)
	}
	if got := due[0].Key.Time.In(time.UTC); !got.Equal(day(2, 10)) {
		t.Errorf("it is of the time %v", got)
	}
	if again := remind(t, s, day(3, 9)); len(again) != 0 {
		t.Errorf("told again: %v", again)
	}
	if got := next(t, s); got != "03T09:45" {
		t.Errorf("then at %s", got)
	}

	if err := s.Snooze(t.Context(), []int64{due[1].ID}, day(3, 9).Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if waiting, err := s.Waiting(t.Context()); err != nil || len(waiting) != 1 || waiting[0].ID != due[0].ID {
		t.Errorf("while one is snoozed there wait %v, %v", waiting, err)
	}
	if got := next(t, s); got != "03T09:10" {
		t.Errorf("the snoozed one is due at %s", got)
	}
	if back := remind(t, s, day(3, 9).Add(10*time.Minute)); len(back) != 1 || back[0].ID != due[1].ID || back[0].Key != due[1].Key {
		t.Errorf("snoozed: %v", back)
	}
	if err := s.Dismiss(t.Context(), []int64{due[0].ID, due[1].ID}); err != nil {
		t.Fatal(err)
	}
	if waiting, err := s.Waiting(t.Context()); err != nil || len(waiting) != 0 {
		t.Errorf("once put away there wait %v, %v", waiting, err)
	}
}

func TestAnAlarmThatCameIsNotLostToAWrite(t *testing.T) {
	now := day(1, 0)
	s := opened(t, &now)
	write(t, s, "work", record("a", content(entry("1", "VEVENT DTSTART:20260602T100000Z"+alarm))))
	now = day(2, 12)
	write(t, s, "work", record("a", content(entry("1", "VEVENT DTSTART:20260602T100000Z SUMMARY:renamed"+alarm))),
		record("b", content(entry("old", "VEVENT DTSTART:20260602T080000Z"+alarm))))
	due := remind(t, s, now)
	if len(due) != 1 {
		t.Fatalf("due are %v, want the one that was there", due)
	}
	if entries, err := s.ByID(t.Context(), due[0].Key.Entry); uids(t, entries, err) != "1" {
		t.Errorf("due is %v", entries)
	}
}

func TestATodoThatIsDoneRemindsNoMore(t *testing.T) {
	now := day(1, 0)
	s := opened(t, &now)
	write(t, s, "work", record("a", content(entry("1", "VTODO DUE:20260602T100000Z"+alarm))))
	if due := remind(t, s, day(2, 11)); len(due) != 1 {
		t.Fatalf("due: %v", due)
	}
	write(t, s, "work", record("a", content(entry("1", "VTODO DUE:20260602T100000Z COMPLETED:20260602T110000Z"+alarm))))
	if waiting, err := s.Waiting(t.Context()); err != nil || len(waiting) != 0 || next(t, s) != "" {
		t.Errorf("there wait %v, %v", waiting, err)
	}
}

func TestAnotherReader(t *testing.T) {
	now := day(1, 0)
	s := opened(t, &now)
	write(t, s, "work",
		record("a", content(entry("day", "VEVENT DTSTART;VALUE=DATE:20260603 BEGIN:VALARM ACTION:DISPLAY TRIGGER:PT9H END:VALARM"))),
		record("b", content(entry("ask", "VEVENT DTSTART:20260609T100000Z ORGANIZER:mailto:a@example.com ATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:you@example.com"))),
	)
	asked := func() string {
		entries, err := s.Asked(t.Context(), 10)
		return uids(t, entries, err)
	}
	if next(t, s) != "03T09:00" || asked() != "" {
		t.Fatalf("at first: next %s, asked %q", next(t, s), asked())
	}
	r := readerIn(t, "Asia/Tokyo")
	r.Me = func(p ical.Person) bool { return p.Address == "you@example.com" }
	if err := s.SetReader(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if next(t, s) != "03T00:00" || asked() != "ask" {
		t.Errorf("for somebody in Tokyo: next %s, asked %q", next(t, s), asked())
	}
}

func TestAnInvitationIsToldOfOnceUntilItChanges(t *testing.T) {
	now := day(1, 0)
	s := opened(t, &now)
	r := readerIn(t, "UTC")
	r.Me = func(p ical.Person) bool { return p.Address == "you@example.com" }
	asks := func(answer string, sequence int) {
		t.Helper()
		write(t, s, "work", record("a", content(entry("ask", fmt.Sprintf(
			"VEVENT DTSTART:20260609T100000Z SEQUENCE:%d ORGANIZER:mailto:a@example.com ATTENDEE;PARTSTAT=%s:mailto:you@example.com", sequence, answer)))))
	}
	tell := func(when, want string) {
		t.Helper()
		entries, err := s.Untold(t.Context(), 10)
		if got := uids(t, entries, err); got != want {
			t.Errorf("%s: untold %q, want %q", when, got, want)
		}
		ids := make([]int64, len(entries))
		for i, e := range entries {
			ids[i] = e.ID
		}
		if err := s.Told(t.Context(), ids); err != nil {
			t.Fatal(err)
		}
	}
	reads := func(as digest.Reader) {
		t.Helper()
		if err := s.SetReader(t.Context(), as); err != nil {
			t.Fatal(err)
		}
	}
	asks("NEEDS-ACTION", 0)
	tell("of somebody else", "")
	reads(r)
	tell("at first", "ask")
	tell("again", "")
	reads(readerIn(t, "UTC"))
	reads(r)
	tell("once its account is there again", "")
	asks("ACCEPTED", 0)
	tell("answered", "")
	asks("NEEDS-ACTION", 1)
	tell("moved", "ask")
}

func TestCalendarsComeAndGo(t *testing.T) {
	now := day(1, 0)
	s := opened(t, &now)
	ctx := t.Context()
	write(t, s, "work", record("a", content(entry("1", "VEVENT DTSTART:20260615T100000Z"))))
	if err := s.SetUsual(ctx, "work", false); err != nil {
		t.Fatal(err)
	}
	if err := s.SetUsual(ctx, "home", true); err != nil {
		t.Fatal(err)
	}
	if u, err := s.Usual(ctx); err != nil || u != (Usual{Events: "work", Todos: "home"}) {
		t.Errorf("usual: %v, %v", u, err)
	}
	if err := s.Remove(ctx, "work"); err != nil {
		t.Fatal(err)
	}
	left, err := s.Calendars(ctx)
	gone, goneErr := s.Removed(ctx)
	if err != nil || goneErr != nil || len(left) != 1 || left[0].ID != "home" || len(gone) != 1 || gone[0].ID != "work" {
		t.Errorf("left %v, gone %v", left, gone)
	}
	entries, err := s.ByUID(ctx, "1", 10)
	if got := uids(t, entries, err); got != "" {
		t.Errorf("of a removed calendar: %s", got)
	}
	if err := s.Restore(ctx, "work"); err != nil {
		t.Fatal(err)
	}
	if entries, err = s.ByUID(ctx, "1", 10); uids(t, entries, err) != "1" {
		t.Errorf("once it is back: %v", entries)
	}
	if err := s.Forget(ctx, "work"); err != nil {
		t.Fatal(err)
	}
	for what, err := range map[string]error{
		"changing": s.SetCalendar(ctx, Calendar{ID: "work"}), "removing": s.Remove(ctx, "work"), "restoring": s.Restore(ctx, "work"),
		"forgetting": s.Forget(ctx, "work"), "making usual": s.SetUsual(ctx, "work", true),
		"opening": func() error { _, err := s.Items(ctx, "work"); return err }(),
	} {
		if !errors.Is(err, ErrNoCalendar) {
			t.Errorf("%s one that is forgotten: %v", what, err)
		}
	}
	for _, table := range []string{"items", "series", "months", "words", "sync_items"} {
		var n int
		if err := s.db.Read.QueryRowContext(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%d rows of %s are left, %v", n, table, err)
		}
	}
}

func TestTheEntriesOfItems(t *testing.T) {
	now := day(1, 0)
	s := opened(t, &now)
	write(t, s, "work", record("a", content(entry("1", "VEVENT DTSTART:20260615T100000Z"))), record("b", content(entry("2", "VEVENT DTSTART:20260615T100000Z"))))
	in, err := s.InItems(t.Context(), "work", []itemsync.ID{"b", "none"})
	if got := uids(t, in, err); got != "2" {
		t.Errorf("in the item: %s", got)
	}
}

func TestLettersWaitUntilTheyAreSent(t *testing.T) {
	now := day(1, 0)
	s := opened(t, &now)
	ctx := t.Context()
	next := func(want string) Letter {
		t.Helper()
		l, ok, err := s.NextLetter(ctx)
		if err != nil || ok != (want != "") || string(l.Data) != want {
			t.Fatalf("next is %q, %v, %v, want %q", l.Data, ok, err, want)
		}
		return l
	}
	next("")
	later, err := s.AddLetters(ctx, day(2, 0), []byte("c"))
	if err != nil {
		t.Fatal(err)
	}
	ids, err := s.AddLetters(ctx, day(1, 0), []byte("a"), []byte("b"))
	if err != nil {
		t.Fatal(err)
	}
	a := next("a")
	if ok, err := s.TryLetter(ctx, a.ID); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, err := s.Unsend(ctx, ids); ok || err != nil {
		t.Errorf("letters of which one was tried were taken back: %v", err)
	}
	if err := s.LetterFailed(ctx, a.ID, day(3, 0), "no mail"); err != nil {
		t.Fatal(err)
	}
	b := next("b")
	if err := s.DropLetter(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	next("c")
	if ok, err := s.Unsend(ctx, later); !ok || err != nil {
		t.Errorf("a letter was not taken back: %v", err)
	}
	if ok, err := s.TryLetter(ctx, later[0]); ok || err != nil {
		t.Errorf("a letter taken back is sent: %v", err)
	}
	if failed, err := s.FailedLetters(ctx, 5); err != nil || len(failed) != 1 || failed[0].Failure != "no mail" || failed[0].Attempts != 1 {
		t.Errorf("failed: %+v, %v", failed, err)
	}
	if err := s.RetryLetters(ctx, day(1, 0)); err != nil {
		t.Fatal(err)
	}
	if l := next("a"); !l.Due.Equal(day(1, 0)) {
		t.Errorf("again at %v", l.Due)
	}
}

func TestEveryQueryUsesItsIndex(t *testing.T) {
	if testbuild.Race {
		t.Skip("filling the calendars takes minutes under the race detector, and the plans share nothing between goroutines")
	}
	now := day(1, 0)
	s := opened(t, &now)
	for batch := range 20 {
		var records []itemsync.Record
		for i := range 200 {
			n := batch*200 + i
			at := day(1, 10).AddDate(0, 0, n%700-300).Format("20060102T150405Z")
			text := "VEVENT DTSTART:" + at + " SUMMARY:event" + strconv.Itoa(n)
			switch n % 10 {
			case 0:
				text += " RRULE:FREQ=WEEKLY" + alarm
			case 1, 2:
				text = "VTODO X-APPLE-SORT-ORDER:" + strconv.Itoa(n) + " RELATED-TO:u" + strconv.Itoa(n-1)
			case 3, 4:
				text = "VTODO COMPLETED:" + at
			}
			records = append(records, record(strconv.Itoa(n), content(entry("u"+strconv.Itoa(n), text))))
		}
		write(t, s, []calendarapi.CalendarID{"work", "home"}[batch%2], records...)
	}
	if _, err := s.db.Write.ExecContext(t.Context(), `ANALYZE`); err != nil {
		t.Fatal(err)
	}
	month := digest.Month(now)
	for _, tt := range []struct {
		name, query string
		args        []any
		want        []string
	}{
		{"within", withinSQL, []any{false, month, month, now.Unix()}, []string{"months USING PRIMARY KEY (todo=? AND month>? AND month<?)", "series USING COVERING INDEX series_open", "s USING INTEGER PRIMARY KEY"}},
		{"by id", byIDSQL, []any{"[1]"}, []string{"s USING INTEGER PRIMARY KEY"}},
		{"by UID", byUIDSQL, []any{"u1", 5}, []string{"s USING INDEX series_by_uid"}},
		{"by UIDs", byUIDsSQL, []any{`["u1"]`}, []string{"s USING INDEX series_by_uid"}},
		{"in a calendar", inCalendarSQL, []any{"work", 0, 5}, []string{"s USING INDEX series_by_calendar"}},
		{"UIDs in one", uidsInSQL, []any{`["u1"]`, "work"}, []string{"s USING INDEX series_by_uid"}},
		{"parts", partsSQL, []any{`["u1"]`, 5}, []string{"s USING INDEX series_parts"}},
		{"counts of parts", partCountsSQL, []any{`["u1"]`}, []string{"s USING INDEX series_parts"}},
		{"asked", askedSQL, []any{5}, []string{"s USING INDEX series_asked"}},
		{"untold", untoldSQL, []any{5}, []string{"s USING INDEX series_untold"}},
		{"told", toldSQL, []any{"[1]"}, []string{"series USING INTEGER PRIMARY KEY"}},
		{"search", searchSQL, []any{`"event1"*`, false, 5}, []string{"words VIRTUAL TABLE", "s USING INTEGER PRIMARY KEY"}},
		{"to do", toDoSQL, []any{"work", 5}, []string{"s USING INDEX series_to_do"}},
		{"done", doneSQL, []any{1 << 40, 0, 5}, []string{"s USING INDEX series_done"}},
		{"done in one", doneInSQL, []any{"work", 1 << 40, 0, 5}, []string{"s USING INDEX series_done_in"}},
		{"next alarm", nextAlarmSQL, nil, []string{"series USING COVERING INDEX series_by_alarm", "reminders USING COVERING INDEX reminders_again"}},
		{"due", dueSQL, []any{now.Unix(), 5}, []string{"series USING COVERING INDEX series_by_alarm"}},
		{"due again", againSQL, []any{now.Unix()}, []string{"reminders USING COVERING INDEX reminders_again"}},
		{"waiting", waitingSQL, []any{5}, []string{"reminders USING INDEX reminders_waiting"}},
		{"snooze", snoozeSQL, []any{1, "[1]"}, []string{"reminders USING INTEGER PRIMARY KEY"}},
		{"dismiss", dismissSQL, []any{"[1]"}, []string{"reminders USING INTEGER PRIMARY KEY"}},
		{"for another reader", personalSQL, nil, []string{"items USING INTEGER PRIMARY KEY", "series USING COVERING INDEX series_personal"}},
		{"alarms of an item", alarmsSQL, []any{1}, []string{"series USING INDEX series_by_item"}},
		{"left of an item", seriesLeftSQL, []any{1, `["u1"]`}, []string{"series USING COVERING INDEX series_by_item"}},
		{"months of a series", monthsDropSQL, []any{1}, []string{"months USING COVERING INDEX months_by_series"}},
		{"reminder of a series", remindedSQL, []any{1}, []string{"reminders USING INDEX reminders_by_series"}},
		{"items by name", itemsDropSQL, []any{1, `["1"]`}, []string{"items USING COVERING INDEX items_by_name"}},
		{"entries of items", namedSQL, []any{"work", `["1"]`}, []string{"i USING INDEX items_by_name", "s USING INDEX series_by_item"}},
		{"the next letter", letterNextSQL, nil, []string{"letters USING INDEX letters_by_due"}},
		{"letters that failed", lettersFailedSQL, []any{5}, []string{"letters USING INDEX letters_failed"}},
		{"letters again", lettersNowSQL, []any{1}, []string{"letters USING INDEX letters_failed"}},
		{"letters untold", lettersUntoldSQL, []any{"[1]"}, []string{"letters USING INTEGER PRIMARY KEY"}},
		{"a calendar", calendarRowSQL, []any{"work"}, []string{"calendars USING COVERING INDEX calendars_by_key"}},
	} {
		plan := sqlitedbtest.Plan(t, s.db.Write, tt.query, tt.args...)
		for _, want := range tt.want {
			if !strings.Contains(plan, want) {
				t.Errorf("%s: no %q in\n%s", tt.name, want, plan)
			}
		}
		for _, table := range []string{"SCAN s\n", "SCAN series\n", "SCAN i\n", "SCAN items\n", "SCAN months\n"} {
			if strings.Contains(plan+"\n", table) {
				t.Errorf("%s goes through a table:\n%s", tt.name, plan)
			}
		}
		if strings.Contains(plan, "TEMP B-TREE FOR ORDER BY") && !slices.Contains([]string{"within", "UIDs in one", "entries of items", "parts", "to do"}, tt.name) {
			t.Errorf("%s sorts:\n%s", tt.name, plan)
		}
	}
}

func TestAStoreOpensAsItWasLeft(t *testing.T) {
	path := filepath.Join(t.TempDir(), "calendar.db")
	now := func() time.Time { return day(1, 0) }
	reader := readerIn(t, "UTC")
	reopened := func(do func(context.Context, *Store)) {
		s, err := Open(t.Context(), path, reader, now)
		if err != nil {
			t.Fatal(err)
		}
		do(t.Context(), s)
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	reopened(func(ctx context.Context, s *Store) {
		if err := s.AddCalendar(ctx, Calendar{ID: "work", Look: calendarapi.Look{Name: "Work"}}); err != nil {
			t.Fatal(err)
		}
		if err := s.AddCalendar(ctx, Calendar{ID: "work"}); err == nil {
			t.Error("two calendars have one ID")
		}
	})
	reopened(func(ctx context.Context, s *Store) {
		if all, err := s.Calendars(ctx); err != nil || len(all) != 1 || all[0].Look.Name != "Work" {
			t.Errorf("there are %v, %v", all, err)
		}
	})
}

func TestProblemsAndFoldersOfTheFirstSchemaAreKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "calendar.db")
	old, err := sqlitedb.Open(t.Context(), sqlitedb.Config{Path: path, Migrations: migrations()[:1]})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Write.ExecContext(t.Context(), `
		INSERT INTO calendars (id, key, kind, account, place, name, color, shown, position, events, todos, read_only) VALUES (7, 'work', 'local', '', '', '', '', 1, 1, 1, 1, 0);
		INSERT INTO sync_collections (id, name) VALUES (3, 'work');
		INSERT INTO problems VALUES (5, 7, 'rejected', 'a', '', 'Plan', 'no', 1000);
		INSERT INTO adopted VALUES ('/work');`); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(t.Context(), path, digest.Reader{Zone: time.UTC, Me: func(ical.Person) bool { return false }}, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	want := sqlstore.Problem{ID: 5, Collection: "work", Kind: calendarapi.Refused, Item: "a", Title: "Plan", Said: "no", At: time.Unix(1000, 0)}
	if got, err := s.Problems().Get(t.Context(), 5); err != nil || got != want {
		t.Errorf("%+v, %v, want %+v", got, err, want)
	}
	if all, err := s.Calendars(t.Context()); err != nil || len(all) != 1 || all[0].Teller != calendarapi.Asked {
		t.Errorf("the calendars are %+v, %v", all, err)
	}
	if there, err := s.Marks().Marked(t.Context(), "/work"); err != nil || !there {
		t.Errorf("the folder is not known any more: %v", err)
	}
}

func TestAnOlderStoreFindsEveryEntryStill(t *testing.T) {
	now, path := day(1, 0), filepath.Join(t.TempDir(), "calendar.db")
	old, err := sqlitedb.Open(t.Context(), sqlitedb.Config{Path: path, Migrations: sqlitedbtest.Before(t, migrations(), `prefix = '1'`)})
	if err != nil {
		t.Fatal(err)
	}
	reader := readerIn(t, "UTC")
	s := over(old, reader, func() time.Time { return now })
	if err := s.AddCalendar(t.Context(), Calendar{ID: "work", Kind: calendarapi.Local, Look: calendarapi.Look{Name: "work", Shown: true}, Holds: calendarapi.Holds{Events: true, Todos: true}}); err != nil {
		t.Fatal(err)
	}
	write(t, s, "work",
		record("a", content(entry("plan", "VEVENT DTSTART:20260615T100000Z SUMMARY:Planning LOCATION:Café"))),
		record("b", content(entry("oven", "VTODO SUMMARY:Oven DESCRIPTION:planned"))),
	)
	changes := 0
	for range 2 {
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		if s, err = Open(t.Context(), path, reader, s.now); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			kind        Kind
			words, want string
		}{{Events, "p", "plan"}, {Events, "cafe planning", "plan"}, {Todos, "plan", "oven"}, {Todos, "cafe", ""}} {
			got, err := s.Search(t.Context(), tc.kind, tc.words, 9)
			if found := uids(t, got, err); found != tc.want {
				t.Errorf("%q finds %q, want %q", tc.words, found, tc.want)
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
