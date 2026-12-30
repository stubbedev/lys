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
)

const (
	testFileSuffix = "_test.go"
	testdataDir    = "testdata"
	// rootFinder is the package a Go package finds the repository's root by, to
	// read files its imports do not name.
	rootFinder = "lib/srcroot"
	ciDir      = "ci"
)

// links are how a change reaches the components it was not made in.
type links struct {
	graph packageGraph
	// nixTests are the packages whose tests a Nix derivation compiles, which
	// makes them something built: the VM checks of any component may run them.
	nixTests map[string]bool
	// imports are the components of the packages a component's own import,
	// which are part of what it builds, and testImports those of the packages
	// only its tests do.
	imports, testImports map[string][]string
	// helpers are the packages only tests import, and testHelpers those a
	// component's tests reach.
	helpers     map[string]bool
	testHelpers map[string][]string
	// reads are the paths of other components a component's files name.
	reads map[string][]string
	// taken are the test data and resources Nix files and shared scripts name,
	// which count as built from like nixTests.
	taken []string
	// rootReaders are the Go packages that name the repository's root, or
	// import rootFinder, to read files there.
	rootReaders map[string]bool
}

// readLinks derives them from the Go package graph and the tree.
func readLinks(tree fs.FS, cfg Config) (links, error) {
	graph, err := readPackageGraph(tree, cfg.Components)
	if err != nil {
		return links{}, err
	}
	l := links{graph: graph, nixTests: map[string]bool{}, reads: map[string][]string{}, rootReaders: map[string]bool{}}
	for dir, p := range graph {
		if componentOfDir(dir) != ciDir && slices.Contains(slices.Concat(p.Imports, p.TestImports), rootFinder) {
			l.rootReaders[dir] = true
		}
	}
	if err := errors.Join(l.scan(tree, cfg.Components), l.checkRootReaders(cfg)); err != nil {
		return links{}, err
	}
	for dir, read := range cfg.RootReaders {
		owner := componentOfDir(dir)
		l.reads[owner] = append(l.reads[owner], read...)
	}
	l.helpers = l.graph.testOnly(l.nixTests)
	return l, l.follow()
}

// testOnly are the packages that something imports, but nothing that is built:
// only tests, those of nixTests apart, or another such package.
func (g packageGraph) testOnly(nixTests map[string]bool) map[string]bool {
	only := map[string]bool{}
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

// follow fills in what the components import.
func (l *links) follow() error {
	l.imports, l.testImports, l.testHelpers = map[string][]string{}, map[string][]string{}, map[string][]string{}
	known := map[string][]string{}
	add := func(owner string, dirs []string, tests bool) error {
		for _, dir := range dirs {
			reached, err := l.graph.deps(dir, known)
			if err != nil {
				return fmt.Errorf("the imports of %s: %w", owner, err)
			}
			for _, d := range append(slices.Clone(reached), dir) {
				if tests && l.helpers[d] {
					l.testHelpers[owner] = append(l.testHelpers[owner], d)
				}
				if c := componentOfDir(d); c != owner {
					into := l.imports
					if tests {
						into = l.testImports
					}
					into[owner] = append(into[owner], c)
				}
			}
		}
		return nil
	}
	for dir, p := range l.graph {
		owner := componentOfDir(dir)
		if err := errors.Join(add(owner, p.Imports, l.helpers[dir]), add(owner, p.TestImports, !l.nixTests[dir])); err != nil {
			return err
		}
	}
	for _, of := range []map[string][]string{l.imports, l.testImports, l.testHelpers} {
		for name := range of {
			slices.Sort(of[name])
			of[name] = slices.Compact(of[name])
		}
	}
	return nil
}

var (
	// goPath is a path of a Go file that leads out of its directory, in one
	// string or as the leading strings of a list of its elements.
	goPath   = regexp.MustCompile("[\"`]\\.\\.(?:/[^\"`\\n]*)?[\"`](?:\\s*,\\s*\"[^\"\\n]*\")*")
	goString = regexp.MustCompile("[\"`]([^\"`]*)[\"`]")
	nixPath  = regexp.MustCompile(`(?:\.\./)+[\w./-]+`)
	// testdataPath is a path into a testdata directory in any other file.
	testdataPath = regexp.MustCompile(`[\w./+-]*\btestdata\b[\w./+-]*`)
	// nixGoTests is the value of a goTests attribute, the packages whose tests
	// nix/go.nix gives a derivation the sources of.
	nixGoTests = regexp.MustCompile(`\bgoTests\s*=\s*([^;]*);`)
	// nixResources is the value of a resources attribute, the paths nix/go.nix
	// adds to a derivation's sources, the tests in them included.
	nixResources = regexp.MustCompile(`\bresources\s*=\s*([^;]*);`)
	nixString    = regexp.MustCompile(`"([^"$\n]*)(\$\{\w+\}")?`)
)

// goTestsLibrary is the file that takes goTests and names no package by it.
const goTestsLibrary = "nix/go.nix"

// scan reads what the files of the components, and the shared ones, name.
func (l *links) scan(tree fs.FS, components map[string]Component) error {
	shared := []string{"nix", "scripts", "flake.nix", "justfile"}
	var errs []error
	for _, root := range slices.Concat(slices.Sorted(maps.Keys(components)), shared) {
		if _, err := fs.Stat(tree, root); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		errs = append(errs, fs.WalkDir(tree, root, func(name string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case d.IsDir() && (gograph.SkippedDir(d.Name()) || d.Name() == "node_modules"):
				return fs.SkipDir
			case !d.Type().IsRegular():
				return nil
			}
			return l.scanFile(tree, components, name)
		}))
	}
	return errors.Join(errs...)
}

