package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"

	"github.com/stubbedev/lys/ci/internal/gograph"
	"github.com/stubbedev/lys/ci/internal/manifest"
	"github.com/stubbedev/lys/lib/srcroot"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Getenv, ghAPI); err != nil {
		fmt.Fprintln(os.Stderr, "affected:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer, getenv func(string) string, api func(path string) ([]byte, error)) error {
	flags := flag.NewFlagSet("affected", flag.ContinueOnError)
	base := flags.String("base", "", "the commit the change is measured from")
	all := flags.Bool("all", false, "plan every component")
	github := flags.Bool("github", false, "write the plan to $GITHUB_OUTPUT")
	caches := flags.String("caches", "", "with -github, the cache entries the run may restore, as GitHub's API lists them, one JSON object each")
	cacheRef := flags.String("cache-ref", "", "with -github, the ref of the run, which its caches are saved and deleted under")
	defaultRef := flags.String("default-ref", "", "with -github, the default branch's ref, the one ref whose runs save and delete caches")
	repository := flags.String("repository", "", "with -github, the repository the run belongs to, as owner/name")
	headRepository := flags.String("head-repository", "", "with -github, the repository the run's commit comes from, as owner/name: a pull request's head repository, the run's own otherwise")
	cacheToken := flags.Bool("cache-token", false, "with -github, whether the run has XILO_TOKEN, the binary cache's push token")
	sincePassed := flags.Bool("since-passed", false, "with -github, for a push to the default branch: plan what changed since the last commit a run passed on, without the VM checks and package jobs, which the daily run does, and without what passed in a run since and has not changed")
	workflow := flags.String("workflow", "", "with -github, the file name of the workflow whose past runs say how long each job takes, for the longest to start first")
	runID := flags.Int64("run-id", 0, "with -workflow, the id of this run, which does not count")
	gates := flags.String("gates", "", "print the processes `just gates` starts on this runner for the targets that follow")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *gates == "" && flags.NArg() > 0 {
		return fmt.Errorf("targets need -gates, not %q alone", flags.Args())
	}
	set := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { set[f.Name] = true })
	githubFlags := []string{"caches", "cache-ref", "default-ref", "repository", "head-repository", "cache-token"}
	for _, name := range githubFlags {
		if set[name] != *github {
			return fmt.Errorf("-github and -%s go together", strings.Join(githubFlags, ", -"))
		}
	}
	for _, ref := range []string{*cacheRef, *defaultRef} {
		if *github && !fullRef(ref) {
			return fmt.Errorf("%q is no full ref such as refs/heads/main", ref)
		}
	}
	for _, repo := range []string{*repository, *headRepository} {
		if *github && !ownerName(repo) {
			return fmt.Errorf("%q is no repository such as stubbedev/lys", repo)
		}
	}
	if (*workflow != "") != (*runID != 0) || *workflow != "" && !*github || *sincePassed && *workflow == "" {
		return errors.New("-workflow and -run-id go together, need -github, and -since-passed needs them")
	}
	if *sincePassed && (*cacheRef != *defaultRef || *all || *base != "") {
		return errors.New("-since-passed plans a push to the default branch alone: it needs a -cache-ref that is the -default-ref, and takes neither -all nor -base")
	}
	root, module, err := srcroot.Module(".")
	if err != nil {
		return err
	}
	tree := os.DirFS(root)
	cfg, err := load(tree)
	if err != nil {
		return err
	}
	if *gates != "" {
		return writeGates(stdout, cfg, Runner(*gates), flags.Args())
	}
	from := *base
	var h history
	var last standing
	planned := cfg
	if *workflow != "" {
		h = pastRuns(root, *repository, *workflow, *defaultRef, *runID, api, stdout)
	}
	if *sincePassed {
		last = h.standing()
		from = last.green
		planned = cfg.withoutDailyWork()
	}
	choose := newChooser(root, module, tree, cfg)
	var names, changed []string
	if *all {
		names, changed = allAffected(cfg.Components)
	} else if names, changed, err = choose.since(from); err != nil {
		return err
	}
	p := plan(planned, names, changed, nil)
	spared := []unit{}
	if len(p.units()) > 0 && len(last.later) > 0 {
		done := h.passed(last.later, func(commit string) (Plan, error) {
			names, changed, err := choose.since(commit)
			return plan(planned, names, changed, nil), err
		})
		whole := p.units()
		p = plan(planned, names, changed, done)
		spared = without(whole, p.units())
		for _, u := range spared {
			fmt.Fprintf(stdout, "not run again, passed in a run since %s: %s\n", cmp.Or(last.green, "the first"), u)
		}
	}
	if !*github {
		return writeText(stdout, p)
	}
	if *workflow != "" {
		p = p.longestFirst(h.times())
	}
	push, err := binaryCachePush(*repository, *headRepository, *cacheToken)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(*caches)
	if err != nil {
		return fmt.Errorf("read the cache entries: %w", err)
	}
	entries, err := parseCacheEntries(data)
	if err != nil {
		return fmt.Errorf("%s: %w", *caches, err)
	}
	graph, err := readPackageGraph(tree, cfg.Components)
	if err != nil {
		return err
	}
	imports, err := graph.componentImports()
	if err != nil {
		return err
	}
	c := cfg.cachePlan(entries, *cacheRef, *defaultRef, imports)
	if c.PackageRoot, err = cfg.packageCacheRoot(graph); err != nil {
		return err
	}
	p.Jobs = withCaches(p.Jobs, c)
	return writeGitHub(getenv("GITHUB_OUTPUT"), workflowPlan{Plan: p, packageJobs: joined(cfg.packageJobs(p.Packages)), passedBefore: spared, caches: c, push: push})
}

