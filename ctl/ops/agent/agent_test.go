package agent

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) {
	time.Local = time.UTC
	testhome.Run(m)
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

type fake struct {
	mu      sync.Mutex
	all     []agentsapi.Session
	said    []agentsapi.Message
	deleted []agentsapi.SessionID
	did     []string
	// happens is what goes on while the sessions are followed, before each of
	// which then runs, until lost.
	happens []agentsapi.What
	then    func(happened int)
	lost    error
}

func (f *fake) Activity(context.Context, agentsapi.None) (agentsapi.Activity, error) {
	return agentsapi.Activity{Cursor: agentsapi.Cursor{Life: "l"}}, nil
}

func (f *fake) Follow(ctx context.Context, _ agentsapi.Follow, deliver func(agentsapi.Event) error) error {
	for i, what := range f.happens {
		f.then(i)
		if err := deliver(agentsapi.Event{Session: "abc", What: what}); err != nil {
			return err
		}
	}
	if f.lost != nil {
		return f.lost
	}
	<-ctx.Done()
	return ctx.Err()
}

func (f *fake) Workspaces(context.Context, agentsapi.None) ([]agentsapi.Workspace, error) {
	return []agentsapi.Workspace{{ID: "w1", Root: "/work/shop"}, {ID: "w2", Root: "/work/site"}}, nil
}

func (f *fake) change(to func([]agentsapi.Session) []agentsapi.Session) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.all = to(f.all)
}

func (f *fake) Sessions(_ context.Context, req agentsapi.ListSessions) ([]agentsapi.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []agentsapi.Session
	past := req.After == ""
	for _, s := range f.all {
		if past && (req.Workspace == "" || s.Workspace == req.Workspace) && len(out) < req.Limit {
			out = append(out, s)
		}
		past = past || s.ID == req.After
	}
	return out, nil
}

func (f *fake) FindSession(_ context.Context, req agentsapi.FindSession) (agentsapi.Session, error) {
	for _, s := range f.all {
		if strings.HasPrefix(string(s.ID), req.Prefix) {
			return s, nil
		}
	}
	return agentsapi.Session{}, agentsapi.Errorf(agentsapi.CodeNotFound, "no session %q", req.Prefix)
}

func (f *fake) Messages(_ context.Context, req agentsapi.ListMessages) ([]agentsapi.Message, error) {
	before := slices.DeleteFunc(slices.Clone(f.said), func(m agentsapi.Message) bool { return req.Before != 0 && m.ID >= req.Before })
	return before[max(0, len(before)-req.Limit):], nil
}

func (f *fake) DeleteSession(_ context.Context, id agentsapi.SessionID) (agentsapi.None, error) {
	f.deleted = append(f.deleted, id)
	return agentsapi.None{}, nil
}

func (f *fake) ChangeSession(_ context.Context, req agentsapi.ChangeSession) (agentsapi.Session, error) {
	f.did = append(f.did, "rename "+string(req.Session))
	return agentsapi.Session{ID: req.Session, Title: *req.Title}, nil
}

func (f *fake) Cancel(_ context.Context, id agentsapi.SessionID) ([]agentsapi.Waiting, error) {
	f.did = append(f.did, "stop "+string(id))
	return nil, nil
}

func (f *fake) DeletedSessions(context.Context, agentsapi.None) ([]agentsapi.DeletedSession, error) {
	return []agentsapi.DeletedSession{
		{Session: agentsapi.Session{ID: "old1", Title: "Last week"}}, {Session: agentsapi.Session{ID: "old2", Title: "Before"}},
	}, nil
}

func (f *fake) RestoreSession(_ context.Context, id agentsapi.SessionID) (agentsapi.Session, error) {
	f.did = append(f.did, "restore "+string(id))
	return agentsapi.Session{ID: id, Title: "Last week"}, nil
}

func (f *fake) Models(context.Context, agentsapi.None) ([]agentsapi.Model, error) {
	return []agentsapi.Model{
		{
			Ref: agentsapi.ModelRef{Provider: "p", Model: "large"}, Default: true, Window: 200_000, MaxOutput: 32_000,
			Price: &agentsapi.Price{Input: agentsapi.Dollars(2.5), Output: agentsapi.Dollars(10)},
		},
		{Ref: agentsapi.ModelRef{Provider: "p", Model: "own"}, Small: true, Blind: true},
	}, nil
}

