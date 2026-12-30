package main

import (
	"encoding/json"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

const mainRef = "refs/heads/main"

var cacheEpoch = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

func cacheEntry(id int64, key string, minutes int) CacheEntry {
	return CacheEntry{ID: id, Key: key, Ref: mainRef, CreatedAt: cacheEpoch.Add(time.Duration(minutes) * time.Minute)}
}

func TestAGoJobWithItsOwnCacheRestoresItAndKeepsIt(t *testing.T) {
	own := cacheEntry(1, "go-Linux-X64-go-ui-3-x86-64-100-1", 0)
	got := testConfig.cachePlan([]CacheEntry{own}, mainRef, mainRef, nil)
	if fallback, ok := got.Fallbacks["go-ui-3-x86-64"]; ok {
		t.Errorf("go-ui-3-x86-64 has its own cache but falls back to %s", fallback)
	}
	if len(got.Stale) != 0 {
		t.Errorf("stale = %v, want none: every entry is a current job's", got.Stale)
	}
}

// A job restores only its newest entry, so every older one on the run's
// ref, left by a save whose supersede failed, is stale, a component job's
// and a package's as much as a Go job's; another ref's stay.
func TestEveryEntryANewerOneOfItsJobReplacesIsStale(t *testing.T) {
	entries := []CacheEntry{
		cacheEntry(1, "go-Linux-X64-go-ui-3-x86-64-100-1", 0),
		cacheEntry(2, "go-Linux-X64-go-ui-3-x86-64-90-2", -10),
		cacheEntry(3, "go-Linux-X64-ui-gpu-x86-64-100-1", 0),
		cacheEntry(4, "go-Linux-X64-ui-gpu-x86-64-90-1", -10),
		cacheEntry(5, "go-Linux-X64-package-wm-90-1", -10),
		{ID: 6, Key: "go-Linux-X64-go-ui-3-x86-64-80-1", Ref: "refs/pull/7/merge", CreatedAt: cacheEpoch.Add(-20 * time.Minute)},
		cacheEntry(7, "gomod-Linux-abc", -30),
	}
	got := testConfig.cachePlan(entries, mainRef, mainRef, nil)
	if want := []CacheEntry{entries[1], entries[4], entries[3]}; !reflect.DeepEqual(got.Stale, want) {
		t.Errorf("stale = %v, want the older entries of ui/3 and ui-gpu and the package job's on %s, %v", got.Stale, mainRef, want)
	}
}

// Two entries of one job saved at the same time resolve to the lesser key
// whatever their order, as fallbacks do, so exactly one of them stays and
// no job falls back to the other.
func TestOfTwoEntriesOfAJobSavedAtOnceTheLesserKeyStays(t *testing.T) {
	a := cacheEntry(1, "go-Linux-X64-go-polkit-x86-64-100-1", 0)
	b := cacheEntry(2, "go-Linux-X64-go-polkit-x86-64-100-2", 0)
	for _, entries := range [][]CacheEntry{{a, b}, {b, a}} {
		got := testConfig.cachePlan(entries, mainRef, mainRef, nil)
		if !reflect.DeepEqual(got.Stale, []CacheEntry{b}) {
			t.Errorf("stale from %v = %v, want %v", entries, got.Stale, b)
		}
		if f := got.Fallbacks["go-ui-3-x86-64"]; f != a.Key {
			t.Errorf("fallback from %v = %q, want the entry that stays, %q", entries, f, a.Key)
		}
	}
}

// An older entry of a job is no fallback, even when it is the only entry
// sharing the most targets: it is the newer one of that job that stays.
func TestAJobFallsBackToTheNewestEntryOfAnotherJobOnly(t *testing.T) {
	newer := cacheEntry(1, "go-Linux-X64-go-ui-1-ui-2-polkit-x86-64-100-1", 0)
	older := cacheEntry(2, "go-Linux-X64-go-ui-1-ui-2-polkit-x86-64-90-1", -10)
	got := testConfig.cachePlan([]CacheEntry{older, newer}, mainRef, mainRef, nil)
	if f := got.Fallbacks["go-ui-1-ui-2-lib-race-x86-64"]; f != newer.Key {
		t.Errorf("fallback = %q, want %q", f, newer.Key)
	}
	if !reflect.DeepEqual(got.Stale, []CacheEntry{older}) {
		t.Errorf("stale = %v, want %v", got.Stale, older)
	}
}

var groupedConfig = Config{
	Components: map[string]Component{
		"ui":    {Gates: []string{"test"}, Race: true, Shards: [][]ShardEntry{packages("./widget"), packages("./app")}},
		"lib":   {Gates: []string{"vet", "test"}, Race: true},
		"login": {Gates: []string{"test"}, Race: true},
	},
	ShardedGates: []string{"test"},
	GoJobs: map[Runner][][]Target{
		X86_64:  {{target("ui/1:race")}, {target("ui/3:race")}, {target("ui/2:race"), target("lib:race")}, {target("ui/2:race")}, {target("ui:gates")}, {target("login")}, {target("lib")}},
		AArch64: {{target("ui")}, {target("lib")}},
	},
}

// The jobs of one cache group, the same suites of the same components,
// restore the entry of the one reaching furthest, its last part or the
// whole component, and save only what they compile beyond it; a job of
// other suites or other components keeps its own entry, and no job
// rests on another runner's.
func TestTheJobsOfACacheGroupRestTheirEntriesOnTheOneReachingFurthest(t *testing.T) {
	got := groupedConfig.cacheBases()
	want := map[string]string{
		"go-ui-1-race-x86-64": "go-ui-3-race-x86-64",
		"go-ui-2-race-x86-64": "go-ui-3-race-x86-64",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("bases = %v, want %v", got, want)
	}
}

// A whole component reaches every part of its group, and of jobs reaching
// as far the lesser id owns the group, whatever their order.
func TestAWholeComponentOwnsItsGroupAndEqualReachResolvesToTheLesserID(t *testing.T) {
	cfg := groupedConfig
	cfg.GoJobs = map[Runner][][]Target{X86_64: {{target("ui/3:race")}, {target("ui:race")}, {target("lib:race")}}}
	if got, want := cfg.cacheBases(), map[string]string{"go-ui-3-race-x86-64": "go-ui-race-x86-64"}; !reflect.DeepEqual(got, want) {
		t.Errorf("bases = %v, want %v", got, want)
	}
	for _, jobs := range [][][]Target{
		{{target("ui/2:race")}, {target("ui/2:race"), target("ui/1:race")}},
		{{target("ui/2:race"), target("ui/1:race")}, {target("ui/2:race")}},
	} {
		cfg.GoJobs = map[Runner][][]Target{X86_64: jobs}
		if got, want := cfg.cacheBases(), map[string]string{"go-ui-2-race-x86-64": "go-ui-2-race-ui-1-race-x86-64"}; !reflect.DeepEqual(got, want) {
			t.Errorf("bases of %v = %v, want %v", jobs, got, want)
		}
	}
}

// A job resting on its group's owner restores the owner's entry, so it
// takes no fallback, even before it saved an entry of its own.
func TestAJobRestingOnItsGroupsOwnerTakesNoFallback(t *testing.T) {
	owner := cacheEntry(1, "go-Linux-X64-go-ui-3-race-x86-64-100-1", 0)
	got := groupedConfig.cachePlan([]CacheEntry{owner}, mainRef, mainRef, nil)
	for _, id := range []string{"go-ui-1-race-x86-64", "go-ui-2-race-x86-64"} {
		if f, ok := got.Fallbacks[id]; ok {
			t.Errorf("%s rests on go-ui-3-race-x86-64 but falls back to %s", id, f)
		}
		if got.Bases[id] != "go-ui-3-race-x86-64" {
			t.Errorf("%s rests on %q, want go-ui-3-race-x86-64", id, got.Bases[id])
		}
	}
	if f := got.Fallbacks["go-login-x86-64"]; f == "" {
		t.Error("go-login-x86-64, which rests on no job and saved nothing, has no fallback")
	}
}

// In ci/components.json the race parts of settings that split one test
// package rest on the job holding its last part, and so do shell's.
func TestTheRepositorysSplitRaceSuitesRestOnTheirLastPart(t *testing.T) {
	cfg, err := load(repository())
	if err != nil {
		t.Fatal(err)
	}
	bases := cfg.cacheBases()
	const settings = "go-settings-1-race-settings-2-race-settings-3-race-settings-6-race-x86-64"
	if got := bases["go-settings-4-race-settings-5-race-x86-64"]; got != settings {
		t.Errorf("settings/4 and settings/5 rest on %q, want settings/6's job", got)
	}
	for _, id := range []string{"go-shell-2-race-x86-64", "go-shell-3-race-x86-64"} {
		if got := bases[id]; got != "go-shell-1-race-shell-4-race-x86-64" {
			t.Errorf("%s rests on %q, want shell/1 and shell/4's job", id, got)
		}
	}
	for _, owner := range []string{settings, "go-shell-1-race-shell-4-race-x86-64"} {
		if got, ok := bases[owner]; ok {
			t.Errorf("%s owns its group but rests on %s", owner, got)
		}
	}
	for id, want := range map[string]string{
		"go-shell-5-gates-x86-64": "go-shell-4-gates-x86-64",
		"go-ui-3-gates-x86-64":    "go-ui-2-gates-x86-64",
	} {
		if got := bases[id]; got != want {
			t.Errorf("%s rests on %q, want the tests of its group %s", id, got, want)
		}
	}
}

// A part that runs only static gates compiles over the packages its group's
// tests already built, so it rests on them rather than owning the group.
func TestAStaticGatesPartRestsOnItsGroupsTests(t *testing.T) {
	cfg := Config{
		ShardedGates: []string{"test"},
		StaticGates:  []string{"vet", "lint", "no-fused"},
		Components: map[string]Component{
			"shell": {Gates: []string{"vet", "lint", "no-fused", "test"}, Shards: [][]ShardEntry{packages("./a"), packages("./b")}},
		},
		GoJobs: map[Runner][][]Target{X86_64: {{target("shell/3:gates")}, {target("shell/4:gates")}}},
	}
	got := cfg.cacheBases()
	if want := map[string]string{"go-shell-4-gates-x86-64": "go-shell-3-gates-x86-64"}; !reflect.DeepEqual(got, want) {
		t.Errorf("bases = %v, want %v", got, want)
	}
}

var rootedConfig = Config{
	Components: map[string]Component{
		"lib":    {Gates: []string{"vet"}, Race: true, Shards: [][]ShardEntry{packages("./gpu")}},
		"ui":     {Gates: []string{"vet"}, Race: true},
		"login":  {Gates: []string{"vet"}, Race: true},
		"polkit": {Gates: []string{"vet"}},
	},
	ShardedGates: []string{"vet"},
	GoJobs: map[Runner][][]Target{
		X86_64:  {{target("lib/1:race")}, {target("lib/2:race")}, {target("lib:gates")}, {target("ui:gates")}, {target("ui:race")}, {target("login")}, {target("polkit")}},
		AArch64: {{target("lib")}, {target("ui")}, {target("login")}, {target("polkit")}},
	},
	GoCacheRoots: map[Runner][]Target{X86_64: {target("ui:gates"), target("lib:race")}},
}

var rootedImports = map[string][]string{"ui": {"lib"}, "login": {"lib", "ui"}, "polkit": {"lib"}}

// A job running a root's suite of a component importing the root's
// component rests on the first such root of each suite its runner names:
// login's gates import ui and its race suite lib, so login, which runs both,
// rests on ui:gates and on lib:race; ui:race imports lib. The root's own group rests on its owner alone, a job importing no
// root's component, or running none of its suites, on none, and a runner
// naming no root has none.
func TestAJobRestsOnTheFirstRootOfEachSuiteItRunsOfAnImporter(t *testing.T) {
	got := rootedConfig.cacheRoots(rootedImports)
	want := map[string]map[Suite]string{
		"go-login-x86-64":   {GoGates: "go-ui-gates-x86-64", Race: "go-lib-2-race-x86-64"},
		"go-ui-race-x86-64": {Race: "go-lib-2-race-x86-64"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("roots = %v, want %v", got, want)
	}
	if got := rootedConfig.cacheBases(); !reflect.DeepEqual(got, map[string]string{"go-lib-1-race-x86-64": "go-lib-2-race-x86-64"}) {
		t.Errorf("bases = %v, want lib/1:race resting on its group's owner, lib/2:race, as its base", got)
	}
	if got := rootedConfig.cacheRoots(nil); len(got) != 0 {
		t.Errorf("roots without imports = %v, want none", got)
	}
}

// Every job of a group rests on the same root as its owner, so the base it
// restores holds only what the owner compiled beyond that root.
func TestTheJobsOfAGroupRestOnTheRootTheirOwnerRestsOn(t *testing.T) {
	cfg := rootedConfig
	cfg.Components = maps.Clone(rootedConfig.Components)
	cfg.Components["login"] = Component{Gates: []string{"vet"}, Race: true, Shards: [][]ShardEntry{packages("./greeter")}}
	cfg.GoJobs = map[Runner][][]Target{X86_64: {{target("lib/1:race")}, {target("lib/2:race")}, {target("ui:gates")}, {target("login/1:race")}, {target("login/2:race")}, {target("login:gates")}}}
	got := cfg.cachePlan(nil, mainRef, mainRef, rootedImports)
	for _, id := range []string{"go-login-1-race-x86-64", "go-login-2-race-x86-64"} {
		if want := map[Suite]string{Race: "go-lib-2-race-x86-64"}; !maps.Equal(got.Roots[id], want) {
			t.Errorf("%s rests on the roots %v, want lib/2:race's job alone", id, got.Roots[id])
		}
	}
	if got.Bases["go-login-1-race-x86-64"] != "go-login-2-race-x86-64" {
		t.Errorf("login/1:race rests on the base %q, want its group's owner", got.Bases["go-login-1-race-x86-64"])
	}
	if want := map[Suite]string{GoGates: "go-ui-gates-x86-64"}; !maps.Equal(got.Roots["go-login-gates-x86-64"], want) {
		t.Errorf("login:gates rests on the roots %v, want ui:gates's job alone", got.Roots["go-login-gates-x86-64"])
	}
}

func TestValidateRefusesARootNoGoJobRunsAlone(t *testing.T) {
	cfg := rootedConfig
	cfg.GoCacheRoots = map[Runner][]Target{
		X86_64:  {target("nope:race"), target("lib/2:race"), target("ui"), target("polkit:race"), target("login:race"), target("lib:race"), target("lib:race")},
		AArch64: {target("ui:race")},
		"riscv": {target("lib:race")},
	}
	wantErrors(t, validate(cfg), []string{
		"go-cache-roots on x86_64 names nope:race, which is no component",
		"go-cache-roots on x86_64 names lib/2:race, not a component's suite such as lib:race",
		"go-cache-roots on x86_64 names ui, not a component's suite such as lib:race",
		"go-cache-roots on x86_64 names polkit:race, but polkit runs no such suite on x86_64",
		"go-cache-roots on x86_64 names login:race, but no Go job on x86_64 runs it without other suites or components",
		"go-cache-roots on x86_64 names lib:race twice",
		"go-cache-roots on aarch64 names ui:race, but ui runs no such suite on aarch64",
		`go-cache-roots names "riscv", which is no runner`,
	})
	if err := validate(rootedConfig); err != nil {
		t.Errorf("validate refused roots each a Go job runs alone: %v", err)
	}
}

// In ci/components.json the race-only jobs of components importing desktop
// rest on desktop's race job, the gates jobs on desktop's gates job, desktop's
// race job on lib's race job, a job running both suites on a root of each, and
// every aarch64 job importing ui on ui's job;
// the roots' own groups rest on none.
func TestTheRepositorysJobsRestOnTheirRunnersRoots(t *testing.T) {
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
	roots := cfg.cacheRoots(imports)
	for id, want := range map[string]map[Suite]string{
		"go-settings-1-race-settings-2-race-settings-3-race-settings-6-race-x86-64": {Race: "go-desktop-2-race-x86-64"},
		"go-settings-4-race-settings-5-race-x86-64":                                 {Race: "go-desktop-2-race-x86-64"},
		"go-shell-1-race-shell-4-race-x86-64":                                       {Race: "go-desktop-2-race-x86-64"},
		"go-desktop-2-race-x86-64":                                                  {Race: "go-lib-3-race-x86-64"},
		"go-viewer-login-race-power-x86-64":                                         {GoGates: "go-desktop-gates-x86-64", Race: "go-desktop-2-race-x86-64"},
		"go-mail-x86-64":                                                            {GoGates: "go-desktop-gates-x86-64", Race: "go-desktop-2-race-x86-64"},
		"go-shell-5-gates-x86-64":                                                   {GoGates: "go-desktop-gates-x86-64"},
		"go-lib-gates-files-x86-64":                                                 {GoGates: "go-desktop-gates-x86-64", Race: "go-desktop-2-race-x86-64"},
		"go-secrets-settings-gates-x86-64":                                          {GoGates: "go-desktop-gates-x86-64", Race: "go-desktop-2-race-x86-64"},
		"go-wm-aarch64":                                                             {GoGates: "go-ui-aarch64"},
		"go-lib-polkit-splash-mcp-ctl-accounts-calendar-contacts-notes-agents-aarch64": {GoGates: "go-ui-aarch64"},
		"go-settings-login-secrets-power-desktop-viewer-files-mail-aarch64":            {GoGates: "go-ui-aarch64"},
		"go-shell-aarch64":                         {GoGates: "go-ui-aarch64"},
		"go-mcp-splash-polkit-ctl-accounts-x86-64": {GoGates: "go-desktop-gates-x86-64", Race: "go-desktop-2-race-x86-64"},
		"go-calendar-contacts-x86-64":              {GoGates: "go-desktop-gates-x86-64", Race: "go-desktop-2-race-x86-64"},
		"go-agents-x86-64":                         {GoGates: "go-desktop-gates-x86-64", Race: "go-desktop-2-race-x86-64"},
		"go-notes-session-x86-64":                  {GoGates: "go-desktop-gates-x86-64", Race: "go-desktop-2-race-x86-64"},
	} {
		if !maps.Equal(roots[id], want) {
			t.Errorf("%s rests on the roots %v, want %v", id, roots[id], want)
		}
	}
	for _, id := range []string{"go-lib-1-race-x86-64", "go-lib-2-race-x86-64", "go-lib-3-race-x86-64", "go-desktop-gates-x86-64", "go-ui-aarch64"} {
		if root, ok := roots[id]; ok {
			t.Errorf("%s rests on the roots %v, want none", id, root)
		}
	}
}

func distGraph(t *testing.T) packageGraph {
	t.Helper()
	g := packageGraph{}
	err := g.add("nix/go-packages.json", []byte(`{
  "a/cmd/a": {"imports": ["a/x", "lib/y"]},
  "a/x": {},
  "b/cmd/b": {"imports": ["lib/y"]},
  "c/cmd/c": {"imports": ["c/z"]},
  "c/z": {},
  "lib/y": {}
}`))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// Every package job restores the entry of the job running the dist gate of
// the component whose dist compiles the most packages, of equal reach the
// lesser name.
func TestThePackageJobsRestOnTheWidestDistGate(t *testing.T) {
	gated := Component{Package: true, Gates: []string{"vet", "test", "dist"}, Shards: [][]ShardEntry{packages("./cmd/a")}}
	jobs := map[Runner][][]Target{X86_64: {
		{target("a/1:gates")},
		{target("a/2:gates")},
		{target("a/3:gates")},
		{target("b")},
		{target("c")},
	}}
	for _, tc := range []struct {
		name string
		a    Component
		dist map[string][]string
		want string
	}{
		{"a compiles the most, its dist in part 2 and not part 3's static gates", gated, map[string][]string{"a": {"a/cmd/a/", "a/goenv.json"}, "b": {"b/cmd/b/"}, "c": {"c/cmd/c/"}}, "go-a-2-gates-x86-64"},
		{"a and c compile as many", gated, map[string][]string{"a": {"a/cmd/a/"}, "b": {"b/cmd/b/"}, "c": {"c/cmd/c/", "lib/y/"}}, "go-a-2-gates-x86-64"},
		{"c compiles the most", gated, map[string][]string{"a": {"lib/y/"}, "b": {"b/cmd/b/"}, "c": {"c/cmd/c/", "lib/y/"}}, "go-c-x86-64"},
		{"the widest has no dist gate", Component{Package: true, Gates: []string{"test"}}, map[string][]string{"a": {"a/cmd/a/"}, "b": {"b/cmd/b/"}, "c": {"c/cmd/c/"}}, ""},
	} {
		cfg := Config{
			Components:   map[string]Component{"a": tc.a, "b": {Package: true}, "c": {Package: true, Gates: []string{"dist"}}, "lib": {}},
			ShardedGates: []string{"test"},
			StaticGates:  []string{"vet"},
			GoJobs:       jobs,
			dist:         tc.dist,
		}
		if got, err := cfg.packageCacheRoot(distGraph(t)); err != nil || got != tc.want {
			t.Errorf("%s: package root = %q, %v, want %q", tc.name, got, err, tc.want)
		}
	}
	gone := Config{Components: map[string]Component{"b": {Package: true}}, dist: map[string][]string{"b": {"b/cmd/gone/"}}}
	if _, err := gone.packageCacheRoot(distGraph(t)); err == nil || !strings.Contains(err.Error(), "b's dist") || !strings.Contains(err.Error(), "b/cmd/gone") {
		t.Errorf("a dist package the graph lacks = %v, want an error naming the component and the package", err)
	}
	if got, err := (Config{Components: map[string]Component{"lib": {}}, GoJobs: jobs}).packageCacheRoot(distGraph(t)); err != nil || got != "" {
		t.Errorf("package root without a packaged component = %q, %v, want none", got, err)
	}
}

func TestARegroupedGoJobRestoresTheCacheSharingTheMostOfItsTargets(t *testing.T) {
	entries := []CacheEntry{
		cacheEntry(1, "go-Linux-X64-go-ui-1-ui-2-polkit-x86-64-100-1", 0),
		cacheEntry(2, "go-Linux-X64-go-ui-2-polkit-x86-64-200-1", 10),
	}
	got := testConfig.cachePlan(entries, mainRef, mainRef, nil).Fallbacks["go-ui-1-ui-2-lib-race-x86-64"]
	if want := entries[0].Key; got != want {
		t.Errorf("fallback = %q, want %q, which holds two of its targets, over the newer one holding one", got, want)
	}
}

func TestARaceSuiteOutranksGatesTargetsAndAComponentOutranksNone(t *testing.T) {
	race := cacheEntry(1, "go-Linux-X64-go-lib-race-x86-64-100-1", 0)
	gates := cacheEntry(2, "go-Linux-X64-go-ui-2-x86-64-200-1", 10)
	if got := testConfig.cachePlan([]CacheEntry{race, gates}, mainRef, mainRef, nil).Fallbacks["go-ui-1-ui-2-lib-race-x86-64"]; got != race.Key {
		t.Errorf("fallback = %q, want the race suite's %q over the newer gates part", got, race.Key)
	}
	component := cacheEntry(3, "go-Linux-X64-go-ui-4-x86-64-100-1", 0)
	unrelated := cacheEntry(4, "go-Linux-X64-go-polkit-x86-64-200-1", 10)
	if got := testConfig.cachePlan([]CacheEntry{component, unrelated}, mainRef, mainRef, nil).Fallbacks["go-ui-3-x86-64"]; got != component.Key {
		t.Errorf("fallback = %q, want %q, another part of ui, over the newer polkit cache", got, component.Key)
	}
}

func TestAGoJobSharingNothingRestoresTheNewestGoJobCacheOfItsRunnerOnly(t *testing.T) {
	older := cacheEntry(1, "go-Linux-X64-go-polkit-x86-64-100-1", 0)
	newer := cacheEntry(2, "go-Linux-X64-go-login-x86-64-200-1", 10)
	arm := cacheEntry(3, "go-Linux-ARM64-go-polkit-aarch64-300-1", 20)
	component := cacheEntry(4, "go-Linux-X64-ui-gpu-x86-64-300-1", 30)
	pkg := cacheEntry(5, "go-Linux-X64-package-wm-300-1", 30)
	got := testConfig.cachePlan([]CacheEntry{older, newer, arm, component, pkg}, mainRef, mainRef, nil)
	if f := got.Fallbacks["go-ui-3-x86-64"]; f != newer.Key {
		t.Errorf("x86_64 fallback = %q, want the newest x86_64 Go job cache %q", f, newer.Key)
	}
	if f := got.Fallbacks["go-lib-ui-aarch64"]; f != arm.Key {
		t.Errorf("aarch64 fallback = %q, want %q", f, arm.Key)
	}
}

func TestEqualCandidatesResolveToTheLesserKeyWhateverTheirOrder(t *testing.T) {
	a := cacheEntry(1, "go-Linux-X64-go-polkit-x86-64-100-1", 0)
	b := cacheEntry(2, "go-Linux-X64-go-login-x86-64-100-1", 0)
	for _, entries := range [][]CacheEntry{{a, b}, {b, a}} {
		if got := testConfig.cachePlan(entries, mainRef, mainRef, nil).Fallbacks["go-ui-3-x86-64"]; got != b.Key {
			t.Errorf("fallback from %v = %q, want the lesser key %q", entries, got, b.Key)
		}
	}
}

func TestAGoJobWithoutAnyCacheOfItsRunnerHasNoFallback(t *testing.T) {
	got := testConfig.cachePlan([]CacheEntry{cacheEntry(1, "go-Linux-ARM64-go-polkit-aarch64-100-1", 0)}, mainRef, mainRef, nil)
	if f, ok := got.Fallbacks["go-ui-3-x86-64"]; ok {
		t.Errorf("fallback = %q, want none", f)
	}
}

func TestOnlyUnrestoredCachesOfNoSavingJobOnTheRunsRefAreStale(t *testing.T) {
	entries := []CacheEntry{
		cacheEntry(1, "go-Linux-X64-go-ui-3-x86-64-100-1", 0),
		cacheEntry(2, "go-Linux-X64-go-ui-1-ui-2-lib-race-x86-64-100-1", 0),
		cacheEntry(3, "go-Linux-ARM64-go-lib-ui-aarch64-100-1", 0),
		cacheEntry(4, "go-Linux-X64-go-lib-gates-polkit-x86-64-90-1", -10),
		cacheEntry(5, "go-Linux-X64-go-ui-3-ui-4-x86-64-90-1", -10),
		cacheEntry(6, "go-Linux-X64-ui-gpu-x86-64-90-1", -10),
		cacheEntry(7, "go-Linux-X64-package-wm-90-1", -10),
		{ID: 8, Key: "go-Linux-X64-go-polkit-x86-64-90-1", Ref: "refs/pull/7/merge", CreatedAt: cacheEpoch},
	}
	got := testConfig.cachePlan(entries, mainRef, mainRef, nil)
	if f := got.Fallbacks["go-lib-gates-x86-64"]; f != entries[3].Key {
		t.Errorf("go-lib-gates-x86-64 falls back to %q, want %q", f, entries[3].Key)
	}
	if want := []CacheEntry{entries[4], entries[6]}; !reflect.DeepEqual(got.Stale, want) {
		t.Errorf("stale = %v, want %v: the pinned fallback, current jobs', component jobs' and another ref's stay", got.Stale, want)
	}
}

func borrowing(from string) Config {
	cfg := testConfig
	cfg.Components = maps.Clone(testComponents)
	ui := cfg.Components["ui"]
	lender := target(from)
	ui.Jobs = []Job{{Name: "GPU", Runners: []Runner{X86_64}, Run: "just in ui gpu", GoCacheFrom: &lender}}
	cfg.Components["ui"] = ui
	return cfg
}

// A component job that borrows a Go job's cache restores that job's roots
// and entry, saves none, and an entry it saved before is stale.
func TestAComponentJobBorrowsTheCacheOfAGoJob(t *testing.T) {
	cfg := borrowing("ui/3")
	cfg.GoCacheRoots = map[Runner][]Target{X86_64: {target("lib:gates")}}
	if err := validate(cfg); err != nil {
		t.Fatal(err)
	}
	own := cacheEntry(1, "go-Linux-X64-ui-gpu-x86-64-100-1", 0)
	c := cfg.cachePlan([]CacheEntry{own}, mainRef, mainRef, testImports)
	if !reflect.DeepEqual(c.Stale, []CacheEntry{own}) {
		t.Errorf("stale = %v, want the entry the job no longer restores", c.Stale)
	}
	for _, f := range c.Fallbacks {
		if f == own.Key {
			t.Errorf("fallbacks = %v, want no Go job resting on a component job's entry", c.Fallbacks)
		}
	}
	borrowed := 0
	for _, m := range withCaches(plan(cfg, []string{"ui"}, everything, nil).Jobs, c) {
		if !m.GoCacheBorrowed {
			continue
		}
		borrowed++
		if m.ID != "ui-gpu-x86-64" || m.GoCacheBase != "go-ui-3-x86-64" || m.GoCacheGatesRoot != "go-lib-gates-x86-64" || m.GoCacheFallback != "" {
			t.Errorf("borrowing job = %+v, want ui's GPU job resting on lib's gates and ui/3's job", m)
		}
	}
	if borrowed != 1 {
		t.Errorf("%d jobs borrow a cache, want 1", borrowed)
	}
}

func TestValidateRefusesABorrowedCacheNoJobLends(t *testing.T) {
	for _, from := range []string{"ui/4", "polkit", "lib:race"} {
		cfg := borrowing(from)
		cfg.GoJobs = map[Runner][][]Target{X86_64: {{target("ui/3")}, {target("lib/1:race")}}}
		if err := validate(cfg); err == nil || !strings.Contains(err.Error(), "ui / GPU restores the Go build cache of "+from) {
			t.Errorf("a cache borrowed from %s validated: %v", from, err)
		}
	}
	cfg := groupedConfig
	cfg.Components = maps.Clone(cfg.Components)
	ui := cfg.Components["ui"]
	part := target("ui/1:race")
	ui.Jobs = []Job{{Name: "GPU", Runners: []Runner{X86_64}, Run: "just in ui gpu", GoCacheFrom: &part}}
	cfg.Components["ui"] = ui
	if err := validate(cfg); err == nil || !strings.Contains(err.Error(), "ui / GPU restores the Go build cache of ui/1:race") {
		t.Errorf("a cache borrowed from a job resting on its group's owner validated: %v", err)
	}
	cfg = borrowing("ui/3")
	ui = cfg.Components["ui"]
	ui.Jobs[0].AfterBuild = true
	cfg.Components["ui"] = ui
	if err := validate(cfg); err == nil || !strings.Contains(err.Error(), "whose jobs restore no Go job's cache") {
		t.Errorf("a job of a lane borrowing a cache validated: %v", err)
	}
}

func TestNoCacheIsStaleWhenThereAreNone(t *testing.T) {
	got := testConfig.cachePlan(nil, mainRef, mainRef, nil)
	data, err := json.Marshal(got.Stale)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "[]" {
		t.Errorf("stale encodes as %s, want []", data)
	}
}

func TestTheFallbackTheBaseAndTheRootsJoinOnlyTheirJobsMatrixEntries(t *testing.T) {
	p := plan(testConfig, []string{"lib", "ui"}, nil, nil)
	jobs := withCaches(p.Jobs, CachePlan{
		Fallbacks: map[string]string{"go-ui-3-x86-64": "go-Linux-X64-go-ui-4-x86-64-1-1"},
		Bases:     map[string]string{"go-lib-gates-x86-64": "go-ui-3-x86-64"},
		Roots:     map[string]map[Suite]string{"go-ui-1-ui-2-lib-race-x86-64": {GoGates: "go-lib-gates-x86-64", Race: "go-lib-race-x86-64"}},
	})
	for _, m := range jobs {
		data, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		hasFallback, hasBase := strings.Contains(string(data), `"go-cache-fallback"`), strings.Contains(string(data), `"go-cache-base"`)
		hasGatesRoot, hasRaceRoot := strings.Contains(string(data), `"go-cache-gates-root"`), strings.Contains(string(data), `"go-cache-race-root"`)
		if want := m.ID == "go-ui-1-ui-2-lib-race-x86-64"; hasGatesRoot != want || hasRaceRoot != want || want && (m.GoCacheGatesRoot != "go-lib-gates-x86-64" || m.GoCacheRaceRoot != "go-lib-race-x86-64") {
			t.Errorf("%s encodes as %s", m.ID, data)
		}
		if want := m.ID == "go-ui-3-x86-64"; hasFallback != want || want && m.GoCacheFallback != "go-Linux-X64-go-ui-4-x86-64-1-1" {
			t.Errorf("%s encodes as %s", m.ID, data)
		}
		if want := m.ID == "go-lib-gates-x86-64"; hasBase != want || want && m.GoCacheBase != "go-ui-3-x86-64" {
			t.Errorf("%s encodes as %s", m.ID, data)
		}
	}
	if p.Jobs[0].GoCacheFallback != "" || p.Jobs[0].GoCacheBase != "" || p.Jobs[0].GoCacheGatesRoot != "" || p.Jobs[0].GoCacheRaceRoot != "" {
		t.Error("withCaches changed the plan it was given")
	}
}

func TestCacheEntriesParseAsGitHubListsThem(t *testing.T) {
	data := `{"id":1,"key":"go-Linux-X64-go-ui-3-x86-64-100-1","ref":"refs/heads/main","created_at":"2026-12-04T12:11:26.142519Z"}
{"id":2,"key":"gomod-Linux-abc","ref":"refs/pull/7/merge","created_at":"2026-12-04T12:11:27Z"}
`
	got, err := parseCacheEntries([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Key != "go-Linux-X64-go-ui-3-x86-64-100-1" || got[1].Ref != "refs/pull/7/merge" || got[0].CreatedAt.Nanosecond() != 142519000 {
		t.Errorf("parsed %+v", got)
	}
	if got, err := parseCacheEntries(nil); err != nil || len(got) != 0 {
		t.Errorf("no entries parse as %v, %v", got, err)
	}
}

func TestACacheEntryThatIsIncompleteOrUnknownIsRefused(t *testing.T) {
	for _, data := range []string{
		`{"id":1,"key":"k","ref":"refs/heads/main"}`,
		`{"key":"k","ref":"refs/heads/main","created_at":"2026-12-04T12:11:27Z"}`,
		`{"id":1,"ref":"refs/heads/main","created_at":"2026-12-04T12:11:27Z"}`,
		`{"id":1,"key":"k","ref":"main","created_at":"2026-12-04T12:11:27Z"}`,
		`{"id":1,"key":"k","ref":"refs/heads/main","created_at":"2026-12-04T12:11:27Z","size_in_bytes":3}`,
		`[{"id":1}]`,
	} {
		if _, err := parseCacheEntries([]byte(data)); err == nil {
			t.Errorf("%s parses", data)
		}
	}
}

func TestOnlyARunOnTheDefaultBranchSavesAndDeletesCaches(t *testing.T) {
	own := cacheEntry(1, "go-Linux-X64-go-ui-3-x86-64-90-1", -10)
	stale := cacheEntry(2, "go-Linux-X64-go-gone-x86-64-80-1", -20)
	onMain := testConfig.cachePlan([]CacheEntry{own, stale}, mainRef, mainRef, nil)
	if !onMain.Save || !reflect.DeepEqual(onMain.Stale, []CacheEntry{stale}) {
		t.Errorf("a run on %s plans save %v and stale %v, want it to save and delete %s", mainRef, onMain.Save, onMain.Stale, stale.Key)
	}
	for _, ref := range []string{"refs/pull/7/merge", "refs/heads/flake-lock-update", "refs/tags/v0.5.3"} {
		entries := []CacheEntry{own, stale}
		for _, e := range []CacheEntry{own, stale} {
			e.ID += 10
			e.Ref = ref
			entries = append(entries, e)
		}
		got := testConfig.cachePlan(entries, ref, mainRef, nil)
		if got.Save || len(got.Stale) != 0 {
			t.Errorf("a run on %s plans save %v and stale %v, want it to save and delete nothing", ref, got.Save, got.Stale)
		}
		if !reflect.DeepEqual(got.Fallbacks, onMain.Fallbacks) {
			t.Errorf("a run on %s falls back to %v, want the default branch's %v", ref, got.Fallbacks, onMain.Fallbacks)
		}
	}
}

const (
	ownRepository  = "stubbedev/lys"
	forkRepository = "someone/lys"
)

func planForGitHub(t *testing.T, ref, headRepository string, token bool) (map[string]string, error) {
	t.Helper()
	dir := t.TempDir()
	caches := filepath.Join(dir, "caches.json")
	stale := `{"id":1,"key":"go-Linux-X64-go-no-such-job-x86-64-90-1","ref":"refs/pull/7/merge","created_at":"2026-12-04T12:11:27Z"}` + "\n"
	if err := os.WriteFile(caches, []byte(stale), 0o600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "output")
	if err := os.WriteFile(output, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"-github", "-all", "-caches", caches, "-cache-ref", ref, "-default-ref", mainRef, "-repository", ownRepository, "-head-repository", headRepository, "-cache-token=" + strconv.FormatBool(token)}
	if err := run(args, io.Discard, func(k string) string { return map[string]string{"GITHUB_OUTPUT": output}[k] }, noAPI); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	outputs := map[string]string{}
	for line := range strings.Lines(string(data)) {
		key, value, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "=")
		if !ok {
			t.Fatalf("output line %q is no key=value", line)
		}
		if _, twice := outputs[key]; twice {
			t.Fatalf("output %s is written twice", key)
		}
		outputs[key] = value
	}
	return outputs, nil
}

func TestAForkPullRequestsPlanForGitHubSavesDeletesAndPushesNothing(t *testing.T) {
	for _, tc := range []struct {
		ref, head  string
		token      bool
		save, push string
	}{
		{"refs/pull/7/merge", forkRepository, false, "false", "false"},
		{"refs/pull/7/merge", ownRepository, true, "false", "true"},
		{mainRef, ownRepository, true, "true", "true"},
	} {
		got, err := planForGitHub(t, tc.ref, tc.head, tc.token)
		if err != nil {
			t.Fatalf("plan on %s from %s: %v", tc.ref, tc.head, err)
		}
		want := map[string]string{"save-caches": tc.save, "stale-caches": "[]", "push-cache": tc.push}
		for key, value := range want {
			if got[key] != value {
				t.Errorf("the plan on %s from %s has %s=%s, want %s", tc.ref, tc.head, key, got[key], value)
			}
		}
		for _, key := range []string{"components", "shells", "builds", "jobs", "lanes", "packages"} {
			if got[key] == "" || got[key] == "null" {
				t.Errorf("the plan on %s from %s has no %s", tc.ref, tc.head, key)
			}
		}
	}
}

func TestAForkPullRequestsPlanPlansTheSameWorkAsTheRepositorysOwn(t *testing.T) {
	fork, err := planForGitHub(t, "refs/pull/7/merge", forkRepository, false)
	if err != nil {
		t.Fatal(err)
	}
	own, err := planForGitHub(t, "refs/pull/7/merge", ownRepository, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"components", "shells", "builds", "jobs", "lanes", "packages"} {
		if fork[key] != own[key] {
			t.Errorf("a fork's pull request plans %s %s, want the repository's own %s", key, fork[key], own[key])
		}
	}
}

func TestOnlyTheRepositorysOwnCommitsPushToTheBinaryCache(t *testing.T) {
	for _, tc := range []struct {
		head  string
		token bool
		want  bool
	}{
		{ownRepository, true, true},
		{forkRepository, false, false},
		{forkRepository, true, false},
	} {
		got, err := binaryCachePush(ownRepository, tc.head, tc.token)
		if err != nil || got != tc.want {
			t.Errorf("binaryCachePush(%s, %s, %v) = %v, %v, want %v", ownRepository, tc.head, tc.token, got, err, tc.want)
		}
	}
}

func TestTheRepositorysOwnRunWithoutTheTokenFailsItsPlan(t *testing.T) {
	if _, err := binaryCachePush(ownRepository, ownRepository, false); err == nil || !strings.Contains(err.Error(), "XILO_TOKEN is not set") {
		t.Errorf("binaryCachePush without the token on the repository's own run = %v, want XILO_TOKEN named as missing", err)
	}
	if _, err := planForGitHub(t, mainRef, ownRepository, false); err == nil || !strings.Contains(err.Error(), "XILO_TOKEN is not set") {
		t.Errorf("the plan on %s without the token = %v, want it refused naming XILO_TOKEN", mainRef, err)
	}
}

func noEnv(string) string { return "" }

func TestThePlanForGitHubWithoutGITHUB_OUTPUTSaysSo(t *testing.T) {
	caches := filepath.Join(t.TempDir(), "caches.json")
	if err := os.WriteFile(caches, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"-github", "-all", "-caches", caches, "-cache-ref", mainRef, "-default-ref", mainRef, "-repository", ownRepository, "-head-repository", ownRepository, "-cache-token"}
	if err := run(args, io.Discard, noEnv, noAPI); err == nil || !strings.Contains(err.Error(), "GITHUB_OUTPUT is not set") {
		t.Errorf("run(%v) without GITHUB_OUTPUT = %v, want it refused naming GITHUB_OUTPUT", args, err)
	}
}

func TestThePlanForGitHubNeedsTheCachesBothFullRefsAndBothRepositories(t *testing.T) {
	full := []string{"-caches", "c.json", "-cache-ref", mainRef, "-default-ref", mainRef, "-repository", ownRepository, "-head-repository", ownRepository, "-cache-token"}
	for _, args := range [][]string{
		{"-github"},
		{"-github", "-caches", "c.json"},
		{"-github", "-cache-ref", mainRef},
		{"-github", "-caches", "c.json", "-cache-ref", mainRef},
		{"-github", "-caches", "c.json", "-default-ref", mainRef},
		{"-github", "-caches", "c.json", "-cache-ref", mainRef, "-default-ref", mainRef},
		{"-github", "-caches", "c.json", "-cache-ref", mainRef, "-default-ref", mainRef, "-repository", ownRepository, "-head-repository", ownRepository},
		{"-github", "-caches", "c.json", "-cache-ref", mainRef, "-default-ref", mainRef, "-repository", ownRepository, "-cache-token"},
		full,
		{"-repository", ownRepository},
		{"-cache-token=false"},
	} {
		if err := run(args, io.Discard, noEnv, noAPI); err == nil || !strings.Contains(err.Error(), "go together") {
			t.Errorf("run(%v) = %v, want the flags refused together", args, err)
		}
	}
	for _, refs := range [][2]string{{"main", mainRef}, {mainRef, "main"}, {mainRef, "refs/heads/"}, {"refs//main", mainRef}, {"refs/heads", mainRef}} {
		args := []string{"-github", "-caches", "c.json", "-cache-ref", refs[0], "-default-ref", refs[1], "-repository", ownRepository, "-head-repository", ownRepository, "-cache-token"}
		if err := run(args, io.Discard, noEnv, noAPI); err == nil || !strings.Contains(err.Error(), "is no full ref") {
			t.Errorf("run(%v) = %v, want the ref refused", args, err)
		}
	}
	for _, repos := range [][2]string{{"", ownRepository}, {ownRepository, ""}, {"stubbedev", ownRepository}, {ownRepository, "/lys"}, {"stubbedev/", ownRepository}, {ownRepository, "a/b/c"}} {
		args := []string{"-github", "-caches", "c.json", "-cache-ref", mainRef, "-default-ref", mainRef, "-repository", repos[0], "-head-repository", repos[1], "-cache-token"}
		if err := run(args, io.Discard, noEnv, noAPI); err == nil || !strings.Contains(err.Error(), "is no repository") {
			t.Errorf("run(%v) = %v, want the repository refused", args, err)
		}
	}
}

func TestThePlanForGitHubNamesWhatThePackageAndGPUJobsRestore(t *testing.T) {
	outputs, err := planForGitHub(t, mainRef, ownRepository, true)
	if err != nil {
		t.Fatal(err)
	}
	const lender = "go-shell-4-gates-x86-64"
	if got := outputs["package-cache-root"]; got != strconv.Quote(lender) {
		t.Errorf("package-cache-root = %s, want shell's dist gate job, %q", got, lender)
	}
	var jobs []Matrix
	if err := json.Unmarshal([]byte(outputs["jobs"]), &jobs); err != nil {
		t.Fatal(err)
	}
	lenders := map[string]string{"ui-gpu-x86-64": lender, "ui-headless-x86-64": "go-ui-1-gates-login-gates-x86-64", "session-the-apps-in-one-session-x86-64": "go-calendar-contacts-x86-64"}
	for _, m := range jobs {
		from, borrows := lenders[m.ID]
		if m.GoCacheBorrowed != borrows || borrows && (m.GoCacheBase != from || m.GoCacheGatesRoot != "go-desktop-gates-x86-64") {
			t.Errorf("job %+v: only the jobs that borrow a cache have one, those of %v", m, lenders)
		}
		delete(lenders, m.ID)
	}
	if len(lenders) > 0 {
		t.Errorf("the plan has no jobs %v", lenders)
	}
}

func TestAJobRestoresWhatItsRaceRootLeavesOut(t *testing.T) {
	c := CachePlan{Roots: map[string]map[Suite]string{
		"shell":   {GoGates: "desktop-gates", Race: "desktop"},
		"desktop": {Race: "lib"},
	}}
	for id, want := range map[string]Matrix{
		"shell":   {ID: "shell", GoCacheGatesRoot: "desktop-gates", GoCacheRaceRoot: "desktop", GoCacheRaceFloor: "lib"},
		"desktop": {ID: "desktop", GoCacheRaceRoot: "lib"},
		"lib":     {ID: "lib"},
	} {
		if got := withCaches([]Matrix{{ID: id}}, c)[0]; got != want {
			t.Errorf("%s restores %+v, want %+v", id, got, want)
		}
	}
}
