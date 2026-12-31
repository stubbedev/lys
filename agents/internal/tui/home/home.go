// Package home provides utilities for dealing with the user's home directory.
package home

import (
	"os"
	"path/filepath"
	"strings"
)

var homedir, _ = os.UserHomeDir()

// Dir returns the user home directory.
func Dir() string {
	return homedir
}

// Short replaces the actual home path from [Dir] with `~`.
func Short(p string) string {
	if homedir == "" || !strings.HasPrefix(p, homedir) {
		return p
	}
	if len(p) == len(homedir) {
		return "~"
	}
	if !os.IsPathSeparator(p[len(homedir)]) {
		return p
	}
	return filepath.Join("~", strings.TrimPrefix(p, homedir))
}
