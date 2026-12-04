package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	testPackages = "LYS_TEST_PACKAGES"
	testRun      = "LYS_TEST_RUN"
	testSkip     = "LYS_TEST_SKIP"
)

var recipeLine = regexp.MustCompile(`(?m)^@?([a-z][a-z0-9_-]*)([^\n]*?):(?:[ \t]|$)`)

func checkTree(root string, cfg Config) error {
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(cfg.Components)) {
		c := cfg.Components[name]
		errs = append(errs, checkGateRecipes(filepath.Join(root, name, "justfile"), name, c)...)
		if len(c.Shards) == 0 {
			continue
		}
		errs = append(errs, checkShardPackages(filepath.Join(root, name), name, c)...)
		errs = append(errs, checkShardedRecipes(filepath.Join(root, name, "justfile"), name, c, cfg.ShardedGates)...)
	}
	return errors.Join(errs...)
}

func checkShardPackages(dir, name string, c Component) []error {
	var errs []error
	for i, shard := range c.Shards {
		for _, e := range shard {
			if e.Rest {
				has, err := holdsTests(filepath.Join(dir, e.Package))
				if err != nil {
					errs = append(errs, fmt.Errorf("%s shard %d runs the rest of %s: %w", name, i+1, e.Package, err))
				} else if !has {
					errs = append(errs, fmt.Errorf("%s shard %d runs the rest of %s, which holds no test", name, i+1, e.Package))
				}
				continue
			}
			if len(e.Tests) == 0 {
				has, err := holdsTests(filepath.Join(dir, e.Package))
				if err != nil {
					errs = append(errs, fmt.Errorf("%s shard %d names %s: %w", name, i+1, e.Package, err))
				} else if !has {
					errs = append(errs, fmt.Errorf("%s shard %d names %s, which holds no test", name, i+1, e.Package))
				}
				continue
			}
			have, err := testsIn(filepath.Join(dir, e.Package))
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
	return append(errs, checkSplitIsNamed(dir, name, c)...)
}

// checkSplitIsNamed refuses a package whose tests two or more shards
// split by name, when a test it declares is named in none of them and
// no shard runs the rest of it: no part of the split tests that test.
func checkSplitIsNamed(dir, name string, c Component) []error {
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
		have, err := testsIn(filepath.Join(dir, pkg))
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

func holdsTests(pattern string) (bool, error) {
	dir, tree := strings.CutSuffix(pattern, "/...")
	if !tree {
		tests, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
		return len(tests) > 0, err
	}
	found := false
	err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(path, "_test.go") {
			found = true
			return filepath.SkipAll
		}
		return err
	})
	return found, err
}

func testsIn(dir string) (map[string]bool, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%s holds no test file", dir)
	}
	tests := map[string]bool{}
	fset := token.NewFileSet()
	for _, path := range files {
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && testName.MatchString(fn.Name.Name) {
				tests[fn.Name.Name] = true
			}
		}
	}
	return tests, nil
}

func checkGateRecipes(path, name string, c Component) []error {
	want := slices.Clone(c.Gates)
	if c.Race {
		want = append(want, "race")
	}
	if len(want) == 0 {
		return nil
	}
	data, err := os.ReadFile(path) //nolint:gosec // a component's justfile under the module root
	if err != nil {
		return []error{fmt.Errorf("%s runs gates, but its justfile does not read: %w", name, err)}
	}
	have := recipesOf(string(data))
	var errs []error
	for _, recipe := range want {
		if !slices.Contains(have, recipe) {
			errs = append(errs, fmt.Errorf("ci/components.json runs %s's gate %q, which %s/justfile has no recipe for", name, recipe, name))
		}
	}
	return errs
}

func recipesOf(justfile string) []string {
	var recipes []string
	for _, m := range recipeLine.FindAllStringSubmatch(justfile, -1) {
		if rest := strings.TrimSpace(m[2]); !strings.HasPrefix(rest, ":=") && !strings.Contains(rest, " := ") {
			recipes = append(recipes, m[1])
		}
	}
	return recipes
}

