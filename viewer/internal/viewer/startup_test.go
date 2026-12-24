package viewer

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"
)

// The startup gate's picture is a JPEG of startupWidth by startupHeight,
// 24 megapixels, as a camera writes.
const (
	startupWidth  = 6000
	startupHeight = 4000
	startupPhoto  = "LYS_VIEWER_STARTUP_PHOTO"
)

// The budgets of opening it to its first frame, 1.5 times the 47
// file-system syscalls and 17 opens measured (#492): the picture, its
// folder for its neighbours, the icon theme and the shown controls'
// icons. The hidden document toolbar's, search bar's and loop button's
// icons are read when they are first shown, not before (59 and 23 when
// they were).
const (
	startupFiles  = 71
	startupOpened = 26
)

// startupJPEG writes the gate's picture: a gradient, so the encoder
// writes a picture of a photo's size rather than one flat block.
func startupJPEG(t *testing.T) string {
	t.Helper()
	img := image.NewYCbCr(image.Rect(0, 0, startupWidth, startupHeight), image.YCbCrSubsampleRatio420)
	for y := range startupHeight {
		for x := range startupWidth {
			img.Y[y*img.YStride+x] = uint8((x + y) / 40)
		}
	}
	for i := range img.Cb {
		img.Cb[i], img.Cr[i] = uint8(i/4096), 128
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return writeFile(t, filepath.Join(t.TempDir(), "photo.jpg"), b.Bytes())
}

// TestStartupToTheFirstFrameReadsWithinBudget is lys-viewer's
// first-frame gate of #492: from building the viewer to the frame that
// shows a 24-megapixel JPEG, it makes at most startupFiles file-system
// syscalls (openat, getdents64, the stat family, readlink, access) and
// opens at most startupOpened files. The total of all syscalls is
// logged, never gated: it swings with the Go runtime. It counts work,
// never time.
func TestStartupToTheFirstFrameReadsWithinBudget(t *testing.T) {
	photo := os.Getenv(startupPhoto)
	if photo == "" {
		photo = startupJPEG(t)
	}
	runs, traced := treetest.Syscalls(t, []string{startupPhoto + "=" + photo, xdg.CacheHomeEnv + "=" + t.TempDir()}, 2, func(t *testing.T) func() {
		h := newHarness(t)
		return func() {
			v := h.viewer()
			h.open(v, photo)
			frames := treetest.NewFrames(treetest.DrawRaster)
			frames.Start(t, v.Root(), 1200, 800, 120, render.Color(0xff000000))
			if v.View().Renderer() != preview.Image {
				t.Fatalf("the photo shows as %v, want an image", v.View().Renderer())
			}
			if f := frames.Frame(t); f.Painted == 0 {
				t.Fatal("the first frame painted nothing")
			}
		}
	})
	if !traced {
		return
	}
	first, warm := runs[0], runs[1]
	t.Logf("first launch: %d syscalls, %d on files, %d files opened; a later launch: %d, %d, %d", first.Total, first.Files, first.Opened, warm.Total, warm.Files, warm.Opened)
	if warm.Files > startupFiles {
		t.Errorf("opening the picture made %d file-system syscalls to its first frame, budget %d", warm.Files, startupFiles)
	}
	if warm.Opened > startupOpened {
		t.Errorf("opening the picture opened %d files to its first frame, budget %d: %v", warm.Opened, startupOpened, slices.Compact(warm.Paths))
	}
}
