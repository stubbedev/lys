package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/ci/internal/gograph"
	"github.com/stubbedev/lys/ci/internal/justfile"
	"github.com/stubbedev/lys/ci/internal/manifest"
)

const (
	testPackages = "LYS_TEST_PACKAGES"
	testRun      = "LYS_TEST_RUN"
	testSkip     = "LYS_TEST_SKIP"
)

func checkTree(tree fs.FS, cfg Config) error {
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(cfg.Components)) {
		c := cfg.Components[name]
		errs = append(errs, checkGateRecipes(tree, name, c)...)
		if len(c.Shards) == 0 {
			continue
		}
		errs = append(errs, checkShardPackages(tree, name, c)...)
		errs = append(errs, checkShardedRecipes(tree, name, c, cfg.ShardedGates)...)
	}
	return errors.Join(errs...)
}

func justfilePath(name string) string { return path.Join(name, "justfile") }

func checkShardPackages(tree fs.FS, name string, c Component) []error {
	var errs []error
	for i, shard := range c.Shards {
		for _, e := range shard {
			if e.Rest || len(e.Tests) == 0 {
				what := "names"
				if e.Rest {
					what = "runs the rest of"
				}
				has, err := holdsTests(tree, path.Join(name, e.Package))
				if err != nil {
					errs = append(errs, fmt.Errorf("%s shard %d %s %s: %w", name, i+1, what, e.Package, err))
				} else if !has {
					errs = append(errs, fmt.Errorf("%s shard %d %s %s, which holds no test", name, i+1, what, e.Package))
				}
				continue
			}
			have, err := testsIn(tree, path.Join(name, e.Package))
			if err != nil {
				errs = append(errs, fmt.Errorf("%s shard %d selects tests of %s: %w", name, i+1, e.Package, err))
				continue
			}
			for _, test := range e.Tests {
				if !have[test] {
					errs = append(errs, fmt.Errorf("%s shard %d selects %s of %s, which no test file there declares", name, i+1, test, e.Package))
				}
			}
		}
	}
	return append(errs, checkSplitIsNamed(tree, name, c)...)
}

// checkSplitIsNamed refuses a package whose tests two or more shards
// split by name, when a test it declares is named in none of them and
// no shard runs the rest of it: no part of the split tests that test.
func checkSplitIsNamed(tree fs.FS, name string, c Component) []error {
	rest := c.restPackages()
	shards := map[string][]int{}
	for i, shard := range c.Shards {
		for _, e := range shard {
			if len(e.Tests) > 0 {
				shards[e.Package] = append(shards[e.Package], i+1)
			}
		}
	}
	var errs []error
	for _, pkg := range slices.Sorted(maps.Keys(shards)) {
		if len(shards[pkg]) < 2 || slices.Contains(rest, pkg) {
			continue
		}
		have, err := testsIn(tree, path.Join(name, pkg))
		if err != nil {
			continue // checkShardPackages reported it
		}
		named := map[string]bool{}
		for _, test := range c.namedTests(pkg, -1) {
			named[test] = true
		}
		parts := make([]string, len(shards[pkg]))
		for i, shard := range shards[pkg] {
			parts[i] = strconv.Itoa(shard)
		}
		for _, test := range slices.Sorted(maps.Keys(have)) {
			if !named[test] {
				errs = append(errs, fmt.Errorf("%s splits %s by test over shards %s, but %s is named in none of them and no shard runs the rest of %s", name, pkg, strings.Join(parts, ", "), test, pkg))
			}
		}
	}
	return errs
}

func holdsTests(tree fs.FS, pattern string) (bool, error) {
	dir, recursive := gograph.Subtree(pattern)
	if !recursive {
		tests, err := fs.Glob(tree, path.Join(dir, "*_test.go"))
		return len(tests) > 0, err
	}
	found := false
	err := fs.WalkDir(tree, dir, func(p string, _ fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(p, "_test.go") {
			found = true
			return fs.SkipAll
		}
		return err
	})
	return found, err
}

func testsIn(tree fs.FS, dir string) (map[string]bool, error) {
	files, err := fs.Glob(tree, path.Join(dir, "*_test.go"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%s holds no test file", dir)
	}
	tests := map[string]bool{}
	fset := token.NewFileSet()
	for _, file := range files {
		src, err := fs.ReadFile(tree, file)
		if err != nil {
			return nil, err
		}
		f, err := parser.ParseFile(fset, file, src, parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", file, err)
		}
		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && testName.MatchString(fn.Name.Name) {
				tests[fn.Name.Name] = true
			}
		}
	}
	return tests, nil
}

