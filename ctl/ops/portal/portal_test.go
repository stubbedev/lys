package portal

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/portal/permissions"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// fakeStore keeps the calls that change something.
type fakeStore struct {
	apps    []permissions.App
	failure error
	revoked []string
}

func newFakeStore() *fakeStore {
	return &fakeStore{apps: []permissions.App{
		{ID: "com.example.Chat", Grants: []permissions.Grant{
			{Table: permissions.Devices, ID: "camera", Value: "no"},
			{Table: permissions.Devices, ID: "microphone", Value: "yes"},
			{Table: permissions.Notifications, ID: "notification", Value: "yes"},
		}},
		{ID: "org.app", Grants: []permissions.Grant{
			{Table: permissions.Shortcuts, ID: "toggle-recording", Value: "Start or stop recording"},
		}},
	}}
}

func (f *fakeStore) List(context.Context) ([]permissions.App, error) { return f.apps, f.failure }

func (f *fakeStore) Revoke(_ context.Context, app string, table permissions.Table, entry string) (int, error) {
	if f.failure != nil {
		return 0, f.failure
	}
	f.revoked = append(f.revoked, fmt.Sprintf("%s %s %q", app, table, entry))
	if entry == "" {
		return 2, nil
	}
	return 1, nil
}

func (f *fakeStore) on(console clitest.Console, args ...string) clitest.Outcome {
	noun := noun(clitest.Service[store](f), op.Service[dialogs]{})
	return console.Run(noun, args...)
}

func done(out string) clitest.Outcome { return clitest.Outcome{Out: out} }

func failed(status int, verb, reason string) clitest.Outcome {
	return clitest.Outcome{Status: status, Err: "lysctl portal " + verb + ": " + reason + "\n"}
}

func TestPermissions(t *testing.T) {
	for _, tc := range []struct {
		name    string
		args    []string
		change  func(*fakeStore)
		want    clitest.Outcome
		revoked []string
	}{
		{
			name: "every permission of every app", args: []string{"portal", "list-permissions"},
			want: done("com.example.Chat\tdevices\tcamera\tno\ncom.example.Chat\tdevices\tmicrophone\tyes\n" +
				"com.example.Chat\tnotifications\tnotification\tyes\norg.app\tglobal-shortcuts\ttoggle-recording\tStart or stop recording\n"),
		},
		{
			name: "as JSON", args: []string{"portal", "list-permissions", "--json"}, change: func(f *fakeStore) { f.apps = f.apps[1:] },
			want: done(`[{"app":"org.app","table":"global-shortcuts","entry":"toggle-recording","granted":"Start or stop recording"}]` + "\n"),
		},
		{
			name: "none", args: []string{"portal", "list-permissions"}, change: func(f *fakeStore) { f.apps = nil },
			want: clitest.Outcome{Err: "No app was granted anything.\n"},
		},
		{
			name: "none as JSON", args: []string{"portal", "list-permissions", "--json"}, change: func(f *fakeStore) { f.apps = nil },
			want: done("[]\n"),
		},
		{
			name: "a store that fails", args: []string{"portal", "list-permissions"},
			change: func(f *fakeStore) { f.failure = errors.New("it is on fire") },
			want:   failed(1, "list-permissions", "the fake service: it is on fire"),
		},
		{
			name: "one entry", args: []string{"portal", "revoke-permission", "org.app", "devices", "camera"},
			want: done("revoked\t1\tpermission\n"), revoked: []string{`org.app devices "camera"`},
		},
		{
			name: "a whole table", args: []string{"portal", "revoke-permission", "org.app", "global-shortcuts"},
			want: done("revoked\t2\tpermissions\n"), revoked: []string{`org.app global-shortcuts ""`},
		},
		{
			name: "revoked as JSON", args: []string{"portal", "revoke-permission", "org.app", "usb", "--json"},
			want: done(`{"revoked":2}` + "\n"), revoked: []string{`org.app usb ""`},
		},
		{
			name: "what was not granted", args: []string{"portal", "revoke-permission", "org.app", "devices", "camera"},
			change: func(f *fakeStore) { f.failure = permissions.ErrNotGranted },
			want:   failed(1, "revoke-permission", "the fake service: not granted"),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeStore()
			if tc.change != nil {
				tc.change(f)
			}
			if got := f.on(clitest.Console{}, tc.args...); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
			if !slices.Equal(f.revoked, tc.revoked) {
				t.Errorf("revoked %q, want %q", f.revoked, tc.revoked)
			}
		})
	}
}

func TestNoSuchTable(t *testing.T) {
	f := newFakeStore()
	if got := f.on(clitest.Console{}, "portal", "revoke-permission", "org.app", "camera"); got.Status != 2 || got.Out != "" {
		t.Errorf("a table that there is not: %+v", got)
	}
	if len(f.revoked) != 0 {
		t.Errorf("it revoked %q", f.revoked)
	}
}

func TestCompletions(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{""}, "com.example.Chat\norg.app\n:4\n"},
		{[]string{"com.example.Chat", "devices", ""}, "camera\nmicrophone\n:4\n"},
		{[]string{"org.app", "devices", ""}, ":4\n"},
	} {
		got := newFakeStore().on(clitest.Console{}, append([]string{"__complete", "portal", "revoke-permission"}, tc.args...)...)
		if got.Out != tc.want {
			t.Errorf("%q: got %q, want %q", tc.args, got.Out, tc.want)
		}
	}
}

func TestOnATerminal(t *testing.T) {
	got := newFakeStore().on(clitest.Terminal, "portal", "list-permissions")
	clitest.Golden(t, "list-permissions.golden", got.Out)
}
