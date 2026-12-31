package main

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stubbedev/lys/lib/srcroot"
)

// Every package's licence list and Debian copyright, and the helper's
// Nix licences, are what packaging/licenses.json and the binaries the
// packages build give: a fork, a module or an embedded asset the
// binaries link with no licence, or a written file left stale, fails.
func TestThePackagesNameEveryLicenceTheyCarry(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Fatalf("the go tool lists what the packages link: %v", err)
	}
	if err := run([]string{"-check"}); err != nil {
		t.Fatal(err)
	}
}

const module = "example.com/m"

// tree is a module of a component whose justfile builds one command
// linking a third_party copy, as plan reads a repository.
func tree(registry string) fstest.MapFS {
	return files(map[string]string{
		"go.mod":                            "module example.com/m\n\ngo 1.25\n",
		"app/justfile":                      "dist:\n    just --justfile ../packaging/justfile --working-directory . go-build dist ./cmd/app\n",
		"app/cmd/app/main.go":               "package main\n\nimport _ \"example.com/m/lib/third_party/fork\"\n\nfunc main() {}\n",
		"app/packaging/rpm/lys-app.spec.in": "License: @LICENSE@\n",
		"app/LICENSE":                       "MIT License\n\nCopyright (c) 2026 Me\n\nPermission is granted.\n",
		"lib/third_party/fork/fork.go":      "package fork\n",
		"lib/third_party/fork/LICENSE":      "Copyright 2020 The Fork Authors\n\nPermission to use.\n",
		"packaging/licenses.json":           registry,
		"lib/third_party/gomath/LICENSE":    "Copyright 2009 The Go Authors.\n\nRedistribution.\n",
		"lib/third_party/gomath/gomath.go":  "package gomath\n",
	})
}

func files(texts map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, text := range texts {
		fsys[name] = &fstest.MapFile{Data: []byte(text)}
	}
	return fsys
}

// tools answers go list -deps for each list of mains it knows, as the
// go command would for the tree, and lists every file of the tree as
// git would.
type tools struct {
	tree    fstest.MapFS
	deps    map[string][]goPackage
	modules map[string]fstest.MapFS
}

func (f tools) Packages(mains []string) ([]goPackage, error) {
	pkgs, ok := f.deps[strings.Join(mains, " ")]
	if !ok {
		return nil, fmt.Errorf("go list -deps %v: not in the fake", mains)
	}
	return pkgs, nil
}

func (f tools) Tracked() ([]string, error) {
	return slices.Sorted(maps.Keys(f.tree)), nil
}

func (f tools) ModuleFiles(dir string) fs.FS { return f.modules[dir] }

func own(importPath string, goFiles ...string) goPackage {
	return goPackage{ImportPath: importPath, Dir: strings.TrimPrefix(importPath, module+"/"), GoFiles: goFiles, Module: module}
}

var stdRuntime = goPackage{ImportPath: "runtime", Standard: true}

func repo(tree fstest.MapFS, deps map[string][]goPackage) repository {
	return repository{tree: tree, tools: tools{tree: tree, deps: deps}, module: module}
}

var appDeps = map[string][]goPackage{
	module + "/app/cmd/app": {stdRuntime, own(module+"/lib/third_party/fork", "fork.go"), own(module+"/app/cmd/app", "main.go")},
}

const registryHead = `{"licenses": {"std": {"spdx": "BSD-3-Clause", "texts": ["lib/third_party/gomath/LICENSE"]}, "example.com/m/lib/third_party/gomath": {"spdx": "BSD-3-Clause", "texts": ["lib/third_party/gomath/LICENSE"]}`

// A package linking a fork lists its licence, and its Debian copyright
// carries the fork's copyright and text; without the fork in the
// registry, the plan fails naming its directory.
func TestAPackageCarriesTheLicenceOfAForkItLinks(t *testing.T) {
	planned, err := repo(tree(registryHead+`, "example.com/m/lib/third_party/fork": {"spdx": "ISC", "texts": ["lib/third_party/fork/LICENSE"]}}}`), appDeps).plan()
	if err != nil {
		t.Fatal(err)
	}
	if got := string(planned["app/packaging/licenses.spdx"]); got != "MIT AND BSD-3-Clause AND ISC\n" {
		t.Errorf("the licences are %q", got)
	}
	copyright := string(planned["app/packaging/debian/copyright"])
	for _, want := range []string{"Files: example.com/m/lib/third_party/fork/*\nCopyright: Copyright 2020 The Fork Authors\nLicense: ISC\n Copyright 2020 The Fork Authors\n .\n Permission to use.\n", "Files: std/*\n"} {
		if !strings.Contains(copyright, want) {
			t.Errorf("the copyright lacks %q:\n%s", want, copyright)
		}
	}
	if _, err := repo(tree(registryHead+`}}`), appDeps).plan(); err == nil || !strings.Contains(err.Error(), "lib/third_party/fork has no licence") || !strings.Contains(err.Error(), "the licence file lib/third_party/fork/LICENSE is in no entry") {
		t.Errorf("a fork missing from the registry plans with %v", err)
	}
}

