package gtasks_test

import (
	"errors"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/dav/davtest"
	"github.com/stubbedev/lys/lib/gtasks"
	"github.com/stubbedev/lys/lib/gtasks/gtaskstest"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
	"github.com/stubbedev/lys/lib/mediatype"
)

var today = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func always() time.Time { return today }

func client(t *testing.T, s *gtaskstest.Server, now func() time.Time) *gtasks.Client {
	t.Helper()
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	c, err := dav.New(dav.Config{URL: s.Root(), HTTP: s.Client(), Limits: dav.DefaultLimits})
	if err != nil {
		t.Fatal(err)
	}
	return gtasks.New(gtasks.Config{HTTP: c, Root: s.Root(), Reader: berlin, Now: now})
}

func todo(lines ...string) itemsync.Content {
	text := "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:test\nBEGIN:VTODO\nUID:u1\nDTSTAMP:20260101T000000Z\n" + strings.Join(lines, "\n") + "\nEND:VTODO\nEND:VCALENDAR\n"
	return itemsync.Content{Type: mediatype.Calendar, Data: strings.ReplaceAll(text, "\n", "\r\n")}
}

func content(f itemsynctest.Fields) itemsync.Content {
	lines := []string{"SUMMARY:" + f[itemsynctest.Title]}
	if note := f[itemsynctest.Note]; note != "" {
		lines = append(lines, "DESCRIPTION:"+note)
	}
	c := todo(lines...)
	c.Data = strings.Replace(c.Data, "UID:u1", "UID:"+f[itemsynctest.UID], 1)
	return c
}

func fields(c itemsync.Content) itemsynctest.Fields {
	e, err := ical.ItemTodo(c, time.UTC)
	if err != nil {
		panic(err)
	}
	return itemsynctest.Fields{itemsynctest.UID: e.UID, itemsynctest.Title: e.Summary, itemsynctest.Note: e.Description}
}

// visible is text as a user sees it, without the characters that show nothing.
func visible(text string) string {
	return strings.Map(func(r rune) rune {
		if r >= '\u200b' && r <= '\u200d' || r == '\u2060' || r == '\u2063' {
			return -1
		}
		return r
	}, text)
}

func text(p gtaskstest.Props, name string) string {
	s, _ := p[name].(string)
	return s
}

// other is another client of a list.
type other struct{ *gtaskstest.List }

func (o other) Contents() map[string]itemsync.Content {
	out := map[string]itemsync.Content{}
	for id, p := range o.Tasks() {
		out[id] = itemsynctest.Fields{itemsynctest.Title: text(p, "title"), itemsynctest.Note: visible(text(p, "notes"))}.Content()
	}
	return out
}

// Put changes a task as a user does, who does not see what else its notes end
// in.
func (o other) Put(id string, c itemsync.Content) {
	f := itemsynctest.ParseFields(c)
	was := text(o.Tasks()[id], "notes")
	unseen := strings.TrimPrefix(was, visible(was))
	o.List.Put(id, gtaskstest.Props{"title": f[itemsynctest.Title], "notes": f[itemsynctest.Note] + unseen})
}

func (o other) Remove(id string) { o.Delete(id) }

func world(t *testing.T, s *gtaskstest.Server) itemsynctest.World {
	t.Helper()
	held := s.Add("chores")
	return itemsynctest.World{
		Store: itemsynctest.NewStore(), Server: other{held}, Nameless: true,
		Remote: itemsynctest.Translated{Remote: client(t, s, always).Remote("chores"), To: content, From: fields},
	}
}

func TestNoChangeIsLost(t *testing.T) {
	for name, b := range map[string]gtaskstest.Behaviour{
		"plain": {}, "in pages": {Page: 1}, "minding the version": {HeedsIfMatch: true}, "what changed after a time": {Exclusive: true},
	} {
		t.Run(name, func(t *testing.T) {
			itemsynctest.OneOrderOfEach(t, func() itemsynctest.World { return world(t, gtaskstest.Start(t, b)) })
		})
	}
}

func TestAnAnswerThatIsLostSendsNothingTwice(t *testing.T) {
	methods := []string{itemsynctest.Creation: http.MethodPost, itemsynctest.Replacement: http.MethodPatch, itemsynctest.Deletion: http.MethodDelete}
	itemsynctest.LostAnswers(t, func(t *testing.T) (itemsynctest.World, func(itemsynctest.Write, bool)) {
		s := gtaskstest.Start(t, gtaskstest.Behaviour{})
		return world(t, s), func(on itemsynctest.Write, done bool) {
			s.Decide(davtest.Once(func(r *http.Request) bool { return r.Method == methods[on] }, davtest.Fate{Lose: done, Drop: !done}))
		}
	})
}

