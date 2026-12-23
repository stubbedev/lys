package idle

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/shell/service/idleinhibitipc"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func fakeNow() time.Time { return time.Date(2026, 3, 10, 14, 0, 0, 0, time.UTC) }

func lasting(length time.Duration) inhibitduration.Duration {
	d, err := inhibitduration.Lasting(length)
	if err != nil {
		panic(err)
	}
	return d
}

// fakeInhibition is off with half an hour stored. It keeps the calls that
// change something.
type fakeInhibition struct {
	now     idleinhibitipc.Status
	follows []idleinhibitipc.Status
	failure error
	calls   []string
}

func newFakeInhibition() *fakeInhibition {
	return &fakeInhibition{now: idleinhibitipc.Status{Duration: lasting(30 * time.Minute)}}
}

var videos = []idleinhibitipc.AppHold{{ID: 3, App: "Firefox", Reason: "Playing video"}, {ID: 4, App: "Firefox", Reason: "Playing audio"}, {ID: 7, App: "VLC", Reason: "Film"}}

func awakeFor(left time.Duration) *fakeInhibition {
	fake := newFakeInhibition()
	fake.now.Active, fake.now.Ends, fake.now.Holds = true, fakeNow().Add(left), videos
	return fake
}

func (f *fakeInhibition) call(what string, args ...any) error {
	f.calls = append(f.calls, fmt.Sprintf(what, args...))
	return f.failure
}

func (f *fakeInhibition) Now() time.Time { return fakeNow() }

func (f *fakeInhibition) Status(context.Context) (idleinhibitipc.Status, error) {
	return f.now, f.failure
}

func (f *fakeInhibition) Follow(context.Context) iter.Seq2[idleinhibitipc.Status, error] {
	return func(yield func(idleinhibitipc.Status, error) bool) {
		for _, now := range f.follows {
			if !yield(now, nil) {
				return
			}
		}
		if f.failure != nil {
			yield(idleinhibitipc.Status{}, f.failure)
		}
	}
}

func (f *fakeInhibition) Enable(_ context.Context, length inhibitduration.Duration) error {
	return f.call("enable %v", length.Length())
}

func (f *fakeInhibition) Disable(context.Context) error { return f.call("disable") }

func (f *fakeInhibition) SetDuration(_ context.Context, length inhibitduration.Duration) error {
	return f.call("duration %v", length.Length())
}

func (f *fakeInhibition) run(args ...string) clitest.Outcome {
	return clitest.Run(noun(clitest.Service[inhibition](f)), append([]string{"idle"}, args...)...)
}

func done(out string) clitest.Outcome { return clitest.Outcome{Out: out} }

func failed(status int, verb, why string) clitest.Outcome {
	return clitest.Outcome{Status: status, Err: "lysctl idle " + verb + ": " + why + "\n"}
}

func TestCommandsWhileItIsOff(t *testing.T) {
	for _, tc := range []struct {
		args  []string
		want  clitest.Outcome
		calls []string
	}{
		{[]string{"status"}, done("Kept awake\toff\nEnds\t\nRemaining\t\nDuration\t30m0s\nApps\t\n"), nil},
		{[]string{"status", "--json"}, done(`{"awake":false,"duration_seconds":1800,"holds":[]}` + "\n"), nil},
		{[]string{"on"}, done("on\t30m0s\n"), []string{"enable 30m0s"}},
		{[]string{"on", "90"}, done("on\t1h30m0s\n"), []string{"enable 1h30m0s"}},
		{[]string{"on", "45s", "--json"}, done(`{"awake":true,"duration_seconds":45}` + "\n"), []string{"enable 45s"}},
		{[]string{"on", "forever"}, done("on\tforever\n"), []string{"enable 0s"}},
		{[]string{"on", "forever", "--json"}, done(`{"awake":true,"duration_seconds":0}` + "\n"), []string{"enable 0s"}},
		{[]string{"off"}, done("off\n"), []string{"disable"}},
		{[]string{"off", "--json"}, done(`{"awake":false}` + "\n"), []string{"disable"}},
		{[]string{"toggle"}, done("on\t30m0s\n"), []string{"enable 30m0s"}},
		{[]string{"toggle", "2h"}, done("on\t2h0m0s\n"), []string{"enable 2h0m0s"}},
		{[]string{"duration"}, done("30m0s\n"), nil},
		{[]string{"duration", "1h30m"}, done("1h30m0s\n"), []string{"duration 1h30m0s"}},
		{[]string{"duration", "forever", "--json"}, done(`{"duration_seconds":0}` + "\n"), []string{"duration 0s"}},
		{[]string{"holds"}, clitest.Outcome{Err: "No app keeps the desktop awake.\n"}, nil},
		{[]string{"holds", "--json"}, done("[]\n"), nil},
	} {
		t.Run(fmt.Sprint(tc.args), func(t *testing.T) {
			fake := newFakeInhibition()
			if got := fake.run(tc.args...); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
			if !slices.Equal(fake.calls, tc.calls) {
				t.Errorf("called %q, want %q", fake.calls, tc.calls)
			}
		})
	}
}

