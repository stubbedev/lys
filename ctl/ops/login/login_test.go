package login

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

type fakeLogin struct {
	path    string
	failure error
	calls   []string
}

func (f *fakeLogin) call(what ...string) error {
	f.calls = append(f.calls, strings.Join(what, " "))
	return f.failure
}

func (f *fakeLogin) SwitchUser(context.Context) error { return f.call("switch") }

func (f *fakeLogin) ApplyConfig(_ context.Context, file string) (string, error) {
	return f.path, f.call("apply", file)
}

func (f *fakeLogin) RecordCursor(context.Context) (string, error) { return f.path, f.call("record") }

func (f *fakeLogin) CheckPAM(_ context.Context, service string) error {
	return f.call("check", service)
}

func (f *fakeLogin) run(args ...string) clitest.Outcome {
	return clitest.Run(noun(clitest.Service[displayManager](f), clitest.Service[lockScreen](f)), append([]string{"login"}, args...)...)
}

func TestCommands(t *testing.T) {
	staged, err := filepath.Abs("greeter.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		path string
		call string
		says string
	}{
		{args: []string{"switch-user"}, call: "switch"},
		{args: []string{"apply-config", "greeter.yaml"}, path: "/var/runtime.yaml", call: "apply " + staged, says: "/var/runtime.yaml\n"},
		{args: []string{"apply-config", "greeter.yaml", "--json"}, path: "/var/runtime.yaml", call: "apply " + staged, says: "{\"path\":\"/var/runtime.yaml\"}\n"},
		{args: []string{"record-cursor"}, path: "/var/1000", call: "record", says: "/var/1000\n"},
		{args: []string{"record-cursor"}, call: "record", says: "The session names no cursor, so nothing was recorded\n"},
		{args: []string{"check-pam", "login"}, call: "check login"},
	} {
		fake := &fakeLogin{path: tc.path}
		if got := fake.run(tc.args...); got != (clitest.Outcome{Out: tc.says}) || !slices.Equal(fake.calls, []string{tc.call}) {
			t.Errorf("%v: %+v after %q, want %q after %q", tc.args, got, fake.calls, tc.says, tc.call)
		}
		fake = &fakeLogin{path: tc.path, failure: errors.New("not now")}
		if got := fake.run(tc.args...); got.Status != 1 || got.Out != "" || !strings.Contains(got.Err, "not now") {
			t.Errorf("%v failed: %+v, want status 1 and why", tc.args, got)
		}
	}
	for _, args := range [][]string{{"apply-config"}, {"apply-config", "a", "b"}, {"check-pam"}, {"switch-user", "alice"}} {
		fake := &fakeLogin{}
		if got := fake.run(args...); got.Status != 2 || len(fake.calls) != 0 {
			t.Errorf("%v: %+v after %q, want status 2 and no call", args, got, fake.calls)
		}
	}
}