func TestWhatGoogleSaysTellsWhetherToTryAgain(t *testing.T) {
	s := gtaskstest.Start(t, gtaskstest.Behaviour{})
	held := s.Add("chores")
	r := client(t, s, always).Remote("chores")
	made, err := r.Create(t.Context(), "one", todo("SUMMARY:a"))
	if err != nil {
		t.Fatal(err)
	}
	at := itemsync.Stamp{Ref: made.Ref, ETag: made.ETag}
	held.Put(string(at.Ref), gtaskstest.Props{"title": "b"})
	if _, err := r.Replace(t.Context(), at, todo("SUMMARY:c")); !errors.Is(err, itemsync.ErrConflict) {
		t.Errorf("written over another version: %v", err)
	}
	if err := r.Delete(t.Context(), at); !errors.Is(err, itemsync.ErrConflict) {
		t.Errorf("another version deleted: %v", err)
	}
	found, err := r.Find(t.Context(), "one")
	if err != nil || found == nil || found.Ref != at.Ref {
		t.Fatalf("looked for one: %+v, %v", found, err)
	}
	if none, err := r.Find(t.Context(), "two"); none != nil || err != nil {
		t.Errorf("looked for two: %+v, %v", none, err)
	}
	at.ETag = found.ETag
	held.SetReadOnly(true)
	if _, err := r.Replace(t.Context(), at, todo("SUMMARY:c")); !errors.Is(err, itemsync.ErrRefused) {
		t.Errorf("written to a list of another: %v", err)
	}
	held.SetReadOnly(false)
	if err := r.Delete(t.Context(), at); err != nil {
		t.Fatal(err)
	}
	if err := r.Delete(t.Context(), at); !errors.Is(err, itemsync.ErrGone) {
		t.Errorf("deleted twice: %v", err)
	}
	if items, err := r.Fetch(t.Context(), []itemsync.Ref{at.Ref}); err != nil || len(items) != 0 {
		t.Errorf("fetched what is gone: %v, %v", items, err)
	}
	if _, err := r.Changes(t.Context(), "nonsense"); !errors.Is(err, itemsync.ErrToken) {
		t.Errorf("a token that is none: %v", err)
	}
	for code, refused := range map[int]bool{400: true, 403: true, 401: false, 429: false, 500: false, 503: false} {
		for _, wait := range []time.Duration{0, 7 * time.Second} {
			s.Decide(func(*http.Request) davtest.Fate {
				return davtest.Fate{Status: code, Header: http.Header{"Retry-After": {strconv.Itoa(int(wait.Seconds()))}}}
			})
			_, err := r.Create(t.Context(), "c", todo("SUMMARY:c"))
			if errors.Is(err, itemsync.ErrRefused) != (refused && wait == 0) {
				t.Errorf("%d with a wait of %v: %v", code, wait, err)
			}
			if asked, ok := errors.AsType[itemsync.RetryAfter](err); !ok || asked.RetryAfter() != wait {
				t.Errorf("%d does not say to wait %v: %v", code, wait, err)
			}
		}
	}
	s.Decide(func(*http.Request) davtest.Fate { return davtest.Fate{Status: http.StatusNotFound} })
	if _, err := r.Create(t.Context(), "d", todo("SUMMARY:d")); !errors.Is(err, itemsync.ErrRefused) {
		t.Errorf("made in a list that is gone: %v", err)
	}
}

