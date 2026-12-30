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

	"github.com/stubbedev/lys/ci/internal/nix"
)

const (
	// goTestsLibrary is the file that takes goTests and names no package by it.
	goTestsLibrary = "nix/go.nix"
)

var (
	nixComment = regexp.MustCompile(`(?m)^\s*#.*$`)
	// flakeModule is a file the flake is made of, by the component whose checks
	// it holds or by its path alone.
	flakeModule = regexp.MustCompile(`(?m)^\s*(?:\(checks "([\w-]+)" )?\./([\w./-]+\.nix)\)?$`)
	// nixPackage and nixPackageSet are where a package is defined.
	nixPackage    = regexp.MustCompile(`\bpackages\.([a-z][\w-]*)\s*=`)
	nixPackageSet = regexp.MustCompile(`\bpackages\s*=\s*\{`)
	nixAttribute  = regexp.MustCompile(`(?m)^\s*([a-z]+(?:-[a-z]+)+)\s*=`)
	nixWord       = regexp.MustCompile(`[a-z][\w-]*`)
	// nixAlias gives the flake's packages the name that nixReference and
	// nixInherit know them by.
	nixAlias = regexp.MustCompile(`\bpackages = self\.packages\.\$\{[^}]*\};`)
	// nixReference, nixInherit and nixWith take packages or modules by name,
	// and nixEveryModule those of every component.
	nixReference   = regexp.MustCompile(`\b(?:packages(?:\.\$\{[^}]*\})?|nixosModules|homeModules)\.([a-z][\w-]*)`)
	nixInherit     = regexp.MustCompile(`\binherit \((?:self'?\.)?packages\)([^;]*);`)
	nixWith        = regexp.MustCompile(`\bwith self\.(?:nixosModules|homeModules); \[([^\]]*)\]`)
	nixEveryModule = regexp.MustCompile(`\battrValues self\.(?:nixosModules|homeModules)\b`)
	// nixNamed is the package of a name the file is given, which the file that
	// gives it owns.
	nixNamed = regexp.MustCompile(`\bself\.packages\.\$\{[^}]*\}\.\$\{name\}`)
	// nixFlake is any use of the flake's packages or modules.
	nixFlake = regexp.MustCompile(`\bself'?\.(?:packages|nixosModules|homeModules)\b.*`)
	nixPath  = regexp.MustCompile(`(?:\.\.?/)+[\w./-]+`)
	// nixGoTests is the value of a goTests attribute, the packages whose tests
	// nix/go.nix gives a derivation the sources of.
	nixGoTests = regexp.MustCompile(`\bgoTests\s*=\s*([^;]*);`)
	// nixResources is the value of a resources attribute, the paths nix/go.nix
	// adds to a derivation's sources, the tests in them included.
	nixResources = regexp.MustCompile(`\bresources\s*=\s*([^;]*);`)
	nixString    = regexp.MustCompile(`"([^"$\n]*)(\$\{\w+\}")?`)
)

// nixFiles are the Nix files of the components and nix/, by path.
type nixFiles map[string]string

// scanNix reads what the Nix files of each component take: those its flake
// modules import, the files of its directory that none does counted with what
// it builds.
func (l *links) scanNix(cfg Config, files nixFiles) error {
	var errs []error
	for name, text := range files {
		files[name] = nixComment.ReplaceAllString(text, "")
	}
	for name, text := range files {
		errs = append(errs, l.scanTaken(cfg, name, text))
	}
	if _, ok := files[nix.FlakeFile]; !ok {
		return fmt.Errorf("%s, which names the Nix files of each component, is not there", nix.FlakeFile)
	}
	providers := files.providers()
	built, checks := map[string][]string{}, map[string][]string{}
	for _, m := range flakeModule.FindAllStringSubmatch(files[nix.FlakeFile], -1) {
		checked, file := m[1], m[2]
		if _, ok := files[file]; !ok {
			errs = append(errs, fmt.Errorf("%s imports %s, which is no Nix file of a component or nix/", nix.FlakeFile, file))
			continue
		}
		if checked != "" {
			checks[checked] = append(checks[checked], file)
			continue
		}
		for name, c := range cfg.Components {
			if !c.AffectsAll && (componentOfDir(file) == name || slices.Contains(c.Paths, file)) {
				built[name] = append(built[name], file)
			}
		}
	}
	checked := files.imported(slices.Concat(slices.Collect(maps.Values(checks))...))
	for file := range files {
		if name := componentOfDir(file); cfg.owned(file) && !checked[file] {
			built[name] = append(built[name], file)
		}
	}
	shipped := files.imported(slices.Concat(slices.Collect(maps.Values(built))...))
	for file := range checked {
		l.checkFiles[file] = cfg.owned(file) && !shipped[file]
	}
	for name := range cfg.Components {
		for file := range files.imported(built[name]) {
			errs = append(errs, l.takeNix(cfg, files, providers, name, file, false))
		}
		for file := range files.imported(checks[name]) {
			errs = append(errs, l.takeNix(cfg, files, providers, name, file, true))
		}
	}
	return errors.Join(errs...)
}

