package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

var testComponents = map[string]Component{
	"repository": {Paths: []string{"go.mod", "nix/"}, GoPackages: "nix/go-packages.json", AffectsAll: true, Jobs: []Job{{Name: "tidy", Runners: []Runner{X86_64}, Run: "just tidy-check"}}},
	"lib":        {Paths: []string{"docs/lib/xkb.md"}, Gates: []string{"vet", "test"}, Race: true},
	"ui":         {Gates: []string{"test"}, Shards: [][]ShardEntry{packages("./widget"), packages("./app", "./anim/...")}, Jobs: []Job{{Name: "GPU", Runners: []Runner{X86_64}, Run: "just in ui gpu"}}},
	"wm":         {Depends: []string{"ui"}, Package: true, VMs: [][]string{{"wm-vm"}, {"wm-vm-apps", "wm-vm-share"}}},
	"login":      {Depends: []string{"wm"}, Package: true, VMs: [][]string{{"login-vm"}}},
	"polkit":     {},
}

var everything = []string{"go.mod"}

var testConfig = Config{
	Components:    testComponents,
	ShardedGates:  []string{"test"},
	PackageInputs: []string{"go.mod", "packaging/", "{component}/packaging/", "{component}/justfile"},
	GoJobs: map[Runner][][]Target{
		X86_64:  {{target("ui/3")}, {target("ui/1"), target("ui/2"), target("lib:race")}, {target("lib:gates")}},
		AArch64: {{target("lib"), target("ui")}},
	},
}

func packages(patterns ...string) []ShardEntry {
	entries := make([]ShardEntry, len(patterns))
	for i, p := range patterns {
		entries[i] = ShardEntry{Package: p}
	}
	return entries
}

func target(s string) Target {
	t, err := parseTarget(s)
	if err != nil {
		panic(err)
	}
	return t
}

var testImports = map[string][]string{"ui": {"lib"}, "wm": {"lib"}, "login": {"lib", "ui"}, "polkit": {"lib"}}

func TestAChangeAffectsItsComponentAndWhatDependsOnIt(t *testing.T) {
	for _, tc := range []struct {
		changed []string
		want    []string
	}{
		{[]string{"ui/widget/box.go"}, []string{"login", "ui", "wm"}},
		{[]string{"wm/README.md"}, []string{"login", "wm"}},
		{[]string{"polkit/main.go"}, []string{"polkit"}},
		{[]string{"lib/dbusx/watch.go"}, []string{"lib", "login", "polkit", "ui", "wm"}},
		{[]string{"docs/lib/xkb.md"}, []string{"lib", "login", "polkit", "ui", "wm"}},
	} {
		if got := affected(testComponents, testImports, tc.changed, nil); !slices.Equal(got, tc.want) {
			t.Errorf("affected(%v) = %v, want %v", tc.changed, got, tc.want)
		}
	}
}

func TestDocsAndProseAffectNothing(t *testing.T) {
	for _, changed := range [][]string{{"docs/ui/widgets.md"}, {"README.md"}, {"docs/index.md", "AGENTS.md"}, nil} {
		if got := affected(testComponents, testImports, changed, nil); len(got) != 0 {
			t.Errorf("affected(%v) = %v, want nothing", changed, got)
		}
	}
}

func TestASharedFileAffectsEverything(t *testing.T) {
	for _, changed := range [][]string{{"go.mod"}, {"nix/go.nix"}, {"README.md", "nix/shell.nix"}} {
		if got := affected(testComponents, testImports, changed, nil); len(got) != len(testComponents) {
			t.Errorf("affected(%v) = %v, want every component", changed, got)
		}
	}
}

func TestAPathOfABaseNameMatchesItInAnyDirectory(t *testing.T) {
	components := map[string]Component{"lint": {Paths: []string{"**/*.nix", "**/justfile"}}}
	for file, want := range map[string]bool{
		"flake.nix":           true,
		"shell/tests/a.nix":   true,
		"justfile":            true,
		"wm/justfile":         true,
		"wm/justfile.bak":     false,
		"docs/nix.md":         false,
		"shell/tests/a.nix/x": false,
	} {
		if got := len(affected(components, nil, []string{file}, nil)) == 1; got != want {
			t.Errorf("%s affects the component: %v, want %v", file, got, want)
		}
	}
}

func TestValidateRefusesABaseNamePathThatIsNoPattern(t *testing.T) {
	for _, p := range []string{"**/[", "**/a/b.nix"} {
		cfg := Config{Components: map[string]Component{"lint": {Paths: []string{p}}}}
		if err := validate(cfg); err == nil || !strings.Contains(err.Error(), p) {
			t.Errorf("validate(%q) = %v, want it refused", p, err)
		}
	}
}

func TestADirectoryPathNeedsItsSlash(t *testing.T) {
	if got := affected(testComponents, nil, []string{"nixos/x"}, nil); len(got) != 0 {
		t.Fatalf("nixos/x matched the nix/ path: %v", got)
	}
}

func TestAChangeToTheGoPackageIndexAffectsTheRepositoryAndTheChangedGoPackagesComponents(t *testing.T) {
	for _, tc := range []struct {
		changed []string
		want    []string
	}{
		{[]string{"nix/go-packages.json", "polkit/main.go"}, []string{"polkit", "repository"}},
		{[]string{"nix/go-packages.json", "ui/widget/box.go"}, []string{"login", "repository", "ui", "wm"}},
		{[]string{"nix/go-packages.json"}, []string{"repository"}},
	} {
		if got := affected(testComponents, testImports, tc.changed, nil); !slices.Equal(got, tc.want) {
			t.Errorf("affected(%v) = %v, want %v", tc.changed, got, tc.want)
		}
	}
}

const goPackagesBefore = `{
  "ci/affected": {"imports": ["lib/srcroot"]},
  "lib/peercred": {},
  "lib/wmipc": {},
  "polkit/agent": {"imports": ["lib/wmipc"]},
  "wm/internal/ipc": {"imports": ["lib/wmipc"]}
}
`

func goPackagesAffected(t *testing.T, before, after string) []string {
	t.Helper()
	dirs, err := changedGoPackages("nix/go-packages.json", []byte(before), []byte(after))
	if err != nil {
		t.Fatal(err)
	}
	return affected(testComponents, testImports, []string{"nix/go-packages.json"}, slices.Concat(dirs.built, dirs.imported))
}

func TestAGoPackageIndexChangeToAComponentsEntryAffectsItAndWhatDependsOnIt(t *testing.T) {
	for _, tc := range []struct {
		after string
		want  []string
	}{
		{strings.Replace(goPackagesBefore, `"wm/internal/ipc": {"imports": ["lib/wmipc"]}`, `"wm/internal/ipc": {"imports": ["lib/peercred", "lib/wmipc"]}`, 1), []string{"login", "repository", "wm"}},
		{strings.Replace(goPackagesBefore, `"lib/peercred": {},`, ``, 1), []string{"lib", "login", "polkit", "repository", "ui", "wm"}},
		{strings.Replace(goPackagesBefore, `"lib/wmipc": {},`, `"lib/wmipc": {}, "polkit/rules": {},`, 1), []string{"polkit", "repository"}},
	} {
		if got := goPackagesAffected(t, goPackagesBefore, tc.after); !slices.Equal(got, tc.want) {
			t.Errorf("index\n%s\naffects %v, want %v", tc.after, got, tc.want)
		}
	}
}

func TestAGoPackageIndexRegenerationNoComponentBuildsFromAffectsOnlyTheRepository(t *testing.T) {
	for _, after := range []string{
		goPackagesBefore,
		strings.ReplaceAll(goPackagesBefore, "\n  ", "\n    "),
		strings.Replace(goPackagesBefore, `"ci/affected": {"imports": ["lib/srcroot"]}`, `"ci/affected": {"imports": ["lib/atomicfile", "lib/srcroot"]}`, 1),
	} {
		if got := goPackagesAffected(t, goPackagesBefore, after); !slices.Equal(got, []string{"repository"}) {
			t.Errorf("index\n%s\naffects %v, want only repository", after, got)
		}
	}
}

func TestAGoPackageIndexThatDoesNotParseFailsNamingTheSide(t *testing.T) {
	for _, tc := range []struct{ before, after, want string }{
		{"{", goPackagesBefore, "parse nix/go-packages.json at the base"},
		{goPackagesBefore, "[]", "parse nix/go-packages.json at HEAD"},
	} {
		_, err := changedGoPackages("nix/go-packages.json", []byte(tc.before), []byte(tc.after))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("changedGoPackages(%q, %q) = %v, want an error naming %q", tc.before, tc.after, err, tc.want)
		}
	}
}

func TestTheGoPackageIndexLeavesTheRestOfItsDirectoryShared(t *testing.T) {
	for _, changed := range [][]string{{"nix/go.nix"}, {"nix/go-packages.json", "nix/go.nix"}, {"polkit/main.go", "nix/go-packages.jsonx"}} {
		if got := affected(testComponents, testImports, changed, nil); len(got) != len(testComponents) {
			t.Errorf("affected(%v) = %v, want every component", changed, got)
		}
	}
}

func TestAGoJobRunsItsAffectedTargetsAndOffTheRaceRunnerOnlyTheirGoGates(t *testing.T) {
	p := plan(testConfig, []string{"lib", "ui"}, everything, nil)
	want := []Matrix{
		{ID: "ui-gpu-x86-64", Name: "ui / GPU (x86_64)", Runner: "ubuntu-latest", Run: "just in ui gpu"},
		{ID: "go-lib-ui-aarch64", Name: "Go lib:gates ui:gates (aarch64)", Runner: "ubuntu-24.04-arm", Run: "just gates lib:gates ui:gates", UserNS: true},
		{ID: "go-ui-3-x86-64", Name: "Go ui/3 (x86_64)", Runner: "ubuntu-latest", Run: "just gates ui/3", UserNS: true},
		{ID: "go-ui-1-ui-2-lib-race-x86-64", Name: "Go ui/1 ui/2 lib:race (x86_64)", Runner: "ubuntu-latest", Run: "just gates ui/1 ui/2 lib:race", UserNS: true},
		{ID: "go-lib-gates-x86-64", Name: "Go lib:gates (x86_64)", Runner: "ubuntu-latest", Run: "just gates lib:gates", UserNS: true},
	}
	if !slices.Equal(p.Jobs, want) {
		t.Fatalf("jobs\n%+v\nwant\n%+v", p.Jobs, want)
	}
}