// An expression keeps an OR whole and names it once however its entries
// wrote it, the repository's own licence first, and its Debian form is
// lower case.
func TestExpressionsKeepAlternatives(t *testing.T) {
	reg := registry{Licenses: map[string]entry{"a": {SPDX: "Unlicense OR BSD-3-Clause"}, "b": {SPDX: "MIT AND Apache-2.0"}, "c": {SPDX: "(Unlicense OR BSD-3-Clause) AND MIT"}}}
	used := map[string]use{"a": {}, "b": {}, "c": {}}
	if got := expression(reg, used); got != "MIT AND (Unlicense OR BSD-3-Clause) AND Apache-2.0" {
		t.Errorf("the expression is %q", got)
	}
	if got := debianExpression("MIT AND (Unlicense OR BSD-3-Clause)"); got != "MIT and (Unlicense or BSD-3-Clause)" {
		t.Errorf("the Debian expression is %q", got)
	}
}

// A package generated from a protocol's XML carries the protocol's
// licence and its <copyright> text; a binding of an XML the protocols'
// directory lacks fails; a Nix package's licences come from the Go
// packages its subPackages build.
func TestProtocolsAndNixPackagesCarryTheirLicences(t *testing.T) {
	registry := registryHead + `, "example.com/m/lib/third_party/fork": {"spdx": "ISC", "texts": ["lib/third_party/fork/LICENSE"]}},
		"nix": ["app/nix/app.nix"],
		"protocols": {"dir": "lib/protocols", "default": "MIT", "spdx": {"deco.xml": "LGPL-2.1-or-later"}}}`
	fsys := tree(registry)
	maps.Copy(fsys, files(map[string]string{
		"lib/protocols/deco.xml":     "<protocol>\n  <copyright>\n    Copyright 2015 Martin\n\n    This library is free software.\n  </copyright>\n</protocol>\n",
		"app/bind/bind.go":           "// Code generated by scanner from lys-lib/protocols/deco.xml; DO NOT EDIT.\n\npackage bind\n",
		"app/cmd/app/main.go":        "package main\n\nimport (\n\t_ \"example.com/m/app/bind\"\n\t_ \"example.com/m/lib/third_party/fork\"\n)\n\nfunc main() {}\n",
		"app/nix/app.nix":            "{lib}: { subPackages = [\"app/bind\"]; }\n",
		"app/bind/untouched_test.go": "package bind\n",
	}))
	bind := own(module+"/app/bind", "bind.go")
	deps := map[string][]goPackage{
		module + "/app/cmd/app": {stdRuntime, bind, own(module+"/lib/third_party/fork", "fork.go"), own(module+"/app/cmd/app", "main.go")},
		module + "/app/bind":    {bind},
	}
	planned, err := repo(fsys, deps).plan()
	if err != nil {
		t.Fatal(err)
	}
	if got := string(planned["app/packaging/licenses.spdx"]); got != "MIT AND BSD-3-Clause AND ISC AND LGPL-2.1-or-later\n" {
		t.Errorf("the licences are %q", got)
	}
	if want := "Files: lib/protocols/deco.xml\nCopyright: Copyright 2015 Martin\nLicense: LGPL-2.1-or-later\n Copyright 2015 Martin\n .\n This library is free software.\n"; !strings.Contains(string(planned["app/packaging/debian/copyright"]), want) {
		t.Errorf("the copyright lacks the protocol's notice:\n%s", planned["app/packaging/debian/copyright"])
	}
	if got := string(planned["app/nix/app.spdx"]); got != "MIT AND LGPL-2.1-or-later\n" {
		t.Errorf("the Nix package's licences are %q", got)
	}
	const head = "Format: https://www.debian.org/doc/packaging-manuals/copyright-format/1.0/\nUpstream-Name: lys-app\nSource: https://example.com/m/tree/main/app\n\n" +
		"Files: *\nCopyright: Copyright (c) 2026 Me\nLicense: MIT\n MIT License\n .\n Copyright (c) 2026 Me\n .\n Permission is granted.\n\nFiles: "
	for _, name := range []string{"app/packaging/debian/copyright", "app/nix/app.copyright"} {
		if got := string(planned[name]); !strings.HasPrefix(got, head) || !strings.Contains(got, "This library is free software.") {
			t.Errorf("%s is not the component's own licence, then the protocol's:\n%s", name, got)
		}
	}
	if got := string(planned["app/nix/app.copyright"]); strings.Contains(got, "The Fork Authors") {
		t.Errorf("the Nix package's copyright names a fork it does not link:\n%s", got)
	}
	delete(fsys, "lib/protocols/deco.xml")
	if _, err := repo(fsys, deps).plan(); err == nil || !strings.Contains(err.Error(), "deco.xml") {
		t.Errorf("a binding of a missing protocol plans with %v", err)
	}
}