// joined is each job's components as the one input package.yml takes.
func joined(jobs [][]string) []string {
	out := make([]string, len(jobs))
	for i, job := range jobs {
		out[i] = strings.Join(job, " ")
	}
	return out
}

// pastRuns are the runs of workflow on the branch ref, each read once.
func pastRuns(root, repository, workflow, ref string, run int64, api func(path string) ([]byte, error), log io.Writer) history {
	name := strings.TrimPrefix(ref, "refs/heads/")
	runs := actions{repository: repository, workflow: workflow, get: api}
	return history{
		branch: branch{repository: repository, name: name},
		run:    run,
		runs:   sync.OnceValues(func() ([]pastRun, error) { return runs.runs(name) }),
		jobs:   once(runs.jobs),
		inHead: func(commit string) (bool, error) { return inHead(root, commit) },
		log:    log,
	}
}

// once is read, asked once for each key.
func once[K comparable, V any](read func(K) (V, error)) func(K) (V, error) {
	asked := map[K]func() (V, error){}
	return func(key K) (V, error) {
		if asked[key] == nil {
			asked[key] = sync.OnceValues(func() (V, error) { return read(key) })
		}
		return asked[key]()
	}
}

// without is all but what of holds.
func without(all, of []unit) []unit {
	return slices.DeleteFunc(slices.Clone(all), func(u unit) bool { return slices.Contains(of, u) })
}

func fullRef(ref string) bool {
	rest, ok := strings.CutPrefix(ref, "refs/")
	kind, name, named := strings.Cut(rest, "/")
	return ok && named && kind != "" && name != "" && !strings.HasSuffix(name, "/")
}

func ownerName(repo string) bool {
	owner, name, ok := strings.Cut(repo, "/")
	return ok && owner != "" && name != "" && !strings.Contains(name, "/")
}