func checkShardedRecipes(path, name string, c Component, shardedGates []string) []error {
	data, err := os.ReadFile(path) //nolint:gosec // a component's justfile under the module root
	if err != nil {
		return []error{fmt.Errorf("%s has shards, but its justfile does not read: %w", name, err)}
	}
	want := []string{testPackages}
	if len(c.selectedPackages()) > 0 {
		want = append(want, testRun, testSkip)
	}
	var errs []error
	for _, recipe := range shardedRecipes(c, shardedGates) {
		body := recipeBody(string(data), recipe)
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

func recipeBody(justfile, recipe string) string {
	var body strings.Builder
	in := false
	for line := range strings.Lines(justfile) {
		if m := recipeLine.FindStringSubmatch(line); m != nil && !strings.HasPrefix(line, " ") {
			in = m[1] == recipe
			continue
		}
		if in && line != "\n" && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			in = false
		}
		if in {
			body.WriteString(line)
		}
	}
	return body.String()
}

// interpolation is a just expression in a recipe line, one argument
// wherever it stands.
var interpolation = regexp.MustCompile(`\{\{[^}]*\}\}`)

// distBuilder is how a packaging recipe a dist recipe builds Go
// packages with takes them: after its output directory, and after an
// environment file before that when it builds in one.
type distBuilder struct{ env bool }

// distBuilders are the packaging recipes that build Go packages:
// go-build, and go-build-in, which takes an environment file first.
var distBuilders = map[string]distBuilder{"go-build": {}, "go-build-in": {env: true}}

// distInputs is, for each packaged component, what its dist recipe
// builds from beyond package-inputs: each Go package it builds, as its
// directory, and each environment file go-build-in builds in, as paths
// under the repository.
func distInputs(root string, cfg Config) (map[string][]string, error) {
	inputs := map[string][]string{}
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(cfg.Components)) {
		if !cfg.Components[name].Package {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, name, "justfile")) //nolint:gosec // a component's justfile under the module root
		if err != nil {
			errs = append(errs, fmt.Errorf("%s is packaged, but its justfile does not read: %w", name, err))
			continue
		}
		paths, err := distPaths(name, string(data))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, p := range paths {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(strings.TrimSuffix(p, "/")))); err != nil {
				errs = append(errs, fmt.Errorf("%s/justfile's dist recipe builds from %s: %w", name, p, err))
			}
		}
		inputs[name] = paths
	}
	return inputs, errors.Join(errs...)
}

// distPaths is what the dist recipe of component name's justfile builds
// from, sorted: the directory of each Go package a packaging builder
// builds, with its slash, and each environment file it builds in.
func distPaths(name, justfile string) ([]string, error) {
	body := recipeBody(justfile, "dist")
	if body == "" {
		return nil, fmt.Errorf("%s is packaged, but %s/justfile has no dist recipe", name, name)
	}
	var paths []string
	packages := 0
	for line := range strings.Lines(body) {
		fields := strings.Fields(interpolation.ReplaceAllString(line, "interpolated"))
		at := slices.IndexFunc(fields, func(f string) bool { _, ok := distBuilders[f]; return ok })
		if at < 0 {
			continue
		}
		builder := distBuilders[fields[at]]
		args := fields[at+1:]
		if builder.env {
			if len(args) == 0 {
				return nil, fmt.Errorf("%s/justfile's dist recipe runs %s with no environment file: %q", name, fields[at], strings.TrimSpace(line))
			}
			env, err := repositoryPath(name, args[0])
			if err != nil {
				return nil, err
			}
			paths = append(paths, env)
			args = args[1:]
		}
		if len(args) < 2 {
			return nil, fmt.Errorf("%s/justfile's dist recipe runs %s with no package: %q", name, fields[at], strings.TrimSpace(line))
		}
		for _, arg := range args[1:] {
			dir, err := repositoryPath(name, arg)
			if err != nil {
				return nil, err
			}
			paths = append(paths, dir+"/")
			packages++
		}
	}
	if packages == 0 {
		return nil, fmt.Errorf("%s is packaged, but %s/justfile's dist recipe builds no Go package through %s", name, name, strings.Join(slices.Sorted(maps.Keys(distBuilders)), " or "))
	}
	slices.Sort(paths)
	return slices.Compact(paths), nil
}

// repositoryPath is arg, a path relative to component name's directory,
// as a path under the repository.
func repositoryPath(name, arg string) (string, error) {
	if !strings.HasPrefix(arg, "./") && !strings.HasPrefix(arg, "../") {
		return "", fmt.Errorf("%s/justfile's dist recipe builds %q, which is no path relative to %s/", name, arg, name)
	}
	p := path.Join(name, arg)
	if p == ".." || strings.HasPrefix(p, "../") {
		return "", fmt.Errorf("%s/justfile's dist recipe builds %q, which is outside the repository", name, arg)
	}
	return p, nil
}
