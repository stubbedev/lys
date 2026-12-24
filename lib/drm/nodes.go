package drm

const (
	// NodeDir is the directory of the DRM device nodes.
	NodeDir = "/dev/dri"
	// RenderNodePrefix begins the path of every render node, before its
	// minor number.
	RenderNodePrefix = NodeDir + "/renderD"
	// RenderNodeGlob matches every render node.
	RenderNodeGlob = RenderNodePrefix + "*"
)