func load(tree fs.FS) (Config, error) {
	const path = manifest.File
	data, err := manifest.Read(tree)
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if err := errors.Join(validate(cfg), checkTree(tree, cfg), checkSpecs(tree, cfg)); err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	if cfg.dist, err = distInputs(tree, cfg); err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	if cfg.packageDependencies, err = packageDependencies(tree, cfg); err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

// allAffected is every component, and go.mod as the file changed, which
// every component and every package is built from.
func allAffected(components map[string]Component) (names, changed []string) {
	changed = []string{"go.mod"}
	return affected(components, nil, changed, nil), changed
}

// chooser tells what the commits since a base affect.
type chooser struct {
	root       string
	components map[string]Component
	links      func() (links, error)
}

func newChooser(root, module string, tree fs.FS, cfg Config) chooser {
	return chooser{root: root, components: cfg.Components, links: sync.OnceValues(func() (links, error) { return readLinks(tree, module, cfg) })}
}

// since is the components a change since base affects and the files it
// changed; no base, or the null commit, is everything.
func (c chooser) since(base string) (names, changed []string, err error) {
	if base == "" || strings.Trim(base, "0") == "" {
		names, changed = allAffected(c.components)
		return names, changed, nil
	}
	changed, err = gitLines(c.root, "diff", "--name-only", "--no-renames", base+"...HEAD")
	if err != nil {
		return nil, nil, err
	}
	l, err := c.links()
	if err != nil {
		return nil, nil, err
	}
	goPackages, err := goPackagesChangedSince(c.root, c.components, base, changed)
	if err != nil {
		return nil, nil, err
	}
	split, err := l.split(c.components, changed, goPackages)
	if err != nil {
		return nil, nil, err
	}
	return l.affected(c.components, split), changed, nil
}

func goPackagesChangedSince(root string, components map[string]Component, base string, changed []string) (packageChange, error) {
	var all packageChange
	var mergeBase string
	for _, name := range slices.Sorted(maps.Keys(components)) {
		path := components[name].GoPackages
		if path == "" || !slices.Contains(changed, path) {
			continue
		}
		if mergeBase == "" {
			out, err := git(root, "merge-base", base, "HEAD")
			if err != nil {
				return packageChange{}, err
			}
			mergeBase = strings.TrimSpace(string(out))
		}
		old, err := git(root, "show", mergeBase+":"+path)
		if err != nil {
			return packageChange{}, err
		}
		current, err := git(root, "show", "HEAD:"+path)
		if err != nil {
			return packageChange{}, err
		}
		c, err := changedGoPackages(path, old, current)
		if err != nil {
			return packageChange{}, err
		}
		all.built = append(all.built, c.built...)
		all.imported = append(all.imported, c.imported...)
		all.tested = append(all.tested, c.tested...)
	}
	return all, nil
}

func gitLines(root string, args ...string) ([]string, error) {
	out, err := git(root, args...)
	return strings.Fields(string(out)), err
}

func git(root string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...) //nolint:gosec // git reads of a base the workflow names
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, bytes.TrimSpace(stderr.Bytes()))
	}
	return out, nil
}

// readPackageGraph is the Go package graph the components name.
func readPackageGraph(tree fs.FS, components map[string]Component) (packageGraph, error) {
	graph := packageGraph{}
	for _, name := range slices.Sorted(maps.Keys(components)) {
		path := components[name].GoPackages
		if path == "" {
			continue
		}
		data, err := fs.ReadFile(tree, path)
		if err != nil {
			return nil, fmt.Errorf("read the Go package graph: %w", err)
		}
		if err := graph.add(path, data); err != nil {
			return nil, err
		}
	}
	return graph, nil
}

type packageGraph gograph.Graph

func (g packageGraph) add(path string, data []byte) error {
	more, err := gograph.Parse(path, data)
	if err != nil {
		return err
	}
	maps.Copy(g, more)
	return nil
}