func TestAGoJobKeepsItsIDAndCacheWhenOnlyPartOfItIsAffected(t *testing.T) {
	p := plan(testConfig, []string{"lib"}, everything, nil)
	want := []Matrix{
		{ID: "go-lib-ui-aarch64", Name: "Go lib:gates (aarch64)", Runner: "ubuntu-24.04-arm", Run: "just gates lib:gates", UserNS: true},
		{ID: "go-ui-1-ui-2-lib-race-x86-64", Name: "Go lib:race (x86_64)", Runner: "ubuntu-latest", Run: "just gates lib:race", UserNS: true},
		{ID: "go-lib-gates-x86-64", Name: "Go lib:gates (x86_64)", Runner: "ubuntu-latest", Run: "just gates lib:gates", UserNS: true},
	}
	if !slices.Equal(p.Jobs, want) {
		t.Fatalf("jobs\n%+v\nwant\n%+v", p.Jobs, want)
	}
}

func TestTheJobStageListsComponentJobsThenAArch64sGoJobsThenX86_64s(t *testing.T) {
	cfg := testConfig
	cfg.Components = maps.Clone(testComponents)
	lib := cfg.Components["lib"]
	lib.Jobs = []Job{{Name: "GPU", Runners: []Runner{AArch64, X86_64}, Run: "just in lib gpu"}}
	cfg.Components["lib"] = lib
	var got []string
	for _, m := range plan(cfg, []string{"lib", "repository", "ui"}, everything, nil).Jobs {
		got = append(got, m.Name)
	}
	want := []string{
		"lib / GPU (x86_64)",
		"repository / tidy (x86_64)",
		"ui / GPU (x86_64)",
		"lib / GPU (aarch64)",
		"Go lib:gates ui:gates (aarch64)",
		"Go ui/3 (x86_64)",
		"Go ui/1 ui/2 lib:race (x86_64)",
		"Go lib:gates (x86_64)",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("jobs in the order\n%q\nwant\n%q", got, want)
	}
}

func TestTheGoJobsOfEveryRunnerAreListedOnce(t *testing.T) {
	if got, want := slices.Sorted(slices.Values(goJobRunners)), slices.Sorted(slices.Values(runners)); !slices.Equal(got, want) {
		t.Fatalf("the plan lists the Go jobs of %v, want each of %v once", goJobRunners, runners)
	}
}

func TestEachComponentWithVMChecksRunsThemAndItsJobsAfterTheBuildInALaneOfItsOwn(t *testing.T) {
	cfg := testConfig
	cfg.Components = maps.Clone(testComponents)
	wm := cfg.Components["wm"]
	wm.Jobs = []Job{{Name: "image", Runners: []Runner{X86_64}, Run: "just wm::image", AfterBuild: true}}
	cfg.Components["wm"] = wm
	p := plan(cfg, []string{"login", "ui", "wm"}, everything, nil)
	if !slices.Equal(p.Packages, []string{"login", "wm"}) {
		t.Errorf("packages %v, want login and wm", p.Packages)
	}
	want := []Lane{
		{
			Name:  "login",
			Build: Matrix{ID: "build-login-x86-64", Name: "login (x86_64)", Runner: "ubuntu-latest", Run: "just build-stage login login-vm"},
			Jobs: []Matrix{
				{ID: "login-vm-x86-64", Name: "login-vm (x86_64)", Runner: "ubuntu-latest", Run: "just vm-checks login-vm", KVM: true},
			},
		},
		{
			Name:  "wm",
			Build: Matrix{ID: "build-wm-x86-64", Name: "wm (x86_64)", Runner: "ubuntu-latest", Run: "just build-stage wm wm-vm wm-vm-apps wm-vm-share"},
			Jobs: []Matrix{
				{ID: "wm-vm-x86-64", Name: "wm-vm (x86_64)", Runner: "ubuntu-latest", Run: "just vm-checks wm-vm", KVM: true},
				{ID: "wm-vm-apps-wm-vm-share-x86-64", Name: "wm-vm-apps + wm-vm-share (x86_64)", Runner: "ubuntu-latest", Run: "just vm-checks wm-vm-apps wm-vm-share", KVM: true},
				{ID: "wm-image-x86-64", Name: "wm / image (x86_64)", Runner: "ubuntu-latest", Run: "just wm::image"},
			},
		},
	}
	if !reflect.DeepEqual(p.Lanes, want) {
		t.Fatalf("lanes\n%+v\nwant\n%+v", p.Lanes, want)
	}
	if !slices.ContainsFunc(p.Jobs, func(m Matrix) bool { return m.Run == "just in ui gpu" }) || slices.ContainsFunc(p.Jobs, func(m Matrix) bool { return m.KVM || m.Run == "just wm::image" }) {
		t.Fatalf("jobs %+v, want the further jobs, and no VM job or job after a build", p.Jobs)
	}
	if slices.ContainsFunc(p.Builds, func(m Matrix) bool { return strings.Contains(m.Run, "wm") || strings.Contains(m.Run, "login") }) {
		t.Fatalf("builds %+v, want login's and wm's builds only in their lanes", p.Builds)
	}
}

func TestAPushLeavesTheVMChecksAndPackagesToTheDailyRunAndStillBuildsTheirComponents(t *testing.T) {
	cfg, err := load(repository())
	if err != nil {
		t.Fatal(err)
	}
	names := slices.Sorted(maps.Keys(cfg.Components))
	full := plan(cfg, names, everything, nil)
	if len(full.Lanes) == 0 || len(full.Packages) == 0 {
		t.Fatalf("a full run plans %d lanes and %d packages, want both", len(full.Lanes), len(full.Packages))
	}
	push := plan(cfg.withoutDailyWork(), names, everything, nil)
	if len(push.Lanes) != 0 || len(push.Packages) != 0 {
		t.Errorf("a push plans the lanes %+v and the packages %v, want neither", push.Lanes, push.Packages)
	}
	if !slices.Equal(push.Jobs, full.Jobs) || !slices.Equal(push.Shells, full.Shells) || !slices.Equal(push.Caches, full.Caches) {
		t.Errorf("a push plans\n%+v\n%+v\n%+v\nwant the jobs, dev shells and caches of a full run\n%+v\n%+v\n%+v", push.Jobs, push.Shells, push.Caches, full.Jobs, full.Shells, full.Caches)
	}
	built := push.units()
	for _, l := range full.Lanes {
		if len(cfg.suites(cfg.Components[l.Name], vmRunner)) > 0 && !slices.Contains(built, unit(shown(onRunner(l.Name, vmRunner), buildStage))) {
			t.Errorf("a push does not build %s, whose lane it leaves out", l.Name)
		}
	}
	if again := plan(cfg, names, everything, nil); !reflect.DeepEqual(again, full) {
		t.Error("planning a push changed the plan of a full run")
	}
}

func TestTheDevShellsBuildPerRunnerForItsGoSuitesAndPackages(t *testing.T) {
	p := plan(testConfig, []string{"lib", "login", "ui", "wm"}, everything, nil)
	want := []Matrix{
		{ID: "shells-lib-login-ui-x86-64", Name: "dev shells (x86_64)", Runner: "ubuntu-latest", Run: "just build-shells lib login ui"},
		{ID: "shells-lib-ui-aarch64", Name: "dev shells (aarch64)", Runner: "ubuntu-24.04-arm", Run: "just build-shells lib ui"},
	}
	if !slices.Equal(p.Shells, want) {
		t.Fatalf("shells\n%+v\nwant\n%+v", p.Shells, want)
	}
	if p := plan(testConfig, []string{"login"}, nil, nil); len(p.Shells) != 0 {
		t.Fatalf("login runs only a VM job, yet the plan builds the dev shells %+v", p.Shells)
	}
}

// The Go build caches build before anything on a runner that compiles Go
// starts, and not on one where the plan only runs VM jobs.
func TestTheGoBuildCachesBuildPerRunnerThatCompilesGo(t *testing.T) {
	p := plan(testConfig, []string{"lib", "ui", "wm"}, everything, nil)
	want := []Matrix{
		{ID: "caches-x86-64", Name: "Go build caches (x86_64)", Runner: "ubuntu-latest", Run: "just build-caches", Timeout: 9},
		{ID: "caches-aarch64", Name: "Go build caches (aarch64)", Runner: "ubuntu-24.04-arm", Run: "just build-caches", Timeout: 9},
	}
	if !slices.Equal(p.Caches, want) {
		t.Fatalf("caches\n%+v\nwant\n%+v", p.Caches, want)
	}
	if p := plan(testConfig, []string{"polkit"}, everything, nil); len(p.Caches) != 0 {
		t.Fatalf("polkit has no gate, job or VM check, yet the plan builds the Go build caches %+v", p.Caches)
	}
}