// A module outside the repository carries the licence its own files
// state; one the registry does not name fails, naming its package.
func TestAModuleOutsideTheRepositoryCarriesItsOwnText(t *testing.T) {
	fsys := tree(registryHead + `, "example.com/m/lib/third_party/fork": {"spdx": "ISC", "texts": ["lib/third_party/fork/LICENSE"]}, "example.org/x": {"spdx": "Apache-2.0", "texts": ["LICENSE"]}}}`)
	x := goPackage{ImportPath: "example.org/x/y", Dir: "/cache/example.org/x@v1/y", GoFiles: []string{"y.go"}, Module: "example.org/x", ModuleDir: "/cache/example.org/x@v1"}
	deps := map[string][]goPackage{module + "/app/cmd/app": append(slices.Clone(appDeps[module+"/app/cmd/app"]), x)}
	r := repo(fsys, deps)
	r.tools = tools{tree: fsys, deps: deps, modules: map[string]fstest.MapFS{x.ModuleDir: files(map[string]string{"LICENSE": "Copyright 2021 X Authors\n\nApache terms.\n"})}}
	planned, err := r.plan()
	if err != nil {
		t.Fatal(err)
	}
	if want := "Files: example.org/x/*\nCopyright: Copyright 2021 X Authors\nLicense: Apache-2.0\n Copyright 2021 X Authors\n .\n Apache terms.\n"; !strings.Contains(string(planned["app/packaging/debian/copyright"]), want) {
		t.Errorf("the copyright lacks the module's text:\n%s", planned["app/packaging/debian/copyright"])
	}
	x.ImportPath, x.Module = "example.net/z", "example.net/z"
	deps[module+"/app/cmd/app"] = append(slices.Clone(appDeps[module+"/app/cmd/app"]), x)
	if _, err := r.plan(); err == nil || !strings.Contains(err.Error(), "the package example.net/z of the module example.net/z has no licence") {
		t.Errorf("a module missing from the registry plans with %v", err)
	}
}

// goTools lists the repository's own packages by their directory under
// the root, and the standard library's as standard.
func TestGoToolsListTheRepositorysPackages(t *testing.T) {
	root, mod, err := srcroot.Module(".")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := goTools{root: root, module: mod}.Packages([]string{mod + "/ci/licenses"})
	if err != nil {
		t.Fatal(err)
	}
	var self, std bool
	for _, p := range pkgs {
		self = self || p.ImportPath == mod+"/ci/licenses" && p.Dir == "ci/licenses" && p.Module == mod && slices.Contains(p.GoFiles, "toolchain.go")
		std = std || p.ImportPath == "fmt" && p.Standard
	}
	if !self || !std {
		t.Errorf("go list gave %+v, want ci/licenses by its directory under the root and fmt as standard", pkgs)
	}
	tracked, err := goTools{root: root, module: mod}.Tracked()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(tracked, "ci/licenses/main.go") {
		t.Errorf("git lists %d files, not ci/licenses/main.go", len(tracked))
	}
}

func TestGoToolsListWhatEveryArchitectureLinksWhateverTheHostIs(t *testing.T) {
	const mod = "example.com/perarch"
	root := t.TempDir()
	for name, text := range map[string]string{
		"go.mod":                 "module " + mod + "\n\ngo 1.24\n",
		"main.go":                "package main\n\nfunc main() { run() }\n",
		"run_amd64.go":           "package main\n\nimport \"" + mod + "/onamd64\"\n\nfunc run() { onamd64.Run() }\n",
		"run_arm64.go":           "package main\n\nimport \"" + mod + "/onarm64\"\n\nfunc run() { onarm64.Run() }\n",
		"onamd64/onamd64.go":     "package onamd64\n\nfunc Run() {}\n",
		"onarm64/onarm64.go":     "package onarm64\n\nfunc Run() {}\n",
		"elsewhere/elsewhere.go": "package elsewhere\n\nfunc Run() {}\n",
	} {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	type listed struct{ dir, files string }
	want := map[string]listed{
		mod:              {".", "main.go run_amd64.go run_arm64.go"},
		mod + "/onamd64": {"onamd64", "onamd64.go"},
		mod + "/onarm64": {"onarm64", "onarm64.go"},
	}
	for _, host := range []string{"amd64", "arm64", "riscv64"} {
		t.Run(host, func(t *testing.T) {
			t.Setenv("GOARCH", host)
			pkgs, err := goTools{root: root, module: mod}.Packages([]string{mod})
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]listed{}
			for _, p := range pkgs {
				if !p.Standard {
					got[p.ImportPath] = listed{p.Dir, strings.Join(p.GoFiles, " ")}
				}
			}
			if !maps.Equal(got, want) {
				t.Errorf("on %s go list gave %v, want %v", host, got, want)
			}
		})
	}
}
