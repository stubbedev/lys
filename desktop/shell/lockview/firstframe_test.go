package lockview

import (
	"image"
	"os"
	"slices"
	"testing"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/widget"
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
	env := []string{xdg.CacheHomeEnv + "=" + t.TempDir(), firstFrameIcons + "=" + icons}
	runs, traced := treetest.Syscalls(t, env, 2, func(t *testing.T) func() {
		widget.SetIconSearchPaths([]string{icons})
		t.Cleanup(func() { widget.SetIconSearchPaths(nil) })
		if err := widget.PreloadThemeIcon("fixture-0", 8, render.FractionalScale(120)); err != nil {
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

const (
	firstFrameBackground = "LYS_LOCKVIEW_FIRST_FRAME_BACKGROUND"
	cachedBackdropFiles  = 5
	cachedBackdropOpened = 2
)

func TestACachedBackdropIsOneReadOfTheCache(t *testing.T) {
	background := os.Getenv(firstFrameBackground)
	if background == "" {
		background = copiedPhoto(t)
	}
	env := []string{xdg.CacheHomeEnv + "=" + t.TempDir(), firstFrameBackground + "=" + background}
	runs, traced := treetest.Syscalls(t, env, 2, func(t *testing.T) func() {
		b, err := SystemBackdrops()
		if err != nil {
			t.Fatal(err)
		}
		return func() {
			var mem memory.Shared
			bg, err := b.Load(&mem, background, 4, []image.Point{{1920, 1080}})
			if err != nil {
				t.Fatal(err)
			}
			if err := bg.Free(); err != nil {
				t.Fatal(err)
			}
		}
	})
	if !traced {
		return
	}
	made, read := runs[0], runs[1]
	t.Logf("the backdrop made: %d syscalls, %d on files, %d files opened; read from the cache: %d, %d, %d", made.Total, made.Files, made.Opened, read.Total, read.Files, read.Opened)
	if !slices.Contains(made.Paths, background) {
		t.Fatalf("making the backdrop never opened %s: %v", background, made.Paths)
	}
	if slices.Contains(read.Paths, background) {
		t.Errorf("a cached backdrop opened its source %s to decode it again", background)
	}
	if read.Files > cachedBackdropFiles {
		t.Errorf("a cached backdrop made %d file-system syscalls, budget %d", read.Files, cachedBackdropFiles)
	}
	if read.Opened > cachedBackdropOpened {
		t.Errorf("a cached backdrop opened %d files, budget %d: %v", read.Opened, cachedBackdropOpened, slices.Compact(read.Paths))
	}
}
