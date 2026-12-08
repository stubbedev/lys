package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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

// tree is a module of a component whose justfile builds one command
// linking a third_party copy, as plan reads a repository.
func tree(t *testing.T, registry string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"go.mod":                            "module example.com/m\n\ngo 1.25\n",
		"app/justfile":                      "dist:\n    just --justfile ../packaging/justfile --working-directory . go-build dist ./cmd/app\n",
		"app/cmd/app/main.go":               "package main\n\nimport _ \"example.com/m/lib/third_party/fork\"\n\nfunc main() {}\n",
		"app/packaging/rpm/lys-app.spec.in": "License: @LICENSE@\n",
		"app/packaging/debian/copyright.in": "Format: x\n\nFiles: *\nCopyright: 2026 Me\nLicense: MIT\n",
		"lib/third_party/fork/fork.go":      "package fork\n",
		"lib/third_party/fork/LICENSE":      "Copyright 2020 The Fork Authors\n\nPermission to use.\n",
		"packaging/licenses.json":           registry,
		"lib/third_party/gomath/LICENSE":    "Copyright 2009 The Go Authors.\n\nRedistribution.\n",
		"lib/third_party/gomath/gomath.go":  "package gomath\n",
	}
	for name, data := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git := exec.Command("git", "init", "-q")
	git.Dir = root
	if out, err := git.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	return root
}

const registryHead = `{"licenses": {"std": {"spdx": "BSD-3-Clause", "texts": ["lib/third_party/gomath/LICENSE"]}, "example.com/m/lib/third_party/gomath": {"spdx": "BSD-3-Clause", "texts": ["lib/third_party/gomath/LICENSE"]}`

// A package linking a fork lists its licence, and its Debian copyright
// carries the fork's copyright and text; without the fork in the
// registry, the plan fails naming its directory.
func TestAPackageCarriesTheLicenceOfAForkItLinks(t *testing.T) {
	root := tree(t, registryHead+`, "example.com/m/lib/third_party/fork": {"spdx": "ISC", "texts": ["lib/third_party/fork/LICENSE"]}}}`)
	files, err := plan(root, "example.com/m")
	if err != nil {
		t.Fatal(err)
	}
	if got := string(files["app/packaging/licenses.spdx"]); got != "MIT AND BSD-3-Clause AND ISC\n" {
		t.Errorf("the licences are %q", got)
	}
	copyright := string(files["app/packaging/debian/copyright"])
	for _, want := range []string{"Files: example.com/m/lib/third_party/fork/*\nCopyright: Copyright 2020 The Fork Authors\nLicense: ISC\n Copyright 2020 The Fork Authors\n .\n Permission to use.\n", "Files: std/*\n"} {
		if !strings.Contains(copyright, want) {
			t.Errorf("the copyright lacks %q:\n%s", want, copyright)
		}
	}
	missing := tree(t, registryHead+`}}`)
	if _, err := plan(missing, "example.com/m"); err == nil || !strings.Contains(err.Error(), "lib/third_party/fork has no licence") || !strings.Contains(err.Error(), "the licence file lib/third_party/fork/LICENSE is in no entry") {
		t.Errorf("a fork missing from the registry plans with %v", err)
	}
}

// An expression keeps an OR whole, the repository's own licence first,
// and its Debian form is lower case.
func TestExpressionsKeepAlternatives(t *testing.T) {
	reg := registry{Licenses: map[string]entry{"a": {SPDX: "Unlicense OR BSD-3-Clause"}, "b": {SPDX: "MIT AND Apache-2.0"}}}
	used := map[string]use{"a": {}, "b": {}}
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
	root := tree(t, registry)
	for name, data := range map[string]string{
		"lib/protocols/deco.xml":     "<protocol>\n  <copyright>\n    Copyright 2015 Martin\n\n    This library is free software.\n  </copyright>\n</protocol>\n",
		"app/bind/bind.go":           "// Code generated by scanner from lys-lib/protocols/deco.xml; DO NOT EDIT.\n\npackage bind\n",
		"app/cmd/app/main.go":        "package main\n\nimport (\n\t_ \"example.com/m/app/bind\"\n\t_ \"example.com/m/lib/third_party/fork\"\n)\n\nfunc main() {}\n",
		"app/nix/app.nix":            "{lib}: { subPackages = [\"app/bind\"]; }\n",
		"app/bind/untouched_test.go": "package bind\n",
	} {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	files, err := plan(root, "example.com/m")
	if err != nil {
		t.Fatal(err)
	}
	if got := string(files["app/packaging/licenses.spdx"]); got != "MIT AND BSD-3-Clause AND ISC AND LGPL-2.1-or-later\n" {
		t.Errorf("the licences are %q", got)
	}
	if want := "Files: lib/protocols/deco.xml\nCopyright: Copyright 2015 Martin\nLicense: LGPL-2.1-or-later\n Copyright 2015 Martin\n .\n This library is free software.\n"; !strings.Contains(string(files["app/packaging/debian/copyright"]), want) {
		t.Errorf("the copyright lacks the protocol's notice:\n%s", files["app/packaging/debian/copyright"])
	}
	if got := string(files["app/nix/app.spdx"]); got != "MIT AND LGPL-2.1-or-later\n" {
		t.Errorf("the Nix package's licences are %q", got)
	}
	if err := os.Remove(filepath.Join(root, "lib/protocols/deco.xml")); err != nil {
		t.Fatal(err)
	}
	if _, err := plan(root, "example.com/m"); err == nil || !strings.Contains(err.Error(), "deco.xml") {
		t.Errorf("a binding of a missing protocol plans with %v", err)
	}
}
