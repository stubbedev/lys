package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/ci/internal/gograph"
)

type Runner string

const (
	X86_64  Runner = "x86_64"
	AArch64 Runner = "aarch64"
)

var runners = []Runner{X86_64, AArch64}

var goJobRunners = []Runner{AArch64, X86_64}

var runnerLabels = map[Runner]string{X86_64: "ubuntu-latest", AArch64: "ubuntu-24.04-arm"}

func (r Runner) known() bool {
	_, ok := runnerLabels[r]
	return ok
}

func (r Runner) label() string { return runnerLabels[r] }

func (r Runner) runs(m Matrix) bool { return m.Runner == r.label() }

const (
	vmRunner      = X86_64
	raceRunner    = X86_64
	packageRunner = X86_64
)

type Suite string

const (
	GoGates Suite = "gates"
	Race    Suite = "race"
)

var suites = []Suite{GoGates, Race}

func suiteNames(of []Suite) string {
	names := make([]string, len(of))
	for i, s := range of {
		names[i] = string(s)
	}
	return strings.Join(names, " ")
}

type Job struct {
	Name       string   `json:"name"`
	Runners    []Runner `json:"runners"`
	Run        string   `json:"run"`
	AfterBuild bool     `json:"after-build"`
	// Covers names the other components whose tests the job runs, so a
	// change affecting any of them runs it too.
	Covers []string `json:"covers"`
	// Shells names the components whose dev shells the job runs in, past
	// its own component's, the one it runs in whenever it has one.
	Shells []string `json:"shells"`
	// GoCacheFrom names, for a job that compiles only what a Go job on each
	// of its runners compiles, a target of that Go job: the job restores what
	// that one would and saves no Go build cache of its own.
	GoCacheFrom *Target `json:"go-cache-from"`
}

// devShell reports whether the component has a dev shell of its own: it has
// one exactly when it runs a Go gate, which `just in` runs in that shell, or
// ships a package, which `just packages` builds in it.
func (c Component) devShell() bool {
	return len(c.Gates) > 0 || c.Package
}

// runsFor reports whether the job of component name runs for a change
// affecting names: its own component's or one it covers.
func (j Job) runsFor(name string, names []string) bool {
	return slices.Contains(names, name) || slices.ContainsFunc(j.Covers, func(c string) bool { return slices.Contains(names, c) })
}

// jobComponents are the components whose jobs a change affecting names
// runs, sorted: each affected one, and each with a job covering one.
func (cfg Config) jobComponents(names []string) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(cfg.Components)) {
		if slices.Contains(names, name) || slices.ContainsFunc(cfg.Components[name].Jobs, func(j Job) bool { return j.runsFor(name, names) }) {
			out = append(out, name)
		}
	}
	return out
}

type Component struct {
	Paths      []string `json:"paths"`
	GoPackages string   `json:"go-packages"`
	Depends    []string `json:"depends"`
	AffectsAll bool     `json:"affects-all"`
	// Own are the paths of a component that affects all which only its own jobs,
	// and those covering it, read or run: a change to them affects it alone.
	Own     []string `json:"own"`
	Package bool     `json:"package"`
	Gates   []string `json:"gates"`
	Race    bool     `json:"race"`
	Jobs    []Job    `json:"jobs"`
	Checks  []Runner `json:"checks"`
	// NoOutputs says that the flake has no package of the component and no
	// check but VM ones, so a shared build has nothing of it to build.
	NoOutputs bool           `json:"no-outputs"`
	VMs       [][]string     `json:"vms"`
	Shards    [][]ShardEntry `json:"shards"`
}

type ShardEntry struct {
	Package string   `json:"package"`
	Tests   []string `json:"tests"`
	// Rest splits a package by test name the other way round: a shard
	// whose entry sets it runs every test the component's other shards
	// do not name, so the parts below the split and this one carry every
	// test the package declares.
	Rest bool `json:"rest"`
}

type Target struct {
	Component string
	Part      int
	Suite     Suite
}

type Config struct {
	Components   map[string]Component  `json:"components"`
	GateRunners  map[Runner][]string   `json:"gate-runners"`
	ShardedGates []string              `json:"sharded-gates"`
	StaticGates  []string              `json:"static-gates"`
	GoJobs       map[Runner][][]Target `json:"go-jobs"`
	// GoCacheRoots names, for each runner, suites of components whose Go
	// job's entry the runner's other Go jobs rest on, in the order they
	// are tried: a job running a root's suite of a component that imports
	// the root's component restores the entry of the first such root of
	// each suite first and leaves it out of its own. Each names a suite a Go job runs of that
	// component alone.
	GoCacheRoots map[Runner][]Target `json:"go-cache-roots"`
	// PackageInputs are the paths a packaged component's archive and
	// packages are built from, {component} standing for its name, past
	// what its dist recipe builds: its package jobs run only when a
	// change touches one of them or of those.
	PackageInputs []string `json:"package-inputs"`
	// RootReaders are the Go packages outside ci that find the repository's
	// root and read files there that their imports do not name, each with the
	// files of other components it reads: a change to those runs its component.
	// One that scans the whole module, ".", is run by a job covering every
	// component instead.
	RootReaders map[string][]string `json:"root-readers"`
	// IssueAreas are the issue forms' areas, which ci/issueforms reads
	// and checks; the plan takes nothing from them.
	IssueAreas json.RawMessage `json:"issue-areas"`
	// dist is what each packaged component's dist recipe builds from
	// beyond PackageInputs, as distInputs derives it: the Go packages
	// its binaries are, with their slash, and the environment files
	// they build in.
	dist map[string][]string
	// packageDependencies are, for each packaged component, the components
	// whose packages its own cannot be installed without: its package jobs
	// build and install those as well.
	packageDependencies map[string][]string
}