func TestARunnerInGateRunnersRunsOnlyThoseGates(t *testing.T) {
	cfg := Config{
		Components:  map[string]Component{"a": {Gates: []string{"lint", "test"}}, "b": {Gates: []string{"lint"}}},
		GateRunners: map[Runner][]string{AArch64: {"test"}},
		GoJobs:      map[Runner][][]Target{X86_64: {{target("a"), target("b")}}, AArch64: {{target("a")}}},
	}
	if err := validate(cfg); err != nil {
		t.Fatalf("validate refused gates split by runner: %v", err)
	}
	if got := cfg.gates(cfg.Components["a"], AArch64); !slices.Equal(got, []string{"test"}) {
		t.Errorf("a's gates on aarch64 = %v, want only test", got)
	}
	if got := cfg.gates(cfg.Components["a"], X86_64); !slices.Equal(got, []string{"lint", "test"}) {
		t.Errorf("a's gates on x86_64 = %v, want every gate", got)
	}
	if got := cfg.suites(cfg.Components["b"], AArch64); len(got) != 0 {
		t.Errorf("b has no gate aarch64 runs, yet runs %v there", got)
	}
	cfg.GoJobs[AArch64] = [][]Target{{target("a"), target("b")}}
	wantErrors(t, validate(cfg), []string{"go-jobs on aarch64 names b, but b runs no such suite on aarch64"})
}