// What Google has no place for is kept, whatever another client does.
func TestATaskSaysTheSameOnBothSides(t *testing.T) {
	const alarm = "BEGIN:VALARM\nACTION:DISPLAY\nDESCRIPTION:x\nTRIGGER:-PT10M\nEND:VALARM"
	kept := func(lines ...string) itemsync.Content {
		return todo(append(lines, "PRIORITY:1", "CATEGORIES:Home", "LOCATION:Shed", "X-OTHER:kept", alarm)...)
	}
	type step struct {
		put  gtaskstest.Props
		want itemsync.Content
	}
	for _, tc := range []struct {
		name  string
		todo  itemsync.Content
		held  gtaskstest.Props
		steps []step
	}{
		{
			"a time of the day, a reminder and a priority",
			kept("SUMMARY:Paint", "DESCRIPTION:Twice", "DUE;TZID=Europe/Berlin:20261203T000500"),
			gtaskstest.Props{"title": "Paint", "notes": "Twice", "status": "needsAction", "due": "2026-12-03T00:00:00.000Z"},
			[]step{
				{gtaskstest.Props{"title": "Paint it"}, kept("SUMMARY:Paint it", "DESCRIPTION:Twice", "DUE;TZID=Europe/Berlin:20261203T000500")},
				{gtaskstest.Props{"notes": nil}, kept("SUMMARY:Paint it", "DUE;TZID=Europe/Berlin:20261203T000500")},
				{
					gtaskstest.Props{"status": "completed", "completed": "2026-12-02T10:00:00.000Z"},
					kept("SUMMARY:Paint it", "DUE;TZID=Europe/Berlin:20261203T000500", "STATUS:COMPLETED", "PERCENT-COMPLETE:100", "COMPLETED:20261202T100000Z"),
				},
				{gtaskstest.Props{"status": "needsAction", "completed": nil}, kept("SUMMARY:Paint it", "DUE;TZID=Europe/Berlin:20261203T000500", "STATUS:NEEDS-ACTION")},
				{gtaskstest.Props{"due": "2026-12-05T00:00:00.000Z"}, kept("SUMMARY:Paint it", "DUE;VALUE=DATE:20261205", "STATUS:NEEDS-ACTION")},
				{gtaskstest.Props{"due": nil}, kept("SUMMARY:Paint it", "STATUS:NEEDS-ACTION")},
			},
		},
		{
			"done already", todo("SUMMARY:x", "STATUS:COMPLETED", "COMPLETED:20261130T080000Z"),
			gtaskstest.Props{"title": "x", "status": "completed", "completed": "2026-11-30T08:00:00Z"},
			[]step{{gtaskstest.Props{"title": "y"}, todo("SUMMARY:y", "STATUS:COMPLETED", "COMPLETED:20261130T080000Z")}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := gtaskstest.Start(t, gtaskstest.Behaviour{})
			held := s.Add("chores")
			r := client(t, s, always).Remote("chores")
			made, err := r.Create(t.Context(), "one", tc.todo)
			if err != nil {
				t.Fatal(err)
			}
			if made.Content != tc.todo {
				t.Errorf("what was made came back as\n%s", made.Data)
			}
			task := held.Tasks()[string(made.Ref)]
			for name, want := range tc.held {
				if got := visible(text(task, name)); got != want {
					t.Errorf("the %s is %q, want %q", name, got, want)
				}
			}
			now := made.Content
			for _, one := range tc.steps {
				held.Put(string(made.Ref), one.put)
				items, err := r.Fetch(t.Context(), []itemsync.Ref{made.Ref})
				if err != nil {
					t.Fatal(err)
				}
				var owed bool
				if now, owed = r.Whole(now, items[0].Content); owed || !(ical.Rules{}).Same(now, one.want) {
					t.Fatalf("after %v it is\n%s\nwant\n%s (owed: %v)", one.put, now.Data, one.want.Data, owed)
				}
			}
		})
	}
	s := gtaskstest.Start(t, gtaskstest.Behaviour{})
	s.Add("chores")
	event := itemsync.Content{Type: mediatype.Calendar, Data: strings.ReplaceAll(todo("DTSTART:20261203T100000Z").Data, "VTODO", "VEVENT")}
	if _, err := client(t, s, always).Remote("chores").Create(t.Context(), "one", event); !errors.Is(err, itemsync.ErrRefused) {
		t.Errorf("an event was made: %v", err)
	}
}

// engine syncs the list of r, whose todos are kept in store.
func engine(t *testing.T, r itemsync.Remote, store itemsync.Store) *itemsync.Engine {
	t.Helper()
	return engineOf(t, "id", r, store)
}

