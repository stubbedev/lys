package lockview

import (
	"os"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
)

// firstFrameIcons names, to the traced runs, the icon theme they look
// icons up in: a fixture of firstFrameIconDirs directories, so the
// budget does not follow the machine's theme.
const (
	firstFrameIcons    = "LYS_LOCKVIEW_FIRST_FRAME_ICONS"
	firstFrameIconDirs = 400
)

// The budgets of the lock screen's first frame: file-system syscalls
// (openat, getdents64, the stat family, readlink, access) and files
// opened, 1.5 times the 1 and 1 measured, the clock's time zone (#492).
const (
	firstFrameFiles  = 2
	firstFrameOpened = 2
)

// TestFirstFrameReadsWithinBudget is the lock screen's first-frame gate
// of #492: in a shell whose icon theme is indexed, the lock surface
// built and its first frame drawn, under strace. The total of all
// syscalls is logged, never gated: it swings with the Go runtime. It
// counts work, never time.
func TestFirstFrameReadsWithinBudget(t *testing.T) {
	icons := os.Getenv(firstFrameIcons)
	if icons == "" {
		icons = treetest.IconThemeFixture(t, firstFrameIconDirs)
	}
	env := []string{"XDG_CACHE_HOME=" + t.TempDir(), firstFrameIcons + "=" + icons}
	runs, traced := treetest.Syscalls(t, env, 2, func(t *testing.T) func() {
		treetest.PinFrameClock(t)
		widget.SetIconSearchPaths([]string{icons})
		t.Cleanup(func() { widget.SetIconSearchPaths(nil) })
		if err := widget.PreloadThemeIcon("fixture-0", 8, 120, 120); err != nil {
			t.Fatalf("the shell's icons, looked up as it starts: %v", err)
		}
		font := treetest.Font(t)
		return func() {
			spec := Spec{Config: config.DefaultsLogin(), Font: font, Mode: Lock, OnSubmit: func(string) {}}
			spec.Identity = NewAccountTile(font, "Ada").Root
			s := Build(spec)
			frames := treetest.NewFrames(treetest.DrawRaster)
			frames.Start(t, s.Root, 1920, 1080, 120, render.Color(0xff000000))
			if f := frames.Frame(t); f.Painted == 0 {
				t.Fatal("the first frame painted nothing")
			}
		}
	})
	if !traced {
		return
	}
	c := runs[1]
	t.Logf("first frame of a first launch: %d syscalls, %d on files, %d files opened; of a later launch: %d, %d, %d", runs[0].Total, runs[0].Files, runs[0].Opened, c.Total, c.Files, c.Opened)
	if c.Files > firstFrameFiles {
		t.Errorf("the first frame made %d file-system syscalls, budget %d", c.Files, firstFrameFiles)
	}
	if c.Opened > firstFrameOpened {
		t.Errorf("the first frame opened %d files, budget %d: %v", c.Opened, firstFrameOpened, slices.Compact(c.Paths))
	}
}