func TestNoStaticGateRunsOnAArch64(t *testing.T) {
	cfg, err := load(repository())
	if err != nil {
		t.Fatal(err)
	}
	tested := map[string]bool{}
	for _, job := range cfg.GoJobs[AArch64] {
		units, err := cfg.gateUnits(job, AArch64)
		if err != nil {
			t.Fatalf("%v on aarch64: %v", job, err)
		}
		for _, u := range units {
			if slices.Contains(cfg.StaticGates, u.recipe) {
				t.Errorf("aarch64 runs %s's %s, which reads the tree rather than the architecture", u.target.Component, u.recipe)
			}
			if u.recipe == "test" {
				tested[u.target.Component] = true
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(cfg.Components)) {
		c := cfg.Components[name]
		if n := cfg.parts(c, GoGates, AArch64); len(c.Shards) > 0 && n > len(c.Shards)+1 {
			t.Errorf("%s's gates have %d parts on aarch64, whose last runs only static gates", name, n)
		}
		if slices.Contains(c.Gates, "test") && !tested[name] {
			t.Errorf("%s's tests run in no Go job on aarch64, where its x86_64 job runs only the race suite", name)
		}
	}
	p := plan(cfg, []string{"wm"}, []string{"wm/internal/session/power.go"}, nil)
	if !slices.ContainsFunc(p.Jobs, func(m Matrix) bool { return AArch64.runs(m) && m.Run == "just gates wm:gates" }) {
		t.Errorf("a change to wm's Go code plans no Go job for it on aarch64, its gates %+v", p.Jobs)
	}
}

func TestValidateRefusesGateRunnersThatDropAGateOrNameAnUnknownOne(t *testing.T) {
	cfg := Config{
		Components:  map[string]Component{"a": {Gates: []string{"lint", "test"}}},
		GateRunners: map[Runner][]string{X86_64: {"test"}, AArch64: {"test", "tset"}, "riscv": {}},
	}
	wantErrors(t, validate(cfg), []string{
		"a's gate lint runs on no runner",
		`gate-runners lets aarch64 run "tset", which is no component's gate`,
		`gate-runners names "riscv", which is no runner`,
		"gate-runners lets riscv run no gate",
	})
}

func TestValidateRefusesAJobAfterABuildItsComponentDoesNotHave(t *testing.T) {
	cfg := Config{Components: map[string]Component{"a": {Jobs: []Job{{Name: "x", Runners: []Runner{X86_64}, Run: "true", AfterBuild: true}}}}}
	wantErrors(t, validate(cfg), []string{"a / x runs after its component's build, but a has no VM checks"})
}

func TestValidateRefusesAJobAfterABuildOnARunnerWithoutThatBuild(t *testing.T) {
	cfg := Config{Components: map[string]Component{"a-vms": {
		VMs:  [][]string{{"a-vms-x"}},
		Jobs: []Job{{Name: "image", Runners: []Runner{X86_64, AArch64}, Run: "true", AfterBuild: true}},
	}}}
	wantErrors(t, validate(cfg), []string{"a-vms / image runs after its component's build, which only x86_64 has, yet runs on [x86_64 aarch64]"})
	cfg.Components["a-vms"].Jobs[0].Runners = []Runner{X86_64}
	if err := validate(cfg); err != nil {
		t.Fatalf("validate refused a job after the build on x86_64: %v", err)
	}
}

func TestComponentsWithVMChecksBuildInTheirLanesAndTheRestTogether(t *testing.T) {
	p := plan(testConfig, []string{"lib", "login", "ui", "wm"}, everything, nil)
	want := []Matrix{
		{ID: "build-lib-ui-x86-64", Name: "lib ui (x86_64)", Runner: "ubuntu-latest", Run: "just build-stage lib ui"},
		{ID: "build-lib-ui-aarch64", Name: "lib ui (aarch64)", Runner: "ubuntu-24.04-arm", Run: "just build-stage lib ui"},
	}
	if !slices.Equal(p.Builds, want) {
		t.Fatalf("builds\n%+v\nwant\n%+v", p.Builds, want)
	}
	lanes := make([]string, len(p.Lanes))
	for i, l := range p.Lanes {
		lanes[i] = l.Build.ID
	}
	if !slices.Equal(lanes, []string{"build-login-x86-64", "build-wm-x86-64"}) {
		t.Fatalf("lane builds %v, want login's and wm's", lanes)
	}
}

func TestMoreComponentsThanOneSharedBuildTakesAreSplitEvenly(t *testing.T) {
	for _, tc := range []struct{ components, builds int }{{maxShared, 1}, {maxShared + 1, 2}, {2*maxShared + 1, 3}} {
		cfg := testConfig
		cfg.Components = map[string]Component{}
		for i := range tc.components {
			cfg.Components[fmt.Sprintf("part%02d", i)] = Component{Checks: []Runner{AArch64}}
		}
		names := slices.Sorted(maps.Keys(cfg.Components))
		var built []string
		builds := plan(cfg, names, everything, nil).Builds
		for _, b := range builds {
			part := strings.Fields(strings.TrimPrefix(b.Run, "just build-stage "))
			if len(part) > maxShared || len(part) < tc.components/tc.builds {
				t.Errorf("%d components: one build takes %v", tc.components, part)
			}
			built = append(built, part...)
		}
		slices.Sort(built)
		if len(builds) != tc.builds || !slices.Equal(built, names) {
			t.Errorf("%d components: %d builds of %v, want each once in %d", tc.components, len(builds), built, tc.builds)
		}
	}
}

func TestAComponentWithNothingToBuildHasNoBuild(t *testing.T) {
	p := plan(testConfig, []string{"polkit", "repository"}, everything, nil)
	if len(p.Builds) != 0 || len(p.Lanes) != 0 {
		t.Fatalf("polkit and repository have no Go suites or VM checks, yet the plan builds %+v and %+v", p.Builds, p.Lanes)
	}
	if len(p.Jobs) != 1 || p.Jobs[0].Run != "just tidy-check" {
		t.Fatalf("jobs %+v, want only the repository's", p.Jobs)
	}
}

func TestAComponentWithoutOutputsRunsItsGoJobsAndHasNoBuild(t *testing.T) {
	cfg := testConfig
	cfg.Components = maps.Clone(testComponents)
	lib := cfg.Components["lib"]
	lib.NoOutputs = true
	cfg.Components["lib"] = lib
	if err := validate(cfg); err != nil {
		t.Fatalf("validate refused a component without outputs: %v", err)
	}
	alone := plan(cfg, []string{"lib"}, everything, nil)
	if len(alone.Builds) != 0 {
		t.Errorf("lib has nothing to build, yet the plan builds %+v", alone.Builds)
	}
	if want := plan(testConfig, []string{"lib"}, everything, nil); len(want.Jobs) == 0 || !slices.Equal(alone.Jobs, want.Jobs) {
		t.Errorf("jobs %+v, want %+v", alone.Jobs, want.Jobs)
	}
	for _, b := range plan(cfg, []string{"lib", "ui"}, everything, nil).Builds {
		if b.Run != "just build-stage ui" {
			t.Errorf("lib and ui build with %q, want ui's outputs alone", b.Run)
		}
	}
	lib.Checks = []Runner{X86_64}
	cfg.Components["lib"] = lib
	if err := validate(cfg); err == nil || !strings.Contains(err.Error(), "lib has no-outputs, yet a package or checks") {
		t.Errorf("validate of a component with checks and no-outputs: %v", err)
	}
}

func TestAComponentWithChecksAloneBuildsThemInTheSharedBuildOfItsRunners(t *testing.T) {
	cfg := testConfig
	cfg.Components = maps.Clone(testComponents)
	cfg.Components["modules"] = Component{Depends: []string{"wm"}, Checks: []Runner{X86_64}}
	if err := validate(cfg); err != nil {
		t.Fatalf("validate refused a component with checks alone: %v", err)
	}
	p := plan(cfg, []string{"lib", "modules"}, everything, nil)
	want := []Matrix{
		{ID: "build-lib-modules-x86-64", Name: "lib modules (x86_64)", Runner: "ubuntu-latest", Run: "just build-stage lib modules"},
		{ID: "build-lib-aarch64", Name: "lib (aarch64)", Runner: "ubuntu-24.04-arm", Run: "just build-stage lib"},
	}
	if !slices.Equal(p.Builds, want) {
		t.Fatalf("builds\n%+v\nwant\n%+v", p.Builds, want)
	}
	if p := plan(cfg, []string{"modules"}, everything, nil); len(p.Jobs) != 0 || len(p.Shells) != 0 {
		t.Fatalf("modules has only checks, yet the plan runs %+v and builds the dev shells %+v", p.Jobs, p.Shells)
	}
}

func TestValidateRefusesChecksOnAnUnknownRunnerOrOneWhoseBuildHasThemAlready(t *testing.T) {
	cfg := testConfig
	cfg.Components = maps.Clone(testComponents)
	lib := cfg.Components["lib"]
	lib.Checks = []Runner{X86_64}
	cfg.Components["lib"] = lib
	wm := cfg.Components["wm"]
	wm.Checks = []Runner{X86_64, "riscv"}
	cfg.Components["wm"] = wm
	wantErrors(t, validate(cfg), []string{
		"lib builds its checks on x86_64, where the shared build builds them already for its Go suites",
		"wm builds its checks on x86_64, where its lane's build builds them already",
		`wm builds its checks on "riscv", which is no runner`,
	})
}

func TestTheRepositorysModuleChecksBuildInABuildStage(t *testing.T) {
	cfg, err := load(repository())
	if err != nil {
		t.Fatal(err)
	}
	names := affected(cfg.Components, nil, []string{"nix/module-checks.nix"}, nil)
	p := plan(cfg, names, []string{"nix/module-checks.nix"}, nil)
	if !slices.ContainsFunc(p.Builds, func(m Matrix) bool {
		return X86_64.runs(m) && slices.Contains(strings.Fields(m.Run), "modules")
	}) {
		t.Fatalf("a change to the module checks builds %+v, none of which builds modules' checks on x86_64, and no job after a build stage that pushed may build them", p.Builds)
	}
}

func TestAPlanWithoutJobsBuildsNothing(t *testing.T) {
	if p := plan(testConfig, []string{"polkit"}, everything, nil); len(p.Builds) != 0 || len(p.Jobs) != 0 {
		t.Fatalf("polkit has no jobs, yet the plan builds %+v and runs %+v", p.Builds, p.Jobs)
	}
}

func TestAnEmptyPlanIsEmptyListsNotNull(t *testing.T) {
	p := plan(testConfig, nil, everything, nil)
	if p.Jobs == nil || p.Packages == nil || p.Builds == nil || p.Shells == nil || p.Lanes == nil {
		t.Fatalf("an empty plan has nil lists, which GitHub reads as null: %+v", p)
	}
}

func wantErrors(t *testing.T, err error, wants []string) {
	t.Helper()
	if err == nil {
		t.Fatal("validate accepted the configuration")
	}
	for _, want := range wants {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %s", err, want)
		}
	}
}

func TestValidateRefusesUnknownNames(t *testing.T) {
	bad := map[string]Component{
		"wm": {Depends: []string{"wn"}, VMs: [][]string{{"login-vm"}, {}}, Jobs: []Job{
			{Name: "x", Runners: []Runner{"riscv"}, Run: "true"},
			{Name: "", Runners: []Runner{X86_64}, Run: "true"},
			{Name: "idle", Runners: []Runner{X86_64}},
			{Name: "nowhere", Run: "true"},
		}},
		"shell": {Shards: [][]ShardEntry{packages("./bar", "./..."), {}, packages("bar", "./bar")}, Race: true},
		"lib":   {Shards: [][]ShardEntry{packages("./xkb")}},
	}
	wantErrors(t, validate(Config{Components: bad, ShardedGates: []string{"test", "test-lysdebug"}}), []string{
		`"wn"`, `"riscv"`, "without a name", "wm / idle has no command", "wm / nowhere runs on no runner", `"login-vm", which is not wm's`,
		"wm's VM job 2 runs no VM check",
		`shell shard 1 names "./...", which is no package directory`, "shell shard 2 names no packages",
		`shell shard 3 names "bar", which is no package directory`, `shell names "./bar" in two shards`, "lib has shards but neither a test or test-lysdebug gate nor a race suite",
	})
}

func TestValidateRefusesGoJobsThatDoNotRunEverySuiteExactlyOnce(t *testing.T) {
	cfg := Config{
		ShardedGates: []string{"test"},
		Components: map[string]Component{
			"a": {Gates: []string{"test"}, Race: true, Shards: [][]ShardEntry{packages("./x")}},
			"b": {Gates: []string{"vet"}},
			"c": {Race: true},
			"d": {Gates: []string{"test"}, Shards: [][]ShardEntry{packages("./y")}},
		},
		GoJobs: map[Runner][][]Target{
			X86_64:  {{target("a/1"), target("a")}, {target("b:race")}, {target("nope")}, {target("b/2")}, {}, {target("d")}},
			AArch64: {{target("a/2:gates")}, {target("a:race")}, {target("c")}, {target("d")}},
			"riscv": {{target("b")}},
		},
	}
	wantErrors(t, validate(cfg), []string{
		"a's gates suite runs on x86_64 as a/1, a, not once whole or once in each of its parts 1 to 2",
		"go-jobs on x86_64 names b:race, but b runs no such suite on x86_64",
		"go-jobs on x86_64 names nope, which is no component",
		"go-jobs on x86_64 names b/2, but b has no parts",
		"go-jobs job 5 on x86_64 names no target",
		"b's gates suite runs in no Go job on x86_64",
		"c's race suite runs in no Go job on x86_64",
		"a's gates suite runs on aarch64 as a/2:gates, not once whole or once in each of its parts 1 to 2",
		"go-jobs on aarch64 names a:race, but a runs no such suite on aarch64",
		"go-jobs on aarch64 names c, but c runs no such suite on aarch64",
		"b's gates suite runs in no Go job on aarch64",
		`go-jobs runs on "riscv", which is no runner`,
		"d has shards, but no Go job runs one of its parts",
	})
}

func TestValidateAcceptsAComponentRunWholeOnOneSuiteAndInPartsOnAnother(t *testing.T) {
	cfg := Config{
		ShardedGates: []string{"test"},
		Components:   map[string]Component{"a": {Gates: []string{"test"}, Race: true, Shards: [][]ShardEntry{packages("./x")}}},
		GoJobs: map[Runner][][]Target{
			X86_64:  {{target("a:gates"), target("a/1:race")}, {target("a/2:race")}},
			AArch64: {{target("a/1")}, {target("a/2")}},
		},
	}
	if err := validate(cfg); err != nil {
		t.Fatalf("validate refused a well-formed split: %v", err)
	}
}

var staticConfig = Config{
	ShardedGates: []string{"test"},
	StaticGates:  []string{"vet", "lint"},
	GateRunners:  map[Runner][]string{AArch64: {"vet", "test", "build"}},
	Components: map[string]Component{
		"a": {Gates: []string{"vet", "lint", "test", "build"}, Race: true, Shards: [][]ShardEntry{packages("./x")}},
		"b": {Gates: []string{"test", "build"}, Race: true, Shards: [][]ShardEntry{packages("./y")}},
		"c": {Gates: []string{"vet", "lint", "test"}, Race: true},
	},
	GoJobs: map[Runner][][]Target{
		X86_64:  {{target("a/1"), target("a/2")}, {target("a/3")}, {target("b/1"), target("b/2")}, {target("c")}},
		AArch64: {{target("a/1"), target("a/2")}, {target("a/3")}, {target("b"), target("c")}},
	},
}

func TestTheStaticGatesOfAComponentWithShardsRunInAPartOfTheirOwn(t *testing.T) {
	if err := validate(staticConfig); err != nil {
		t.Fatalf("validate refused static gates in a part of their own: %v", err)
	}
	a := staticConfig.Components["a"]
	for _, tc := range []struct {
		s    Suite
		r    Runner
		want int
	}{{GoGates, X86_64, 3}, {Race, X86_64, 2}, {GoGates, AArch64, 3}} {
		if got := staticConfig.parts(a, tc.s, tc.r); got != tc.want {
			t.Errorf("a's %s suite on %s has %d parts, want %d", tc.s, tc.r, got, tc.want)
		}
	}
	var runs []string
	for _, m := range plan(staticConfig, []string{"a", "b", "c"}, everything, nil).Jobs {
		runs = append(runs, m.Name+": "+m.Run)
	}
	want := []string{
		"Go a/1:gates a/2:gates (aarch64): just gates a/1:gates a/2:gates",
		"Go a/3:gates (aarch64): just gates a/3:gates",
		"Go b:gates c:gates (aarch64): just gates b:gates c:gates",
		"Go a/1 a/2 (x86_64): just gates a/1 a/2",
		"Go a/3 (x86_64): just gates a/3",
		"Go b/1 b/2 (x86_64): just gates b/1 b/2",
		"Go c (x86_64): just gates c",
	}
	if !slices.Equal(runs, want) {
		t.Fatalf("jobs\n%s\nwant\n%s", strings.Join(runs, "\n"), strings.Join(want, "\n"))
	}
}

func TestAComponentWithoutStaticGatesOrWithoutShardsHasNoStaticPart(t *testing.T) {
	for _, tc := range []struct {
		name string
		r    Runner
		want int
	}{{"b", X86_64, 2}, {"c", X86_64, 0}} {
		if got := staticConfig.parts(staticConfig.Components[tc.name], GoGates, tc.r); got != tc.want {
			t.Errorf("%s's gates suite on %s has %d parts, want %d", tc.name, tc.r, got, tc.want)
		}
	}
	cfg := staticConfig
	cfg.GateRunners = map[Runner][]string{AArch64: {"lint", "test", "build"}}
	cfg.StaticGates = []string{"vet"}
	if got := cfg.parts(cfg.Components["a"], GoGates, AArch64); got != 2 {
		t.Errorf("a runs no static gate on aarch64, yet its gates suite has %d parts there, want 2", got)
	}
}

func TestValidateRefusesAStaticPartTheComponentLacksOrGoJobsThatSkipIt(t *testing.T) {
	cfg := staticConfig
	cfg.GoJobs = map[Runner][][]Target{
		X86_64:  {{target("a/1"), target("a/2"), target("a/3:race")}, {target("b/1"), target("b/2"), target("b/3")}, {target("c/2")}, {target("c")}},
		AArch64: {{target("a/1"), target("a/2")}, {target("b"), target("c")}},
	}
	wantErrors(t, validate(cfg), []string{
		"go-jobs on x86_64 names a/3:race, but a's race suite has parts 1 to 2 on x86_64",
		"a's gates suite runs on x86_64 as a/1, a/2, not once whole or once in each of its parts 1 to 3",
		"go-jobs on x86_64 names b/3, but b's gates suite has parts 1 to 2 on x86_64 and b's race suite has parts 1 to 2 on x86_64",
		"go-jobs on x86_64 names c/2, but c has no parts",
		"a's gates suite runs on aarch64 as a/1, a/2, not once whole or once in each of its parts 1 to 3",
	})
}

func TestAPartThatRunsNoGateOnARunnerIsNeitherNamedNorNeeded(t *testing.T) {
	cfg := staticConfig
	cfg.GateRunners = map[Runner][]string{X86_64: {"vet", "lint", "build"}, AArch64: {"vet", "test", "build"}}
	cfg.GoJobs = map[Runner][][]Target{
		X86_64:  {{target("a/1:race"), target("a/2")}, {target("a/3")}, {target("b/1"), target("b/2")}, {target("c")}},
		AArch64: staticConfig.GoJobs[AArch64],
	}
	if err := validate(cfg); err != nil {
		t.Fatalf("validate refused go-jobs that skip the parts running no gate: %v", err)
	}
	if got := cfg.running(cfg.Components["a"], GoGates, X86_64); !slices.Equal(got, []int{2, 3}) {
		t.Errorf("a's gates suite runs in parts %v on x86_64, want 2 and 3", got)
	}
	if got := cfg.running(cfg.Components["a"], Race, X86_64); !slices.Equal(got, []int{1, 2}) {
		t.Errorf("a's race suite runs in parts %v on x86_64, want 1 and 2", got)
	}
	var runs []string
	for _, m := range plan(cfg, []string{"a", "b", "c"}, everything, nil).Jobs {
		if X86_64.runs(m) {
			runs = append(runs, m.Run)
		}
	}
	if want := []string{"just gates a/1:race a/2", "just gates a/3", "just gates b/1 b/2", "just gates c"}; !slices.Equal(runs, want) {
		t.Errorf("x86_64 jobs %q, want %q", runs, want)
	}

	cfg.GoJobs = map[Runner][][]Target{
		X86_64:  {{target("a/1:gates"), target("a/1:race"), target("a/2:race")}, {target("a/3:gates")}, {target("b/1:gates"), target("b:race")}, {target("c")}},
		AArch64: staticConfig.GoJobs[AArch64],
	}
	wantErrors(t, validate(cfg), []string{
		"go-jobs on x86_64 names a/1:gates, but a/1 runs none of a's gates on x86_64",
		"a's gates suite runs on x86_64 as a/3:gates, not once whole or once in each of its parts 2, 3",
		"go-jobs on x86_64 names b/1:gates, but b/1 runs none of b's gates on x86_64",
		"b's gates suite runs in no Go job on x86_64",
	})
}

func TestValidateRefusesAStaticGateNoComponentRunsOrOneShardsSplit(t *testing.T) {
	cfg := staticConfig
	cfg.StaticGates = []string{"vet", "lnit", "test"}
	wantErrors(t, validate(cfg), []string{
		`static-gates names "lnit", which is no component's gate`,
		`static-gates names "test", which sharded-gates splits by package`,
	})
}

func TestShardsNeedAGateListedToSplit(t *testing.T) {
	cfg := Config{Components: map[string]Component{"a": {Gates: []string{"test"}, Shards: [][]ShardEntry{packages("./x")}}}}
	wantErrors(t, errors.Join(validateShards("a", cfg.Components["a"], nil)...), []string{"a has shards, but sharded-gates names no gate a shard splits"})
	if errs := validateShards("a", cfg.Components["a"], []string{"vet", "test"}); len(errs) != 0 {
		t.Errorf("a test gate split by a sharded-gates naming test was refused: %v", errs)
	}
}

func TestValidateAcceptsWellFormedJobs(t *testing.T) {
	if err := validate(testConfig); err != nil {
		t.Fatalf("validate refused the test configuration: %v", err)
	}
}

func TestATargetNamesAComponentAndOptionallyAPartAndASuite(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want Target
	}{
		{"wm", Target{Component: "wm"}},
		{"wm/12", Target{Component: "wm", Part: 12}},
		{"wm:race", Target{Component: "wm", Suite: Race}},
		{"wm/2:gates", Target{Component: "wm", Part: 2, Suite: GoGates}},
	} {
		got, err := parseTarget(tc.in)
		if err != nil || got != tc.want || got.String() != tc.in {
			t.Errorf("parseTarget(%q) = %+v, %v; want %+v printing as itself", tc.in, got, err, tc.want)
		}
	}
	for _, tc := range []struct{ in, want string }{
		{":race", "names no component"},
		{"wm/0", `part "0"`},
		{"wm/02", `part "02"`},
		{"wm/x", `part "x"`},
		{"wm:lint", `the suite "lint"`},
	} {
		if _, err := parseTarget(tc.in); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("parseTarget(%q) = %v, want an error naming %s", tc.in, err, tc.want)
		}
	}
}

