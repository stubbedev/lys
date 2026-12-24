package secret

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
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

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t, "lib/mediatype", "secrets/client", "secrets/secretbus", "secrets/transport")
}

const (
	login   = "/collection/login"
	work    = "/collection/work"
	hidden  = "hunter2"
	refused = "the user dismissed the prompt"
)

type fakeKeyring struct {
	collections []Collection
	items       []Item
	values      map[string]string
	stored      []Stored
	unlocked    []string
	dismissal   error
	failure     error
}

func (f *fakeKeyring) Collections(context.Context) ([]Collection, error) {
	return slices.Clone(f.collections), f.failure
}

func (f *fakeKeyring) locked(path string) bool {
	return slices.ContainsFunc(f.collections, func(c Collection) bool { return c.Path == path && c.Locked })
}

func (f *fakeKeyring) Items(_ context.Context, query string) ([]Item, error) {
	var items []Item
	for _, i := range f.items {
		if f.locked(i.Collection) {
			i = Item{Path: i.Path, Collection: i.Collection, Locked: true}
		}
		if strings.Contains(strings.ToLower(i.Label), strings.ToLower(query)) {
			items = append(items, i)
		}
	}
	return items, f.failure
}

func (f *fakeKeyring) Unlock(_ context.Context, path string) error {
	f.unlocked = append(f.unlocked, path)
	for i, c := range f.collections {
		f.collections[i].Locked = c.Locked && c.Path != path
	}
	return f.dismissal
}

func (f *fakeKeyring) Read(_ context.Context, path string) (string, error) {
	return f.values[path], f.failure
}

func (f *fakeKeyring) Store(_ context.Context, as Stored, value string) error {
	f.stored = append(f.stored, as)
	f.values[as.Label] = value
	return f.failure
}

func (f *fakeKeyring) Remove(_ context.Context, path string) error {
	delete(f.values, path)
	return f.failure
}

func filled() *fakeKeyring {
	at := func(minute int) time.Time { return time.Date(2026, 12, 23, 11, minute, 0, 0, time.UTC) }
	return &fakeKeyring{
		collections: []Collection{{Path: login, Label: "Login", Items: 2}, {Path: work, Label: "Work", Locked: true, Items: 2}},
		items: []Item{
			{Path: login + "/1", Collection: login, Label: "GitHub token", Attributes: map[string]string{"user": "ada", "service": "github"}, Created: at(0), Modified: at(5)},
			{Path: login + "/2", Collection: login, Label: "Router", Attributes: map[string]string{}},
			{Path: work + "/1", Collection: work, Label: "VPN"},
			{Path: work + "/2", Collection: work, Label: "VPN"},
		},
		values: map[string]string{login + "/1": hidden, login + "/2": "one\ntwo\n", work + "/1": "\xff\x00", work + "/2": "x"},
	}
}

func run(c clitest.Console, k *fakeKeyring, args ...string) clitest.Outcome {
	return c.Run(noun(clitest.Service[keyring](k)), append([]string{"secret"}, args...)...)
}

func TestReading(t *testing.T) {
	const (
		github = "GitHub token\t2026-12-23 12:05\tunlocked\t/collection/login/1\tservice=github user=ada\n"
		router = "Router\t\tunlocked\t/collection/login/2\t\n"
		sealed = "\t\tlocked\t/collection/work/1\t\n\t\tlocked\t/collection/work/2\t\n"
	)
	for _, tc := range []struct {
		args []string
		want clitest.Outcome
	}{
		{[]string{"list"}, clitest.Outcome{Out: github + router + sealed}},
		{[]string{"list", "Router"}, clitest.Outcome{Out: router}},
		{[]string{"list", "Router", "--json"}, clitest.Outcome{Out: `[{"path":"/collection/login/2","collection":"/collection/login","label":"Router","attributes":{},"locked":false}]` + "\n"}},
		{[]string{"list", "absent"}, clitest.Outcome{Err: "No secrets were found in the unlocked collections.\n"}},
		{[]string{"list", "--collection", "work"}, clitest.Outcome{Out: sealed}},
		{[]string{"list", "-c", login}, clitest.Outcome{Out: github + router}},
		{[]string{"list", "-c", "absent"}, clitest.Outcome{Status: 1, Err: "lysctl secret list: the fake service: no collection is called \"absent\"\n"}},
		{[]string{"collections"}, clitest.Outcome{Out: "Login\t2\tunlocked\t/collection/login\nWork\t2\tlocked\t/collection/work\n"}},
		{[]string{"get", "github"}, clitest.Outcome{Status: 1, Err: "lysctl secret get: the fake service: no secret is called \"github\"\n"}},
		{[]string{"get", "github TOKEN"}, clitest.Outcome{Out: hidden}},
		{[]string{"get", "GitHub token"}, clitest.Outcome{Out: hidden}},
		{[]string{"get", "GitHub token", "--json"}, clitest.Outcome{Out: `{"item":"/collection/login/1","value":"hunter2"}` + "\n"}},
		{[]string{"get", login + "/2"}, clitest.Outcome{Out: "one\ntwo\n"}},
		{[]string{"get", work + "/1"}, clitest.Outcome{Out: "\xff\x00"}},
		{[]string{"get", "VPN"}, clitest.Outcome{Status: 1, Err: "lysctl secret get: the fake service: 2 secrets are called \"VPN\"; name one of them by its path\n"}},
	} {
		if got := run(clitest.Console{}, filled(), tc.args...); got != tc.want {
			t.Errorf("%q: got %+v, want %+v", tc.args, got, tc.want)
		}
	}
}

