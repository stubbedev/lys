package main

import (
	"bytes"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var gatesConfig = Config{
	ShardedGates: []string{"test"},
	StaticGates:  []string{"vet"},
	GateRunners:  map[Runner][]string{AArch64: {"test", "build"}},
	Components: map[string]Component{
		"a": {Gates: []string{"vet", "test", "build"}, Race: true, Shards: [][]ShardEntry{
			{{Package: "./x"}, selection("./h", "TestA", "TestB")},
			{selection("./h", "TestC")},
		}},
		"b": {Gates: []string{"vet", "test"}, Race: true},
		"c": {Gates: []string{"vet"}},
	},
}

func gateLines(t *testing.T, r Runner, specs ...string) []string {
	t.Helper()
	targets := make([]Target, len(specs))
	for i, s := range specs {
		targets[i] = target(s)
	}
	units, err := gatesConfig.gateUnits(targets, r)
	if err != nil {
		t.Fatalf("gateUnits(%v) on %s: %v", specs, r, err)
	}
	lines := make([]string, len(units))
	for i, u := range units {
		lines[i] = u.String()
	}
	return lines
}

func TestAShardedComponentRunsAsItsPartsAsCISplitsIt(t *testing.T) {
	parts := []string{
		"a/1 test packages - ./x",
		"a/1 test run ^(TestA|TestB)$ ./h",
		"a/1 race packages - ./x",
		"a/1 race run ^(TestA|TestB)$ ./h",
		"a/2 test run ^(TestC)$ ./h",
		"a/2 race run ^(TestC)$ ./h",
		"a/3 test rest - ./h ./x",
		"a/3 test skip ^(TestA|TestB|TestC)$ ./h",
		"a/3 build whole - -",
		"a/3 race rest - ./h ./x",
		"a/3 race skip ^(TestA|TestB|TestC)$ ./h",
		"a/4 vet whole - -",
	}
	if got := gateLines(t, X86_64, "a"); !slices.Equal(got, parts) {
		t.Fatalf("a on x86_64 runs\n%s\nwant its parts\n%s", strings.Join(got, "\n"), strings.Join(parts, "\n"))
	}
	var named []string
	for _, p := range []string{"a/1", "a/2", "a/3", "a/4"} {
		named = append(named, gateLines(t, X86_64, p)...)
	}
	if !slices.Equal(named, parts) {
		t.Errorf("a/1 to a/4 run\n%s\nwhich a alone does not:\n%s", strings.Join(named, "\n"), strings.Join(parts, "\n"))
	}
	race := []string{
		"a/1 race packages - ./x",
		"a/1 race run ^(TestA|TestB)$ ./h",
		"a/2 race run ^(TestC)$ ./h",
		"a/3 race rest - ./h ./x",
		"a/3 race skip ^(TestA|TestB|TestC)$ ./h",
	}
	if got := gateLines(t, X86_64, "a:race"); !slices.Equal(got, race) {
		t.Errorf("a:race runs\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(race, "\n"))
	}
}

func TestAShardedComponentRunsOnlyThePartsWithAGateOnItsRunner(t *testing.T) {
	want := []string{
		"a/1 test packages - ./x",
		"a/1 test run ^(TestA|TestB)$ ./h",
		"a/2 test run ^(TestC)$ ./h",
		"a/3 test rest - ./h ./x",
		"a/3 test skip ^(TestA|TestB|TestC)$ ./h",
		"a/3 build whole - -",
	}
	if got := gateLines(t, AArch64, "a:gates"); !slices.Equal(got, want) {
		t.Errorf("a:gates on aarch64 runs\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A shard that runs the rest of a package tests it with every test the
// other shards name skipped, and the part after the shards does not run
// it again: its shard parts carry every test the package declares.
func TestAShardRunningTheRestOfAPackageTestsWhatTheOtherPartsDoNot(t *testing.T) {
	cfg := Config{ShardedGates: []string{"test"}, Components: map[string]Component{
		"a": {Gates: []string{"vet", "test"}, Race: true, Shards: [][]ShardEntry{
			{selection("./h", "TestA")},
			{selection("./h", "TestB"), rest("./h")},
		}},
	}}
	var got []string
	for _, spec := range []string{"a/1", "a/2", "a/3"} {
		units, err := cfg.gateUnits([]Target{target(spec)}, X86_64)
		if err != nil {
			t.Fatalf("%s: %v", spec, err)
		}
		for _, u := range units {
			got = append(got, u.String())
		}
	}
	want := []string{
		"a/1 test run ^(TestA)$ ./h",
		"a/1 race run ^(TestA)$ ./h",
		"a/2 test run ^(TestB)$ ./h",
		"a/2 test skip ^(TestA)$ ./h",
		"a/2 race run ^(TestB)$ ./h",
		"a/2 race skip ^(TestA)$ ./h",
		"a/3 vet whole - -",
		"a/3 test rest - ./h",
		"a/3 race rest - ./h",
	}
	if !slices.Equal(got, want) {
		t.Errorf("a runs\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestEveryTestOfASplitPackageRunsInExactlyOneRacePart reads the tests
// each package a shard of ci/components.json splits by name declares and
// the race parts its component runs: every test runs in exactly one.
func TestEveryTestOfASplitPackageRunsInExactlyOneRacePart(t *testing.T) {
	cfg, err := load(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	split := 0
	for _, name := range slices.Sorted(maps.Keys(cfg.Components)) {
		c := cfg.Components[name]
		for _, pkg := range c.selectedPackages() {
			split++
			declared, err := testsIn(filepath.Join("..", "..", name, pkg))
			if err != nil {
				t.Fatal(err)
			}
			runs := map[string][]int{}
			for _, part := range cfg.running(c, Race, X86_64) {
				units, err := cfg.gateUnits([]Target{{Component: name, Part: part, Suite: Race}}, X86_64)
				if err != nil {
					t.Fatal(err)
				}
				for _, u := range units {
					if u.scope == scopeRest || !slices.Contains(u.list, pkg) {
						continue
					}
					switch u.scope {
					case scopeRun:
						for _, test := range patternTests(u.pattern) {
							runs[test] = append(runs[test], part)
						}
					case scopeSkip:
						skipped := map[string]bool{}
						for _, test := range patternTests(u.pattern) {
							skipped[test] = true
						}
						for test := range declared {
							if !skipped[test] {
								runs[test] = append(runs[test], part)
							}
						}
					default:
						t.Errorf("%s/%d runs %s whole, which its shards split by test", name, part, pkg)
					}
				}
			}
			for _, test := range slices.Sorted(maps.Keys(declared)) {
				if len(runs[test]) != 1 {
					t.Errorf("%s runs in parts %v of %s's race suite, want exactly one", test, runs[test], name)
				}
			}
			for test := range runs {
				if !declared[test] {
					t.Errorf("%s's shards name %s, which %s declares not", name, test, pkg)
				}
			}
		}
	}
	if split == 0 {
		t.Fatal("no shard of ci/components.json splits a package by test name")
	}
}

func patternTests(pattern string) []string {
	return strings.Split(strings.TrimSuffix(strings.TrimPrefix(pattern, "^("), ")$"), "|")
}

func TestAComponentWithoutShardsRunsEachRecipeWhole(t *testing.T) {
	want := []string{"b vet whole - -", "b test whole - -", "b race whole - -", "c vet whole - -"}
	if got := gateLines(t, X86_64, "b", "c"); !slices.Equal(got, want) {
		t.Errorf("b c runs %q, want %q", got, want)
	}
}

// TestARunnerWithoutARaceSuitePlansNoRaceUnit holds the suites a runner
// gates from to cfg.suites': x86_64 runs a component's race suite,
// aarch64 none, so aarch64 plans the gates it runs there and no race
// unit at all.
func TestARunnerWithoutARaceSuitePlansNoRaceUnit(t *testing.T) {
	withRace := []string{"b vet whole - -", "b test whole - -", "b race whole - -"}
	if got := gateLines(t, X86_64, "b"); !slices.Equal(got, withRace) {
		t.Errorf("b on x86_64, which runs its race suite, runs\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(withRace, "\n"))
	}
	withoutRace := []string{"b test whole - -"}
	if got := gateLines(t, AArch64, "b"); !slices.Equal(got, withoutRace) {
		t.Errorf("b on aarch64, which runs no race suite, runs\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(withoutRace, "\n"))
	}
	parts := []string{
		"a/1 test packages - ./x",
		"a/1 test run ^(TestA|TestB)$ ./h",
		"a/2 test run ^(TestC)$ ./h",
		"a/3 test rest - ./h ./x",
		"a/3 test skip ^(TestA|TestB|TestC)$ ./h",
		"a/3 build whole - -",
	}
	if got := gateLines(t, AArch64, "a"); !slices.Equal(got, parts) {
		t.Errorf("a on aarch64 runs\n%s\nwant its parts without the race units x86_64 adds\n%s", strings.Join(got, "\n"), strings.Join(parts, "\n"))
	}
	if units, err := gatesConfig.gateUnits([]Target{target("b:race")}, AArch64); err == nil {
		t.Errorf("b:race on aarch64 planned %v, though aarch64 runs no race suite", units)
	}
}

// TestARunnerPlansTheSuitesItRuns reads ci/components.json: a component
// with a race suite plans a race unit in every part of it on x86_64, and
// none on aarch64, where it plans every part of the gates it runs.
func TestARunnerPlansTheSuitesItRuns(t *testing.T) {
	cfg, err := load(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	raced, sharded := 0, 0
	for _, name := range slices.Sorted(maps.Keys(cfg.Components)) {
		c := cfg.Components[name]
		if len(cfg.suites(c, X86_64)) == 0 || len(cfg.suites(c, AArch64)) == 0 {
			continue
		}
		if c.Race {
			raced++
			units, err := cfg.gateUnits([]Target{{Component: name}}, X86_64)
			if err != nil {
				t.Fatalf("%s on x86_64: %v", name, err)
			}
			want := cfg.running(c, Race, X86_64)
			if len(want) == 0 {
				want = []int{0}
			}
			if got := unitParts(units, "race"); !slices.Equal(got, want) {
				t.Errorf("%s runs its race suite in parts %v on x86_64, want %v", name, got, want)
			}
		}
		units, err := cfg.gateUnits([]Target{{Component: name}}, AArch64)
		if err != nil {
			t.Fatalf("%s on aarch64: %v", name, err)
		}
		if got := unitParts(units, "race"); len(got) > 0 {
			t.Errorf("aarch64 runs no race suite, yet %s runs one in parts %v there", name, got)
		}
		if len(c.Shards) == 0 {
			continue
		}
		sharded++
		if got, want := unitParts(units, ""), cfg.running(c, GoGates, AArch64); !slices.Equal(got, want) {
			t.Errorf("%s runs the parts %v of the gates aarch64 runs, want %v", name, got, want)
		}
	}
	if raced < 2 || sharded < 2 {
		t.Fatalf("ci/components.json has %d components with a race suite and %d with shards, want every one of them planned here", raced, sharded)
	}
}

// unitParts are the parts of units that run recipe, every part when it is
// empty, and none of the units that run another one.
func unitParts(units []gateUnit, recipe string) []int {
	var parts []int
	for _, u := range units {
		if recipe == "" || u.recipe == recipe {
			parts = append(parts, u.target.Part)
		}
	}
	slices.Sort(parts)
	return slices.Compact(parts)
}

func TestGateTargetsThatRunNothingOrTwiceAreRefused(t *testing.T) {
	for _, tc := range []struct {
		specs []string
		r     Runner
		want  string
	}{
		{[]string{"nope"}, X86_64, "nope is no component of ci/components.json"},
		{[]string{"b/1"}, X86_64, "b/1 is no part of b, which has no shards"},
		{[]string{"a/5"}, X86_64, "a/5 is no part of a, which has parts 1 to 4 on x86_64"},
		{[]string{"a/4"}, AArch64, "a/4 is no part of a, which has parts 1 to 3 on aarch64"},
		{[]string{"a/4:race"}, X86_64, "a/4:race runs nothing, since a has no race to run on x86_64"},
		{[]string{"c:race"}, X86_64, "c:race runs nothing, since c has no race to run on x86_64"},
		{[]string{"c"}, AArch64, "c runs nothing, since c has no gates race to run on aarch64"},
		{[]string{"a", "a/2:race"}, X86_64, "a/2:race runs a/2 race a second time"},
		{[]string{"b:race", "b"}, X86_64, "b runs b race a second time"},
	} {
		targets := make([]Target, len(tc.specs))
		for i, s := range tc.specs {
			targets[i] = target(s)
		}
		units, err := gatesConfig.gateUnits(targets, tc.r)
		if err == nil || err.Error() != tc.want {
			t.Errorf("gateUnits(%v) on %s = %v, %v; want the error %q", tc.specs, tc.r, units, err, tc.want)
		}
	}
}

func TestTheRepositorysShardedComponentsRunAsTheirParts(t *testing.T) {
	cfg, err := load(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := writeGates(&out, cfg, X86_64, []string{"settings:race"}); err != nil {
		t.Fatal(err)
	}
	var targets []string
	for line := range strings.Lines(out.String()) {
		targets = append(targets, strings.Fields(line)[0])
	}
	targets = slices.Compact(targets)
	var want []string
	for _, part := range cfg.running(cfg.Components["settings"], Race, X86_64) {
		want = append(want, Target{Component: "settings", Part: part}.String())
	}
	if len(want) < 2 || !slices.Equal(targets, want) {
		t.Errorf("settings:race runs as %v, want its parts %v", targets, want)
	}
	for _, args := range [][]string{nil, {"settings/0"}} {
		if err := writeGates(&out, cfg, X86_64, args); err == nil {
			t.Errorf("-gates %v planned a run", args)
		}
	}
	if err := writeGates(&out, cfg, "riscv", []string{"settings"}); err == nil {
		t.Error("-gates riscv planned a run")
	}
}

// TestTheRepositorysShardPartsCarryWhatTheirShardsName reads the shards
// of ci/components.json itself: each part of a sharded component's suite
// runs exactly the packages its shard names, and no shard names a package
// another shard covers, which would test it twice.
func TestTheRepositorysShardPartsCarryWhatTheirShardsName(t *testing.T) {
	cfg, err := load(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	var sharded []string
	for _, name := range slices.Sorted(maps.Keys(cfg.Components)) {
		c := cfg.Components[name]
		if len(c.Shards) == 0 {
			continue
		}
		sharded = append(sharded, name)
		for _, r := range runners {
			for _, s := range cfg.suites(c, r) {
				running := cfg.running(c, s, r)
				units, err := cfg.gateUnits([]Target{{Component: name, Suite: s}}, r)
				if err != nil {
					t.Fatalf("%s:%s on %s: %v", name, s, r, err)
				}
				ran := map[int][]string{}
				for _, u := range units {
					if u.target.Part >= 1 && u.target.Part <= len(c.Shards) && slices.Contains(running, u.target.Part) {
						ran[u.target.Part] = append(ran[u.target.Part], u.list...)
					}
				}
				for i, shard := range c.Shards {
					if !slices.Contains(running, i+1) {
						continue
					}
					want := make([]string, len(shard))
					for j, e := range shard {
						want[j] = e.Package
					}
					slices.Sort(want)
					got := slices.Clone(ran[i+1])
					slices.Sort(got)
					got = slices.Compact(got)
					if !slices.Equal(got, want) {
						t.Errorf("%s/%d's %s suite on %s runs %v, want the packages its shard names, %v", name, i+1, s, r, got, want)
					}
				}
			}
		}
	}
	if len(sharded) < 2 {
		t.Fatalf("ci/components.json shards %v, want the components whose suites it splits", sharded)
	}
}
