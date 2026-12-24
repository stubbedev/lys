package config

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/ops/opstest"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/schema"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func TestLinksTheConfigAndTheSchema(t *testing.T) {
	links := opstest.Ours(opstest.Links(t, "."))
	for _, want := range []string{"desktop/config", "shell/schema"} {
		if !slices.Contains(links, want) {
			t.Errorf("the noun does not link %s", want)
		}
	}
}

func home(t *testing.T, configFile string) string {
	t.Helper()
	t.Setenv(xdg.ConfigHomeEnv, t.TempDir())
	dir, err := config.Dir(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(configFile), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func run(c clitest.Console, args ...string) clitest.Outcome {
	return c.Run(Noun(config.StderrDiagnostics), append([]string{"config"}, args...)...)
}

func TestSettingsFollowTheFileAndTheOverrides(t *testing.T) {
	home(t, "bar:\n  location: left\n  scale: 1.1\n")
	for _, step := range []struct {
		args []string
		in   string
		want clitest.Outcome
	}{
		{args: []string{"get", "bar.location"}, want: clitest.Outcome{Out: "left\n"}},
		{args: []string{"get", "bar.location", "--json"}, want: clitest.Outcome{Out: `{"path":"bar.location","value":"left","source":"config"}` + "\n"}},
		{args: []string{"set", "bar.location", "bottom"}, want: clitest.Outcome{Out: "bar.location\tbottom\n"}},
		{args: []string{"get", "bar.location", "--json"}, want: clitest.Outcome{Out: `{"path":"bar.location","value":"bottom","source":"runtime"}` + "\n"}},
		{args: []string{"set", "bar.location", "-"}, in: "right\n", want: clitest.Outcome{Out: "bar.location\tright\n"}},
		{args: []string{"set", "bar.padding", "0.45", "--json"}, want: clitest.Outcome{Out: `{"path":"bar.padding","value":0.45,"source":"runtime"}` + "\n"}},
		{args: []string{"reset", "bar.location"}, want: clitest.Outcome{Out: "bar.location\tleft\n"}},
		{args: []string{"reset", "bar.location"}, want: clitest.Outcome{Out: "bar.location\tnot overridden\n"}},
		{args: []string{"reset", "bar.location", "--json"}, want: clitest.Outcome{Out: `{"path":"bar.location","value":"left","source":"config","cleared":false}` + "\n"}},
		{args: []string{"default", "bar.location"}, want: clitest.Outcome{Out: "top\n"}},
		{args: []string{"default", "bar.location", "--json"}, want: clitest.Outcome{Out: `{"path":"bar.location","value":"top"}` + "\n"}},
		{args: []string{"set", "modules.weather.weatherapi-key", "hunter2"}, want: clitest.Outcome{Out: "modules.weather.weatherapi-key\t(hidden)\n"}},
		{args: []string{"get", "modules.weather.weatherapi-key"}, want: clitest.Outcome{Out: "hunter2\n"}},
		{args: []string{"reset", "modules.weather.weatherapi-key"}, want: clitest.Outcome{Out: "modules.weather.weatherapi-key\tdropped\n"}},
		{args: []string{"reset-all", "--yes"}, want: clitest.Outcome{Out: "Every override\tdropped\n"}},
		{args: []string{"get", "bar.padding"}, want: clitest.Outcome{Out: "0.35\n"}},
	} {
		if got := run(clitest.Console{Input: step.in}, step.args...); got != step.want {
			t.Errorf("%q: got %+v, want %+v", step.args, got, step.want)
		}
	}
}

func TestWhatIsRefusedChangesNothing(t *testing.T) {
	dir := home(t, "")
	for _, tc := range []struct {
		args []string
		err  string
	}{
		{[]string{"set", "bar.location", "middle"}, "invalid value for 'bar.location': unknown variant `middle`, expected one of `top`, `bottom`, `left`, `right`"},
		{[]string{"set", "bar.nope", "1"}, "config: bar.nope names no config field"},
		{[]string{"set", "bar", "{location: left, locaton: right}"}, "config: bar.locaton names no config field"},
		{[]string{"reset", "modules.teapot"}, "unknown field 'teapot'"},
		{[]string{"get", "bar.nope"}, "invalid config field 'nope' in bar.nope: field not found"},
		{[]string{"get", "modules.weather.weatherapi-key"}, "modules.weather.weatherapi-key is not set"},
		{[]string{"default", "modules.weather.weatherapi-key"}, "modules.weather.weatherapi-key has no default"},
		{[]string{"list", "nope"}, `no section is called "nope"`},
	} {
		want := clitest.Outcome{Status: 1, Err: "lysctl config " + tc.args[0] + ": the config: " + tc.err + "\n"}
		if got := run(clitest.Console{}, tc.args...); got != want {
			t.Errorf("%q: got %+v, want %+v", tc.args, got, want)
		}
	}
	if got := run(clitest.Console{}, "reset-all"); got.Status != 2 {
		t.Errorf("reset-all by a script that does not say yes: got %+v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "runtime.yaml")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the overrides were written: %v", err)
	}
}

func TestAResetOfAKeyLysDoesNotKnowDropsIt(t *testing.T) {
	const kept = "bar:\n  location: left\nmodules:\n  teapot:\n    brew: true\n"
	for _, tc := range []struct {
		args []string
		out  string
	}{
		{[]string{"reset", "modules.teapot"}, "modules.teapot\tdropped\n"},
		{[]string{"reset", "modules.teapot", "--json"}, `{"path":"modules.teapot","value":null,"cleared":true}` + "\n"},
	} {
		dir := home(t, "")
		runtime := filepath.Join(dir, "runtime.yaml")
		if err := os.WriteFile(runtime, []byte(kept), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, want := run(clitest.Console{}, tc.args...), (clitest.Outcome{Out: tc.out}); got != want {
			t.Errorf("%q: got %+v, want %+v", tc.args, got, want)
		}
		if left, err := os.ReadFile(runtime); err != nil || string(left) != "bar:\n  location: left\n" {
			t.Errorf("%q left %q, %v", tc.args, left, err)
		}
		if got := run(clitest.Console{}, "reset", "modules.teapot"); got.Status != 1 {
			t.Errorf("a second reset: got %+v, want it refused", got)
		}
	}
}

func TestAKeyLeftOutOfASectionIsReported(t *testing.T) {
	var found []config.Diagnostic
	held := load(home(t, ""), func(d config.Diagnostic) { found = append(found, d) })
	change, err := held.Set(t.Context(), "modules.dashboard", "{dropdown-reboot-command: reboot-now, icon-override: star}")
	if err != nil {
		t.Fatal(err)
	}
	if len(change.Problems) != 1 || !strings.Contains(change.Problems[0], "modules.dashboard.dropdown-reboot-command") {
		t.Errorf("the change tells %q, want the removed key", change.Problems)
	}
	if change, err = held.Set(t.Context(), "modules.dashboard", "{icon-override: star}"); err != nil || change.Problems != nil {
		t.Errorf("a change without a problem tells %q, %v", change.Problems, err)
	}
	if len(found) != 1 || found[0].Field("Field") != "modules.dashboard.dropdown-reboot-command" || found[0].Hint != "modules.power.reboot-command" {
		t.Errorf("got %+v, want the removed key and where its setting went", found)
	}
	if _, err := held.Set(t.Context(), "modules.dashboard", "{dropdown-reboot-command: reboot-now}"); err == nil || len(found) != 1 {
		t.Errorf("got %v and %+v, want the error alone", err, found[1:])
	}
}

func TestOnlyTheFilesAreDiagnosed(t *testing.T) {
	dir := home(t, "bar:\n  location: sideways\n")
	var found []config.Diagnostic
	held := load(dir, func(d config.Diagnostic) { found = append(found, d) })
	if len(found) != 1 {
		t.Fatalf("got %v, want the location in the file", found)
	}
	if _, err := held.Set(t.Context(), "bar.location", "middle"); err == nil || len(found) != 1 {
		t.Errorf("got %v and %v, want the error alone", err, found[1:])
	}
}

func TestASectionGoesInAsItCameOut(t *testing.T) {
	home(t, "modules:\n  clock:\n    format: \"%H.%M\"\n    label-color: \"#abc\"\n")
	section := run(clitest.Console{}, "get", "modules.clock")
	home(t, "")
	if got := run(clitest.Console{Input: section.Out}, "set", "modules.clock", "-"); got.Status != 0 {
		t.Fatalf("got %+v", got)
	}
	if got := run(clitest.Console{}, "get", "modules.clock"); got != section {
		t.Errorf("got %+v, want %+v", got, section)
	}
}

func TestListing(t *testing.T) {
	home(t, "modules:\n  weather:\n    visual-crossing-key: hunter2\n")
	all := run(clitest.Console{}, "list")
	if n := strings.Count(all.Out, "\n"); n != len(config.LeafPaths()) || strings.Contains(all.Out, "hunter2") {
		t.Errorf("listed %d settings of %d, or a key", n, len(config.LeafPaths()))
	}
	got := run(clitest.Console{}, "list", "modules.weather.visual-crossing-key", "--json")
	if want := `[{"path":"modules.weather.visual-crossing-key","value":"(hidden)","source":"config"}]` + "\n"; got.Out != want {
		t.Errorf("got %+v, want %s", got, want)
	}
	home(t, "launcher:\n  search:\n    ai:\n      providers:\n        gw: {type: ollama, headers: {Authorization: hunter2, X-Key: $GW_KEY}}\n")
	const providers = config.AIProvidersPath
	got = run(clitest.Console{}, "list", providers, "--json")
	if want := `[{"path":"` + providers + `","value":{"gw":{"headers":{"Authorization":"(hidden)","X-Key":"$GW_KEY"},"type":"ollama"}},"source":"config"}]` + "\n"; got.Out != want {
		t.Errorf("got %+v, want %s", got, want)
	}
	if got := run(clitest.Console{}, "get", providers+".gw.headers.Authorization"); got.Out != "hunter2\n" {
		t.Errorf("got %+v, want the header that was asked for", got)
	}
	home(t, "")
	clitest.Golden(t, "list.golden", run(clitest.Terminal, "list", "share-picker").Out)
	clitest.Golden(t, "sections.golden", run(clitest.Console{}, "sections").Out)
}

func TestTheWholeDefaultIsAConfigFileWithEverySection(t *testing.T) {
	got := run(clitest.Console{}, "default")
	if got.Status != 0 || got.Err != "" || !strings.HasPrefix(got.Out, "imports: []\ngeneral:\n") {
		t.Fatalf("status %d, %q, begins %.60q", got.Status, got.Err, got.Out)
	}
	for _, line := range []string{"\nbar:\n", "\n  layout:\n", "\ndropdowns:\n", "\nmodules:\n", "\n  battery:\n", "\nosd:\n", "\nanimations:\n", "\n  padding: 0.35\n"} {
		if !strings.Contains(got.Out, line) {
			t.Errorf("the default lacks %q", line)
		}
	}
	if strings.Contains(got.Out, "extends") {
		t.Error("a setting without a value is written out")
	}
	if _, err := config.ParseYAML(got.Out); err != nil {
		t.Errorf("the default does not parse back: %v", err)
	}
}

func TestTheSchemaIsTheCommittedOne(t *testing.T) {
	if got := run(clitest.Console{}, "schema"); got != (clitest.Outcome{Out: schema.JSON()}) {
		t.Errorf("got %d bytes and %q, want the schema's %d", len(got.Out), got.Err, len(schema.JSON()))
	}
	if got := run(clitest.Console{}, "schema", "--json"); got.Status != 0 || !strings.HasPrefix(got.Out, `{"$defs"`) {
		t.Errorf("as JSON: got %.40q and %q", got.Out, got.Err)
	}
}

func TestCompletions(t *testing.T) {
	complete := func(args ...string) []string {
		out := clitest.Run(Noun(config.StderrDiagnostics), append([]string{"__complete", "config"}, args...)...).Out
		return strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	}
	for _, tc := range []struct {
		path string
		want []string
	}{
		{"bar.location", []string{"top", "bottom", "left", "right", ":4"}},
		{"modules.battery.icon-show", []string{"true", "false", ":4"}},
		{"bar.scale", []string{":4"}},
	} {
		if got := complete("set", tc.path, ""); !slices.Equal(got, tc.want) {
			t.Errorf("a value of %s: got %q, want %q", tc.path, got, tc.want)
		}
	}
	for _, tc := range []struct {
		verb, candidate string
		want            bool
	}{
		{"get", "bar\t", true},
		{"get", "bar.location\tLocation", true},
		{"set", "bar.location\tLocation", true},
		{"list", "modules.clock\t", true},
		{"list", "bar.location\t", false},
		{"reset", "bar.location\tLocation", true},
		{"reset", "bar\t", false},
	} {
		if got := slices.ContainsFunc(complete(tc.verb, ""), func(line string) bool { return strings.HasPrefix(line, tc.candidate) }); got != tc.want {
			t.Errorf("%s completes %q: got %v, want %v", tc.verb, tc.candidate, got, tc.want)
		}
	}
}

type failing struct{ settings }

var errFull = errors.New("the disk is full")

func (failing) Set(context.Context, string, string) (Change, error) { return Change{}, errFull }
func (failing) Reset(context.Context, string) (Reset, error)        { return Reset{}, errFull }
func (failing) ResetAll(context.Context) error                      { return errFull }

func TestAFailureToSaveIsReported(t *testing.T) {
	for _, args := range [][]string{{"set", "bar.location", "left"}, {"reset", "bar.location"}, {"reset-all", "--yes"}} {
		want := clitest.Outcome{Status: 1, Err: "lysctl config " + args[0] + ": the fake service: the disk is full\n"}
		got := clitest.Run(noun(clitest.Service[settings](failing{})), append([]string{"config"}, args...)...)
		if got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
	}
}