func TestALabelUnlocksOnlyWhatMayHoldIt(t *testing.T) {
	for _, tc := range []struct {
		label     string
		dismissal error
		status    int
		unlocked  []string
	}{
		{"Router", nil, 0, nil},
		{login + "/1", nil, 0, nil},
		{"Safe", nil, 0, []string{work}},
		{"absent", nil, 1, []string{work}},
		{"Safe", op.Kinded(op.Refused, errors.New(refused)), 4, []string{work}},
	} {
		fake := filled()
		fake.items[2].Label, fake.dismissal = "Safe", tc.dismissal
		if got := run(clitest.Console{}, fake, "get", tc.label); got.Status != tc.status || !slices.Equal(fake.unlocked, tc.unlocked) {
			t.Errorf("%s: got %+v and unlocked %q, want status %d and %q", tc.label, got, fake.unlocked, tc.status, tc.unlocked)
		}
	}
}

func TestASecretThatIsNotTextIsNoJSON(t *testing.T) {
	got := run(clitest.Console{}, filled(), "get", work+"/1", "--json")
	if got.Status != 1 || got.Out != "" || !strings.Contains(got.Err, "the secret is not text") {
		t.Errorf("got %+v, want a failure that says why", got)
	}
}

func TestStoring(t *testing.T) {
	for _, tc := range []struct {
		name    string
		console clitest.Console
		args    []string
		status  int
		stored  Stored
		value   string
	}{
		{"piped", clitest.Console{Input: hidden + "\n"}, []string{"Wi-Fi", "-"}, 0, Stored{"Wi-Fi", map[string]string{}}, hidden},
		{"a key", clitest.Console{Input: "BEGIN\nEND\n"}, []string{"Key", "-"}, 0, Stored{"Key", map[string]string{}}, "BEGIN\nEND\n"},
		{"typed", clitest.Console{Input: hidden + "\n", Interactive: true}, []string{"Wi-Fi", "-", "-a", "ssid=home", "--attribute", "url=a=b"}, 0, Stored{"Wi-Fi", map[string]string{"ssid": "home", "url": "a=b"}}, hidden},
		{"on the command line", clitest.Console{}, []string{"Wi-Fi", hidden}, 2, Stored{}, ""},
		{"without a value", clitest.Console{}, []string{"Wi-Fi", "-"}, 2, Stored{}, ""},
		{"without a label", clitest.Console{Input: hidden}, []string{"", "-"}, 2, Stored{}, ""},
		{"with half an attribute", clitest.Console{Input: hidden}, []string{"Wi-Fi", "-", "-a", "ssid"}, 2, Stored{}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeKeyring{values: map[string]string{}}
			got := run(tc.console, fake, append([]string{"set"}, tc.args...)...)
			if got.Status != tc.status || strings.Contains(got.Out+got.Err, hidden) {
				t.Errorf("got %+v, want status %d and no secret", got, tc.status)
			}
			if tc.status != 0 {
				if len(fake.stored) != 0 {
					t.Errorf("stored %+v", fake.stored)
				}
				return
			}
			if len(fake.stored) != 1 || fake.stored[0].Label != tc.stored.Label || !maps.Equal(fake.stored[0].Attributes, tc.stored.Attributes) || fake.values[tc.stored.Label] != tc.value {
				t.Errorf("stored %+v with %q, want %+v with %q", fake.stored, fake.values, tc.stored, tc.value)
			}
		})
	}
}

func TestRemoving(t *testing.T) {
	for _, tc := range []struct {
		name    string
		console clitest.Console
		args    []string
		status  int
		removed bool
	}{
		{"confirmed", clitest.Console{Input: "y\n", Interactive: true}, []string{"GitHub token"}, 0, true},
		{"declined", clitest.Console{Input: "n\n", Interactive: true}, []string{"GitHub token"}, 4, false},
		{"by a script that says yes", clitest.Console{}, []string{login + "/1", "--yes"}, 0, true},
		{"by a script that does not", clitest.Console{}, []string{login + "/1"}, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := filled()
			got := run(tc.console, fake, append([]string{"remove"}, tc.args...)...)
			if _, held := fake.values[login+"/1"]; got.Status != tc.status || held == tc.removed || strings.Contains(got.Out+got.Err, hidden) {
				t.Errorf("got %+v with the secret held %v, want status %d and removed %v", got, held, tc.status, tc.removed)
			}
		})
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, args := range [][]string{{"list"}, {"collections"}, {"get", login + "/1"}, {"set", "Label", "-"}, {"remove", login + "/1", "--yes"}} {
		fake := filled()
		fake.failure = op.Kinded(op.Refused, errors.New(refused))
		want := clitest.Outcome{Status: 4, Err: "lysctl secret " + args[0] + ": the fake service: " + refused + "\n"}
		if got := run(clitest.Console{Input: hidden}, fake, args...); got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
	}
}

func TestCompletions(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"get", ""}, login + "/1\tGitHub token\n" + login + "/2\tRouter\n" + work + "/1\n" + work + "/2\n:4\n"},
		{[]string{"list", "--collection", ""}, login + "\tLogin\n" + work + "\tWork\n:4\n"},
	} {
		got := clitest.Run(noun(clitest.Service[keyring](filled())), append([]string{"__complete", "secret"}, tc.args...)...)
		if got.Out != tc.want {
			t.Errorf("%q: got %q, want %q", tc.args, got.Out, tc.want)
		}
	}
}

func TestOnATerminal(t *testing.T) {
	wide := clitest.Terminal
	wide.Width = 120
	clitest.Golden(t, "list.golden", run(wide, filled(), "list").Out)
	clitest.Golden(t, "collections.golden", run(wide, filled(), "collections").Out)
}
