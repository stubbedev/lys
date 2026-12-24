package icon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/opstest"
	"github.com/stubbedev/lys/desktop/icons"
	"github.com/stubbedev/lys/desktop/icons/icontest"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/opener/openertest"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/xdg"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func TestLinksTheIconLibrary(t *testing.T) {
	links := opstest.Ours(opstest.Links(t, "."))
	if !slices.Contains(links, "desktop/icons") {
		t.Error("the noun does not link desktop/icons")
	}
	for _, unwanted := range []string{"lib/render", "lib/icons", "shell/service/launcher"} {
		if slices.Contains(links, unwanted) {
			t.Errorf("the noun links %s", unwanted)
		}
	}
}

const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M0 0h24v24z"/></svg>`

type desk struct {
	t    *testing.T
	root string
	cdn  *icontest.CDN
}

func newDesk(t *testing.T, configFile string) desk {
	t.Helper()
	root := t.TempDir()
	t.Setenv(xdg.DataHomeEnv, filepath.Join(root, "data"))
	t.Setenv(xdg.DataDirsEnv, filepath.Join(root, "system"))
	t.Setenv(xdg.ConfigHomeEnv, filepath.Join(root, "config"))
	d := desk{t, root, icontest.NewCDN(map[string]string{
		icons.Tabler.CDNURL("home"): svg,
		icons.Lucide.CDNURL("bell"): svg,
	})}
	d.write("config/lys-shell/config.yaml", configFile)
	return d
}

func (d desk) write(name, content string) string {
	d.t.Helper()
	path := filepath.Join(d.root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		d.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		d.t.Fatal(err)
	}
	return path
}

func (d desk) noun() op.Noun {
	return noun(op.Service[library]{Name: locale.Key("icon-service"), Dial: func(context.Context) (library, error) {
		manager, err := icons.NewManager(d.cdn.Client())
		return directory{Manager: manager}, err
	}})
}

func (d desk) run(c clitest.Console, args ...string) clitest.Outcome {
	d.t.Helper()
	got := c.Run(d.noun(), append([]string{"icon"}, args...)...)
	got.Out, got.Err = strings.ReplaceAll(got.Out, d.root, "ROOT"), strings.ReplaceAll(got.Err, d.root, "ROOT")
	return got
}

func (d desk) steps(steps []step) {
	d.t.Helper()
	for _, s := range steps {
		if got := d.run(clitest.Console{}, s.args...); got != s.want {
			d.t.Errorf("%q: got %+v, want %+v", s.args, got, s.want)
		}
	}
}

type step struct {
	args []string
	want clitest.Outcome
}