const componentPlaceholder = "{component}"

type Matrix struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Runner           string `json:"runner"`
	Run              string `json:"run"`
	KVM              bool   `json:"kvm"`
	UserNS           bool   `json:"userns"`
	GoCacheFallback  string `json:"go-cache-fallback,omitempty"`
	GoCacheBase      string `json:"go-cache-base,omitempty"`
	GoCacheGatesRoot string `json:"go-cache-gates-root,omitempty"`
	GoCacheRaceRoot  string `json:"go-cache-race-root,omitempty"`
	// GoCacheRaceFloor is the race root of the race root, whose entry that
	// one leaves out of its own.
	GoCacheRaceFloor string `json:"go-cache-race-floor,omitempty"`
	// GoCacheBorrowed says that the entries the others name hold what the
	// job compiles, so it saves none.
	GoCacheBorrowed bool `json:"go-cache-borrowed,omitempty"`
	// Timeout is the minutes the entry's build may take, past the build
	// stage's own for the entries that fit it.
	Timeout int `json:"timeout,omitempty"`
}

type Lane struct {
	Name  string   `json:"name"`
	Build Matrix   `json:"build"`
	Jobs  []Matrix `json:"jobs"`
}

type Plan struct {
	Components []string `json:"components"`
	Caches     []Matrix `json:"caches"`
	Shells     []Matrix `json:"shells"`
	Builds     []Matrix `json:"builds"`
	Jobs       []Matrix `json:"jobs"`
	Lanes      []Lane   `json:"lanes"`
	Packages   []string `json:"packages"`
}

func (e *ShardEntry) UnmarshalJSON(data []byte) error {
	if err := json.Unmarshal(data, &e.Package); err == nil {
		e.Tests = nil
		return nil
	}
	type selection ShardEntry
	var s selection
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return fmt.Errorf(`a shard entry is a package directory like "./internal/x" or {"package": "./internal/x", "tests": ["TestA"]}, not %s: %w`, data, err)
	}
	if s.Rest {
		if len(s.Tests) > 0 {
			return fmt.Errorf("the shard entry %s selects tests and the rest of %s, which are two parts of one package", data, s.Package)
		}
		if s.Package == "" {
			return fmt.Errorf("the shard entry %s runs the rest of no package", data)
		}
	} else if len(s.Tests) == 0 {
		return fmt.Errorf("the shard entry %s selects no test of %s, which a shard names alone to test all of it", data, s.Package)
	}
	*e = ShardEntry(s)
	return nil
}

func (t *Target) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("a Go job target is a string like wm/2:race, not %s: %w", data, err)
	}
	parsed, err := parseTarget(s)
	if err != nil {
		return err
	}
	*t = parsed
	return nil
}

func parseTarget(s string) (Target, error) {
	rest, suite, hasSuite := strings.Cut(s, ":")
	name, part, hasPart := strings.Cut(rest, "/")
	if name == "" {
		return Target{}, fmt.Errorf("the Go job target %q names no component", s)
	}
	t := Target{Component: name}
	if hasPart {
		n, err := strconv.Atoi(part)
		if err != nil || n < 1 || strconv.Itoa(n) != part {
			return Target{}, fmt.Errorf("the Go job target %q names part %q, which is no number from 1 up", s, part)
		}
		t.Part = n
	}
	if hasSuite {
		if !slices.Contains(suites, Suite(suite)) {
			return Target{}, fmt.Errorf("the Go job target %q names the suite %q, which is none of %s", s, suite, suiteNames(suites))
		}
		t.Suite = Suite(suite)
	}
	return t, nil
}

func (t Target) String() string {
	s := t.Component
	if t.Part > 0 {
		s += "/" + strconv.Itoa(t.Part)
	}
	if t.Suite != "" {
		s += ":" + string(t.Suite)
	}
	return s
}

func (t Target) on(r Runner) Target {
	if t.Suite == "" && r != raceRunner {
		t.Suite = GoGates
	}
	return t
}

func (cfg Config) gates(c Component, r Runner) []string {
	only, restricted := cfg.GateRunners[r]
	if !restricted {
		return c.Gates
	}
	return slices.DeleteFunc(slices.Clone(c.Gates), func(g string) bool { return !slices.Contains(only, g) })
}

func (cfg Config) suites(c Component, r Runner) []Suite {
	var s []Suite
	if len(cfg.gates(c, r)) > 0 {
		s = append(s, GoGates)
	}
	if c.Race && r == raceRunner {
		s = append(s, Race)
	}
	return s
}

func (cfg Config) static(gate string) bool {
	return slices.Contains(cfg.StaticGates, gate)
}

// parts is the parts of c's suite s on r: a component without shards has
// none, and so has a suite r does not run there.
func (cfg Config) parts(c Component, s Suite, r Runner) int {
	if len(c.Shards) == 0 || !slices.Contains(cfg.suites(c, r), s) {
		return 0
	}
	if s == GoGates && slices.ContainsFunc(cfg.gates(c, r), cfg.static) {
		return len(c.Shards) + 2
	}
	return len(c.Shards) + 1
}

// running is the parts of c's suite s on r that run something: every
// part of the race suite, and the parts of the gates suite partGates
// gives a gate.
func (cfg Config) running(c Component, s Suite, r Runner) []int {
	n := cfg.parts(c, s, r)
	var out []int
	for part := 1; part <= n; part++ {
		if s == Race || len(cfg.partGates(c, r, part)) > 0 {
			out = append(out, part)
		}
	}
	return out
}