func TestGoJobsDecodeTheirTargetsWhenTheConfigurationLoads(t *testing.T) {
	var cfg Config
	if err := json.Unmarshal([]byte(`{"go-jobs": {"x86_64": [["wm/2:race", "lib"]]}}`), &cfg); err != nil {
		t.Fatal(err)
	}
	if got, want := cfg.GoJobs[X86_64], [][]Target{{{Component: "wm", Part: 2, Suite: Race}, {Component: "lib"}}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("go-jobs %+v, want %+v", got, want)
	}
	for _, bad := range []string{`{"go-jobs": {"x86_64": [[3]]}}`, `{"go-jobs": {"x86_64": [["wm:lint"]]}}`} {
		if err := json.Unmarshal([]byte(bad), &cfg); err == nil {
			t.Errorf("%s decoded", bad)
		}
	}
}

func TestAComponentImportsWhatItsPackagesAndTheirTestsReach(t *testing.T) {
	const graph = `{
  "wm/internal/x": {"imports": ["lib/dbusx", "wm/internal/y"], "testImports": ["ui/widget"]},
  "wm/internal/y": {"imports": ["power/profile"], "external": ["fmt"]},
  "power/profile": {"imports": ["lib/busauth"]},
  "power/internal/supply": {"imports": ["desktop/powersupply"]},
  "desktop/powersupply": {},
  "ui/widget": {"imports": ["lib/render"], "testImports": ["tools/golden"]},
  "tools/golden": {"imports": ["secrets/vault"]},
  "secrets/vault": {},
  "lib/dbusx": {},
  "lib/busauth": {},
  "lib/render": {},
  "ci/affected": {"imports": ["lib/srcroot"]},
  "lib/srcroot": {}
}`
	g := packageGraph{}
	if err := g.add("nix/go-packages.json", []byte(graph)); err != nil {
		t.Fatal(err)
	}
	got, err := g.componentImports()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"wm": {"lib", "power", "ui"}, "power": {"desktop", "lib"}, "ui": {"lib", "secrets", "tools"}, "tools": {"secrets"}, "ci": {"lib"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("componentImports = %v, want %v: a package's own tests count, its imports' tests and the rest of a component it imports do not", got, want)
	}
}

func TestABrokenPackageGraphIsAnError(t *testing.T) {
	g := packageGraph{}
	if err := g.add("nix/go-packages.json", []byte("[")); err == nil || !strings.Contains(err.Error(), "nix/go-packages.json") {
		t.Errorf("a graph that does not parse = %v, want an error naming it", err)
	}
	if err := g.add("nix/go-packages.json", []byte(`{"wm/x": {"imports": ["lib/gone"]}}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := g.componentImports(); err == nil || !strings.Contains(err.Error(), "lib/gone") {
		t.Errorf("an import the graph does not list = %v, want an error naming it", err)
	}
}

func TestTheRepositorysImportsAreRead(t *testing.T) {
	cfg, err := load(repository())
	if err != nil {
		t.Fatal(err)
	}
	graph, err := readPackageGraph(repository(), cfg.Components)
	if err != nil {
		t.Fatal(err)
	}
	imports, err := graph.componentImports()
	if err != nil {
		t.Fatal(err)
	}
	for _, edge := range [][2]string{{"wm", "lib"}, {"login", "ui"}, {"login", "lib"}, {"ci", "lib"}} {
		if !slices.Contains(imports[edge[0]], edge[1]) {
			t.Errorf("%s imports %v, want %s among them", edge[0], imports[edge[0]], edge[1])
		}
	}
	if slices.Contains(imports["lib"], "wm") {
		t.Errorf("lib imports %v, which names wm", imports["lib"])
	}
}

func TestTheRepositorysComponentsAreValid(t *testing.T) {
	cfg, err := load(repository())
	if err != nil {
		t.Fatal(err)
	}
	components := cfg.Components
	entries, err := os.ReadDir(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if _, err := os.Stat(filepath.Join("..", "..", e.Name(), "justfile")); err == nil {
			if _, ok := components[e.Name()]; !ok {
				t.Errorf("%s has a justfile but no entry in ci/components.json, so no change to it runs CI", e.Name())
			}
		}
	}
}

func TestAFlakeChangeAffectsEveryComponentOfTheRepository(t *testing.T) {
	cfg, err := load(repository())
	if err != nil {
		t.Fatal(err)
	}
	want := slices.Sorted(maps.Keys(cfg.Components))
	for _, changed := range [][]string{{"flake.lock"}, {"flake.nix"}} {
		if got := affected(cfg.Components, nil, changed, nil); !slices.Equal(got, want) {
			t.Errorf("affected(%v) = %v, want every component %v, whose dev shells and generated files follow the flake's inputs", changed, got, want)
		}
	}
}

func TestEveryGateIsARecipeOfItsComponent(t *testing.T) {
	root := writeTree(map[string]string{
		"a/justfile": "lint:\n    golangci-lint run\ntest *args:\n    ../scripts/test.sh {{ args }}\nrace:\n    ../scripts/test.sh -race\n",
		"b/justfile": "lint:\n    golangci-lint run\n",
	})
	cfg := Config{Components: map[string]Component{
		"a": {Gates: []string{"lint", "test"}, Race: true},
		"b": {Gates: []string{"lint"}},
		"c": {},
	}}
	if err := checkTree(root, cfg); err != nil {
		t.Fatalf("checkTree refused gates every justfile has: %v", err)
	}
	cfg.Components["b"] = Component{Gates: []string{"lint", "vet"}, Race: true}
	cfg.Components["d"] = Component{Gates: []string{"test"}}
	wantErrors(t, checkTree(root, cfg), []string{
		`ci/components.json runs b's gate "vet", which b/justfile has no recipe for`,
		`ci/components.json runs b's gate "race", which b/justfile has no recipe for`,
		"d runs gates, but its justfile does not read",
	})
}

