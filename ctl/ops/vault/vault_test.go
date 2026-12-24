package vault

import (
	"context"
	"errors"
	"slices"
	"strings"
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

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t, "lib/vaultserver", "secrets/secretbus", "secrets/vault")
}

const (
	hidden = "hunter2"
	master = "correct horse"
)

type fakeBitwarden struct {
	status  Status
	items   []Item
	asked   []string
	failure error
}

func (f *fakeBitwarden) Status(context.Context) (Status, error) { return f.status, f.failure }

func (f *fakeBitwarden) Items(_ context.Context, query string) ([]Item, error) {
	return slices.DeleteFunc(slices.Clone(f.items), func(i Item) bool { return !strings.Contains(i.Name, query) }), f.failure
}

func (f *fakeBitwarden) Value(_ context.Context, id string, field Field, password string) (Value, error) {
	f.asked = append(f.asked, id+" "+string(field)+" "+password)
	return Value{Item: id, Field: field, Value: hidden}, f.failure
}

func (f *fakeBitwarden) Lock(context.Context) error {
	f.asked = append(f.asked, "lock")
	return f.failure
}

func (f *fakeBitwarden) Sync(context.Context) error {
	f.asked = append(f.asked, "sync")
	return f.failure
}

func open() *fakeBitwarden {
	return &fakeBitwarden{
		status: Status{State: "unlocked", Email: "ada@example.org", Items: 4, LastSync: time.Date(2026, 12, 23, 11, 0, 0, 0, time.UTC)},
		items: []Item{
			{ID: "id-1", Type: "login", Name: "GitHub", Folder: "Work", Username: "ada", URIs: []string{"https://github.com"}, Fields: []string{"password", "username", "totp"}},
			{ID: "id-2", Type: "card", Name: "Bank", Fields: []string{"card-number", "card-code"}, CardBrand: "Visa"},
			{ID: "id-3", Type: "login", Name: "Bank", Fields: []string{"password"}},
			{ID: "id-4", Type: "ssh-key", Name: "Laptop"},
		},
	}
}

func run(c clitest.Console, b *fakeBitwarden, args ...string) clitest.Outcome {
	return c.Run(noun(clitest.Service[bitwarden](b)), append([]string{"vault"}, args...)...)
}

func TestCommands(t *testing.T) {
	const (
		github = "GitHub\tlogin\tada\tWork\tpassword username totp\tid-1\n"
		banks  = "Bank\tcard\t\t\tcard-number card-code\tid-2\nBank\tlogin\t\t\tpassword\tid-3\n"
		glance = "State\tunlocked\nAccount\tada@example.org\nItems\t4\nSynced\t2026-12-23 12:00\nSyncing\t\nError\t\n"
	)
	for _, tc := range []struct {
		args  []string
		input string
		want  clitest.Outcome
		asked []string
	}{
		{args: []string{"status"}, want: clitest.Outcome{Out: glance}},
		{args: []string{"status", "--json"}, want: clitest.Outcome{Out: `{"state":"unlocked","email":"ada@example.org","items":4,"syncing":false,"last_sync":"2026-12-23T11:00:00Z"}` + "\n"}},
		{args: []string{"list"}, want: clitest.Outcome{Out: github + banks + "Laptop\tssh-key\t\t\t\tid-4\n"}},
		{args: []string{"list", "GitHub", "--json"}, want: clitest.Outcome{Out: `[{"id":"id-1","type":"login","name":"GitHub","folder":"Work","favorite":false,"reprompt":false,"undecryptable":false,"username":"ada","uris":["https://github.com"],"fields":["password","username","totp"]}]` + "\n"}},
		{args: []string{"list", "absent"}, want: clitest.Outcome{Err: "No items were found.\n"}},
		{args: []string{"get", "github"}, want: clitest.Outcome{Out: hidden}, asked: []string{"id-1 password "}},
		{args: []string{"get", "GitHub", "totp", "--json"}, want: clitest.Outcome{Out: `{"item":"id-1","field":"totp","value":"hunter2"}` + "\n"}, asked: []string{"id-1 totp "}},
		{args: []string{"get", "id-2", "--password", "-"}, input: master + "\n", want: clitest.Outcome{Out: hidden}, asked: []string{"id-2 card-number " + master}},
		{args: []string{"get", "Bank"}, want: clitest.Outcome{Status: 1, Err: "lysctl vault get: the fake service: 2 items are called \"Bank\"; name one of them by its ID\n"}},
		{args: []string{"get", "absent"}, want: clitest.Outcome{Status: 1, Err: "lysctl vault get: the fake service: no item is called \"absent\"\n"}},
		{args: []string{"get", "Laptop"}, want: clitest.Outcome{Status: 1, Err: "lysctl vault get: the fake service: \"Laptop\" has no field to print\n"}},
		{args: []string{"lock"}, want: clitest.Outcome{Out: "The vault\tlocked\n"}, asked: []string{"lock"}},
		{args: []string{"lock", "--json"}, want: clitest.Outcome{Out: `{"state":"locked"}` + "\n"}, asked: []string{"lock"}},
		{args: []string{"sync"}, want: clitest.Outcome{Out: glance}, asked: []string{"sync"}},
	} {
		fake := open()
		if got := run(clitest.Console{Input: tc.input}, fake, tc.args...); got != tc.want || !slices.Equal(fake.asked, tc.asked) {
			t.Errorf("%q: got %+v after %q, want %+v after %q", tc.args, got, fake.asked, tc.want, tc.asked)
		}
	}
}

func TestMisuse(t *testing.T) {
	for _, args := range [][]string{{"get", "GitHub", "pin"}, {"get", "GitHub", "--password", master}} {
		fake := open()
		if got := run(clitest.Console{}, fake, args...); got.Status != 2 || len(fake.asked) != 0 || strings.Contains(got.Out+got.Err, master) {
			t.Errorf("%q: got %+v after %q, want a misuse that repeats no password", args, got, fake.asked)
		}
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, args := range [][]string{{"status"}, {"list"}, {"get", "id-1"}, {"lock"}, {"sync"}} {
		fake := open()
		fake.failure = errors.New("the vault is not open")
		want := clitest.Outcome{Status: 1, Err: "lysctl vault " + args[0] + ": the fake service: the vault is not open\n"}
		if got := run(clitest.Console{}, fake, args...); got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
	}
}

func TestCompletions(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"get", ""}, "id-1\tGitHub ada\nid-2\tBank\nid-3\tBank\nid-4\tLaptop\n:4\n"},
		{[]string{"get", "id-1", ""}, "username\npassword\ntotp\ncard-number\ncard-code\nemail\nnotes\n:4\n"},
	} {
		got := clitest.Run(noun(clitest.Service[bitwarden](open())), append([]string{"__complete", "vault"}, tc.args...)...)
		if got.Out != tc.want {
			t.Errorf("%q: got %q, want %q", tc.args, got.Out, tc.want)
		}
	}
}

func TestOnATerminal(t *testing.T) {
	failing := open()
	failing.status = Status{State: "locked", Email: "ada@example.org", Error: "the server is unreachable"}
	clitest.Golden(t, "status.golden", run(clitest.Terminal, open(), "status").Out)
	clitest.Golden(t, "failing.golden", run(clitest.Terminal, failing, "status").Out)
	clitest.Golden(t, "list.golden", run(clitest.Terminal, open(), "list").Out)
}
