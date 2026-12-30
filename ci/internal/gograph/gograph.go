// Package gograph is the shape of the Go package graph the repository
// records (nix/go-packages.json), which ci/gopackages writes and the
// other CI tools read, and the directories the scans of the tree skip.
package gograph

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Package is one package directory's imports of the module's own
// packages, its imports from outside the module and the paths it embeds,
// and what its tests add to each.
type Package struct {
	Imports      []string `json:"imports,omitempty"`
	External     []string `json:"external,omitempty"`
	Embeds       []string `json:"embeds,omitempty"`
	TestImports  []string `json:"testImports,omitempty"`
	TestExternal []string `json:"testExternal,omitempty"`
	TestEmbeds   []string `json:"testEmbeds,omitempty"`
}

// Graph is the packages by directory under the module root.
type Graph map[string]Package

// Parse reads the graph data of the file path holds.
func Parse(path string, data []byte) (Graph, error) {
	var g Graph
	if err := json.Unmarshal(data, &g); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return g, nil
}

// SkippedDir reports whether a directory named name is one the go tool
// ignores, and the scans of the tree with it: testdata, vendor, and a
// name starting with a dot or an underscore.
func SkippedDir(name string) bool {
	return name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

const below = "/..."

// Below is the pattern of the package in dir and those below it.
func Below(dir string) string { return dir + below }

// Subtree is the directory of a package pattern, and whether the pattern
// matches the packages below it too, as those the go tool takes that end in
// /... do.
func Subtree(pattern string) (dir string, recursive bool) {
	return strings.CutSuffix(pattern, below)
}

// Matches is whether pattern matches the package in the directory dir.
func Matches(pattern, dir string) bool {
	tree, recursive := Subtree(pattern)
	return dir == tree || recursive && strings.HasPrefix(dir, tree+"/")
}