func TestAShardEntryIsAPackageOrSomeOfItsTestsByName(t *testing.T) {
	var shards [][]ShardEntry
	if err := json.Unmarshal([]byte(`[["./a", {"package": "./b", "tests": ["TestX", "TestY"]}]]`), &shards); err != nil {
		t.Fatal(err)
	}
	want := [][]ShardEntry{{{Package: "./a"}, {Package: "./b", Tests: []string{"TestX", "TestY"}}}}
	if !reflect.DeepEqual(shards, want) {
		t.Fatalf("shards %+v, want %+v", shards, want)
	}
	for _, tc := range []struct{ in, want string }{
		{`[[{"package": "./b"}]]`, "selects no test of ./b"},
		{`[[{"package": "./b", "tests": []}]]`, "selects no test of ./b"},
		{`[[{"package": "./b", "rest": true, "tests": ["TestX"]}]]`, "which are two parts of one package"},
		{`[[{"rest": true}]]`, "runs the rest of no package"},
		{`[[{"package": "./b", "test": ["TestX"]}]]`, `unknown field "test"`},
		{`[[3]]`, "a shard entry is a package directory"},
	} {
		if err := json.Unmarshal([]byte(tc.in), &shards); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s decoded to %v, want an error naming %s", tc.in, err, tc.want)
		}
	}
}

func selection(pkg string, tests ...string) ShardEntry {
	return ShardEntry{Package: pkg, Tests: tests}
}

func rest(pkg string) ShardEntry {
	return ShardEntry{Package: pkg, Rest: true}
}

func TestValidateAcceptsAShardThatRunsTheRestOfAPackage(t *testing.T) {
	c := Component{Race: true, Shards: [][]ShardEntry{
		{selection("./x", "TestA"), {Package: "./y"}},
		{selection("./x", "TestB"), rest("./x")},
	}}
	if errs := validateShards("a", c, []string{"test"}); len(errs) != 0 {
		t.Fatalf("validate refused a package whose rest a shard runs: %v", errs)
	}
	if got := c.restPackages(); !slices.Equal(got, []string{"./x"}) {
		t.Errorf("rest packages %v, want ./x", got)
	}
}

func TestValidateRefusesARestThatSplitsNothingOrSplitsTwice(t *testing.T) {
	alone := Component{Race: true, Shards: [][]ShardEntry{{rest("./x")}, {selection("./y", "TestA")}}}
	wantErrors(t, errors.Join(validateShards("a", alone, []string{"test"})...), []string{
		"a runs the rest of ./x in shard 1, but no shard names tests of it, which the package alone names",
	})
	twice := Component{Race: true, Shards: [][]ShardEntry{{selection("./x", "TestA")}, {rest("./x")}, {rest("./x")}}}
	wantErrors(t, errors.Join(validateShards("a", twice, []string{"test"})...), []string{
		"a runs the rest of \"./x\" in two shards",
	})
	whole := Component{Race: true, Shards: [][]ShardEntry{{selection("./x", "TestA")}, {rest("./x"), {Package: "./x"}}}}
	wantErrors(t, errors.Join(validateShards("a", whole, []string{"test"})...), []string{
		"a tests ./x whole as ./x in one shard and by test name in another",
	})
}

func TestValidateAcceptsAPackageSplitByTestNameOverShards(t *testing.T) {
	c := Component{Race: true, Shards: [][]ShardEntry{
		{selection("./x", "TestA", "TestB"), {Package: "./y/..."}},
		{selection("./x", "TestC"), selection("./z", "TestA", "Test")},
	}}
	if errs := validateShards("a", c, []string{"test"}); len(errs) != 0 {
		t.Fatalf("validate refused a package split by test name: %v", errs)
	}
	if got := c.selectedPackages(); !slices.Equal(got, []string{"./x", "./z"}) {
		t.Errorf("selected packages %v, want ./x and ./z", got)
	}
}

func TestValidateRefusesATestSelectionThatIsNotExactOrNotOnce(t *testing.T) {
	c := Component{Race: true, Shards: [][]ShardEntry{
		{selection("./x", "TestA", "^TestB$", "Testa", "Test-B", "TestA"), selection("./t/...", "TestA")},
		{selection("./x", "TestC"), selection("./x", "TestD"), selection("./w/v", "TestA")},
		{{Package: "./w/..."}, {Package: "./t/..."}},
	}}
	wantErrors(t, errors.Join(validateShards("a", c, []string{"test"})...), []string{
		`a shard 1 selects "^TestB$" of ./x, which is no test function's name`,
		`a shard 1 selects "Testa" of ./x, which is no test function's name`,
		`a shard 1 selects "Test-B" of ./x, which is no test function's name`,
		"a selects ./x's TestA twice",
		`a shard 1 selects tests of "./t/...", which is no single package`,
		`a shard 2 selects tests of "./x" twice`,
		"a tests ./w/v whole as ./w/... in one shard and by test name in another",
		"a tests ./t/... whole as ./t/... in one shard and by test name in another",
	})
}

func TestValidateRefusesAShardThatCoversAPackageAnotherShardNamesWhole(t *testing.T) {
	c := Component{Gates: []string{"test"}, Race: true, Shards: [][]ShardEntry{packages("./x/..."), packages("./y", "./x/y")}}
	wantErrors(t, errors.Join(validateShards("a", c, []string{"test"})...), []string{
		"a names ./x/y whole in shard 2, which shard 1's ./x/... covers",
	})
	apart := Component{Gates: []string{"test"}, Race: true, Shards: [][]ShardEntry{packages("./x/shell"), packages("./x/y")}}
	if errs := validateShards("a", apart, []string{"test"}); len(errs) != 0 {
		t.Errorf("validateShards refused ./x/shell and ./x/y, which cover no package of each other: %v", errs)
	}
}

func repository() fs.FS { return os.DirFS(filepath.Join("..", "..")) }

func writeTree(files map[string]string) fstest.MapFS {
	tree := fstest.MapFS{}
	for name, body := range files {
		tree[name] = &fstest.MapFile{Data: []byte(body)}
	}
	return tree
}

const testedJustfile = "test:\n    ../scripts/test.sh\n"

func TestTheTreeHoldsEveryTestAShardSelects(t *testing.T) {
	root := writeTree(map[string]string{
		"a/justfile":           testedJustfile,
		"a/x/x_test.go":        "package x\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n\nfunc TestB(t *testing.T) {}\n\nfunc helper() {}\n\ntype s struct{}\n\nfunc (s) TestC(t *testing.T) {}\n",
		"a/x/y_test.go":        "package x_test\n\nimport \"testing\"\n\nfunc TestD(t *testing.T) {}\n",
		"a/y/y.go":             "package y\n",
		"a/z/deep/z_test.go":   "package deep\n",
		"a/empty/doc.go":       "package empty\n",
		"a/broken/bad_test.go": "package broken\nfunc (",
	})
	cfg := Config{ShardedGates: []string{"test"}, Components: map[string]Component{"a": {Gates: []string{"test"}, Shards: [][]ShardEntry{
		{selection("./x", "TestA", "TestD"), {Package: "./z/..."}},
		{selection("./x", "TestB")},
	}}}}
	if err := checkTree(root, cfg); err != nil {
		t.Fatalf("checkTree refused shards whose tests exist: %v", err)
	}
	cfg.Components["a"] = Component{Gates: []string{"test"}, Shards: [][]ShardEntry{
		{selection("./x", "TestA", "TestC", "TestE"), {Package: "./y"}},
		{selection("./empty", "TestA"), selection("./broken", "TestA"), {Package: "./missing/..."}},
	}}
	wantErrors(t, checkTree(root, cfg), []string{
		"a shard 1 selects TestC of ./x, which no test file there declares",
		"a shard 1 selects TestE of ./x, which no test file there declares",
		"a shard 1 names ./y, which holds no test",
		"a shard 2 selects tests of ./empty: a/empty holds no test file",
		"a shard 2 selects tests of ./broken: parse a/broken/bad_test.go",
		"a shard 2 names ./missing/...: ",
	})
}

// A package two or more shards split by test name must carry every test
// it declares in one of them, unless a shard runs the rest of it: a test
// named in none would run where the split did not put it.
func TestTheTreeRefusesATestASplitNamesInNoneOfItsShards(t *testing.T) {
	root := writeTree(map[string]string{
		"a/justfile":    testedJustfile,
		"a/x/x_test.go": "package x\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n\nfunc TestB(t *testing.T) {}\n\nfunc TestC(t *testing.T) {}\n",
	})
	split := func(shards ...[]ShardEntry) Config {
		return Config{ShardedGates: []string{"test"}, Components: map[string]Component{"a": {Gates: []string{"test"}, Shards: shards}}}
	}
	wantErrors(t, checkTree(root, split(
		[]ShardEntry{selection("./x", "TestA")},
		[]ShardEntry{selection("./x", "TestB")},
	)), []string{"a splits ./x by test over shards 1, 2, but TestC is named in none of them and no shard runs the rest of ./x"})
	for _, tc := range []struct {
		shards [][]ShardEntry
		why    string
	}{
		{[][]ShardEntry{{selection("./x", "TestA"), selection("./x", "TestB"), selection("./x", "TestC")}}, "every test named by one shard"},
		{[][]ShardEntry{{selection("./x", "TestA")}, {selection("./x", "TestB"), rest("./x")}}, "a shard running the rest of the package"},
		{[][]ShardEntry{{selection("./x", "TestA")}}, "one shard splitting a package the part after the shards finishes"},
	} {
		if err := checkTree(root, split(tc.shards...)); err != nil {
			t.Errorf("checkTree refused %s: %v", tc.why, err)
		}
	}
}

