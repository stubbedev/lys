package focus

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/shell/service/focusipc"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func fakeNow() time.Time { return time.Date(2026, 3, 10, 14, 0, 0, 0, time.UTC) }

// fakeSessions has the profiles Deep Work and Meetings and starts with no
// session. It keeps the calls that change something.
type fakeSessions struct {
	now      focusipc.Session
	profiles []string
	follows  []focusipc.Session
	failure  error
	calls    []string
}

func newFakeSessions() *fakeSessions {
	return &fakeSessions{profiles: []string{"Deep Work", "Meetings"}}
}

func running(profile string, left time.Duration) focusipc.Session {
	return focusipc.Session{Running: true, Profile: profile, Started: fakeNow().Add(-5 * time.Minute), Ends: fakeNow().Add(left)}
}

func (f *fakeSessions) Now() time.Time { return fakeNow() }

func (f *fakeSessions) Session(context.Context) (focusipc.Session, error) { return f.now, f.failure }

func (f *fakeSessions) Profiles(context.Context) ([]string, error) { return f.profiles, f.failure }

func (f *fakeSessions) Follow(context.Context) iter.Seq2[focusipc.Session, error] {
	return func(yield func(focusipc.Session, error) bool) {
		for _, now := range f.follows {
			if !yield(now, nil) {
				return
			}
		}
		if f.failure != nil {
			yield(focusipc.Session{}, f.failure)
		}
	}
}

func (f *fakeSessions) Start(_ context.Context, profile string, ends time.Time) error {
	if f.failure != nil {
		return f.failure
	}
	f.calls = append(f.calls, fmt.Sprintf("start %q until %s", profile, ends.Format(time.DateTime)))
	if profile == "" {
		profile = f.profiles[0]
	}
	f.now = focusipc.Session{Running: true, Profile: profile, Started: fakeNow(), Ends: ends}
	return nil
}

func (f *fakeSessions) End(context.Context) error {
	if f.failure != nil {
		return f.failure
	}
	f.calls = append(f.calls, "end")
	if !f.now.Running {
		return dbusx.ErrNotFound.Errorf("no Focus session runs")
	}
	f.now = focusipc.Session{}
	return nil
}

func (f *fakeSessions) run(args ...string) clitest.Outcome {
	return clitest.Run(noun(clitest.Service[sessions](f)), append([]string{"focus"}, args...)...)
}

func done(out string) clitest.Outcome { return clitest.Outcome{Out: out} }

func TestCommands(t *testing.T) {
	const none, table = "", "*\tDeep Work\n-\tMeetings\n"
	for _, tc := range []struct {
		name  string
		now   focusipc.Session
		args  []string
		want  string
		calls string
	}{
		{"status of none", focusipc.Session{}, []string{"status"}, "Focus\toff\nProfile\t\nStarted\t\nEnds\t\nRemaining\t\n", none},
		{"status of none", focusipc.Session{}, []string{"status", "--json"}, `{"running":false}` + "\n", none},
		{"status rounds up", running("Meetings", 29*time.Minute+time.Second), []string{"status"}, "Focus\ton\nProfile\tMeetings\nStarted\t2026-03-10 13:55\nEnds\t2026-03-10 14:29\nRemaining\t30m0s\n", none},
		{"status without a profile", running("", time.Hour), []string{"status", "--json"}, `{"running":true,"started":"2026-03-10T13:55:00Z","ends":"2026-03-10T15:00:00Z","remaining_minutes":60}` + "\n", none},
		{"list", focusipc.Session{}, []string{"list"}, table, none},
		{"list", focusipc.Session{}, []string{"list", "--json"}, `[{"name":"Deep Work","default":true},{"name":"Meetings","default":false}]` + "\n", none},
		{"start as usual", focusipc.Session{}, []string{"start"}, "on\tDeep Work\t2026-03-10 14:25\n", `start "" until 2026-03-10 14:25:00`},
		{"start for a length", focusipc.Session{}, []string{"start", "Meetings", "--for", "1h30m"}, "on\tMeetings\t2026-03-10 15:30\n", `start "Meetings" until 2026-03-10 15:30:00`},
		{"start until later today", focusipc.Session{}, []string{"start", "--until", "17:30"}, "on\tDeep Work\t2026-03-10 17:30\n", `start "" until 2026-03-10 17:30:00`},
		{"start until a time that passed today", running("Meetings", time.Hour), []string{"start", "-u", "09:00"}, "on\tDeep Work\t2026-03-11 09:00\n", `start "" until 2026-03-11 09:00:00`},
		{"stop", running("Meetings", time.Hour), []string{"stop"}, "off\n", "end"},
		{"stop", running("Meetings", time.Hour), []string{"stop", "--json"}, `{"stopped":true}` + "\n", "end"},
		{"stop none", focusipc.Session{}, []string{"stop"}, "no Focus session was running\n", "end"},
		{"stop none", focusipc.Session{}, []string{"stop", "--json"}, `{"stopped":false}` + "\n", "end"},
	} {
		t.Run(tc.name+" "+strings.Join(tc.args, " "), func(t *testing.T) {
			fake := newFakeSessions()
			fake.now = tc.now
			if got := fake.run(tc.args...); got != done(tc.want) {
				t.Errorf("got %+v, want %q", got, tc.want)
			}
			if got := strings.Join(fake.calls, "; "); got != tc.calls {
				t.Errorf("called %q, want %q", got, tc.calls)
			}
		})
	}
}