func checkGateRecipes(tree fs.FS, name string, c Component) []error {
	want := slices.Clone(c.Gates)
	if c.Race {
		want = append(want, "race")
	}
	if len(want) == 0 {
		return nil
	}
	data, err := fs.ReadFile(tree, justfilePath(name))
	if err != nil {
		return []error{fmt.Errorf("%s runs gates, but its justfile does not read: %w", name, err)}
	}
	have := justfile.Recipes(string(data))
	var errs []error
	for _, recipe := range want {
		if !slices.Contains(have, recipe) {
			errs = append(errs, fmt.Errorf("%s runs %s's gate %q, which %s/justfile has no recipe for", manifest.File, name, recipe, name))
		}
	}
	return errs
}

func checkShardedRecipes(tree fs.FS, name string, c Component, shardedGates []string) []error {
	data, err := fs.ReadFile(tree, justfilePath(name))
	if err != nil {
		return []error{fmt.Errorf("%s has shards, but its justfile does not read: %w", name, err)}
	}
	want := []string{testPackages}
	if len(c.selectedPackages()) > 0 {
		want = append(want, testRun, testSkip)
	}
	var errs []error
	for _, recipe := range shardedRecipes(c, shardedGates) {
		body := justfile.RecipeBody(string(data), recipe)
		for _, v := range want {
			if !strings.Contains(body, v) {
				errs = append(errs, fmt.Errorf("%s/justfile's %s recipe does not read $%s, so %s's shards would not split it", name, recipe, v, name))
			}
		}
		if strings.Contains(body, " ./...") {
			errs = append(errs, fmt.Errorf("%s/justfile's %s recipe tests ./... rather than $%s, so %s's shards would not split it", name, recipe, testPackages, name))
		}
	}
	return errs
}

func shardedRecipes(c Component, shardedGates []string) []string {
	var recipes []string
	for _, g := range shardedGates {
		if slices.Contains(c.Gates, g) {
			recipes = append(recipes, g)
		}
	}
	if c.Race {
		recipes = append(recipes, "race")
	}
	return recipes
}

// distInputs is, for each packaged component, what its dist recipe
// builds from beyond package-inputs: each Go package it builds, as its
// directory, and each environment file go-build-in builds in, as paths
// under the repository.
func distInputs(tree fs.FS, cfg Config) (map[string][]string, error) {
	inputs := map[string][]string{}
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(cfg.Components)) {
		if !cfg.Components[name].Package {
			continue
		}
		data, err := fs.ReadFile(tree, justfilePath(name))
		if err != nil {
			errs = append(errs, fmt.Errorf("%s is packaged, but its justfile does not read: %w", name, err))
			continue
		}
		dist, err := justfile.ReadDist(name, string(data))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		paths := slices.Sorted(slices.Values(slices.Concat(dist.Envs, slashed(dist.Packages))))
		for _, p := range paths {
			if _, err := fs.Stat(tree, strings.TrimSuffix(p, "/")); err != nil {
				errs = append(errs, fmt.Errorf("%s/justfile's dist recipe builds from %s: %w", name, p, err))
			}
		}
		inputs[name] = paths
	}
	return inputs, errors.Join(errs...)
}

var (
	debianDepends   = regexp.MustCompile(`(?m)^Depends:.*(?:\n .*)*`)
	debianComponent = regexp.MustCompile(`(?m)^ lys-([a-z]+)`)
)

// packageDependencies is, for each packaged component, the components in
// the Depends of its Debian package, as packaging::dependencies reads them.
func packageDependencies(tree fs.FS, cfg Config) (map[string][]string, error) {
	dependencies := map[string][]string{}
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(cfg.Components)) {
		if !cfg.Components[name].Package {
			continue
		}
		control := path.Join(name, "packaging/debian/control.in")
		data, err := fs.ReadFile(tree, control)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s is packaged, but its Debian control does not read: %w", name, err))
			continue
		}
		for _, match := range debianComponent.FindAllSubmatch(debianDepends.Find(data), -1) {
			dependency := string(match[1])
			if !cfg.Components[dependency].Package {
				errs = append(errs, fmt.Errorf("%s depends on lys-%s, which no packaged component builds", control, dependency))
				continue
			}
			dependencies[name] = append(dependencies[name], dependency)
		}
	}
	return dependencies, errors.Join(errs...)
}

// slashed are dirs, each with its slash.
func slashed(dirs []string) []string {
	out := make([]string, len(dirs))
	for i, d := range dirs {
		out[i] = d + "/"
	}
	return out
}
