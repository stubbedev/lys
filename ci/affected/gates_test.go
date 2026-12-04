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

// TestEveryTestOfASettingsRacePartRunsInExactlyOnePart reads the tests
// settings' package declares and the parts ci/components.json splits
// them into: every test runs in exactly one of them.
func TestEveryTestOfASettingsRacePartRunsInExactlyOnePart(t *testing.T) {
	cfg, err := load(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	const pkg = "./internal/settings"
	declared, err := testsIn(filepath.Join("..", "..", "settings", "internal", "settings"))
	if err != nil {
		t.Fatal(err)
	}
	shards := len(cfg.Components["settings"].Shards)
	runs := map[string][]int{}
	for _, part := range cfg.running(cfg.Components["settings"], Race, X86_64) {
		units, err := cfg.gateUnits([]Target{{Component: "settings", Part: part, Suite: Race}}, X86_64)
		if err != nil {
			t.Fatal(err)
		}
		for _, u := range units {
			if part > shards {
				if u.scope == scopeSkip && slices.Contains(u.list, pkg) {
					t.Errorf("settings/%d runs %s again after its shards do", part, pkg)
				}
				continue
			}
			if !slices.Contains(u.list, pkg) {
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
				t.Errorf("settings/%d runs %s whole, which its shards split by test", part, pkg)
			}
		}
	}
	for _, test := range slices.Sorted(maps.Keys(declared)) {
		if len(runs[test]) != 1 {
			t.Errorf("%s runs in parts %v of settings' race suite, want exactly one", test, runs[test])
		}
	}
	for test := range runs {
		if !declared[test] {
			t.Errorf("settings' shards name %s, which the package declares not", test)
		}
	}
	if len(declared) < 100 || shards < 3 {
		t.Fatalf("settings declares %d tests over %d shards, too few to split", len(declared), shards)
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