func filled() *fake {
	changed := time.Date(2026, 3, 4, 12, 30, 0, 0, time.UTC)
	ref := agentsapi.ModelRef{Provider: "p", Model: "large"}
	return &fake{
		all: []agentsapi.Session{
			{ID: "abc", Workspace: "w1", Title: "Mend the build", Model: ref, Updated: changed},
			{ID: "xyz", Workspace: "w2", Title: "A new page", Model: ref, Updated: changed, Usage: agentsapi.Usage{Input: 100}},
		},
		said: []agentsapi.Message{
			{ID: 1, Kind: agentsapi.KindPrompt, Created: changed, Parts: agentsapi.Parts{agentsapi.File{Name: "log.txt"}, agentsapi.Text{Text: "Why does it fail?"}}},
			{ID: 2, Kind: agentsapi.KindNote, Created: changed, Parts: agentsapi.Parts{agentsapi.Text{Text: "psst"}}},
			{ID: 3, Kind: agentsapi.KindAnswer, Created: changed, Parts: agentsapi.Parts{agentsapi.Reasoning{Text: "hm"}, agentsapi.Call{ID: "c", Tool: "read"}}},
			{ID: 4, Kind: agentsapi.KindResults, Created: changed, Parts: agentsapi.Parts{agentsapi.Result{Call: "c", Text: "the whole file", Detail: agentsapi.Detail{Action: "Read main.go"}}}},
			{ID: 5, Kind: agentsapi.KindAnswer, Created: changed, Parts: agentsapi.Parts{agentsapi.Text{Text: "A bracket is missing."}}},
			{ID: 6, Kind: agentsapi.KindCommand, Created: changed, Parts: agentsapi.Parts{agentsapi.Ran{Command: "make test", Output: "all that it wrote"}}},
		},
	}
}

func TestCommands(t *testing.T) {
	const (
		first  = "abc\tMend the build\t/work/shop\tp/large\t2026-03-04 12:30\t$0.00\n"
		second = "xyz\tA new page\t/work/site\tp/large\t2026-03-04 12:30\tunknown\n"
	)
	for _, tc := range []struct {
		args string
		want clitest.Outcome
	}{
		{"list", clitest.Outcome{Out: first + second}},
		{"list -n 1", clitest.Outcome{Out: first}},
		{"list --project /work/site", clitest.Outcome{Out: second}},
		{"list --project /elsewhere", clitest.Outcome{Err: "There are no sessions.\n"}},
		{"delete ab", clitest.Outcome{Out: "Mend the build\tabc\n"}},
		{"models", clitest.Outcome{Out: "*\tp/large\t200000\t32000\t$2.5\t$10\n-\tp/own\t\t\tunknown\tunknown\n"}},
	} {
		t.Run(tc.args, func(t *testing.T) {
			f := filled()
			got := clitest.Console{}.Run(noun(clitest.Service[sessions](f), clitest.Service[asker](nil)), append([]string{"agent"}, strings.Fields(tc.args)...)...)
			if got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
			if deletes := strings.HasPrefix(tc.args, "delete"); deletes != slices.Equal(f.deleted, []agentsapi.SessionID{"abc"}) {
				t.Errorf("deleted %q", f.deleted)
			}
		})
	}
}

func TestASessionIsChanged(t *testing.T) {
	for _, tc := range []struct {
		args     []string
		did, out string
	}{
		{[]string{"rename", "ab", "Green again"}, "rename abc", "Green again\tabc\n"},
		{[]string{"stop", "xy"}, "stop xyz", "A new page\txyz\n"},
		{[]string{"restore", "old1"}, "restore old1", "Last week\told1\n"},
	} {
		f := filled()
		got := clitest.Console{}.Run(noun(clitest.Service[sessions](f), clitest.Service[asker](nil)), append([]string{"agent"}, tc.args...)...)
		if got != (clitest.Outcome{Out: tc.out}) || !slices.Equal(f.did, []string{tc.did}) {
			t.Errorf("%q: %+v, did %q", tc.args, got, f.did)
		}
	}
}

func TestWhatCannotBeDone(t *testing.T) {
	for args, want := range map[string]struct {
		kind op.Kind
		says string
	}{
		"list -n -1":  {op.Misused, "fewer than none"},
		"show nobody": {op.Failed, `no session "nobody"`},
		"delete q":    {op.Failed, `no session "q"`},
		"stop q":      {op.Failed, `no session "q"`},
		"rename q x":  {op.Failed, `no session "q"`},
		"restore abc": {op.Failed, `no deleted session has the id "abc"`},
		"restore old": {op.Failed, `2 deleted sessions have an id that begins with "old"`},
	} {
		f := filled()
		got := clitest.Console{}.Run(noun(clitest.Service[sessions](f), clitest.Service[asker](nil)), append([]string{"agent"}, strings.Fields(args)...)...)
		if got.Status != int(want.kind) || !strings.Contains(got.Err, want.says) || len(f.deleted)+len(f.did) != 0 {
			t.Errorf("%s: %+v, deleted %q", args, got, f.deleted)
		}
	}
}

