package main

import (
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const linksGraph = `{
  "accounts/store": {"imports": ["lib/disk"], "testImports": ["accounts/storetest"]},
  "accounts/storetest": {"imports": ["accounts/store"], "embeds": ["accounts/storetest/testdata/db"]},
  "ctl/cmd": {"imports": ["ctl/ops"]},
  "ctl/ops": {"imports": ["accounts/store"], "testImports": ["accounts/storetest"]},
  "lib/clock": {"testImports": ["lib/clocktest"]},
  "lib/clocktest": {},
  "lib/disk": {},
  "lib/font": {"embeds": ["lib/font/testdata/shipped.ttf"]},
  "lib/srcroot": {},
  "viewer/app": {"imports": ["lib/font"]},
  "wm/core": {"imports": ["lib/disk"], "testImports": ["ctl/ops", "wm/coretest"]},
  "wm/coretest": {}
}`

func linksFixture(changes map[string]string) (fstest.MapFS, Config) {
	files := map[string]string{
		"nix/go-packages.json":    linksGraph,
		"nix/session-vm.nix":      `{db = ../accounts/store/testdata/old.db;}`,
		"login/nix/checks.nix":    `{goTests = ["lib/clock"]; log = import ../../wm/nix/log.nix;}`,
		"viewer/app/app_test.go":  `var clip = filepath.Join("..", "..", "ui", "media", "testdata", name)`,
		"polkit/agent/a_test.go":  `var font = "../../lib/font/testdata/test.ttf"`,
		"accounts/store/store.go": "package store",
	}
	maps.Copy(files, changes)
	tree := fstest.MapFS{}
	for name, content := range files {
		tree[name] = &fstest.MapFile{Data: []byte(content)}
	}
	return tree, Config{Components: map[string]Component{
		"repository": {Paths: []string{"nix/", "ci/"}, AffectsAll: true, GoPackages: "nix/go-packages.json"},
		"accounts":   {}, "ctl": {}, "lib": {}, "login": {Depends: []string{"wm"}}, "polkit": {}, "ui": {}, "viewer": {}, "wm": {},
	}}
}

func readLinksOf(t *testing.T, tree fs.FS, cfg Config) links {
	t.Helper()
	l, err := readLinks(tree, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestAChangeToTestsAffectsOnlyWhatRunsThem(t *testing.T) {
	tree, cfg := linksFixture(nil)
	l := readLinksOf(t, tree, cfg)
	all := slices.Sorted(maps.Keys(cfg.Components))
	for _, tc := range []struct {
		name, file string
		want       []string
	}{
		{"a test's source", "accounts/store/store_test.go", []string{"accounts"}},
		{"a deleted test's source", "accounts/gone/gone_test.go", []string{"accounts"}},
		{"test data", "accounts/store/testdata/new.db", []string{"accounts"}},
		{"a package only tests import", "accounts/storetest/storetest.go", []string{"accounts", "ctl"}},
		{"what such a package embeds", "accounts/storetest/testdata/db", []string{"accounts", "ctl"}},
		{"test data another component's tests read by its elements", "ui/media/testdata/tone.mp3", []string{"ui", "viewer"}},
		{"test data another component's tests read by its path", "lib/font/testdata/test.ttf", []string{"lib", "polkit"}},
		{"a test's source beside test data others read", "lib/font/testdata/font_test.go", []string{"lib"}},
		{"a tool's test", "ci/affected/plan_test.go", []string{"repository"}},
		{"a shipped package", "accounts/store/store.go", []string{"accounts", "ctl", "wm"}},
		{"test data a shipped package embeds", "lib/font/testdata/shipped.ttf", []string{"accounts", "ctl", "lib", "login", "viewer", "wm"}},
		{"test data a shared Nix file takes", "accounts/store/testdata/old.db", []string{"accounts", "ctl", "wm"}},
		{"a test a Nix derivation compiles", "lib/clock/clock_test.go", []string{"accounts", "ctl", "lib", "login", "viewer", "wm"}},
		{"a package such a test imports", "lib/clocktest/clocktest.go", []string{"accounts", "ctl", "lib", "login", "viewer", "wm"}},
		{"a Nix file another component imports", "wm/nix/log.nix", []string{"login", "wm"}},
		{"a deleted package", "accounts/gone/gone.go", []string{"accounts", "ctl", "wm"}},
		{"a shared file in a testdata directory", "nix/testdata/x", all},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := l.affected(cfg.Components, l.split(cfg.Components, []string{tc.file}, packageChange{})); !slices.Equal(got, tc.want) {
				t.Errorf("%s affects %v, want %v", tc.file, got, tc.want)
			}
		})
	}
}

func TestAGoPackageIndexChangeOfTestImportsAffectsOnlyTheTests(t *testing.T) {
	tree, cfg := linksFixture(nil)
	l := readLinksOf(t, tree, cfg)
	for _, tc := range []struct {
		name, was, is string
		want          []string
	}{
		{"a test import", `"testImports": ["accounts/storetest"]},
  "accounts/storetest"`, `"testImports": []},
  "accounts/storetest"`, []string{"accounts", "repository"}},
		{"a package only tests import", `"accounts/storetest": {"imports": ["accounts/store"], `, `"accounts/storetest": {`, []string{"accounts", "ctl", "repository"}},
		{"an import", `"accounts/store": {"imports": ["lib/disk"], `, `"accounts/store": {`, []string{"accounts", "ctl", "repository", "wm"}},
		{"a test's import from outside the module", `"accounts/store": {`, `"accounts/store": {"testExternal": ["example.org/x"], `, []string{"accounts", "ctl", "repository", "wm"}},
		{"a test's import of the standard library", `"accounts/store": {`, `"accounts/store": {"testExternal": ["net/http"], `, []string{"accounts", "repository"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := strings.Replace(linksGraph, tc.was, tc.is, 1)
			if old == linksGraph {
				t.Fatal("the graph does not hold what the case replaces")
			}
			packages, err := changedGoPackages("nix/go-packages.json", []byte(old), []byte(linksGraph))
			if err != nil {
				t.Fatal(err)
			}
			got := l.affected(cfg.Components, l.split(cfg.Components, []string{"nix/go-packages.json"}, packages))
			if !slices.Equal(got, tc.want) {
				t.Errorf("affects %v, want %v", got, tc.want)
			}
		})
	}
}

func TestReadLinksRefusesWhatItCannotDerive(t *testing.T) {
	withRoot := strings.Replace(linksGraph, `"wm/coretest": {}`, `"wm/coretest": {"imports": ["lib/srcroot"]}`, 1)
	for _, tc := range []struct {
		name    string
		files   map[string]string
		readers map[string][]string
		want    string
	}{
		{"goTests that name no package", map[string]string{"login/nix/checks.nix": `{goTests = map f names;}`}, nil, "login/nix/checks.nix sets goTests"},
		{"goTests of a package that is gone", map[string]string{"login/nix/checks.nix": `{goTests = ["lib/gone"];}`}, nil, "login/nix/checks.nix sets goTests"},
		{"an undeclared import of the root finder", map[string]string{"nix/go-packages.json": withRoot}, nil, "wm/coretest reads from the repository's root"},
		{"an undeclared path to the root", map[string]string{"ui/anim/a_test.go": `const root = "../.."`}, nil, "ui/anim reads from the repository's root"},
		{"an undeclared path to the root by its elements", map[string]string{"ui/anim/a_test.go": `filepath.Join("..", "..")`}, nil, "ui/anim reads from the repository's root"},
		{"a declared package that reads nothing there", nil, map[string][]string{"wm/core": {}}, "root-readers names wm/core"},
		{"declared test data of no component", map[string]string{"nix/go-packages.json": withRoot}, map[string][]string{"wm/coretest": {"gone/testdata"}}, `"gone/testdata", which is in no component`},
		{"a declared package", map[string]string{"nix/go-packages.json": withRoot}, map[string][]string{"wm/coretest": {"ui/media/testdata"}}, ""},
		{"goTests completed from the file", map[string]string{"login/nix/checks.nix": `{goTests = map (p: "lib/${p}") names; names = ["clock"];}`}, nil, ""},
		{"no goTests", map[string]string{"login/nix/checks.nix": `{goTests = [];}`}, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree, cfg := linksFixture(tc.files)
			cfg.RootReaders = tc.readers
			_, err := readLinks(tree, cfg)
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Errorf("readLinks = %v, want an error with %q", err, tc.want)
			}
		})
	}
}

