package main

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ci/internal/gograph"
	"github.com/stubbedev/lys/ci/internal/nix"
)

const (
	testFileSuffix = "_test.go"
	testdataDir    = "testdata"
	// rootFinder is the package a Go package finds the repository's root by, to
	// read files its imports do not name.
	rootFinder = "lib/srcroot"
	ciDir      = "ci"
	// wholeModule is what a package reads whose tests hold every component's
	// sources or imports to a rule.
	wholeModule = "."
)

// set is a set of package directories.
type set map[string]bool

func (s set) meets(o set) bool {
	for member := range s {
		if o[member] {
			return true
		}
	}
	return false
}

// uses are what a package or a component takes in what it builds, and what only
// its tests and checks take.
type uses struct{ built, tested []string }

func (u *uses) add(tested bool, names ...string) {
	if tested {
		u.tested = append(u.tested, names...)
	} else {
		u.built = append(u.built, names...)
	}
}

// links are how a change reaches the components it was not made in.
type links struct {
	tree fs.FS
	// module is the path every package of the graph is imported below.
	module string
	graph  packageGraph
	// runs are the programs a Go package builds to run, and reads the paths it
	// reads, by package, and programs every package that is one. What is built
	// reads no source: only a helper's reads are those of its importers too.
	runs, reads map[string]*uses
	programs    set
	// names are the paths of other components a component's Nix files and
	// scripts name, packages the Go packages they build or test, and needs the
	// components whose packages and modules they take.
	names, packages, needs map[string]*uses
	// nixTests are the packages whose tests a Nix derivation compiles, which
	// makes them something built: the VM checks of any component may run them.
	nixTests set
	// taken are the test data and resources Nix files and shared scripts name,
	// each with the components, or shared directories, of those files.
	taken map[string][]string
	// checkFiles are the components' Nix files that only checks import, which no
	// package or module holds.
	checkFiles set
	// rootReaders are the Go packages that name the repository's root, or
	// import rootFinder, to read files there: true for one that only its tests
	// do so in.
	rootReaders map[string]bool

	// helpers are the packages only tests import.
	helpers set
	// builds are the packages a component's own are built from, and tests
	// those that its tests and checks compile or run.
	builds, tests map[string]set
	// imports and testImports are the components of those and of needs.
	imports, testImports map[string][]string
}

func of(m map[string]*uses, name string) *uses {
	if m[name] == nil {
		m[name] = &uses{}
	}
	return m[name]
}

// readLinks derives them from the Go package graph and the tree.
func readLinks(tree fs.FS, module string, cfg Config) (links, error) {
	graph, err := readPackageGraph(tree, cfg.Components)
	if err != nil {
		return links{}, err
	}
	l := links{
		tree: tree, module: module, graph: graph,
		runs: map[string]*uses{}, reads: map[string]*uses{}, programs: set{},
		names: map[string]*uses{}, packages: map[string]*uses{}, needs: map[string]*uses{},
		nixTests: set{}, taken: map[string][]string{}, checkFiles: set{}, rootReaders: map[string]bool{},
	}
	for dir, p := range graph {
		if componentOfDir(dir) == ciDir {
			continue
		}
		if slices.Contains(p.Imports, rootFinder) {
			l.rootReaders[dir] = false
		} else if slices.Contains(p.TestImports, rootFinder) {
			l.rootReaders[dir] = true
		}
	}
	if err := errors.Join(l.scan(cfg), l.checkRootReaders(cfg)); err != nil {
		return links{}, err
	}
	for _, run := range l.runs {
		noProgram := func(dir string) bool { return !l.programs[dir] }
		run.built, run.tested = slices.DeleteFunc(run.built, noProgram), slices.DeleteFunc(run.tested, noProgram)
	}
	for dir, read := range cfg.RootReaders {
		if slices.Contains(read, wholeModule) {
			of(l.runs, dir).tested = nil
		} else {
			of(l.reads, dir).add(l.rootReaders[dir], read...)
		}
	}
	for name, dist := range cfg.dist {
		for _, input := range dist {
			if dir, ok := strings.CutSuffix(input, "/"); ok {
				of(l.packages, name).add(false, dir)
			} else {
				of(l.names, name).add(false, input)
			}
		}
	}
	l.helpers = l.graph.testOnly(l.nixTests)
	for dir, read := range l.reads {
		if !l.helpers[dir] {
			read.built, read.tested = nil, append(read.tested, read.built...)
		}
	}
	return l, l.follow(cfg)
}

