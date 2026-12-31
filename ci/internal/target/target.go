package target

import "go/build"

const OS = "linux"

type Arch string

const (
	AMD64 Arch = "amd64"
	ARM64 Arch = "arm64"
)

func Architectures() []Arch { return []Arch{AMD64, ARM64} }

func (a Arch) Env() []string {
	return []string{"GOOS=" + OS, "GOARCH=" + string(a), "CGO_ENABLED=0"}
}

func (a Arch) Context() build.Context {
	ctx := build.Default
	ctx.GOOS, ctx.GOARCH, ctx.CgoEnabled = OS, string(a), false
	ctx.BuildTags, ctx.ToolTags = nil, nil
	return ctx
}
