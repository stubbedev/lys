package files

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/shell/filebrowser"
)

// The startup gate's home holds startupEntries entries. A launch after
// the first may stat each once and make startupFileOverhead more
// file-system syscalls to its first frame, and open startupOpened
// files: 1.5 times the 1,050 and 57 measured (#492), before which it
// listed the icon theme's 2,200 directories again (8,658 and 2,952 in
// all) and read every USB interface in sysfs (456 opens).
const (
	startupEntries      = 2000
	startupFileOverhead = 1575
	startupOpened       = 86
)

// startupHome is a home folder of startupEntries entries, folders and
// files of a few kinds.
func startupHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for i := range startupEntries {
		name := filepath.Join(home, fmt.Sprintf("entry %04d", i))
		var err error
		switch i % 4 {
		case 0:
			err = os.Mkdir(name, 0o755)
		case 1:
			err = os.WriteFile(name+".png", nil, 0o600)
		default:
			err = os.WriteFile(name+".txt", []byte("notes\n"), 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return home
}

// startupWork is lys-files starting as Run starts it, over the system's
// MIME database, mount table, USB devices and icon theme, opening home
// and drawing frames until its listing landed and showed: the frame
// that reaches the screen first, before which Run lists no USB device.
func startupWork(home string) func(t *testing.T) func() {
	return func(t *testing.T) func() {
		return func() {
			hs := newHarnessWith(t, func(d *filebrowser.Deps) {
				d.MIME = mime.System()
				d.Home = home
				d.Places = func() []filebrowser.Place { return userPlaces(home) }
				d.Locations = filebrowser.SystemLocations(home)
				d.Devices = usbDevices{shown: make(chan struct{})}
			})
			frames := treetest.NewFrames(treetest.DrawRaster)
			hs.run(func() {
				hs.f.Open([]string{home})
				frames.Start(t, hs.f.Root(), 1100, 720, 120, render.Color(0xff1e1e2e))
			})
			hs.settle()
			hs.run(func() { frames.Frame(t) })
		}
	}
}

// TestStartupToTheFirstFrameReadsWithinBudget is lys-files' first-frame
// gate of #492: from opening a home folder of 2,000 entries to the frame
// that shows its listing, a launch after the first (its icon listings
// kept) makes at most its budget of file-system syscalls (openat,
// getdents64, the stat family, readlink, access) and opens at most its
// budget of files. The total of all syscalls is logged, never gated: it
// swings with the Go runtime. It counts work, never time.
func TestStartupToTheFirstFrameReadsWithinBudget(t *testing.T) {
	home := os.Getenv("LYS_FILES_STARTUP_HOME")
	cache := os.Getenv("LYS_FILES_STARTUP_CACHE")
	if home == "" {
		home, cache = startupHome(t), t.TempDir()
	}
	env := []string{"LYS_FILES_STARTUP_HOME=" + home, "LYS_FILES_STARTUP_CACHE=" + cache, "XDG_CACHE_HOME=" + cache}
	runs, traced := treetest.Syscalls(t, env, 2, startupWork(home))
	if !traced {
		return
	}
	first, warm := runs[0], runs[1]
	t.Logf("first launch: %d syscalls, %d on files, %d files opened; a later launch: %d, %d, %d", first.Total, first.Files, first.Opened, warm.Total, warm.Files, warm.Opened)
	if files := startupEntries + startupFileOverhead; warm.Files > files {
		t.Errorf("a later launch made %d file-system syscalls to its first frame, budget %d: a stat per entry and %d more", warm.Files, files, startupFileOverhead)
	}
	if warm.Opened > startupOpened {
		t.Errorf("a later launch opened %d files to its first frame, budget %d: %v", warm.Opened, startupOpened, slices.Compact(warm.Paths))
	}
}