func (l *links) scanFile(tree fs.FS, components map[string]Component, name string) error {
	isGo, isNix := strings.HasSuffix(name, ".go"), strings.HasSuffix(name, ".nix")
	if !isGo && !isNix && path.Base(name) != "justfile" && !strings.HasSuffix(name, ".sh") {
		return nil
	}
	data, err := fs.ReadFile(tree, name)
	if err != nil {
		return fmt.Errorf("read what %s names: %w", name, err)
	}
	owner := componentOfDir(name)
	read := func(named string) {
		c := componentOfDir(named)
		if _, ok := components[c]; ok && c != owner {
			l.reads[owner] = append(l.reads[owner], named)
		}
	}
	if isGo {
		for _, m := range goPath.FindAll(data, -1) {
			named := path.Dir(name)
			for _, element := range goString.FindAllSubmatch(m, -1) {
				named = path.Join(named, string(element[1]))
			}
			if named == "." || strings.HasPrefix(named, "*") {
				l.rootReaders[path.Dir(name)] = true
			}
			read(named)
		}
		return nil
	}
	_, owned := components[owner]
	for _, m := range testdataPath.FindAll(data, -1) {
		named := path.Clean(string(m))
		if _, ok := components[componentOfDir(named)]; !ok {
			named = path.Join(path.Dir(name), named)
		}
		if isNix || !owned {
			l.taken = append(l.taken, named)
		} else {
			read(named)
		}
	}
	if !isNix || name == goTestsLibrary {
		return nil
	}
	for _, m := range nixPath.FindAll(data, -1) {
		read(path.Join(path.Dir(name), string(m)))
	}
	for _, value := range nixResources.FindAllSubmatch(data, -1) {
		for _, m := range nixString.FindAllSubmatch(value[1], -1) {
			l.taken = append(l.taken, string(m[1]))
		}
	}
	return l.scanGoTests(name, data)
}

// scanGoTests notes the packages the Nix file name has the tests of. One it
// computes the end of is each package a string of the file completes.
func (l *links) scanGoTests(name string, data []byte) error {
	for _, value := range nixGoTests.FindAllSubmatch(data, -1) {
		found := strings.Trim(string(value[1]), " \n[]") == ""
		note := func(dir string) {
			if _, ok := l.graph[dir]; ok {
				l.nixTests[dir], found = true, true
			}
		}
		for _, m := range nixString.FindAllSubmatch(value[1], -1) {
			note(string(m[1]))
			if len(m[2]) == 0 {
				continue
			}
			for _, end := range nixString.FindAllSubmatch(data, -1) {
				note(string(m[1]) + string(end[1]))
			}
		}
		if !found {
			return fmt.Errorf("%s sets goTests to %q, which names no Go package: spell the packages in that file, for the plan to know whose tests a check runs", name, value[1])
		}
	}
	return nil
}