func TestEveryTestRecipeRunsTheScriptThatChoosesTests(t *testing.T) {
	component := Component{Gates: []string{"test", "vet"}, Race: true}
	check := func(justfile string, c Component) error {
		return checkTree(writeTree(map[string]string{"a/justfile": justfile}), Config{ShardedGates: []string{"test"}, Components: map[string]Component{"a": c}})
	}
	const race, vet = "race:\n    CGO_ENABLED=1 ../scripts/test.sh -race\n", "vet:\n    go vet ./...\n"
	if err := check(testedJustfile+race+vet, component); err != nil {
		t.Errorf("recipes that run the script were refused: %v", err)
	}
	if err := check(vet, Component{Gates: []string{"vet"}}); err != nil {
		t.Errorf("a component without tests was refused: %v", err)
	}
	const refused = " recipe does not run its tests with scripts/test.sh, so nothing can choose them"
	wantErrors(t, check("test:\n    go test ./...\n"+race+vet, component), []string{"a/justfile's test" + refused})
	wantErrors(t, check(testedJustfile+"race:\n    ../scripts/test.sh -race\n    go test ./x\n"+vet, component), []string{"a/justfile's race" + refused})
	wantErrors(t, errors.Join(checkTestRecipes(fstest.MapFS{}, "a", component, nil)...), []string{"a has tests, but its justfile does not read"})
}

func TestAComponentIsPackagedOnlyWhenAChangeTouchesWhatItsPackagesAreBuiltFrom(t *testing.T) {
	for _, tc := range []struct {
		changed []string
		want    []string
	}{
		{[]string{"wm/internal/session/power.go"}, []string{}},
		{[]string{"wm/README.md", "lib/dbusx/watch.go"}, []string{}},
		{[]string{"wm/packaging/rpm/lys-wm.spec.in"}, []string{"wm"}},
		{[]string{"wm/justfile"}, []string{"wm"}},
		{[]string{"login/packaging/debian/control", "wm/main.go"}, []string{"login"}},
		{[]string{"packaging/justfile"}, []string{"login", "wm"}},
		{[]string{"go.mod"}, []string{"login", "wm"}},
		{[]string{"ui/packaging/debian/control"}, []string{}},
	} {
		p := plan(testConfig, []string{"lib", "login", "ui", "wm"}, tc.changed, nil)
		if !slices.Equal(p.Packages, tc.want) {
			t.Errorf("a change to %v packages %v, want %v", tc.changed, p.Packages, tc.want)
		}
		packageShell := slices.ContainsFunc(p.Shells, func(m Matrix) bool { return strings.Contains(m.Run, " login") })
		if packageShell != slices.Contains(tc.want, "login") {
			t.Errorf("a change to %v builds login's dev shell: %v, want it only for login's packages", tc.changed, packageShell)
		}
	}
}

func TestTheRepositorysPackageJobsRunForAPackagingInputOrARunOfEveryComponent(t *testing.T) {
	cfg, err := load(repository())
	if err != nil {
		t.Fatal(err)
	}
	names := slices.Sorted(maps.Keys(cfg.Components))
	var packaged []string
	for _, name := range names {
		if cfg.Components[name].Package {
			packaged = append(packaged, name)
		}
	}
	if len(packaged) < 2 {
		t.Fatalf("ci/components.json packages %v, want the components whose archives a run builds", packaged)
	}
	if got := plan(cfg, names, everything, nil).Packages; !slices.Equal(got, packaged) {
		t.Errorf("a run of every component packages %v, want %v, through the go.mod change it makes", got, packaged)
	}
	if got := plan(cfg, names, []string{"packaging/justfile"}, nil).Packages; !slices.Equal(got, packaged) {
		t.Errorf("a change to packaging/ packages %v, want every packaged component %v", got, packaged)
	}
	if got := plan(cfg, names, []string{"wm/internal/session/power.go"}, nil).Packages; len(got) != 0 {
		t.Errorf("a change to wm's Go code packages %v, want nothing", got)
	}
}

func TestPackageInputsMustNameGoModAndPaths(t *testing.T) {
	for _, tc := range []struct {
		inputs []string
		want   string
	}{
		{[]string{"packaging/"}, "lacks go.mod"},
		{[]string{"go.mod", ""}, `names ""`},
		{[]string{"go.mod", "/etc/"}, `names "/etc/"`},
	} {
		cfg := testConfig
		cfg.PackageInputs = tc.inputs
		if err := validate(cfg); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("package-inputs %q: %v, want an error saying %s", tc.inputs, err, tc.want)
		}
	}
	if err := validate(testConfig); err != nil {
		t.Errorf("the test config: %v", err)
	}
}

// A job covering other components runs for a change to any of them, its
// own component unaffected, once, with its component's dev shell built;
// a change to none of them runs it not at all.
func TestTheChecksOfAJobAreBuiltWheneverItRuns(t *testing.T) {
	cfg := testConfig
	cfg.Components = maps.Clone(testComponents)
	cfg.Components["packaging"] = Component{Checks: []Runner{X86_64}, Jobs: []Job{{Name: "format", Runners: []Runner{X86_64}, Run: "just checks packaging-format", Covers: []string{"wm"}}}}
	builds := func(name string, names ...string) bool {
		return slices.ContainsFunc(plan(cfg, names, everything, nil).Builds, func(m Matrix) bool {
			return slices.Contains(strings.Fields(m.Run), name)
		})
	}
	for _, tc := range []struct {
		names []string
		want  bool
	}{{[]string{"wm"}, true}, {[]string{"packaging"}, true}, {[]string{"login"}, false}} {
		if got := builds("packaging", tc.names...); got != tc.want {
			t.Errorf("a change to %v builds packaging's checks: %v, want %v", tc.names, got, tc.want)
		}
	}
}

func TestAJobRunsForTheComponentsItCovers(t *testing.T) {
	cfg := testConfig
	cfg.Components = maps.Clone(testComponents)
	ui := cfg.Components["ui"]
	ui.Jobs = []Job{{Name: "GPU", Runners: []Runner{X86_64}, Run: "just in ui gpu", Covers: []string{"wm", "login"}}}
	cfg.Components["ui"] = ui
	gpu := func(p Plan) int {
		n := 0
		for _, m := range p.Jobs {
			if m.Run == "just in ui gpu" {
				n++
			}
		}
		return n
	}
	p := plan(cfg, []string{"login", "wm"}, everything, nil)
	if got := gpu(p); got != 1 {
		t.Errorf("a change to wm and login ran ui's GPU job %d times, want once", got)
	}
	if !slices.ContainsFunc(p.Shells, func(m Matrix) bool { return slices.Contains(strings.Fields(m.Run), "ui") }) {
		t.Errorf("shells %+v, want ui's built for its job", p.Shells)
	}
	if got := gpu(plan(cfg, []string{"lib"}, everything, nil)); got != 0 {
		t.Errorf("a change to lib alone ran ui's GPU job %d times, want none", got)
	}
}

func TestValidateRefusesAJobCoveringNoOtherComponent(t *testing.T) {
	for _, covers := range [][]string{{"nowhere"}, {"ui"}} {
		cfg := testConfig
		cfg.Components = maps.Clone(testComponents)
		ui := cfg.Components["ui"]
		ui.Jobs = []Job{{Name: "GPU", Runners: []Runner{X86_64}, Run: "just in ui gpu", Covers: covers}}
		cfg.Components["ui"] = ui
		if err := validate(cfg); err == nil || !strings.Contains(err.Error(), "covers") {
			t.Errorf("covers %v validated: %v", covers, err)
		}
	}
}

