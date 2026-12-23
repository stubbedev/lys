package shell

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// fakeShell keeps the calls that change something.
type fakeShell struct {
	running, started bool
	unanswered       error
	failure          error
	calls            []string
}

func (f *fakeShell) call(does string) error {
	if f.failure == nil {
		f.calls = append(f.calls, does)
	}
	return f.failure
}

func (f *fakeShell) Running(context.Context) (bool, error) { return f.running, f.failure }
func (f *fakeShell) Started(context.Context) (bool, error) { return f.started, f.unanswered }
func (f *fakeShell) Start(context.Context) error           { return f.call("start") }
func (f *fakeShell) Stop(context.Context) error            { return f.call("stop") }
func (f *fakeShell) Restart(context.Context) error         { return f.call("restart") }
func (f *fakeShell) Inspect(context.Context) error         { return f.call("inspect") }

func (f *fakeShell) on(args ...string) clitest.Outcome {
	return clitest.Run(noun(clitest.Service[shell](f)), append([]string{"shell"}, args...)...)
}

func done(out string) clitest.Outcome { return clitest.Outcome{Out: out} }

func refused(status int, verb, why string) clitest.Outcome {
	return clitest.Outcome{Status: status, Err: "lysctl shell " + verb + ": " + why + "\n"}
}

func TestStatusIsHowFarTheShellIs(t *testing.T) {
	for _, tc := range []struct {
		shell fakeShell
		want  State
	}{
		{fakeShell{}, Stopped},
		{fakeShell{running: true, unanswered: dbusx.ErrNotRunning}, Starting},
		{fakeShell{running: true}, Starting},
		{fakeShell{running: true, started: true}, Running},
	} {
		if got := tc.shell.on("status"); got != done(string(tc.want)+"\n") {
			t.Errorf("got %+v, want %s", got, tc.want)
		}
		if got := tc.shell.on("status", "--json"); got != done(`{"state":"`+string(tc.want)+`"}`+"\n") {
			t.Errorf("as JSON: got %+v, want %s", got, tc.want)
		}
	}
	unreadable := fakeShell{running: true, unanswered: errors.New("no answer")}
	if got, want := unreadable.on("status"), refused(1, "status", "the fake service: no answer"); got != want {
		t.Errorf("a shell that fails to say: got %+v, want %+v", got, want)
	}
}

func TestEveryOtherCommandIsOneCall(t *testing.T) {
	for _, verb := range []string{"start", "stop", "restart", "inspect"} {
		fake := fakeShell{}
		if got := fake.on(verb); got != done("") {
			t.Errorf("%s: got %+v", verb, got)
		}
		if !slices.Equal(fake.calls, []string{verb}) {
			t.Errorf("%s called %q", verb, fake.calls)
		}
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, operation := range noun(clitest.Service[shell](&fakeShell{})).Operations() {
		fake := fakeShell{failure: errors.New("no shell")}
		if got := fake.on(operation.Verb); got.Status != 1 || got.Out != "" || !strings.HasSuffix(got.Err, "no shell\n") {
			t.Errorf("%s: got %+v, want status 1 and why", operation.Verb, got)
		}
	}
}

func TestAMalformedCommandReachesNoShell(t *testing.T) {
	for _, operation := range noun(clitest.Service[shell](&fakeShell{})).Operations() {
		fake := fakeShell{}
		if got := fake.on(operation.Verb, "now"); got.Status != 2 || got.Out != "" || len(fake.calls) != 0 {
			t.Errorf("%s: %+v and called %q, want status 2 and no call", operation.Verb, got, fake.calls)
		}
	}
}
