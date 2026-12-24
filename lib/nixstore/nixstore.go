// Package nixstore knows the Nix store, whose paths never change once they
// exist.
package nixstore

import "strings"

// under begins every path in the store, of every Nix that is not told of
// another store.
const under = "/nix/store/"

// Holds reports whether path is in the store.
func Holds(path string) bool { return strings.HasPrefix(path, under) }
