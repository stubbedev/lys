package gtasks_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dav/davtest"
	"github.com/stubbedev/lys/lib/gtasks/gtaskstest"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
)

// marked is how many of the tasks have more in their notes than shows.
func marked(l *gtaskstest.List) int {
	n := 0
	for _, task := range l.Tasks() {
		if notes := text(task, "notes"); notes != visible(notes) {
			n++
		}
	}
	return n
}

// asked counts the requests of a method since the last call.
func asked(s *gtaskstest.Server, method string) int {
	n := 0
	for _, r := range s.Requests() {
		if strings.HasPrefix(r, method+" ") {
			n++
		}
	}
	return n
}

// only is the one task of a list.
func only(t *testing.T, l *gtaskstest.List) (id string, task gtaskstest.Props) {
	t.Helper()
	all := l.Tasks()
	if len(all) != 1 {
		t.Fatalf("Google has %v, want one task", all)
	}
	for id, task = range all {
		break
	}
	return id, task
}

func cut(s *gtaskstest.Server, method string, fate davtest.Fate) {
	s.Decide(davtest.Once(func(r *http.Request) bool { return r.Method == method }, fate))
}

// Wherever a sync is stopped while a task is made, what is left is at worst a
// marker, which goes once the task is known.
func TestATaskIsMarkedOnlyUntilItIsRecorded(t *testing.T) {
	for _, tc := range []struct {
		name   string
		method string
		fate   davtest.Fate
		// tasks and marks are what is there after the sync that was stopped.
		tasks, marks int
	}{
		{name: "nothing stops it", tasks: 1},
		{"before it is made", http.MethodPost, davtest.Fate{Drop: true}, 0, 0},
		{"before the answer", http.MethodPost, davtest.Fate{Lose: true}, 1, 1},
		{"before the marker is taken off", http.MethodPatch, davtest.Fate{Drop: true}, 1, 1},
		{"before the answer to that", http.MethodPatch, davtest.Fate{Lose: true}, 1, 0},
	} {
		for _, restarted := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, restarted: %v", tc.name, restarted), func(t *testing.T) {
				s := gtaskstest.Start(t, gtaskstest.Behaviour{})
				list := s.Add("chores")
				now := today
				r := client(t, s, func() time.Time { return now }).Remote("chores")
				store := itemsynctest.NewStore()
				e := engine(t, r, store)
				id, err := e.Create(t.Context(), todo("SUMMARY:Shop", "DESCRIPTION:milk"))
				if err != nil {
					t.Fatal(err)
				}
				if tc.method != "" {
					cut(s, tc.method, tc.fate)
				}
				if err := e.Sync(t.Context()); (err != nil) != (tc.method != "") {
					t.Fatalf("the sync: %v", err)
				}
				if tasks, marks := len(list.Tasks()), marked(list); tasks != tc.tasks || marks != tc.marks {
					t.Errorf("once stopped there are %d tasks and %d markers, want %d and %d", tasks, marks, tc.tasks, tc.marks)
				}
				if restarted {
					e = engine(t, r, store)
					now = now.Add(25 * time.Hour)
				}
				if err := e.Retry(t.Context()); err != nil {
					t.Fatal(err)
				}
				itemsynctest.Sync(t, e)
				if _, task := only(t, list); text(task, "notes") != "milk" {
					t.Errorf("the notes are %q", text(task, "notes"))
				}
				records, err := itemsynctest.Records(t.Context(), store)
				if err != nil || len(records) != 1 || records[id].Edit != nil {
					t.Errorf("here there is %v, %v", records, err)
				}
				asked(s, http.MethodPatch)
				now = now.Add(25 * time.Hour)
				itemsynctest.Sync(t, e)
				if n := asked(s, http.MethodPatch); n != 0 {
					t.Errorf("%d tasks are written again", n)
				}
			})
		}
	}
}

