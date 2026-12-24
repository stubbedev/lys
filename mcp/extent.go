package mcp

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/op"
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

// extent is how far a permission for a call goes.
type extent struct {
	// eachTime says that the user is asked about each such call, whatever they
	// allow for a chat.
	eachTime bool
	// question is what they are asked in place of the action, empty for that.
	question string
	// changes is where the files are that the call changes. A permission for a
	// chat is for the folders they are in.
	changes []string
}

func (e extent) folders() []string {
	folders := make([]string, len(e.changes))
	for i, path := range e.changes {
		folders[i] = filepath.Dir(path)
	}
	slices.Sort(folders)
	return slices.Compact(folders)
}

func extentOf(files op.Files, getenv func(string) string) extent {
	var changes []string
	for _, path := range files.Changes {
		changes = append(changes, placesOf(path)...)
	}
	return extent{
		eachTime: touches(slices.Concat(files.Reads, files.Changes), ownFiles(getenv)) || runsLater(files.Changes, changes, xdg.Env(getenv)),
		changes:  changes,
	}
}

// runsLater reports whether what one of the files at paths, which are at
// places, holds may be run without anybody asking for it, as a start-up file of
// a shell or a unit of systemd is: a file of the home folder itself, of a hidden
// one in it, or of the folders that programs keep their settings and data in.
func runsLater(paths, places []string, env xdg.Env) bool {
	if len(paths) == 0 {
		return false
	}
	var kept []string
	for _, base := range []func() (string, bool){env.ConfigHome, env.DataHome, env.RuntimeHome} {
		if dir, ok := base(); ok {
			kept = append(kept, dir)
		}
	}
	home, ok := env.Home()
	if !ok || touches(paths, kept) {
		return true
	}
	home = resolvePhysical(home, "")
	return slices.ContainsFunc(places, func(at string) bool {
		below, inside := xdg.CutHome(at, home)
		return within(home, at) || inside && (strings.HasPrefix(below, "/.") || filepath.Dir(at) == home)
	})
}