// testOnly are the packages that something imports, but nothing that is built:
// only tests, those of nixTests apart, or another such package.
func (g packageGraph) testOnly(nixTests set) set {
	only := set{}
	for _, p := range g {
		for _, imported := range slices.Concat(p.Imports, p.TestImports) {
			only[imported] = true
		}
	}
	for dir := range nixTests {
		for _, imported := range g[dir].TestImports {
			delete(only, imported)
		}
	}
	for shrank := true; shrank; {
		shrank = false
		for dir, p := range g {
			if only[dir] {
				continue
			}
			for _, imported := range p.Imports {
				if only[imported] {
					delete(only, imported)
					shrank = true
				}
			}
		}
	}
	return only
}

// follow fills in what the components' packages and tests reach.
func (l *links) follow(cfg Config) error {
	l.builds, l.tests = map[string]set{}, map[string]set{}
	built, tested := map[string][]string{}, map[string][]string{}
	for dir, p := range l.graph {
		owner := componentOfDir(dir)
		if l.helpers[dir] {
			tested[owner] = append(tested[owner], dir)
		} else {
			built[owner] = append(built[owner], dir)
		}
		tested[owner] = append(append(tested[owner], p.TestImports...), of(l.runs, dir).tested...)
	}
	l.imports, l.testImports = map[string][]string{}, map[string][]string{}
	for name := range maps.Keys(cfg.Components) {
		for _, side := range []struct {
			roots, needs []string
			reached      map[string]set
			components   map[string][]string
		}{
			{append(built[name], of(l.packages, name).built...), of(l.needs, name).built, l.builds, l.imports},
			{append(tested[name], of(l.packages, name).tested...), of(l.needs, name).tested, l.tests, l.testImports},
		} {
			reached, err := l.reach(side.roots)
			if err != nil {
				return fmt.Errorf("the imports of %s: %w", name, err)
			}
			side.reached[name] = reached
			components := set{}
			for _, needed := range side.needs {
				components[needed] = true
			}
			for dir := range reached {
				components[componentOfDir(dir)] = true
			}
			delete(components, name)
			side.components[name] = slices.Sorted(maps.Keys(components))
		}
	}
	return nil
}

// reach is the packages roots are built from, themselves included.
func (l *links) reach(roots []string) (set, error) {
	reached := set{}
	for len(roots) > 0 {
		dir := roots[len(roots)-1]
		roots = roots[:len(roots)-1]
		if reached[dir] {
			continue
		}
		p, ok := l.graph[dir]
		if !ok {
			return nil, fmt.Errorf("%s is no package of the Go package graph", dir)
		}
		reached[dir] = true
		roots = append(append(roots, p.Imports...), of(l.runs, dir).built...)
		if l.nixTests[dir] {
			roots = append(append(roots, p.TestImports...), of(l.runs, dir).tested...)
		}
	}
	return reached, nil
}

var (
	// goPath is a path of a Go file that leads out of its directory, in one
	// string or as the leading strings of a list of its elements.
	goPath     = regexp.MustCompile("[\"`]\\.\\.(?:/[^\"`\\n]*)?[\"`](?:\\s*,\\s*\"[^\"\\n]*\")*")
	goString   = regexp.MustCompile("[\"`]([^\"`\\n]*)[\"`]")
	mainClause = regexp.MustCompile(`(?m)^package main$`)
	// packagePath is a package directory or pattern in a script or a string.
	packagePath = regexp.MustCompile(`(?:\.\.?/)*[\w-]+(?:/[\w.-]+)+(?:/\.\.\.)?/?`)
	// testdataPath is a path into a testdata directory in any other file.
	testdataPath = regexp.MustCompile(`[\w./+-]*\btestdata\b[\w./+-]*`)
	relativePath = regexp.MustCompile(`(?:\.\./)+[\w./-]+`)
)

