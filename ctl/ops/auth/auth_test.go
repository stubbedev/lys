package auth

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/ops/opstest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) {
	time.Local = time.FixedZone("CET", 60*60)
	testhome.Run(m)
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func TestLinksOnlyItsClient(t *testing.T) { opstest.RequireLinks(t, "polkit/retained") }

type fakeAgent struct {
	retained []Authorization
	failure  error
}

func (f *fakeAgent) Retained(context.Context) ([]Authorization, error) {
	return slices.Clone(f.retained), f.failure
}

func (f *fakeAgent) RevokeAll(context.Context) error {
	f.retained = nil
	return f.failure
}

func (f *fakeAgent) Revoke(_ context.Context, id string) error {
	f.retained = slices.DeleteFunc(f.retained, func(a Authorization) bool { return a.ID == id })
	return f.failure
}

func (f *fakeAgent) left() []string {
	ids := []string{}
	for _, a := range f.retained {
		ids = append(ids, a.ID)
	}
	return ids
}

func twoRetained() *fakeAgent {
	at := func(minute int) time.Time { return time.Date(2026, 12, 23, 11, minute, 0, 0, time.UTC) }
	return &fakeAgent{retained: []Authorization{
		{ID: "tmpauthz1", Action: "org.example.mount", Obtained: at(0), Expires: at(5)},
		{ID: "tmpauthz2", Action: "org.example.install", Obtained: at(2), Expires: at(7)},
	}}
}

func run(a *fakeAgent, args ...string) clitest.Outcome {
	return clitest.Run(noun(clitest.Service[agent](a)), append([]string{"auth"}, args...)...)
}

func TestCommands(t *testing.T) {
	const (
		mount   = "org.example.mount\t2026-12-23 12:00\t2026-12-23 12:05\ttmpauthz1\n"
		install = "org.example.install\t2026-12-23 12:02\t2026-12-23 12:07\ttmpauthz2\n"
	)
	both := []string{"tmpauthz1", "tmpauthz2"}
	for _, tc := range []struct {
		args []string
		want clitest.Outcome
		left []string
	}{
		{[]string{"list"}, clitest.Outcome{Out: mount + install}, both},
		{[]string{"list", "--json"}, clitest.Outcome{Out: `[{"id":"tmpauthz1","action":"org.example.mount","obtained":"2026-12-23T11:00:00Z","expires":"2026-12-23T11:05:00Z"},{"id":"tmpauthz2","action":"org.example.install","obtained":"2026-12-23T11:02:00Z","expires":"2026-12-23T11:07:00Z"}]` + "\n"}, both},
		{[]string{"revoke"}, clitest.Outcome{Out: mount + install}, []string{}},
		{[]string{"revoke", "tmpauthz2"}, clitest.Outcome{Out: install}, []string{"tmpauthz1"}},
		{[]string{"revoke", "tmpauthz3"}, clitest.Outcome{Status: 1, Err: "lysctl auth revoke: the fake service: no authorization \"tmpauthz3\" is retained\n"}, both},
	} {
		fake := twoRetained()
		if got := run(fake, tc.args...); got != tc.want || !slices.Equal(fake.left(), tc.left) {
			t.Errorf("%q: got %+v and left %q, want %+v and %q", tc.args, got, fake.left(), tc.want, tc.left)
		}
	}
}

func TestNothingRetained(t *testing.T) {
	for verb, notice := range map[string]string{"list": "No authorization is retained.\n", "revoke": "No authorization was retained.\n"} {
		if got, want := run(&fakeAgent{}, verb), (clitest.Outcome{Err: notice}); got != want {
			t.Errorf("%s: got %+v, want %+v", verb, got, want)
		}
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, args := range [][]string{{"list"}, {"revoke"}, {"revoke", "tmpauthz1"}} {
		fake := twoRetained()
		fake.failure = errors.New("polkitd is gone")
		want := clitest.Outcome{Status: 1, Err: "lysctl auth " + args[0] + ": the fake service: polkitd is gone\n"}
		if got := run(fake, args...); got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
	}
}

func TestRevokeCompletesWhatIsRetained(t *testing.T) {
	got := clitest.Run(noun(clitest.Service[agent](twoRetained())), "__complete", "auth", "revoke", "")
	if want := "tmpauthz1\torg.example.mount\ntmpauthz2\torg.example.install\n:4\n"; got.Out != want {
		t.Errorf("got %q, want %q", got.Out, want)
	}
}

func TestOnATerminal(t *testing.T) {
	got := clitest.Terminal.Run(noun(clitest.Service[agent](twoRetained())), "auth", "list")
	clitest.Golden(t, "list.golden", got.Out)
}
