package store

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/sqlitedb/sqlitedbtest"
)

func history(t *testing.T, s *Store, req agentsapi.HistoryOf) string {
	t.Helper()
	var out []string
	for _, p := range must(s.PromptHistory(t.Context(), req))(t) {
		if p.Command {
			p.Text = "$" + p.Text
		}
		out = append(out, p.Text)
	}
	return strings.Join(out, " ")
}

func TestTheHistoryIsWhatTheUserSaidLatestFirst(t *testing.T) {
	s := fresh(t)
	for _, id := range []agentsapi.SessionID{"one", "two", "gone"} {
		session(t, s, id)
	}
	session(t, s, "agent", func(x *Session) { x.Parent = "one" })
	check(t, s.AddSession(t.Context(), Session{ID: "else", Workspace: must(s.OpenWorkspace(t.Context(), "v", "/v", start))(t).ID}))
	say := func(id agentsapi.SessionID, kind agentsapi.Kind, parts ...agentsapi.Part) agentsapi.MessageID {
		return add(t, s, id, message(kind, parts...)).ID
	}
	text := func(text string) agentsapi.Part { return agentsapi.Text{Text: text} }
	say("one", agentsapi.KindPrompt, text("first"))
	say("one", agentsapi.KindAnswer, text("answer"))
	say("one", agentsapi.KindNote, text("note"))
	say("one", agentsapi.KindPrompt, agentsapi.File{Name: "a.png", MIME: mediatype.PNG, Data: []byte{1}}, text("ls"))
	say("two", agentsapi.KindCommand, agentsapi.Ran{Command: "ls", Output: "a.go"})
	say("two", agentsapi.KindPrompt, text("first"))
	say("two", agentsapi.KindPrompt, agentsapi.File{Name: "b.png", MIME: mediatype.PNG})
	say("agent", agentsapi.KindPrompt, text("of an agent"))
	say("else", agentsapi.KindPrompt, text("elsewhere"))
	say("gone", agentsapi.KindPrompt, text("deleted"))
	check(t, s.TrashSessions(t.Context(), []agentsapi.SessionID{"gone"}, start))
	taken := say("one", agentsapi.KindPrompt, text("taken back"))
	one := must(s.AddRewind(t.Context(), must(s.Session(t.Context(), "one"))(t).Session, Rewind{Restored: agentsapi.RestoreConversation}))(t)
	check(t, s.DropMessages(t.Context(), one, taken))
	for want, req := range map[string]agentsapi.HistoryOf{
		"first $ls ls": {Workspace: "w"}, "first $ls": {Workspace: "w", Limit: 2}, "ls first": {Workspace: "w", Session: "one"},
		"elsewhere": {Workspace: "v"}, "": {Workspace: "w", Session: "agent"},
	} {
		if got := history(t, s, req); got != want {
			t.Errorf("of %+v there is %q, want %q", req, got, want)
		}
	}
}

func TestTheHistoryGoesPastManyRepeats(t *testing.T) {
	s := fresh(t)
	session(t, s, "one")
	add(t, s, "one", message(agentsapi.KindPrompt, agentsapi.Text{Text: "old"}))
	for range historyPage + 1 {
		add(t, s, "one", message(agentsapi.KindPrompt, agentsapi.Text{Text: "go on"}))
	}
	if got := history(t, s, agentsapi.HistoryOf{Workspace: "w"}); got != "go on old" {
		t.Errorf("there is %q", got)
	}
}

// openedBefore is a store as it was before the step whose schema has said in
// it, and what makes it one of today.
func openedBefore(t *testing.T, said string) (*Store, func() *Store) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "agents.db")
	db, err := sqlitedb.Open(t.Context(), sqlitedb.Config{Path: path, Migrations: sqlitedbtest.Before(t, migrations, said)})
	check(t, err)
	s := over(db)
	return s, func() *Store {
		t.Helper()
		check(t, s.Close())
		s = opened(t, path)
		return s
	}
}

func TestAnOlderStoreHasAHistoryToo(t *testing.T) {
	s, today := openedBefore(t, "COLUMN said")
	session(t, s, "one")
	session(t, s, "agent", func(x *Session) { x.Parent = "one" })
	for i, m := range []struct{ session, kind string }{{"one", "prompt"}, {"one", "answer"}, {"agent", "prompt"}} {
		_, err := s.db.Write.Exec(`INSERT INTO messages (id, session, kind, provider, model, created, open) VALUES (?, ?, ?, '', '', 0, 0)`, i+1, m.session, m.kind)
		check(t, err)
		check(t, setPart(t.Context(), s.db.Write, agentsapi.MessageID(i+1), 0, agentsapi.Text{Text: fmt.Sprint(m.session, "-", m.kind)}))
	}
	if got := history(t, today(), agentsapi.HistoryOf{Workspace: "w"}); got != "one-prompt" {
		t.Errorf("there is %q", got)
	}
}
