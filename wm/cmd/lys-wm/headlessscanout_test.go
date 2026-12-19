package main

import "github.com/stubbedev/lys/wm/internal/render/vulkan"

var _ scanoutRenderer = (*vulkan.Renderer)(nil)
