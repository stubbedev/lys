package launcher

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/launcherbus"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func found() []launcherbus.Row {
	return []launcherbus.Row{
		{ID: "apps/app:firefox.desktop", Title: "Firefox", Subtitle: "Web Browser", Section: "Apps"},
		{Title: "84", Subtitle: "12 * 7", Section: "Calculator"},
	}
}

// fakeLauncher keeps every call.
type fakeLauncher struct {
	rows     []launcherbus.Row
	launches []string
	failure  error
	calls    []string
}

func newFakeLauncher() *fakeLauncher {
	return &fakeLauncher{rows: found(), launches: []string{"firefox.desktop", "foot.desktop"}}
}

func (f *fakeLauncher) call(format string, args ...any) error {
	if f.failure == nil {
		f.calls = append(f.calls, fmt.Sprintf(format, args...))
	}
	return f.failure
}

func (f *fakeLauncher) Search(_ context.Context, query string, limit uint32) ([]launcherbus.Row, error) {
	return f.rows, f.call("search %q %d", query, limit)
}

func (f *fakeLauncher) RunRow(_ context.Context, id rowid.ID) error { return f.call("run %s", id) }

func (f *fakeLauncher) History(_ context.Context, mode string) ([]string, error) {
	return f.launches, f.call("history %s", mode)
}

func (f *fakeLauncher) ClearHistory(context.Context) error { return f.call("clear") }

func (f *fakeLauncher) on(console clitest.Console, args ...string) clitest.Outcome {
	return console.Run(noun(clitest.Service[launcher](f)), append([]string{"launcher"}, args...)...)
}

func done(out string) clitest.Outcome { return clitest.Outcome{Out: out} }

func failed(status int, verb, why string) clitest.Outcome {
	return clitest.Outcome{Status: status, Err: "lysctl launcher " + verb + ": " + why + "\n"}
}

func TestCommands(t *testing.T) {
	rows := done("apps/app:firefox.desktop\tFirefox\tWeb Browser\tApps\n\t84\t12 * 7\tCalculator\n")
	for _, tc := range []struct {
		args  []string
		want  clitest.Outcome
		calls []string
	}{
		{args: []string{"search", "fire"}, want: rows, calls: []string{`search "fire" 20`}},
		{args: []string{"search", "fire fox", "-n", "2"}, want: rows, calls: []string{`search "fire fox" 2`}},
		{args: []string{"run", "apps/app:firefox.desktop"}, want: done(""), calls: []string{"run apps/app:firefox.desktop"}},
		{args: []string{"run", "lys-launcher://run/files/%2Fhome%2Fa%20b"}, want: done(""), calls: []string{"run files//home/a b"}},
		{args: []string{"history"}, want: done("firefox.desktop\nfoot.desktop\n"), calls: []string{"history drun"}},
		{args: []string{"history", "ssh"}, want: done("firefox.desktop\nfoot.desktop\n"), calls: []string{"history ssh"}},
		{args: []string{"clear", "--yes"}, want: done(""), calls: []string{"clear"}},
	} {
		fake := newFakeLauncher()
		if got := fake.on(clitest.Console{}, tc.args...); got != tc.want {
			t.Errorf("%q: got %+v, want %+v", tc.args, got, tc.want)
		}
		if !slices.Equal(fake.calls, tc.calls) {
			t.Errorf("%q: called %q, want %q", tc.args, fake.calls, tc.calls)
		}
	}
}

func TestInJSON(t *testing.T) {
	for verb, want := range map[string]string{
		"search fire": `[{"id":"apps/app:firefox.desktop","title":"Firefox","subtitle":"Web Browser","section":"Apps"},{"id":"","title":"84","subtitle":"12 * 7","section":"Calculator"}]` + "\n",
		"history":     `["firefox.desktop","foot.desktop"]` + "\n",
	} {
		if got := newFakeLauncher().on(clitest.Console{}, append(strings.Fields(verb), "--json")...); got != done(want) {
			t.Errorf("%s: got %+v, want %s", verb, got, want)
		}
	}
}