// checkRootReaders holds root-readers to the packages found to be some.
func (l links) checkRootReaders(cfg Config) error {
	var errs []error
	for _, dir := range slices.Sorted(maps.Keys(l.rootReaders)) {
		if _, declared := cfg.RootReaders[dir]; !declared {
			errs = append(errs, fmt.Errorf("%s reads from the repository's root and is not in root-readers: name the test data of other components it reads, or none", dir))
		}
	}
	for _, dir := range slices.Sorted(maps.Keys(cfg.RootReaders)) {
		if !l.rootReaders[dir] {
			errs = append(errs, fmt.Errorf("root-readers names %s, which does not read from the repository's root", dir))
		}
		for _, name := range cfg.RootReaders[dir] {
			if _, ok := cfg.Components[componentOfDir(name)]; !ok {
				errs = append(errs, fmt.Errorf("root-readers has %s read %q, which is in no component", dir, name))
			}
		}
	}
	return errors.Join(errs...)
}

// change is what a range of commits changed: what the components build from,
// and what only their tests do.
type change struct {
	files, goPackages []string
	testFiles         []string
	helpers           []string
}

// split tells the two apart. A file is only the tests' when it is a test's
// source, in a testdata directory, or of a package only tests import, and
// neither a package that is built embeds it nor a Nix file takes it. Outside
// the components and ci, everything is shared.
func (l links) split(components map[string]Component, files []string, packages packageChange) change {
	var c change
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
		of := path.Dir(file)
		for name := file; name != "."; name = path.Dir(name) {
			if dir, ok := embedded[name]; ok {
				of = dir
				break
			}
		}
		_, embeds := embedded[file]
		embeds = embeds || of != path.Dir(file)
		helper := l.helpers[of]
		test := strings.HasSuffix(file, testFileSuffix) || slices.Contains(strings.Split(path.Dir(file), "/"), testdataDir)
		_, owned := components[componentOfDir(file)]
		owned = owned || componentOfDir(file) == ciDir
		if !owned || !helper && (embeds || !test) || under(l.taken, file) || l.nixTested(file) {
			c.files = append(c.files, file)
			continue
		}
		c.testFiles = append(c.testFiles, file)
		if helper && (embeds || !test) {
			c.helpers = append(c.helpers, of)
		}
	}
	for _, dir := range slices.Concat(packages.built, packages.tested) {
		_, there := l.graph[dir]
		switch {
		case l.helpers[dir]:
			c.helpers = append(c.helpers, dir)
		case !there || l.nixTests[dir] || slices.Contains(packages.built, dir):
			c.goPackages = append(c.goPackages, dir)
			continue
		}
		c.testFiles = append(c.testFiles, dir+"/")
	}
	return c
}

// nixTested reports whether file belongs to the tests of a package a Nix
// derivation compiles them of.
func (l links) nixTested(file string) bool {
	dir := path.Dir(file)
	for dir != "." {
		if _, ok := l.graph[dir]; ok {
			return l.nixTests[dir]
		}
		dir = path.Dir(dir)
	}
	return false
}

func under(paths []string, file string) bool {
	return slices.ContainsFunc(paths, func(p string) bool { return file == p || strings.HasPrefix(file, strings.TrimSuffix(p, "/")+"/") })
}

// affected is every component c affects. What a component builds from reaches
// what is built from it in turn. What only its tests do reaches the component,
// and the others whose tests compile or read it; a test's source is read by
// none but its own package.
func (l links) affected(components map[string]Component, c change) []string {
	names := affected(components, l.imports, c.files, c.goPackages)
	hit := map[string]bool{}
	for _, name := range names {
		hit[name] = true
	}
	reached := func(name string) bool {
		if slices.ContainsFunc(l.testImports[name], func(of string) bool { return slices.Contains(names, of) }) {
			return true
		}
		if slices.ContainsFunc(l.testHelpers[name], func(of string) bool { return slices.Contains(c.helpers, of) }) {
			return true
		}
		if slices.ContainsFunc(c.testFiles, func(file string) bool { return owns(name, components[name], file) }) {
			return true
		}
		return slices.ContainsFunc(slices.Concat(c.files, c.testFiles), func(file string) bool {
			return !strings.HasSuffix(file, testFileSuffix) && under(l.reads[name], file)
		})
	}
	for name := range components {
		if !hit[name] && reached(name) {
			hit[name] = true
		}
	}
	return slices.Sorted(maps.Keys(hit))
}
