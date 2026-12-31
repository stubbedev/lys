package store

import (
	"reflect"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
)

func TestTheChangesOfASessionAreSummedOverIt(t *testing.T) {
	s := fresh(t)
	one := session(t, s, "one")
	own := func(root string) func(*Session) {
		return func(x *Session) {
			x.Parent = "one"
			if root != "" {
				x.Worktree = &agentsapi.Worktree{Root: root}
			}
		}
	}
	session(t, s, "beside", own(""))
	session(t, s, "copy", own("/copy"))
	session(t, s, "other")
	did := func(id agentsapi.SessionID, details ...agentsapi.Detail) agentsapi.MessageID {
		parts := make([]agentsapi.Part, len(details))
		for i, d := range details {
			parts[i] = agentsapi.Result{Status: agentsapi.StatusOK, Detail: d}
		}
		return add(t, s, id, message(agentsapi.KindResults, parts...)).ID
	}
	did("one", agentsapi.Detail{Path: "/b", Added: 2}, agentsapi.Detail{Path: "/read"}, agentsapi.Detail{Path: "/b", Added: 1, Removed: 4})
	results := did("one")
	check(t, s.Write(t.Context(), []agentsapi.What{agentsapi.PartSet{Message: results, Part: agentsapi.Result{Detail: agentsapi.Detail{
		Added: 3, Removed: 3, Changed: []agentsapi.ChangedFile{{Path: "/a", Added: 1, Removed: 1}, {Path: "/b", Added: 2, Removed: 2}},
	}}}}))
	did("beside", agentsapi.Detail{Path: "/c", Removed: 1})
	did("copy", agentsapi.Detail{Path: "/copy/a", Added: 1})
	did("other", agentsapi.Detail{Path: "/b", Added: 9})
	want := []agentsapi.ChangedFile{{Path: "/a", Added: 1, Removed: 1}, {Path: "/b", Added: 5, Removed: 6}, {Path: "/c", Removed: 1}}
	if got := must(s.ChangedFiles(t.Context(), "one"))(t); !reflect.DeepEqual(got, want) {
		t.Errorf("it changed %+v, want %+v", got, want)
	}
	if got := must(s.ChangedFiles(t.Context(), "copy"))(t); !reflect.DeepEqual(got, []agentsapi.ChangedFile{{Path: "/copy/a", Added: 1}}) {
		t.Errorf("the one in a copy changed %+v", got)
	}
	one = must(s.AddRewind(t.Context(), one, Rewind{Restored: agentsapi.RestoreBoth}))(t)
	check(t, s.DropMessages(t.Context(), one, results))
	if got := must(s.ChangedFiles(t.Context(), "one"))(t); len(got) != 2 || got[0] != (agentsapi.ChangedFile{Path: "/b", Added: 3, Removed: 4}) {
		t.Errorf("after going back it changed %+v", got)
	}
}

func TestAnOlderStoreKnowsWhatItsSessionsChanged(t *testing.T) {
	s, today := openedBefore(t, "TABLE changes")
	session(t, s, "one")
	id := add(t, s, "one", message(agentsapi.KindResults)).ID
	for i, part := range []string{
		`{"kind":"result","value":{"detail":{"path":"/a","added":2}}}`, `{"kind":"result","value":{"detail":{"path":"/a","removed":1}}}`,
		`{"kind":"result","value":{"detail":{"path":"/read"}}}`, `{"kind":"result","value":{"detail":{"added":3}}}`,
	} {
		_, err := s.db.Write.Exec(partSetSQL, id, i, part)
		check(t, err)
	}
	if got := must(today().ChangedFiles(t.Context(), "one"))(t); !reflect.DeepEqual(got, []agentsapi.ChangedFile{{Path: "/a", Added: 2, Removed: 1}}) {
		t.Errorf("it changed %+v", got)
	}
}
