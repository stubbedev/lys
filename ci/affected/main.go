package main

import (
	"bytes"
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

	"github.com/stubbedev/lys/ci/internal/gograph"
	"github.com/stubbedev/lys/ci/internal/manifest"
	"github.com/stubbedev/lys/lib/srcroot"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Getenv); err != nil {
		fmt.Fprintln(os.Stderr, "affected:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer, getenv func(string) string) error {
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
	root, _, err := srcroot.Module(".")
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
	var names, changed []string
	if *all {
		names, changed = allAffected(cfg.Components)
	} else if names, changed, err = choose(root, tree, cfg.Components, *base); err != nil {
		return err
	}
	p := plan(cfg, names, changed)
	if !*github {
		return writeText(stdout, p)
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
	return writeGitHub(getenv("GITHUB_OUTPUT"), p, joined(cfg.packageJobs(p.Packages)), c, push)
}

// joined is each job's components as the one input package.yml takes.
func joined(jobs [][]string) []string {
	out := make([]string, len(jobs))
	for i, job := range jobs {
		out[i] = strings.Join(job, " ")
	}
	return out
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

// choose is the components a change since base affects and the files it
// changed; no base, or the null commit, is everything.
func choose(root string, tree fs.FS, components map[string]Component, base string) (names, changed []string, err error) {
	if base == "" || strings.Trim(base, "0") == "" {
		names, changed = allAffected(components)
		return names, changed, nil
	}
	changed, err = gitLines(root, "diff", "--name-only", "--no-renames", base+"...HEAD")
	if err != nil {
		return nil, nil, err
	}
	imports, err := componentImports(tree, components)
	if err != nil {
		return nil, nil, err
	}
	goPackages, err := goPackagesChangedSince(root, components, base, changed)
	if err != nil {
		return nil, nil, err
	}
	return affected(components, imports, changed, goPackages), changed, nil
}

func goPackagesChangedSince(root string, components map[string]Component, base string, changed []string) ([]string, error) {
	var dirs []string
	var mergeBase string
	for _, name := range slices.Sorted(maps.Keys(components)) {
		path := components[name].GoPackages
		if path == "" || !slices.Contains(changed, path) {
			continue
		}
		if mergeBase == "" {
			out, err := git(root, "merge-base", base, "HEAD")
			if err != nil {
				return nil, err
			}
			mergeBase = strings.TrimSpace(string(out))
		}
		old, err := git(root, "show", mergeBase+":"+path)
		if err != nil {
			return nil, err
		}
		current, err := git(root, "show", "HEAD:"+path)
		if err != nil {
			return nil, err
		}
		changedDirs, err := changedGoPackages(path, old, current)
		if err != nil {
			return nil, err
		}
		dirs = append(dirs, changedDirs...)
	}
	return dirs, nil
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

// componentImports is the components each component's Go packages
// import, directly or through any other package, their tests' own
// imports included, as the Go package graphs the components name record
// them.
func componentImports(tree fs.FS, components map[string]Component) (map[string][]string, error) {
	graph, err := readPackageGraph(tree, components)
	if err != nil {
		return nil, err
	}
	return graph.componentImports()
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

func writeGitHub(path string, p Plan, packageJobs []string, c CachePlan, push bool) error {
	if path == "" {
		return errors.New("GITHUB_OUTPUT is not set")
	}
	var out bytes.Buffer
	for _, entry := range []struct {
		key string
		v   any
	}{{"components", p.Components}, {"caches", p.Caches}, {"shells", p.Shells}, {"builds", p.Builds}, {"jobs", p.Jobs}, {"lanes", p.Lanes}, {"packages", packageJobs}, {"package-cache-root", c.PackageRoot}, {"push-cache", push}, {"save-caches", c.Save}, {"stale-caches", c.Stale}} {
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
