package target

import "go/build"

// OS is the system lys is built for.
const OS = "linux"

// Arch is an architecture lys is built for, as Go names it.
type Arch string

// The architectures lys is built for.
const (
	AMD64 Arch = "amd64"
	ARM64 Arch = "arm64"
)

// Architectures are the architectures lys is built for.
func Architectures() []Arch { return []Arch{AMD64, ARM64} }

// Env is the environment that has go build for a, without cgo.
func (a Arch) Env() []string {
	return []string{"GOOS=" + OS, "GOARCH=" + string(a), "CGO_ENABLED=0"}
}

// Context is what selects the files of a build for a, without cgo.
func (a Arch) Context() build.Context {
	ctx := build.Default
	ctx.GOOS, ctx.GOARCH, ctx.CgoEnabled = OS, string(a), false
	ctx.BuildTags, ctx.ToolTags = nil, nil
	return ctx
}