// providers are the files that define each package of the flake.
func (files nixFiles) providers() map[string]string {
	by := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		text := files[name]
		for _, m := range nixPackage.FindAllStringSubmatch(text, -1) {
			by[m[1]] = name
		}
		if componentOfDir(name) != "nix" && nixPackageSet.MatchString(text) {
			for _, m := range nixAttribute.FindAllStringSubmatch(text, -1) {
				by[m[1]] = name
			}
		}
	}
	return by
}

// imported is roots and every file they import, directly or not.
func (files nixFiles) imported(roots []string) set {
	reached := set{}
	for roots = slices.Clone(roots); len(roots) > 0; {
		name := roots[len(roots)-1]
		roots = roots[:len(roots)-1]
		if reached[name] {
			continue
		}
		reached[name] = true
		for _, m := range nixPath.FindAllString(files[name], -1) {
			at := path.Join(path.Dir(name), m)
			for _, file := range []string{at, path.Join(at, "default.nix")} {
				if _, ok := files[file]; ok {
					roots = append(roots, file)
				}
			}
		}
	}
	return reached
}

// takeNix notes for the component name what file takes. The package of a
// component is all its programs; one of another name is the program of that
// name, where there is one.
func (l *links) takeNix(cfg Config, files nixFiles, providers map[string]string, name, file string, tested bool) error {
	text := files[file]
	taken := set{}
	if nixEveryModule.MatchString(text) {
		for provided := range providers {
			taken[provided] = true
		}
	}
	for _, form := range []*regexp.Regexp{nixReference, nixInherit, nixWith} {
		for _, m := range form.FindAllStringSubmatch(text, -1) {
			for _, word := range nixWord.FindAllString(m[1], -1) {
				if _, ok := providers[word]; ok {
					taken[word] = true
				}
			}
		}
	}
	for provided := range taken {
		provider := componentOfDir(providers[provided])
		if !cfg.owned(provider) || provider == name {
			continue
		}
		program := path.Join(provider, "cmd", provided)
		if _, ok := l.graph[program]; ok && provided != "lys-"+provider {
			of(l.packages, name).add(tested, program)
		} else {
			of(l.needs, name).add(tested, provider)
		}
	}
	for _, m := range nixPath.FindAllString(text, -1) {
		named := path.Join(path.Dir(file), m)
		if componentOfDir(named) != name && cfg.owned(named) {
			of(l.names, name).add(tested, named)
		}
	}
	for _, m := range packagePath.FindAllString(text, -1) {
		of(l.packages, name).add(tested, l.matching(path.Clean(m))...)
	}
	return unknownNix(file, text)
}

// unknownNix refuses a file that takes a package or a module in a form that
// takeNix does not read.
func unknownNix(file, text string) error {
	for _, form := range []*regexp.Regexp{nixAlias, nixNamed, nixEveryModule, nixInherit, nixWith, nixReference} {
		text = form.ReplaceAllString(text, "")
	}
	if left := nixFlake.FindString(text); left != "" {
		return fmt.Errorf("%s takes a package or a module of the flake as %q, a form the plan does not read: name it as packages.<name> or teach %s the form", file, left, "ci/affected/nixlinks.go")
	}
	return nil
}

// scanTaken notes the test data, resources and tests that a derivation of the
// file name has.
func (l *links) scanTaken(cfg Config, name, text string) error {
	owner := componentOfDir(name)
	for _, m := range testdataPath.FindAllString(text, -1) {
		named := l.rooted(cfg, name, m)
		l.taken[named] = append(l.taken[named], owner)
	}
	if name == goTestsLibrary {
		return nil
	}
	for _, value := range nixResources.FindAllStringSubmatch(text, -1) {
		for _, m := range nixString.FindAllStringSubmatch(value[1], -1) {
			if _, err := fs.Stat(l.tree, m[1]); err == nil {
				l.taken[m[1]] = append(l.taken[m[1]], owner)
			}
		}
	}
	return l.scanGoTests(name, text)
}

// scanGoTests notes the packages the Nix file name has the tests of. One it
// computes the end of is each package a string of the file completes.
func (l *links) scanGoTests(name, text string) error {
	for _, value := range nixGoTests.FindAllStringSubmatch(text, -1) {
		found := strings.Trim(value[1], " \n[]") == ""
		note := func(dir string) {
			if _, ok := l.graph[dir]; ok {
				l.nixTests[dir], found = true, true
			}
		}
		for _, m := range nixString.FindAllStringSubmatch(value[1], -1) {
			note(m[1])
			if m[2] == "" {
				continue
			}
			for _, end := range nixString.FindAllStringSubmatch(text, -1) {
				note(m[1] + end[1])
			}
		}
		if !found {
			return fmt.Errorf("%s sets goTests to %q, which names no Go package: spell the packages in that file, for the plan to know whose tests a check runs", name, value[1])
		}
	}
	return nil
}
