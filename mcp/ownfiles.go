package mcp

import (
	"path/filepath"
	"slices"

	"github.com/stubbedev/lys/desktop/configfile"
	"github.com/stubbedev/lys/lib/xdg"
)

// settingsIn is the files of a config directory that settings are read from.
func settingsIn(dir string) []string {
	return []string{filepath.Join(dir, configfile.Main), filepath.Join(dir, configfile.Runtime)}
}

// ownFiles is what a client changes the policy by, or what lys runs, and what
// the secrets in the settings are in: the files the settings are in, whichever
// of them is read now, and all of lys-mcp's own directory.
func ownFiles(getenv func(string) string) []string {
	var own []string
	if explicit := getenv(explicitFile); explicit != "" {
		own = append(own, explicit)
	}
	if dir, ok := xdg.Env(getenv).ConfigDir(ownDir); ok {
		own = append(own, dir)
	}
	if dir, ok := xdg.Env(getenv).ConfigDir(shellDir); ok {
		own = append(own, settingsIn(dir)...)
	}
	return own
}

// placesOf is where the file at path is, and where the link leads that it may
// be.
func placesOf(path string) []string {
	return []string{filepath.Join(resolvePhysical(filepath.Dir(path), ""), filepath.Base(path)), resolvePhysical(path, "")}
}

// touches reports whether one of the files at paths is one in own: itself, a
// folder that holds it or what a folder of own holds.
func touches(paths, own []string) bool {
	if len(paths) == 0 {
		return false
	}
	var kept []string
	for _, path := range own {
		kept = append(kept, placesOf(path)...)
	}
	return slices.ContainsFunc(paths, func(path string) bool {
		return slices.ContainsFunc(placesOf(path), func(at string) bool {
			return slices.ContainsFunc(kept, func(file string) bool { return within(at, file) || within(file, at) })
		})
	})
}