// scan reads what the files of the components, and the shared ones, name.
func (l *links) scan(cfg Config) error {
	var errs []error
	files := nixFiles{}
	for _, root := range slices.Concat(slices.Sorted(maps.Keys(cfg.Components)), []string{"nix", "scripts", nix.FlakeFile, "justfile"}) {
		if _, err := fs.Stat(l.tree, root); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		errs = append(errs, fs.WalkDir(l.tree, root, func(name string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case d.IsDir() && (gograph.SkippedDir(d.Name()) || d.Name() == "node_modules"):
				return fs.SkipDir
			case !d.Type().IsRegular():
				return nil
			}
			isGo, isNix := strings.HasSuffix(name, ".go"), strings.HasSuffix(name, ".nix")
			if !isGo && !isNix && path.Base(name) != "justfile" && !strings.HasSuffix(name, ".sh") {
				return nil
			}
			data, err := fs.ReadFile(l.tree, name)
			if err != nil {
				return fmt.Errorf("read what %s names: %w", name, err)
			}
			switch {
			case isGo:
				l.scanGo(cfg, name, data)
			case isNix:
				files[name] = string(data)
			default:
				l.scanScript(cfg, name, data)
			}
			return nil
		}))
	}
	return errors.Join(append(errs, l.scanNix(cfg, files))...)
}

func (l *links) scanGo(cfg Config, name string, data []byte) {
	dir, test := path.Dir(name), strings.HasSuffix(name, testFileSuffix)
	if !test && mainClause.Match(data) {
		l.programs[dir] = true
	}
	for _, m := range goPath.FindAll(data, -1) {
		named := dir
		for _, element := range goString.FindAllSubmatch(m, -1) {
			named = path.Join(named, string(element[1]))
		}
		if named == wholeModule || strings.HasPrefix(named, "*") {
			only, known := l.rootReaders[dir]
			l.rootReaders[dir] = test && (only || !known)
		}
		if cfg.owned(named) {
			of(l.reads, dir).add(test, named)
		}
	}
	for _, m := range goString.FindAllSubmatch(data, -1) {
		named := string(m[1])
		if !strings.Contains(named, "/") {
			continue
		}
		named = strings.TrimPrefix(strings.TrimPrefix(named, "./"), l.module+"/")
		if below, prefix := strings.CutSuffix(named, "/"); prefix && strings.Contains(below, "/") {
			named = gograph.Below(below)
		}
		if componentOfDir(named) != ciDir {
			of(l.runs, dir).add(test, l.matching(named)...)
		}
	}
}

// scanScript reads a justfile or a shell script. What a component's dist
// recipe builds from is known from there; the rest is its tests'.
func (l *links) scanScript(cfg Config, name string, data []byte) {
	owner := componentOfDir(name)
	c, owned := cfg.Components[owner]
	for _, m := range testdataPath.FindAll(data, -1) {
		named := l.rooted(cfg, name, string(m))
		if !owned {
			l.taken[named] = append(l.taken[named], owner)
		} else if cfg.owned(named) {
			of(l.names, owner).add(true, named)
		}
	}
	if !owned {
		return
	}
	for _, m := range relativePath.FindAll(data, -1) {
		if named := path.Join(owner, string(m)); cfg.owned(named) {
			of(l.names, owner).add(true, named)
		}
	}
	for _, m := range packagePath.FindAll(data, -1) {
		for _, at := range []string{path.Clean(string(m)), path.Join(owner, string(m))} {
			for _, dir := range l.matching(at) {
				if !slices.ContainsFunc(c.Jobs, func(j Job) bool { return slices.Contains(j.Covers, componentOfDir(dir)) }) {
					of(l.packages, owner).add(true, dir)
				}
			}
		}
	}
}

// owned reports whether a component's directory holds the path name.
func (cfg Config) owned(name string) bool {
	_, ok := cfg.Components[componentOfDir(name)]
	return ok
}