func TestValidateRefusesAnOwnPathOutsideWhatAffectsAll(t *testing.T) {
	for _, tc := range []struct {
		name string
		c    Component
		want bool
	}{
		{"below one", Component{Paths: []string{"ci/"}, Own: []string{"ci/audit/"}, AffectsAll: true}, true},
		{"elsewhere", Component{Paths: []string{"ci/"}, Own: []string{"nix/audit/"}, AffectsAll: true}, false},
		{"of a component that affects no other", Component{Paths: []string{"ci/"}, Own: []string{"ci/audit/"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := testConfig
			cfg.Components = maps.Clone(testComponents)
			cfg.Components["repository"] = tc.c
			if err := validate(cfg); (err == nil) != tc.want {
				t.Errorf("validate = %v, want accepted: %v", err, tc.want)
			}
		})
	}
}

// A component without a Go gate has no dev shell of its own, so a job of its
// that runs in another component's names that one, and the plan builds it
// there rather than asking for a shell the flake does not have.
func TestAJobOfAComponentWithoutADevShellBuildsTheShellsItNames(t *testing.T) {
	cfg := testConfig
	cfg.Components = maps.Clone(testComponents)
	cfg.Components["packaging"] = Component{Jobs: []Job{{
		Name:    "licences and literals",
		Runners: []Runner{X86_64},
		Run:     "nix develop .#lib -c bash -euo pipefail -c 'go run ./ci/licenses -check && go run ./ci/literals && go run ./ctl/reference -check'",
		Covers:  []string{"wm"},
		Shells:  []string{"lib"},
	}}}
	if err := validate(cfg); err != nil {
		t.Fatalf("validate refused a job running in another component's dev shell: %v", err)
	}
	p := plan(cfg, []string{"wm"}, everything, nil)
	if !slices.ContainsFunc(p.Shells, func(m Matrix) bool { return m.Run == "just build-shells lib wm" }) {
		t.Errorf("shells %+v, want lib's built for packaging's job and wm's own", p.Shells)
	}
	for _, m := range p.Shells {
		if slices.Contains(strings.Fields(m.Run), "packaging") {
			t.Errorf("shells %+v, want no shell packaging has not", p.Shells)
		}
	}
}

func TestValidateRefusesAJobShellNoComponentHas(t *testing.T) {
	for _, shell := range []string{"nowhere", "packaging"} {
		cfg := testConfig
		cfg.Components = maps.Clone(testComponents)
		cfg.Components["packaging"] = Component{}
		ui := cfg.Components["ui"]
		ui.Jobs = []Job{{Name: "GPU", Runners: []Runner{X86_64}, Run: "just in ui gpu", Shells: []string{shell}}}
		cfg.Components["ui"] = ui
		if err := validate(cfg); err == nil || !strings.Contains(err.Error(), "dev shell") {
			t.Errorf("shell %q validated: %v", shell, err)
		}
	}
}

func TestDistInputsReadEveryPackagedComponentsJustfileAndCheckThePathsExist(t *testing.T) {
	root := writeTree(map[string]string{
		"a/justfile":      "dist:\n    just go-build dist ./cmd/a ../b/cmd/tool\n",
		"a/cmd/a/a.go":    "package main\n",
		"b/cmd/tool/t.go": "package main\n",
		"c/justfile":      "dist:\n    just go-build dist ./cmd/gone\n",
	})
	cfg := Config{Components: map[string]Component{"a": {Package: true}, "b": {}}}
	got, err := distInputs(root, cfg)
	if err != nil || !reflect.DeepEqual(got, map[string][]string{"a": {"a/cmd/a/", "b/cmd/tool/"}}) {
		t.Errorf("distInputs = %q, %v", got, err)
	}
	cfg.Components["c"] = Component{Package: true}
	cfg.Components["d"] = Component{Package: true}
	_, err = distInputs(root, cfg)
	wantErrors(t, err, []string{"c/justfile's dist recipe builds from c/cmd/gone/", "d is packaged, but its justfile does not read"})
}

func TestAPackageIsBuiltAgainWithThePackagesItDependsOn(t *testing.T) {
	const source = "Source: lys\nRules-Requires-Root: no\n\n"
	root := writeTree(map[string]string{
		"a/packaging/debian/control.in": source + "Package: lys-a\nArchitecture: amd64\nDepends:\n ${misc:Depends},\n lys-b (= @VERSION@)\nRecommends:\n lys-c\n",
		"b/packaging/debian/control.in": source + "Package: lys-b\nArchitecture: amd64\nDepends:\n lys-f\nDescription: no\n lys-c\n",
		"f/packaging/debian/control.in": source + "Package: lys-f\nArchitecture: amd64\n",
		"c/packaging/debian/control.in": source + "Package: lys-c\nArchitecture: amd64\nDepends: ${misc:Depends}\n",
	})
	cfg := Config{
		Components:    map[string]Component{"a": {Package: true}, "b": {Package: true}, "c": {Package: true}, "d": {}, "f": {Package: true}},
		PackageInputs: []string{"{component}/packaging/"},
		dist:          map[string][]string{"b": {"b/cmd/b/"}},
	}
	var err error
	if cfg.packageDependencies, err = packageDependencies(root, cfg); err != nil || !reflect.DeepEqual(cfg.packageDependencies, map[string][]string{"a": {"b", "f"}, "b": {"f"}}) {
		t.Fatalf("packageDependencies = %v, %v", cfg.packageDependencies, err)
	}
	for file, want := range map[string][]string{
		"a/packaging/x": {"a"},
		"b/packaging/x": {"a", "b"},
		"b/cmd/b/b.go":  {"a", "b"},
		"b/b.go":        {},
		"c/packaging/x": {"c"},
		"f/packaging/x": {"a", "b", "f"},
	} {
		if got := plan(cfg, []string{"a", "b", "c", "d", "f"}, []string{file}, nil).Packages; !slices.Equal(got, want) {
			t.Errorf("a change to %s packages %v, want %v", file, got, want)
		}
	}

	cfg.Components["b"] = Component{}
	cfg.Components["e"] = Component{Package: true}
	_, err = packageDependencies(root, cfg)
	wantErrors(t, err, []string{"a/packaging/debian/control.in depends on lys-b, which no packaged component builds", "e is packaged, but its Debian control does not read"})
}

func TestPackageJobsShareARunnerAndNoTwoBuildOneComponent(t *testing.T) {
	cfg := Config{packageDependencies: map[string][]string{"a": {"b", "f"}, "b": {"f"}, "c": {"f"}, "e": {"g"}, "h": {"g"}}}
	for _, tc := range []struct {
		names []string
		want  [][]string
	}{
		{nil, [][]string{}},
		{[]string{"d"}, [][]string{{"d"}}},
		{[]string{"a", "d"}, [][]string{{"a", "d"}}},
		{[]string{"a", "b", "c", "d", "e", "f", "h", "i"}, [][]string{{"a", "b", "c", "f"}, {"d", "e", "h", "i"}}},
		{[]string{"i", "j", "k", "l", "m", "n", "o"}, [][]string{{"i", "k", "m", "o"}, {"j", "l", "n"}}},
	} {
		if got := cfg.packageJobs(tc.names); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("packageJobs(%v) = %v, want %v", tc.names, got, tc.want)
		}
	}
}

func TestTheRepositorysPackageJobsBuildEveryPackageOnce(t *testing.T) {
	cfg, err := load(repository())
	if err != nil {
		t.Fatal(err)
	}
	packages := plan(cfg, slices.Sorted(maps.Keys(cfg.Components)), everything, nil).Packages
	jobs := cfg.packageJobs(packages)
	if got := slices.Sorted(slices.Values(slices.Concat(jobs...))); !slices.Equal(got, packages) {
		t.Errorf("the package jobs build %v, want %v", got, packages)
	}
	builders := map[string]int{}
	for i, job := range jobs {
		for _, name := range job {
			for _, built := range append([]string{name}, cfg.packageDependencies[name]...) {
				if other, ok := builders[built]; ok && other != i {
					t.Errorf("the package jobs %v and %v both build %s", jobs[other], job, built)
				}
				builders[built] = i
			}
		}
	}
}

func TestADebianControlWithoutWhatAPackageNeedsIsAnError(t *testing.T) {
	root := writeTree(map[string]string{"a/packaging/debian/control.in": "Source: lys-a\nBuild-Depends:\n lys-a\nDescription: a\n"})
	_, err := packageDependencies(root, Config{Components: map[string]Component{"a": {Package: true}}})
	wantErrors(t, err, []string{
		"a/packaging/debian/control.in sets no Rules-Requires-Root",
		"a/packaging/debian/control.in sets no Package",
		"a/packaging/debian/control.in sets no Architecture",
	})
}

func TestASpecListsItsFilesOnceAndNothingElse(t *testing.T) {
	const install, changes = "%install\ninstall -D a %{buildroot}/a\n\n", "\n%changelog\n* now\n- a\n"
	list := "%files\n%license LICENSE\n%{_bindir}/lys-a\n/usr/share/a\n"
	cfg := Config{Components: map[string]Component{"a": {Package: true}, "b": {}}}
	for name, c := range map[string]struct {
		spec string
		want []string
	}{
		"one list":  {install + list + changes, nil},
		"none":      {install + changes, []string{"a/packaging/rpm/lys-a.spec.in has 0 %files sections, not one"}},
		"two lists": {install + list + "\n" + list + changes, []string{"a/packaging/rpm/lys-a.spec.in has 2 %files sections, not one"}},
		"a command": {install + list + "install -D b %{buildroot}/b\n" + changes, []string{`a/packaging/rpm/lys-a.spec.in lists "install -D b %{buildroot}/b" as a file`}},
	} {
		t.Run(name, func(t *testing.T) {
			err := checkSpecs(writeTree(map[string]string{"a/packaging/rpm/lys-a.spec.in": c.spec}), cfg)
			if c.want == nil {
				if err != nil {
					t.Error(err)
				}
				return
			}
			wantErrors(t, err, c.want)
		})
	}
	wantErrors(t, checkSpecs(writeTree(nil), cfg), []string{"a is packaged, but its .rpm spec does not read"})
}

func TestTheShellIsPackagedAgainForAChangeToLysctlsPackage(t *testing.T) {
	cfg, err := load(repository())
	if err != nil {
		t.Fatal(err)
	}
	names, changed := []string{"ctl", "shell", "wm"}, []string{"ctl/packaging/debian/control.in"}
	if got := plan(cfg, names, changed, nil).Packages; !slices.Equal(got, []string{"ctl", "shell"}) {
		t.Errorf("a change to %v packages %v, want ctl and the shell, whose package needs it", changed, got)
	}
}

// A change to a binary a package ships reruns that package's jobs, the
// binary's own component's or not; a change to a package the binary
// only imports does not.
func TestTheRepositorysPackagesRebuildForTheBinariesTheyShip(t *testing.T) {
	cfg, err := load(repository())
	if err != nil {
		t.Fatal(err)
	}
	names := slices.Sorted(maps.Keys(cfg.Components))
	for _, tc := range []struct {
		changed string
		want    []string
	}{
		{"shell/cmd/xdg-open/main.go", []string{"wm"}},
		{"desktop/cmd/lys-mtp-probe/main.go", []string{"files"}},
		{"desktop/cmd/lys-mtp-probe/69-lys-mtp.rules", []string{"files"}},
		{"desktop/cmd/lys-docthumb/main.go", []string{"files", "mail", "shell", "viewer"}},
		{"desktop/dochelper/goenv.json", []string{"files", "mail", "shell", "viewer"}},
		{"wm/cmd/lys-wm/main.go", []string{"wm"}},
		{"desktop/opener/opener.go", []string{}},
		{"shell/cmd/xdg-open-helper/main.go", []string{}},
	} {
		if got := plan(cfg, names, []string{tc.changed}, nil).Packages; !slices.Equal(got, tc.want) {
			t.Errorf("a change to %s packages %v, want %v", tc.changed, got, tc.want)
		}
	}
}