func TestAChangeTakesTheMarkerWithIt(t *testing.T) {
	s := gtaskstest.Start(t, gtaskstest.Behaviour{})
	list, store := s.Add("chores"), itemsynctest.NewStore()
	e := engine(t, client(t, s, always).Remote("chores"), store)
	was := todo("SUMMARY:Shop", "DESCRIPTION:milk")
	id, err := e.Create(t.Context(), was)
	if err != nil {
		t.Fatal(err)
	}
	cut(s, http.MethodPatch, davtest.Fate{Drop: true})
	if err := e.Sync(t.Context()); err == nil || marked(list) != 1 {
		t.Fatalf("%d markers, %v", marked(list), err)
	}
	if _, err := e.Edit(t.Context(), id, was, todo("SUMMARY:Shop today", "DESCRIPTION:milk")); err != nil {
		t.Fatal(err)
	}
	asked(s, http.MethodPatch)
	itemsynctest.Sync(t, e)
	if _, task := only(t, list); text(task, "notes") != "milk" || text(task, "title") != "Shop today" {
		t.Errorf("Google has %v", task)
	}
	if n := asked(s, http.MethodPatch); n != 1 {
		t.Errorf("it was written %d times", n)
	}
}

func TestTheMarkersOfManyGoSomeAtATime(t *testing.T) {
	s := gtaskstest.Start(t, gtaskstest.Behaviour{})
	list := s.Add("chores")
	e := engine(t, client(t, s, always).Remote("chores"), itemsynctest.NewStore())
	const many = 70
	contents := make([]itemsync.Content, many)
	for i := range contents {
		contents[i] = todo(fmt.Sprintf("SUMMARY:%d", i))
	}
	if _, err := e.CreateAll(t.Context(), contents...); err != nil {
		t.Fatal(err)
	}
	left := many
	for range many {
		itemsynctest.Sync(t, e)
		n := asked(s, http.MethodPatch)
		if left -= n; n > 50 || marked(list) != left {
			t.Fatalf("%d were written, and %d markers are left, want %d", n, marked(list), left)
		}
		if left == 0 {
			break
		}
	}
	if left != 0 || len(list.Tasks()) != many {
		t.Errorf("%d markers are left on %d tasks", left, len(list.Tasks()))
	}
}

// Another computer sees a task before the one that made it knows that it did.
// It leaves the marker, by which that one finds the task, but for one that
// nobody looks for any more.
func TestTheMarkerOfAnotherClientStaysWhileItIsAwaited(t *testing.T) {
	for name, tc := range map[string]struct {
		later time.Duration
		marks int
	}{"a day": {25 * time.Hour, 1}, "two months": {60 * 24 * time.Hour, 0}} {
		t.Run(name, func(t *testing.T) {
			s := gtaskstest.Start(t, gtaskstest.Behaviour{})
			list, now := s.Add("chores"), today
			r := client(t, s, func() time.Time { return now }).Remote("chores")
			own := engine(t, r, itemsynctest.NewStore())
			if _, err := own.Create(t.Context(), todo("SUMMARY:Shop", "DESCRIPTION:milk")); err != nil {
				t.Fatal(err)
			}
			cut(s, http.MethodPost, davtest.Fate{Lose: true})
			if err := own.Sync(t.Context()); err == nil {
				t.Fatal("the answer was not lost")
			}
			store := itemsynctest.NewStore()
			other := engineOf(t, "other", r, store)
			itemsynctest.Sync(t, other)
			records, err := itemsynctest.Records(t.Context(), store)
			if err != nil {
				t.Fatal(err)
			}
			for id, record := range records {
				if _, err := other.Edit(t.Context(), id, *record.Shown(), todo("SUMMARY:Shop", "DESCRIPTION:eggs")); err != nil {
					t.Fatal(err)
				}
			}
			itemsynctest.Sync(t, other)
			if _, task := only(t, list); visible(text(task, "notes")) != "eggs" || marked(list) != 1 {
				t.Fatalf("the other client made it %v", task)
			}
			now = now.Add(tc.later)
			itemsynctest.Sync(t, other)
			if marked(list) != tc.marks {
				t.Fatalf("%d markers after %s, want %d", marked(list), name, tc.marks)
			}
			if tc.marks == 0 {
				return
			}
			if err := own.Retry(t.Context()); err != nil {
				t.Fatal(err)
			}
			itemsynctest.Sync(t, own)
			if _, task := only(t, list); text(task, "notes") != "eggs" {
				t.Errorf("the notes are %q", text(task, "notes"))
			}
		})
	}
}
