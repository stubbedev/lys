// Package buildinfo is the lys release a binary was built from. Every
// lys component is released under one version; a build stamps it with
// -ldflags "-X github.com/stubbedev/lys/lib/buildinfo.version=X.Y.Z",
// and `go install github.com/stubbedev/lys/...@vX.Y.Z` records it in the
// binary without any flag.
package buildinfo

import (
	"runtime/debug"
	"strings"
)

var version string

// Library is the name lys's shared code goes by where it has no program's:
// the directory of its caches, and the files it writes.
const Library = "lys-lib"

// Dev is the version of a binary built from a checkout without a stamp.
const Dev = "dev"

// Version is the release, without a leading v: the stamped one, else
// the module version the Go toolchain recorded, else Dev.
func Version() string {
	info, _ := debug.ReadBuildInfo()
	return versionOf(version, info)
}

// versionOf is the version of a binary stamped with stamp ("" for none)
// whose toolchain recorded info (nil for none).
func versionOf(stamp string, info *debug.BuildInfo) string {
	if stamp != "" {
		return stamp
	}
	if info == nil {
		return Dev
	}
	return fromModule(info.Main.Version)
}

func fromModule(v string) string {
	if v == "" || v == "(devel)" {
		return Dev
	}
	return strings.TrimPrefix(v, "v")
}
