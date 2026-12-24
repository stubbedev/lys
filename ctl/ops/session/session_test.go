package session

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/ops/opstest"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func TestLinksOnlyItsClients(t *testing.T) {
	opstest.RequireLinks(t, "desktop/identity", "lib/logind", "lib/procwait", "lib/shellbus", "shell/service/sessionctl", "shell/service/shellipc")
}

// fakeSession is the shell, logind and the compositor at once, and keeps
// what it is asked.
type fakeSession struct {
	failure error
	calls   []string
}

func (f *fakeSession) call(what string) error {
	f.calls = append(f.calls, what)
	return f.failure
}

func (f *fakeSession) Lock(context.Context) error     { return f.call("lock") }
func (f *fakeSession) Logout(context.Context) error   { return f.call("logout") }
func (f *fakeSession) Reboot(context.Context) error   { return f.call("reboot") }
func (f *fakeSession) PowerOff(context.Context) error { return f.call("power off") }

func (f *fakeSession) Suspend(_ context.Context, how logind.PowerAction) error {
	return f.call("suspend " + how.String())
}

func (f *fakeSession) run(on clitest.Console, args ...string) clitest.Outcome {
	return on.Run(noun(clitest.Service[locker](f), clitest.Service[machine](f), clitest.Service[leaver](f)), append([]string{"session"}, args...)...)
}

func TestCommands(t *testing.T) {
	for _, tc := range []struct {
		args []string
		call string
	}{
		{[]string{"lock"}, "lock"},
		{[]string{"suspend"}, "suspend auto"},
		{[]string{"suspend", "hibernate"}, "suspend hibernate"},
		{[]string{"suspend", "suspend-then-hibernate"}, "suspend suspend-then-hibernate"},
		{[]string{"logout", "--yes"}, "logout"},
		{[]string{"reboot", "--yes"}, "reboot"},
		{[]string{"shutdown", "--yes"}, "power off"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			fake := &fakeSession{}
			if got := fake.run(clitest.Console{}, tc.args...); got != (clitest.Outcome{}) {
				t.Errorf("got %+v, want nothing said", got)
			}
			if !slices.Equal(fake.calls, []string{tc.call}) {
				t.Errorf("asked for %q, want %q", fake.calls, tc.call)
			}
			fake = &fakeSession{failure: errors.New("not now")}
			if got, want := fake.run(clitest.Console{}, tc.args...), "lysctl session "+tc.args[0]+": the fake service: not now\n"; got.Status != 1 || got.Err != want {
				t.Errorf("refused, it ended with %+v, want status 1 and %q", got, want)
			}
		})
	}
}

// What ends the session is asked about first, and is not done without a yes
// or by a script that does not say it.
func TestEndingTheSessionIsConfirmed(t *testing.T) {
	for _, verb := range []string{"logout", "reboot", "shutdown"} {
		for name, on := range map[string]clitest.Console{"no": {Input: "n\n", Interactive: true}, "script": {}} {
			fake := &fakeSession{}
			if got := fake.run(on, verb); got.Status == 0 || len(fake.calls) != 0 {
				t.Errorf("%s, %s: %+v and asked for %q, want a refusal", verb, name, got, fake.calls)
			}
		}
		fake := &fakeSession{}
		if got := fake.run(clitest.Console{Input: "y\n", Interactive: true}, verb); got.Status != 0 || len(fake.calls) != 1 {
			t.Errorf("%s, yes: %+v and asked for %q, want it done", verb, got, fake.calls)
		}
	}
}

func TestAnUnknownSleepReachesNobody(t *testing.T) {
	for _, how := range []string{"reboot", "poweroff", "nap", ""} {
		fake := &fakeSession{}
		if got := fake.run(clitest.Console{}, "suspend", how); got.Status != 2 || len(fake.calls) != 0 {
			t.Errorf("%q: %+v and asked for %q, want status 2 and no call", how, got, fake.calls)
		}
	}
}