// matching are the packages pattern names, none for one that names no package.
func (l *links) matching(pattern string) []string {
	if _, ok := l.graph[pattern]; ok {
		return []string{pattern}
	}
	if _, recursive := gograph.Subtree(pattern); !recursive {
		return nil
	}
	var dirs []string
	for dir := range l.graph {
		if gograph.Matches(pattern, dir) {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// rooted is the path named in the file name, from the repository's root.
func (l *links) rooted(cfg Config, name, named string) string {
	if named := path.Clean(named); cfg.owned(named) {
		return named
	}
	return path.Join(path.Dir(name), named)
}

// checkRootReaders holds root-readers to the packages found to be some, and
// one that reads the whole module to a job that every component's change runs.
func (l *links) checkRootReaders(cfg Config) error {
	var errs []error
	for _, dir := range slices.Sorted(maps.Keys(l.rootReaders)) {
		if _, declared := cfg.RootReaders[dir]; !declared {
			errs = append(errs, fmt.Errorf("%s reads from the repository's root and is not in root-readers: name the files of other components it reads, or none", dir))
		}
	}
	owners := set{}
	for dir := range l.graph {
		if owner := componentOfDir(dir); owner != ciDir {
			owners[owner] = true
		}
	}
	for _, dir := range slices.Sorted(maps.Keys(cfg.RootReaders)) {
		if _, found := l.rootReaders[dir]; !found && !slices.Contains(cfg.RootReaders[dir], wholeModule) {
			errs = append(errs, fmt.Errorf("root-readers names %s, which does not read from the repository's root", dir))
		}
		for _, name := range cfg.RootReaders[dir] {
			if name == wholeModule {
				errs = append(errs, l.checkRuleJob(cfg, dir, owners))
			} else if _, err := fs.Stat(l.tree, name); err != nil || !cfg.owned(name) {
				errs = append(errs, fmt.Errorf("root-readers has %s read %q, which is no path of a component", dir, name))
			}
		}
	}
	return errors.Join(errs...)
}

var namedTest = regexp.MustCompile(`\bTest\w+`)

// checkRuleJob holds the package dir to a job that every one of owners has
// cover it and that runs a test of it by name.
func (l *links) checkRuleJob(cfg Config, dir string, owners set) error {
	have, err := testsIn(l.tree, dir)
	if err != nil {
		return fmt.Errorf("root-readers has %s read the whole module: %w", dir, err)
	}
	for _, c := range cfg.Components {
		for _, j := range c.Jobs {
			runs := slices.Contains(strings.FieldsFunc(j.Run, func(r rune) bool { return r == ' ' || r == '\'' }), "./"+dir) &&
				slices.ContainsFunc(namedTest.FindAllString(j.Run, -1), func(test string) bool { return have[test] })
			covers := true
			for owner := range owners {
				covers = covers && slices.Contains(j.Covers, owner)
			}
			if runs && covers {
				return nil
			}
		}
	}
	return fmt.Errorf("root-readers has %s read the whole module, but no job covering every component runs a test of ./%s by name", dir, dir)
}

// change is what a range of commits changed.
type change struct {
	// shared are the files and Go packages that reach every component building
	// from any part of theirs.
	shared, sharedPackages []string
	// packages are the Go packages whose sources alone changed, which reach
	// only what imports or runs them.
	packages set
	// tests are the files only tests and checks see, and files all of them.
	tests, files []string
}

var generated = regexp.MustCompile(`(?m)^// Code generated .* DO NOT EDIT\.?$`)

// split tells them apart. A file is only the tests' when it is a Nix file of
// checks alone, or when it is a test's source or in a testdata directory, and neither a package that is built embeds it nor
// a Nix file takes it. Outside the components and ci, everything
// is shared, but for what a component names as its own.
func (l links) split(components map[string]Component, files []string, packages packageChange) (change, error) {
	c := change{files: files, packages: set{}}
	embedded := map[string]string{}
	for dir, p := range l.graph {
		embeds := p.Embeds
		if l.nixTests[dir] {
			embeds = slices.Concat(embeds, p.TestEmbeds)
		}
		for _, name := range embeds {
			embedded[name] = dir
		}
	}
	for _, file := range files {
		of, embeds := path.Dir(file), false
		for name := file; name != "." && !embeds; name = path.Dir(name) {
			if dir, ok := embedded[name]; ok {
				of, embeds = dir, true
			}
		}
		test := strings.HasSuffix(file, testFileSuffix) || slices.Contains(strings.Split(path.Dir(file), "/"), testdataDir)
		_, owned := components[componentOfDir(file)]
		takers := l.takers(file)
		switch {
		case ownFile(components, file):
			c.tests = append(c.tests, file)
		case !owned && componentOfDir(file) != ciDir:
			c.shared = append(c.shared, file)
		case l.checkFiles[file]:
			c.tests = append(c.tests, file)
		case l.helpers[of] && (embeds || !test) && len(takers) == 0:
			c.tests = append(c.tests, file)
			c.packages[of] = true
		case test && !embeds && len(takers) == 0 && !l.nixTested(file):
			c.tests = append(c.tests, file)
		case owned && !test && !embeds && !slices.ContainsFunc(takers, func(by string) bool { return by != componentOfDir(file) }):
			source, err := l.source(file)
			if err != nil {
				return change{}, err
			}
			if source {
				c.packages[of] = true
			} else {
				c.shared = append(c.shared, file)
			}
		default:
			c.shared = append(c.shared, file)
		}
	}
	for _, dir := range packages.tested {
		if l.helpers[dir] || l.nixTests[dir] {
			c.packages[dir] = true
		}
		c.tests = append(c.tests, dir+"/")
	}
	for _, dir := range packages.imported {
		c.packages[dir] = true
	}
	for _, dir := range packages.built {
		if l.helpers[dir] {
			c.packages[dir] = true
		} else {
			c.sharedPackages = append(c.sharedPackages, dir)
		}
	}
	for dir, read := range l.reads {
		if l.readsAny(read.built, files) {
			c.packages[dir] = true
		}
	}
	return c, nil
}

// source reports whether file is a Go source written by hand of a package in
// the graph, which nothing sees but through that package. A deleted file is
// none, for what it was cannot be read.
func (l links) source(file string) (bool, error) {
	if _, ok := l.graph[path.Dir(file)]; !ok || !strings.HasSuffix(file, ".go") {
		return false, nil
	}
	data, err := fs.ReadFile(l.tree, file)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read the changed %s: %w", file, err)
	}
	return !generated.Match(data) && !strings.Contains(string(data), `import "C"`), nil
}

func (l links) takers(file string) []string {
	var by []string
	for taken, names := range l.taken {
		if under(taken, file) {
			by = append(by, names...)
		}
	}
	return by
}

// nixTested reports whether file belongs to the tests of a package a Nix
// derivation compiles them of.
func (l links) nixTested(file string) bool {
	for dir := path.Dir(file); dir != "."; dir = path.Dir(dir) {
		if _, ok := l.graph[dir]; ok {
			return l.nixTests[dir]
		}
	}
	return false
}

// readsAny reports whether one of files is at or below one of paths. A test's
// source is read by none but its own package.
func (l links) readsAny(paths, files []string) bool {
	return slices.ContainsFunc(files, func(file string) bool {
		return !strings.HasSuffix(file, testFileSuffix) && slices.ContainsFunc(paths, func(p string) bool { return under(p, file) })
	})
}

func under(p, file string) bool {
	return file == p || strings.HasPrefix(file, p+"/")
}

// affected is every component c affects. What a shared file reaches is every
// component building from the one it is in, and so on. What a package reaches is
// the components whose packages import it, and those that declare a need of one
// or take its Nix package. What only tests see, or reaches only a component's
// tests, goes no further than the components whose tests compile, run or read it.
func (l links) affected(components map[string]Component, c change) []string {
	shared := affected(components, l.imports, c.shared, c.sharedPackages)
	hit := set{}
	for _, name := range shared {
		hit[name] = true
	}
	for name := range components {
		if l.builds[name].meets(c.packages) || l.readsAny(of(l.names, name).built, c.files) {
			hit[name] = true
		}
	}
	built := needing(components, l.needs, hit)
	hit = maps.Clone(built)
	for name := range components {
		if built[name] {
			continue
		}
		hit[name] = l.tests[name].meets(c.packages) ||
			l.readsAny(of(l.names, name).tested, c.files) ||
			slices.ContainsFunc(l.testImports[name], func(of string) bool { return slices.Contains(shared, of) }) ||
			slices.ContainsFunc(of(l.needs, name).tested, func(of string) bool { return built[of] }) ||
			slices.ContainsFunc(c.tests, func(file string) bool { return owns(name, components[name], file) })
	}
	for dir, read := range l.reads {
		if owner := componentOfDir(dir); !hit[owner] && l.readsAny(read.tested, c.files) {
			hit[owner] = true
		}
	}
	maps.DeleteFunc(hit, func(_ string, is bool) bool { return !is })
	return slices.Sorted(maps.Keys(hit))
}

// needing is hit and every component that depends on one of it, or takes the
// Nix package of one in what it builds, directly or not.
func needing(components map[string]Component, needs map[string]*uses, hit set) set {
	all := maps.Clone(hit)
	for grew := true; grew; {
		grew = false
		for name, c := range components {
			if !all[name] && slices.ContainsFunc(slices.Concat(c.Depends, of(needs, name).built), func(of string) bool { return all[of] }) {
				all[name], grew = true, true
			}
		}
	}
	return all
}