func TestInstallingListingAndRemoving(t *testing.T) {
	d := newDesk(t, "")
	d.write("system/lys-shell/icons/hicolor/scalable/actions/lys-packaged-symbolic.svg", svg)
	own := d.write("own/my logo.svg", svg)
	d.write("own/si-brand.svg", svg)
	d.write("own/torn.svg", "<svg")
	if err := os.Mkdir(filepath.Join(d.root, "empty"), 0o750); err != nil {
		t.Fatal(err)
	}
	const notFound = "cannot fetch icon 'gone' from cdn: HTTP 404 Not Found"
	d.steps([]step{
		{[]string{"list", "--set", "imported"}, clitest.Outcome{Err: "No such icons are installed.\n"}},
		{[]string{"install", "tabler", "home", "gone"}, clitest.Outcome{Out: "tb-home-symbolic\tinstalled\ngone\t" + notFound + "\n"}},
		{[]string{"install", "tabler", "home", "gone", "--json"}, clitest.Outcome{Out: `{"icons":["tb-home-symbolic"],"failed":[{"icon":"gone","error":"` + notFound + `"}]}` + "\n"}},
		{[]string{"install", "tabler", "gone"}, clitest.Outcome{Status: 1, Err: "lysctl icon install: the icons: no icon was installed: gone: " + notFound + "\n"}},
		{[]string{"import", own, "logo"}, clitest.Outcome{Out: "cm-logo-symbolic\tinstalled\n"}},
		{[]string{"import", filepath.Join(d.root, "empty")}, clitest.Outcome{Err: "There are no SVG files in it.\n"}},
		{[]string{"list", "--set", "tabler"}, clitest.Outcome{Out: "tb-home-symbolic\ttabler\n"}},
		{[]string{"list", "logo"}, clitest.Outcome{Out: "cm-logo-symbolic\timported\n"}},
		{[]string{"list", "packaged", "--json"}, clitest.Outcome{Out: `[{"name":"lys-packaged-symbolic","set":"lys"}]` + "\n"}},
		{[]string{"export", filepath.Join(d.root, "out")}, clitest.Outcome{Out: "3\ticons in ROOT/out\n"}},
		{[]string{"remove", "cm-logo-symbolic", "tb-home-symbolic", "--yes"}, clitest.Outcome{Out: "cm-logo-symbolic, tb-home-symbolic\tremoved\n"}},
		{[]string{"remove", "lys-packaged-symbolic", "--yes"}, clitest.Outcome{Status: 1, Err: "lysctl icon remove: the icons: icon 'lys-packaged-symbolic' not found\n"}},
		{[]string{"list"}, clitest.Outcome{Out: "lys-packaged-symbolic\tlys\n"}},
	})
	got := d.run(clitest.Console{}, "import", filepath.Join(d.root, "own"))
	if got.Status != 0 || !strings.HasPrefix(got.Out, "cm-my logo-symbolic\tinstalled\nsi-brand-symbolic\tinstalled\ntorn.svg\tinvalid SVG content") {
		t.Errorf("importing a directory: got %+v", got)
	}
}

func TestWhatIsNoCommandLine(t *testing.T) {
	d := newDesk(t, "")
	own := d.write("logo.svg", svg)
	for _, args := range [][]string{
		{"install", "nowhere", "home"},
		{"install", "tabler"},
		{"import", own},
		{"list", "--set", "nowhere"},
		{"remove", "tb-home-symbolic"},
	} {
		if got := d.run(clitest.Console{}, args...); got.Status != 2 || got.Err == "" {
			t.Errorf("%q: got %+v, want a misuse", args, got)
		}
	}
}

func TestRemovingAsksForWhat(t *testing.T) {
	d := newDesk(t, "")
	d.run(clitest.Console{}, "install", "tabler", "home")
	got := d.run(clitest.Console{Interactive: true, Input: "n\n"}, "remove", "tb-home-symbolic")
	if got.Status != 4 || !strings.Contains(got.Err, "Remove tb-home-symbolic?") {
		t.Errorf("got %+v, want to be asked", got)
	}
	if left := d.run(clitest.Console{}, "list"); left.Out != "tb-home-symbolic\ttabler\n" {
		t.Errorf("got %+v, want the icon there", left)
	}
}

func TestTheConfigsIconsAreInstalled(t *testing.T) {
	d := newDesk(t, "modules:\n  clock:\n    icon-name: ld-bell-symbolic\n  cpu:\n    icon-name: cm-mine-symbolic\n")
	fromConfig := func(o clitest.Outcome) []string {
		return slices.DeleteFunc(strings.Split(o.Out, "\n"), func(line string) bool {
			return !strings.HasPrefix(line, symbolic.Bell) && !strings.HasPrefix(line, "cm-mine-symbolic")
		})
	}
	bundled := d.run(clitest.Console{}, "setup", "--json")
	if !strings.HasPrefix(bundled.Out, `{"directory":"ROOT/data/lys-shell/icons/hicolor/scalable/actions","icons":["`) {
		t.Errorf("setup: got %.120s, %q", bundled.Out, bundled.Err)
	}
	d.run(clitest.Console{}, "remove", symbolic.Bell, "--yes")
	missing := d.run(clitest.Console{}, "missing")
	if want := []string{"cm-mine-symbolic\timported\ticon import", "ld-bell-symbolic\tlucide\ticon sync"}; !slices.Equal(fromConfig(missing), want) {
		t.Errorf("missing: got %+v, want %q", missing, want)
	}
	synced := d.run(clitest.Console{}, "sync")
	if want := []string{"ld-bell-symbolic\tinstalled", "cm-mine-symbolic\timport it by hand"}; !slices.Equal(fromConfig(synced), want) {
		t.Errorf("sync: got %+v, want %q", synced, want)
	}
	d.steps([]step{
		{[]string{"missing", "--json"}, clitest.Outcome{Out: `[{"name":"cm-mine-symbolic","set":"imported","from":"import"}]` + "\n"}},
		{[]string{"sync", "--json"}, clitest.Outcome{Out: `{"icons":[],"failed":[],"skipped":["cm-mine-symbolic"]}` + "\n"}},
	})
}

