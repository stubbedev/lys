package bar

import (
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/gputest"
)

// A dropdown's close draws its card into the layer it fades in its
// first frame, in at most gpuCloseFirstPasses render passes and one
// device allocation, the layer's; each frame after that draws at most
// gpuCloseDraws times: the damaged region's background and the card's
// composite.
const (
	gpuCloseFirstPasses = 3
	gpuCloseDraws       = 2
)

// TestDropdownGPUFramesDoBoundedWork is the dropdowns' gate on the
// Vulkan path, run where LYS_TEST_GPU names a device (lavapipe in CI):
// at the owner's scale, a dropdown's close works within the limits
// above, and a dropdown open at rest draws, uploads and allocates
// nothing in a frame that paints nothing; the calendar's blinking
// separator may draw in the frames it paints, uploading and allocating
// nothing. It counts work, never time.
func TestDropdownGPUFramesDoBoundedWork(t *testing.T) {
	if !gputest.Enabled() {
		t.Skip("LYS_TEST_GPU names no device")
	}
	for _, dd := range frameDropdowns {
		f := newFrameDropdown(t, treetest.DrawGPU, treetest.ReportSizes[0].Num, dd.name, dd.build)
		_, rest := f.open(t)
		for i, fr := range rest.Frames {
			g := fr.GPU
			if g.TextureUploads != 0 || g.MemoryAllocations != 0 || fr.Painted == 0 && g.Draws != 0 {
				t.Errorf("%s: rest frame %d, painting %d device px, drew %d times, uploaded %d textures and allocated device memory %d times: %+v", dd.name, i, fr.Painted, g.Draws, g.TextureUploads, g.MemoryAllocations, g)
			}
		}
		closing := f.close(t).Frames
		if g := closing[0].GPU; g.Passes > gpuCloseFirstPasses || g.MemoryAllocations > 1 {
			t.Errorf("%s: the first close frame took %d render passes and %d device allocations, want at most %d and the layer's one: %+v", dd.name, g.Passes, g.MemoryAllocations, gpuCloseFirstPasses, g)
		}
		for i, fr := range closing[1:] {
			if g := fr.GPU; g.Draws > gpuCloseDraws || g.MemoryAllocations != 0 || g.TextureUploads != 0 {
				t.Errorf("%s: close frame %d drew %d times, uploaded %d textures and allocated device memory %d times, want at most %d draws, the background and the card's composite, and nothing else: %+v", dd.name, i+1, g.Draws, g.TextureUploads, g.MemoryAllocations, gpuCloseDraws, g)
			}
		}
	}
}