// engineOf is an engine whose IDs begin with prefix.
func engineOf(t *testing.T, prefix string, r itemsync.Remote, store itemsync.Store) *itemsync.Engine {
	t.Helper()
	e, err := itemsync.New(itemsync.Config{
		Remote: r, Store: store, Rules: ical.Rules{}, Events: itemsynctest.Quiet{}, NewID: itemsynctest.Counter(prefix), Now: always, After: time.After, Retry: itemsynctest.Retry(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// Google has the next time of a todo that repeats, and gets the one after it
// once that is done, on either side.
func TestATodoThatRepeatsGoesOn(t *testing.T) {
	s := gtaskstest.Start(t, gtaskstest.Behaviour{})
	held := s.Add("chores")
	store := itemsynctest.NewStore()
	e := engine(t, client(t, s, always).Remote("chores"), store)
	first := todo("SUMMARY:Water", "DUE;TZID=Europe/Berlin:20261203T180000", "RRULE:FREQ=WEEKLY;COUNT=3")
	id, err := e.Create(t.Context(), first)
	if err != nil {
		t.Fatal(err)
	}
	sync := func() (itemsync.Content, string, gtaskstest.Props) {
		t.Helper()
		if err := e.Sync(t.Context()); err != nil {
			t.Fatal(err)
		}
		records, err := itemsynctest.Records(t.Context(), store)
		if err != nil {
			t.Fatal(err)
		}
		for ref, task := range held.Tasks() {
			return *records[id].Shown(), ref, task
		}
		t.Fatal("the task is gone")
		return itemsync.Content{}, "", nil
	}
	expect := func(now itemsync.Content, task gtaskstest.Props, due, status string) {
		t.Helper()
		if text(task, "due") != due+"T00:00:00.000Z" || text(task, "status") != status || !strings.Contains(now.Data, "RRULE:FREQ=WEEKLY;COUNT=3") {
			t.Fatalf("Google has %v, want it due %s and %s; here is\n%s", task, due, status, now.Data)
		}
	}
	now, ref, task := sync()
	expect(now, task, "2026-12-03", "needsAction")
	done := gtaskstest.Props{"status": "completed", "completed": "2026-12-03T17:00:00.000Z"}
	held.Put(ref, done)
	now, _, task = sync()
	expect(now, task, "2026-12-10", "needsAction")
	here, err := ical.ItemTodo(now, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	here.Finish(today)
	next, err := ical.WithTodo(now, time.UTC, here, today)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Edit(t.Context(), id, now, next); err != nil {
		t.Fatal(err)
	}
	now, _, task = sync()
	expect(now, task, "2026-12-17", "needsAction")
	held.Put(ref, done)
	now, _, task = sync()
	expect(now, task, "2026-12-17", "completed")
}

func TestOnlyWhatChangedIsRead(t *testing.T) {
	s := gtaskstest.Start(t, gtaskstest.Behaviour{})
	held := s.Add("chores")
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		held.Put(id, gtaskstest.Props{"title": id})
	}
	held.Put("a", gtaskstest.Props{"status": "completed", "hidden": true})
	for range 9 {
		held.Put("f", gtaskstest.Props{"title": "last"})
	}
	now := today
	r := client(t, s, func() time.Time { return now }).Remote("chores")
	look := func(since itemsync.Token, complete bool, changed, removed int) itemsync.Token {
		t.Helper()
		ch, err := r.Changes(t.Context(), since)
		if err != nil || ch.Complete != complete || len(ch.Changed) < changed || len(ch.Changed) > changed+3 || len(ch.Removed) != removed {
			t.Fatalf("%+v, %v; want %d changed, %d removed, complete: %v", ch, err, changed, removed, complete)
		}
		return ch.Next
	}
	token := look("", true, 6, 0)
	for range 9 {
		held.Put("b", gtaskstest.Props{"title": "again"})
	}
	held.Delete("c")
	token = look(token, false, 1, 1)
	held.Delete("d")
	held.Forget()
	now = now.Add(25 * time.Hour)
	look(token, true, 4, 0)
}

func TestTheListsOfAnAccount(t *testing.T) {
	s := gtaskstest.Start(t, gtaskstest.Behaviour{Page: 1})
	s.Add("a")
	s.Add("b")
	lists, err := client(t, s, always).Lists(t.Context())
	if err != nil || len(lists) != 2 || lists[0] != (gtasks.List{ID: "a", Name: "a"}) || lists[1].ID != "b" {
		t.Errorf("the lists are %+v, %v", lists, err)
	}
	c := client(t, s, always)
	made, err := c.Make(t.Context(), "Home")
	if err != nil || made.Name != "Home" {
		t.Fatalf("made %+v, %v", made, err)
	}
	if err := errors.Join(c.Rename(t.Context(), "a", "Work"), c.Remove(t.Context(), "b")); err != nil {
		t.Fatal(err)
	}
	if got, want := s.Names(), map[string]string{"a": "Work", made.ID: "Home"}; !maps.Equal(got, want) {
		t.Errorf("the lists are %v, want %v", got, want)
	}
	if err := c.Remove(t.Context(), "b"); !errors.Is(err, dav.ErrNotFound) {
		t.Errorf("removed twice: %v", err)
	}
	s.Decide(func(*http.Request) davtest.Fate { return davtest.Fate{Status: http.StatusUnauthorized} })
	if _, err := client(t, s, always).Lists(t.Context()); !errors.Is(err, dav.ErrUnauthorized) {
		t.Errorf("without a sign-in: %v", err)
	}
}