// partGates is the gates of c that part runs on r: a part below the
// shards runs those sharded-gates splits, the part after them every
// other gate but the static ones, and the last part those.
func (cfg Config) partGates(c Component, r Runner, part int) []string {
	shards := len(c.Shards)
	return slices.DeleteFunc(slices.Clone(cfg.gates(c, r)), func(g string) bool {
		switch {
		case part <= shards:
			return !slices.Contains(cfg.ShardedGates, g)
		case part == shards+1:
			return cfg.static(g)
		default:
			return !cfg.static(g)
		}
	})
}

func (c Component) vmChecks(r Runner) []string {
	if r != vmRunner {
		return nil
	}
	return slices.Concat(c.VMs...)
}

func validate(cfg Config) error {
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(cfg.Components)) {
		c := cfg.Components[name]
		errs = append(errs, cfg.validateChecks(name, c)...)
		for _, p := range c.Paths {
			if base, ok := strings.CutPrefix(p, anywhere); ok {
				if _, err := path.Match(base, ""); err != nil || strings.Contains(base, "/") {
					errs = append(errs, fmt.Errorf("%s's path %q is no pattern of a base name", name, p))
				}
			}
		}
		for _, p := range c.Own {
			if !c.AffectsAll || !slices.ContainsFunc(c.Paths, func(of string) bool { return matches(of, p) }) {
				errs = append(errs, fmt.Errorf("%s's own path %q is in no path of its that affects all", name, p))
			}
		}
		for _, dep := range c.Depends {
			if _, ok := cfg.Components[dep]; !ok {
				errs = append(errs, fmt.Errorf("%s depends on %q, which is no component", name, dep))
			}
		}
		for _, j := range c.Jobs {
			if j.AfterBuild && len(c.VMs) == 0 {
				errs = append(errs, fmt.Errorf("%s / %s runs after its component's build, but %s has no VM checks and so no build of its own", name, j.Name, name))
			}
			if j.AfterBuild && slices.ContainsFunc(j.Runners, func(r Runner) bool { return r != vmRunner }) {
				errs = append(errs, fmt.Errorf("%s / %s runs after its component's build, which only %s has, yet runs on %v", name, j.Name, vmRunner, j.Runners))
			}
			if j.Name == "" {
				errs = append(errs, fmt.Errorf("%s has a job without a name", name))
			}
			if j.Run == "" {
				errs = append(errs, fmt.Errorf("%s / %s has no command", name, j.Name))
			}
			if len(j.Runners) == 0 {
				errs = append(errs, fmt.Errorf("%s / %s runs on no runner", name, j.Name))
			}
			for _, covered := range j.Covers {
				if _, ok := cfg.Components[covered]; !ok || covered == name {
					errs = append(errs, fmt.Errorf("%s / %s covers %q, which is no other component", name, j.Name, covered))
				}
			}
			for _, shell := range j.Shells {
				shelled, ok := cfg.Components[shell]
				switch {
				case !ok:
					errs = append(errs, fmt.Errorf("%s / %s runs in %q's dev shell, which is no component", name, j.Name, shell))
				case !shelled.devShell():
					errs = append(errs, fmt.Errorf("%s / %s runs in %q's dev shell, but %s runs no Go gate and so has none", name, j.Name, shell, shell))
				}
			}
			if j.GoCacheFrom != nil {
				for _, r := range j.Runners {
					if _, ok := cfg.goCacheLender(*j.GoCacheFrom, r); !ok {
						errs = append(errs, fmt.Errorf("%s / %s restores the Go build cache of %s, but no Go job on %s that owns its cache group runs it", name, j.Name, j.GoCacheFrom, r))
					}
				}
			}
			if j.AfterBuild && j.GoCacheFrom != nil {
				errs = append(errs, fmt.Errorf("%s / %s runs after its component's build, in its lane, whose jobs restore no Go job's cache", name, j.Name))
			}
			if j.AfterBuild && len(j.Covers) > 0 {
				errs = append(errs, fmt.Errorf("%s / %s runs after its component's build, in its lane, so it cannot cover others", name, j.Name))
			}
			for _, r := range j.Runners {
				if !r.known() {
					errs = append(errs, fmt.Errorf("%s / %s runs on %q, which is no runner", name, j.Name, r))
				}
			}
		}
		for i, group := range c.VMs {
			if len(group) == 0 {
				errs = append(errs, fmt.Errorf("%s's VM job %d runs no VM check", name, i+1))
			}
			for _, vm := range group {
				if !strings.HasPrefix(vm, name+"-") {
					errs = append(errs, fmt.Errorf("%s runs VM check %q, which is not %s's", name, vm, name))
				}
			}
		}
		errs = append(errs, validateShards(name, c, cfg.ShardedGates)...)
	}
	errs = append(errs, validateGateRunners(cfg)...)
	errs = append(errs, validateStaticGates(cfg)...)
	errs = append(errs, validateGoJobs(cfg)...)
	errs = append(errs, validateCacheRoots(cfg)...)
	errs = append(errs, validatePackageInputs(cfg)...)
	return errors.Join(errs...)
}

func (cfg Config) validateChecks(name string, c Component) []error {
	var errs []error
	if c.NoOutputs && (c.Package || len(c.Checks) > 0) {
		errs = append(errs, fmt.Errorf("%s has no-outputs, yet a package or checks", name))
	}
	for _, r := range c.Checks {
		switch {
		case !r.known():
			errs = append(errs, fmt.Errorf("%s builds its checks on %q, which is no runner", name, r))
		case len(c.vmChecks(r)) > 0:
			errs = append(errs, fmt.Errorf("%s builds its checks on %s, where its lane's build builds them already", name, r))
		case len(cfg.suites(c, r)) > 0:
			errs = append(errs, fmt.Errorf("%s builds its checks on %s, where the shared build builds them already for its Go suites", name, r))
		}
	}
	return errs
}