func TestSets(t *testing.T) {
	d := newDesk(t, "")
	clitest.Golden(t, "sets.golden", d.run(clitest.Terminal, "sets").Out)
	clitest.Golden(t, "sets.json", d.run(clitest.Console{}, "sets", "--json").Out)
}

func TestCompletions(t *testing.T) {
	d := newDesk(t, "")
	d.write("system/lys-shell/icons/hicolor/scalable/actions/lys-packaged-symbolic.svg", svg)
	d.run(clitest.Console{}, "install", "tabler", "home")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"remove", ""}, "tb-home-symbolic\ttabler\n:4\n"},
		{[]string{"install", ""}, "tabler\ntabler-filled\nsimple-icons\nmaterial\nlucide\n:4\n"},
		{[]string{"list", "--set", ""}, "tabler\ntabler-filled\nsimple-icons\nmaterial\nlucide\nlys\nimported\n:4\n"},
	} {
		if got := clitest.Run(d.noun(), append([]string{"__complete", "icon"}, tc.args...)...); got.Out != tc.want {
			t.Errorf("%q: got %q, want %q", tc.args, got.Out, tc.want)
		}
	}
}

func connections(t *testing.T) *dial.Connections {
	c := dial.New()
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestOpenGivesTheDirectoryToTheFileManager(t *testing.T) {
	desktop := openertest.New(t)
	if got := clitest.Run(Noun(connections(t)), "icon", "open"); got.Status != 1 || !strings.Contains(got.Err, mediatype.Directory) {
		t.Errorf("without a file manager: got %+v", got)
	}
	manager := desktop.Handler(t, "files", mediatype.Directory)
	base := filepath.Join(desktop.Root, "data", identity.Name, "icons")
	if got := clitest.Run(Noun(connections(t)), "icon", "open"); got != (clitest.Outcome{Out: base + "\topened\n"}) {
		t.Errorf("got %+v", got)
	}
	if got := manager.Ran(t); got != fileuri.FromPath(base)+"|" {
		t.Errorf("the file manager ran with %q", got)
	}
}

type failing struct{ library }

var errDenied = errors.New("permission denied")

func (failing) List() ([]string, error)              { return nil, errDenied }
func (failing) Export(string) ([]string, error)      { return []string{"tb-a"}, errDenied }
func (failing) Wanted() ([]icons.MissingIcon, error) { return nil, errDenied }
func (failing) Open() error                          { return errDenied }
func (failing) Registry() *icons.Registry            { return icons.RegistryAt("/nowhere") }
func (failing) InstallBundle() ([]string, error)     { return []string{"tb-a"}, errDenied }

func TestAFailureIsReportedAndNothingElse(t *testing.T) {
	for _, args := range [][]string{{"list"}, {"export", "/tmp"}, {"missing"}, {"sync"}, {"open"}, {"setup"}} {
		want := clitest.Outcome{Status: 1, Err: "lysctl icon " + args[0] + ": the fake service: permission denied\n"}
		if got := clitest.Run(noun(clitest.Service[library](failing{})), append([]string{"icon"}, args...)...); got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
	}
}