func TestAMalformedCommandReachesNoLauncher(t *testing.T) {
	for _, args := range [][]string{
		{"search"},
		{"search", "a", "b"},
		{"search", "a", "--limit", "-1"},
		{"run"},
		{"run", "firefox"},
		{"run", "lys-launcher://open/apps/a"},
		{"run", "lys-launcher://run/apps/a?b=c"},
		{"history", "drun", "run"},
		{"clear", "drun"},
	} {
		fake := newFakeLauncher()
		if got := fake.on(clitest.Console{}, args...); got.Status != 2 || got.Out != "" || len(fake.calls) != 0 {
			t.Errorf("%q: %+v and called %q, want status 2 and no call", args, got, fake.calls)
		}
	}
}

func TestClearAsksFirst(t *testing.T) {
	for _, tc := range []struct {
		console clitest.Console
		status  int
		calls   []string
	}{
		{clitest.Console{}, 2, nil},
		{clitest.Console{Interactive: true, Width: 80, Input: "n\n"}, 4, nil},
		{clitest.Console{Interactive: true, Width: 80, Input: "y\n"}, 0, []string{"clear"}},
	} {
		fake := newFakeLauncher()
		if got := fake.on(tc.console, "clear"); got.Status != tc.status || !slices.Equal(fake.calls, tc.calls) {
			t.Errorf("%+v: %+v and called %q, want status %d and %q", tc.console, got, fake.calls, tc.status, tc.calls)
		}
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	tried := map[string][]string{
		"search": {"search", "a"}, "run": {"run", "apps/a"}, "history": {"history"}, "clear": {"clear", "--yes"},
	}
	for _, operation := range noun(clitest.Service[launcher](newFakeLauncher())).Operations() {
		args, ok := tried[operation.Verb]
		if !ok {
			t.Errorf("%s is not tried", operation.Verb)
			continue
		}
		fake := newFakeLauncher()
		fake.failure = errors.New("no launcher")
		if got, want := fake.on(clitest.Console{}, args...), failed(1, operation.Verb, "the fake service: no launcher"); got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
	}
}

func TestOnATerminal(t *testing.T) {
	for _, args := range [][]string{{"search", "fire"}, {"history"}} {
		got := newFakeLauncher().on(clitest.Terminal, args...)
		clitest.Golden(t, args[0]+".golden", got.Out)
	}
}

func TestAnEmptyAnswerSaysSo(t *testing.T) {
	for verb, says := range map[string]string{"search a": "Nothing was found.\n", "history": "Nothing was launched.\n"} {
		if got := new(fakeLauncher).on(clitest.Console{}, strings.Fields(verb)...); got != (clitest.Outcome{Err: says}) {
			t.Errorf("%s: %+v, want %q", verb, got, says)
		}
	}
}

func TestTheOptionsOfRofi(t *testing.T) {
	t.Setenv(xdg.RuntimeDirEnv, t.TempDir())
	on := noun(clitest.Service[launcher](newFakeLauncher()))
	for _, name := range []string{"lysctl launcher", "rofi"} {
		for _, tc := range []struct {
			args   string
			status int
			says   string
		}{
			{"-version", 0, name + " "},
			{"-help", 0, "    " + name + " OPTION..."},
			{"-dmenu", 1, name + ": cannot connect to lys-shell launcher socket"},
			{"-no-lazy-grab", 1, "Error: nothing to show"},
		} {
			got := clitest.Console{Input: "a\nb\n"}.RunAs(on, append(strings.Fields(name), tc.args)...)
			if got.Status != tc.status || !strings.Contains(got.Out+got.Err, tc.says) {
				t.Errorf("%s %s: %+v, want status %d and %q", name, tc.args, got, tc.status, tc.says)
			}
		}
	}
}