func TestWithoutProfilesTheListSaysWhatASessionIs(t *testing.T) {
	fake := newFakeSessions()
	fake.profiles = nil
	if got, want := fake.run("list"), (clitest.Outcome{Err: "No profile is configured. A session is do-not-disturb alone.\n"}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := fake.run("list", "--json"); got != done("[]\n") {
		t.Errorf("got %+v, want an empty list", got)
	}
}

func TestAStartThatSaysNoEndReachesNobody(t *testing.T) {
	for _, args := range [][]string{{"--for", "soon"}, {"--until", "25:00"}, {"--until", "1h"}, {"--for", "1h", "--until", "17:30"}, {"Deep Work", "Meetings"}} {
		fake := newFakeSessions()
		if got := fake.run(append([]string{"start"}, args...)...); got.Status != 2 || got.Out != "" || len(fake.calls) != 0 {
			t.Errorf("%q: %+v and called %q, want status 2 and no call", args, got, fake.calls)
		}
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, verb := range []string{"status", "list", "start", "stop", "watch"} {
		fake := newFakeSessions()
		fake.failure = errors.New("no focus")
		if got, want := fake.run(verb), (clitest.Outcome{Status: 1, Err: "lysctl focus " + verb + ": the fake service: no focus\n"}); got != want {
			t.Errorf("%s: got %+v, want %+v", verb, got, want)
		}
	}
}

func TestProfilesAndLengthsAreCompleted(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{""}, []string{"Deep Work", "Meetings"}},
		{[]string{"--for", ""}, []string{"25m", "45m", "1h", "2h"}},
	} {
		got := clitest.Run(noun(clitest.Service[sessions](newFakeSessions())), append([]string{"__complete", "focus", "start"}, tc.args...)...)
		lines := strings.Split(strings.TrimSpace(got.Out), "\n")
		if offered := lines[:len(lines)-1]; !slices.Equal(offered, tc.want) {
			t.Errorf("%q completes to %q, want %q", tc.args, offered, tc.want)
		}
	}
}

func following() []focusipc.Session {
	return []focusipc.Session{{}, running("Deep Work", 25*time.Minute), running("", time.Hour), {}}
}

func TestWatchPrintsEachChange(t *testing.T) {
	fake := newFakeSessions()
	fake.follows = following()
	if got, want := fake.run("watch"), done("off\non\tDeep Work\t2026-03-10 14:25\non\t2026-03-10 15:00\noff\n"); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestOnATerminal(t *testing.T) {
	for _, verb := range []string{"status", "list", "watch"} {
		fake := newFakeSessions()
		fake.now, fake.follows = running("Deep Work", 25*time.Minute), following()
		clitest.Golden(t, verb+".golden", clitest.Terminal.Run(noun(clitest.Service[sessions](fake)), "focus", verb).Out)
	}
}
