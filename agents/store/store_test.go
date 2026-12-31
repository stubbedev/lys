package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/checkpoint"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/sqlitedb/sqlitedbtest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/textsearch"
	"github.com/stubbedev/lys/lib/xdg"
)

var start = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func opened(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func fresh(t *testing.T) *Store { return opened(t, filepath.Join(t.TempDir(), "agents.db")) }

func must[T any](v T, err error) func(*testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func session(t *testing.T, s *Store, id agentsapi.SessionID, change ...func(*Session)) agentsapi.Session {
	t.Helper()
	w := must(s.OpenWorkspace(t.Context(), "w", "/work", start))(t)
	out := Session{ID: id, Workspace: w.ID, Title: "New session", Approvals: agentsapi.ApproveByRules, Created: start, Updated: start}
	for _, c := range change {
		c(&out)
	}
	check(t, s.AddSession(t.Context(), out))
	return out.Session
}

func message(kind agentsapi.Kind, parts ...agentsapi.Part) Message {
	return Message{Kind: kind, Parts: parts, Created: start}
}

func add(t *testing.T, s *Store, id agentsapi.SessionID, m Message) Message {
	t.Helper()
	return must(s.AddMessage(t.Context(), id, m))(t)
}

func ids(sessions []agentsapi.Session) string {
	out := make([]string, len(sessions))
	for i, s := range sessions {
		out[i] = string(s.ID)
	}
	return strings.Join(out, " ")
}

func TestTheDataIsInTheUsersOwnDirectory(t *testing.T) {
	env := func(vars map[string]string) xdg.Env { return func(k string) string { return vars[k] } }
	if got, err := Dir(env(map[string]string{"HOME": "/home/u"})); err != nil || Path(got) != "/home/u/.local/share/lys-agents/agents.db" {
		t.Errorf("%s, %v", got, err)
	}
	if got, err := Dir(env(nil)); err == nil {
		t.Errorf("no home gave %s", got)
	}
}

func TestAWorkspaceIsOnePerRoot(t *testing.T) {
	s := fresh(t)
	a := must(s.OpenWorkspace(t.Context(), "a", "/a", start))(t)
	must(s.OpenWorkspace(t.Context(), "b", "/b", start.Add(time.Second)))(t)
	if a.Trusted || !a.Opened.Equal(start) {
		t.Errorf("a new workspace is %+v", a)
	}
	must(s.TrustWorkspace(t.Context(), "a", true))(t)
	again := must(s.OpenWorkspace(t.Context(), "other", "/a", start.Add(time.Minute)))(t)
	if again.ID != "a" || !again.Trusted || !again.Opened.Equal(start.Add(time.Minute)) {
		t.Errorf("opened again it is %+v", again)
	}
	if list := must(s.Workspaces(t.Context()))(t); len(list) != 2 || list[0].ID != "a" || list[1].ID != "b" {
		t.Errorf("listed %+v", list)
	}
	if got := must(s.Workspace(t.Context(), "b"))(t); got.Root != "/b" {
		t.Errorf("b is %+v", got)
	}
	_, err := s.Workspace(t.Context(), "gone")
	_, trust := s.TrustWorkspace(t.Context(), "gone", true)
	if !errors.Is(err, agentsapi.ErrNotFound) || !errors.Is(trust, agentsapi.ErrNotFound) {
		t.Errorf("no such workspace: %v, %v", err, trust)
	}
}

func TestASessionIsStoredWithItsSetup(t *testing.T) {
	s := fresh(t)
	one := session(t, s, "one", func(x *Session) { x.Unattended = true })
	if got := must(s.Session(t.Context(), "one"))(t); !reflect.DeepEqual(got, Session{Session: one, Unattended: true}) {
		t.Errorf("read %+v", got)
	}
	setup := Setup{System: []string{"be brief"}, Tools: []model.Tool{{Name: "read", Schema: map[string]any{"type": "object"}}}, Repeatable: []string{"read"}}
	check(t, s.SetSetup(t.Context(), "one", &setup))
	one.Title, one.Named, one.Todos = "Renamed", true, []agentsapi.Todo{{Text: "x", Status: agentsapi.TodoPending}}
	check(t, s.SetSession(t.Context(), one))
	if got := must(s.Session(t.Context(), "one"))(t); !reflect.DeepEqual(got, Session{Session: one, Unattended: true, Setup: &setup}) {
		t.Errorf("read %+v", got)
	}
	if _, err := s.Session(t.Context(), "gone"); !errors.Is(err, agentsapi.ErrNotFound) {
		t.Errorf("no such session: %v", err)
	}
}

func TestASessionThatNeverAskedStillNeverAsks(t *testing.T) {
	s, today := openedBefore(t, "$.approvals")
	never := session(t, s, "never", func(x *Session) { x.Approvals = "all" })
	rules := session(t, s, "rules")
	s = today()
	for _, want := range []agentsapi.Session{never, rules} {
		if want.ID == never.ID {
			want.Approvals = agentsapi.ApproveAll
		}
		if got := must(s.Session(t.Context(), want.ID))(t); !reflect.DeepEqual(got.Session, want) {
			t.Errorf("read %+v", got)
		}
	}
}

func TestSessionsAreListedAndFound(t *testing.T) {
	s := fresh(t)
	must(s.OpenWorkspace(t.Context(), "v", "/other", start))(t)
	for i, title := range []string{"Fix the parser", "Parser tests", "Größe messen", "fix colours"} {
		session(t, s, agentsapi.SessionID(fmt.Sprintf("s%d", i)), func(x *Session) {
			x.Title, x.Updated = title, start.Add(time.Duration(i/2)*time.Hour)
			if i == 3 {
				x.Workspace = "v"
			}
		})
	}
	session(t, s, "child", func(x *Session) { x.Parent, x.Title, x.Updated = "s0", "parser child", start.Add(time.Hour*9) })
	list := func(req agentsapi.ListSessions) string { return ids(must(s.Sessions(t.Context(), req))(t)) }
	for _, tc := range []struct {
		want string
		req  agentsapi.ListSessions
	}{
		{"s3 s2 s1 s0", agentsapi.ListSessions{}},
		{"s3 s2", agentsapi.ListSessions{Limit: 2}},
		{"s1 s0", agentsapi.ListSessions{After: "s2"}},
		{"s2 s1 s0", agentsapi.ListSessions{Workspace: "w"}},
		{"s0", agentsapi.ListSessions{Workspace: "w", After: "s1"}},
	} {
		if got := list(tc.req); got != tc.want {
			t.Errorf("%+v lists %q, want %q", tc.req, got, tc.want)
		}
	}
	found := func(words string) string {
		t.Helper()
		f := must(s.SearchSessions(t.Context(), agentsapi.SearchSessions{Words: words}))(t)
		return strings.TrimSpace(ids(f.Sessions) + " " + f.Instead)
	}
	for words, want := range map[string]string{
		"PARSER": "s1 s0", "große messen": "s2", "fix": "s3 s0", "mess": "s2", `"OR *`: "", " ": "", "parsre": "s1 s0 parser", "arse": "s1 s0", "zebra": "",
	} {
		if got := found(words); got != want {
			t.Errorf("%q finds %q, want %q", words, got, want)
		}
	}
	if f := must(s.SearchSessions(t.Context(), agentsapi.SearchSessions{Words: "parser", Limit: 1}))(t); ids(f.Sessions) != "s1" {
		t.Errorf("one of two is %q", ids(f.Sessions))
	}
	if _, err := s.Sessions(t.Context(), agentsapi.ListSessions{After: "gone"}); !errors.Is(err, agentsapi.ErrNotFound) {
		t.Errorf("after no session: %v", err)
	}
	renamed := must(s.Session(t.Context(), "s1"))(t).Session
	renamed.Title = "Lexer"
	check(t, s.SetSession(t.Context(), renamed))
	if got := found("parser"); got != "s0" {
		t.Errorf("after a rename %q is found", got)
	}

	session(t, s, "s", nil...)
	for prefix, want := range map[string]error{"s1": nil, "chi": nil, "s": nil, "": agentsapi.ErrInvalid, "z": agentsapi.ErrNotFound} {
		if got, err := s.FindSession(t.Context(), prefix); !errors.Is(err, want) || err == nil && !strings.HasPrefix(string(got.ID), prefix) {
			t.Errorf("%q finds %q, %v", prefix, got.ID, err)
		}
	}
	check(t, s.DeleteSessions(t.Context(), []agentsapi.SessionID{"s"}))
	if _, err := s.FindSession(t.Context(), "s"); !errors.Is(err, agentsapi.ErrInvalid) {
		t.Errorf("a prefix of several finds %v", err)
	}
}

func TestADeletedSessionIsKeptApart(t *testing.T) {
	s, ctx := fresh(t), t.Context()
	session(t, s, "a")
	session(t, s, "b", func(x *Session) { x.Parent = "a" })
	session(t, s, "early", func(x *Session) { x.Parent = "a" })
	session(t, s, "other")
	check(t, s.TrashSessions(ctx, []agentsapi.SessionID{"early"}, start))
	check(t, s.TrashSessions(ctx, must(s.WithDescendants(ctx, "a"))(t), start.Add(time.Hour)))
	if d := must(s.DeletedSessions(ctx))(t); len(d) != 1 || d[0].Session.ID != "a" || !d[0].Deleted.Equal(start.Add(time.Hour)) {
		t.Errorf("deleted are %+v", d)
	}
	for name, req := range map[string]agentsapi.ListSessions{"all": {}, "of the workspace": {Workspace: "w"}} {
		if got := ids(must(s.Sessions(ctx, req))(t)); got != "other" {
			t.Errorf("%s: listed %q", name, got)
		}
	}
	if got := ids(must(s.SearchSessions(ctx, agentsapi.SearchSessions{Words: "new"}))(t).Sessions); got != "other" {
		t.Errorf("by title: found %q", got)
	}
	if _, err := s.Session(ctx, "a"); !errors.Is(err, agentsapi.ErrNotFound) {
		t.Errorf("it is read: %v", err)
	}
	if _, err := s.FindSession(ctx, "a"); !errors.Is(err, agentsapi.ErrNotFound) {
		t.Errorf("it is found: %v", err)
	}
	for id, want := range map[agentsapi.SessionID]error{"b": agentsapi.ErrInvalid, "other": agentsapi.ErrNotFound, "gone": agentsapi.ErrNotFound} {
		if err := s.RestoreSession(ctx, id); !errors.Is(err, want) {
			t.Errorf("%s comes back: %v", id, err)
		}
	}
	old := func(by time.Time) (out []agentsapi.SessionID) {
		for _, p := range must(s.Expired(ctx, by))(t) {
			out = append(out, p.Session)
		}
		return out
	}
	if got := old(start.Add(time.Hour)); !slices.Equal(got, []agentsapi.SessionID{"early", "b", "a"}) {
		t.Errorf("those that go are %v", got)
	}
	check(t, s.RestoreSession(ctx, "a"))
	if got := ids(must(s.Sessions(ctx, agentsapi.ListSessions{Parent: "a"}))(t)); got != "b" {
		t.Errorf("with it come back %q", got)
	}
	if got := old(start.Add(time.Hour)); !slices.Equal(got, []agentsapi.SessionID{"early"}) {
		t.Errorf("after that those that go are %v", got)
	}
}

func TestAllowancesAreOfTheirWorkspace(t *testing.T) {
	s, ctx := fresh(t), t.Context()
	must(s.OpenWorkspace(ctx, "w", "/work", start))(t)
	must(s.OpenWorkspace(ctx, "v", "/other", start))(t)
	makes := agentsapi.Grant{Rule: "make", Says: "Run make"}
	write := agentsapi.Grant{Rule: "write", Folders: []string{"/a", "/b"}, Says: "Write"}
	check(t, s.AddAllowances(ctx, "w", []agentsapi.Allowance{{ID: "1", Grant: makes}, {ID: "2", Grant: write}}))
	check(t, s.AddAllowances(ctx, "w", []agentsapi.Allowance{{ID: "3", Grant: makes}}))
	check(t, s.AddAllowances(ctx, "v", []agentsapi.Allowance{{ID: "4", Grant: makes}}))
	has := func(id agentsapi.WorkspaceID, want ...agentsapi.Allowance) {
		t.Helper()
		if got := must(s.Allowances(ctx, id))(t); !reflect.DeepEqual(got, want) {
			t.Errorf("%s allows %+v, want %+v", id, got, want)
		}
	}
	has("w", agentsapi.Allowance{ID: "2", Grant: write}, agentsapi.Allowance{ID: "1", Grant: makes})
	check(t, s.DropAllowance(ctx, "v", "1"))
	check(t, s.DropAllowance(ctx, "w", "1"))
	has("w", agentsapi.Allowance{ID: "2", Grant: write})
	must(s.TrustWorkspace(ctx, "w", true))(t)
	has("w", agentsapi.Allowance{ID: "2", Grant: write})
	must(s.TrustWorkspace(ctx, "w", false))(t)
	has("w")
	has("v", agentsapi.Allowance{ID: "4", Grant: makes})
}

func TestDeletingASessionLeavesNothingOfIt(t *testing.T) {
	s := fresh(t)
	session(t, s, "a")
	session(t, s, "b", func(x *Session) { x.Parent = "a" })
	session(t, s, "c", func(x *Session) { x.Parent = "b" })
	session(t, s, "other")
	for _, id := range []agentsapi.SessionID{"a", "c", "other"} {
		m := add(t, s, id, message(agentsapi.KindAnswer))
		check(t, s.Write(t.Context(), []agentsapi.What{
			agentsapi.PartSet{Message: m.ID, Part: agentsapi.Text{}}, agentsapi.PartGrown{Message: m.ID, Text: "x"},
		}))
		check(t, s.SetSeen(t.Context(), id, "/f", "1"))
	}
	if got := must(s.WithDescendants(t.Context(), "a"))(t); !slices.Equal(got, []agentsapi.SessionID{"a", "b", "c"}) {
		t.Errorf("a and what it started are %v", got)
	}
	check(t, s.DeleteSessions(t.Context(), []agentsapi.SessionID{"a"}))
	for table, want := range map[string]int{"sessions": 1, "session_titles": 1, "messages": 1, "parts": 1, "deltas": 1, "seen": 1} {
		var n int
		if err := s.db.Read.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil || n != want {
			t.Errorf("%d rows left in %s (%v), want %d", n, table, err, want)
		}
	}
}

func TestAnAnswerIsReadAsItWasStreamed(t *testing.T) {
	s := fresh(t)
	one := session(t, s, "one")
	add(t, s, "one", message(agentsapi.KindPrompt, agentsapi.File{Name: "p.png", MIME: "image/x", Data: []byte{0, 1}}, agentsapi.Text{Text: "hi"}))
	m := add(t, s, "one", message(agentsapi.KindAnswer))
	view := agentsapi.View{Session: one, Messages: []agentsapi.Message{m.Message}}
	apply := func(changes ...agentsapi.What) {
		t.Helper()
		check(t, s.Write(t.Context(), changes))
		for _, c := range changes {
			check(t, view.Apply(agentsapi.Event{Cursor: agentsapi.Cursor{Seq: view.Cursor.Seq + 1}, What: c}))
		}
		got, more, err := s.Messages(t.Context(), agentsapi.ListMessages{Session: "one"})
		if err != nil || more || len(got) != 2 {
			t.Fatalf("%d messages, more %v, %v", len(got), more, err)
		}
		if want := view.Messages[0].Parts; len(got[1].Parts) != len(want) || len(want) > 0 && !reflect.DeepEqual(got[1].Parts, want) {
			t.Errorf("read %+v, want %+v", got[1].Parts, want)
		}
	}
	grown := func(index, offset int, text string) agentsapi.What {
		return agentsapi.PartGrown{Message: m.ID, Index: index, Offset: offset, Text: text}
	}
	set := func(index int, p agentsapi.Part) agentsapi.What {
		return agentsapi.PartSet{Message: m.ID, Index: index, Part: p}
	}
	apply(set(0, agentsapi.Reasoning{}), grown(0, 0, "Hm"))
	apply(agentsapi.MessageCleared{Message: m.ID})
	apply(set(0, agentsapi.Text{}), grown(0, 0, "Grö"), grown(0, 4, "ße"))
	apply(set(1, agentsapi.Call{ID: "c", Tool: "read"}), grown(1, 0, `{"a":`))
	apply(grown(1, 5, `1}`), set(0, agentsapi.Text{Text: "Größer"}))

	m.Parts, m.Finish = view.Messages[0].Parts, &agentsapi.Finish{Reason: agentsapi.StopTools, Usage: agentsapi.Usage{Input: 5, Output: 2}, Cost: 9, Priced: 7, Took: time.Second}
	m.Model, m.Sent = agentsapi.ModelRef{Provider: "p", Model: "m"}, &model.Sent{Origin: "o", Content: json.RawMessage(`[1]`)}
	one.Cost, one.Updated = 9, start.Add(time.Hour)
	check(t, s.Finish(t.Context(), one, m))
	got := must(s.History(t.Context(), "one"))(t)
	if !reflect.DeepEqual(got[1].Finish, m.Finish) || !reflect.DeepEqual(got[1].Sent, m.Sent) {
		t.Errorf("finished as %+v with %+v", got[1].Finish, got[1].Sent)
	}
	if stored := must(s.Session(t.Context(), "one"))(t); stored.Cost != 9 || !stored.Updated.Equal(one.Updated) {
		t.Errorf("the session is %+v", stored)
	}
	spent := must(s.Spent(t.Context(), start, start.Add(time.Minute)))(t)
	want := []Spent{{At: start.Add(time.Second), Session: "one", Model: m.Model, Spending: m.Finish.Spending, Took: time.Second}}
	if !reflect.DeepEqual(spent, want) {
		t.Errorf("spent %+v, want %+v", spent, want)
	}
	if later := must(s.Spent(t.Context(), start.Add(time.Minute), start.Add(time.Hour)))(t); len(later) != 0 {
		t.Errorf("spent %+v later", later)
	}
	if err := s.Write(t.Context(), []agentsapi.What{agentsapi.TurnEnded{}}); err == nil {
		t.Error("an event no message streams was stored")
	}
}

func TestAnOldTextIsNotLeftUnderANewPart(t *testing.T) {
	s := fresh(t)
	session(t, s, "one")
	m := add(t, s, "one", message(agentsapi.KindAnswer))
	check(t, s.Write(t.Context(), []agentsapi.What{
		agentsapi.PartSet{Message: m.ID, Part: agentsapi.Text{}},
		agentsapi.PartGrown{Message: m.ID, Text: "long and old"},
		agentsapi.PartSet{Message: m.ID, Part: agentsapi.Text{Text: "new"}},
	}))
	if got := must(s.History(t.Context(), "one"))(t); got[0].Text() != "new" {
		t.Errorf("read %q", got[0].Text())
	}
}

func TestMessagesComeInPages(t *testing.T) {
	s := fresh(t)
	session(t, s, "one")
	session(t, s, "two")
	var all []agentsapi.MessageID
	for i := range 5 {
		all = append(all, add(t, s, "one", message(agentsapi.KindPrompt, agentsapi.Text{Text: strconv.Itoa(i)})).ID)
		add(t, s, "two", message(agentsapi.KindPrompt, agentsapi.Text{Text: "other"}))
	}
	var got []agentsapi.MessageID
	before, more := agentsapi.MessageID(0), true
	for more {
		var page []Message
		var err error
		if page, more, err = s.Messages(t.Context(), agentsapi.ListMessages{Session: "one", Before: before, Limit: 2}); err != nil || len(page) == 0 {
			t.Fatalf("a page of %d, %v", len(page), err)
		}
		var ids []agentsapi.MessageID
		for _, m := range page {
			ids = append(ids, m.ID)
		}
		got, before = append(ids, got...), ids[0]
	}
	if !slices.Equal(got, all) {
		t.Errorf("paged %v, want %v", got, all)
	}
}

func TestAPageLeavesOutWhatItsFilesHold(t *testing.T) {
	s, ctx := fresh(t), t.Context()
	session(t, s, "one")
	session(t, s, "two")
	file := func(name string) agentsapi.File {
		return agentsapi.File{Name: name, MIME: mediatype.PNG, Data: []byte(name)}
	}
	light := func(name string) agentsapi.File {
		return agentsapi.File{Name: name, MIME: mediatype.PNG, Size: len(name)}
	}
	whole := agentsapi.Parts{file("a.png"), agentsapi.Text{Text: "look"}, agentsapi.Result{Call: "c", Status: agentsapi.StatusOK, Files: []agentsapi.File{file("b.png"), file("cc.png")}}}
	m := add(t, s, "one", message(agentsapi.KindResults, whole...))
	page, _, err := s.Messages(ctx, agentsapi.ListMessages{Session: "one"})
	want := agentsapi.Parts{light("a.png"), whole[1], agentsapi.Result{Call: "c", Status: agentsapi.StatusOK, Files: []agentsapi.File{light("b.png"), light("cc.png")}}}
	if err != nil || len(page) != 1 || !reflect.DeepEqual(page[0].Parts, want) {
		t.Errorf("a page of %+v, %v", page, err)
	}
	if history := must(s.History(ctx, "one"))(t); !reflect.DeepEqual(history[0].Parts, whole) {
		t.Errorf("the model is sent %+v", history[0].Parts)
	}
	for at, want := range map[agentsapi.FileRef]string{
		{Session: "one", Message: m.ID}:                  "a.png",
		{Session: "one", Message: m.ID, Part: 2, Nth: 1}: "cc.png",
		{Session: "one", Message: m.ID, Nth: 1}:          "",
		{Session: "one", Message: m.ID, Nth: -1}:         "",
		{Session: "one", Message: m.ID, Part: 1}:         "",
		{Session: "one", Message: m.ID, Part: 3}:         "",
		{Session: "one", Message: m.ID + 1}:              "",
		{Session: "two", Message: m.ID}:                  "",
	} {
		got, err := s.File(ctx, at)
		if want == "" && !errors.Is(err, agentsapi.ErrNotFound) || want != "" && (err != nil || !reflect.DeepEqual(got, file(want))) {
			t.Errorf("at %+v is %+v, %v", at, got, err)
		}
	}
}

func TestTheHistoryBeginsWithTheLatestSummary(t *testing.T) {
	s := fresh(t)
	one := session(t, s, "one")
	say := func(text string) agentsapi.MessageID {
		return add(t, s, "one", message(agentsapi.KindPrompt, agentsapi.Text{Text: text})).ID
	}
	sum := func(text string, keeps agentsapi.MessageID) {
		m := message(agentsapi.KindSummary, agentsapi.Text{Text: text})
		m.Keeps, m.Finish = keeps, &agentsapi.Finish{Reason: agentsapi.StopDone}
		must(s.AddSummary(t.Context(), one, m))(t)
	}
	read := func() string {
		var texts []string
		for _, m := range must(s.History(t.Context(), "one"))(t) {
			texts = append(texts, m.Text())
		}
		return strings.Join(texts, " ")
	}
	say("a")
	b := say("b")
	if got := read(); got != "a b" {
		t.Errorf("history %q", got)
	}
	sum("[a]", b)
	c := say("c")
	if got := read(); got != "[a] b c" {
		t.Errorf("folded once %q", got)
	}
	sum("[a b]", c)
	say("d")
	if got := read(); got != "[a b] c d" {
		t.Errorf("folded twice %q", got)
	}
}

func TestSeenFilesAreOfTheirSession(t *testing.T) {
	s := fresh(t)
	session(t, s, "one")
	session(t, s, "two")
	check(t, s.SetSeen(t.Context(), "one", "/f", "1"))
	check(t, s.SetSeen(t.Context(), "one", "/f", "2"))
	for _, tc := range []struct {
		id         agentsapi.SessionID
		path, want string
	}{{"one", "/f", "2"}, {"one", "/g", ""}, {"two", "/f", ""}} {
		if got := must(s.Seen(t.Context(), tc.id, tc.path))(t); got != tc.want {
			t.Errorf("%s saw %q of %s, want %q", tc.id, got, tc.path, tc.want)
		}
	}
}

func TestToolsThatResultsIntroduceAreKept(t *testing.T) {
	s := fresh(t)
	session(t, s, "one")
	m := add(t, s, "one", message(agentsapi.KindResults, agentsapi.Result{Call: "c", Status: agentsapi.StatusOK}))
	want := map[agentsapi.CallID][]string{"c": {"find"}}
	check(t, s.Introduce(t.Context(), m.ID, want))
	if got := must(s.History(t.Context(), "one"))(t)[0].Introduced; !reflect.DeepEqual(got, want) {
		t.Errorf("introduced %v", got)
	}
}

func TestWhatACrashLeftOpenIsClosed(t *testing.T) {
	call := func(id agentsapi.CallID) agentsapi.Call { return agentsapi.Call{ID: id, Tool: "shell", Args: `{}`} }
	path := filepath.Join(t.TempDir(), "agents.db")
	s := opened(t, path)
	answer := func(id agentsapi.SessionID, reason agentsapi.StopReason, parts ...agentsapi.Part) Message {
		one := session(t, s, id)
		m := message(agentsapi.KindAnswer)
		m = add(t, s, id, m)
		for i, p := range parts {
			check(t, s.Write(t.Context(), []agentsapi.What{agentsapi.PartSet{Message: m.ID, Index: i, Part: p}}))
		}
		m.Parts = parts
		if reason != "" {
			m.Finish = &agentsapi.Finish{Reason: reason}
			check(t, s.Finish(t.Context(), one, m))
		}
		return m
	}
	answer("writing", "", agentsapi.Text{Text: "I wi"}, call("a"))
	answer("ran", agentsapi.StopTools, call("a"), call("b"))
	answer("some", agentsapi.StopTools, call("a"), call("b"))
	add(t, s, "some", message(agentsapi.KindResults, agentsapi.Result{Call: "b", Status: agentsapi.StatusOK, Text: "kept"}))
	answer("cancelled", agentsapi.StopCancelled, call("a"))
	answer("done", agentsapi.StopDone, agentsapi.Text{Text: "bye"})
	closed := answer("closed", agentsapi.StopTools, call("a"))
	add(t, s, "closed", message(agentsapi.KindResults, agentsapi.Result{Call: "a", Status: agentsapi.StatusOK}))
	check(t, s.CloseCalls(t.Context(), closed.ID))
	check(t, s.Close())

	s = opened(t, path)
	lost := func(_ agentsapi.SessionID, c agentsapi.Call, ran bool) agentsapi.Result {
		return agentsapi.Result{Call: c.ID, Status: agentsapi.StatusUnknown, Text: strconv.FormatBool(ran)}
	}
	got := must(s.Recover(t.Context(), start.Add(time.Minute), lost))(t)
	if want := []agentsapi.SessionID{"writing", "ran", "some", "cancelled"}; !slices.Equal(got, want) {
		t.Errorf("recovered %v, want %v", got, want)
	}
	for id, want := range map[agentsapi.SessionID]struct {
		reason  agentsapi.StopReason
		results string
	}{
		"writing": {agentsapi.StopInterrupted, "a:false"}, "ran": {agentsapi.StopTools, "a:true b:true"}, "some": {agentsapi.StopTools, "b:kept a:true"},
		"cancelled": {agentsapi.StopCancelled, "a:false"}, "done": {agentsapi.StopDone, ""}, "closed": {agentsapi.StopTools, "a:"},
	} {
		history := must(s.History(t.Context(), id))(t)
		var results []string
		for _, m := range history[1:] {
			for _, p := range m.Parts {
				r := p.(agentsapi.Result)
				results = append(results, string(r.Call)+":"+r.Text)
			}
		}
		if history[0].Finish.Reason != want.reason || strings.Join(results, " ") != want.results {
			t.Errorf("%s ended for %q with %v, want %+v", id, history[0].Finish.Reason, results, want)
		}
	}
	if again := must(s.Recover(t.Context(), start, lost))(t); len(again) != 0 {
		t.Errorf("recovered %v again", again)
	}
}

func TestEveryQueryUsesItsIndex(t *testing.T) {
	if testbuild.Race {
		t.Skip("the plans share no memory between goroutines; the test gate checks them")
	}
	s := fresh(t)
	check(t, func() error {
		_, err := s.db.Write.Exec(`
		WITH RECURSIVE n (i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 20000)
		INSERT INTO workspaces (id, root, opened) SELECT 'w' || i, '/w' || i, i FROM n WHERE i <= 200;
		WITH RECURSIVE n (i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 20000)
		INSERT INTO sessions (id, workspace, parent, title, updated, unattended, session)
			SELECT 's' || i, 'w' || (i % 200 + 1), CASE WHEN i % 5 = 0 THEN 's' || (i - 1) END, 'title ' || i, i, 0, '{}' FROM n;
		WITH RECURSIVE n (i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 60000)
		INSERT INTO messages (session, kind, provider, model, created, keeps, open)
			SELECT 's' || (i % 300 + 1), 'answer', 'p', 'm', i, CASE WHEN i % 100 = 0 THEN i END, i % 9999 = 0 FROM n;
		INSERT INTO parts SELECT id, 0, '{}' FROM messages;
		INSERT INTO changes SELECT id, 0, '/f' || (id % 90), 1, 1 FROM messages WHERE id % 4 = 0;
		INSERT INTO deltas SELECT id, 0, 0, 'x' FROM messages WHERE id % 50 = 0;
		INSERT INTO seen SELECT session, 'f' || id, '1' FROM messages;
		WITH RECURSIVE n (i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 5000)
		INSERT INTO memories (id, scope, category, title, content, pinned, updated, uses) SELECT 'm' || i, 'p' || (i % 20), 'user', 'title ' || i, 'x', i % 50 = 0, i, i % 7 FROM n;
		INSERT INTO rewinds (session, restored, former, context) SELECT id, 'both', 0, 1 FROM sessions WHERE num <= 300;
		INSERT INTO checkpoints (workspace, message, files) SELECT s.workspace, m.id, 'f' FROM messages m JOIN sessions s ON s.id = m.session WHERE m.id % 3 = 0;
		INSERT INTO checkpoints (workspace, rewind, files) SELECT 'w1', id, 'f' FROM rewinds;
		UPDATE messages SET dropped = 1 WHERE id % 50 = 0;
		UPDATE messages SET said = 'w' || (id % 20) WHERE id % 3 = 0;
		INSERT INTO written SELECT session, 'f' || id, 'd' FROM messages;
		INSERT INTO consents SELECT id, 'lsp ' || num, 'd' FROM workspaces;
		INSERT INTO allowances (id, workspace, rule, folders, says) SELECT 'a' || num, 'w' || (num % 20 + 1), 'r' || num, 'null', 's' FROM sessions WHERE num <= 5000;
		UPDATE sessions SET deleted = num WHERE num % 50 = 7;
		INSERT INTO usage (at, session, provider, model, input, cache_read, cache_write, output, reasoning, cost, took)
			SELECT id, session, 'p', 'm', 1, 1, 1, 1, 1, 1, 1 FROM messages;`)
		return err
	}())
	const list = `[1,2]`
	for name, tc := range map[string]struct {
		query string
		args  []any
		want  []string
	}{
		"workspace open":        {workspaceOpenSQL, []any{"a", "/a", 1}, nil},
		"workspace trust":       {workspaceTrustSQL, []any{1, "w1"}, []string{"SEARCH workspaces USING INDEX workspaces_by_id (id=?)"}},
		"sessions of parent":    {sessionsOfParentSQL, []any{"s4", 0, 10}, []string{"SEARCH sessions USING INDEX sessions_by_parent (parent=? AND rowid>?)"}},
		"checkpoint add":        {checkpointAddSQL, []any{"w1", 1, 0, "f"}, nil},
		"checkpoint":            {checkpointSQL, []any{1}, []string{"SEARCH checkpoints USING INDEX checkpoints_by_message (message=?)"}},
		"checkpoints anywhere":  {checkpointsEverywhereSQL, []any{1, 10}, []string{"SEARCH checkpoints USING INTEGER PRIMARY KEY (rowid>?)"}},
		"of deleted message":    {`DELETE FROM checkpoints WHERE message = ?`, []any{1}, []string{"SEARCH checkpoints USING INDEX checkpoints_by_message (message=?)"}},
		"of deleted rewind":     {`DELETE FROM checkpoints WHERE rewind = ?`, []any{1}, []string{"SEARCH checkpoints USING INDEX checkpoints_by_rewind (rewind=?)"}},
		"rewinds of deleted":    {`DELETE FROM rewinds WHERE session = ?`, []any{"s1"}, []string{"SEARCH rewinds USING COVERING INDEX rewinds_by_session (session=?)"}},
		"places":                {placesSQL, []any{1, 10}, []string{"SEARCH workspaces USING INTEGER PRIMARY KEY (rowid>?)"}},
		"gone set":              {goneSetSQL, []any{1, "w1"}, []string{"SEARCH workspaces USING INDEX workspaces_by_id (id=?)"}},
		"rewind add":            {rewindAddSQL, []any{"s1", "both", 0, nil, 1}, nil},
		"rewind":                {rewindSQL, []any{1, "s1"}, []string{"SEARCH r USING INTEGER PRIMARY KEY (rowid=?)", "SEARCH c USING INDEX checkpoints_by_rewind (rewind=?)"}},
		"written add":           {writtenAddSQL, []any{"s1", "f", "d"}, nil},
		"written":               {writtenSQL, []any{`[["f","d"]]`, "s1"}, []string{"SCAN j VIRTUAL TABLE INDEX", "SEARCH w USING PRIMARY KEY (session=? AND path=? AND digest=?)"}},
		"written of deleted":    {`DELETE FROM written WHERE session = ?`, []any{"s1"}, []string{"SEARCH written USING PRIMARY KEY (session=?)"}},
		"checkpoints":           {checkpointsSQL, []any{"w1", 10}, []string{"SEARCH checkpoints USING INDEX checkpoints_by_workspace (workspace=?)"}},
		"checkpoints drop":      {checkpointsDropSQL, []any{list}, []string{"SEARCH checkpoints USING INTEGER PRIMARY KEY (rowid=?)"}},
		"said in":               {saidInSQL, []any{1, "s1"}, []string{"SEARCH messages USING INTEGER PRIMARY KEY (rowid=?)"}},
		"messages drop":         {messagesDropSQL, []any{1, "s1", 9}, []string{"messages_by_session (session=? AND dropped=? AND id>?)"}},
		"messages dropped":      {messagesDroppedSQL, []any{"s1", 9}, []string{"messages_by_session (session=? AND dropped>?)"}},
		"messages return":       {messagesReturnSQL, []any{"s1", 9}, []string{"messages_by_session (session=? AND dropped>?)"}},
		"messages forget":       {messagesForgetSQL, []any{"s1"}, []string{"messages_by_session (session=? AND dropped>?)"}},
		"seen drop":             {seenDropSQL, []any{"s1"}, []string{"SEARCH seen USING PRIMARY KEY (session=?)"}},
		"memory set":            {memorySetSQL, []any{"x", "p1", "user", "t", "c", 0, 1}, nil},
		"memory use":            {memoryUseSQL, []any{"m1", "p1"}, []string{"SEARCH memories USING INDEX memories_by_id (id=?)"}},
		"memory delete":         {memoryDeleteSQL, []any{"m1", "p1"}, []string{"SEARCH memories USING INDEX memories_by_id (id=?)"}},
		"memories":              {memoriesSQL, []any{"p1", 500}, []string{"SEARCH m USING INDEX memories_by_updated (scope=?)"}},
		"memories find":         {memoriesFindSQL, []any{`"title"`, "p1", 8}, nil},
		"memories trim":         {memoriesTrimSQL, []any{"p1", "m1", 500}, nil},
		"consent set":           {consentSetSQL, []any{"w1", "a", "b"}, nil},
		"consent":               {consentSQL, []any{"w1", "a"}, []string{"SEARCH consents USING PRIMARY KEY (workspace=? AND what=?)"}},
		"consents set":          {consentsSetSQL, []any{"w1", `{"a":"b"}`}, nil},
		"consents":              {consentsSQL, []any{"w1", `["a"]`}, []string{"SEARCH consents USING PRIMARY KEY (workspace=? AND what=?)"}},
		"deleted":               {deletedSQL, []any{10}, []string{"SEARCH sessions USING INDEX sessions_by_deleted (deleted>?)"}},
		"consents of":           {consentsOfSQL, []any{"w1"}, []string{"SEARCH consents USING PRIMARY KEY (workspace=?)"}},
		"workspace":             {workspaceSQL, []any{"w1"}, []string{"SEARCH workspaces USING INDEX workspaces_by_id (id=?)"}},
		"workspaces":            {workspacesSQL, []any{10}, []string{"SCAN workspaces USING INDEX workspaces_by_opened"}},
		"session add":           {sessionAddSQL, []any{"x", "w1", "", "t", 1, 0, "{}", nil}, nil},
		"session set":           {sessionSetSQL, []any{"t", 1, "{}", "s1"}, []string{"SEARCH sessions USING INDEX sessions_by_id (id=?)"}},
		"setup set":             {setupSetSQL, []any{"{}", "s1"}, []string{"SEARCH sessions USING INDEX sessions_by_id (id=?)"}},
		"off set":               {offSetSQL, []any{`["a"]`, "s1"}, []string{"SEARCH sessions USING INDEX sessions_by_id (id=?)"}},
		"session":               {sessionSQL, []any{"s1"}, []string{"SEARCH sessions USING INDEX sessions_by_id (id=?)"}},
		"by prefix":             {sessionsByPrefixSQL, []any{"s1", "s2"}, []string{"SEARCH sessions USING INDEX sessions_by_id (id>? AND id<?)"}},
		"sessions":              {sessionsSQL, []any{9, 9, 10}, []string{"SEARCH sessions USING INDEX sessions_by_updated (updated<?)"}},
		"sessions of workspace": {sessionsOfWorkspaceSQL, []any{"w1", 9, 9, 10}, []string{"SEARCH sessions USING INDEX sessions_by_workspace (workspace=? AND updated<?)"}},
		"sessions by title":     {sessionsByTitleSQL, []any{`"title"*`, 10}, []string{"SCAN t VIRTUAL TABLE INDEX", "SEARCH s USING INTEGER PRIMARY KEY (rowid=?)"}},
		"session place":         {sessionPlaceSQL, []any{"s1"}, []string{"SEARCH sessions USING INDEX sessions_by_id (id=?)"}},
		"descendants":           {descendantsSQL, []any{"s1"}, []string{"SEARCH s USING INDEX sessions_by_parent (parent=?)"}},
		"sessions delete":       {sessionsDeleteSQL, []any{`["s1"]`}, []string{"SEARCH sessions USING COVERING INDEX sessions_by_id (id=?)"}},
		"sessions trash":        {sessionTrashSQL, []any{5, `["s1"]`}, []string{"SEARCH sessions USING INDEX sessions_by_id (id=?)"}},
		"trashed":               {trashedSQL, []any{"s1"}, []string{"SEARCH s USING INDEX sessions_by_id (id=?)", "SEARCH p USING INDEX sessions_by_id (id=?)"}},
		"session restore":       {sessionRestoreSQL, []any{"s1", 5}, []string{"SEARCH sessions USING COVERING INDEX sessions_by_id (id=?)", "SEARCH s USING INDEX sessions_by_parent (parent=?)"}},
		"expired":               {expiredSQL, []any{5, 10}, []string{"SEARCH sessions USING INDEX sessions_by_deleted (deleted<?)"}},
		"allowance add":         {allowanceAddSQL, []any{"x", "w1", "r", "null", "s"}, nil},
		"allowances":            {allowancesSQL, []any{"w1", 10}, []string{"SEARCH allowances USING INDEX allowances_by_workspace (workspace=?)"}},
		"allowance drop":        {allowanceDropSQL, []any{"a1", "w1"}, []string{"SEARCH allowances USING INDEX allowances_by_id (id=?)"}},
		"allowances of":         {allowancesOfSQL, []any{"w1"}, []string{"SEARCH allowances USING", "(workspace=?)"}},
		"children of deleted":   {`DELETE FROM sessions WHERE parent = ?`, []any{"s1"}, []string{"SEARCH sessions USING COVERING INDEX sessions_by_parent (parent=?)"}},
		"of deleted workspace":  {`DELETE FROM sessions WHERE workspace = ?`, []any{"w1"}, []string{"SEARCH sessions USING COVERING INDEX sessions_of_workspace (workspace=?)"}},
		"messages of deleted":   {`DELETE FROM messages WHERE session = ?`, []any{"s1"}, []string{"(session=?)"}},
		"title trigger":         {`DELETE FROM session_titles WHERE rowid = ?`, []any{1}, []string{"SCAN session_titles VIRTUAL TABLE INDEX"}},
		"prompt add":            {promptAddSQL, []any{"s1", 1, "", "x", nil, nil}, nil},
		"prompts":               {promptsSQL, []any{"s1"}, []string{"SEARCH prompts USING INDEX sqlite_autoindex_prompts_1 (session=?)"}},
		"prompts drop":          {promptsDropSQL, []any{"s1", list}, []string{"SEARCH prompts USING COVERING INDEX sqlite_autoindex_prompts_1 (session=? AND place=?)"}},
		"seen set":              {seenSetSQL, []any{"s1", "f", "1"}, nil},
		"seen":                  {seenSQL, []any{"s1", "f"}, []string{"SEARCH seen USING PRIMARY KEY (session=? AND path=?)"}},
		"usage add":             {usageAddSQL, []any{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}, nil},
		"usage":                 {usageSQL, []any{1, 2, 10}, []string{"SEARCH usage USING INDEX usage_by_time (at>? AND at<?)"}},
		"message add":           {messageAddSQL, []any{"s1", "answer", "", "", 1, nil, nil, nil, 0, 1, "s1"}, nil},
		"history":               {historySQL, []any{"w1", 9, "text", "ran", 10}, []string{"SEARCH m USING INDEX messages_said (said=? AND id<?)", "SEARCH s USING INDEX sessions_by_id (id=?)", "SEARCH p USING INDEX sqlite_autoindex_parts_1 (message=?)"}},
		"history of session":    {historyOfSessionSQL, []any{"s1", 9, "text", "ran", 10}, []string{"SEARCH m USING COVERING INDEX messages_said_in (session=? AND dropped=? AND id<?)", "SEARCH s USING INDEX sessions_by_id (id=?)", "SEARCH p USING INDEX sqlite_autoindex_parts_1 (message=?)"}},
		"message finish":        {messageFinishSQL, []any{"{}", nil, 0, 1}, []string{"SEARCH messages USING INTEGER PRIMARY KEY (rowid=?)"}},
		"message close":         {messageCloseSQL, []any{1}, []string{"SEARCH messages USING INTEGER PRIMARY KEY (rowid=?)"}},
		"introduced set":        {introducedSetSQL, []any{"{}", 1}, []string{"SEARCH messages USING INTEGER PRIMARY KEY (rowid=?)"}},
		"changes add":           {changesAddSQL, []any{1, 0, `[{"path":"/f","added":1,"removed":0}]`}, nil},
		"changes of a part":     {`DELETE FROM changes WHERE message = ? AND idx = ?`, []any{1, 0}, []string{"SEARCH changes USING PRIMARY KEY (message=? AND idx=?)"}},
		"changed":               {changedSQL, []any{"s4"}, []string{"SEARCH s USING INDEX sessions_by_parent (parent=?)", "SEARCH m USING COVERING INDEX messages_by_session (session=? AND dropped=?)", "SEARCH c USING PRIMARY KEY (message=?)"}},
		"part set":              {partSetSQL, []any{1, 0, "{}"}, nil},
		"parts clear":           {partsClearSQL, []any{1}, []string{"SEARCH parts USING COVERING INDEX sqlite_autoindex_parts_1 (message=?)"}},
		"delta add":             {deltaAddSQL, []any{1, 0, 5, "x"}, nil},
		"deltas clear":          {deltasClearSQL, []any{1, 0}, []string{"SEARCH deltas USING PRIMARY KEY (message=? AND idx=?)"}},
		"latest messages":       {latestMessagesSQL, []any{"s1", 9, 10}, []string{"SEARCH messages USING INDEX messages_by_session (session=? AND dropped=? AND id<?)"}},
		"messages from":         {messagesFromSQL, []any{"s1", 9}, []string{"SEARCH messages USING INDEX messages_by_session (session=? AND dropped=? AND id>?)"}},
		"summary":               {summarySQL, []any{"s1"}, []string{"SEARCH messages USING INDEX messages_summaries (session=? AND dropped=?)"}},
		"parts":                 {partsSQL, []any{list}, []string{"SCAN j VIRTUAL TABLE INDEX", "SEARCH p USING INDEX sqlite_autoindex_parts_1 (message=?)"}},
		"part":                  {partSQL, []any{1, "s1", 0}, []string{"SEARCH m USING INTEGER PRIMARY KEY (rowid=?)", "SEARCH p USING INDEX sqlite_autoindex_parts_1 (message=? AND idx=?)"}},
		"deltas":                {deltasSQL, []any{list}, []string{"SCAN j VIRTUAL TABLE INDEX", "SEARCH d USING PRIMARY KEY (message=?)"}},
		"open":                  {openSQL, nil, []string{"SCAN messages USING COVERING INDEX messages_open"}},
	} {
		plan := sqlitedbtest.Plan(t, s.db.Write, tc.query, tc.args...)
		for _, want := range tc.want {
			if !strings.Contains(plan, want) {
				t.Errorf("%s plan lacks %q:\n%s", name, want, plan)
			}
		}
		if strings.Contains(plan, "B-TREE") && name != "parts" && name != "deltas" {
			t.Errorf("%s plan sorts:\n%s", name, plan)
		}
		for line := range strings.SplitSeq(plan, "\n") {
			if line = strings.TrimSpace(line); strings.HasPrefix(line, "SCAN ") && !strings.Contains(line, "INDEX") && line != "SCAN u" && line != "SCAN under" {
				t.Errorf("%s plan scans a table:\n%s", name, plan)
			}
		}
	}
}

func TestPromptsWaitUntilTheyAreSaid(t *testing.T) {
	s := fresh(t)
	session(t, s, "s1")
	session(t, s, "s2")
	first := agentsapi.Waiting{Order: 1, Text: "one", Run: "r"}
	second := agentsapi.Waiting{Order: 2, Files: []agentsapi.File{{Name: "a", MIME: mediatype.Text, Data: []byte("x")}}}
	third := agentsapi.Waiting{Order: 3, Text: "three", From: &agentsapi.Peer{Session: "s2", Title: "Two", Nth: 2}}
	for _, w := range []agentsapi.Waiting{third, first, second} {
		if err := s.AddPrompt(t.Context(), "s1", w); err != nil {
			t.Fatal(err)
		}
	}
	wait := func(want ...agentsapi.Waiting) {
		t.Helper()
		if got, err := s.Prompts(t.Context(), "s1"); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("there wait %+v, %v", got, err)
		}
	}
	wait(first, second, third)
	if err := s.AddPrompt(t.Context(), "s1", first); err == nil {
		t.Error("two prompts have one place")
	}
	m, err := s.AddMessage(t.Context(), "s1", message(agentsapi.KindPrompt, agentsapi.Text{Text: "one"}), 1)
	if err != nil || m.ID == 0 {
		t.Errorf("said as %+v, %v", m, err)
	}
	wait(second, third)
	if err := s.DropPrompts(t.Context(), "s2", []int64{2}); err != nil {
		t.Error(err)
	}
	wait(second, third)
	if err := s.DropPrompts(t.Context(), "s1", []int64{2, 3}); err != nil {
		t.Error(err)
	}
	wait()
}

func TestMemoriesAreOfTheirScope(t *testing.T) {
	s, ctx := fresh(t), t.Context()
	at := time.UnixMilli(1000).UTC()
	set := func(m Memory) string {
		t.Helper()
		m.Updated = at
		at = at.Add(time.Second)
		return must(s.SetMemory(ctx, m))(t)
	}
	set(Memory{ID: "g", Category: "user", Title: "Likes tabs", Content: "always"})
	set(Memory{ID: "a", Scope: "a", Category: "project", Title: "Builds", Content: "with just and nix"})
	set(Memory{ID: "b", Scope: "b", Category: "project", Title: "Builds", Content: "with make"})
	if id := set(Memory{ID: "c", Scope: "a", Category: "feedback", Title: "Builds", Content: "with nix alone", Pinned: true}); id != "a" {
		t.Errorf("the same title is %s", id)
	}
	if m := must(s.UseMemory(ctx, "a", "a"))(t); m.Content != "with nix alone" || !m.Pinned || m.Category != "feedback" {
		t.Errorf("it holds %+v", m)
	}
	for _, id := range []string{"b", "none"} {
		if m, err := s.UseMemory(ctx, id, "a"); err == nil {
			t.Errorf("another project reads %+v", m)
		}
		if _, err := s.DeleteMemory(ctx, id, "a"); err == nil {
			t.Errorf("another project deletes %s", id)
		}
	}
	for query, want := range map[string]int{"nix": 1, "just": 0, "with": 1, "TABS": 1, "ma": 0, "ni": 1, `"`: 0, " ": 0} {
		if found := must(s.FindMemories(ctx, "a", textsearch.Parse(query, textsearch.LastBegins), 8))(t); len(found) != want {
			t.Errorf("%s finds %+v", query, found)
		}
	}
	if title := must(s.DeleteMemory(ctx, "a", "a"))(t); title != "Builds" {
		t.Errorf("%s was deleted", title)
	}
	if found := must(s.FindMemories(ctx, "a", textsearch.Words("nix"), 8))(t); len(found) > 0 {
		t.Errorf("what was deleted is found: %+v", found)
	}
}

func TestTheLeastUsedMemoriesGoFirst(t *testing.T) {
	s, ctx := fresh(t), t.Context()
	set := func(i int, pinned bool) {
		t.Helper()
		must(s.SetMemory(ctx, Memory{ID: fmt.Sprint("m", i), Title: strconv.Itoa(i), Updated: time.UnixMilli(int64(i)), Pinned: pinned}))(t)
	}
	for i := range MaxMemories {
		set(i, i == 0)
	}
	must(s.UseMemory(ctx, "m1", ""))(t)
	set(MaxMemories, false)
	held := must(s.Memories(ctx, ""))(t)
	if len(held) != MaxMemories || held[0].ID != "m0" || held[1].ID != fmt.Sprint("m", MaxMemories) || held[len(held)-1].ID != "m1" {
		t.Errorf("%d are held, %s first and %s last", len(held), held[0].ID, held[len(held)-1].ID)
	}
	if slices.ContainsFunc(held, func(m Memory) bool { return m.ID == "m2" }) {
		t.Error("the least used is held")
	}
}

func TestConsentIsForAWorkspaceAndADigest(t *testing.T) {
	s, ctx := fresh(t), t.Context()
	for _, id := range []agentsapi.WorkspaceID{"a", "b"} {
		must(s.OpenWorkspace(ctx, id, "/"+string(id), time.UnixMilli(1)))(t)
		must(s.TrustWorkspace(ctx, id, true))(t)
	}
	holds := func(when string, id agentsapi.WorkspaceID, what, digest string, want bool) {
		t.Helper()
		if got := must(s.Consented(ctx, id, what, digest))(t); got != want {
			t.Errorf("%s, %s in %s with %s is let start: %v", when, what, id, digest, got)
		}
	}
	consent := func(id agentsapi.WorkspaceID, digest string) {
		t.Helper()
		if err := s.Consent(ctx, id, "gopls", digest); err != nil {
			t.Fatal(err)
		}
	}
	holds("at first", "a", "gopls", "1", false)
	consent("a", "1")
	consent("b", "1")
	holds("allowed", "a", "gopls", "1", true)
	holds("allowed", "a", "gopls", "2", false)
	holds("allowed", "a", "clangd", "1", false)
	consent("a", "2")
	holds("changed", "a", "gopls", "1", false)
	holds("changed", "a", "gopls", "2", true)
	must(s.TrustWorkspace(ctx, "a", false))(t)
	must(s.TrustWorkspace(ctx, "a", true))(t)
	holds("trusted anew", "a", "gopls", "2", false)
	holds("trusted anew", "b", "gopls", "1", true)
	must(s.TrustReviewed(ctx, "a", map[string]string{"gopls": "3", "hooks": "4"}))(t)
	holds("reviewed", "a", "gopls", "3", true)
	holds("reviewed", "a", "hooks", "4", true)
	if got := must(s.Consents(ctx, "a", []string{"gopls", "clangd"}))(t); !maps.Equal(got, map[string]string{"gopls": "3"}) {
		t.Errorf("held are %v", got)
	}
	if _, err := s.TrustReviewed(ctx, "gone", nil); !errors.Is(err, agentsapi.ErrNotFound) {
		t.Errorf("no such workspace: %v", err)
	}
}

func TestWhatARewindDroppedComesBackOrGoes(t *testing.T) {
	s, ctx := fresh(t), t.Context()
	one, two := session(t, s, "one"), session(t, s, "two")
	var said []agentsapi.MessageID
	for range 4 {
		said = append(said, add(t, s, "one", message(agentsapi.KindPrompt, agentsapi.Text{Text: "x"})).ID)
	}
	other := add(t, s, "two", message(agentsapi.KindPrompt, agentsapi.Text{Text: "y"})).ID
	todos := []agentsapi.Todo{{Text: "a", Status: agentsapi.TodoPending}}
	shows := func(want ...agentsapi.MessageID) {
		t.Helper()
		page, _, err := s.Messages(ctx, agentsapi.ListMessages{Session: "one"})
		check(t, err)
		history := must(s.History(ctx, "one"))(t)
		for _, of := range [][]Message{page, history} {
			var got []agentsapi.MessageID
			for _, m := range of {
				got = append(got, m.ID)
			}
			if !slices.Equal(got, want) {
				t.Errorf("the session has %v, want %v", got, want)
			}
		}
	}
	rewind := func(from agentsapi.MessageID, r Rewind) agentsapi.RewindID {
		t.Helper()
		r.Undo = one.Undo
		one = must(s.AddRewind(ctx, one, r))(t)
		check(t, s.DropMessages(ctx, one, from))
		return one.Undo
	}
	want := Rewind{Restored: agentsapi.RestoreBoth, Todos: todos, Context: 7, Files: "f"}
	first := rewind(said[2], want)
	second := rewind(said[1], Rewind{Restored: agentsapi.RestoreConversation})
	shows(said[0])
	if got := must(s.Rewind(ctx, "one", first))(t); !reflect.DeepEqual(got, want) {
		t.Errorf("the rewind is %+v, want %+v", got, want)
	}
	if got := must(s.Rewind(ctx, "one", second))(t); got.Undo != first {
		t.Errorf("the rewind before it is %d, want %d", got.Undo, first)
	}
	if _, err := s.Rewind(ctx, "two", first); !errors.Is(err, agentsapi.ErrNotFound) {
		t.Errorf("another session has the rewind: %v", err)
	}
	if _, err := s.SaidIn(ctx, "one", said[2]); !errors.Is(err, agentsapi.ErrNotFound) {
		t.Errorf("a dropped prompt is found: %v", err)
	}
	if got := must(s.Dropped(ctx, "one", second))(t); len(got) != 1 || got[0].ID != said[1] {
		t.Errorf("the second dropped %+v", got)
	}
	if got := must(s.Dropped(ctx, "one", first))(t); len(got) != 3 || got[0].ID != said[1] || got[2].ID != said[3] {
		t.Errorf("since the first there were dropped %+v", got)
	}
	check(t, s.ReturnMessages(ctx, one, second))
	shows(said[0], said[1])
	check(t, s.ReturnMessages(ctx, one, first))
	shows(said...)
	check(t, s.DropMessages(ctx, one, said[1]))
	if !must(s.ForgetDropped(ctx, "one"))(t) || must(s.ForgetDropped(ctx, "one"))(t) || must(s.ForgetDropped(ctx, two.ID))(t) {
		t.Error("what is forgotten is told wrongly")
	}
	check(t, s.ReturnMessages(ctx, one, first))
	shows(said[0])
	if _, err := s.SaidIn(ctx, "two", other); err != nil {
		t.Errorf("another session lost its prompt: %v", err)
	}
}

func TestCheckpointsAreListedAndGoWithTheirSession(t *testing.T) {
	s, ctx := fresh(t), t.Context()
	one := session(t, s, "one")
	for _, files := range []checkpoint.ID{"a", "b"} {
		check(t, s.AddCheckpoint(ctx, Checkpoint{Workspace: one.Workspace, Prompt: add(t, s, "one", message(agentsapi.KindPrompt)).ID, Files: files}))
	}
	one = must(s.AddRewind(ctx, one, Rewind{Restored: agentsapi.RestoreFiles, Files: "c"}))(t)
	names := func(of []Checkpoint, err error) string {
		check(t, err)
		var out strings.Builder
		for _, c := range of {
			out.WriteString(string(c.Files))
		}
		return out.String()
	}
	if latest, all := names(s.Checkpoints(ctx, one.Workspace)), names(s.CheckpointsEverywhere(ctx)); latest != "cba" || all != "abc" {
		t.Errorf("listed %s and %s", latest, all)
	}
	all := must(s.CheckpointsEverywhere(ctx))(t)
	if all[2].Rewind != one.Undo || all[2].Prompt != 0 || all[0].Prompt == 0 || all[0].Rewind != 0 {
		t.Errorf("they are of %+v", all)
	}
	check(t, s.DropCheckpoints(ctx, []CheckpointID{all[0].ID}))
	if left := names(s.CheckpointsEverywhere(ctx)); left != "bc" {
		t.Errorf("there stay %s", left)
	}
	check(t, s.DeleteSessions(ctx, []agentsapi.SessionID{"one"}))
	if left := names(s.CheckpointsEverywhere(ctx)); left != "" {
		t.Errorf("after their session there stay %s", left)
	}
}

func TestPagesAreReadToTheEnd(t *testing.T) {
	for _, n := range []int{0, 1, 2, 3, 4, 5} {
		got := must(pages(2, func(after int) ([]int, error) {
			var page []int
			for i := after + 1; i <= min(n, after+2); i++ {
				page = append(page, i)
			}
			return page, nil
		}))(t)
		if len(got) != n || n > 0 && got[n-1] != n {
			t.Errorf("of %d there are read %v", n, got)
		}
	}
	if _, err := pages(1, func(int) ([]int, error) { return nil, errors.New("no") }); err == nil {
		t.Error("a page that cannot be read is left out")
	}
}

func TestAPlaceIsGoneUntilItIsThereAgain(t *testing.T) {
	s, ctx := fresh(t), t.Context()
	w := must(s.OpenWorkspace(ctx, "a", "/a", start))(t)
	for _, want := range []time.Time{{}, start, {}} {
		check(t, s.SetGone(ctx, w.ID, want))
		if got := must(s.Places(ctx))(t); len(got) != 1 || got[0].Root != "/a" || !got[0].Gone.Equal(want) {
			t.Errorf("it is %+v, want gone since %v", got, want)
		}
	}
}

func TestWhatASessionWroteIsItsOwn(t *testing.T) {
	s, ctx := fresh(t), t.Context()
	session(t, s, "one")
	session(t, s, "two")
	for _, digest := range []string{"1", "2", "2"} {
		check(t, s.AddWritten(ctx, "one", "/f", digest))
	}
	asked := []Content{{"/f", "3"}, {"/f", "2"}, {"/g", "2"}, {"/f", "1"}, {"/f", ""}}
	if got := must(s.Written(ctx, "one", asked))(t); !slices.Equal(got, []bool{false, true, false, true, false}) {
		t.Errorf("one wrote %v", got)
	}
	if got := must(s.Written(ctx, "two", asked))(t); slices.Contains(got, true) {
		t.Errorf("two wrote %v", got)
	}
}

func TestAnOlderStoreFindsEveryTitleAndMemoryStill(t *testing.T) {
	s, today := openedBefore(t, `, instance)`)
	session(t, s, "one", func(x *Session) { x.Title = "Größe messen" })
	session(t, s, "two", func(x *Session) { x.Title = "Get it going" })
	must(s.SetMemory(t.Context(), Memory{ID: "m", Title: "Builds", Content: "with just and nix", Updated: start}))(t)
	changes := 0
	for range 2 {
		s = today()
		for title, want := range map[string]string{"g": "two one", "grosse": "", "größe m": "one", "goi": "two"} {
			if got := ids(must(s.SearchSessions(t.Context(), agentsapi.SearchSessions{Words: title}))(t).Sessions); got != want {
				t.Errorf("%q finds %q, want %q", title, got, want)
			}
		}
		if found := must(s.FindMemories(t.Context(), "", textsearch.Parse("builds j", textsearch.LastBegins), 8))(t); len(found) != 1 {
			t.Errorf("of the memories it finds %+v", found)
		}
		was := changes
		if changes = sqlitedbtest.SchemaChanges(t, s.db.Read); was != 0 && was != changes {
			t.Error("a second start makes the indexes again")
		}
	}
}
