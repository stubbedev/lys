package settings

import (
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/gputest"
)

// The Vulkan path's limits on the settings window at the owner's laptop
// size: a page's first frame takes at most gpuFirstFramePasses render
// passes, a scroll step one pass and no device memory, a preview it
// crosses drawn under a rounded clip in that pass, a cross-fade back
// to a page kept from before one pass a frame, and a window at rest
// draws, uploads and allocates nothing.
const (
	gpuFirstFramePasses = 9
	gpuScrollPasses     = 1
	gpuRestFrames       = 20
)

// TestGPUFramesDoBoundedWork is the settings window's gate on the
// Vulkan path, run where LYS_TEST_GPU names a device (lavapipe in CI):
// what the GPU did for a page switch's first frame, for each wheel and
// touchpad step, for a cross-fade back to a kept page after scrolling
// it, and for the frames of a page at rest. It counts work,
// never time.
func TestGPUFramesDoBoundedWork(t *testing.T) {
	if !gputest.Enabled() {
		t.Skip("LYS_TEST_GPU names no device")
	}
	d, win := frameWindow(t, treetest.DrawGPU, treetest.ReportSizes[0], "osd")
	first, _ := switchTo(t, d, win, "launcher", "osd -> launcher")
	if got := first.frames[0].GPU.Passes; got > gpuFirstFramePasses {
		t.Errorf("%s took %d render passes, limit %d: %+v", first.name, got, gpuFirstFramePasses, first.frames[0].GPU)
	}
	for _, s := range []scenario{
		scrollSteps(t, d, win, "wheel", 12, wheelStep),
		scrollSteps(t, d, win, "touchpad", 24, touchpadStep),
	} {
		for i, f := range s.frames {
			if f.GPU.Passes > gpuScrollPasses || f.GPU.MemoryAllocations != 0 {
				t.Errorf("%s step %d took %d render passes and %d device allocations, want at most %d and none: %+v", s.name, i, f.GPU.Passes, f.GPU.MemoryAllocations, gpuScrollPasses, f.GPU)
			}
		}
	}
	_, fade := switchPages(t, d, win, "wm-binds", "launcher", "kept")
	if len(fade.frames) == 0 {
		t.Fatalf("%s drew no frame", fade.name)
	}
	for i, f := range fade.frames {
		if f.GPU.Passes != 1 {
			t.Errorf("%s frame %d took %d render passes, want the composite of the layers it kept alone, 1: %+v", fade.name, i, f.GPU.Passes, f.GPU)
		}
	}
	settle(t, d)
	for i := range gpuRestFrames {
		if g := d.frame(t).GPU; g.Draws != 0 || g.TextureUploads != 0 || g.MemoryAllocations != 0 {
			t.Errorf("rest frame %d drew %d times, uploaded %d textures and allocated device memory %d times, want none: %+v", i, g.Draws, g.TextureUploads, g.MemoryAllocations, g)
		}
	}
}

// On the Vulkan path a window's edge drag allocates no device memory a
// frame at the median, and moving back, after the drag, to a scale it
// showed before uploads no texture and allocates nothing: its glyphs and
// icons at that scale are still held, and the buffers of the segments the
// drag's light frames rotated through already hold a whole window's.
func TestGPUResizeAndScaleReuseWhatTheyHold(t *testing.T) {
	if !gputest.Enabled() {
		t.Skip("LYS_TEST_GPU names no device")
	}
	size := treetest.ReportSizes[0]
	d, _ := frameWindow(t, treetest.DrawGPU, size, "launcher")
	drag := scenario{name: "edge drag"}
	for i := range 20 {
		step := min(i, 19-i) + 1
		d.Resize(size.W-12*step, size.H-8*step)
		drag.frames = append(drag.frames, d.frame(t))
	}
	if got := median(drag.frames, func(f frameStat) int { return f.GPU.MemoryAllocations }); got != 0 {
		t.Errorf("a resize frame allocates device memory %d times at the median, want none", got)
	}
	d.Resize(size.W, size.H)
	for _, num := range []int{120, size.Num} {
		d.SetScale(num)
		d.frame(t)
		settle(t, d)
	}
	d.SetScale(120)
	if g := d.frame(t).GPU; g.TextureUploads != 0 || g.MemoryAllocations != 0 {
		t.Errorf("moving back to scale 1 uploaded %d textures and allocated device memory %d times, want none: %+v", g.TextureUploads, g.MemoryAllocations, g)
	}
}