// validatePackageInputs requires go.mod among the package inputs of a
// repository with packages, since a run of every component plans its
// packages through a change to go.mod, and every input to name a path.
func validatePackageInputs(cfg Config) []error {
	var errs []error
	if slices.ContainsFunc(slices.Collect(maps.Values(cfg.Components)), func(c Component) bool { return c.Package }) && !slices.Contains(cfg.PackageInputs, "go.mod") {
		errs = append(errs, errors.New("package-inputs lacks go.mod, through which a run of every component builds every package"))
	}
	for _, input := range cfg.PackageInputs {
		if strings.TrimSpace(input) == "" || strings.HasPrefix(input, "/") {
			errs = append(errs, fmt.Errorf("package-inputs names %q, which is no path under the repository", input))
		}
	}
	return errs
}

func validateGateRunners(cfg Config) []error {
	var errs []error
	known := map[string]bool{}
	for _, c := range cfg.Components {
		for _, g := range c.Gates {
			known[g] = true
		}
	}
	for _, r := range slices.Sorted(maps.Keys(cfg.GateRunners)) {
		if !r.known() {
			errs = append(errs, fmt.Errorf("gate-runners names %q, which is no runner", r))
		}
		if len(cfg.GateRunners[r]) == 0 {
			errs = append(errs, fmt.Errorf("gate-runners lets %s run no gate", r))
		}
		for _, g := range cfg.GateRunners[r] {
			if !known[g] {
				errs = append(errs, fmt.Errorf("gate-runners lets %s run %q, which is no component's gate", r, g))
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(cfg.Components)) {
		for _, g := range cfg.Components[name].Gates {
			if !slices.ContainsFunc(runners, func(r Runner) bool { return slices.Contains(cfg.gates(cfg.Components[name], r), g) }) {
				errs = append(errs, fmt.Errorf("%s's gate %s runs on no runner", name, g))
			}
		}
	}
	return errs
}

func validateStaticGates(cfg Config) []error {
	var errs []error
	for _, g := range cfg.StaticGates {
		if !slices.ContainsFunc(slices.Collect(maps.Values(cfg.Components)), func(c Component) bool { return slices.Contains(c.Gates, g) }) {
			errs = append(errs, fmt.Errorf("static-gates names %q, which is no component's gate", g))
		}
		if slices.Contains(cfg.ShardedGates, g) {
			errs = append(errs, fmt.Errorf("static-gates names %q, which sharded-gates splits by package, so it would run in every part and in the static one", g))
		}
	}
	return errs
}

var testName = regexp.MustCompile(`^Test(?:[A-Z0-9_][A-Za-z0-9_]*)?$`)

func validateShards(name string, c Component, shardedGates []string) []error {
	if len(c.Shards) == 0 {
		return nil
	}
	var errs []error
	if len(shardedGates) == 0 {
		errs = append(errs, fmt.Errorf("%s has shards, but sharded-gates names no gate a shard splits", name))
	} else if !slices.ContainsFunc(c.Gates, func(g string) bool { return slices.Contains(shardedGates, g) }) && !c.Race {
		errs = append(errs, fmt.Errorf("%s has shards but neither a %s gate nor a race suite to split", name, strings.Join(shardedGates, " or ")))
	}
	whole := map[string]int{}
	rest := map[string]int{}
	tests := map[string]bool{}
	for i, shard := range c.Shards {
		if len(shard) == 0 {
			errs = append(errs, fmt.Errorf("%s shard %d names no packages", name, i+1))
		}
		selected := map[string]bool{}
		for _, e := range shard {
			if !strings.HasPrefix(e.Package, "./") || e.Package == "./..." {
				errs = append(errs, fmt.Errorf("%s shard %d names %q, which is no package directory under %s/", name, i+1, e.Package, name))
			}
			if len(e.Tests) == 0 {
				if e.Rest {
					if _, ok := rest[e.Package]; ok {
						errs = append(errs, fmt.Errorf("%s runs the rest of %q in two shards", name, e.Package))
					}
					rest[e.Package] = i + 1
					continue
				}
				if _, ok := whole[e.Package]; ok {
					errs = append(errs, fmt.Errorf("%s names %q in two shards", name, e.Package))
				}
				whole[e.Package] = i + 1
				continue
			}
			if _, recursive := gograph.Subtree(e.Package); recursive {
				errs = append(errs, fmt.Errorf("%s shard %d selects tests of %q, which is no single package", name, i+1, e.Package))
			}
			if selected[e.Package] {
				errs = append(errs, fmt.Errorf("%s shard %d selects tests of %q twice", name, i+1, e.Package))
			}
			selected[e.Package] = true
			for _, test := range e.Tests {
				if !testName.MatchString(test) {
					errs = append(errs, fmt.Errorf("%s shard %d selects %q of %s, which is no test function's name", name, i+1, test, e.Package))
				}
				if tests[e.Package+" "+test] {
					errs = append(errs, fmt.Errorf("%s selects %s's %s twice", name, e.Package, test))
				}
				tests[e.Package+" "+test] = true
			}
		}
	}
	for _, pkg := range slices.Sorted(maps.Keys(rest)) {
		if !slices.ContainsFunc(c.Shards, func(shard []ShardEntry) bool {
			return slices.ContainsFunc(shard, func(e ShardEntry) bool { return e.Package == pkg && len(e.Tests) > 0 })
		}) {
			errs = append(errs, fmt.Errorf("%s runs the rest of %s in shard %d, but no shard names tests of it, which the package alone names", name, pkg, rest[pkg]))
		}
	}
	for _, pkg := range c.selectedPackages() {
		for _, w := range slices.Sorted(maps.Keys(whole)) {
			if gograph.Matches(w, pkg) {
				errs = append(errs, fmt.Errorf("%s tests %s whole as %s in one shard and by test name in another", name, pkg, w))
			}
		}
	}
	for _, pkg := range slices.Sorted(maps.Keys(whole)) {
		for _, w := range slices.Sorted(maps.Keys(whole)) {
			if w != pkg && whole[w] != whole[pkg] && gograph.Matches(w, pkg) {
				errs = append(errs, fmt.Errorf("%s names %s whole in shard %d, which shard %d's %s covers", name, pkg, whole[pkg], whole[w], w))
			}
		}
	}
	return errs
}

func (c Component) selectedPackages() []string {
	return c.shardPackages(func(e ShardEntry) bool { return len(e.Tests) > 0 || e.Rest })
}

// restPackages are the packages a shard runs the rest of, as sorted
// package directories.
func (c Component) restPackages() []string {
	return c.shardPackages(func(e ShardEntry) bool { return e.Rest })
}

func (c Component) shardPackages(keep func(ShardEntry) bool) []string {
	var pkgs []string
	for _, shard := range c.Shards {
		for _, e := range shard {
			if keep(e) {
				pkgs = append(pkgs, e.Package)
			}
		}
	}
	slices.Sort(pkgs)
	return slices.Compact(pkgs)
}

// namedTests are the tests the shards other than shard name of pkg, in
// the order they name them.
func (c Component) namedTests(pkg string, shard int) []string {
	var tests []string
	for i, s := range c.Shards {
		if i == shard {
			continue
		}
		for _, e := range s {
			if e.Package == pkg && !e.Rest {
				tests = append(tests, e.Tests...)
			}
		}
	}
	return tests
}

type suiteOf struct {
	component string
	suite     Suite
}

func validateGoJobs(cfg Config) []error {
	var errs []error
	for _, r := range slices.Sorted(maps.Keys(cfg.GoJobs)) {
		if !r.known() {
			errs = append(errs, fmt.Errorf("go-jobs runs on %q, which is no runner", r))
		}
	}
	split := map[string]bool{}
	for _, r := range runners {
		covered := map[suiteOf][]Target{}
		for i, job := range cfg.GoJobs[r] {
			if len(job) == 0 {
				errs = append(errs, fmt.Errorf("go-jobs job %d on %s names no target", i+1, r))
			}
			for _, t := range job {
				c, ok := cfg.Components[t.Component]
				if !ok {
					errs = append(errs, fmt.Errorf("go-jobs on %s names %s, which is no component", r, t))
					continue
				}
				if t.Part > 0 && len(c.Shards) == 0 {
					errs = append(errs, fmt.Errorf("go-jobs on %s names %s, but %s has no parts", r, t, t.Component))
					continue
				}
				have := cfg.suites(c, r)
				if t.Suite != "" && !slices.Contains(have, t.Suite) || len(have) == 0 {
					errs = append(errs, fmt.Errorf("go-jobs on %s names %s, but %s runs no such suite on %s", r, t, t.Component, r))
					continue
				}
				named := slices.DeleteFunc(slices.Clone(have), func(s Suite) bool { return t.Suite != "" && t.Suite != s })
				runs := slices.DeleteFunc(slices.Clone(named), func(s Suite) bool { return t.Part > cfg.parts(c, s, r) })
				if len(runs) == 0 {
					errs = append(errs, fmt.Errorf("go-jobs on %s names %s, but %s", r, t, cfg.partsOfSuites(t.Component, c, named, r)))
					continue
				}
				runs = slices.DeleteFunc(runs, func(s Suite) bool { return t.Part > 0 && !slices.Contains(cfg.running(c, s, r), t.Part) })
				if len(runs) == 0 {
					errs = append(errs, fmt.Errorf("go-jobs on %s names %s, but %s/%d runs none of %s's gates on %s", r, t, t.Component, t.Part, t.Component, r))
					continue
				}
				if t.Part > 0 {
					split[t.Component] = true
				}
				for _, s := range runs {
					covered[suiteOf{t.Component, s}] = append(covered[suiteOf{t.Component, s}], t)
				}
			}
		}
		for _, name := range slices.Sorted(maps.Keys(cfg.Components)) {
			c := cfg.Components[name]
			for _, s := range cfg.suites(c, r) {
				if err := coverage(r, suiteOf{name, s}, cfg.running(c, s, r), covered[suiteOf{name, s}]); err != nil {
					errs = append(errs, err)
				}
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(cfg.Components)) {
		if len(cfg.Components[name].Shards) > 0 && !split[name] {
			errs = append(errs, fmt.Errorf("%s has shards, but no Go job runs one of its parts", name))
		}
	}
	return errs
}

func validateCacheRoots(cfg Config) []error {
	var errs []error
	for _, r := range slices.Sorted(maps.Keys(cfg.GoCacheRoots)) {
		if !r.known() {
			errs = append(errs, fmt.Errorf("go-cache-roots names %q, which is no runner", r))
			continue
		}
		groups := map[string]bool{}
		for _, job := range cfg.GoJobs[r] {
			groups[cfg.cacheGroup(job, r)] = true
		}
		seen := map[Target]bool{}
		for _, root := range cfg.GoCacheRoots[r] {
			c, ok := cfg.Components[root.Component]
			switch {
			case !ok:
				errs = append(errs, fmt.Errorf("go-cache-roots on %s names %s, which is no component", r, root))
			case root.Part > 0 || root.Suite == "":
				errs = append(errs, fmt.Errorf("go-cache-roots on %s names %s, not a component's suite such as lib:race", r, root))
			case !slices.Contains(cfg.suites(c, r), root.Suite):
				errs = append(errs, fmt.Errorf("go-cache-roots on %s names %s, but %s runs no such suite on %s", r, root, root.Component, r))
			case !groups[cfg.cacheGroup([]Target{root}, r)]:
				errs = append(errs, fmt.Errorf("go-cache-roots on %s names %s, but no Go job on %s runs it without other suites or components", r, root, r))
			case seen[root]:
				errs = append(errs, fmt.Errorf("go-cache-roots on %s names %s twice", r, root))
			}
			seen[root] = true
		}
	}
	return errs
}

func coverage(r Runner, of suiteOf, every []int, targets []Target) error {
	parts := make([]int, len(targets))
	for i, t := range targets {
		parts[i] = t.Part
	}
	slices.Sort(parts)
	if slices.Equal(parts, []int{0}) || len(every) > 0 && slices.Equal(parts, every) {
		return nil
	}
	if len(targets) == 0 {
		return fmt.Errorf("%s's %s suite runs in no Go job on %s", of.component, of.suite, r)
	}
	names := make([]string, len(targets))
	for i, t := range targets {
		names[i] = t.String()
	}
	return fmt.Errorf("%s's %s suite runs on %s as %s, not once whole or once in each of its %s", of.component, of.suite, r, strings.Join(names, ", "), runningParts(every))
}

func runningParts(every []int) string {
	if len(every) == 0 {
		return "no parts"
	}
	if every[0] == 1 && every[len(every)-1] == len(every) {
		return partsOf(len(every))
	}
	named := make([]string, len(every))
	for i, part := range every {
		named[i] = strconv.Itoa(part)
	}
	return "parts " + strings.Join(named, ", ")
}

func partsOf(n int) string {
	if n == 0 {
		return "no parts"
	}
	return fmt.Sprintf("parts 1 to %d", n)
}

func (cfg Config) partsOfSuites(name string, c Component, suites []Suite, r Runner) string {
	described := make([]string, len(suites))
	for i, s := range suites {
		described[i] = fmt.Sprintf("%s's %s suite has %s on %s", name, s, partsOf(cfg.parts(c, s, r)), r)
	}
	return strings.Join(described, " and ")
}

func owns(name string, c Component, file string) bool {
	return strings.HasPrefix(file, name+"/") || slices.ContainsFunc(c.Paths, func(p string) bool { return matches(p, file) })
}

// ownFile reports whether file is one only its component's jobs read.
func ownFile(components map[string]Component, file string) bool {
	for _, c := range components {
		if slices.ContainsFunc(c.Own, func(p string) bool { return matches(p, file) }) {
			return true
		}
	}
	return false
}

func affected(components map[string]Component, imports map[string][]string, changed, goPackages []string) []string {
	hit := map[string]bool{}
	for _, file := range changed {
		for name, c := range components {
			switch {
			case file == c.GoPackages:
				hit[name] = true
			case owns(name, c, file):
				if c.AffectsAll {
					return slices.Sorted(maps.Keys(components))
				}
				hit[name] = true
			}
		}
	}
	for _, dir := range goPackages {
		name := componentOfDir(dir)
		if _, ok := components[name]; ok {
			hit[name] = true
		}
	}
	for grew := true; grew; {
		grew = false
		for name, c := range components {
			if hit[name] {
				continue
			}
			if slices.ContainsFunc(append(slices.Clone(c.Depends), imports[name]...), func(d string) bool { return hit[d] }) {
				hit[name], grew = true, true
			}
		}
	}
	return slices.Sorted(maps.Keys(hit))
}

func componentOfDir(dir string) string {
	name, _, _ := strings.Cut(dir, "/")
	return name
}

// packageChange are the package directories whose entries of the Go package
// graph changed: in their tests alone, in the packages they import, or in more.
type packageChange struct{ tested, imported, built []string }

// changedGoPackages compares two versions of the graph at path. An import from
// outside the standard library counts as more even where only a test has it,
// since nix/go.nix compiles those for every package, and so does an embedded
// file and a package that is gone.
func changedGoPackages(path string, old, current []byte) (packageChange, error) {
	before, err := gograph.Parse(path+" at the base", old)
	if err != nil {
		return packageChange{}, err
	}
	after, err := gograph.Parse(path+" at HEAD", current)
	if err != nil {
		return packageChange{}, err
	}
	outside := func(p gograph.Package) []string {
		return slices.DeleteFunc(slices.Concat(p.External, p.TestExternal), func(imported string) bool {
			host, _, _ := strings.Cut(imported, "/")
			return !strings.Contains(host, ".")
		})
	}
	var c packageChange
	for _, dir := range slices.Sorted(maps.Keys(after)) {
		was, known := before[dir]
		is := after[dir]
		switch {
		case known && reflect.DeepEqual(was, is):
		case !slices.Equal(was.Embeds, is.Embeds) || !slices.Equal(outside(was), outside(is)):
			c.built = append(c.built, dir)
		case known && slices.Equal(was.Imports, is.Imports) && slices.Equal(was.External, is.External):
			c.tested = append(c.tested, dir)
		default:
			c.imported = append(c.imported, dir)
		}
	}
	for _, dir := range slices.Sorted(maps.Keys(before)) {
		if _, ok := after[dir]; !ok {
			c.built = append(c.built, dir)
		}
	}
	return c, nil
}

// anywhere begins a path that names a file by its base name in any
// directory: **/*.nix.
const anywhere = "**/"

func matches(pattern, file string) bool {
	if base, ok := strings.CutPrefix(pattern, anywhere); ok {
		matched, _ := path.Match(base, path.Base(file))
		return matched
	}
	if strings.HasSuffix(pattern, "/") {
		return strings.HasPrefix(file, pattern)
	}
	return file == pattern
}

// packaged reports whether a change to changed rebuilds the archive and
// packages of the packaged component name, or of one they depend on.
func (cfg Config) packaged(name string, changed []string) bool {
	if !cfg.Components[name].Package {
		return false
	}
	return slices.ContainsFunc(append([]string{name}, cfg.packageDependencies[name]...), func(built string) bool {
		inputs := slices.Concat(cfg.dist[built], cfg.PackageInputs)
		return slices.ContainsFunc(inputs, func(input string) bool {
			path := strings.ReplaceAll(input, componentPlaceholder, built)
			return slices.ContainsFunc(changed, func(file string) bool { return matches(path, file) })
		})
	})
}

// maxPackaged is how many components one package job takes, unless more
// share a dependency. All sixteen in one would come near the job's ten
// minutes, and each job more pays its runner, dev shell and distributions'
// tools again.
const maxPackaged = 6

// packageJobs are the components names one package job each builds, the largest
// job first. Components whose packages need a common component, one the other or
// both a third, share a job, so no two jobs build one component.
func (cfg Config) packageJobs(names []string) [][]string {
	type group struct{ names, built []string }
	var groups []group
	for _, name := range names {
		joined := group{names: []string{name}, built: append([]string{name}, cfg.packageDependencies[name]...)}
		groups = slices.DeleteFunc(groups, func(g group) bool {
			if !slices.ContainsFunc(g.built, func(b string) bool { return slices.Contains(joined.built, b) }) {
				return false
			}
			joined.names = append(joined.names, g.names...)
			joined.built = append(joined.built, g.built...)
			return true
		})
		groups = append(groups, joined)
	}
	largest := func(a, b []string) int { return cmp.Or(cmp.Compare(len(b), len(a)), slices.Compare(a, b)) }
	for i := range groups {
		slices.Sort(groups[i].names)
	}
	slices.SortFunc(groups, func(a, b group) int { return largest(a.names, b.names) })
	jobs := make([][]string, (len(names)+maxPackaged-1)/maxPackaged)
	for _, g := range groups {
		smallest := 0
		for i := range jobs {
			if len(jobs[i]) < len(jobs[smallest]) {
				smallest = i
			}
		}
		jobs[smallest] = append(jobs[smallest], g.names...)
	}
	jobs = slices.DeleteFunc(jobs, func(job []string) bool { return len(job) == 0 })
	for _, job := range jobs {
		slices.Sort(job)
	}
	slices.SortFunc(jobs, largest)
	return jobs
}

// packageShell is the component whose dev shell a package job builds every
// archive in, package.yml's first one.
func packageShell(job []string) string { return job[0] }

// withoutDailyWork is cfg without what the daily run does for every push since
// the one before: the VM checks, the jobs after their builds, and the archives
// and distribution packages. A component that loses its lane so builds its Nix
// package and checks in the shared build, for the binary cache.
func (cfg Config) withoutDailyWork() Config {
	components := maps.Clone(cfg.Components)
	for name, c := range components {
		c.VMs = nil
		c.Package = false
		c.Jobs = slices.DeleteFunc(slices.Clone(c.Jobs), func(j Job) bool { return j.AfterBuild })
		components[name] = c
	}
	cfg.Components = components
	return cfg
}

// plan is the work of a change to the files changed that affects the components
// names, without what done holds. What only feeds other work stays with it: a
// lane's build with its jobs, a component's shared build with its further jobs
// and a dev shell with every job that runs in it.
func plan(cfg Config, names, changed []string, done passed) Plan {
	p := Plan{Components: names, Caches: []Matrix{}, Shells: []Matrix{}, Builds: []Matrix{}, Jobs: []Matrix{}, Lanes: []Lane{}, Packages: []string{}}
	shells := map[Runner][]string{}
	for _, name := range names {
		if cfg.packaged(name, changed) && !done.holds(name, packageRunner, packageStage) {
			p.Packages = append(p.Packages, name)
		}
		if l, ok := lane(name, cfg.Components[name]); ok {
			built := done[unit(shown(l.Build.Name, name, buildStage))]
			l.Jobs = slices.DeleteFunc(l.Jobs, func(m Matrix) bool { return done[unit(shown(m.Name, name, laneRunStage))] })
			if !built || len(l.Jobs) > 0 {
				p.Lanes = append(p.Lanes, l)
			}
		}
	}
	for _, job := range cfg.packageJobs(p.Packages) {
		shells[packageRunner] = append(shells[packageRunner], packageShell(job))
	}
	further := map[Runner][]string{}
	for _, r := range runners {
		for _, name := range cfg.jobComponents(names) {
			c := cfg.Components[name]
			for _, j := range c.Jobs {
				if j.AfterBuild || !slices.Contains(j.Runners, r) || !j.runsFor(name, names) {
					continue
				}
				m := componentJob(name, j, r)
				if done[unit(shown(m.Name, jobStage))] {
					continue
				}
				p.Jobs = append(p.Jobs, m)
				further[r] = append(further[r], name)
				shells[r] = append(shells[r], j.Shells...)
				if c.devShell() {
					shells[r] = append(shells[r], name)
				}
			}
		}
	}
	for _, r := range goJobRunners {
		for _, job := range cfg.GoJobs[r] {
			left := slices.DeleteFunc(slices.Clone(job), func(t Target) bool {
				return !slices.Contains(names, t.Component) || done.holds(goJobName+t.on(r).String(), r, jobStage)
			})
			if len(left) == 0 {
				continue
			}
			p.Jobs = append(p.Jobs, goJob(job, left, r))
			for _, t := range left {
				shells[r] = append(shells[r], t.Component)
			}
		}
	}
	for _, r := range runners {
		built := func(name string) bool {
			return done.holds(name, r, buildStage) && !slices.Contains(further[r], name)
		}
		p.Builds = append(p.Builds, sharedBuilds(slices.DeleteFunc(cfg.sharedComponents(names, r), built), r)...)
		if len(shells[r]) > 0 {
			slices.Sort(shells[r])
			p.Shells = append(p.Shells, shellBuild(slices.Compact(shells[r]), r))
		}
		if c, ok := caches(p, r); ok {
			p.Caches = append(p.Caches, c)
		}
	}
	return p
}

// caches is the stage that builds the Go build caches r's jobs compile
// against, before any of them starts: a change to go.mod empties them, and
// the lane builds cannot pay that cold path each. It runs wherever the plan
// compiles Go, which is every job but the VM ones, and takes longer than
// another build entry: its cold path measured 2m56s to 6m58s locally on eight
// cores, against the six minutes every other entry gets.
func caches(p Plan, r Runner) (Matrix, bool) {
	if !slices.ContainsFunc(p.Jobs, r.runs) && !slices.ContainsFunc(p.Shells, r.runs) && !slices.ContainsFunc(p.Builds, r.runs) &&
		!slices.ContainsFunc(p.Lanes, func(l Lane) bool { return r.runs(l.Build) }) {
		return Matrix{}, false
	}
	m := matrix("caches", "Go build caches", r, "just build-caches")
	m.Timeout = 9
	return m, true
}

func lane(name string, c Component) (Lane, bool) {
	vms := c.vmChecks(vmRunner)
	if len(vms) == 0 {
		return Lane{}, false
	}
	l := Lane{Name: name, Build: build([]string{name}, vms, vmRunner), Jobs: []Matrix{}}
	for _, group := range c.VMs {
		m := matrix(strings.Join(group, " "), strings.Join(group, " + "), vmRunner, "just vm-checks "+strings.Join(group, " "))
		m.KVM = true
		l.Jobs = append(l.Jobs, m)
	}
	for _, j := range c.Jobs {
		if j.AfterBuild {
			l.Jobs = append(l.Jobs, componentJob(name, j, vmRunner))
		}
	}
	return l, true
}

func componentJob(name string, j Job, r Runner) Matrix {
	m := matrix(name+"-"+j.Name, name+" / "+j.Name, r, j.Run)
	m.GoCacheBorrowed = j.GoCacheFrom != nil
	return m
}

func shellBuild(components []string, r Runner) Matrix {
	named := strings.Join(components, " ")
	return matrix("shells "+named, "dev shells", r, "just build-shells "+named)
}

// goJob runs the targets left of job, under the id of the whole job, whose Go
// build cache it keeps.
func goJob(job, left []Target, r Runner) Matrix {
	run := make([]string, len(left))
	for i, t := range left {
		run[i] = t.on(r).String()
	}
	targets := strings.Join(run, " ")
	m := matrix(goJobKey(job), goJobName+targets, r, "just gates "+targets)
	m.UserNS = true
	return m
}

// goJobPrefix begins the id of every Go job, and of no component's own job.
const goJobPrefix = "go-"

func goJobKey(job []Target) string {
	all := make([]string, len(job))
	for i, t := range job {
		all[i] = t.String()
	}
	return goJobPrefix + strings.Join(all, " ")
}

func goJobID(job []Target, r Runner) string {
	return matrixID(goJobKey(job), r)
}

// maxShared is how many components one shared build takes. Nix evaluates each
// of them before it builds any: eleven, with login, shell and wm among them,
// took 4m48s on aarch64, of the six minutes a build has.
const maxShared = 8

// sharedComponents are the components a change affecting names builds on r
// outside the lanes: each affected one with outputs and Go suites or with checks there, and one
// whose job runs for a component it covers, whose checks the job only
// substitutes.
func (cfg Config) sharedComponents(names []string, r Runner) []string {
	var shared []string
	for _, name := range cfg.jobComponents(names) {
		c := cfg.Components[name]
		suites := !c.NoOutputs && len(cfg.suites(c, r)) > 0 && slices.Contains(names, name)
		if len(c.vmChecks(r)) == 0 && (suites || slices.Contains(c.Checks, r)) {
			shared = append(shared, name)
		}
	}
	return shared
}

// sharedBuilds build the packages and checks of components on r. Neighbours go
// to different builds, which keeps those as large as each other.
func sharedBuilds(components []string, r Runner) []Matrix {
	parts := make([][]string, (len(components)+maxShared-1)/maxShared)
	for i, name := range components {
		parts[i%len(parts)] = append(parts[i%len(parts)], name)
	}
	builds := make([]Matrix, len(parts))
	for i, part := range parts {
		builds[i] = build(part, nil, r)
	}
	return builds
}

func build(components, vms []string, r Runner) Matrix {
	return matrix("build "+strings.Join(components, " "), strings.Join(components, " "), r, "just build-stage "+strings.Join(slices.Concat(components, vms), " "))
}

func matrix(id, name string, r Runner, run string) Matrix {
	return Matrix{
		ID:     matrixID(id, r),
		Name:   onRunner(name, r),
		Runner: r.label(),
		Run:    run,
	}
}

// onRunner is the name GitHub shows for a job that does name on r.
func onRunner(name string, r Runner) string { return fmt.Sprintf("%s (%s)", name, r) }

func matrixID(id string, r Runner) string {
	return slug(id + "-" + string(r))
}

func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}