// componentImports is, for each component, the other components of
// every package one of its packages or their tests import, directly or
// not, as go list -test -deps walks them.
func (g packageGraph) componentImports() (map[string][]string, error) {
	deps := map[string][]string{}
	imports := map[string][]string{}
	for _, dir := range slices.Sorted(maps.Keys(g)) {
		owner := componentOfDir(dir)
		for _, imported := range slices.Concat(g[dir].Imports, g[dir].TestImports) {
			reached, err := g.deps(imported, deps)
			if err != nil {
				return nil, fmt.Errorf("the imports of %s: %w", dir, err)
			}
			for _, d := range append(reached, imported) {
				if c := componentOfDir(d); c != owner && !slices.Contains(imports[owner], c) {
					imports[owner] = append(imports[owner], c)
				}
			}
		}
	}
	for _, c := range imports {
		slices.Sort(c)
	}
	return imports, nil
}

// deps is every package dir imports, directly or not, without tests,
// memoized in known.
func (g packageGraph) deps(dir string, known map[string][]string) ([]string, error) {
	if d, ok := known[dir]; ok {
		return d, nil
	}
	p, ok := g[dir]
	if !ok {
		return nil, fmt.Errorf("the Go package graph names no package %s: run just go-packages", dir)
	}
	var all []string
	for _, imported := range p.Imports {
		reached, err := g.deps(imported, known)
		if err != nil {
			return nil, err
		}
		all = append(append(all, imported), reached...)
	}
	slices.Sort(all)
	all = slices.Compact(all)
	known[dir] = all
	return all, nil
}

func writeText(w io.Writer, p Plan) error {
	if _, err := fmt.Fprintf(w, "components: %s\npackages: %s\n", strings.Join(p.Components, " "), strings.Join(p.Packages, " ")); err != nil {
		return err
	}
	jobs := slices.Concat(p.Caches, p.Shells, p.Builds, p.Jobs)
	for _, l := range p.Lanes {
		jobs = append(append(jobs, l.Build), l.Jobs...)
	}
	for _, j := range jobs {
		if _, err := fmt.Fprintf(w, "  %s: %s\n", j.Name, j.Run); err != nil {
			return err
		}
	}
	return nil
}

func writeGates(w io.Writer, cfg Config, r Runner, args []string) error {
	if !r.known() {
		return fmt.Errorf("-gates names %q, which is no runner", r)
	}
	if len(args) == 0 {
		return errors.New("-gates names no target")
	}
	specs := make([]Target, len(args))
	for i, arg := range args {
		t, err := parseTarget(arg)
		if err != nil {
			return err
		}
		specs[i] = t
	}
	units, err := cfg.gateUnits(specs, r)
	if err != nil {
		return err
	}
	var out bytes.Buffer
	for _, u := range units {
		fmt.Fprintln(&out, u)
	}
	_, err = w.Write(out.Bytes())
	return err
}

// workflowPlan is what the jobs of the workflow read of the plan job.
type workflowPlan struct {
	Plan
	packageJobs  []string
	passedBefore []unit
	caches       CachePlan
	push         bool
}

func writeGitHub(path string, p workflowPlan) error {
	if path == "" {
		return errors.New("GITHUB_OUTPUT is not set")
	}
	var out bytes.Buffer
	for _, entry := range []struct {
		key string
		v   any
	}{{"components", p.Components}, {"caches", p.Caches}, {"shells", p.Shells}, {"builds", p.Builds}, {"jobs", p.Jobs}, {"lanes", p.Lanes}, {"packages", p.packageJobs}, {"passed-before", p.passedBefore}, {"package-cache-root", p.caches.PackageRoot}, {"push-cache", p.push}, {"save-caches", p.caches.Save}, {"stale-caches", p.caches.Stale}} {
		data, err := json.Marshal(entry.v)
		if err != nil {
			return fmt.Errorf("encode %s: %w", entry.key, err)
		}
		fmt.Fprintf(&out, "%s=%s\n", entry.key, data)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0) //nolint:gosec // the file GitHub names for step outputs
	if err != nil {
		return fmt.Errorf("open GITHUB_OUTPUT: %w", err)
	}
	_, err = f.Write(out.Bytes())
	return errors.Join(err, f.Close())
}