func TestASessionIsShownWithoutWhatOnlyTheModelIsTold(t *testing.T) {
	on := clitest.Service[sessions](filled())
	got := clitest.Console{}.Run(noun(on, clitest.Service[asker](nil)), "agent", "show", "abc")
	at := 0
	for _, want := range []string{"Mend the build", "You", "Why does it fail?", "log.txt", "Agent", "Read main.go", "A bracket is missing.", "You", "$ make test"} {
		i := strings.Index(got.Out[at:], want)
		if i < 0 {
			t.Fatalf("%q is not where it belongs in\n%s", want, got.Out)
		}
		at += i
	}
	for _, hidden := range []string{"psst", "hm", "the whole file", "all that it wrote"} {
		if strings.Contains(got.Out, hidden) {
			t.Errorf("%q is shown", hidden)
		}
	}
	asJSON := clitest.Console{}.Run(noun(on, clitest.Service[asker](nil)), "agent", "show", "abc", "--json")
	if asJSON.Status != 0 || !strings.Contains(asJSON.Out, `"by"`) || !strings.Contains(asJSON.Out, "Read main.go") {
		t.Errorf("as JSON %+v", asJSON)
	}
}

func TestEveryPageIsRead(t *testing.T) {
	f := &fake{}
	for i := range 2*page + 1 {
		f.all = append(f.all, agentsapi.Session{ID: agentsapi.SessionID(strings.Repeat("x", i+1))})
		f.said = append(f.said, agentsapi.Message{ID: agentsapi.MessageID(i + 1), Kind: agentsapi.KindPrompt})
	}
	if all, err := read(t.Context(), f, "", 0); err != nil || len(all) != len(f.all) {
		t.Errorf("%d of %d sessions, %v", len(all), len(f.all), err)
	}
	if all, err := messages(t.Context(), f, "x"); err != nil || len(all) != len(f.said) || all[0].ID != 1 {
		t.Errorf("%d of %d messages, %v", len(all), len(f.said), err)
	}
}

func TestSessionsAreWatchedUntilTheUserHasEnough(t *testing.T) {
	ctx, enough := context.WithCancel(t.Context())
	defer enough()
	f := filled()
	seen := make(chan struct{})
	f.happens = []agentsapi.What{agentsapi.TurnEnded{}, agentsapi.SessionChanged{}, agentsapi.SessionChanged{}, agentsapi.SessionDeleted{}}
	f.then = func(happened int) {
		switch happened {
		case 1:
			<-seen
			f.change(func(all []agentsapi.Session) []agentsapi.Session { all[0].Title = "Green again"; return all })
		case 3:
			<-seen
			f.change(func(all []agentsapi.Session) []agentsapi.Session { return all[1:] })
		}
	}
	var got []string
	for r, err := range watch(clitest.Service[sessions](f)).Call().Watch(ctx) {
		if err != nil {
			t.Fatal(err)
		}
		var titles []string
		for _, s := range r.Data.([]Session) {
			titles = append(titles, s.Title+" in "+s.Project)
		}
		got = append(got, strings.Join(titles, ", "))
		if len(got) == 3 {
			enough()
			continue
		}
		seen <- struct{}{}
	}
	const other = "A new page in /work/site"
	if want := []string{"Mend the build in /work/shop, " + other, "Green again in /work/shop, " + other, other}; !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestAWatchSaysThatTheServiceWentAway(t *testing.T) {
	f := filled()
	f.all = f.all[:1]
	f.lost = fmt.Errorf("follow: the service closed the connection: %w", io.ErrUnexpectedEOF)
	on := clitest.Service[sessions](f)
	on.Kind = kindOf
	got := clitest.Console{}.Run(noun(on, clitest.Service[asker](nil)), "agent", "watch")
	want := clitest.Outcome{Status: int(op.NotRunning), Out: "abc\tMend the build\t/work/shop\tp/large\t2026-03-04 12:30\t$0.00\n", Err: "lysctl agent watch: the fake service is not running (a test provides it)\n"}
	if got != want {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}