func TestCommandsWhileItIsOn(t *testing.T) {
	const holdsJSON = `[{"id":3,"app":"Firefox","reason":"Playing video"},{"id":4,"app":"Firefox","reason":"Playing audio"},{"id":7,"app":"VLC","reason":"Film"}]`
	for _, tc := range []struct {
		args  []string
		want  clitest.Outcome
		calls []string
	}{
		{[]string{"status"}, done("Kept awake\ton\nEnds\t2026-03-10 14:10\nRemaining\t10m0s\nDuration\t30m0s\nApps\tFirefox, VLC\n"), nil},
		{[]string{"status", "--json"}, done(`{"awake":true,"ends":"2026-03-10T14:10:00Z","duration_seconds":1800,"holds":` + holdsJSON + `,"remaining_seconds":600}` + "\n"), nil},
		{[]string{"holds"}, done("Firefox\tPlaying video\t3\nFirefox\tPlaying audio\t4\nVLC\tFilm\t7\n"), nil},
		{[]string{"toggle", "2h"}, done("off\n"), []string{"disable"}},
		{[]string{"on", "5m"}, done("on\t5m0s\n"), []string{"enable 5m0s"}},
	} {
		t.Run(fmt.Sprint(tc.args), func(t *testing.T) {
			fake := awakeFor(10 * time.Minute)
			if got := fake.run(tc.args...); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
			if !slices.Equal(fake.calls, tc.calls) {
				t.Errorf("called %q, want %q", fake.calls, tc.calls)
			}
		})
	}
}

func TestAMalformedDurationReachesNobody(t *testing.T) {
	for _, args := range [][]string{{"on", "soon"}, {"on", ""}, {"on", "0"}, {"on", "-5m"}, {"on", "9999999h"}, {"toggle", "never"}, {"duration", "0s"}, {"off", "5m"}} {
		fake := newFakeInhibition()
		if got := fake.run(args...); got.Status != 2 || got.Out != "" || len(fake.calls) != 0 {
			t.Errorf("%q: %+v and called %q, want status 2 and no call", args, got, fake.calls)
		}
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, args := range [][]string{{"status"}, {"on"}, {"on", "5m"}, {"off"}, {"toggle"}, {"duration"}, {"duration", "5m"}, {"holds"}, {"watch"}} {
		fake := newFakeInhibition()
		fake.failure = errors.New("no idle")
		if got, want := fake.run(args...), failed(1, args[0], "the fake service: no idle"); got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
	}
}

func TestForeverIsCompleted(t *testing.T) {
	for _, verb := range []string{"on", "toggle", "duration"} {
		got := clitest.Run(noun(clitest.Service[inhibition](newFakeInhibition())), "__complete", "idle", verb, "f")
		if want := "forever\tuntil it is turned off\n:4\n"; got.Out != want {
			t.Errorf("%s: got %q, want %q", verb, got.Out, want)
		}
	}
}

func following() []idleinhibitipc.Status {
	timed := awakeFor(10 * time.Minute).now
	endless := timed
	endless.Ends, endless.Holds = time.Time{}, nil
	return []idleinhibitipc.Status{newFakeInhibition().now, timed, endless}
}

func TestWatchPrintsEachChange(t *testing.T) {
	fake := newFakeInhibition()
	fake.follows = following()
	if got, want := fake.run("watch"), done("off\non\t2026-03-10 14:10\tFirefox, VLC\non\tforever\n"); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestOnATerminal(t *testing.T) {
	for _, args := range [][]string{{"status"}, {"on"}, {"holds"}, {"watch"}} {
		fake := awakeFor(10 * time.Minute)
		fake.follows = following()
		got := clitest.Terminal.Run(noun(clitest.Service[inhibition](fake)), append([]string{"idle"}, args...)...)
		clitest.Golden(t, args[0]+".golden", got.Out)
	}
}
