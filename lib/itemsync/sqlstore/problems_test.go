package sqlstore

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/itemsync/standing"
	"github.com/stubbedev/lys/lib/sqlitedb/sqlitedbtest"
)

func TestAProblemIsNotedUntilItIsSettled(t *testing.T) {
	db := database(t)
	for _, name := range []string{"work", "home"} {
		open(t, db, name, shown{})
	}
	p := Problems{db}
	at := time.Unix(1000, 0)
	copied := Problem{Kind: standing.Copied, Collection: "work", Item: "a", Copy: "b", Title: "Plan", At: at}
	revived := Problem{Kind: standing.Revived, Collection: "home", Item: "c", At: at}
	if err := p.Add(t.Context(), copied, revived); err != nil {
		t.Fatal(err)
	}
	copied.ID, revived.ID = 1, 2
	if all, err := p.Last(t.Context(), 10); err != nil || !slices.Equal(all, []Problem{revived, copied}) {
		t.Fatalf("problems: %+v, %v", all, err)
	}
	if got, err := p.Get(t.Context(), 1); err != nil || got != copied {
		t.Errorf("one of them: %+v, %v", got, err)
	}
	for range 2 {
		if err := p.Settle(t.Context(), 1); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := p.Get(t.Context(), 1); !errors.Is(err, ErrSettled) {
		t.Errorf("one that is settled: %v", err)
	}
	if err := Forget(t.Context(), db, "home"); err != nil {
		t.Fatal(err)
	}
	if left, err := p.Last(t.Context(), 10); err != nil || len(left) != 0 {
		t.Errorf("of a collection that is gone: %+v, %v", left, err)
	}
}

func TestWhatAServerRefusesIsAProblemUntilItTakesIt(t *testing.T) {
	db := database(t)
	open(t, db, "work", shown{})
	p := Problems{db}
	set := func(want bool, problems ...Problem) {
		t.Helper()
		if changed, err := p.SetRefused(t.Context(), "work", problems); err != nil || changed != want {
			t.Errorf("changed: %v, %v", changed, err)
		}
	}
	holds := func(want string) {
		t.Helper()
		all, err := p.Last(t.Context(), 10)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, p := range all {
			out = append(out, string(p.Item)+":"+p.Said)
		}
		slices.Sort(out)
		if got := strings.Join(out, " "); got != want {
			t.Errorf("problems: %s, want %s", got, want)
		}
	}
	set(false)
	set(true, Problem{Item: "a", Said: "no"}, Problem{Item: "b", Said: "never"})
	set(false, Problem{Item: "a", Said: "no"}, Problem{Item: "b", Said: "never"})
	if err := p.Add(t.Context(), Problem{Kind: standing.Copied, Collection: "work", Item: "a", Said: "copied"}); err != nil {
		t.Fatal(err)
	}
	set(true, Problem{Item: "a", Said: "still no"})
	holds("a:copied a:still no")
	set(true)
	holds("a:copied")
}

func TestProblemsAreReadByTheirIndexes(t *testing.T) {
	db := database(t)
	for _, tt := range []struct {
		query string
		args  []any
		want  string
	}{
		{problemSQL, []any{1}, "p USING INTEGER PRIMARY KEY"},
		{refusedLeftSQL, []any{"work", `["1"]`}, "sync_problems USING COVERING INDEX sync_problems_refused"},
		{problemsSQL, []any{5}, "c USING INTEGER PRIMARY KEY"},
	} {
		plan := sqlitedbtest.Plan(t, db.Write, tt.query, tt.args...)
		if !strings.Contains(plan, tt.want) || strings.Contains(plan, "TEMP B-TREE") {
			t.Errorf("%s\n%s\nwant %s", tt.query, plan, tt.want)
		}
	}
}