func TestDeclaredTestDataAffectsTheComponentThatReadsItFromTheRoot(t *testing.T) {
	tree, cfg := linksFixture(map[string]string{"ctl/cmd/c_test.go": `const root = "../.."`})
	cfg.RootReaders = map[string][]string{"ctl/cmd": {"accounts/store/testdata"}}
	l := readLinksOf(t, tree, cfg)
	if got, want := l.affected(cfg.Components, l.split(cfg.Components, []string{"accounts/store/testdata/new.db"}, packageChange{})), []string{"accounts", "ctl"}; !slices.Equal(got, want) {
		t.Errorf("affects %v, want %v", got, want)
	}
}

// The repository's own links, so that a rule that stops seeing one fails here
// and not by a check left out of a run.
func TestTheRepositorysTestsAffectWhatRunsThem(t *testing.T) {
	cfg, err := load(repository())
	if err != nil {
		t.Fatal(err)
	}
	l := readLinksOf(t, repository(), cfg)
	for _, tc := range []struct {
		file      string
		runs, not []string
	}{
		{"contacts/contactstest/contactstest.go", []string{"calendar", "contacts", "ctl", "mail", "shell"}, []string{"wm", "desktop", "repository"}},
		{"contacts/internal/client/load_test.go", []string{"contacts"}, []string{"calendar", "wm"}},
		{"ui/media/testdata/tone.mp3", []string{"desktop", "ui", "viewer"}, []string{"wm"}},
		{"lib/archive/testdata/aes256.zip", []string{"files", "lib"}, []string{"wm"}},
		{"desktop/docrender/testdata/cairo.pdf", []string{"desktop", "shell", "viewer"}, []string{"wm"}},
		{"lib/wallclock/wallclock_test.go", []string{"lib", "login"}, nil},
		{"lib/timerfd/timerfd_test.go", []string{"lib", "shell", "desktop-vms"}, nil},
		{"mail/store/testdata/0.5.6.db.gz", []string{"mail", "desktop-vms"}, nil},
		{"wm/internal/harness/harness_test.go", []string{"wm", "desktop-vms"}, nil},
	} {
		t.Run(tc.file, func(t *testing.T) {
			got := l.affected(cfg.Components, l.split(cfg.Components, []string{tc.file}, packageChange{}))
			for _, name := range tc.runs {
				if !slices.Contains(got, name) {
					t.Errorf("affects %v, want %s", got, name)
				}
			}
			for _, name := range tc.not {
				if slices.Contains(got, name) {
					t.Errorf("affects %v, not want %s", got, name)
				}
			}
			if _, err := fs.Stat(repository(), path.Dir(tc.file)); err != nil {
				t.Error(err)
			}
		})
	}
}
